package record

import (
	"encoding/hex"
	"errors"
)

var (
	// ErrInvalidTraceID is returned when a trace ID is not made of 32
	// lowercase hexadecimal characters or only contains zeros.
	ErrInvalidTraceID = errors.New("record: invalid trace ID")

	// ErrInvalidSpanID is returned when a span ID is not made of 16
	// lowercase hexadecimal characters or only contains zeros.
	ErrInvalidSpanID = errors.New("record: invalid span ID")
)

// TraceID uniquely identifies a trace. The zero value is invalid.
type TraceID [16]byte

// ParseTraceID parses the lowercase hexadecimal representation of a trace ID.
func ParseTraceID(s string) (TraceID, error) {
	var id TraceID

	if !decodeLowerHex(id[:], s) || !id.IsValid() {
		return TraceID{}, ErrInvalidTraceID
	}

	return id, nil
}

// IsValid reports whether the trace ID contains at least one non-zero byte.
func (id TraceID) IsValid() bool { return id != TraceID{} }

// String returns the lowercase hexadecimal representation of the trace ID.
func (id TraceID) String() string { return hex.EncodeToString(id[:]) }

// SpanID uniquely identifies a span within a trace. The zero value is
// invalid.
type SpanID [8]byte

// ParseSpanID parses the lowercase hexadecimal representation of a span ID.
func ParseSpanID(s string) (SpanID, error) {
	var id SpanID

	if !decodeLowerHex(id[:], s) || !id.IsValid() {
		return SpanID{}, ErrInvalidSpanID
	}

	return id, nil
}

// IsValid reports whether the span ID contains at least one non-zero byte.
func (id SpanID) IsValid() bool { return id != SpanID{} }

// String returns the lowercase hexadecimal representation of the span ID.
func (id SpanID) String() string { return hex.EncodeToString(id[:]) }

func decodeLowerHex(dst []byte, s string) bool {
	if len(s) != hex.EncodedLen(len(dst)) {
		return false
	}

	for i := range dst {
		hi, okHi := lowerHexValue(s[2*i])
		lo, okLo := lowerHexValue(s[2*i+1])

		if !okHi || !okLo {
			return false
		}

		dst[i] = hi<<4 | lo
	}

	return true
}

func lowerHexValue(c byte) (byte, bool) {
	switch {
	case '0' <= c && c <= '9':
		return c - '0', true
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10, true
	}

	return 0, false
}
