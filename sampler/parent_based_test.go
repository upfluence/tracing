package sampler

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/upfluence/tracing/record"
)

type taggedSampler string

func (ts taggedSampler) ShouldSample(Parameters) Result {
	return Result{
		Decision:   RecordOnly,
		Attributes: []record.Attribute{record.String("sampler", string(ts))},
	}
}

func TestParentBased(t *testing.T) {
	var (
		root = taggedSampler("root")

		remoteSampled = record.SpanContext{
			TraceID:    record.TraceID{1},
			SpanID:     record.SpanID{1},
			TraceFlags: record.FlagsSampled,
			Remote:     true,
		}
		remoteNotSampled = record.SpanContext{
			TraceID: record.TraceID{1},
			SpanID:  record.SpanID{1},
			Remote:  true,
		}
		localSampled = record.SpanContext{
			TraceID:    record.TraceID{1},
			SpanID:     record.SpanID{1},
			TraceFlags: record.FlagsSampled,
		}
		localNotSampled = record.SpanContext{
			TraceID: record.TraceID{1},
			SpanID:  record.SpanID{1},
		}

		overrides = []ParentBasedOption{
			WithRemoteSampled(taggedSampler("remote sampled")),
			WithRemoteNotSampled(taggedSampler("remote not sampled")),
			WithLocalSampled(taggedSampler("local sampled")),
			WithLocalNotSampled(taggedSampler("local not sampled")),
		}
	)

	for _, tt := range []struct {
		name       string
		haveParent record.SpanContext
		haveOpts   []ParentBasedOption
		want       Result
	}{
		{
			name: "no parent uses root",
			want: root.ShouldSample(Parameters{}),
		},
		{
			name:       "default remote sampled",
			haveParent: remoteSampled,
			want:       Result{Decision: RecordAndSample},
		},
		{
			name:       "default remote not sampled",
			haveParent: remoteNotSampled,
			want:       Result{Decision: Drop},
		},
		{
			name:       "default local sampled",
			haveParent: localSampled,
			want:       Result{Decision: RecordAndSample},
		},
		{
			name:       "default local not sampled",
			haveParent: localNotSampled,
			want:       Result{Decision: Drop},
		},
		{
			name:       "overridden remote sampled",
			haveParent: remoteSampled,
			haveOpts:   overrides,
			want:       taggedSampler("remote sampled").ShouldSample(Parameters{}),
		},
		{
			name:       "overridden remote not sampled",
			haveParent: remoteNotSampled,
			haveOpts:   overrides,
			want: taggedSampler("remote not sampled").ShouldSample(
				Parameters{},
			),
		},
		{
			name:       "overridden local sampled",
			haveParent: localSampled,
			haveOpts:   overrides,
			want:       taggedSampler("local sampled").ShouldSample(Parameters{}),
		},
		{
			name:       "overridden local not sampled",
			haveParent: localNotSampled,
			haveOpts:   overrides,
			want: taggedSampler("local not sampled").ShouldSample(
				Parameters{},
			),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ParentBased(root, tt.haveOpts...).ShouldSample(
				Parameters{ParentContext: tt.haveParent},
			)

			assert.Equal(t, tt.want, got)
		})
	}
}
