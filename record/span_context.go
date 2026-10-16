package record

import "encoding/hex"

// TraceFlags holds the W3C Trace Context trace flags.
type TraceFlags byte

// FlagsSampled is set when the caller may have recorded the trace.
const FlagsSampled TraceFlags = 0x01

// IsSampled reports whether the sampled flag is set.
func (f TraceFlags) IsSampled() bool { return f&FlagsSampled == FlagsSampled }

// WithSampled returns a copy of the flags with the sampled flag set or
// cleared.
func (f TraceFlags) WithSampled(sampled bool) TraceFlags {
	if sampled {
		return f | FlagsSampled
	}

	return f &^ FlagsSampled
}

// String returns the two characters lowercase hexadecimal representation of
// the flags.
func (f TraceFlags) String() string { return hex.EncodeToString([]byte{byte(f)}) }

// SpanContext is the part of a span that is propagated to child spans and
// across process boundaries.
type SpanContext struct {
	TraceID    TraceID
	SpanID     SpanID
	TraceFlags TraceFlags
	TraceState TraceState

	// Remote reports whether the span context was propagated from a remote
	// parent.
	Remote bool
}

// IsValid reports whether both the trace ID and the span ID are valid.
func (sc SpanContext) IsValid() bool {
	return sc.TraceID.IsValid() && sc.SpanID.IsValid()
}

// IsSampled reports whether the sampled flag is set.
func (sc SpanContext) IsSampled() bool { return sc.TraceFlags.IsSampled() }
