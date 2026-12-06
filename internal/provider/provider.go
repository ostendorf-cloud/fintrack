// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package provider defines the one interface every bank source sits behind,
// and the provider neutral types it speaks in. See docs/adr/0001. A provider
// is a subpackage that maps its own payload into these types. No provider
// specific type leaves its package.
package provider

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/money"
)

// ErrConsentExpired means the bank consent ran out. The user must grant it
// again before the next sync.
var ErrConsentExpired = errors.New("consent expired")

// RateLimitedError means the bank or its gateway refused a call because of a
// rate limit. A caller finds it with errors.As and a *RateLimitedError target,
// and waits RetryAfter before the next call.
type RateLimitedError struct {
	// RetryAfter is how long to wait. It is the provider's hint, not a promise.
	RetryAfter time.Duration
}

// Error implements error.
func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("rate limited, retry after %s", e.RetryAfter)
}

// ErrInvalidFile means an import file is malformed or has an unknown format.
var ErrInvalidFile = errors.New("invalid import file")

// Statement is what one import file yields. A file is not a Provider, it has
// no cursor and no consent.
type Statement struct {
	// Account is the account the file names, or nil when it names none, as a
	// CSV file does.
	Account      *Account
	Balances     []Balance
	Transactions []Transaction
}

// Status is the booking state of a transaction.
type Status string

// The two booking states.
const (
	Booked  Status = "booked"
	Pending Status = "pending"
)

// AccountKind is the kind of an account, not of a provider.
type AccountKind string

// The account kinds of docs/api.md.
const (
	Checking AccountKind = "checking"
	Savings  AccountKind = "savings"
	Card     AccountKind = "card"
	Depot    AccountKind = "depot"
	Wallet   AccountKind = "wallet"
	Prepaid  AccountKind = "prepaid"
	Cash     AccountKind = "cash"
	Other    AccountKind = "other"
)

// Account is one account at a provider.
type Account struct {
	// ExternalID is the provider's own id. It is stable across syncs.
	ExternalID string
	Name       string
	Currency   string
	Kind       AccountKind
}

// Balance is the amount on an account on one day.
type Balance struct {
	Amount   money.Decimal
	Currency string
	// AsOf is the day the balance holds for.
	AsOf time.Time
}

// Transaction is one booking or pending booking.
type Transaction struct {
	// ExternalID is the provider's own id. With the account it keys the ledger.
	ExternalID string
	Status     Status
	Amount     money.Decimal
	Currency   string
	Creditor   string
	Debtor     string
	Remittance string
	BankCode   string
	// BookingDate and ValueDate are zero when the provider sends none.
	BookingDate time.Time
	ValueDate   time.Time
	// Raw is the provider payload as JSON. The ledger keeps it next to the
	// row, so a later remapping needs no new bank call.
	Raw []byte
}

// Page is one answer of Transactions.
type Page struct {
	Transactions []Transaction
	// NextCursor is where the next call resumes. It is opaque to the caller.
	// An empty value keeps the cursor the caller passed.
	NextCursor string
	// More reports that another call with NextCursor returns further rows.
	More bool
}

// Provider is one bank source. An account is addressed by its ExternalID.
type Provider interface {
	// Accounts lists every account the provider exposes.
	Accounts(ctx context.Context) ([]Account, error)

	// Balances returns the current balances of one account.
	Balances(ctx context.Context, accountID string) ([]Balance, error)

	// Transactions returns the rows since cursor. An empty cursor starts at
	// the beginning. A provider may repeat rows around the cursor, so the
	// caller stores each row once by its ExternalID.
	Transactions(ctx context.Context, accountID, cursor string) (Page, error)

	// ConsentExpiry returns when the bank consent ends. ok is false for a
	// provider without a consent.
	ConsentExpiry(ctx context.Context) (expires time.Time, ok bool, err error)
}
