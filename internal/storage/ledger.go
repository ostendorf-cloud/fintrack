// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package storage

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
)

// ConnectionKind is the provider kind of a connection. It lives on the
// connection, never on an account.
type ConnectionKind string

// The connection kinds of docs/api.md.
const (
	KindMock          ConnectionKind = "mock"
	KindManual        ConnectionKind = "manual"
	KindBalanceOnly   ConnectionKind = "balance_only"
	KindFileImport    ConnectionKind = "file_import"
	KindEnableBanking ConnectionKind = "enablebanking"
	KindPayPal        ConnectionKind = "paypal"
)

// Valid reports whether k is one of the known kinds.
func (k ConnectionKind) Valid() bool {
	switch k {
	case KindMock, KindManual, KindBalanceOnly, KindFileImport, KindEnableBanking, KindPayPal:
		return true
	default:
		return false
	}
}

// Entered reports whether the user enters the data of this kind by hand.
func (k ConnectionKind) Entered() bool { return k == KindManual || k == KindBalanceOnly }

// InitialStatus is the status of a new connection of this kind. A kind with a
// consent starts pending, every other kind starts active.
func (k ConnectionKind) InitialStatus() string {
	if k == KindEnableBanking {
		return StatusPending
	}

	return StatusActive
}

// Connection statuses.
const (
	StatusPending  = "pending"
	StatusActive   = "active"
	StatusExpiring = "expiring"
	StatusExpired  = "expired"
	StatusError    = "error"
)

// Source says who wrote a row.
const (
	SourceProvider = "provider"
	SourceManual   = "manual"
)

// Connection links one provider to the tenant. A zero time means none.
type Connection struct {
	ID               uuid.UUID
	Kind             ConnectionKind
	Name             string
	Status           string
	ConsentExpiresAt time.Time
	LastSyncedAt     time.Time
	CreatedAt        time.Time

	// RetryNotBefore is the time until which the provider asked to wait after
	// a rate limited run. A time in the past has no effect.
	RetryNotBefore time.Time

	// ProviderSession is the session id of the provider, encrypted. It is
	// empty for a kind without one. Never put it in a response or a log.
	ProviderSession []byte
	// Auth is the started authorisation. The zero value means none.
	Auth ConnectionAuth
}

// ConnectionAuth is the authorisation a connection has started at its bank.
// The state itself is never stored, only its hash.
type ConnectionAuth struct {
	StateHash   []byte
	ExpiresAt   time.Time
	BankName    string
	BankCountry string
}

// Started reports whether an authorisation is stored.
func (a ConnectionAuth) Started() bool { return len(a.StateHash) > 0 }

// ConnectionSync is what a sync writes back to its connection.
type ConnectionSync struct {
	Status string
	// ConsentExpiresAt replaces the stored value. A zero time clears it.
	ConsentExpiresAt time.Time
	// LastSyncedAt is kept when zero.
	LastSyncedAt time.Time
}

// Account is one account of a connection.
type Account struct {
	ID           uuid.UUID
	ConnectionID uuid.UUID
	// ExternalID is the provider's own id. It is empty for a manual account.
	ExternalID   string
	Name         string
	Currency     string
	Kind         string
	SharePercent money.Decimal
	Archived     bool
	SyncCursor   string
	CreatedAt    time.Time
}

// AccountPatch names the fields a PATCH changes. A nil field stays.
type AccountPatch struct {
	Name         *string
	SharePercent *money.Decimal
	Archived     *bool
}

// Balance is the amount on an account on one day.
type Balance struct {
	ID        uuid.UUID
	AccountID uuid.UUID
	Amount    money.Decimal
	Currency  string
	AsOf      time.Time
	Source    string
}

// Transaction is one ledger row. A zero date means none. The raw payload is
// never read back.
type Transaction struct {
	ID         uuid.UUID
	AccountID  uuid.UUID
	Source     string
	ExternalID string
	Status     string
	Amount     money.Decimal
	Currency   string
	Creditor   string
	Debtor     string
	Remittance string
	BankCode   string

	BookingDate time.Time
	ValueDate   time.Time

	CategoryID   *uuid.UUID
	ProjectID    *uuid.UUID
	TaxYear      *int
	TaxNote      string
	ManualFields []string
	// TagIDs is read with a row from the store. A write of the row ignores
	// it, the classification repository sets the tags.
	TagIDs []uuid.UUID

	// Raw is the provider payload. It is written on insert and never read.
	Raw []byte
}

// View returns the classified form of the row, as the API answers it.
func (t Transaction) View() TransactionView {
	v := TransactionView{
		ID: t.ID, AccountID: t.AccountID, Source: t.Source, ExternalID: t.ExternalID,
		Status: t.Status, Amount: t.Amount, Currency: t.Currency,
		Creditor: t.Creditor, Debtor: t.Debtor, Remittance: t.Remittance, BankCode: t.BankCode,
		CategoryID: t.CategoryID, ProjectID: t.ProjectID,
		ManualFields: slices.Clone(t.ManualFields), TagIDs: slices.Clone(t.TagIDs),
	}

	if !t.BookingDate.IsZero() {
		d := t.BookingDate
		v.BookingDate = &d
	}

	if !t.ValueDate.IsZero() {
		d := t.ValueDate
		v.ValueDate = &d
	}

	if t.TaxYear != nil {
		v.TaxFlag = &TaxFlag{TaxYear: *t.TaxYear, Note: t.TaxNote}
	}

	return v
}

// TransactionPatch names the own fields of a manual transaction a PATCH
// changes. A nil field stays.
type TransactionPatch struct {
	Amount      *money.Decimal
	Currency    *string
	Creditor    *string
	Debtor      *string
	Remittance  *string
	Status      *string
	BookingDate *time.Time
	ValueDate   *time.Time
}

// TransactionCursor is the position after the last row of a page.
type TransactionCursor struct {
	// Date is the booking date, the zero time for a row without one.
	Date time.Time
	ID   uuid.UUID
}

// TransactionFilter selects transactions. A zero field does not filter.
type TransactionFilter struct {
	AccountID  *uuid.UUID
	CategoryID *uuid.UUID
	ProjectID  *uuid.UUID
	TagID      *uuid.UUID
	Status     string
	From       time.Time
	To         time.Time
	MinAmount  *money.Decimal
	MaxAmount  *money.Decimal
	TaxFlag    *bool
	// Query is a plain text, matched in creditor, debtor and remittance.
	Query string
	// After continues behind the last row of the previous page.
	After *TransactionCursor
	// Limit is the number of rows returned at most.
	Limit int
}

// Amount is the date and amount of one booking.
type Amount struct {
	Date   time.Time
	Amount money.Decimal
}

// UpsertResult says what a write of a provider row did.
type UpsertResult int

// The three outcomes of UpsertProvider.
const (
	Inserted UpsertResult = iota
	Updated
	Unchanged
)

// SyncRun is one sync call.
type SyncRun struct {
	ID           uuid.UUID
	ConnectionID uuid.UUID
	StartedAt    time.Time
	FinishedAt   time.Time
	Status       string
}

// Sync run statuses.
const (
	RunRunning   = "running"
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
)

// SyncRunResult closes a run.
type SyncRunResult struct {
	Status     string
	ErrorCode  string
	FinishedAt time.Time
	Inserted   int
	Updated    int
}

// ConnectionRepository stores provider connections.
type ConnectionRepository interface {
	Create(ctx context.Context, c Connection) (Connection, error)
	List(ctx context.Context) ([]Connection, error)
	Get(ctx context.Context, id uuid.UUID) (Connection, error)
	// Lock reads a connection and holds a row lock until the scope ends, so
	// two callers of one connection run one after the other.
	Lock(ctx context.Context, id uuid.UUID) (Connection, error)
	// SetSync writes the outcome of a sync.
	SetSync(ctx context.Context, id uuid.UUID, s ConnectionSync) (Connection, error)
	// SetRetryNotBefore stores the time the provider asked to wait until. A zero
	// time clears it.
	SetRetryNotBefore(ctx context.Context, id uuid.UUID, t time.Time) (Connection, error)
	// SetAuthorisation stores a started authorisation, replacing an earlier one.
	SetAuthorisation(ctx context.Context, id uuid.UUID, a ConnectionAuth) (Connection, error)
	// ClearAuthorisation drops a stored authorisation.
	ClearAuthorisation(ctx context.Context, id uuid.UUID) (Connection, error)
	// CompleteAuthorisation stores the encrypted provider session and the end
	// of the consent, sets the status active and drops the authorisation.
	CompleteAuthorisation(ctx context.Context, id uuid.UUID, session []byte, consentExpiresAt time.Time) (Connection, error)
	// Delete removes the connection with its accounts, balances,
	// transactions and sync runs.
	Delete(ctx context.Context, id uuid.UUID) error
}

// AccountRepository stores accounts.
type AccountRepository interface {
	// Create stores a. A taken external id answers ErrConflict.
	Create(ctx context.Context, a Account) (Account, error)
	List(ctx context.Context) ([]Account, error)
	ListByConnection(ctx context.Context, connectionID uuid.UUID) ([]Account, error)
	Get(ctx context.Context, id uuid.UUID) (Account, error)
	// FindByExternalID answers ErrNotFound for an unknown id.
	FindByExternalID(ctx context.Context, connectionID uuid.UUID, externalID string) (Account, error)
	Update(ctx context.Context, id uuid.UUID, p AccountPatch) (Account, error)
	SetCursor(ctx context.Context, id uuid.UUID, cursor string) error
}

// BalanceRepository stores balances.
type BalanceRepository interface {
	// Create stores a manual balance. A second one for the same day answers
	// ErrConflict.
	Create(ctx context.Context, b Balance) (Balance, error)
	// UpsertProvider stores the provider balance of one day, replacing an
	// earlier one of that day.
	UpsertProvider(ctx context.Context, b Balance) (Balance, error)
	// List returns the balances of an account, oldest first. A zero bound is
	// open.
	List(ctx context.Context, accountID uuid.UUID, from, to time.Time) ([]Balance, error)
}

// TransactionRepository stores the ledger.
type TransactionRepository interface {
	// CreateManual stores a row with source manual.
	CreateManual(ctx context.Context, t Transaction) (Transaction, error)
	// UpsertProvider stores a row of a provider once by its account and
	// external id. A second write updates the fields the provider owns and
	// keeps every field the user set.
	UpsertProvider(ctx context.Context, t Transaction) (UpsertResult, error)
	Get(ctx context.Context, id uuid.UUID) (Transaction, error)
	// List returns the newest booking first.
	List(ctx context.Context, f TransactionFilter) ([]Transaction, error)
	// UpdateManual changes the own fields of a manual row. A provider row
	// answers ErrNotFound.
	UpdateManual(ctx context.Context, id uuid.UUID, p TransactionPatch) (Transaction, error)
	// DeleteManual removes a manual row. A provider row answers ErrNotFound.
	DeleteManual(ctx context.Context, id uuid.UUID) error
	// Amounts returns the dated amounts of an account.
	Amounts(ctx context.Context, accountID uuid.UUID) ([]Amount, error)
}

// SyncRunRepository stores the calls of a connection.
type SyncRunRepository interface {
	Start(ctx context.Context, connectionID uuid.UUID, at time.Time) (SyncRun, error)
	// Since lists the runs that started after since, oldest first.
	Since(ctx context.Context, connectionID uuid.UUID, since time.Time) ([]SyncRun, error)
	Finish(ctx context.Context, id uuid.UUID, r SyncRunResult) error
}
