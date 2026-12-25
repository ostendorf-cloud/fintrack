// SPDX-License-Identifier: Elastic-2.0

// Package statement imports bank files into the accounts a person manages, and takes a whole import
// back. No error holds content of a file.
package statement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/importer"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// The states of a row of a file.
const (
	stateNew      = "new"
	stateKnown    = "known"
	stateDoubtful = "doubtful"
)

const (
	// nearDays is how far apart two bookings of one amount can be and still be the same.
	nearDays       = 3
	sampleRows     = 20
	unreadableRows = 50
	// parallelFiles is how many files are read at once. A file takes many times its size in memory.
	parallelFiles = 2
)

// Service imports files.
type Service struct {
	pool   *pgxpool.Pool
	cipher *seal.Cipher
	// slots has a value for each file that is being read.
	slots chan struct{}
}

// New builds a Service.
func New(pool *pgxpool.Pool, cipher *seal.Cipher) *Service {
	return &Service{pool: pool, cipher: cipher, slots: make(chan struct{}, parallelFiles)}
}

// slot waits until a file may be read, and returns what frees the place again.
func (s *Service) slot(ctx context.Context) (func(), error) {
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait to read a file: %w", ctx.Err())
	}
}

// Upload is a file with what the person chose.
type Upload struct {
	Data []byte
	// Mapping is how a CSV file is read, or nil.
	Mapping *importer.Mapping
	// The next fields count for an import only.
	Digest      string
	Include     []int
	KeepMapping bool
}

// Doubt is a row of a file with the stored transaction it resembles.
type Doubt struct {
	Row    importer.Row
	Stored sqlcgen.ListComparableTransactionsRow
}

// Preview is what a file would add.
type Preview struct {
	File                 importer.File
	New, Known, Doubtful int
	Sample               []importer.Row
	Doubts               []Doubt
	Unreadable           []importer.Unreadable
	Digest               string
}

// Result is what an import stored. ImportID is nil when no row was stored.
type Result struct {
	ImportID *uuid.UUID
	Inserted int
}

// read is a parsed file with the state of each of its rows.
type read struct {
	file   importer.File
	states []string
	// like has the stored transaction of each doubtful row, by the index of the row.
	like   map[int]sqlcgen.ListComparableTransactionsRow
	digest string
}

// compare reads the file for a locked account and says what each row is.
func compare(ctx context.Context, q *sqlcgen.Queries, row sqlcgen.LockAccountRow, up Upload) (read, error) {
	var r read
	var kept *importer.Mapping
	stored, err := q.GetCsvMapping(ctx, row.ID)
	switch {
	case err == nil:
		kept = &importer.Mapping{}
		if err := json.Unmarshal(stored, kept); err != nil {
			return r, fmt.Errorf("read the mapping: %w", err)
		}
	case !db.IsNoRows(err):
		return r, fmt.Errorf("find the mapping: %w", err)
	}
	iban := ""
	if row.Iban != nil {
		iban = *row.Iban
	}
	if r.file, err = importer.Parse(up.Data, importer.Account{IBAN: iban, Currency: row.Currency}, up.Mapping, kept); err != nil {
		return r, err
	}
	if err := r.classify(ctx, q, row.ID); err != nil {
		return r, err
	}
	keys := make([][2]string, len(r.file.Rows))
	for i, x := range r.file.Rows {
		keys[i] = [2]string{x.Key, r.states[i]}
	}
	// A mapping, strings and pairs of strings always encode.
	encoded, _ := json.Marshal(struct {
		Mapping *importer.Mapping
		Rows    [][2]string
	}{r.file.Mapping, keys})
	sum := sha256.Sum256(encoded)
	r.digest = hex.EncodeToString(sum[:])
	return r, nil
}

// classify sets the state of each row. Each stored transaction counts for at most one row.
func (r *read) classify(ctx context.Context, q *sqlcgen.Queries, accountID uuid.UUID) error {
	rows := r.file.Rows
	r.states = make([]string, len(rows))
	r.like = map[int]sqlcgen.ListComparableTransactionsRow{}
	if len(rows) == 0 {
		return nil
	}
	keys := make([]string, len(rows))
	days := make([]time.Time, len(rows))
	first, last := rows[0].BookingDate, rows[0].BookingDate
	for i, x := range rows {
		keys[i] = x.Key
		day, err := time.Parse(time.DateOnly, x.BookingDate)
		if err != nil {
			return fmt.Errorf("read a booking date: %w", err)
		}
		days[i] = day
		first, last = min(first, x.BookingDate), max(last, x.BookingDate)
	}
	known, err := q.ListStoredKeys(ctx, sqlcgen.ListStoredKeysParams{AccountID: accountID, Keys: keys})
	if err != nil {
		return fmt.Errorf("look for stored rows: %w", err)
	}
	taken := map[uuid.UUID]bool{}
	byKey := map[string]bool{}
	for _, k := range known {
		taken[k.ID], byKey[k.SourceKey] = true, true
	}
	shift := func(date string, days int) string {
		t, err := time.Parse(time.DateOnly, date)
		if err != nil {
			return date
		}
		return t.AddDate(0, 0, days).Format(time.DateOnly)
	}
	stored, err := q.ListComparableTransactions(ctx, sqlcgen.ListComparableTransactionsParams{
		AccountID: accountID, FromDate: shift(first, -nearDays), ToDate: shift(last, nearDays),
	})
	if err != nil {
		return fmt.Errorf("look for similar rows: %w", err)
	}
	// The stored rows of each amount and day.
	similar := map[[3]string][]int{}
	for i, x := range stored {
		if !taken[x.ID] {
			k := [3]string{importer.Normalize(x.Amount), x.Currency, x.BookingDate}
			similar[k] = append(similar[k], i)
		}
	}
	for i, x := range rows {
		r.states[i] = stateNew
		if byKey[x.Key] {
			r.states[i] = stateKnown
		}
	}
	// The same day goes first for every row, then the nearest.
	for distance := range nearDays + 1 {
		for i, x := range rows {
			if r.states[i] != stateNew {
				continue
			}
			for _, offset := range []int{-distance, distance} {
				k := [3]string{x.Amount, x.Currency, days[i].AddDate(0, 0, offset).Format(time.DateOnly)}
				if found := similar[k]; len(found) > 0 {
					r.states[i], r.like[i] = stateDoubtful, stored[found[0]]
					similar[k] = found[1:]
					break
				}
			}
		}
	}
	return nil
}

// Preview says what a file would add. It stores nothing.
func (s *Service) Preview(ctx context.Context, userID, accountID uuid.UUID, up Upload) (p Preview, err error) {
	release, err := s.slot(ctx)
	if err != nil {
		return p, err
	}
	defer release()
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		row, err := account.LockManaged(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		r, err := compare(ctx, q, row, up)
		if err != nil {
			return err
		}
		p = Preview{File: r.file, Digest: r.digest, Sample: []importer.Row{}, Doubts: []Doubt{}, Unreadable: r.file.Unreadable}
		p.Unreadable = p.Unreadable[:min(len(p.Unreadable), unreadableRows)]
		for i, x := range r.file.Rows {
			switch r.states[i] {
			case stateKnown:
				p.Known++
			case stateDoubtful:
				p.Doubtful++
				p.Doubts = append(p.Doubts, Doubt{Row: x, Stored: r.like[i]})
			default:
				p.New++
				if len(p.Sample) < sampleRows {
					p.Sample = append(p.Sample, x)
				}
			}
		}
		return nil
	})
	return p, err
}

// Import stores the new rows of a file and the doubtful ones the person named. It reads the file and
// compares it again under the lock of the account, so nothing doubtful is stored unseen.
func (s *Service) Import(ctx context.Context, userID, accountID uuid.UUID, up Upload) (out Result, err error) {
	release, err := s.slot(ctx)
	if err != nil {
		return out, err
	}
	defer release()
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := account.LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		row, err := account.LockManaged(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		r, err := compare(ctx, q, row, up)
		if err != nil {
			return err
		}
		if !r.file.Complete {
			return fault.Invalid
		}
		if r.digest != up.Digest {
			return fault.PreviewChanged
		}
		if up.KeepMapping && r.file.Mapping != nil {
			// A mapping always encodes.
			encoded, _ := json.Marshal(r.file.Mapping)
			if err := q.UpsertCsvMapping(ctx, sqlcgen.UpsertCsvMappingParams{
				ID: uuid.Must(uuid.NewV7()), SpaceID: row.SpaceID, AccountID: accountID, Mapping: encoded,
			}); err != nil {
				return fmt.Errorf("keep the mapping: %w", err)
			}
		}
		var rows []importer.Row
		for i, x := range r.file.Rows {
			if r.states[i] == stateNew || (r.states[i] == stateDoubtful && slices.Contains(up.Include, x.Number)) {
				rows = append(rows, x)
			}
		}
		if len(rows) == 0 {
			return nil
		}
		id := uuid.Must(uuid.NewV7())
		if err := s.store(ctx, q, userID, row, id, r.file, rows); err != nil {
			return err
		}
		if err := category.Sort(ctx, q, row.SpaceID); err != nil {
			return err
		}
		out = Result{ImportID: &id, Inserted: len(rows)}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

func (s *Service) store(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, account sqlcgen.LockAccountRow, id uuid.UUID, file importer.File, rows []importer.Row) error {
	first, last := rows[0].BookingDate, rows[0].BookingDate
	params := make([]sqlcgen.InsertImportedTransactionsParams, len(rows))
	for i, x := range rows {
		first, last = min(first, x.BookingDate), max(last, x.BookingDate)
		rowID := uuid.Must(uuid.NewV7())
		sealed, keyID, err := s.cipher.Seal(secret.String(x.Raw), "transaction:"+rowID.String())
		if err != nil {
			return fmt.Errorf("seal a row: %w", err)
		}
		var valueDate *string
		if x.ValueDate != "" {
			valueDate = &x.ValueDate
		}
		params[i] = sqlcgen.InsertImportedTransactionsParams{
			ID: rowID, SpaceID: account.SpaceID, AccountID: account.ID, ImportID: &id, SourceKey: x.Key,
			BookingDate: x.BookingDate, ValueDate: valueDate, Amount: x.Amount, Currency: x.Currency,
			CounterpartyName: x.CounterpartyName, CounterpartyIban: x.CounterpartyIBAN, Purpose: x.Purpose,
			BankCode: x.BankCode, RawPayload: sealed, KeyID: keyID,
		}
	}
	if err := q.InsertImport(ctx, sqlcgen.InsertImportParams{
		ID: id, SpaceID: account.SpaceID, AccountID: account.ID, Format: string(file.Format),
		Inserted:  int32(len(rows)), //nolint:gosec // At most 10,000.
		FirstDate: first, LastDate: last,
	}); err != nil {
		return fmt.Errorf("add the import: %w", err)
	}
	var failed error
	q.InsertImportedTransactions(ctx, params).Exec(func(_ int, err error) {
		if err != nil && failed == nil {
			failed = err
		}
	})
	if failed != nil {
		return fmt.Errorf("store %d rows: %w", len(rows), failed)
	}
	if file.Closing == nil {
		return nil
	}
	// The balance of a connected account comes from its bank.
	connected, err := q.IsAccountConnected(ctx, sqlcgen.IsAccountConnectedParams{AccountID: account.ID, UserID: userID})
	if err != nil {
		return fmt.Errorf("look for a connection: %w", err)
	}
	if connected {
		return nil
	}
	if err := q.InsertImportBalance(ctx, sqlcgen.InsertImportBalanceParams{
		ID: uuid.Must(uuid.NewV7()), SpaceID: account.SpaceID, AccountID: account.ID, ImportID: &id,
		AsOf: file.Closing.Date, Amount: file.Closing.Amount, Currency: account.Currency,
	}); err != nil {
		return fmt.Errorf("store the closing balance: %w", err)
	}
	return nil
}

// List returns the imports of an account that are not undone, newest first.
func (s *Service) List(ctx context.Context, userID, accountID uuid.UUID) (out []sqlcgen.ListImportsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := account.CheckManaged(ctx, q, userID, accountID); err != nil {
			return err
		}
		out, err = q.ListImports(ctx, accountID)
		if err != nil {
			return fmt.Errorf("list the imports: %w", err)
		}
		return nil
	})
	return out, err
}

// Undo removes the rows and the balance of an import. A row that the bank has confirmed since stays
// as a row of the bank.
func (s *Service) Undo(ctx context.Context, userID, accountID, importID uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := account.LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		row, err := account.LockManaged(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		n, err := q.MarkImportUndone(ctx, sqlcgen.MarkImportUndoneParams{AccountID: accountID, ID: importID})
		if err != nil {
			return fmt.Errorf("mark the import: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		if err := q.ReleaseMatchedTransactions(ctx, sqlcgen.ReleaseMatchedTransactionsParams{AccountID: accountID, ImportID: importID}); err != nil {
			return fmt.Errorf("keep the rows of the bank: %w", err)
		}
		if err := q.DeleteImportedTransactions(ctx, sqlcgen.DeleteImportedTransactionsParams{AccountID: accountID, ImportID: importID}); err != nil {
			return fmt.Errorf("delete the rows: %w", err)
		}
		if err := q.DeleteImportedBalances(ctx, sqlcgen.DeleteImportedBalancesParams{AccountID: accountID, ImportID: importID}); err != nil {
			return fmt.Errorf("delete the balance: %w", err)
		}
		// A row that stays as one of the bank may sort differently without the file.
		if err := category.Sort(ctx, q, row.SpaceID); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
}
