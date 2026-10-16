package tracing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/tracingtest"
)

func TestSpan(t *testing.T) {
	for _, tt := range []struct {
		name string
		do   func(Span, *tracingtest.Clock)
		want func(*record.Span)
	}{
		{
			name: "no change",
			do:   func(Span, *tracingtest.Clock) {},
			want: func(*record.Span) {},
		},
		{
			name: "set name",
			do:   func(s Span, _ *tracingtest.Clock) { s.SetName("bar") },
			want: func(s *record.Span) { s.Name = "bar" },
		},
		{
			name: "set attributes",
			do: func(s Span, _ *tracingtest.Clock) {
				s.SetAttributes(
					record.String("a", "1"),
					record.Attribute{},
					record.String("a", "2"),
					record.Int("b", 3),
				)
			},
			want: func(s *record.Span) {
				s.Attributes = []record.Attribute{
					record.String("a", "2"),
					record.Int("b", 3),
				}
			},
		},
		{
			name: "add event",
			do: func(s Span, clk *tracingtest.Clock) {
				clk.Advance(time.Second)

				s.AddEvent("evt", record.String("k", "v"), record.Attribute{})
			},
			want: func(s *record.Span) {
				s.Events = []record.Event{
					{
						Name:       "evt",
						Time:       t0.Add(time.Second),
						Attributes: []record.Attribute{record.String("k", "v")},
					},
				}
			},
		},
		{
			name: "record error",
			do: func(s Span, _ *tracingtest.Clock) {
				s.RecordError(errors.New("boom"), record.Bool("retry", true))
			},
			want: func(s *record.Span) {
				s.Events = []record.Event{
					{
						Name: "exception",
						Time: t0,
						Attributes: []record.Attribute{
							record.String("exception.message", "boom"),
							record.String(
								"exception.type",
								"*errors.errorString",
							),
							record.Bool("retry", true),
						},
					},
				}
			},
		},
		{
			name: "record nil error",
			do:   func(s Span, _ *tracingtest.Clock) { s.RecordError(nil) },
			want: func(*record.Span) {},
		},
		{
			name: "status error",
			do: func(s Span, _ *tracingtest.Clock) {
				s.SetStatus(record.StatusError, "nope")
			},
			want: func(s *record.Span) {
				s.Status = record.Status{
					Code:        record.StatusError,
					Description: "nope",
				}
			},
		},
		{
			name: "status ok drops the description",
			do: func(s Span, _ *tracingtest.Clock) {
				s.SetStatus(record.StatusError, "nope")
				s.SetStatus(record.StatusOK, "ignored")
			},
			want: func(s *record.Span) {
				s.Status = record.Status{Code: record.StatusOK}
			},
		},
		{
			name: "status ok is final",
			do: func(s Span, _ *tracingtest.Clock) {
				s.SetStatus(record.StatusOK, "")
				s.SetStatus(record.StatusError, "nope")
			},
			want: func(s *record.Span) {
				s.Status = record.Status{Code: record.StatusOK}
			},
		},
		{
			name: "status unset is ignored",
			do: func(s Span, _ *tracingtest.Clock) {
				s.SetStatus(record.StatusError, "nope")
				s.SetStatus(record.StatusUnset, "")
			},
			want: func(s *record.Span) {
				s.Status = record.Status{
					Code:        record.StatusError,
					Description: "nope",
				}
			},
		},
		{
			name: "calls after end are ignored",
			do: func(s Span, clk *tracingtest.Clock) {
				s.End()

				clk.Advance(time.Second)

				s.SetName("bar")
				s.SetAttributes(record.String("a", "1"))
				s.AddEvent("evt")
				s.RecordError(errors.New("boom"))
				s.SetStatus(record.StatusError, "nope")
				s.End()
			},
			want: func(s *record.Span) { s.EndTime = t0 },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tr, c, clk := newTestTracer()

			_, s := tr.Start(context.Background(), "foo")

			tt.do(s, clk)

			want := record.Span{
				Name:        "foo",
				SpanContext: sampledContext(1, 1),
				StartTime:   t0,
				EndTime:     clk.Now(),
				Resource:    resource,
			}

			tt.want(&want)

			s.End()

			require.Len(t, c.Spans(), 1)
			assert.Equal(t, want, c.Spans()[0])
		})
	}
}

func TestNoopSpan(t *testing.T) {
	NoopSpan.SetName("foo")
	NoopSpan.SetAttributes(record.String("a", "1"))
	NoopSpan.AddEvent("evt")
	NoopSpan.RecordError(errors.New("boom"))
	NoopSpan.SetStatus(record.StatusError, "nope")
	NoopSpan.End()

	assert.False(t, NoopSpan.IsRecording())
	assert.Equal(t, record.SpanContext{}, NoopSpan.Context())
}
