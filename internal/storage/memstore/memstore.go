// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package memstore is an in memory storage.Store for tests of the packages
// above storage. It keeps each tenant apart and answers the sentinels of the
// interface, but it models no transaction: a scope that fails keeps its
// writes. The scopes of one store run one at a time, which stands in for the
// row lock of the real implementation.
package memstore

import (
	"bytes"
	"context"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

type scopeKey struct{}

// ledger is the data of one tenant.
type ledger struct {
	connections  []storage.Connection
	accounts     []storage.Account
	balances     []storage.Balance
	transactions []storage.Transaction
	runs         []storage.SyncRun
	runResults   map[uuid.UUID]storage.SyncRunResult
}

// Store is the in memory store. Build it with New.
type Store struct {
	// The classification repositories are not modelled. A call on one that a
	// later method does not override panics.
	storage.ClassificationStore

	scope   sync.Mutex
	mu      sync.Mutex
	tenants map[uuid.UUID]*ledger
	// Raw keeps the payload of each provider transaction, by row id. The
	// domain type never reads it back, so a test looks here.
	raw map[uuid.UUID][]byte
	// refs backs the reference checks of the classification repository.
	refs Refs
}

var _ storage.Store = (*Store)(nil)

// New returns an empty store.
func New() *Store {
	return &Store{tenants: map[uuid.UUID]*ledger{}, raw: map[uuid.UUID][]byte{}}
}

// WithTenant implements storage.Scope.
func (s *Store) WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(context.Context) error) error {
	s.scope.Lock()
	defer s.scope.Unlock()

	return fn(context.WithValue(ctx, scopeKey{}, tenantID))
}

// WithLogin implements storage.Scope. The store holds no users.
func (s *Store) WithLogin(context.Context, string, func(context.Context) error) error {
	return storage.ErrNoScope
}

// Tenants is not backed by this store.
func (s *Store) Tenants() storage.TenantRepository { return nil }

// Users is not backed by this store.
func (s *Store) Users() storage.UserRepository { return nil }

// Connections returns the connection repository.
func (s *Store) Connections() storage.ConnectionRepository { return connections{s} }

// Accounts returns the account repository.
func (s *Store) Accounts() storage.AccountRepository { return accounts{s} }

// Balances returns the balance repository.
func (s *Store) Balances() storage.BalanceRepository { return balances{s} }

// Transactions returns the transaction repository.
func (s *Store) Transactions() storage.TransactionRepository { return transactions{s} }

// SyncRuns returns the sync run repository.
func (s *Store) SyncRuns() storage.SyncRunRepository { return syncRuns{s} }

// Raw returns the payload stored with a provider transaction.
func (s *Store) Raw(id uuid.UUID) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.raw[id]
}

// RunResult returns what a finished run recorded.
func (s *Store) RunResult(tenantID, runID uuid.UUID) (storage.SyncRunResult, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.tenants[tenantID]
	if !ok {
		return storage.SyncRunResult{}, false
	}

	r, ok := l.runResults[runID]

	return r, ok
}

// data returns the ledger of the scoped tenant.
func (s *Store) data(ctx context.Context) (*ledger, error) {
	id, ok := ctx.Value(scopeKey{}).(uuid.UUID)
	if !ok {
		return nil, storage.ErrNoScope
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.tenants[id]
	if !ok {
		l = &ledger{runResults: map[uuid.UUID]storage.SyncRunResult{}}
		s.tenants[id] = l
	}

	return l, nil
}

// ---- connections ----

type connections struct{ s *Store }

// Create stores a connection.
func (r connections) Create(ctx context.Context, c storage.Connection) (storage.Connection, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return storage.Connection{}, err
	}

	c.ID = uuid.New()
	c.Status = c.Kind.InitialStatus()
	c.CreatedAt = time.Now().UTC()
	l.connections = append(l.connections, c)

	return c, nil
}

// List returns the connections of the tenant.
func (r connections) List(ctx context.Context) ([]storage.Connection, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, err
	}

	return append([]storage.Connection(nil), l.connections...), nil
}

func (r connections) index(ctx context.Context, id uuid.UUID) (*ledger, int, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, 0, err
	}

	for i, c := range l.connections {
		if c.ID == id {
			return l, i, nil
		}
	}

	return nil, 0, storage.ErrNotFound
}

// Get returns one connection.
func (r connections) Get(ctx context.Context, id uuid.UUID) (storage.Connection, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Connection{}, err
	}

	return l.connections[i], nil
}

// Lock returns one connection. The scope mutex already serialises access.
func (r connections) Lock(ctx context.Context, id uuid.UUID) (storage.Connection, error) {
	return r.Get(ctx, id)
}

// SetSync records the outcome of a sync on the connection.
func (r connections) SetSync(ctx context.Context, id uuid.UUID, s storage.ConnectionSync) (storage.Connection, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Connection{}, err
	}

	c := &l.connections[i]
	c.Status = s.Status
	c.ConsentExpiresAt = s.ConsentExpiresAt

	if !s.LastSyncedAt.IsZero() {
		c.LastSyncedAt = s.LastSyncedAt
	}

	return *c, nil
}

// SetRetryNotBefore stores the time the provider asked to wait until.
func (r connections) SetRetryNotBefore(ctx context.Context, id uuid.UUID, t time.Time) (storage.Connection, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Connection{}, err
	}

	l.connections[i].RetryNotBefore = t

	return l.connections[i], nil
}

// SetAuthorisation stores a started authorisation.
func (r connections) SetAuthorisation(ctx context.Context, id uuid.UUID, a storage.ConnectionAuth) (storage.Connection, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Connection{}, err
	}

	l.connections[i].Auth = storage.ConnectionAuth{
		StateHash:   append([]byte(nil), a.StateHash...),
		ExpiresAt:   a.ExpiresAt,
		BankName:    a.BankName,
		BankCountry: a.BankCountry,
	}

	return l.connections[i], nil
}

// ClearAuthorisation drops a stored authorisation.
func (r connections) ClearAuthorisation(ctx context.Context, id uuid.UUID) (storage.Connection, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Connection{}, err
	}

	l.connections[i].Auth = storage.ConnectionAuth{}

	return l.connections[i], nil
}

// CompleteAuthorisation stores the session and activates the connection.
func (r connections) CompleteAuthorisation(ctx context.Context, id uuid.UUID, session []byte, consentExpiresAt time.Time) (storage.Connection, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Connection{}, err
	}

	c := &l.connections[i]
	c.ProviderSession = append([]byte(nil), session...)
	c.ConsentExpiresAt = consentExpiresAt
	c.Status = storage.StatusActive
	c.Auth = storage.ConnectionAuth{}

	return *c, nil
}

// Delete removes a connection and everything below it.
func (r connections) Delete(ctx context.Context, id uuid.UUID) error {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return err
	}

	owned := map[uuid.UUID]bool{}
	keptAccounts := l.accounts[:0:0]

	for _, a := range l.accounts {
		if a.ConnectionID == id {
			owned[a.ID] = true

			continue
		}

		keptAccounts = append(keptAccounts, a)
	}

	l.accounts = keptAccounts

	keptTx := l.transactions[:0:0]

	for _, t := range l.transactions {
		if !owned[t.AccountID] {
			keptTx = append(keptTx, t)
		}
	}

	l.transactions = keptTx

	keptBal := l.balances[:0:0]

	for _, b := range l.balances {
		if !owned[b.AccountID] {
			keptBal = append(keptBal, b)
		}
	}

	l.balances = keptBal

	keptRuns := l.runs[:0:0]

	for _, run := range l.runs {
		if run.ConnectionID != id {
			keptRuns = append(keptRuns, run)
		}
	}

	l.runs = keptRuns
	l.connections = append(l.connections[:i], l.connections[i+1:]...)

	return nil
}

// ---- accounts ----

type accounts struct{ s *Store }

// Create stores an account.
func (r accounts) Create(ctx context.Context, a storage.Account) (storage.Account, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return storage.Account{}, err
	}

	known := false

	for _, c := range l.connections {
		known = known || c.ID == a.ConnectionID
	}

	if !known {
		return storage.Account{}, storage.ErrNotFound
	}

	for _, other := range l.accounts {
		if a.ExternalID != "" && other.ConnectionID == a.ConnectionID && other.ExternalID == a.ExternalID {
			return storage.Account{}, storage.ErrConflict
		}
	}

	if a.SharePercent.IsZero() {
		a.SharePercent = money.FromInt(100)
	}

	a.ID = uuid.New()
	a.CreatedAt = time.Now().UTC()
	l.accounts = append(l.accounts, a)

	return a, nil
}

// List returns the accounts of the tenant.
func (r accounts) List(ctx context.Context) ([]storage.Account, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, err
	}

	return append([]storage.Account(nil), l.accounts...), nil
}

// ListByConnection returns the accounts of one connection.
func (r accounts) ListByConnection(ctx context.Context, connectionID uuid.UUID) ([]storage.Account, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, err
	}

	var out []storage.Account

	for _, a := range l.accounts {
		if a.ConnectionID == connectionID {
			out = append(out, a)
		}
	}

	return out, nil
}

func (r accounts) index(ctx context.Context, id uuid.UUID) (*ledger, int, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, 0, err
	}

	for i, a := range l.accounts {
		if a.ID == id {
			return l, i, nil
		}
	}

	return nil, 0, storage.ErrNotFound
}

// Get returns one account.
func (r accounts) Get(ctx context.Context, id uuid.UUID) (storage.Account, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Account{}, err
	}

	return l.accounts[i], nil
}

// FindByExternalID returns the account of a connection with the given external id.
func (r accounts) FindByExternalID(ctx context.Context, connectionID uuid.UUID, externalID string) (storage.Account, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return storage.Account{}, err
	}

	for _, a := range l.accounts {
		if a.ConnectionID == connectionID && a.ExternalID == externalID && externalID != "" {
			return a, nil
		}
	}

	return storage.Account{}, storage.ErrNotFound
}

// Update applies the set fields of a patch.
func (r accounts) Update(ctx context.Context, id uuid.UUID, p storage.AccountPatch) (storage.Account, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Account{}, err
	}

	a := &l.accounts[i]

	if p.Name != nil {
		a.Name = *p.Name
	}

	if p.SharePercent != nil {
		a.SharePercent = *p.SharePercent
	}

	if p.Archived != nil {
		a.Archived = *p.Archived
	}

	return *a, nil
}

// SetCursor stores the transaction sync cursor of an account.
func (r accounts) SetCursor(ctx context.Context, id uuid.UUID, cursor string) error {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return err
	}

	l.accounts[i].SyncCursor = cursor

	return nil
}

// ---- balances ----

type balances struct{ s *Store }

func (r balances) insert(ctx context.Context, b storage.Balance, source string, replace bool) (storage.Balance, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return storage.Balance{}, err
	}

	known := false

	for _, a := range l.accounts {
		known = known || a.ID == b.AccountID
	}

	if !known {
		return storage.Balance{}, storage.ErrNotFound
	}

	b.Source = source

	for i, other := range l.balances {
		if other.AccountID == b.AccountID && other.Source == source && other.AsOf.Equal(b.AsOf) {
			if !replace {
				return storage.Balance{}, storage.ErrConflict
			}

			b.ID = other.ID
			l.balances[i] = b

			return b, nil
		}
	}

	b.ID = uuid.New()
	l.balances = append(l.balances, b)

	return b, nil
}

// Create stores a manual balance.
func (r balances) Create(ctx context.Context, b storage.Balance) (storage.Balance, error) {
	return r.insert(ctx, b, storage.SourceManual, false)
}

// UpsertProvider stores a provider balance once per account and day.
func (r balances) UpsertProvider(ctx context.Context, b storage.Balance) (storage.Balance, error) {
	return r.insert(ctx, b, storage.SourceProvider, true)
}

// List returns the balances of an account in a date range.
func (r balances) List(ctx context.Context, accountID uuid.UUID, from, to time.Time) ([]storage.Balance, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, err
	}

	var out []storage.Balance

	for _, b := range l.balances {
		if b.AccountID != accountID || (!from.IsZero() && b.AsOf.Before(from)) || (!to.IsZero() && b.AsOf.After(to)) {
			continue
		}

		out = append(out, b)
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].AsOf.Before(out[j].AsOf) })

	return out, nil
}

// ---- transactions ----

type transactions struct{ s *Store }

func (r transactions) insert(ctx context.Context, t storage.Transaction, source string) (storage.Transaction, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return storage.Transaction{}, err
	}

	known := false

	for _, a := range l.accounts {
		known = known || a.ID == t.AccountID
	}

	if !known {
		return storage.Transaction{}, storage.ErrNotFound
	}

	t.ID = uuid.New()
	t.Source = source

	r.s.mu.Lock()
	r.s.raw[t.ID] = append([]byte(nil), t.Raw...)
	r.s.mu.Unlock()

	t.Raw = nil
	l.transactions = append(l.transactions, t)

	return t, nil
}

// CreateManual stores a manual transaction.
func (r transactions) CreateManual(ctx context.Context, t storage.Transaction) (storage.Transaction, error) {
	t.ExternalID = ""

	return r.insert(ctx, t, storage.SourceManual)
}

// UpsertProvider stores a provider transaction once per account and external id.
func (r transactions) UpsertProvider(ctx context.Context, t storage.Transaction) (storage.UpsertResult, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return storage.Unchanged, err
	}

	for i, other := range l.transactions {
		if other.AccountID != t.AccountID || other.ExternalID != t.ExternalID || other.Source != storage.SourceProvider {
			continue
		}

		same := other.Status == t.Status && other.Amount.Equal(t.Amount) && other.Currency == t.Currency &&
			other.Creditor == t.Creditor && other.Debtor == t.Debtor && other.Remittance == t.Remittance &&
			other.BankCode == t.BankCode && other.BookingDate.Equal(t.BookingDate) && other.ValueDate.Equal(t.ValueDate)
		if same {
			return storage.Unchanged, nil
		}

		// The fields a user set stay.
		t.ID, t.Source = other.ID, other.Source
		t.CategoryID, t.ProjectID = other.CategoryID, other.ProjectID
		t.TaxYear, t.TaxNote, t.ManualFields = other.TaxYear, other.TaxNote, other.ManualFields

		r.s.mu.Lock()
		r.s.raw[t.ID] = append([]byte(nil), t.Raw...)
		r.s.mu.Unlock()

		t.Raw = nil
		l.transactions[i] = t

		return storage.Updated, nil
	}

	if _, err := r.insert(ctx, t, storage.SourceProvider); err != nil {
		return storage.Unchanged, err
	}

	return storage.Inserted, nil
}

func (r transactions) index(ctx context.Context, id uuid.UUID) (*ledger, int, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, 0, err
	}

	for i, t := range l.transactions {
		if t.ID == id {
			return l, i, nil
		}
	}

	return nil, 0, storage.ErrNotFound
}

// Get returns one transaction.
func (r transactions) Get(ctx context.Context, id uuid.UUID) (storage.Transaction, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Transaction{}, err
	}

	return l.transactions[i], nil
}

// List returns transactions matching the filter, newest first.
func (r transactions) List(ctx context.Context, f storage.TransactionFilter) ([]storage.Transaction, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, err
	}

	var out []storage.Transaction

	for _, t := range l.transactions {
		if matches(t, f) {
			out = append(out, t)
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].BookingDate.Equal(out[j].BookingDate) {
			return out[i].BookingDate.After(out[j].BookingDate)
		}

		return bytes.Compare(out[i].ID[:], out[j].ID[:]) > 0
	})

	if f.After != nil {
		kept := out[:0:0]

		for _, t := range out {
			if t.BookingDate.Before(f.After.Date) ||
				(t.BookingDate.Equal(f.After.Date) && bytes.Compare(t.ID[:], f.After.ID[:]) < 0) {
				kept = append(kept, t)
			}
		}

		out = kept
	}

	if f.Limit > 0 && len(out) > f.Limit {
		out = out[:f.Limit]
	}

	return out, nil
}

func matches(t storage.Transaction, f storage.TransactionFilter) bool {
	switch {
	case f.AccountID != nil && t.AccountID != *f.AccountID:
		return false
	case f.CategoryID != nil && (t.CategoryID == nil || *t.CategoryID != *f.CategoryID):
		return false
	case f.ProjectID != nil && (t.ProjectID == nil || *t.ProjectID != *f.ProjectID):
		return false
	case f.TagID != nil && !slices.Contains(t.TagIDs, *f.TagID):
		return false
	case f.Status != "" && t.Status != f.Status:
		return false
	case !f.From.IsZero() && (t.BookingDate.IsZero() || t.BookingDate.Before(f.From)):
		return false
	case !f.To.IsZero() && (t.BookingDate.IsZero() || t.BookingDate.After(f.To)):
		return false
	case f.MinAmount != nil && t.Amount.Cmp(*f.MinAmount) < 0:
		return false
	case f.MaxAmount != nil && t.Amount.Cmp(*f.MaxAmount) > 0:
		return false
	case f.TaxFlag != nil && (t.TaxYear != nil) != *f.TaxFlag:
		return false
	}

	if f.Query != "" {
		q := strings.ToLower(f.Query)
		hay := strings.ToLower(t.Creditor + "\n" + t.Debtor + "\n" + t.Remittance)

		if !strings.Contains(hay, q) {
			return false
		}
	}

	return true
}

// UpdateManual patches the own fields of a manual transaction.
func (r transactions) UpdateManual(ctx context.Context, id uuid.UUID, p storage.TransactionPatch) (storage.Transaction, error) {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return storage.Transaction{}, err
	}

	t := &l.transactions[i]
	if t.Source != storage.SourceManual {
		return storage.Transaction{}, storage.ErrNotFound
	}

	if p.Amount != nil {
		t.Amount = *p.Amount
	}

	if p.Currency != nil {
		t.Currency = *p.Currency
	}

	if p.Creditor != nil {
		t.Creditor = *p.Creditor
	}

	if p.Debtor != nil {
		t.Debtor = *p.Debtor
	}

	if p.Remittance != nil {
		t.Remittance = *p.Remittance
	}

	if p.Status != nil {
		t.Status = *p.Status
	}

	if p.BookingDate != nil {
		t.BookingDate = *p.BookingDate
	}

	if p.ValueDate != nil {
		t.ValueDate = *p.ValueDate
	}

	return *t, nil
}

// DeleteManual removes a manual transaction.
func (r transactions) DeleteManual(ctx context.Context, id uuid.UUID) error {
	l, i, err := r.index(ctx, id)
	if err != nil {
		return err
	}

	if l.transactions[i].Source != storage.SourceManual {
		return storage.ErrNotFound
	}

	l.transactions = append(l.transactions[:i], l.transactions[i+1:]...)

	return nil
}

// Amounts returns the dated amounts of an account.
func (r transactions) Amounts(ctx context.Context, accountID uuid.UUID) ([]storage.Amount, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, err
	}

	var out []storage.Amount

	for _, t := range l.transactions {
		if t.AccountID == accountID && !t.BookingDate.IsZero() {
			out = append(out, storage.Amount{Date: t.BookingDate, Amount: t.Amount})
		}
	}

	return out, nil
}

// ---- sync runs ----

type syncRuns struct{ s *Store }

// Start records a running sync.
func (r syncRuns) Start(ctx context.Context, connectionID uuid.UUID, at time.Time) (storage.SyncRun, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return storage.SyncRun{}, err
	}

	run := storage.SyncRun{ID: uuid.New(), ConnectionID: connectionID, StartedAt: at, Status: storage.RunRunning}
	l.runs = append(l.runs, run)

	return run, nil
}

// Since returns the runs of a connection started at or after the given time.
func (r syncRuns) Since(ctx context.Context, connectionID uuid.UUID, since time.Time) ([]storage.SyncRun, error) {
	l, err := r.s.data(ctx)
	if err != nil {
		return nil, err
	}

	var out []storage.SyncRun

	for _, run := range l.runs {
		if run.ConnectionID == connectionID && run.StartedAt.After(since) {
			out = append(out, run)
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].StartedAt.Before(out[j].StartedAt) })

	return out, nil
}

// Finish records the result of a run.
func (r syncRuns) Finish(ctx context.Context, id uuid.UUID, res storage.SyncRunResult) error {
	l, err := r.s.data(ctx)
	if err != nil {
		return err
	}

	for i := range l.runs {
		if l.runs[i].ID == id {
			l.runs[i].Status = res.Status
			l.runs[i].FinishedAt = res.FinishedAt
			l.runResults[id] = res

			return nil
		}
	}

	return storage.ErrNotFound
}
