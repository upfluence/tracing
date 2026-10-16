// Package batch turns a collector receiving batches of spans into a
// collector.Collector. Collect only appends the span to a bounded queue; a
// background goroutine exports the queued spans, either when a full batch is
// available or after a regular interval.
//
// It is meant for backends that export spans over the network, so they do
// not have to handle buffering, timeouts and shutdown themselves.
package batch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/upfluence/tracing/collector"
	"github.com/upfluence/tracing/record"
)

// ErrQueueFull is reported to the error handler when spans were dropped
// because the queue was full, i.e. the backend is slower than the
// application produces spans.
var ErrQueueFull = errors.New("batch: queue full")

// BatchCollector receives batches of finished spans, typically to export
// them to a tracing backend. It is called by a single goroutine at a time.
// The context is canceled after Policy.Timeout.
//
// The spans can be retained but must be treated as read-only.
type BatchCollector interface { //nolint:revive // name given by the API
	Collect(context.Context, []record.Span) error
}

// Policy defines when spans are exported. Zero fields take the value of
// DefaultPolicy.
type Policy struct {
	// MaxSpans is the maximum number of spans of a batch. A batch is
	// exported as soon as this many spans are queued.
	MaxSpans int

	// MaxQueue is the maximum number of queued spans. Spans collected while
	// the queue is full are dropped. It is at least MaxSpans.
	MaxQueue int

	// FlushAfter is the interval at which the queued spans are exported even
	// if there are fewer than MaxSpans of them. A span waits at most this
	// long before being exported, unless the export is slower.
	FlushAfter time.Duration

	// Timeout bounds each call to the BatchCollector.
	Timeout time.Duration
}

// DefaultPolicy is the policy used for the zero fields of a Policy.
var DefaultPolicy = Policy{
	MaxSpans:   512,
	MaxQueue:   2048,
	FlushAfter: 5 * time.Second,
	Timeout:    30 * time.Second,
}

func (p Policy) withDefaults() Policy {
	if p.MaxSpans <= 0 {
		p.MaxSpans = DefaultPolicy.MaxSpans
	}

	if p.MaxQueue <= 0 {
		p.MaxQueue = DefaultPolicy.MaxQueue
	}

	if p.MaxQueue < p.MaxSpans {
		p.MaxQueue = p.MaxSpans
	}

	if p.FlushAfter <= 0 {
		p.FlushAfter = DefaultPolicy.FlushAfter
	}

	if p.Timeout <= 0 {
		p.Timeout = DefaultPolicy.Timeout
	}

	return p
}

type batcher struct {
	bc      BatchCollector
	policy  Policy
	onError func(error)

	mu      sync.Mutex
	queue   []record.Span
	dropped int
	closed  bool

	wake chan struct{}
	stop chan struct{}
	done chan struct{}

	closeOnce sync.Once
	closeErr  error
}

// Option configures the collector.
type Option func(*batcher)

// WithPolicy sets the policy deciding when spans are exported. Default is
// DefaultPolicy.
func WithPolicy(p Policy) Option {
	return func(b *batcher) { b.policy = p }
}

// WithErrorHandler sets the function called with the errors of the
// BatchCollector and with ErrQueueFull when spans were dropped. It is
// called from the background goroutine, never from Collect. Default is to
// print the error with the standard logger.
func WithErrorHandler(fn func(error)) Option {
	return func(b *batcher) { b.onError = fn }
}

// WrapBatchCollector returns a collector queueing the spans and exporting
// them to bc in batches, see Policy.
//
// Closing the collector exports the queued spans, returning the errors of
// the exports, and then closes bc if it implements io.Closer. Spans
// collected after Close are ignored.
func WrapBatchCollector(bc BatchCollector, opts ...Option) collector.Collector {
	var b = batcher{
		bc: bc,
		onError: func(err error) {
			log.Printf("tracing: batch collector: %v", err)
		},
		wake: make(chan struct{}, 1),
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}

	for _, opt := range opts {
		opt(&b)
	}

	b.policy = b.policy.withDefaults()

	go b.run()

	return &b
}

// Collect queues the span, or drops it if the queue is full. It never
// blocks.
func (b *batcher) Collect(s record.Span) {
	b.mu.Lock()

	if b.closed {
		b.mu.Unlock()

		return
	}

	if len(b.queue) >= b.policy.MaxQueue {
		b.dropped++

		b.mu.Unlock()

		return
	}

	b.queue = append(b.queue, s)

	full := len(b.queue) >= b.policy.MaxSpans

	b.mu.Unlock()

	if full {
		select {
		case b.wake <- struct{}{}:
		default:
		}
	}
}

func (b *batcher) Close() error {
	b.closeOnce.Do(func() { b.closeErr = b.close() })

	return b.closeErr
}

func (b *batcher) close() error {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()

	close(b.stop)
	<-b.done

	var errs []error

	for batch := b.take(true); batch != nil; batch = b.take(true) {
		errs = append(errs, b.export(batch))
	}

	errs = append(errs, b.droppedError())

	if c, ok := b.bc.(io.Closer); ok {
		errs = append(errs, c.Close())
	}

	return errors.Join(errs...)
}

func (b *batcher) run() {
	defer close(b.done)

	ticker := time.NewTicker(b.policy.FlushAfter)

	defer ticker.Stop()

	for {
		select {
		case <-b.stop:
			return
		case <-b.wake:
			b.flush(false)
		case <-ticker.C:
			b.flush(true)
		}
	}
}

// flush exports the queued batches, only the full ones unless all is set.
func (b *batcher) flush(all bool) {
	for batch := b.take(all); batch != nil; batch = b.take(all) {
		if err := b.export(batch); err != nil {
			b.onError(err)
		}
	}

	if err := b.droppedError(); err != nil {
		b.onError(err)
	}
}

// take removes up to MaxSpans spans from the queue. It returns nil if the
// queue is empty, or if it does not hold a full batch and all is not set.
func (b *batcher) take(all bool) []record.Span {
	b.mu.Lock()
	defer b.mu.Unlock()

	n := min(len(b.queue), b.policy.MaxSpans)

	if n == 0 || (!all && n < b.policy.MaxSpans) {
		return nil
	}

	batch := slices.Clone(b.queue[:n])

	b.queue = slices.Delete(b.queue, 0, n)

	return batch
}

func (b *batcher) droppedError() error {
	b.mu.Lock()

	n := b.dropped
	b.dropped = 0

	b.mu.Unlock()

	if n == 0 {
		return nil
	}

	return fmt.Errorf("%w: %d spans dropped", ErrQueueFull, n)
}

func (b *batcher) export(batch []record.Span) error {
	ctx, cancel := context.WithTimeout(context.Background(), b.policy.Timeout)

	defer cancel()

	if err := b.bc.Collect(ctx, batch); err != nil {
		return fmt.Errorf("export %d spans: %w", len(batch), err)
	}

	return nil
}
