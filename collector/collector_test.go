package collector

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/upfluence/tracing/record"
)

func TestNoopCollector(t *testing.T) {
	NoopCollector.Collect(record.Span{Name: "foo"})

	assert.NoError(t, NoopCollector.Close())
}
