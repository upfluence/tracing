package tracing

import (
	"fmt"
	"sync"

	"github.com/upfluence/tracing/record"
)

const (
	eventException = "exception"
	attrExcMessage = "exception.message"
	attrExcType    = "exception.type"
)

// Span represents an operation of a trace. Spans are safe for concurrent
// use. Once the span has ended, all the methods but Context and IsRecording
// do nothing.
type Span interface {
	// End finishes the span and hands it to the collector. Only the first
	// call has an effect.
	End(...EndOption)

	// IsRecording reports whether the span records the information given to
	// it. It can be used to avoid computing expensive attributes.
	IsRecording() bool

	// Context returns the span context to propagate to child spans.
	Context() record.SpanContext

	SetName(string)

	// SetAttributes sets attributes on the span. Attributes with an empty
	// key or an invalid value are dropped and the last value of a key wins.
	SetAttributes(...record.Attribute)

	// AddEvent records a timestamped event on the span.
	AddEvent(string, ...record.Attribute)

	// RecordError records the error as an event on the span. It does not
	// change the status of the span.
	RecordError(error, ...record.Attribute)

	// SetStatus sets the status of the span. The description is only kept
	// for record.StatusError, record.StatusUnset is ignored and
	// record.StatusOK is final.
	SetStatus(record.StatusCode, string)
}

type nonRecordingSpan struct {
	sc record.SpanContext
}

// NoopSpan is a span recording nothing and carrying an invalid span
// context.
var NoopSpan Span = nonRecordingSpan{}

func (nonRecordingSpan) End(...EndOption)                       {}
func (nonRecordingSpan) IsRecording() bool                      { return false }
func (s nonRecordingSpan) Context() record.SpanContext          { return s.sc }
func (nonRecordingSpan) SetName(string)                         {}
func (nonRecordingSpan) SetAttributes(...record.Attribute)      {}
func (nonRecordingSpan) AddEvent(string, ...record.Attribute)   {}
func (nonRecordingSpan) RecordError(error, ...record.Attribute) {}
func (nonRecordingSpan) SetStatus(record.StatusCode, string)    {}

type recordingSpan struct {
	cfg *config

	mu    sync.Mutex
	ended bool
	data  record.Span
}

func (s *recordingSpan) IsRecording() bool { return true }

func (s *recordingSpan) Context() record.SpanContext {
	return s.data.SpanContext
}

func (s *recordingSpan) End(opts ...EndOption) {
	var eo endOptions

	for _, opt := range opts {
		opt(&eo)
	}

	s.mu.Lock()

	if s.ended {
		s.mu.Unlock()

		return
	}

	s.ended = true

	if eo.endTime.IsZero() {
		eo.endTime = s.cfg.clock.Now()
	}

	s.data.EndTime = eo.endTime

	data := s.data

	s.mu.Unlock()

	s.cfg.collector.Collect(data)
}

func (s *recordingSpan) SetName(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.ended {
		s.data.Name = name
	}
}

func (s *recordingSpan) SetAttributes(attrs ...record.Attribute) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.ended {
		s.data.Attributes = mergeAttributes(s.data.Attributes, attrs...)
	}
}

func (s *recordingSpan) AddEvent(name string, attrs ...record.Attribute) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.addEvent(name, attrs...)
}

func (s *recordingSpan) addEvent(name string, attrs ...record.Attribute) {
	if s.ended {
		return
	}

	s.data.Events = append(
		s.data.Events,
		record.Event{
			Name:       name,
			Time:       s.cfg.clock.Now(),
			Attributes: mergeAttributes(nil, attrs...),
		},
	)
}

func (s *recordingSpan) RecordError(err error, attrs ...record.Attribute) {
	if err == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.addEvent(
		eventException,
		append(
			[]record.Attribute{
				record.String(attrExcMessage, err.Error()),
				record.String(attrExcType, fmt.Sprintf("%T", err)),
			},
			attrs...,
		)...,
	)
}

func (s *recordingSpan) SetStatus(code record.StatusCode, desc string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.ended || s.data.Status.Code == record.StatusOK {
		return
	}

	switch code {
	case record.StatusError:
		s.data.Status = record.Status{Code: code, Description: desc}
	case record.StatusOK:
		s.data.Status = record.Status{Code: code}
	}
}
