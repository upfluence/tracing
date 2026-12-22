package tracing

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/upfluence/stats"

	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
	"github.com/upfluence/tracing/tracingtest"
)

func TestWithStatsScope(t *testing.T) {
	decision := func(decision, kind string) stats.Int64Snapshot {
		return stats.Int64Snapshot{
			Name: "tracing_sampling_decisions_total",
			Labels: map[string]string{
				"decision": decision,
				"parent":   "none", //nolint:goconst // unrelated to the span names
				"kind":     kind,
			},
			Value: 1,
		}
	}

	collected := func(v int64) stats.Int64Snapshot {
		return stats.Int64Snapshot{
			Name:   "tracing_spans_collected_total",
			Labels: map[string]string{},
			Value:  v,
		}
	}

	for _, tt := range []struct {
		name     string
		haveOpts func(stats.Scope) []TracerOption
		want     stats.Snapshot
	}{
		{
			name: "default sampler",
			haveOpts: func(s stats.Scope) []TracerOption {
				return []TracerOption{
					WithCollector(tracingtest.NewCollector()),
					WithStatsScope(s),
				}
			},
			want: stats.Snapshot{
				Counters: []stats.Int64Snapshot{
					decision("drop", "internal"),
					decision("record_and_sample", "server"),
					collected(1),
				},
			},
		},
		{
			name: "given before the sampler and the collector",
			haveOpts: func(s stats.Scope) []TracerOption {
				return []TracerOption{
					WithStatsScope(s),
					WithSampler(sampler.AlwaysOn),
					WithCollector(tracingtest.NewCollector()),
				}
			},
			want: stats.Snapshot{
				Counters: []stats.Int64Snapshot{
					decision("record_and_sample", "internal"),
					decision("record_and_sample", "server"),
					collected(2),
				},
			},
		},
		{
			name: "no collector",
			haveOpts: func(s stats.Scope) []TracerOption {
				return []TracerOption{WithStatsScope(s)}
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var (
				sc = stats.NewStaticCollector()
				tr = NewTracer(tt.haveOpts(
					stats.RootScope(sc).Scope("app", map[string]string{"env": "test"}),
				)...)
			)

			for _, k := range []record.Kind{record.KindServer, record.KindInternal} {
				_, span := tr.Tracer("child").Start(
					context.Background(),
					"span",
					WithKind(k),
				)

				span.End()
			}

			assert.Equal(t, tt.want, sc.Get())
		})
	}
}
