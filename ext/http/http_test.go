package http

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
	"github.com/upfluence/tracing/tracingtest"
)

var t0 = time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)

func sampledContext(tid, sid uint64) record.SpanContext {
	return record.SpanContext{
		TraceID:    tracingtest.TraceID(tid),
		SpanID:     tracingtest.SpanID(sid),
		TraceFlags: record.FlagsSampled,
	}
}

func newTestTracer() (tracing.Tracer, *tracingtest.Collector) {
	c := tracingtest.NewCollector()

	return tracing.NewTracer(
		tracing.WithCollector(c),
		tracing.WithClock(tracingtest.NewClock(t0)),
		tracing.WithIDGenerator(tracingtest.NewIDGenerator()),
		tracing.WithSampler(sampler.ParentBased(sampler.AlwaysOn)),
	), c
}

func TestHeaderCarrier(t *testing.T) {
	h := http.Header{}

	h.Add("Tracestate", "a=1")
	h.Add("Tracestate", "b=2")

	c := HeaderCarrier(h)

	assert.Equal(t, "a=1,b=2", c.Get("tracestate"))
	assert.Empty(t, c.Get("missing"))

	c.Set("baggage", "k=v")

	assert.Equal(
		t,
		http.Header{
			"Tracestate": {"a=1", "b=2"},
			"Baggage":    {"k=v"},
		},
		h,
	)
}
