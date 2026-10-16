package record

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTraceFlags(t *testing.T) {
	for _, tt := range []struct {
		name        string
		have        TraceFlags
		haveSampled bool
		want        TraceFlags
		wantString  string
	}{
		{
			name:        "set sampled on empty flags",
			haveSampled: true,
			want:        FlagsSampled,
			wantString:  "01",
		},
		{
			name:       "clear sampled",
			have:       FlagsSampled,
			want:       0,
			wantString: "00",
		},
		{
			name:        "set sampled preserves other flags",
			have:        0x02,
			haveSampled: true,
			want:        0x03,
			wantString:  "03",
		},
		{
			name:       "clear sampled preserves other flags",
			have:       0xff,
			want:       0xfe,
			wantString: "fe",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.have.WithSampled(tt.haveSampled)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.haveSampled, got.IsSampled())
			assert.Equal(t, tt.wantString, got.String())
		})
	}
}

func TestSpanContext(t *testing.T) {
	for _, tt := range []struct {
		name        string
		have        SpanContext
		wantValid   bool
		wantSampled bool
	}{
		{
			name: "zero value",
		},
		{
			name:        "missing span ID",
			have:        SpanContext{TraceID: TraceID{1}, TraceFlags: FlagsSampled},
			wantSampled: true,
		},
		{
			name: "missing trace ID",
			have: SpanContext{SpanID: SpanID{1}},
		},
		{
			name:      "valid not sampled",
			have:      SpanContext{TraceID: TraceID{1}, SpanID: SpanID{1}},
			wantValid: true,
		},
		{
			name: "valid sampled",
			have: SpanContext{
				TraceID:    TraceID{1},
				SpanID:     SpanID{1},
				TraceFlags: FlagsSampled,
			},
			wantValid:   true,
			wantSampled: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantValid, tt.have.IsValid())
			assert.Equal(t, tt.wantSampled, tt.have.IsSampled())
		})
	}
}
