// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrBusy says that enough requests of a key run and wait already.
var ErrBusy = errors.New("too many requests at once")

// Gate bounds how many requests of one key run at the same time, and how many wait for their turn.
// It lives in memory: with several server processes each has its own.
type Gate struct {
	running, waiting int

	mu   sync.Mutex
	keys map[string]*turns
}

type turns struct {
	// slots holds one value per running request.
	slots chan struct{}
	// users counts the running and the waiting requests.
	users int
}

// NewGate returns a Gate that lets running requests per key run and waiting more wait.
func NewGate(running, waiting int) *Gate {
	return &Gate{running: running, waiting: waiting, keys: map[string]*turns{}}
}

// Enter waits until a request of key may run, until ctx ends at the latest. The caller calls leave
// when it is done. ErrBusy comes at once.
func (g *Gate) Enter(ctx context.Context, key string) (leave func(), err error) {
	g.mu.Lock()
	t, ok := g.keys[key]
	if !ok {
		t = &turns{slots: make(chan struct{}, g.running)}
		g.keys[key] = t
	}
	if t.users >= g.running+g.waiting {
		g.mu.Unlock()
		return nil, ErrBusy
	}
	t.users++
	g.mu.Unlock()

	select {
	case t.slots <- struct{}{}:
		return sync.OnceFunc(func() {
			<-t.slots
			g.drop(key, t)
		}), nil
	case <-ctx.Done():
		g.drop(key, t)
		return nil, fmt.Errorf("wait for a turn: %w", ctx.Err())
	}
}

// drop forgets a key that nobody uses, so the map holds only the keys with requests.
func (g *Gate) drop(key string, t *turns) {
	g.mu.Lock()
	defer g.mu.Unlock()
	t.users--
	if t.users == 0 {
		delete(g.keys, key)
	}
}
