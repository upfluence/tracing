package stats

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/upfluence/stats"

	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/tracingtest"
)

type closeCollector struct {
	collector.Collector

	err error
}

func (cc closeCollector) Close() error { return cc.err }

func TestCollect(t *testing.T) {
	var (
		sc = stats.NewStaticCollector()
		tc = tracingtest.NewCollector()
		c  = NewCollector(
			tc,
			stats.RootScope(sc).Scope("app", map[string]string{"env": "test"}),
		)

		spans = []record.Span{{Name: "bar"}, {Name: "foo"}}
	)

	for _, s := range spans {
		c.Collect(s)
	}

	assert.Equal(t, spans, tc.Spans())
	assert.Equal(
		t,
		stats.Snapshot{
			Counters: []stats.Int64Snapshot{
				{
					Name:   "tracing_spans_collected_total",
					Labels: map[string]string{},
					Value:  2,
				},
			},
		},
		sc.Get(),
	)
}

func TestClose(t *testing.T) {
	errBoom := errors.New("boom")

	c := NewCollector(
		closeCollector{Collector: collector.NoopCollector, err: errBoom},
		stats.NoopScope,
	)

	assert.Equal(t, errBoom, c.Close())
}
