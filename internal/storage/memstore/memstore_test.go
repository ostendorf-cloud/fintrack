// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package memstore_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/memstore"
)

func TestConnections_retryNotBefore(t *testing.T) {
	t.Parallel()

	store := memstore.New()
	tenant := uuid.New()
	until := time.Date(2026, time.December, 6, 12, 1, 30, 0, time.UTC)

	err := store.WithTenant(context.Background(), tenant, func(ctx context.Context) error {
		repo := store.Connections()

		conn, err := repo.Create(ctx, storage.Connection{Kind: storage.KindMock, Name: "Demo"})
		if err != nil {
			return err
		}

		if !conn.RetryNotBefore.IsZero() {
			t.Errorf("new connection RetryNotBefore = %v, want zero", conn.RetryNotBefore)
		}

		set, err := repo.SetRetryNotBefore(ctx, conn.ID, until)
		if err != nil {
			return err
		}

		got, err := repo.Get(ctx, conn.ID)
		if err != nil {
			return err
		}

		if !set.RetryNotBefore.Equal(until) || !got.RetryNotBefore.Equal(until) {
			t.Errorf("RetryNotBefore = %v and %v, want %v", set.RetryNotBefore, got.RetryNotBefore, until)
		}

		cleared, err := repo.SetRetryNotBefore(ctx, conn.ID, time.Time{})
		if err != nil {
			return err
		}

		if !cleared.RetryNotBefore.IsZero() {
			t.Errorf("cleared RetryNotBefore = %v, want zero", cleared.RetryNotBefore)
		}

		if _, err := repo.SetRetryNotBefore(ctx, uuid.New(), until); !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("unknown connection: %v, want ErrNotFound", err)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("retry not before: %v", err)
	}
}
