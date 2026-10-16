package tracingtest

import (
	"encoding/binary"
	"sync/atomic"

	"github.com/upfluence/tracing/record"
)

// TraceID returns the trace ID made of n encoded in its last 8 bytes, the
// other bytes being zero. It is valid as long as n is not 0.
func TraceID(n uint64) record.TraceID {
	var id record.TraceID

	binary.BigEndian.PutUint64(id[8:], n)

	return id
}

// SpanID returns the span ID made of n encoded in its 8 bytes. It is valid
// as long as n is not 0.
func SpanID(n uint64) record.SpanID {
	var id record.SpanID

	binary.BigEndian.PutUint64(id[:], n)

	return id
}

// IDGenerator generates sequential identifiers starting at 1, so that the
// spans of a test are deterministic. Trace IDs and span IDs are counted
// separately: the n-th ones are TraceID(n) and SpanID(n). It is safe for concurrent use and can
// be used with tracing.WithIDGenerator.
type IDGenerator struct {
	traces atomic.Uint64
	spans  atomic.Uint64
}

// NewIDGenerator returns a generator whose first IDs are 1.
func NewIDGenerator() *IDGenerator { return &IDGenerator{} }

// NewTraceID returns the next trace ID.
func (g *IDGenerator) NewTraceID() record.TraceID {
	return TraceID(g.traces.Add(1))
}

// NewSpanID returns the next span ID.
func (g *IDGenerator) NewSpanID() record.SpanID {
	return SpanID(g.spans.Add(1))
}
