package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/baggage"
	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
	"github.com/upfluence/tracing/tracingtest"
)

func status(code int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
	})
}

func TestHandler(t *testing.T) {
	var mux = http.NewServeMux()

	mux.HandleFunc("GET /orders/{id}", func(http.ResponseWriter, *http.Request) {})

	for _, tt := range []struct {
		name         string
		haveTarget   string
		haveHandler  http.Handler
		haveOpts     []Option
		wantStatus   int
		wantName     string
		wantAttrs    []record.Attribute
		wantStatusSp record.Status
	}{
		{
			name:        "implicit status",
			haveTarget:  "http://example.com/orders/42?secret=1",
			haveHandler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
			wantStatus:  http.StatusOK,
			wantName:    "GET",
			wantAttrs: []record.Attribute{
				record.String("http.request.method", "GET"),
				record.String("url.scheme", "http"),
				record.String("server.address", "example.com"),
				record.String("url.path", "/orders/42"),
				record.Int("http.response.status_code", 200),
			},
		},
		{
			name:        "write implies status 200",
			haveTarget:  "http://example.com/",
			haveHandler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }),
			wantStatus:  http.StatusOK,
			wantName:    "GET",
			wantAttrs: []record.Attribute{
				record.String("http.request.method", "GET"),
				record.String("url.scheme", "http"),
				record.String("server.address", "example.com"),
				record.String("url.path", "/"),
				record.Int("http.response.status_code", 200),
			},
		},
		{
			name:        "https with port",
			haveTarget:  "https://example.com:8443/x",
			haveHandler: status(http.StatusCreated),
			wantStatus:  http.StatusCreated,
			wantName:    "GET",
			wantAttrs: []record.Attribute{
				record.String("http.request.method", "GET"),
				record.String("url.scheme", "https"),
				record.String("server.address", "example.com"),
				record.Int("server.port", 8443),
				record.String("url.path", "/x"),
				record.Int("http.response.status_code", 201),
			},
		},
		{
			name:        "client error is not a server error",
			haveTarget:  "http://example.com/",
			haveHandler: status(http.StatusNotFound),
			wantStatus:  http.StatusNotFound,
			wantName:    "GET",
			wantAttrs: []record.Attribute{
				record.String("http.request.method", "GET"),
				record.String("url.scheme", "http"),
				record.String("server.address", "example.com"),
				record.String("url.path", "/"),
				record.Int("http.response.status_code", 404),
			},
		},
		{
			name:        "server error",
			haveTarget:  "http://example.com/",
			haveHandler: status(http.StatusServiceUnavailable),
			wantStatus:  http.StatusServiceUnavailable,
			wantName:    "GET",
			wantAttrs: []record.Attribute{
				record.String("http.request.method", "GET"),
				record.String("url.scheme", "http"),
				record.String("server.address", "example.com"),
				record.String("url.path", "/"),
				record.Int("http.response.status_code", 503),
			},
			wantStatusSp: record.Status{
				Code:        record.StatusError,
				Description: "Service Unavailable",
			},
		},
		{
			name:       "informational responses are not the final status",
			haveTarget: "http://example.com/",
			haveHandler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusEarlyHints)
				w.WriteHeader(http.StatusAccepted)
			}),
			wantName: "GET",
			wantAttrs: []record.Attribute{
				record.String("http.request.method", "GET"),
				record.String("url.scheme", "http"),
				record.String("server.address", "example.com"),
				record.String("url.path", "/"),
				record.Int("http.response.status_code", 202),
			},
		},
		{
			name:        "mux route names the span",
			haveTarget:  "http://example.com/orders/42",
			haveHandler: mux,
			wantStatus:  http.StatusOK,
			wantName:    "GET /orders/{id}",
			wantAttrs: []record.Attribute{
				record.String("http.request.method", "GET"),
				record.String("url.scheme", "http"),
				record.String("server.address", "example.com"),
				record.String("url.path", "/orders/42"),
				record.Int("http.response.status_code", 200),
				record.String("http.route", "/orders/{id}"),
			},
		},
		{
			name:        "custom span name keeps the route attribute",
			haveTarget:  "http://example.com/orders/42",
			haveHandler: mux,
			haveOpts: []Option{
				WithSpanNameFormatter(func(*http.Request) string { return "custom" }),
			},
			wantStatus: http.StatusOK,
			wantName:   "custom",
			wantAttrs: []record.Attribute{
				record.String("http.request.method", "GET"),
				record.String("url.scheme", "http"),
				record.String("server.address", "example.com"),
				record.String("url.path", "/orders/42"),
				record.Int("http.response.status_code", 200),
				record.String("http.route", "/orders/{id}"),
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tr, c := newTestTracer()

			rec := httptest.NewRecorder()

			NewHandler(tt.haveHandler, tr, tt.haveOpts...).ServeHTTP(
				rec,
				httptest.NewRequest(http.MethodGet, tt.haveTarget, nil),
			)

			// The recorder keeps the first status written, informational
			// ones included, so it is not checked when unset.
			if tt.wantStatus != 0 {
				assert.Equal(t, tt.wantStatus, rec.Code)
			}

			assert.Equal(
				t,
				[]record.Span{
					{
						Name:        tt.wantName,
						Kind:        record.KindServer,
						SpanContext: sampledContext(1, 1),
						StartTime:   t0,
						EndTime:     t0,
						Attributes:  tt.wantAttrs,
						Status:      tt.wantStatusSp,
					},
				},
				c.Spans(),
			)
		})
	}
}

func TestHandlerFilter(t *testing.T) {
	tr, c := newTestTracer()

	rec := httptest.NewRecorder()

	NewHandler(
		status(http.StatusNoContent),
		tr,
		WithFilter(func(r *http.Request) bool { return r.URL.Path != "/healthz" }),
	).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, c.Spans())
}

func TestHandlerPropagation(t *testing.T) {
	var (
		tr, c = newTestTracer()

		req = httptest.NewRequest(http.MethodPost, "http://example.com/", nil)

		gotSpan record.SpanContext
		gotTnt  baggage.Member
	)

	req.Header.Set(
		"traceparent",
		"00-0000000000000000000000000000000a-000000000000000b-01",
	)
	req.Header.Set("baggage", "tenant=acme")

	NewHandler(
		http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			gotSpan = tracing.SpanContextFromContext(r.Context())
			gotTnt, _ = baggage.FromContext(r.Context()).Get("tenant")
		}),
		tr,
	).ServeHTTP(httptest.NewRecorder(), req)

	require.Len(t, c.Spans(), 1)

	span := c.Spans()[0]

	assert.Equal(t, sampledContext(10, 1), span.SpanContext)
	assert.Equal(
		t,
		record.SpanContext{
			TraceID:    tracingtest.TraceID(10),
			SpanID:     tracingtest.SpanID(11),
			TraceFlags: record.FlagsSampled,
			Remote:     true,
		},
		span.Parent,
	)
	assert.Equal(t, span.SpanContext, gotSpan)
	assert.Equal(t, baggage.Member{Key: "tenant", Value: "acme"}, gotTnt)
}

func TestHandlerTraceIDHeader(t *testing.T) {
	const (
		header = "X-Trace-Id"
		parent = "00-0000000000000000000000000000000a-000000000000000b-00"
	)

	var (
		opts = []Option{WithTraceIDHeader(header)}

		newTracer = func(s sampler.Sampler) tracing.Tracer {
			return tracing.NewTracer(
				tracing.WithCollector(tracingtest.NewCollector()),
				tracing.WithIDGenerator(tracingtest.NewIDGenerator()),
				tracing.WithSampler(s),
			)
		}
	)

	for _, tt := range []struct {
		name            string
		haveTracer      tracing.Tracer
		haveOpts        []Option
		haveTraceparent string
		want            http.Header
	}{
		{
			name:       "new trace",
			haveTracer: newTracer(sampler.AlwaysOn),
			haveOpts:   opts,
			want:       http.Header{header: {tracingtest.TraceID(1).String()}},
		},
		{
			name:       "not sampled",
			haveTracer: newTracer(sampler.AlwaysOff),
			haveOpts:   opts,
			want:       http.Header{header: {tracingtest.TraceID(1).String()}},
		},
		{
			name:            "invalid parent",
			haveTracer:      newTracer(sampler.AlwaysOn),
			haveOpts:        opts,
			haveTraceparent: "invalid",
			want:            http.Header{header: {tracingtest.TraceID(1).String()}},
		},
		{
			name:            "remote parent",
			haveTracer:      newTracer(sampler.AlwaysOn),
			haveOpts:        opts,
			haveTraceparent: parent,
			want:            http.Header{},
		},
		{
			name:       "noop tracer",
			haveTracer: tracing.NoopTracer,
			haveOpts:   opts,
			want:       http.Header{},
		},
		{
			name:       "disabled by default",
			haveTracer: newTracer(sampler.AlwaysOn),
			want:       http.Header{},
		},
		{
			name:       "filtered",
			haveTracer: newTracer(sampler.AlwaysOn),
			haveOpts: append(
				[]Option{WithFilter(func(*http.Request) bool { return false })},
				opts...,
			),
			want: http.Header{},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var (
				rec = httptest.NewRecorder()
				req = httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
			)

			req.Header.Set("traceparent", tt.haveTraceparent)

			NewHandler(status(http.StatusOK), tt.haveTracer, tt.haveOpts...).ServeHTTP(rec, req)

			assert.Equal(t, tt.want, rec.Header())
		})
	}
}
