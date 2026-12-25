// SPDX-License-Identifier: Elastic-2.0

package connection

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
)

const (
	// RunsPerDay is the most syncs of one connection in 24 hours. Every fetch counts as
	// unattended, and many banks allow 4 a day.
	RunsPerDay = 4
	// scheduledPerDay is how many of them the schedule may use. The rest is left to the person.
	scheduledPerDay = 3
	// scheduleInterval is how long after the latest run the next scheduled one is due.
	scheduleInterval = 8 * time.Hour
	// rateLimitWait is how long no sync starts after the bank limited the requests. It is shorter
	// than scheduleInterval, so it is the shortest wait of the schedule.
	rateLimitWait = 6 * time.Hour
	day           = 24 * time.Hour
)

// CodeRateLimited is the error code of a run that the bank refused because of too many requests.
const CodeRateLimited = "bank_rate_limited"

// The functions below take the newest runs of a connection, newest first. RunsPerDay of them are
// enough, because there are never more in 24 hours. A zero time means at once.

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// limitFrees returns from when the limit of all syncs has room.
func limitFrees(runs []sqlcgen.ListRecentRunsRow) time.Time {
	if len(runs) < RunsPerDay {
		return time.Time{}
	}
	return runs[RunsPerDay-1].CreatedAt.Add(day)
}

func rateLimited(runs []sqlcgen.ListRecentRunsRow) bool {
	return len(runs) > 0 && runs[0].ErrorCode != nil && *runs[0].ErrorCode == CodeRateLimited && runs[0].FinishedAt != nil
}

// manualAt returns from when a sync that a person asks for can start.
func manualAt(runs []sqlcgen.ListRecentRunsRow) time.Time {
	at := limitFrees(runs)
	if rateLimited(runs) {
		at = later(at, runs[0].FinishedAt.Add(rateLimitWait))
	}
	return at
}

// scheduledAt returns when the next scheduled sync is due.
func scheduledAt(runs []sqlcgen.ListRecentRunsRow) time.Time {
	at := manualAt(runs)
	scheduled := 0
	for _, r := range runs {
		if !r.Scheduled {
			continue
		}
		if scheduled++; scheduled == scheduledPerDay {
			at = later(at, r.CreatedAt.Add(day))
			break
		}
	}
	// After a rate limit, the wait above stands in place of the interval.
	if len(runs) > 0 && !rateLimited(runs) {
		at = later(at, runs[0].CreatedAt.Add(scheduleInterval))
	}
	return at
}

// waiting reports whether a run is queued or running.
func waiting(runs []sqlcgen.ListRecentRunsRow) bool {
	return slices.ContainsFunc(runs, func(r sqlcgen.ListRecentRunsRow) bool { return r.State == "queued" || r.State == "running" })
}

func recentRuns(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) ([]sqlcgen.ListRecentRunsRow, error) {
	runs, err := q.ListRecentRuns(ctx, sqlcgen.ListRecentRunsParams{UserID: userID, BankConnectionID: id, MaxRows: RunsPerDay})
	if err != nil {
		return nil, fmt.Errorf("list the recent syncs: %w", err)
	}
	return runs, nil
}

// pending returns at when it is still to come, else nil.
func (s *Service) pending(at time.Time) *time.Time {
	if !at.After(s.o.Now()) {
		return nil
	}
	at = at.UTC()
	return &at
}

// QueueDue queues a sync for every connection whose next scheduled one is due. A connection that
// fails does not stop the others.
func (s *Service) QueueDue(ctx context.Context) error {
	var idle []sqlcgen.ListIdleConnectionsRow
	err := db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) (err error) {
		idle, err = q.ListIdleConnections(ctx, int32(rateLimitWait/time.Second))
		return err
	})
	if err != nil {
		return fmt.Errorf("list the idle connections: %w", err)
	}
	var failed []error
	for _, c := range idle {
		if err := s.queueIfDue(ctx, c.UserID, c.ID); err != nil {
			failed = append(failed, fmt.Errorf("schedule connection %s: %w", c.ID, err))
		}
	}
	return errors.Join(failed...)
}

func (s *Service) queueIfDue(ctx context.Context, userID, id uuid.UUID) error {
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		// A person who is no longer allowed cannot sign in to stop the syncs.
		if s.o.Allowed != nil {
			email, err := q.GetUserEmail(ctx, userID)
			if db.IsNoRows(err) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("find the person: %w", err)
			}
			if !s.o.Allowed(email) {
				return nil
			}
		}
		// The lock keeps two processes from queueing one after the other.
		row, err := q.LockConnection(ctx, sqlcgen.LockConnectionParams{UserID: userID, ID: id})
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock the connection: %w", err)
		}
		if row.State != "active" {
			return nil
		}
		runs, err := recentRuns(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if waiting(runs) || s.pending(scheduledAt(runs)) != nil {
			return nil
		}
		n, err := q.InsertSyncRun(ctx, sqlcgen.InsertSyncRunParams{
			ID: uuid.Must(uuid.NewV7()), UserID: userID, BankConnectionID: id, Scheduled: true,
		})
		if err != nil {
			return fmt.Errorf("queue the sync: %w", err)
		}
		if n == 0 {
			return nil
		}
		return events.Announce(ctx, q, userID)
	})
}
