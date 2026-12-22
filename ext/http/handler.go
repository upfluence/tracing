package http

import (
	"bufio"
	"net"
	"net/http"
	"strings"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/record"
)

type handler struct {
	next   http.Handler
	tracer tracing.Tracer
	cfg    config
}

// NewHandler wraps next to create a server span for each request. The trace
// context and the baggage found in the headers are extracted first, so the
// span continues the trace of the caller, and the context given to next
// carries the span.
//
// The status of the span is set to error for responses with a status code
// of 500 or above. When next is a http.ServeMux the span is named after the
// matched route. A span is not ended, hence not collected, if next panics.
func NewHandler(
	next http.Handler,
	tracer tracing.Tracer,
	opts ...Option,
) http.Handler {
	return &handler{next: next, tracer: tracer, cfg: newConfig(opts)}
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.cfg.skip(r) {
		h.next.ServeHTTP(w, r)

		return
	}

	scheme := "http"

	if r.TLS != nil {
		scheme = "https"
	}

	ctx := h.cfg.propagator.Extract(r.Context(), HeaderCarrier(r.Header))
	parent := tracing.SpanContextFromContext(ctx)

	ctx, span := h.tracer.Start(
		ctx,
		h.cfg.spanName(r),
		tracing.WithKind(record.KindServer),
		tracing.WithAttributes(requestAttributes(r, scheme, r.Host)...),
	)

	h.returnTraceID(w, parent, span.Context())

	var (
		sw = &statusWriter{ResponseWriter: w}

		// The mux sets the matched pattern on the request it serves.
		sr = r.WithContext(ctx)
	)

	h.next.ServeHTTP(sw, sr)

	h.finish(span, sr, sw.statusCode())
}

func (h *handler) returnTraceID(w http.ResponseWriter, parent, sc record.SpanContext) {
	if h.cfg.traceIDHeader == "" || parent.IsValid() || !sc.IsValid() {
		return
	}

	w.Header().Set(h.cfg.traceIDHeader, sc.TraceID.String())
}

func (h *handler) finish(span tracing.Span, r *http.Request, code int) {
	span.SetAttributes(record.Int(attrStatusCode, code))

	if route := routeFromPattern(r.Pattern); route != "" {
		span.SetAttributes(record.String(attrRoute, route))

		if h.cfg.nameFn == nil {
			span.SetName(method(r) + " " + route)
		}
	}

	if code >= http.StatusInternalServerError {
		span.SetStatus(record.StatusError, http.StatusText(code))
	}

	span.End()
}

// routeFromPattern removes the optional method from a ServeMux pattern.
func routeFromPattern(p string) string {
	if _, route, ok := strings.Cut(p, " "); ok {
		return strings.TrimLeft(route, " ")
	}

	return p
}

// statusWriter records the status code of the response. It implements the
// optional interfaces handlers commonly use, and exposes the wrapped writer
// to http.ResponseController through Unwrap.
type statusWriter struct {
	http.ResponseWriter

	status int
}

func (w *statusWriter) statusCode() int {
	if w.status == 0 {
		return http.StatusOK
	}

	return w.status
}

func (w *statusWriter) WriteHeader(code int) {
	// Informational responses are followed by the final one.
	informational := code >= 100 && code < 200 &&
		code != http.StatusSwitchingProtocols

	if w.status == 0 && !informational {
		w.status = code
	}

	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}

	return w.ResponseWriter.Write(b) //nolint:wrapcheck
}

func (w *statusWriter) Flush() {
	if w.status == 0 {
		w.status = http.StatusOK
	}

	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()

	if err == nil && w.status == 0 {
		w.status = http.StatusSwitchingProtocols
	}

	return conn, rw, err //nolint:wrapcheck
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
