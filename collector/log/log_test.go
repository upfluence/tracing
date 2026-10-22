package log

import (
	"bytes"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/upfluence/log"
	logrecord "github.com/upfluence/log/record"

	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/tracingtest"
)

var t0 = time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)

type logged struct {
	Level   logrecord.Level
	Message string
	Fields  []logrecord.Field
}

type captureSink struct {
	records []logged
}

func (cs *captureSink) Log(r logrecord.Record) error {
	var b bytes.Buffer

	r.WriteFormatted(&b)

	cs.records = append(
		cs.records,
		logged{Level: r.Level(), Message: b.String(), Fields: r.Fields()},
	)

	return nil
}

func TestCollect(t *testing.T) {
	for _, tt := range []struct {
		name     string
		haveSpan record.Span
		haveOpts []Option
		want     logged
	}{
		{
			name: "root span",
			haveSpan: record.Span{
				Name: "root",
				SpanContext: record.SpanContext{
					TraceID: tracingtest.TraceID(1),
					SpanID:  tracingtest.SpanID(1),
				},
				StartTime: t0,
				EndTime:   t0.Add(250 * time.Millisecond),
			},
			want: logged{
				Level:   logrecord.Debug,
				Message: `span "root" finished`,
				Fields: []logrecord.Field{
					logrecord.StringField{Key: "tracing.name", Value: "root"},
					logrecord.StringField{
						Key:   "tracing.trace_id",
						Value: "00000000000000000000000000000001",
					},
					logrecord.StringField{
						Key:   "tracing.span_id",
						Value: "0000000000000001",
					},
					logrecord.StringField{Key: "tracing.kind", Value: "internal"},
					logrecord.StringField{Key: "tracing.status", Value: "unset"},
					logrecord.StringField{Key: "tracing.duration", Value: "250ms"},
				},
			},
		},
		{
			name: "full span with a custom level",
			haveSpan: record.Span{
				Name: "fetch",
				Kind: record.KindClient,
				SpanContext: record.SpanContext{
					TraceID: tracingtest.TraceID(1),
					SpanID:  tracingtest.SpanID(2),
				},
				Parent: record.SpanContext{
					TraceID: tracingtest.TraceID(1),
					SpanID:  tracingtest.SpanID(1),
				},
				StartTime: t0,
				EndTime:   t0.Add(1500 * time.Millisecond),
				Attributes: []record.Attribute{
					record.String("a", "1"),
					record.Int64("b", 2),
					record.Bool("c", true),
					record.Float64("d", 0.5),
				},
				Status: record.Status{Code: record.StatusError, Description: "boom"},
				Scope:  "shopify",
			},
			haveOpts: []Option{WithLevel(logrecord.Info)},
			want: logged{
				Level:   logrecord.Info,
				Message: `span "fetch" finished`,
				Fields: []logrecord.Field{
					logrecord.StringField{Key: "tracing.name", Value: "fetch"},
					logrecord.StringField{
						Key:   "tracing.trace_id",
						Value: "00000000000000000000000000000001",
					},
					logrecord.StringField{
						Key:   "tracing.span_id",
						Value: "0000000000000002",
					},
					logrecord.StringField{
						Key:   "tracing.parent_span_id",
						Value: "0000000000000001",
					},
					logrecord.StringField{Key: "tracing.kind", Value: "client"},
					logrecord.StringField{Key: "tracing.status", Value: "error"},
					logrecord.StringField{
						Key:   "tracing.status_description",
						Value: "boom",
					},
					logrecord.StringField{Key: "tracing.duration", Value: "1.5s"},
					logrecord.StringField{Key: "tracing.scope", Value: "shopify"},
					logrecord.StringField{Key: "tracing.attributes.a", Value: "1"},
					logrecord.Int64Field{Key: "tracing.attributes.b", Value: 2},
					logrecord.BoolField{Key: "tracing.attributes.c", Value: true},
					logrecord.Float64Field{Key: "tracing.attributes.d", Value: 0.5},
				},
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var s = &captureSink{}

			c := NewCollector(log.NewLogger(log.WithSink(s)), tt.haveOpts...)

			c.Collect(tt.haveSpan)

			require.NoError(t, c.Close())
			assert.Equal(t, []logged{tt.want}, s.records)
		})
	}
}
