// Package multi fans spans out to several collectors.
package multi

import (
	"errors"
	"slices"

	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/record"
)

type multiCollector []collector.Collector

// NewCollector returns a collector forwarding every span to all the given collectors,
// in order. Closing it closes all of them.
func NewCollector(cs ...collector.Collector) collector.Collector {
	switch len(cs) {
	case 0:
		return collector.NoopCollector
	case 1:
		return cs[0]
	}

	return multiCollector(slices.Clone(cs))
}

func (mc multiCollector) Collect(s record.Span) {
	for _, c := range mc {
		c.Collect(s)
	}
}

func (mc multiCollector) Close() error {
	var errs []error

	for _, c := range mc {
		errs = append(errs, c.Close())
	}

	return errors.Join(errs...)
}
