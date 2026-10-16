// Package tracingtest provides helpers to test code emitting spans.
package tracingtest

import (
	"bytes"
	"cmp"
	"slices"
	"strings"
	"sync"

	"github.com/upfluence/tracing/record"
)

// Collector is a collector.Collector keeping all the collected spans in
// memory. It is safe for concurrent use.
type Collector struct {
	mu    sync.Mutex
	spans []record.Span
}

// NewCollector returns an empty in-memory collector.
func NewCollector() *Collector { return &Collector{} }

// Collect stores the span.
func (c *Collector) Collect(s record.Span) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.spans = append(c.spans, s)
}

// Close does nothing.
func (c *Collector) Close() error { return nil }

// Spans returns a copy of the collected spans, sorted by start time, then by
// name and finally by span ID so that the result is deterministic whatever
// the order in which spans ended.
func (c *Collector) Spans() []record.Span {
	c.mu.Lock()
	defer c.mu.Unlock()

	spans := slices.Clone(c.spans)

	slices.SortStableFunc(spans, compareSpans)

	return spans
}

// Reset discards all the collected spans.
func (c *Collector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.spans = nil
}

func compareSpans(x, y record.Span) int {
	if c := x.StartTime.Compare(y.StartTime); c != 0 {
		return c
	}

	if c := strings.Compare(x.Name, y.Name); c != 0 {
		return c
	}

	return cmp.Or(
		bytes.Compare(x.SpanContext.SpanID[:], y.SpanContext.SpanID[:]),
	)
}
