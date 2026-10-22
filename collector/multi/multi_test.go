package multi

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/record"
	"github.com/upfluence/tracing/tracingtest"
)

type closeCollector struct {
	collector.Collector

	err    error
	closed bool
}

func (cc *closeCollector) Close() error {
	cc.closed = true

	return cc.err
}

func TestNewCollector(t *testing.T) {
	c := tracingtest.NewCollector()

	assert.Equal(t, collector.NoopCollector, NewCollector())
	assert.Same(t, c, NewCollector(c))
}

func TestCollect(t *testing.T) {
	var (
		a, b = tracingtest.NewCollector(), tracingtest.NewCollector()

		span = record.Span{Name: "foo"}
	)

	NewCollector(a, b).Collect(span)

	assert.Equal(t, []record.Span{span}, a.Spans())
	assert.Equal(t, []record.Span{span}, b.Spans())
}

func TestClose(t *testing.T) {
	var errA, errB = errors.New("a"), errors.New("b")

	for _, tt := range []struct {
		name     string
		haveErrs []error
		wantErrs []error
	}{
		{
			name:     "no error",
			haveErrs: []error{nil, nil},
		},
		{
			name:     "one error does not prevent closing the others",
			haveErrs: []error{errA, nil},
			wantErrs: []error{errA},
		},
		{
			name:     "all errors are returned",
			haveErrs: []error{errA, errB},
			wantErrs: []error{errA, errB},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var cs []collector.Collector

			for _, err := range tt.haveErrs {
				cs = append(
					cs,
					&closeCollector{Collector: collector.NoopCollector, err: err},
				)
			}

			err := NewCollector(cs...).Close()

			if len(tt.wantErrs) == 0 {
				require.NoError(t, err)
			}

			for _, wantErr := range tt.wantErrs {
				require.ErrorIs(t, err, wantErr)
			}

			for _, c := range cs {
				assert.True(t, c.(*closeCollector).closed)
			}
		})
	}
}
