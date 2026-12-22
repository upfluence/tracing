// Package sampler defines the strategies deciding whether a span is recorded
// and sampled when it starts.
package sampler

import (
	"strconv"

	"github.com/upfluence/tracing/record"
)

// Decision is the outcome of a sampler.
type Decision uint8

const (
	// Drop discards the span: it is neither recorded nor sampled. It still
	// carries a span context so that propagation keeps working.
	Drop Decision = iota

	// RecordOnly records the span, it is handed to the collector, but the
	// sampled flag is not set on the span context so downstream services
	// will not sample the trace.
	RecordOnly

	// RecordAndSample records the span and sets the sampled flag on the span
	// context.
	RecordAndSample
)

// IsRecording reports whether the span has to be recorded.
func (d Decision) IsRecording() bool { return d != Drop }

// IsSampled reports whether the sampled flag has to be set.
func (d Decision) IsSampled() bool { return d == RecordAndSample }

// String returns the name of the decision.
func (d Decision) String() string {
	switch d {
	case Drop:
		return "drop"
	case RecordOnly:
		return "record_only"
	case RecordAndSample:
		return "record_and_sample"
	}

	return "Decision(" + strconv.Itoa(int(d)) + ")"
}

// Parameters holds the information available to a sampler when a span
// starts.
type Parameters struct {
	// ParentContext is the span context of the parent span. It is invalid
	// for root spans.
	ParentContext record.SpanContext

	TraceID    record.TraceID
	Name       string
	Kind       record.Kind
	Attributes []record.Attribute
	Links      []record.Link
}

// Result is the outcome of a sampler.
type Result struct {
	Decision Decision

	// Attributes are added to the span when it is recorded.
	Attributes []record.Attribute

	// TraceState is the trace state of the new span context. Samplers that
	// do not modify it must return the one of the parent.
	TraceState record.TraceState
}

// Sampler decides whether a span is recorded and sampled. Implementations
// must be safe for concurrent use.
type Sampler interface {
	ShouldSample(Parameters) Result
}

type constant Decision

func (c constant) ShouldSample(p Parameters) Result {
	return Result{Decision: Decision(c), TraceState: p.ParentContext.TraceState}
}

var (
	// AlwaysOn samples every span.
	AlwaysOn Sampler = constant(RecordAndSample)

	// AlwaysOff drops every span.
	AlwaysOff Sampler = constant(Drop)
)
