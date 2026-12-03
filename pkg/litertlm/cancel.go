package litertlm

import (
	"context"
	"sync"
)

// runCancellable runs work in a goroutine and waits for either work to
// complete or ctx to be cancelled. On ctx cancellation, whichever finishes
// later cleans up any successfully produced handle via cleanup; the caller
// receives ctx.Err() promptly.
//
// When ctx is nil or non-cancellable (ctx.Done() == nil), work runs
// synchronously on the calling goroutine with zero extra allocations.
func runCancellable[T any](
	ctx context.Context,
	work func() (T, error),
	cleanup func(T),
) (T, error) {
	var zero T
	if ctx == nil || ctx.Done() == nil {
		return work()
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}

	type res struct {
		v   T
		err error
	}
	var (
		mu        sync.Mutex
		abandoned bool
	)
	done := make(chan res, 1)
	go func() {
		v, err := work()
		mu.Lock()
		wasAbandoned := abandoned
		mu.Unlock()
		if wasAbandoned {
			if err == nil && cleanup != nil {
				cleanup(v)
			}
			return
		}
		done <- res{v: v, err: err}
	}()

	select {
	case <-ctx.Done():
		mu.Lock()
		abandoned = true
		mu.Unlock()
		select {
		case r := <-done:
			if r.err == nil && cleanup != nil {
				cleanup(r.v)
			}
		default:
		}
		return zero, ctx.Err()
	case r := <-done:
		return r.v, r.err
	}
}
