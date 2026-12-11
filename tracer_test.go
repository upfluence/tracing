package tracing

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/sampler"
	"github.com/upfluence/tracing/tracingtest"
)

var (
	t0 = time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)

	resource = []record.Attribute{record.String("service.name", "svc")}
)

func sampledContext(tid, sid uint64) record.SpanContext {
	return record.SpanContext{
		TraceID:    tracingtest.TraceID(tid),
		SpanID:     tracingtest.SpanID(sid),
		TraceFlags: record.FlagsSampled,
	}
}

func newTestTracer(
	opts ...TracerOption,
) (Tracer, *tracingtest.Collector, *tracingtest.Clock) {
	var (
		c   = tracingtest.NewCollector()
		clk = tracingtest.NewClock(t0)
	)

	return NewTracer(
		append(
			[]TracerOption{
				WithCollector(c),
				WithClock(clk),
				WithIDGenerator(tracingtest.NewIDGenerator()),
				// Records every root span, DefaultSampler is covered by
				// TestDefaultSampler.
				WithSampler(sampler.ParentBased(sampler.AlwaysOn)),
				WithResource(resource...),
			},
			opts...,
		)...,
	), c, clk
}

type fixedSampler struct {
	result sampler.Result
}

func (fs fixedSampler) ShouldSample(sampler.Parameters) sampler.Result {
	return fs.result
}

func TestStart(t *testing.T) {
	var (
		bg = context.Background()

		ts, err = record.ParseTraceState("foo=bar")

		remote = record.SpanContext{
			TraceID:    tracingtest.TraceID(9),
			SpanID:     tracingtest.SpanID(9),
			TraceFlags: record.FlagsSampled,
			TraceState: ts,
			Remote:     true,
		}
		local = record.SpanContext{
			TraceID:    remote.TraceID,
			SpanID:     remote.SpanID,
			TraceFlags: remote.TraceFlags,
			TraceState: ts,
		}

		link = record.Link{
			SpanContext: sampledContext(7, 7),
			Attributes:  []record.Attribute{record.String("l", "1")},
		}
		earlier = t0.Add(-time.Hour)
	)

	require.NoError(t, err)

	for _, tt := range []struct {
		name string
		do   func(Tracer, *tracingtest.Clock)
		want []record.Span
	}{
		{
			name: "root span",
			do: func(tr Tracer, clk *tracingtest.Clock) {
				_, s := tr.Start(bg, "root")

				clk.Advance(time.Second)
				s.End()
			},
			want: []record.Span{
				{
					Name:        "root",
					SpanContext: sampledContext(1, 1),
					StartTime:   t0,
					EndTime:     t0.Add(time.Second),
					Resource:    resource,
				},
			},
		},
		{
			name: "child span",
			do: func(tr Tracer, clk *tracingtest.Clock) {
				ctx, p := tr.Start(bg, "parent")
				_, c := tr.Start(ctx, "child")

				clk.Advance(time.Second)
				c.End()
				p.End()
			},
			want: []record.Span{
				{
					Name:        "child",
					SpanContext: sampledContext(1, 2),
					Parent:      sampledContext(1, 1),
					StartTime:   t0,
					EndTime:     t0.Add(time.Second),
					Resource:    resource,
				},
				{
					Name:        "parent",
					SpanContext: sampledContext(1, 1),
					StartTime:   t0,
					EndTime:     t0.Add(time.Second),
					Resource:    resource,
				},
			},
		},
		{
			name: "new root ignores the parent",
			do: func(tr Tracer, _ *tracingtest.Clock) {
				ctx, p := tr.Start(bg, "parent")
				_, o := tr.Start(ctx, "other", WithNewRoot())

				o.End()
				p.End()
			},
			want: []record.Span{
				{
					Name:        "other",
					SpanContext: sampledContext(2, 2),
					StartTime:   t0,
					EndTime:     t0,
					Resource:    resource,
				},
				{
					Name:        "parent",
					SpanContext: sampledContext(1, 1),
					StartTime:   t0,
					EndTime:     t0,
					Resource:    resource,
				},
			},
		},
		{
			name: "remote parent",
			do: func(tr Tracer, _ *tracingtest.Clock) {
				_, s := tr.Start(
					ContextWithRemoteSpanContext(bg, local),
					"server",
					WithKind(record.KindServer),
				)

				s.End()
			},
			want: []record.Span{
				{
					Name: "server",
					Kind: record.KindServer,
					SpanContext: record.SpanContext{
						TraceID:    tracingtest.TraceID(9),
						SpanID:     tracingtest.SpanID(1),
						TraceFlags: record.FlagsSampled,
						TraceState: ts,
					},
					Parent:    remote,
					StartTime: t0,
					EndTime:   t0,
					Resource:  resource,
				},
			},
		},
		{
			name: "span options",
			do: func(tr Tracer, _ *tracingtest.Clock) {
				_, s := tr.Start(
					bg,
					"client",
					WithKind(record.KindClient),
					WithAttributes(record.String("a", "1")),
					WithLinks(link),
					WithStartTime(earlier),
				)

				s.End(WithEndTime(t0.Add(time.Minute)))
			},
			want: []record.Span{
				{
					Name:        "client",
					Kind:        record.KindClient,
					SpanContext: sampledContext(1, 1),
					StartTime:   earlier,
					EndTime:     t0.Add(time.Minute),
					Attributes:  []record.Attribute{record.String("a", "1")},
					Links:       []record.Link{link},
					Resource:    resource,
				},
			},
		},
		{
			name: "invalid attributes are dropped and the last value wins",
			do: func(tr Tracer, _ *tracingtest.Clock) {
				_, s := tr.Start(
					bg,
					"foo",
					WithAttributes(
						record.String("k", "a"),
						record.Attribute{},
						record.String("k", "b"),
					),
				)

				s.End()
			},
			want: []record.Span{
				{
					Name:        "foo",
					SpanContext: sampledContext(1, 1),
					StartTime:   t0,
					EndTime:     t0,
					Attributes:  []record.Attribute{record.String("k", "b")},
					Resource:    resource,
				},
			},
		},
		{
			name: "child tracers",
			do: func(tr Tracer, _ *tracingtest.Clock) {
				ct := tr.Tracer("shopify", record.String("a", "1")).Tracer(
					"orders",
					record.String("b", "2"),
				)

				_, s := ct.Start(
					bg,
					"fetch",
					WithAttributes(record.String("a", "3")),
				)

				s.End()
			},
			want: []record.Span{
				{
					Name:        "fetch",
					SpanContext: sampledContext(1, 1),
					StartTime:   t0,
					EndTime:     t0,
					Attributes: []record.Attribute{
						record.String("a", "3"),
						record.String("b", "2"),
					},
					Scope:    "shopify.orders",
					Resource: resource,
				},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tr, c, clk := newTestTracer()

			tt.do(tr, clk)

			assert.Equal(t, tt.want, c.Spans())
		})
	}
}

func TestStartSamplingDecisions(t *testing.T) {
	var (
		bg = context.Background()

		recordOnly = fixedSampler{
			result: sampler.Result{
				Decision:   sampler.RecordOnly,
				Attributes: []record.Attribute{record.String("s", "1")},
			},
		}
	)

	for _, tt := range []struct {
		name          string
		haveSampler   sampler.Sampler
		wantContext   record.SpanContext
		wantRecording bool
		wantSpans     []record.Span
	}{
		{
			name:        "dropped",
			haveSampler: sampler.AlwaysOff,
			wantContext: record.SpanContext{
				TraceID: tracingtest.TraceID(1),
				SpanID:  tracingtest.SpanID(1),
			},
		},
		{
			name:        "record only",
			haveSampler: recordOnly,
			wantContext: record.SpanContext{
				TraceID: tracingtest.TraceID(1),
				SpanID:  tracingtest.SpanID(1),
			},
			wantRecording: true,
			wantSpans: []record.Span{
				{
					Name: "foo",
					SpanContext: record.SpanContext{
						TraceID: tracingtest.TraceID(1),
						SpanID:  tracingtest.SpanID(1),
					},
					StartTime:  t0,
					EndTime:    t0,
					Attributes: []record.Attribute{record.String("s", "1")},
					Resource:   resource,
				},
			},
		},
		{
			name:          "sampled",
			haveSampler:   sampler.AlwaysOn,
			wantContext:   sampledContext(1, 1),
			wantRecording: true,
			wantSpans: []record.Span{
				{
					Name:        "foo",
					SpanContext: sampledContext(1, 1),
					StartTime:   t0,
					EndTime:     t0,
					Resource:    resource,
				},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tr, c, _ := newTestTracer(WithSampler(tt.haveSampler))

			ctx, s := tr.Start(bg, "foo")

			s.SetAttributes(record.String("ignored", "if not recording"))

			assert.Equal(t, tt.wantContext, s.Context())
			assert.Equal(t, tt.wantRecording, s.IsRecording())
			assert.Equal(t, tt.wantContext, SpanContextFromContext(ctx))

			s.End()

			if tt.wantSpans != nil {
				tt.wantSpans[0].Attributes = append(
					tt.wantSpans[0].Attributes,
					record.String("ignored", "if not recording"),
				)
			}

			assert.Equal(t, tt.wantSpans, c.Spans())
		})
	}
}

func TestDefaultSampler(t *testing.T) {
	var bg = context.Background()

	for _, tt := range []struct {
		name          string
		haveParent    record.SpanContext
		haveOpts      []SpanOption
		wantRecording bool
		wantSampled   bool
	}{
		{
			name:          "server root",
			haveOpts:      []SpanOption{WithKind(record.KindServer)},
			wantRecording: true,
			wantSampled:   true,
		},
		{
			name:          "consumer root",
			haveOpts:      []SpanOption{WithKind(record.KindConsumer)},
			wantRecording: true,
			wantSampled:   true,
		},
		{
			name:     "client root",
			haveOpts: []SpanOption{WithKind(record.KindClient)},
		},
		{
			name: "internal root",
		},
		{
			name:          "client span with a sampled remote parent",
			haveParent:    sampledContext(10, 11),
			haveOpts:      []SpanOption{WithKind(record.KindClient)},
			wantRecording: true,
			wantSampled:   true,
		},
		{
			name: "server span with a remote parent not sampled",
			haveParent: record.SpanContext{
				TraceID: tracingtest.TraceID(10),
				SpanID:  tracingtest.SpanID(11),
			},
			haveOpts: []SpanOption{WithKind(record.KindServer)},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tr, c, _ := newTestTracer(WithSampler(DefaultSampler))

			ctx := bg

			if tt.haveParent.IsValid() {
				ctx = ContextWithRemoteSpanContext(ctx, tt.haveParent)
			}

			ctx, s := tr.Start(ctx, "foo", tt.haveOpts...)
			_, child := tr.Start(ctx, "child")

			child.End()
			s.End()

			assert.Equal(t, tt.wantRecording, s.IsRecording())
			assert.Equal(t, tt.wantSampled, s.Context().IsSampled())
			assert.Equal(t, tt.wantRecording, child.IsRecording())
			assert.Len(t, c.Spans(), map[bool]int{true: 2, false: 0}[tt.wantRecording])
		})
	}
}

func TestNoopTracer(t *testing.T) {
	parent := sampledContext(1, 1)

	for _, tt := range []struct {
		name     string
		haveOpts []SpanOption
		want     record.SpanContext
	}{
		{
			name: "propagates the parent",
			want: parent,
		},
		{
			name:     "new root",
			haveOpts: []SpanOption{WithNewRoot()},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tr := NewTracer()

			assert.Equal(t, NoopTracer, tr)
			assert.Equal(t, NoopTracer, tr.Tracer("foo"))

			ctx := ContextWithRemoteSpanContext(context.Background(), parent)

			_, s := tr.Start(ctx, "foo", tt.haveOpts...)

			wantContext := tt.want
			wantContext.Remote = tt.want.IsValid()

			assert.False(t, s.IsRecording())
			assert.Equal(t, wantContext, s.Context())
		})
	}
}
