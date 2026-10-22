package tracecontext

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/propagation"
	"github.com/upfluence/tracing/record"
)

const validTraceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

var validContext = record.SpanContext{
	TraceID: record.TraceID{
		0x4b, 0xf9, 0x2f, 0x35, 0x77, 0xb3, 0x4d, 0xa6,
		0xa3, 0xce, 0x92, 0x9d, 0x0e, 0x0e, 0x47, 0x36,
	},
	SpanID:     record.SpanID{0x00, 0xf0, 0x67, 0xaa, 0x0b, 0xa9, 0x02, 0xb7},
	TraceFlags: record.FlagsSampled,
}

func TestParseTraceparent(t *testing.T) {
	notSampled := validContext

	notSampled.TraceFlags = 0

	unknownFlags := validContext

	unknownFlags.TraceFlags = 0x03

	for _, tt := range []struct {
		name   string
		have   string
		want   record.SpanContext
		wantOK bool
	}{
		{
			name:   "specification example",
			have:   validTraceparent,
			want:   validContext,
			wantOK: true,
		},
		{
			name:   "not sampled",
			have:   "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00",
			want:   notSampled,
			wantOK: true,
		},
		{
			name:   "unknown flags are preserved",
			have:   "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-03",
			want:   unknownFlags,
			wantOK: true,
		},
		{
			name:   "future version with additional fields",
			have:   "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-what",
			want:   validContext,
			wantOK: true,
		},
		{
			name:   "future version without additional fields",
			have:   "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
			want:   validContext,
			wantOK: true,
		},
		{
			name: "empty",
		},
		{
			name: "too short",
			have: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-0",
		},
		{
			name: "forbidden version",
			have: "ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		},
		{
			name: "version 00 with additional fields",
			have: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-what",
		},
		{
			name: "future version with additional data not separated",
			have: "01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01what",
		},
		{
			name: "uppercase version",
			have: "0A-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		},
		{
			name: "uppercase trace ID",
			have: "00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01",
		},
		{
			name: "zero trace ID",
			have: "00-00000000000000000000000000000000-00f067aa0ba902b7-01",
		},
		{
			name: "zero span ID",
			have: "00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01",
		},
		{
			name: "non hexadecimal flags",
			have: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-0g",
		},
		{
			name: "wrong separator",
			have: "00_4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseTraceparent(tt.have)

			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestExtract(t *testing.T) {
	ts, err := record.ParseTraceState("rojo=00f067aa0ba902b7,congo=t61rcWkgMzE")

	require.NoError(t, err)

	withState := validContext

	withState.TraceState = ts

	for _, tt := range []struct {
		name string
		have propagation.MapCarrier
		want record.SpanContext
	}{
		{
			name: "no header",
			have: propagation.MapCarrier{},
		},
		{
			name: "invalid traceparent ignores tracestate",
			have: propagation.MapCarrier{
				"traceparent": "garbage",
				"tracestate":  "rojo=1",
			},
		},
		{
			name: "traceparent only",
			have: propagation.MapCarrier{"traceparent": validTraceparent},
			want: validContext,
		},
		{
			name: "traceparent and tracestate",
			have: propagation.MapCarrier{
				"traceparent": validTraceparent,
				"tracestate":  "rojo=00f067aa0ba902b7,congo=t61rcWkgMzE",
			},
			want: withState,
		},
		{
			name: "invalid tracestate is discarded",
			have: propagation.MapCarrier{
				"traceparent": validTraceparent,
				"tracestate":  "Not Valid",
			},
			want: validContext,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewPropagator().Extract(context.Background(), tt.have)

			want := tt.want
			want.Remote = want.IsValid()

			assert.Equal(t, want, tracing.SpanContextFromContext(ctx))
		})
	}
}

func TestInject(t *testing.T) {
	ts, err := record.ParseTraceState("rojo=00f067aa0ba902b7,congo=t61rcWkgMzE")

	require.NoError(t, err)

	withState := validContext

	withState.TraceState = ts

	for _, tt := range []struct {
		name string
		have record.SpanContext
		want propagation.MapCarrier
	}{
		{
			name: "invalid span context",
			want: propagation.MapCarrier{},
		},
		{
			name: "traceparent only",
			have: validContext,
			want: propagation.MapCarrier{"traceparent": validTraceparent},
		},
		{
			name: "traceparent and tracestate",
			have: withState,
			want: propagation.MapCarrier{
				"traceparent": validTraceparent,
				"tracestate":  "rojo=00f067aa0ba902b7,congo=t61rcWkgMzE",
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var (
				carrier = propagation.MapCarrier{}
				ctx     = tracing.ContextWithRemoteSpanContext(
					context.Background(),
					tt.have,
				)
			)

			NewPropagator().Inject(ctx, carrier)

			assert.Equal(t, tt.want, carrier)
		})
	}
}
