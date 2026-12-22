// Package stats measures the spans handed to a collector.
package stats

import (
	"github.com/upfluence/stats"

	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/record"
)

type statsCollector struct {
	collector.Collector

	collected stats.Counter
}

// NewCollector returns a collector forwarding the spans to c and counting
// them in the tracing_spans_collected_total counter. It is registered in the
// root scope of scope, without its namespace and tags, to have the same name
// in every application.
func NewCollector(c collector.Collector, scope stats.Scope) collector.Collector {
	return &statsCollector{
		Collector: c,
		collected: scope.RootScope().Scope("tracing", nil).Counter(
			"spans_collected_total",
		),
	}
}

func (sc *statsCollector) Collect(s record.Span) {
	sc.collected.Inc()
	sc.Collector.Collect(s)
}
