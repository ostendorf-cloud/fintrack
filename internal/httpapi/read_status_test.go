// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi_test

import (
	"testing"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/httpapi"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	ledgersync "github.com/ostendorf-cloud/fintrack/internal/sync"
)

func TestReadStatus(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		status  string
		expires time.Time
		want    string
	}{
		{"no consent end", storage.StatusActive, time.Time{}, storage.StatusActive},
		{"far in the future", storage.StatusActive, now.Add(ledgersync.ExpiringWithin + time.Second), storage.StatusActive},
		{"exactly at the boundary", storage.StatusActive, now.Add(ledgersync.ExpiringWithin), storage.StatusExpiring},
		{"one day left", storage.StatusActive, now.Add(24 * time.Hour), storage.StatusExpiring},
		{"one second left", storage.StatusActive, now.Add(time.Second), storage.StatusExpiring},
		{"ends now", storage.StatusActive, now, storage.StatusExpired},
		{"ended in the past", storage.StatusActive, now.Add(-time.Hour), storage.StatusExpired},
		{"stored expiring stays", storage.StatusExpiring, now.Add(time.Hour), storage.StatusExpiring},
		{"stored expiring ended now", storage.StatusExpiring, now, storage.StatusExpired},
		{"stored expiring ended in the past", storage.StatusExpiring, now.Add(-time.Hour), storage.StatusExpired},
		{"stored expired stays", storage.StatusExpired, now.Add(time.Hour), storage.StatusExpired},
		{"stored error stays", storage.StatusError, now.Add(time.Hour), storage.StatusError},
		{"stored pending stays", storage.StatusPending, now.Add(time.Hour), storage.StatusPending},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := storage.Connection{Status: tt.status, ConsentExpiresAt: tt.expires}

			if got := httpapi.ReadStatus(c, now); got != tt.want {
				t.Fatalf("status = %q, want %q", got, tt.want)
			}
		})
	}
}
