// Package tracecontext propagates the span context with the W3C Trace
// Context headers, traceparent and tracestate.
package tracecontext

import (
	"context"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/propagation"
	"github.com/upfluence/tracing/record"
)

const (
	traceparentHeader = "traceparent"
	tracestateHeader  = "tracestate"

	supportedVersion = "00"
	traceparentLen   = 55
)

type propagator struct{}

// NewPropagator returns the W3C Trace Context propagator.
func NewPropagator() propagation.Propagator { return propagator{} }

func (propagator) Inject(ctx context.Context, c propagation.Carrier) {
	sc := tracing.SpanContextFromContext(ctx)

	if !sc.IsValid() {
		return
	}

	c.Set(
		traceparentHeader,
		supportedVersion+"-"+sc.TraceID.String()+"-"+sc.SpanID.String()+"-"+
			sc.TraceFlags.String(),
	)

	if sc.TraceState.Len() > 0 {
		c.Set(tracestateHeader, sc.TraceState.String())
	}
}

// Extract reads the traceparent header and, if valid, the tracestate header.
// An invalid tracestate is discarded and does not invalidate the
// traceparent.
func (propagator) Extract(ctx context.Context, c propagation.Carrier) context.Context {
	sc, ok := parseTraceparent(c.Get(traceparentHeader))

	if !ok {
		return ctx
	}

	if ts, err := record.ParseTraceState(c.Get(tracestateHeader)); err == nil {
		sc.TraceState = ts
	}

	return tracing.ContextWithRemoteSpanContext(ctx, sc)
}

// parseTraceparent parses a traceparent header as specified for version 00,
// and for the known fields of higher versions.
func parseTraceparent(s string) (record.SpanContext, bool) {
	if len(s) < traceparentLen || s[2] != '-' || s[35] != '-' || s[52] != '-' {
		return record.SpanContext{}, false
	}

	version, ok := parseHexByte(s[:2])

	if !ok || version == 0xff {
		return record.SpanContext{}, false
	}

	if version == 0 && len(s) != traceparentLen {
		return record.SpanContext{}, false
	}

	if len(s) > traceparentLen && s[traceparentLen] != '-' {
		return record.SpanContext{}, false
	}

	traceID, err := record.ParseTraceID(s[3:35])

	if err != nil {
		return record.SpanContext{}, false
	}

	spanID, err := record.ParseSpanID(s[36:52])

	if err != nil {
		return record.SpanContext{}, false
	}

	flags, ok := parseHexByte(s[53:55])

	if !ok {
		return record.SpanContext{}, false
	}

	return record.SpanContext{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: record.TraceFlags(flags),
	}, true
}

func parseHexByte(s string) (byte, bool) {
	hi, okHi := lowerHexValue(s[0])
	lo, okLo := lowerHexValue(s[1])

	return hi<<4 | lo, okHi && okLo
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
