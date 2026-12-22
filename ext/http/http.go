// Package http instruments net/http clients and servers: Transport wraps an
// http.RoundTripper to create client spans and inject the trace context in
// outgoing requests, Handler wraps an http.Handler to extract the trace
// context of incoming requests and create server spans.
//
// The spans follow the OpenTelemetry HTTP semantic conventions: attributes
// are http.request.method, url.scheme, server.address, server.port,
// url.path, http.route and http.response.status_code. The query string is
// never recorded since it can carry secrets.
package http

import (
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/upfluence/tracing/propagation"
	"github.com/upfluence/tracing/propagation/baggage"
	"github.com/upfluence/tracing/propagation/tracecontext"
	"github.com/upfluence/tracing/record"
)

const (
	attrMethod     = "http.request.method"
	attrScheme     = "url.scheme"
	attrAddress    = "server.address"
	attrPort       = "server.port"
	attrPath       = "url.path"
	attrRoute      = "http.route"
	attrStatusCode = "http.response.status_code"
)

type config struct {
	propagator propagation.Propagator
	nameFn     func(*http.Request) string
	filter     func(*http.Request) bool

	traceIDHeader string
}

// Option configures a Transport or a Handler.
type Option func(*config)

func newConfig(opts []Option) config {
	var cfg = config{
		propagator: propagation.Composite(tracecontext.NewPropagator(), baggage.NewPropagator()),
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	return cfg
}

// WithPropagator sets the propagator used to inject and extract the trace
// context. Default is the W3C Trace Context and Baggage propagators.
func WithPropagator(p propagation.Propagator) Option {
	return func(cfg *config) { cfg.propagator = p }
}

// WithSpanNameFormatter sets the function naming the spans. Default is the
// HTTP method and, for servers using http.ServeMux, the matched route once
// known, e.g. "GET /orders/{id}". The name must have a low cardinality.
func WithSpanNameFormatter(fn func(*http.Request) string) Option {
	return func(cfg *config) { cfg.nameFn = fn }
}

// WithFilter excludes from tracing the requests for which fn returns false,
// e.g. health checks. They are passed to the wrapped transport or handler
// as is.
func WithFilter(fn func(*http.Request) bool) Option {
	return func(cfg *config) { cfg.filter = fn }
}

// WithTraceIDHeader makes a Handler return the ID of the traces it starts,
// sampled or not, in the given response header, so that the clients can
// report it. It is not returned to the callers sending a trace context, which
// already know it. Default is an empty name, which disables it. It has no
// effect on a Transport.
func WithTraceIDHeader(name string) Option {
	return func(cfg *config) { cfg.traceIDHeader = name }
}

func (cfg config) skip(r *http.Request) bool {
	return cfg.filter != nil && !cfg.filter(r)
}

func (cfg config) spanName(r *http.Request) string {
	if cfg.nameFn != nil {
		return cfg.nameFn(r)
	}

	return method(r)
}

func method(r *http.Request) string {
	if r.Method == "" {
		return http.MethodGet
	}

	return r.Method
}

// requestAttributes returns the attributes of a request, hostport being the
// address of the server.
func requestAttributes(r *http.Request, scheme, hostport string) []record.Attribute {
	attrs := []record.Attribute{
		record.String(attrMethod, method(r)),
		record.String(attrScheme, scheme),
	}

	host, port := splitHostPort(hostport)

	if host != "" {
		attrs = append(attrs, record.String(attrAddress, host))
	}

	if port > 0 {
		attrs = append(attrs, record.Int(attrPort, port))
	}

	return append(attrs, record.String(attrPath, r.URL.Path))
}

func splitHostPort(hostport string) (string, int) {
	host, rawPort, err := net.SplitHostPort(hostport)

	if err != nil {
		return strings.Trim(hostport, "[]"), 0
	}

	port, err := strconv.Atoi(rawPort)

	if err != nil {
		return host, 0
	}

	return host, port
}
