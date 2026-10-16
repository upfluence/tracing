package sampler

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/upfluence/tracing/record"
)

func traceIDFromLow(v uint64) record.TraceID {
	var id = record.TraceID{1}

	binary.BigEndian.PutUint64(id[8:], v)

	return id
}

func TestRatio(t *testing.T) {
	for _, tt := range []struct {
		name         string
		haveFraction float64
		haveLow      uint64
		want         Decision
	}{
		{
			name:         "one samples everything",
			haveFraction: 1,
			haveLow:      math.MaxUint64,
			want:         RecordAndSample,
		},
		{
			name:         "above one samples everything",
			haveFraction: 2,
			haveLow:      math.MaxUint64,
			want:         RecordAndSample,
		},
		{
			name:         "zero drops everything",
			haveFraction: 0,
			want:         Drop,
		},
		{
			name:         "negative drops everything",
			haveFraction: -1,
			want:         Drop,
		},
		{
			name:         "NaN drops everything",
			haveFraction: math.NaN(),
			want:         Drop,
		},
		{
			name:         "half samples last value below the threshold",
			haveFraction: 0.5,
			haveLow:      0x7fffffffffffffff,
			want:         RecordAndSample,
		},
		{
			name:         "half drops first value at the threshold",
			haveFraction: 0.5,
			haveLow:      0x8000000000000000,
			want:         Drop,
		},
		{
			name:         "half samples the lowest value",
			haveFraction: 0.5,
			want:         RecordAndSample,
		},
		{
			name:         "half drops the highest value",
			haveFraction: 0.5,
			haveLow:      math.MaxUint64,
			want:         Drop,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Ratio(tt.haveFraction).ShouldSample(
				Parameters{TraceID: traceIDFromLow(tt.haveLow)},
			)

			assert.Equal(t, Result{Decision: tt.want}, got)
		})
	}
}

func TestRatioIgnoresParent(t *testing.T) {
	got := Ratio(0.5).ShouldSample(
		Parameters{
			TraceID: traceIDFromLow(math.MaxUint64),
			ParentContext: record.SpanContext{
				TraceID:    record.TraceID{1},
				SpanID:     record.SpanID{1},
				TraceFlags: record.FlagsSampled,
			},
		},
	)

	assert.Equal(t, Result{Decision: Drop}, got)
}
