package http

import (
	"net/http"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/record"
)

type transport struct {
	next   http.RoundTripper
	tracer tracing.Tracer
	cfg    config
}

// NewTransport wraps next, http.DefaultTransport if nil, to create a client
// span for each request and inject the trace context and the baggage in its
// headers. The span is a child of the span carried by the context of the
// request.
//
// The span ends when the response headers are received: it does not include
// the time spent reading the body. Responses with a status code of 400 or
// above, and transport errors, set the status of the span to error.
func NewTransport(
	next http.RoundTripper,
	tracer tracing.Tracer,
	opts ...Option,
) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}

	return &transport{next: next, tracer: tracer, cfg: newConfig(opts)}
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.cfg.skip(req) {
		return t.next.RoundTrip(req) //nolint:wrapcheck
	}

	ctx, span := t.tracer.Start(
		req.Context(),
		t.cfg.spanName(req),
		tracing.WithKind(record.KindClient),
		tracing.WithAttributes(
			requestAttributes(req, req.URL.Scheme, req.URL.Host)...,
		),
	)

	// A RoundTripper must not modify the request it is given.
	req = req.Clone(ctx)

	if req.Header == nil {
		req.Header = make(http.Header)
	}

	t.cfg.propagator.Inject(ctx, HeaderCarrier(req.Header))

	resp, err := t.next.RoundTrip(req)

	if err != nil {
		span.RecordError(err)
		span.SetStatus(record.StatusError, err.Error())
		span.End()

		return nil, err //nolint:wrapcheck
	}

	span.SetAttributes(record.Int(attrStatusCode, resp.StatusCode))

	if resp.StatusCode >= http.StatusBadRequest {
		span.SetStatus(record.StatusError, http.StatusText(resp.StatusCode))
	}

	span.End()

	return resp, nil
}
