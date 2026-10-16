package record

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseTraceID(t *testing.T) {
	for _, tt := range []struct {
		name    string
		have    string
		want    TraceID
		wantErr error
	}{
		{
			name: "valid",
			have: "4bf92f3577b34da6a3ce929d0e0e4736",
			want: TraceID{
				0x4b, 0xf9, 0x2f, 0x35, 0x77, 0xb3, 0x4d, 0xa6,
				0xa3, 0xce, 0x92, 0x9d, 0x0e, 0x0e, 0x47, 0x36,
			},
		},
		{
			name:    "all zeros",
			have:    "00000000000000000000000000000000",
			wantErr: ErrInvalidTraceID,
		},
		{
			name:    "uppercase",
			have:    "4BF92F3577B34DA6A3CE929D0E0E4736",
			wantErr: ErrInvalidTraceID,
		},
		{
			name:    "too short",
			have:    "4bf92f3577b34da6a3ce929d0e0e473",
			wantErr: ErrInvalidTraceID,
		},
		{
			name:    "too long",
			have:    "4bf92f3577b34da6a3ce929d0e0e47360",
			wantErr: ErrInvalidTraceID,
		},
		{
			name:    "not hexadecimal",
			have:    "4bf92f3577b34da6a3ce929d0e0e473g",
			wantErr: ErrInvalidTraceID,
		},
		{
			name:    "empty",
			wantErr: ErrInvalidTraceID,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTraceID(tt.have)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseSpanID(t *testing.T) {
	for _, tt := range []struct {
		name    string
		have    string
		want    SpanID
		wantErr error
	}{
		{
			name: "valid",
			have: "00f067aa0ba902b7",
			want: SpanID{0x00, 0xf0, 0x67, 0xaa, 0x0b, 0xa9, 0x02, 0xb7},
		},
		{
			name:    "all zeros",
			have:    "0000000000000000",
			wantErr: ErrInvalidSpanID,
		},
		{
			name:    "uppercase",
			have:    "00F067AA0BA902B7",
			wantErr: ErrInvalidSpanID,
		},
		{
			name:    "wrong length",
			have:    "00f067aa0ba902b",
			wantErr: ErrInvalidSpanID,
		},
		{
			name:    "not hexadecimal",
			have:    "00f067aa0ba902bz",
			wantErr: ErrInvalidSpanID,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSpanID(tt.have)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIDString(t *testing.T) {
	var (
		traceID = TraceID{
			0x4b, 0xf9, 0x2f, 0x35, 0x77, 0xb3, 0x4d, 0xa6,
			0xa3, 0xce, 0x92, 0x9d, 0x0e, 0x0e, 0x47, 0x36,
		}
		spanID = SpanID{0x00, 0xf0, 0x67, 0xaa, 0x0b, 0xa9, 0x02, 0xb7}
	)

	assert.Equal(t, "4bf92f3577b34da6a3ce929d0e0e4736", traceID.String())
	assert.Equal(t, "00f067aa0ba902b7", spanID.String())
	assert.Equal(t, "00000000000000000000000000000000", TraceID{}.String())
	assert.Equal(t, "0000000000000000", SpanID{}.String())
}
