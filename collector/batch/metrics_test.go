package batch

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/upfluence/stats"
)

const queuedSpansMetric = "tracing_batch_queued_spans"

type metricValues struct {
	exported     int64
	queueFull    int64
	exportFailed int64
	closed       int64
	queued       int64

	exports map[string]int64
	timed   int64
}

func readMetrics(sc *stats.StaticCollector) metricValues {
	var (
		vs = metricValues{exports: make(map[string]int64)}
		sn = sc.Get()
	)

	for _, c := range sn.Counters {
		switch c.Name {
		case "tracing_batch_exported_spans_total":
			vs.exported = c.Value
		case "tracing_batch_export_total":
			vs.exports[c.Labels["status"]] = c.Value
		case "tracing_batch_dropped_spans_total":
			switch c.Labels["reason"] {
			case "queue_full":
				vs.queueFull = c.Value
			case "export_failed":
				vs.exportFailed = c.Value
			case "closed":
				vs.closed = c.Value
			}
		}
	}

	for _, g := range sn.Gauges {
		if g.Name == queuedSpansMetric {
			vs.queued = g.Value
		}
	}

	for _, h := range sn.Histograms {
		if h.Name == "tracing_batch_export_duration_seconds" {
			vs.timed = h.Value.Count
		}
	}

	return vs
}

func TestMetrics(t *testing.T) {
	for _, tt := range []struct {
		name       string
		haveErr    error
		wantQueued metricValues
		wantClosed metricValues
	}{
		{
			name:       "exported",
			wantQueued: metricValues{queueFull: 1, queued: 2, exports: map[string]int64{}},
			wantClosed: metricValues{
				exported:  3,
				queueFull: 1,
				closed:    1,
				exports:   map[string]int64{"success": 2},
				timed:     2,
			},
		},
		{
			name:       "export failed",
			haveErr:    errors.New("boom"),
			wantQueued: metricValues{queueFull: 1, queued: 2, exports: map[string]int64{}},
			wantClosed: metricValues{
				queueFull:    1,
				exportFailed: 3,
				closed:       1,
				exports:      map[string]int64{"failed": 2},
				timed:        2,
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var (
				sc = stats.NewStaticCollector()
				f  = newFake()
			)

			f.err = tt.haveErr
			f.block = make(chan struct{})

			c := WrapBatchCollector(
				f,
				WithPolicy(Policy{MaxSpans: 2, MaxQueue: 2, FlushAfter: 10 * time.Millisecond}),
				WithErrorHandler(func(error) {}),
				WithScope(
					stats.RootScope(sc).Scope("app", map[string]string{"env": "test"}),
				),
			)

			collect(c, "s1")

			// The worker holds s1 while exporting: the queue is empty again.
			wait(t, f.started)

			collect(c, "s2", "s3", "s4")

			assert.Equal(t, tt.wantQueued, readMetrics(sc))

			close(f.block)

			_ = c.Close()

			collect(c, "s5")

			assert.Equal(t, tt.wantClosed, readMetrics(sc))
		})
	}
}

func TestMetricsAreLabelledByCollector(t *testing.T) {
	var (
		sc    = stats.NewStaticCollector()
		scope = stats.RootScope(sc)
		p     = WithPolicy(Policy{FlushAfter: time.Hour})

		a = WrapBatchCollector(newFake(), p, WithScope(scope))
		b = WrapBatchCollector(newFake(), p, WithScope(scope), WithName("sentry"))
	)

	collect(a, "s1")
	collect(b, "s2", "s3")

	assert.Equal(
		t,
		[]stats.Int64Snapshot{
			{
				Name:   queuedSpansMetric,
				Labels: map[string]string{"collector": "default"},
				Value:  1,
			},
			{
				Name:   queuedSpansMetric,
				Labels: map[string]string{"collector": "sentry"},
				Value:  2,
			},
		},
		sc.Get().Gauges,
	)

	require.NoError(t, a.Close())
	require.NoError(t, b.Close())
}
