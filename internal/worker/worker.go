// SPDX-License-Identifier: Elastic-2.0

// Package worker reads the banks. It claims a queued sync with a lease and works as the owner of
// the connection, under row-level security. No request to a bank runs inside a database
// transaction. No log line, metric or error holds an IBAN, a name, a purpose or an amount.
package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/fintrack/internal/account"
	"github.com/ostendorf-cloud/fintrack/internal/bank"
	"github.com/ostendorf-cloud/fintrack/internal/category"
	"github.com/ostendorf-cloud/fintrack/internal/connection"
	"github.com/ostendorf-cloud/fintrack/internal/db"
	"github.com/ostendorf-cloud/fintrack/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/fintrack/internal/events"
	"github.com/ostendorf-cloud/fintrack/internal/metrics"
	"github.com/ostendorf-cloud/fintrack/internal/seal"
	"github.com/ostendorf-cloud/fintrack/internal/secret"
)

const (
	// interval is how often the queue is read.
	interval = time.Second
	// lease is how long a run is taken without a sign of life. Every batch extends it.
	lease = 5 * time.Minute
	// scheduleEvery is how often the due scheduled syncs are queued.
	scheduleEvery = time.Minute
	// overlapDays is how far before the last sync a later one starts.
	overlapDays = 7
)

// The codes of a failed run.
const (
	codeExpired     = "consent_expired"
	codeRevoked     = "consent_revoked"
	codeUnavailable = "bank_unavailable"
	codeInternal    = "internal"
)

// errGone ends a run that was replaced, or whose connection was removed or is not active.
var errGone = errors.New("the sync has no active connection")

// Options are the inputs of a Worker.
type Options struct {
	Pool        *pgxpool.Pool
	Cipher      *seal.Cipher
	Connections *connection.Service
	Metrics     *metrics.Metrics
	Logger      *slog.Logger
	Now         func() time.Time
}

// Worker runs syncs.
type Worker struct{ o Options }

// New builds a Worker.
func New(o Options) *Worker {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Worker{o: o}
}

// Run queues the due scheduled syncs and works on the queue until ctx ends. A run that is cut off
// stays claimed until its lease ends, then it starts its window again.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var scheduled time.Time
	for {
		if now := w.o.Now(); now.Sub(scheduled) >= scheduleEvery {
			scheduled = now
			if err := w.o.Connections.QueueDue(ctx); err != nil && ctx.Err() == nil {
				w.o.Logger.ErrorContext(ctx, "scheduling the syncs failed", "error", err)
			}
		}
		for {
			worked, err := w.Once(ctx)
			if err != nil && ctx.Err() == nil {
				w.o.Logger.ErrorContext(ctx, "a sync failed", "error", err)
			}
			if !worked || ctx.Err() != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type run struct {
	id, userID, connectionID uuid.UUID
}

// Once claims and runs one sync. It reports whether there was one.
func (w *Worker) Once(ctx context.Context) (bool, error) {
	var claimed sqlcgen.ClaimSyncRunRow
	err := db.InTx(ctx, w.o.Pool, func(q *sqlcgen.Queries) (err error) {
		claimed, err = q.ClaimSyncRun(ctx, int32(lease/time.Second))
		return err
	})
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim a sync: %w", err)
	}
	r := run{id: claimed.ID, userID: claimed.UserID}
	err = w.sync(ctx, &r)
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	// Also after a failed sync: some batches may be stored.
	sortErr := db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		return category.SortPerson(ctx, q, r.userID)
	})
	if sortErr != nil {
		if err == nil {
			err = fmt.Errorf("sort the transactions: %w", sortErr)
		} else {
			w.o.Logger.WarnContext(ctx, "sorting after a sync failed", "sync_run_id", r.id, "error", sortErr)
		}
	}
	code, state := "", ""
	switch {
	case err == nil:
	case errors.Is(err, errGone):
		code = codeUnavailable
	case errors.Is(err, bank.ErrConsentExpired):
		code, state = codeExpired, "expired"
	case errors.Is(err, bank.ErrConsentRevoked):
		code, state = codeRevoked, "revoked"
	case errors.Is(err, bank.ErrRateLimited):
		code = connection.CodeRateLimited
	case errors.Is(err, errBank):
		code = codeUnavailable
	default:
		code = codeInternal
	}
	if code != "" {
		w.o.Logger.WarnContext(ctx, "a sync ended with an error", "sync_run_id", r.id, "code", code, "error", err)
	}
	return true, w.finish(ctx, r, code, state)
}

func (w *Worker) finish(ctx context.Context, r run, code, connectionState string) error {
	result, state := "succeeded", "succeeded"
	var errorCode *string
	if code != "" {
		result, state, errorCode = code, "failed", &code
	}
	return db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		// The lock orders this with a renewal, which ends a running sync as it stores the new session.
		// A removed connection has no row to lock.
		if _, err := q.LockConnection(ctx, sqlcgen.LockConnectionParams{UserID: r.userID, ID: r.connectionID}); err != nil && !db.IsNoRows(err) {
			return fmt.Errorf("lock the connection: %w", err)
		}
		n, err := q.FinishSyncRun(ctx, sqlcgen.FinishSyncRunParams{UserID: r.userID, ID: r.id, State: state, ErrorCode: errorCode})
		if err != nil {
			return fmt.Errorf("finish the sync: %w", err)
		}
		// A replaced run says nothing about the connection, which has a new session.
		if n == 0 {
			return nil
		}
		w.o.Metrics.Run(ctx, result)
		if connectionState != "" {
			// The consent has ended, so no sync replaces the pending rows.
			if err := q.DeletePendingOfConnection(ctx, sqlcgen.DeletePendingOfConnectionParams{UserID: r.userID, BankConnectionID: r.connectionID, KeptAccountIds: []uuid.UUID{}}); err != nil {
				return fmt.Errorf("delete the pending entries: %w", err)
			}
			if err := q.SetConnectionState(ctx, sqlcgen.SetConnectionStateParams{UserID: r.userID, ID: r.connectionID, State: connectionState}); err != nil {
				return fmt.Errorf("set the state of the connection: %w", err)
			}
		}
		if code == "" {
			now := w.o.Now()
			if err := q.SetConnectionSynced(ctx, sqlcgen.SetConnectionSyncedParams{UserID: r.userID, ID: r.connectionID, LastSyncedAt: &now}); err != nil {
				return fmt.Errorf("set the time of the sync: %w", err)
			}
		}
		return events.Announce(ctx, q, r.userID)
	})
}

// errBank marks a failed request to a bank, so that it is told apart from a fault of fintrack.
var errBank = errors.New("the bank request failed")

func fromBank(err error) error { return fmt.Errorf("%w: %w", errBank, err) }

func (w *Worker) sync(ctx context.Context, r *run) error {
	var conn sqlcgen.LockConnectionRow
	var links []sqlcgen.ListLinksRow
	err := db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		var err error
		if r.connectionID, err = q.GetSyncRun(ctx, sqlcgen.GetSyncRunParams{UserID: r.userID, ID: r.id}); db.IsNoRows(err) {
			return errGone
		} else if err != nil {
			return fmt.Errorf("find the sync: %w", err)
		}
		// The lock waits for a renewal that stores a new session, so the links below are the new ones.
		conn, err = q.LockConnection(ctx, sqlcgen.LockConnectionParams{UserID: r.userID, ID: r.connectionID})
		if db.IsNoRows(err) {
			return errGone
		}
		if err != nil {
			return fmt.Errorf("lock the connection: %w", err)
		}
		if conn.State != "active" || conn.KeyID == nil {
			return errGone
		}
		links, err = q.ListLinks(ctx, sqlcgen.ListLinksParams{UserID: r.userID, BankConnectionID: r.connectionID})
		return err
	})
	if err != nil {
		return err
	}
	if conn.ConsentExpiresAt != nil && !w.o.Now().Before(*conn.ConsentExpiresAt) {
		return bank.ErrConsentExpired
	}
	client, _, err := w.o.Connections.Client(ctx, r.userID)
	if err != nil {
		return fmt.Errorf("load the bank application: %w", err)
	}
	for _, link := range links {
		if err := w.account(ctx, client, *r, link); err != nil {
			return err
		}
	}
	return nil
}

// account reads the balance and the transactions of one account. The first read asks for the
// longest history, a later one starts 7 days before the last.
func (w *Worker) account(ctx context.Context, client bank.Client, r run, link sqlcgen.ListLinksRow) error {
	today := w.o.Now().UTC().Format(time.DateOnly)
	from := ""
	if link.SyncedUntil != "" {
		last, err := time.Parse(time.DateOnly, link.SyncedUntil)
		if err != nil {
			return fmt.Errorf("read the last sync: %w", err)
		}
		from = last.AddDate(0, 0, -overlapDays).Format(time.DateOnly)
	}
	balance, ok, err := client.Balance(ctx, link.ProviderUid)
	if err != nil {
		return fromBank(err)
	}
	if ok {
		if err := w.write(ctx, r, link.AccountID, 0, func(q *sqlcgen.Queries, spaceID uuid.UUID) (int, error) {
			return 0, q.UpsertBalance(ctx, sqlcgen.UpsertBalanceParams{
				ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, AccountID: link.AccountID,
				AsOf: balance.Date, Amount: balance.Amount, Currency: balance.Currency,
			})
		}); err != nil {
			return err
		}
	}
	// How often each tuple came in this run, so that equal entries stay apart.
	seen := map[string]int{}
	var stored error
	// The pending entries of all pages. They replace the stored ones only after the last page.
	var pending []bank.Transaction
	err = client.Transactions(ctx, link.ProviderUid, from, func(batch []bank.Transaction) error {
		for _, t := range batch {
			if !t.Booked {
				pending = append(pending, t)
			}
		}
		stored = w.write(ctx, r, link.AccountID, len(batch), func(q *sqlcgen.Queries, spaceID uuid.UUID) (int, error) {
			return w.insert(ctx, q, spaceID, link.AccountID, from, batch, seen)
		})
		return stored
	})
	if stored != nil {
		return stored
	}
	if err != nil {
		return fromBank(err)
	}
	return w.write(ctx, r, link.AccountID, len(pending), func(q *sqlcgen.Queries, spaceID uuid.UUID) (int, error) {
		if err := replacePending(ctx, q, spaceID, link.AccountID, pending); err != nil {
			return 0, err
		}
		return 0, q.SetSyncedUntil(ctx, sqlcgen.SetSyncedUntilParams{UserID: r.userID, ID: link.ID, SyncedUntil: today})
	})
}

// replacePending stores what the bank has announced and not booked. These entries are never matched
// with booked ones, and their raw answer is not kept.
func replacePending(ctx context.Context, q *sqlcgen.Queries, spaceID, accountID uuid.UUID, entries []bank.Transaction) error {
	if err := q.DeletePendingOfAccount(ctx, accountID); err != nil {
		return fmt.Errorf("delete the pending entries: %w", err)
	}
	for _, t := range entries {
		if err := q.InsertPendingTransaction(ctx, sqlcgen.InsertPendingTransactionParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, AccountID: accountID,
			EntryDate: t.BookingDate, Amount: t.Amount, Currency: t.Currency,
			CounterpartyName: clean(t.CounterpartyName), CounterpartyIban: clean(t.CounterpartyIBAN), Purpose: clean(t.Purpose),
		}); err != nil {
			return fmt.Errorf("insert a pending entry: %w", err)
		}
	}
	return nil
}

// write runs fn in one transaction on the space the account is in now, and extends the lease. A
// batch changes rows that a sort changes too, so it takes the locks of the spaces first.
func (w *Worker) write(ctx context.Context, r run, accountID uuid.UUID, rows int, fn func(q *sqlcgen.Queries, spaceID uuid.UUID) (int, error)) error {
	inserted := 0
	err := db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		if err := account.LockSpaces(ctx, q, r.userID); err != nil {
			return err
		}
		spaceID, err := q.LockAccountSpace(ctx, accountID)
		if err != nil {
			return fmt.Errorf("lock the account: %w", err)
		}
		if inserted, err = fn(q, spaceID); err != nil {
			return fmt.Errorf("store a batch of %d rows: %w", rows, err)
		}
		until := w.o.Now().Add(lease)
		n, err := q.ExtendLease(ctx, sqlcgen.ExtendLeaseParams{
			UserID: r.userID, ID: r.id, LeaseExpiresAt: &until,
			Inserted: int32(inserted), //nolint:gosec // A batch of one page.
		})
		if err != nil {
			return fmt.Errorf("extend the lease: %w", err)
		}
		if n == 0 {
			return errGone
		}
		return nil
	})
	if err == nil {
		w.o.Metrics.Inserted(ctx, inserted)
	}
	return err
}

func (w *Worker) insert(ctx context.Context, q *sqlcgen.Queries, spaceID, accountID uuid.UUID, from string, batch []bank.Transaction, seen map[string]int) (int, error) {
	inserted := 0
	// An imported row may stand for an entry of this batch.
	imported, err := q.HasUnmatchedImports(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("look for imported rows: %w", err)
	}
	for _, t := range batch {
		// Only booked entries are kept, and none before the start that was asked.
		if !t.Booked || (from != "" && t.BookingDate < from) {
			continue
		}
		tuple := Tuple(t)
		seen[tuple]++
		key := SourceKey(tuple, seen[tuple])
		if imported {
			matched, err := w.match(ctx, q, accountID, key, t)
			if err != nil {
				return 0, err
			}
			if matched {
				continue
			}
		}
		id := uuid.Must(uuid.NewV7())
		sealed, keyID, err := w.seal(id, t)
		if err != nil {
			return 0, err
		}
		n, err := q.InsertTransaction(ctx, sqlcgen.InsertTransactionParams{
			ID: id, SpaceID: spaceID, AccountID: accountID, SourceKey: key,
			BookingDate: t.BookingDate, ValueDate: valueDate(t), Amount: t.Amount, Currency: t.Currency,
			CounterpartyName: clean(t.CounterpartyName), CounterpartyIban: clean(t.CounterpartyIBAN), Purpose: clean(t.Purpose),
			BankCode: clean(t.BankCode), MerchantCategoryCode: clean(t.MerchantCategoryCode),
			RawPayload: sealed, KeyID: keyID,
		})
		if err != nil {
			return 0, fmt.Errorf("insert an entry: %w", err)
		}
		inserted += int(n)
	}
	return inserted, nil
}

// match lets the oldest imported row with the day, amount and currency of an entry stand for it, so
// the booking is not stored twice. An entry that is already stored matches nothing.
func (w *Worker) match(ctx context.Context, q *sqlcgen.Queries, accountID uuid.UUID, key string, t bank.Transaction) (bool, error) {
	stored, err := q.IsKeyStored(ctx, sqlcgen.IsKeyStoredParams{AccountID: accountID, Key: key})
	if err != nil {
		return false, fmt.Errorf("look for an entry: %w", err)
	}
	if stored {
		return false, nil
	}
	id, err := q.FindUnmatchedImport(ctx, sqlcgen.FindUnmatchedImportParams{
		AccountID: accountID, BookingDate: t.BookingDate, Amount: t.Amount, Currency: t.Currency,
	})
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for an imported row: %w", err)
	}
	sealed, keyID, err := w.seal(id, t)
	if err != nil {
		return false, err
	}
	if err := q.MatchImport(ctx, sqlcgen.MatchImportParams{
		AccountID: accountID, ID: id, MatchedKey: key, ValueDate: valueDate(t),
		CounterpartyName: clean(t.CounterpartyName), CounterpartyIban: clean(t.CounterpartyIBAN), Purpose: clean(t.Purpose),
		BankCode: clean(t.BankCode), MerchantCategoryCode: clean(t.MerchantCategoryCode),
		RawPayload: sealed, KeyID: keyID,
	}); err != nil {
		return false, fmt.Errorf("match an imported row: %w", err)
	}
	return true, nil
}

// seal seals what the bank sent for the row with this id.
func (w *Worker) seal(id uuid.UUID, t bank.Transaction) ([]byte, string, error) {
	raw := t.Raw
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	sealed, keyID, err := w.o.Cipher.Seal(secret.String(raw), "transaction:"+id.String())
	if err != nil {
		return nil, "", fmt.Errorf("seal an entry: %w", err)
	}
	return sealed, keyID, nil
}

func valueDate(t bank.Transaction) *string {
	if t.ValueDate == "" {
		return nil
	}
	return &t.ValueDate
}

// clean removes the zero byte, which PostgreSQL does not store in text.
func clean(s string) string { return strings.ReplaceAll(s, "\x00", "") }

// Tuple is what makes two entries of a bank look the same: the reference, the booking date, the
// amount and the currency. Without a reference, the counterparty and the purpose take its place.
// The transaction id of Enable Banking may change with each call, so it is never part of it.
func Tuple(t bank.Transaction) string {
	amount := t.Amount
	if strings.Contains(amount, ".") {
		amount = strings.TrimRight(strings.TrimRight(amount, "0"), ".")
	}
	parts := []string{t.Reference, t.BookingDate, amount, t.Currency}
	if t.Reference == "" {
		parts = append(parts, t.CounterpartyName, t.Purpose)
	}
	// Strings always encode.
	encoded, _ := json.Marshal(parts)
	return string(encoded)
}

// SourceKey is the key of the n-th entry of a tuple within one run.
func SourceKey(tuple string, n int) string {
	sum := sha256.Sum256([]byte(tuple + "#" + strconv.Itoa(n)))
	return hex.EncodeToString(sum[:])
}
