package litertlm

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBoundedGate_NilNoOp(t *testing.T) {
	var g *boundedGate
	rel, err := g.acquire(context.Background())
	if err != nil {
		t.Fatalf("nil gate acquire: %v", err)
	}
	rel()
	rel()
}

func TestBoundedGate_ZeroFailFast(t *testing.T) {
	depth := 0
	g := newBoundedGate(&depth)
	ctx := context.Background()

	rel, err := g.acquire(ctx)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if _, acqErr := g.acquire(ctx); !errors.Is(acqErr, ErrBusy) {
		t.Fatalf("second acquire err = %v, want ErrBusy", acqErr)
	}

	// Double release must not panic or drain another caller's slot.
	rel()
	rel()

	rel2, err := g.acquire(ctx)
	if err != nil {
		t.Fatalf("acquire after release: %v", err)
	}
	if _, acqErr := g.acquire(ctx); !errors.Is(acqErr, ErrBusy) {
		t.Fatalf("concurrent acquire on second slot err = %v, want ErrBusy", acqErr)
	}
	rel2()
}

func TestBoundedGate_AlreadyCanceledDoesNotAcquire(t *testing.T) {
	depth := 0
	g := newBoundedGate(&depth)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := g.acquire(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("acquire(canceled) err = %v, want context.Canceled", err)
	}
	rel, err := g.acquire(context.Background())
	if err != nil {
		t.Fatalf("gate should remain idle after canceled acquire: %v", err)
	}
	rel()
}

func TestBoundedGate_BoundedWaitAndCancelFreesSlot(t *testing.T) {
	depth := 1
	g := newBoundedGate(&depth)

	relActive, err := g.acquire(context.Background())
	if err != nil {
		t.Fatalf("active acquire: %v", err)
	}

	waitCtx, cancelWait := context.WithCancel(context.Background())
	waitStarted := make(chan struct{})
	waitDone := make(chan error, 1)
	go func() {
		close(waitStarted)
		rel, acqErr := g.acquire(waitCtx)
		if acqErr == nil {
			rel()
		}
		waitDone <- acqErr
	}()
	<-waitStarted

	// Wait until the queued goroutine has incremented waiting.
	deadline := time.Now().Add(time.Second)
	for g.waiting.Load() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for queued caller to enter waiting state")
		}
		time.Sleep(time.Millisecond)
	}

	// Queue is full (1 active + 1 waiting): third caller fails fast with ErrBusy.
	if _, err := g.acquire(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("overflow acquire err = %v, want ErrBusy", err)
	}

	// Canceling the queued caller returns context.Canceled and frees waiter capacity.
	cancelWait()
	if err := <-waitDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled waiter err = %v, want context.Canceled", err)
	}
	deadline = time.Now().Add(time.Second)
	for g.waiting.Load() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for waiter counter to drop to 0")
		}
		time.Sleep(time.Millisecond)
	}

	// A new waiter can now queue and succeed once the active holder releases.
	nextDone := make(chan error, 1)
	go func() {
		rel, acqErr := g.acquire(context.Background())
		if acqErr == nil {
			rel()
		}
		nextDone <- acqErr
	}()
	deadline = time.Now().Add(time.Second)
	for g.waiting.Load() != 1 {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for replacement waiter")
		}
		time.Sleep(time.Millisecond)
	}
	relActive()
	if err := <-nextDone; err != nil {
		t.Fatalf("replacement waiter err = %v, want nil", err)
	}
}

func TestBoundedGate_ConcurrentStress(t *testing.T) {
	depth := 2
	g := newBoundedGate(&depth)

	var (
		inFlight atomic.Int64
		peak     atomic.Int64
		okCount  atomic.Int64
		wg       sync.WaitGroup
	)
	for range 32 {
		wg.Go(func() {
			rel, err := g.acquire(context.Background())
			if err != nil {
				if !errors.Is(err, ErrBusy) {
					t.Errorf("unexpected acquire error: %v", err)
				}
				return
			}
			cur := inFlight.Add(1)
			for {
				p := peak.Load()
				if cur <= p || peak.CompareAndSwap(p, cur) {
					break
				}
			}
			time.Sleep(2 * time.Millisecond)
			inFlight.Add(-1)
			rel()
			rel()
			okCount.Add(1)
		})
	}
	wg.Wait()
	if peak.Load() > 1 {
		t.Errorf("peak concurrent holders = %d, want <= 1", peak.Load())
	}
	if okCount.Load() == 0 {
		t.Error("expected at least one successful acquisition")
	}
}
