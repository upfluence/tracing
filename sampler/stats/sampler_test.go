package stats

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/upfluence/stats"

	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
)

type fixedSampler sampler.Result

func (fs fixedSampler) ShouldSample(sampler.Parameters) sampler.Result {
	return sampler.Result(fs)
}

func TestNewSampler(t *testing.T) {
	var (
		local = record.SpanContext{
			TraceID: record.TraceID{1},
			SpanID:  record.SpanID{1},
		}

		remote = record.SpanContext{
			TraceID: record.TraceID{1},
			SpanID:  record.SpanID{1},
			Remote:  true,
		}
	)

	for _, tt := range []struct {
		name         string
		haveDecision sampler.Decision
		haveParent   record.SpanContext
		haveKind     record.Kind
		wantLabels   map[string]string
	}{
		{
			name:         "dropped root span",
			haveDecision: sampler.Drop,
			haveKind:     record.KindInternal,
			wantLabels: map[string]string{
				decisionLabel: "drop",
				parentLabel:   "none",
				kindLabel:     "internal",
			},
		},
		{
			name:         "recorded child of a local span",
			haveDecision: sampler.RecordOnly,
			haveParent:   local,
			haveKind:     record.KindClient,
			wantLabels: map[string]string{
				decisionLabel: "record_only",
				parentLabel:   "local",
				kindLabel:     "client",
			},
		},
		{
			name:         "sampled child of a remote span",
			haveDecision: sampler.RecordAndSample,
			haveParent:   remote,
			haveKind:     record.KindServer,
			wantLabels: map[string]string{
				decisionLabel: "record_and_sample",
				parentLabel:   "remote",
				kindLabel:     "server",
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var (
				sc = stats.NewStaticCollector()

				want = sampler.Result{
					Decision:   tt.haveDecision,
					Attributes: []record.Attribute{record.String("foo", "bar")},
				}

				s = NewSampler(
					fixedSampler(want),
					stats.RootScope(sc).Scope("app", map[string]string{"env": "test"}),
				)
				p = sampler.Parameters{
					ParentContext: tt.haveParent,
					Kind:          tt.haveKind,
				}
			)

			assert.Equal(t, want, s.ShouldSample(p))
			assert.Equal(t, want, s.ShouldSample(p))

			assert.Equal(
				t,
				stats.Snapshot{
					Counters: []stats.Int64Snapshot{
						{
							Name:   "tracing_sampling_decisions_total",
							Labels: tt.wantLabels,
							Value:  2,
						},
					},
				},
				sc.Get(),
			)
		})
	}
}
