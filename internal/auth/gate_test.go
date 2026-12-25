// SPDX-License-Identifier: Elastic-2.0

package auth_test

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/auth"
)

func TestGate(t *testing.T) {
	t.Parallel()
	gate := auth.NewGate(2, 3)
	enter := func(ctx context.Context, key string) func() {
		t.Helper()
		leave, err := gate.Enter(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		return leave
	}
	first, second := enter(t.Context(), "ada"), enter(t.Context(), "ada")

	// Of the next requests three wait and the others are turned away at once.
	var mu sync.Mutex
	running, most := 2, 0
	var busy atomic.Int32
	var refused, done sync.WaitGroup
	refused.Add(7)
	for range 10 {
		done.Go(func() {
			leave, err := gate.Enter(t.Context(), "ada")
			if errors.Is(err, auth.ErrBusy) {
				busy.Add(1)
				refused.Done()
				return
			}
			if err != nil {
				t.Error(err)
				return
			}
			defer leave()
			mu.Lock()
			running++
			most = max(most, running)
			mu.Unlock()
			// Another goroutine gets the chance to run while this one holds its slot.
			runtime.Gosched()
			mu.Lock()
			running--
			mu.Unlock()
		})
	}
	refused.Wait()
	// Another key has slots of its own.
	enter(t.Context(), "grace")()

	mu.Lock()
	running = 0
	mu.Unlock()
	first()
	first() // A second call frees nothing.
	second()
	done.Wait()
	if busy.Load() != 7 || most > 2 {
		t.Errorf("%d turned away, %d at once", busy.Load(), most)
	}
}

func TestGateStopsWaitingWhenCanceled(t *testing.T) {
	t.Parallel()
	gate := auth.NewGate(1, 1)
	leave, err := gate.Enter(t.Context(), "ada")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	// Twice, so a request that gave up does not keep its place in the queue.
	for range 2 {
		if _, err := gate.Enter(ctx, "ada"); !errors.Is(err, context.Canceled) {
			t.Errorf("a canceled request: %v", err)
		}
	}
	leave()
	if leave, err = gate.Enter(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
	leave()
}
