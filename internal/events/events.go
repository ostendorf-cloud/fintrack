// SPDX-License-Identifier: Elastic-2.0

// Package events tells the open pages that something changed. A change is announced with
// PostgreSQL NOTIFY in the transaction that makes it, so every pod hears of it.
package events

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

const channel = "cashflut_events"

// Announce tells a person and the members of their household that something changed. It reaches the
// listeners when the transaction of q commits. q must be a transaction of that person.
func Announce(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	people := []uuid.UUID{userID}
	household, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "household"})
	switch {
	case err == nil:
		members, err := q.ListMembers(ctx, household.ID)
		if err != nil {
			return fmt.Errorf("list the members: %w", err)
		}
		for _, m := range members {
			if m.UserID != userID {
				people = append(people, m.UserID)
			}
		}
	case !db.IsNoRows(err):
		return fmt.Errorf("find the household: %w", err)
	}
	for _, id := range people {
		if err := q.Notify(ctx, sqlcgen.NotifyParams{Channel: channel, Payload: id.String()}); err != nil {
			return fmt.Errorf("announce a change: %w", err)
		}
	}
	return nil
}

// Tell tells one person, and nobody else of their household, that something of theirs changed. It
// reaches the listeners when the transaction of q commits.
func Tell(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	if err := q.Notify(ctx, sqlcgen.NotifyParams{Channel: channel, Payload: userID.String()}); err != nil {
		return fmt.Errorf("announce a change: %w", err)
	}
	return nil
}

// Bus hands the changes of the database to the subscribers of this process.
type Bus struct {
	pool   *pgxpool.Pool
	logger *slog.Logger

	mu     sync.Mutex
	subs   map[chan struct{}]uuid.UUID
	closed bool
}

// NewBus builds a bus. Run must be running for events to arrive.
func NewBus(pool *pgxpool.Pool, logger *slog.Logger) *Bus {
	return &Bus{pool: pool, logger: logger, subs: map[chan struct{}]uuid.UUID{}}
}

// Subscribe returns a signal for the changes of one person until ctx ends. A busy subscriber
// misses a repeated signal, never the fact that something changed.
func (b *Bus) Subscribe(ctx context.Context, userID uuid.UUID) <-chan struct{} {
	ch := make(chan struct{}, 1)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		close(ch)
		return ch
	}
	b.subs[ch] = userID
	context.AfterFunc(ctx, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
	})
	return ch
}

func (b *Bus) send(match func(uuid.UUID) bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch, id := range b.subs {
		if !match(id) {
			continue
		}
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Run listens until ctx ends and then closes every subscription. After a lost connection every
// subscriber is signaled, because an announcement may be lost.
func (b *Bus) Run(ctx context.Context) {
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.closed = true
		for ch := range b.subs {
			delete(b.subs, ch)
			close(ch)
		}
	}()
	for ctx.Err() == nil {
		if err := b.listen(ctx); err != nil && ctx.Err() == nil {
			b.logger.WarnContext(ctx, "listening for changes failed", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		}
	}
}

func (b *Bus) listen(ctx context.Context) error {
	pooled, err := b.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire a connection: %w", err)
	}
	// The connection leaves the pool: it keeps listening for as long as it lives.
	conn := pooled.Hijack()
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	b.send(func(uuid.UUID) bool { return true })
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("wait for a notification: %w", err)
		}
		id, err := uuid.Parse(n.Payload)
		if err != nil {
			continue
		}
		b.send(func(sub uuid.UUID) bool { return sub == id })
	}
}
