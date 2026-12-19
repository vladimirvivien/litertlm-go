package litertlm

import (
	"context"
	"sync"
	"sync/atomic"
)

// boundedGate serializes inference slots and enforces a cap on waiting callers.
// A nil *boundedGate is a no-op so clients created without WithMaxQueueDepth
// preserve unbounded concurrent access to the underlying engine.
type boundedGate struct {
	sem     chan struct{}
	waiting atomic.Int64
	limit   int64
}

func newBoundedGate(maxQueueDepth *int) *boundedGate {
	if maxQueueDepth == nil {
		return nil
	}
	return &boundedGate{
		sem:   make(chan struct{}, 1),
		limit: int64(*maxQueueDepth),
	}
}

func (g *boundedGate) acquire(ctx context.Context) (func(), error) {
	if g == nil {
		return func() {}, nil
	}
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	// Fast path: take the execution slot without touching the waiter counter.
	select {
	case g.sem <- struct{}{}:
		return g.releaseOnce(), nil
	default:
	}

	if g.limit <= 0 {
		return nil, ErrBusy
	}
	if g.waiting.Add(1) > g.limit {
		g.waiting.Add(-1)
		return nil, ErrBusy
	}
	defer g.waiting.Add(-1)

	var done <-chan struct{}
	if ctx != nil {
		done = ctx.Done()
	}
	select {
	case g.sem <- struct{}{}:
		return g.releaseOnce(), nil
	case <-done:
		return nil, ctx.Err()
	}
}

func (g *boundedGate) releaseOnce() func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			<-g.sem
		})
	}
}
