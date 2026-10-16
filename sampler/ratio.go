package sampler

import (
	"encoding/binary"
	"math"
)

type ratio struct {
	threshold uint64
}

// Ratio returns a sampler sampling the given fraction of the traces, between
// 0 and 1. The decision is a pure function of the trace ID, so every service
// using the same fraction takes the same decision for a given trace.
//
// Ratio ignores the parent: to honor the decision of the caller, wrap it in
// ParentBased.
func Ratio(fraction float64) Sampler {
	switch {
	case fraction >= 1:
		return AlwaysOn
	case math.IsNaN(fraction), fraction <= 0:
		return AlwaysOff
	}

	return ratio{threshold: uint64(fraction * (1 << 63))}
}

func (r ratio) ShouldSample(p Parameters) Result {
	// The lower 63 bits of the last 8 bytes of the trace ID are uniformly
	// distributed as per the W3C Trace Context randomness requirements.
	var d = Drop

	if binary.BigEndian.Uint64(p.TraceID[8:])>>1 < r.threshold {
		d = RecordAndSample
	}

	return Result{Decision: d, TraceState: p.ParentContext.TraceState}
}
