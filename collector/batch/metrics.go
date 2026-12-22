package batch

import (
	"context"
	"io"

	"github.com/upfluence/stats"

	"github.com/upfluence/tracing/record"
)

func droppedCounter(s stats.Scope, reason string) stats.Counter {
	return s.CounterVector(
		"dropped_spans_total",
		[]string{"reason"},
	).WithLabels(reason)
}

// queueMetrics holds the metrics only known by the batcher, the ones of the
// exports are recorded by instrumentedCollector.
type queueMetrics struct {
	queued stats.Gauge
	full   stats.Counter
	closed stats.Counter
}

func newQueueMetrics(s stats.Scope) queueMetrics {
	return queueMetrics{
		queued: s.Gauge("queued_spans"),
		full:   droppedCounter(s, "queue_full"),
		closed: droppedCounter(s, "closed"),
	}
}

type instrumentedCollector struct {
	bc BatchCollector

	instrument stats.Instrument
	exported   stats.Counter
	failed     stats.Counter
}

func instrumentCollector(bc BatchCollector, s stats.Scope) BatchCollector {
	return &instrumentedCollector{
		bc: bc,
		instrument: stats.NewInstrument(
			s,
			"export",
			stats.DisableStartedCounter(),
		),
		exported: s.Counter("exported_spans_total"),
		failed:   droppedCounter(s, "export_failed"),
	}
}

func (ic *instrumentedCollector) Collect(ctx context.Context, ss []record.Span) error {
	err := ic.instrument.Exec(
		func() error { return ic.bc.Collect(ctx, ss) },
	)

	if err != nil {
		ic.failed.Add(int64(len(ss)))

		return err //nolint:wrapcheck // wrapped by the batcher
	}

	ic.exported.Add(int64(len(ss)))

	return nil
}

func (ic *instrumentedCollector) Close() error {
	if c, ok := ic.bc.(io.Closer); ok {
		return c.Close() //nolint:wrapcheck // returned as is, as without metrics
	}

	return nil
}
