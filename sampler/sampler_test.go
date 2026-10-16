package sampler

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing/record"
)

func TestDecision(t *testing.T) {
	for _, tt := range []struct {
		name          string
		have          Decision
		wantRecording bool
		wantSampled   bool
	}{
		{name: "drop", have: Drop},
		{name: "record only", have: RecordOnly, wantRecording: true},
		{
			name:          "record and sample",
			have:          RecordAndSample,
			wantRecording: true,
			wantSampled:   true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantRecording, tt.have.IsRecording())
			assert.Equal(t, tt.wantSampled, tt.have.IsSampled())
		})
	}
}

func TestConstantSamplers(t *testing.T) {
	ts, err := record.ParseTraceState("foo=bar")

	require.NoError(t, err)

	var p = Parameters{
		ParentContext: record.SpanContext{
			TraceID:    record.TraceID{1},
			SpanID:     record.SpanID{1},
			TraceState: ts,
		},
	}

	for _, tt := range []struct {
		name string
		have Sampler
		want Result
	}{
		{
			name: "always on",
			have: AlwaysOn,
			want: Result{Decision: RecordAndSample, TraceState: ts},
		},
		{
			name: "always off",
			have: AlwaysOff,
			want: Result{Decision: Drop, TraceState: ts},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.have.ShouldSample(p))
		})
	}
}
