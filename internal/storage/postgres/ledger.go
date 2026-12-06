// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/postgres/sqlcgen"
)

// minDate stands in for a missing booking date in the paging order.
var minDate = time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC)

func toNumeric(d money.Decimal) pgtype.Numeric {
	return pgtype.Numeric{Int: d.Unscaled(), Exp: -d.Scale(), Valid: true}
}

func toNumericPtr(d *money.Decimal) pgtype.Numeric {
	if d == nil {
		return pgtype.Numeric{}
	}

	return toNumeric(*d)
}

func fromNumeric(n pgtype.Numeric) (money.Decimal, error) {
	if !n.Valid || n.NaN || n.InfinityModifier != pgtype.Finite || n.Int == nil {
		return money.Decimal{}, errors.New("postgres: numeric is not a finite number")
	}

	return money.FromParts(n.Int, -n.Exp), nil
}

func toDate(t time.Time) pgtype.Date {
	if t.IsZero() {
		return pgtype.Date{}
	}

	return pgtype.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

func fromDate(d pgtype.Date) time.Time {
	if !d.Valid {
		return time.Time{}
	}

	return d.Time
}

func toTimestamp(t time.Time) pgtype.Timestamptz {
	if t.IsZero() {
		return pgtype.Timestamptz{}
	}

	return pgtype.Timestamptz{Time: t, Valid: true}
}

func fromTimestamp(t pgtype.Timestamptz) time.Time {
	if !t.Valid {
		return time.Time{}
	}

	return t.Time
}

func toText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}

	return pgtype.Text{String: *s, Valid: true}
}

func optText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func toUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}

	return pgtype.UUID{Bytes: *id, Valid: true}
}

func fromUUID(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}

	v := uuid.UUID(id.Bytes)

	return &v
}

// ---- connections ----

type connections struct{}

func toConnection(row sqlcgen.ProviderConnection) storage.Connection {
	return storage.Connection{
		ID:               row.ID,
		Kind:             storage.ConnectionKind(row.Kind),
		Name:             row.Name,
		Status:           row.Status,
		ConsentExpiresAt: fromTimestamp(row.ConsentExpiresAt),
		LastSyncedAt:     fromTimestamp(row.LastSyncedAt),
		CreatedAt:        row.CreatedAt.Time,
		RetryNotBefore:   fromTimestamp(row.RetryNotBefore),
		ProviderSession:  row.ProviderSession,
		Auth: storage.ConnectionAuth{
			StateHash:   row.AuthStateHash,
			ExpiresAt:   fromTimestamp(row.AuthStateExpiresAt),
			BankName:    row.AuthBankName.String,
			BankCountry: row.AuthBankCountry.String,
		},
	}
}

// Create inserts a connection inside the current scope.
func (connections) Create(ctx context.Context, c storage.Connection) (storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	row, err := q.CreateConnection(ctx, sqlcgen.CreateConnectionParams{
		Kind:             string(c.Kind),
		Name:             c.Name,
		Status:           pgtype.Text{String: c.Kind.InitialStatus(), Valid: true},
		ConsentExpiresAt: toTimestamp(c.ConsentExpiresAt),
	})
	if err != nil {
		return storage.Connection{}, mapError(err)
	}

	return toConnection(row), nil
}

// List returns the connections of the tenant, oldest first.
func (connections) List(ctx context.Context) ([]storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListConnections(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.Connection, len(rows))
	for i, row := range rows {
		out[i] = toConnection(row)
	}

	return out, nil
}

// Get returns one connection.
func (connections) Get(ctx context.Context, id uuid.UUID) (storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	row, err := q.GetConnection(ctx, id)
	if err != nil {
		return storage.Connection{}, mapError(err)
	}

	return toConnection(row), nil
}

// Lock reads a connection under a row lock held until the scope ends.
func (connections) Lock(ctx context.Context, id uuid.UUID) (storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	row, err := q.LockConnection(ctx, id)
	if err != nil {
		return storage.Connection{}, mapError(err)
	}

	return toConnection(row), nil
}

// SetSync writes the outcome of a sync to the connection.
func (connections) SetSync(ctx context.Context, id uuid.UUID, s storage.ConnectionSync) (storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	row, err := q.UpdateConnectionSync(ctx, sqlcgen.UpdateConnectionSyncParams{
		ID:               id,
		Status:           s.Status,
		ConsentExpiresAt: toTimestamp(s.ConsentExpiresAt),
		LastSyncedAt:     toTimestamp(s.LastSyncedAt),
	})
	if err != nil {
		return storage.Connection{}, mapError(err)
	}

	return toConnection(row), nil
}

// SetRetryNotBefore stores the time the provider asked to wait until.
func (connections) SetRetryNotBefore(ctx context.Context, id uuid.UUID, t time.Time) (storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	row, err := q.SetConnectionRetryNotBefore(ctx, sqlcgen.SetConnectionRetryNotBeforeParams{
		ID:             id,
		RetryNotBefore: toTimestamp(t),
	})
	if err != nil {
		return storage.Connection{}, mapError(err)
	}

	return toConnection(row), nil
}

// SetAuthorisation stores the state hash and the bank of a started
// authorisation.
func (connections) SetAuthorisation(ctx context.Context, id uuid.UUID, a storage.ConnectionAuth) (storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	row, err := q.SetConnectionAuthorisation(ctx, sqlcgen.SetConnectionAuthorisationParams{
		ID:                 id,
		AuthStateHash:      a.StateHash,
		AuthStateExpiresAt: toTimestamp(a.ExpiresAt),
		AuthBankName:       optText(a.BankName),
		AuthBankCountry:    optText(a.BankCountry),
	})
	if err != nil {
		return storage.Connection{}, mapError(err)
	}

	return toConnection(row), nil
}

// ClearAuthorisation drops a stored authorisation.
func (connections) ClearAuthorisation(ctx context.Context, id uuid.UUID) (storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	row, err := q.ClearConnectionAuthorisation(ctx, id)
	if err != nil {
		return storage.Connection{}, mapError(err)
	}

	return toConnection(row), nil
}

// CompleteAuthorisation stores the session, activates the connection and
// drops the authorisation.
func (connections) CompleteAuthorisation(ctx context.Context, id uuid.UUID, session []byte, consentExpiresAt time.Time) (storage.Connection, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	row, err := q.CompleteConnectionAuthorisation(ctx, sqlcgen.CompleteConnectionAuthorisationParams{
		ID:               id,
		ProviderSession:  session,
		ConsentExpiresAt: toTimestamp(consentExpiresAt),
	})
	if err != nil {
		return storage.Connection{}, mapError(err)
	}

	return toConnection(row), nil
}

// Delete removes a connection with everything that hangs off it.
func (connections) Delete(ctx context.Context, id uuid.UUID) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	steps := []func(context.Context, uuid.UUID) error{
		q.DeleteConnectionTransactions,
		q.DeleteConnectionBalances,
		q.DeleteConnectionAccounts,
		q.DeleteConnectionSyncRuns,
	}

	for _, step := range steps {
		if err := step(ctx, id); err != nil {
			return mapError(err)
		}
	}

	n, err := q.DeleteConnection(ctx, id)
	if err != nil {
		return mapError(err)
	}

	if n == 0 {
		return storage.ErrNotFound
	}

	return nil
}

// ---- accounts ----

type accounts struct{}

func toAccount(row sqlcgen.Account) (storage.Account, error) {
	share, err := fromNumeric(row.SharePercent)
	if err != nil {
		return storage.Account{}, fmt.Errorf("account share percent: %w", err)
	}

	return storage.Account{
		ID:           row.ID,
		ConnectionID: row.ConnectionID,
		ExternalID:   row.ExternalID.String,
		Name:         row.Name,
		Currency:     row.Currency,
		Kind:         row.Kind,
		SharePercent: share,
		Archived:     row.Archived,
		SyncCursor:   row.SyncCursor,
		CreatedAt:    row.CreatedAt.Time,
	}, nil
}

func toAccounts(rows []sqlcgen.Account) ([]storage.Account, error) {
	out := make([]storage.Account, len(rows))

	for i, row := range rows {
		a, err := toAccount(row)
		if err != nil {
			return nil, err
		}

		out[i] = a
	}

	return out, nil
}

// Create inserts an account. The share defaults to 100.
func (accounts) Create(ctx context.Context, a storage.Account) (storage.Account, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Account{}, err
	}

	share := a.SharePercent
	if share.IsZero() {
		share = money.FromInt(100)
	}

	row, err := q.CreateAccount(ctx, sqlcgen.CreateAccountParams{
		ConnectionID: a.ConnectionID,
		ExternalID:   optText(a.ExternalID),
		Name:         a.Name,
		Currency:     a.Currency,
		Kind:         a.Kind,
		SharePercent: toNumeric(share),
	})
	if err != nil {
		return storage.Account{}, mapError(err)
	}

	return toAccount(row)
}

// List returns every account of the tenant.
func (accounts) List(ctx context.Context) ([]storage.Account, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListAccounts(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	return toAccounts(rows)
}

// ListByConnection returns the accounts of one connection.
func (accounts) ListByConnection(ctx context.Context, connectionID uuid.UUID) ([]storage.Account, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListConnectionAccounts(ctx, connectionID)
	if err != nil {
		return nil, mapError(err)
	}

	return toAccounts(rows)
}

// Get returns one account.
func (accounts) Get(ctx context.Context, id uuid.UUID) (storage.Account, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Account{}, err
	}

	row, err := q.GetAccount(ctx, id)
	if err != nil {
		return storage.Account{}, mapError(err)
	}

	return toAccount(row)
}

// FindByExternalID returns the account a provider id names.
func (accounts) FindByExternalID(ctx context.Context, connectionID uuid.UUID, externalID string) (storage.Account, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Account{}, err
	}

	row, err := q.FindAccountByExternalID(ctx, sqlcgen.FindAccountByExternalIDParams{
		ConnectionID: connectionID,
		ExternalID:   optText(externalID),
	})
	if err != nil {
		return storage.Account{}, mapError(err)
	}

	return toAccount(row)
}

// Update changes the fields the patch names.
func (accounts) Update(ctx context.Context, id uuid.UUID, p storage.AccountPatch) (storage.Account, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Account{}, err
	}

	archived := pgtype.Bool{}
	if p.Archived != nil {
		archived = pgtype.Bool{Bool: *p.Archived, Valid: true}
	}

	row, err := q.UpdateAccount(ctx, sqlcgen.UpdateAccountParams{
		ID:           id,
		Name:         toText(p.Name),
		SharePercent: toNumericPtr(p.SharePercent),
		Archived:     archived,
	})
	if err != nil {
		return storage.Account{}, mapError(err)
	}

	return toAccount(row)
}

// SetCursor stores where the next transaction fetch resumes.
func (accounts) SetCursor(ctx context.Context, id uuid.UUID, cursor string) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	return mapError(q.SetAccountCursor(ctx, sqlcgen.SetAccountCursorParams{ID: id, SyncCursor: cursor}))
}

// ---- balances ----

type balances struct{}

func toBalance(row sqlcgen.Balance) (storage.Balance, error) {
	amount, err := fromNumeric(row.Amount)
	if err != nil {
		return storage.Balance{}, fmt.Errorf("balance amount: %w", err)
	}

	return storage.Balance{
		ID:        row.ID,
		AccountID: row.AccountID,
		Amount:    amount,
		Currency:  row.Currency,
		AsOf:      fromDate(row.AsOf),
		Source:    row.Source,
	}, nil
}

// Create inserts a manual balance.
func (balances) Create(ctx context.Context, b storage.Balance) (storage.Balance, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Balance{}, err
	}

	row, err := q.InsertBalance(ctx, sqlcgen.InsertBalanceParams{
		AccountID: b.AccountID,
		Amount:    toNumeric(b.Amount),
		Currency:  b.Currency,
		AsOf:      toDate(b.AsOf),
		Source:    storage.SourceManual,
	})
	if err != nil {
		return storage.Balance{}, mapError(err)
	}

	return toBalance(row)
}

// UpsertProvider writes the provider balance of one day.
func (balances) UpsertProvider(ctx context.Context, b storage.Balance) (storage.Balance, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Balance{}, err
	}

	row, err := q.UpsertProviderBalance(ctx, sqlcgen.UpsertProviderBalanceParams{
		AccountID: b.AccountID,
		Amount:    toNumeric(b.Amount),
		Currency:  b.Currency,
		AsOf:      toDate(b.AsOf),
	})
	if err != nil {
		return storage.Balance{}, mapError(err)
	}

	return toBalance(row)
}

// List returns the balances of an account in a date range.
func (balances) List(ctx context.Context, accountID uuid.UUID, from, to time.Time) ([]storage.Balance, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListBalances(ctx, sqlcgen.ListBalancesParams{
		AccountID: accountID,
		FromDate:  toDate(from),
		ToDate:    toDate(to),
	})
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.Balance, len(rows))

	for i, row := range rows {
		b, err := toBalance(row)
		if err != nil {
			return nil, err
		}

		out[i] = b
	}

	return out, nil
}

// ---- transactions ----

type transactions struct{}

func toTransaction(row sqlcgen.Transaction) (storage.Transaction, error) {
	amount, err := fromNumeric(row.Amount)
	if err != nil {
		return storage.Transaction{}, fmt.Errorf("transaction amount: %w", err)
	}

	t := storage.Transaction{
		ID:           row.ID,
		AccountID:    row.AccountID,
		Source:       row.Source,
		ExternalID:   row.ExternalID.String,
		Status:       row.Status,
		Amount:       amount,
		Currency:     row.Currency,
		Creditor:     row.Creditor,
		Debtor:       row.Debtor,
		Remittance:   row.Remittance,
		BankCode:     row.BankCode,
		BookingDate:  fromDate(row.BookingDate),
		ValueDate:    fromDate(row.ValueDate),
		CategoryID:   fromUUID(row.CategoryID),
		ProjectID:    fromUUID(row.ProjectID),
		TaxNote:      row.TaxNote,
		ManualFields: row.ManualFields,
	}

	if row.TaxYear.Valid {
		year := int(row.TaxYear.Int32)
		t.TaxYear = &year
	}

	return t, nil
}

// CreateManual inserts a transaction with source manual.
func (transactions) CreateManual(ctx context.Context, t storage.Transaction) (storage.Transaction, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Transaction{}, err
	}

	row, err := q.InsertTransaction(ctx, insertParams(t, storage.SourceManual))
	if err != nil {
		return storage.Transaction{}, mapError(err)
	}

	return toTransaction(row)
}

func insertParams(t storage.Transaction, source string) sqlcgen.InsertTransactionParams {
	return sqlcgen.InsertTransactionParams{
		AccountID:   t.AccountID,
		Source:      source,
		ExternalID:  optText(t.ExternalID),
		Status:      t.Status,
		Amount:      toNumeric(t.Amount),
		Currency:    t.Currency,
		Creditor:    t.Creditor,
		Debtor:      t.Debtor,
		Remittance:  t.Remittance,
		BankCode:    t.BankCode,
		BookingDate: toDate(t.BookingDate),
		ValueDate:   toDate(t.ValueDate),
		RawPayload:  t.Raw,
	}
}

// UpsertProvider stores a provider row once by account and external id.
func (transactions) UpsertProvider(ctx context.Context, t storage.Transaction) (storage.UpsertResult, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Unchanged, err
	}

	existing, err := q.FindTransactionByExternalID(ctx, sqlcgen.FindTransactionByExternalIDParams{
		AccountID:  t.AccountID,
		ExternalID: optText(t.ExternalID),
	})

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if _, err := q.InsertTransaction(ctx, insertParams(t, storage.SourceProvider)); err != nil {
			return storage.Unchanged, mapError(err)
		}

		return storage.Inserted, nil
	case err != nil:
		return storage.Unchanged, mapError(err)
	}

	current, err := toTransaction(existing)
	if err != nil {
		return storage.Unchanged, err
	}

	if sameProviderFields(current, t) {
		return storage.Unchanged, nil
	}

	err = q.UpdateProviderTransaction(ctx, sqlcgen.UpdateProviderTransactionParams{
		ID:          existing.ID,
		Status:      t.Status,
		Amount:      toNumeric(t.Amount),
		Currency:    t.Currency,
		Creditor:    t.Creditor,
		Debtor:      t.Debtor,
		Remittance:  t.Remittance,
		BankCode:    t.BankCode,
		BookingDate: toDate(t.BookingDate),
		ValueDate:   toDate(t.ValueDate),
		RawPayload:  t.Raw,
	})
	if err != nil {
		return storage.Unchanged, mapError(err)
	}

	return storage.Updated, nil
}

// sameProviderFields compares the fields a provider owns. The payload is
// left out, because jsonb does not keep the bytes.
func sameProviderFields(a, b storage.Transaction) bool {
	return a.Status == b.Status && a.Amount.Equal(b.Amount) && a.Currency == b.Currency &&
		a.Creditor == b.Creditor && a.Debtor == b.Debtor && a.Remittance == b.Remittance &&
		a.BankCode == b.BankCode && a.BookingDate.Equal(b.BookingDate) && a.ValueDate.Equal(b.ValueDate)
}

// Get returns one transaction.
func (transactions) Get(ctx context.Context, id uuid.UUID) (storage.Transaction, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Transaction{}, err
	}

	row, err := q.GetTransaction(ctx, id)
	if err != nil {
		return storage.Transaction{}, mapError(err)
	}

	return one(ctx, q, row)
}

// one converts a row and reads its tags.
func one(ctx context.Context, q *sqlcgen.Queries, row sqlcgen.Transaction) (storage.Transaction, error) {
	t, err := toTransaction(row)
	if err != nil {
		return storage.Transaction{}, err
	}

	out := []storage.Transaction{t}
	if err := attachTags(ctx, q, out); err != nil {
		return storage.Transaction{}, err
	}

	return out[0], nil
}

// attachTags sets TagIDs on every row with one query.
func attachTags(ctx context.Context, q *sqlcgen.Queries, rows []storage.Transaction) error {
	if len(rows) == 0 {
		return nil
	}

	ids := make([]uuid.UUID, len(rows))
	at := make(map[uuid.UUID]int, len(rows))

	for i, t := range rows {
		ids[i] = t.ID
		at[t.ID] = i
	}

	links, err := q.ListTransactionTagIDs(ctx, ids)
	if err != nil {
		return mapError(err)
	}

	for _, l := range links {
		i := at[l.TransactionID]
		rows[i].TagIDs = append(rows[i].TagIDs, l.TagID)
	}

	return nil
}

// likeEscaper keeps a user's text from acting as a pattern.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List returns the rows a filter selects, newest booking first.
func (transactions) List(ctx context.Context, f storage.TransactionFilter) ([]storage.Transaction, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	p := sqlcgen.ListTransactionsParams{
		AccountID:  toUUID(f.AccountID),
		CategoryID: toUUID(f.CategoryID),
		ProjectID:  toUUID(f.ProjectID),
		TagID:      toUUID(f.TagID),
		FromDate:   toDate(f.From),
		ToDate:     toDate(f.To),
		MinAmount:  toNumericPtr(f.MinAmount),
		MaxAmount:  toNumericPtr(f.MaxAmount),
		RowLimit:   int32(min(max(f.Limit, 1), 1000)), //nolint:gosec // clamped to 1..1000 on the line
	}

	if f.Status != "" {
		p.Status = pgtype.Text{String: f.Status, Valid: true}
	}

	if f.TaxFlag != nil {
		p.TaxFlag = pgtype.Bool{Bool: *f.TaxFlag, Valid: true}
	}

	if f.Query != "" {
		p.Query = pgtype.Text{String: likeEscaper.Replace(f.Query), Valid: true}
	}

	if f.After != nil {
		date := f.After.Date
		if date.IsZero() {
			date = minDate
		}

		p.AfterID = pgtype.UUID{Bytes: f.After.ID, Valid: true}
		p.AfterDate = pgtype.Date{Time: date, Valid: true}
	}

	rows, err := q.ListTransactions(ctx, p)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.Transaction, len(rows))

	for i, row := range rows {
		t, err := toTransaction(row)
		if err != nil {
			return nil, err
		}

		out[i] = t
	}

	if err := attachTags(ctx, q, out); err != nil {
		return nil, err
	}

	return out, nil
}

// UpdateManual changes the own fields of a manual row.
func (transactions) UpdateManual(ctx context.Context, id uuid.UUID, p storage.TransactionPatch) (storage.Transaction, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Transaction{}, err
	}

	params := sqlcgen.UpdateManualTransactionParams{
		ID:         id,
		Status:     toText(p.Status),
		Amount:     toNumericPtr(p.Amount),
		Currency:   toText(p.Currency),
		Creditor:   toText(p.Creditor),
		Debtor:     toText(p.Debtor),
		Remittance: toText(p.Remittance),
	}

	if p.BookingDate != nil {
		params.BookingDate = toDate(*p.BookingDate)
	}

	if p.ValueDate != nil {
		params.ValueDate = toDate(*p.ValueDate)
	}

	row, err := q.UpdateManualTransaction(ctx, params)
	if err != nil {
		return storage.Transaction{}, mapError(err)
	}

	return one(ctx, q, row)
}

// DeleteManual removes a manual row and answers ErrNotFound for any other.
func (transactions) DeleteManual(ctx context.Context, id uuid.UUID) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	n, err := q.DeleteManualTransaction(ctx, id)
	if err != nil {
		return mapError(err)
	}

	if n == 0 {
		return storage.ErrNotFound
	}

	return nil
}

// Amounts returns the dated amounts of an account.
func (transactions) Amounts(ctx context.Context, accountID uuid.UUID) ([]storage.Amount, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListAccountAmounts(ctx, accountID)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.Amount, len(rows))

	for i, row := range rows {
		amount, err := fromNumeric(row.Amount)
		if err != nil {
			return nil, fmt.Errorf("transaction amount: %w", err)
		}

		out[i] = storage.Amount{Date: fromDate(row.BookingDate), Amount: amount}
	}

	return out, nil
}

// ---- sync runs ----

type syncRuns struct{}

func toRun(row sqlcgen.SyncRun) storage.SyncRun {
	return storage.SyncRun{
		ID:           row.ID,
		ConnectionID: row.ConnectionID,
		StartedAt:    row.StartedAt.Time,
		FinishedAt:   fromTimestamp(row.FinishedAt),
		Status:       row.Status,
	}
}

// Start records a run that begins at the given time.
func (syncRuns) Start(ctx context.Context, connectionID uuid.UUID, at time.Time) (storage.SyncRun, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.SyncRun{}, err
	}

	row, err := q.InsertSyncRun(ctx, sqlcgen.InsertSyncRunParams{ConnectionID: connectionID, StartedAt: toTimestamp(at)})
	if err != nil {
		return storage.SyncRun{}, mapError(err)
	}

	return toRun(row), nil
}

// Since lists the runs that started after the given time.
func (syncRuns) Since(ctx context.Context, connectionID uuid.UUID, since time.Time) ([]storage.SyncRun, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListSyncRunsSince(ctx, sqlcgen.ListSyncRunsSinceParams{ConnectionID: connectionID, Since: toTimestamp(since)})
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.SyncRun, len(rows))
	for i, row := range rows {
		out[i] = toRun(row)
	}

	return out, nil
}

// Finish closes a run with its outcome.
func (syncRuns) Finish(ctx context.Context, id uuid.UUID, r storage.SyncRunResult) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	return mapError(q.FinishSyncRun(ctx, sqlcgen.FinishSyncRunParams{
		ID:         id,
		Status:     r.Status,
		ErrorCode:  r.ErrorCode,
		FinishedAt: toTimestamp(r.FinishedAt),
		Inserted:   int32(r.Inserted), //nolint:gosec // a run counts far fewer rows than an int32 holds
		Updated:    int32(r.Updated),  //nolint:gosec // see above
	}))
}
