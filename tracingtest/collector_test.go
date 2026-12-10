package tracingtest

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/upfluence/tracing/record"
)

func TestCollectorSpans(t *testing.T) {
	var (
		t0 = time.Date(2026, time.October, 16, 12, 0, 0, 0, time.UTC)
		t1 = t0.Add(time.Second)

		early  = record.Span{Name: "z", StartTime: t0}
		lateA  = record.Span{Name: "a", StartTime: t1}
		lateB  = record.Span{Name: "b", StartTime: t1}
		lateB1 = record.Span{Name: "b", StartTime: t1}
		lateB2 = record.Span{Name: "b", StartTime: t1}
	)

	lateB1.SpanContext.SpanID = record.SpanID{1}
	lateB2.SpanContext.SpanID = record.SpanID{2}

	for _, tt := range []struct {
		name string
		have []record.Span
		want []record.Span
	}{
		{
			name: "empty",
		},
		{
			name: "single span",
			have: []record.Span{early},
			want: []record.Span{early},
		},
		{
			name: "sorted by start time, name and span ID",
			have: []record.Span{lateB2, lateB, lateA, lateB1, early},
			want: []record.Span{early, lateA, lateB, lateB1, lateB2},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := NewCollector()

			for _, s := range tt.have {
				c.Collect(s)
			}

			assert.Equal(t, tt.want, c.Spans())
		})
	}
}

func TestCollectorSpansReturnsCopy(t *testing.T) {
	c := NewCollector()

	c.Collect(record.Span{Name: "foo"})

	c.Spans()[0].Name = "bar"

	assert.Equal(t, "foo", c.Spans()[0].Name)
}

func TestCollectorReset(t *testing.T) {
	c := NewCollector()

	c.Collect(record.Span{Name: "foo"})
	c.Reset()

	assert.Empty(t, c.Spans())
	assert.NoError(t, c.Close())
}

func TestCollectorConcurrentCollect(t *testing.T) {
	var (
		c  = NewCollector()
		wg sync.WaitGroup
	)

	wg.Add(100)

	for range 100 {
		go func() {
			defer wg.Done()

			c.Collect(record.Span{Name: "foo"})
		}()
	}

	wg.Wait()

	assert.Len(t, c.Spans(), 100)
}
