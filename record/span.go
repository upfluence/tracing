package record

import (
	"strconv"
	"time"
)

// Kind describes the relationship between a span, its parent and its
// children. The zero value is KindInternal, the default kind of a span.
type Kind uint8

const (
	KindInternal Kind = iota
	KindServer
	KindClient
	KindProducer
	KindConsumer
)

// String returns the name of the kind.
func (k Kind) String() string {
	switch k {
	case KindInternal:
		return "internal"
	case KindServer:
		return "server"
	case KindClient:
		return "client"
	case KindProducer:
		return "producer"
	case KindConsumer:
		return "consumer"
	}

	return "Kind(" + strconv.Itoa(int(k)) + ")"
}

// StatusCode is the status of the operation represented by a span. The zero
// value is StatusUnset.
type StatusCode uint8

const (
	StatusUnset StatusCode = iota
	StatusError
	StatusOK
)

// String returns the name of the status code.
func (c StatusCode) String() string {
	switch c {
	case StatusUnset:
		return "unset"
	case StatusError:
		return "error"
	case StatusOK:
		return "ok"
	}

	return "StatusCode(" + strconv.Itoa(int(c)) + ")"
}

// Status is the status of a span. Description is only meaningful when Code
// is StatusError.
type Status struct {
	Code        StatusCode
	Description string
}

// Event is a timestamped annotation of a span.
type Event struct {
	Name       string
	Time       time.Time
	Attributes []Attribute
}

// Link associates a span with another span, from the same trace or not.
type Link struct {
	SpanContext SpanContext
	Attributes  []Attribute
}

// Span is the immutable representation of a finished span handed to
// collectors. A collector may retain it but must treat it, and the slices it
// holds, as read-only since it can be shared with other collectors.
type Span struct {
	Name        string
	Kind        Kind
	SpanContext SpanContext

	// Parent is the span context of the parent span. It is invalid for root
	// spans.
	Parent SpanContext

	StartTime time.Time
	EndTime   time.Time

	Attributes []Attribute
	Events     []Event
	Links      []Link
	Status     Status

	// Scope is the name of the tracer that created the span.
	Scope string

	// Resource describes the entity producing the span, e.g. the service
	// name and version.
	Resource []Attribute
}

// Duration returns the time elapsed between the start and the end of the
// span.
func (s Span) Duration() time.Duration { return s.EndTime.Sub(s.StartTime) }
