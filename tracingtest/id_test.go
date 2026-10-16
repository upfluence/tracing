package tracingtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/upfluence/tracing/record"
)

func TestIDs(t *testing.T) {
	assert.Equal(t, record.TraceID{14: 1, 15: 2}, TraceID(258))
	assert.Equal(t, record.SpanID{6: 1, 7: 2}, SpanID(258))
}

func TestIDGenerator(t *testing.T) {
	g := NewIDGenerator()

	assert.Equal(t, record.TraceID{15: 1}, g.NewTraceID())
	assert.Equal(t, record.TraceID{15: 2}, g.NewTraceID())

	assert.Equal(t, record.SpanID{7: 1}, g.NewSpanID())
	assert.Equal(t, record.SpanID{7: 2}, g.NewSpanID())
}

func TestClock(t *testing.T) {
	var (
		t0  = time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)
		clk = NewClock(t0)
	)

	assert.Equal(t, t0, clk.Now())

	clk.Advance(time.Second)

	assert.Equal(t, t0.Add(time.Second), clk.Now())

	clk.Set(t0)

	assert.Equal(t, t0, clk.Now())
}
