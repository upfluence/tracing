package http

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/baggage"
	"github.com/upfluence/tracing/record"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}

func roundTrip(req *http.Request, rt http.RoundTripper) error {
	resp, err := rt.RoundTrip(req)

	if resp != nil {
		_ = resp.Body.Close()
	}

	return err
}

func respond(code int) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: code, Body: http.NoBody}, nil
	}
}

func TestTransport(t *testing.T) {
	var (
		errBoom = errors.New("boom")

		attrs = []record.Attribute{
			record.String("http.request.method", "GET"),
			record.String("url.scheme", "http"),
			record.String("server.address", "example.com"),
			record.Int("server.port", 8080),
			record.String("url.path", "/orders"),
		}
	)

	for _, tt := range []struct {
		name       string
		haveRT     http.RoundTripper
		haveOpts   []Option
		wantErr    error
		wantName   string
		wantAttrs  []record.Attribute
		wantEvents []record.Event
		wantStatus record.Status
	}{
		{
			name:     "success",
			haveRT:   respond(http.StatusOK),
			wantName: "GET",
			wantAttrs: append(
				append([]record.Attribute{}, attrs...),
				record.Int("http.response.status_code", 200),
			),
		},
		{
			name:     "client error",
			haveRT:   respond(http.StatusNotFound),
			wantName: "GET",
			wantAttrs: append(
				append([]record.Attribute{}, attrs...),
				record.Int("http.response.status_code", 404),
			),
			wantStatus: record.Status{
				Code:        record.StatusError,
				Description: "Not Found",
			},
		},
		{
			name: "transport error",
			haveRT: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errBoom
			}),
			wantErr:   errBoom,
			wantName:  "GET",
			wantAttrs: attrs,
			wantEvents: []record.Event{
				{
					Name: "exception",
					Time: t0,
					Attributes: []record.Attribute{
						record.String("exception.message", "boom"),
						record.String("exception.type", "*errors.errorString"),
					},
				},
			},
			wantStatus: record.Status{
				Code:        record.StatusError,
				Description: "boom",
			},
		},
		{
			name:   "custom span name",
			haveRT: respond(http.StatusOK),
			haveOpts: []Option{
				WithSpanNameFormatter(func(*http.Request) string { return "fetch" }),
			},
			wantName: "fetch",
			wantAttrs: append(
				append([]record.Attribute{}, attrs...),
				record.Int("http.response.status_code", 200),
			),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tr, c := newTestTracer()

			ctx, parent := tr.Start(context.Background(), "parent")

			req, err := http.NewRequestWithContext(
				ctx,
				http.MethodGet,
				"http://user:pass@example.com:8080/orders?secret=1",
				nil,
			)

			require.NoError(t, err)

			err = roundTrip(req, NewTransport(tt.haveRT, tr, tt.haveOpts...))

			require.ErrorIs(t, err, tt.wantErr)

			assert.Equal(
				t,
				[]record.Span{
					{
						Name:        tt.wantName,
						Kind:        record.KindClient,
						SpanContext: sampledContext(1, 2),
						Parent:      parent.Context(),
						StartTime:   t0,
						EndTime:     t0,
						Attributes:  tt.wantAttrs,
						Events:      tt.wantEvents,
						Status:      tt.wantStatus,
					},
				},
				c.Spans(),
			)
		})
	}
}

func TestTransportInjection(t *testing.T) {
	var (
		tr, _ = newTestTracer()

		got *http.Request
	)

	b, err := baggage.NewBaggage(baggage.Member{Key: "tenant", Value: "acme"})

	require.NoError(t, err)

	ctx, _ := tr.Start(baggage.ContextWith(context.Background(), b), "parent")

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"http://example.com/",
		nil,
	)

	require.NoError(t, err)

	req.Header = nil

	err = roundTrip(req, NewTransport(
		roundTripFunc(func(r *http.Request) (*http.Response, error) {
			got = r

			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
		}),
		tr,
	))

	require.NoError(t, err)

	assert.Nil(t, req.Header)
	assert.Equal(
		t,
		http.Header{
			"Traceparent": {"00-00000000000000000000000000000001-0000000000000002-01"},
			"Baggage":     {"tenant=acme"},
		},
		got.Header,
	)
	assert.Equal(
		t,
		sampledContext(1, 2),
		tracing.SpanContextFromContext(got.Context()),
	)
}
