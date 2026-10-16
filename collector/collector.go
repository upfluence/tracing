// Package collector defines the interface implemented by tracing backends to
// receive finished spans.
package collector

import (
	"io"

	"github.com/upfluence/tracing/record"
)

// Collector receives the spans once they are finished. Implementations
// typically buffer the spans and export them to a tracing backend such as
// Tempo, Jaeger or any OTLP compatible endpoint.
type Collector interface {
	io.Closer

	// Collect receives a finished span. It is called on the goroutine that
	// ended the span and must not block: implementations that export spans
	// over the network must buffer them or drop them.
	//
	// The span may be shared with other collectors, its slices must be
	// treated as read-only.
	Collect(record.Span)
}

type noopCollector struct{}

func (noopCollector) Collect(record.Span) {}
func (noopCollector) Close() error        { return nil }

// NoopCollector is a collector that discards all spans.
var NoopCollector Collector = noopCollector{}
