package sampler

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/upfluence/tracing/record"
)

func TestEntryPoint(t *testing.T) {
	var (
		delegate = taggedSampler("delegate")

		ts, _ = record.ParseTraceState("a=1")

		parent = record.SpanContext{
			TraceID:    record.TraceID{1},
			SpanID:     record.SpanID{1},
			TraceState: ts,
		}
	)

	for _, tt := range []struct {
		name     string
		haveOpts []EntryPointOption
		have     Parameters
		want     Result
	}{
		{
			name: "server root is delegated",
			have: Parameters{Kind: record.KindServer},
			want: delegate.ShouldSample(Parameters{}),
		},
		{
			name: "consumer root is delegated",
			have: Parameters{Kind: record.KindConsumer},
			want: delegate.ShouldSample(Parameters{}),
		},
		{
			name: "client root is dropped",
			have: Parameters{Kind: record.KindClient},
			want: Result{Decision: Drop},
		},
		{
			name: "producer root is dropped",
			have: Parameters{Kind: record.KindProducer},
			want: Result{Decision: Drop},
		},
		{
			name: "internal root is dropped",
			have: Parameters{Kind: record.KindInternal},
			want: Result{Decision: Drop},
		},
		{
			name: "span with a parent is delegated",
			have: Parameters{Kind: record.KindClient, ParentContext: parent},
			want: delegate.ShouldSample(Parameters{}),
		},
		{
			name:     "custom kinds",
			haveOpts: []EntryPointOption{WithEntryPointKinds(record.KindProducer)},
			have:     Parameters{Kind: record.KindProducer},
			want:     delegate.ShouldSample(Parameters{}),
		},
		{
			name:     "custom kinds replace the default ones",
			haveOpts: []EntryPointOption{WithEntryPointKinds(record.KindProducer)},
			have:     Parameters{Kind: record.KindServer},
			want:     Result{Decision: Drop},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(
				t,
				tt.want,
				EntryPoint(delegate, tt.haveOpts...).ShouldSample(tt.have),
			)
		})
	}
}
