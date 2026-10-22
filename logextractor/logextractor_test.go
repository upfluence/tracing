package logextractor

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/upfluence/log"
	logrecord "github.com/upfluence/log/record"

	"github.com/upfluence/tracing"
	"github.com/upfluence/tracing/baggage"
	"github.com/upfluence/tracing/record"
)

var (
	spanContext = record.SpanContext{
		TraceID: record.TraceID{15: 0xab},
		SpanID:  record.SpanID{7: 0xcd},
	}

	traceFields = []logrecord.Field{
		logrecord.StringField{
			Key:   "tracing.trace_id",
			Value: "000000000000000000000000000000ab",
		},
		logrecord.StringField{Key: "tracing.span_id", Value: "00000000000000cd"},
	}
)

func buildContext(t *testing.T, withSpan bool, ms ...baggage.Member) context.Context {
	t.Helper()

	ctx := context.Background()

	if withSpan {
		ctx = tracing.ContextWithRemoteSpanContext(ctx, spanContext)
	}

	b, err := baggage.NewBaggage(ms...)

	require.NoError(t, err)

	return baggage.ContextWith(ctx, b)
}

func TestExtract(t *testing.T) {
	var members = []baggage.Member{
		{Key: "tenant", Value: "acme"},
		{Key: "secret", Value: "hunter2"},
	}

	for _, tt := range []struct {
		name        string
		haveSpan    bool
		haveMembers []baggage.Member
		haveOpts    []Option
		want        []logrecord.Field
	}{
		{
			name: "no span",
		},
		{
			name:     "span",
			haveSpan: true,
			want:     traceFields,
		},
		{
			name:        "baggage is not logged by default",
			haveSpan:    true,
			haveMembers: members,
			want:        traceFields,
		},
		{
			name:        "listed baggage keys",
			haveSpan:    true,
			haveMembers: members,
			haveOpts:    []Option{WithBaggageKeys("tenant", "missing")},
			want: append(
				[]logrecord.Field{traceFields[0], traceFields[1]},
				logrecord.StringField{Key: "tracing.baggage.tenant", Value: "acme"},
			),
		},
		{
			name:        "baggage without span",
			haveMembers: members,
			haveOpts:    []Option{WithBaggageKeys("tenant")},
			want: []logrecord.Field{
				logrecord.StringField{Key: "tracing.baggage.tenant", Value: "acme"},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := NewExtractor(tt.haveOpts...).Extract(
				buildContext(t, tt.haveSpan, tt.haveMembers...),
				logrecord.Info,
			)

			assert.Equal(t, tt.want, got)
		})
	}
}

type captureSink struct {
	fields []logrecord.Field
}

func (cs *captureSink) Log(r logrecord.Record) error {
	cs.fields = append(cs.fields, r.Fields()...)

	return nil
}

func TestLogger(t *testing.T) {
	var (
		s = &captureSink{}

		l = log.NewLogger(
			log.WithSink(s),
			log.WithContextExtractor(NewExtractor()),
		)
	)

	l.WithContext(buildContext(t, true)).Info("foo")

	assert.Equal(t, traceFields, s.fields)
}
