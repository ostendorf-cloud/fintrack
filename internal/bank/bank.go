// SPDX-License-Identifier: Elastic-2.0

// Package bank is what Cashflut needs from a provider of bank data. A provider maps its own types
// to these, and none of its types leaves its package. No error of a provider holds a key, a code, a
// session id or anything about an account.
package bank

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// ProviderEnableBanking names Enable Banking in the database and in the API.
const ProviderEnableBanking = "enablebanking"

// The errors a provider answers with. Every other error means that the request failed.
var (
	// ErrConsentExpired says that the consent of the session has ended.
	ErrConsentExpired = errors.New("the consent has expired")
	// ErrConsentRevoked says that the bank or the person closed the session.
	ErrConsentRevoked = errors.New("the consent was revoked")
	// ErrRateLimited says that the bank allows no further request for now.
	ErrRateLimited = errors.New("the bank limits the requests")
	// ErrRejected says that the provider does not accept the application id and key.
	ErrRejected = errors.New("the provider rejects the application")
	// ErrUnknownBank says that the list of the country has no bank of that name.
	ErrUnknownBank = errors.New("unknown bank")
)

// Credentials are the own application of a person at the provider.
type Credentials struct {
	ApplicationID string
	// PrivateKey is an RSA key in PEM.
	PrivateKey secret.String
}

// Provider makes the client of one application.
type Provider interface {
	// Client returns ErrRejected when the key cannot be read. It sends no request.
	Client(Credentials) (Client, error)
}

// Bank is a bank that can be connected.
type Bank struct {
	Name    string
	Country string
}

// ConsentRequest starts a consent.
type ConsentRequest struct {
	Bank        Bank
	State       string
	RedirectURL string
}

// Session is a given consent.
type Session struct {
	ID secret.String
	// ValidUntil is when the consent ends.
	ValidUntil time.Time
	Accounts   []Account
}

// The kinds of accounts.
const (
	KindCurrent = "current"
	KindSavings = "savings"
	KindCard    = "card"
	KindLoan    = "loan"
	KindOther   = "other"
)

// Account is one account of a session.
type Account struct {
	// UID names the account in this session only.
	UID string
	// IdentificationHash stays the same across sessions. It can be empty.
	IdentificationHash string
	IBAN               string
	Name               string
	// Currency has three capital letters.
	Currency string
	Kind     string
}

// Balance is the balance of an account at one day.
type Balance struct {
	// Amount is a signed decimal such as -12.34.
	Amount   string
	Currency string
	// Date is YYYY-MM-DD.
	Date string
}

// Transaction is one entry of an account.
type Transaction struct {
	// Reference is the entry reference of the bank. It can be empty or repeat.
	Reference string
	// BookingDate is YYYY-MM-DD. ValueDate can be empty.
	BookingDate string
	ValueDate   string
	// Amount is a signed decimal. Negative is spent.
	Amount               string
	Currency             string
	CounterpartyName     string
	CounterpartyIBAN     string
	Purpose              string
	BankCode             string
	MerchantCategoryCode string
	// Booked is false for a pending entry.
	Booked bool
	// Raw is the entry as the provider sent it.
	Raw json.RawMessage
}

// Client calls the provider with one application.
type Client interface {
	Banks(ctx context.Context, country string) ([]Bank, error)
	// Authorize starts a consent that lasts as long as the bank allows and returns the address the
	// person has to open.
	Authorize(ctx context.Context, request ConsentRequest) (string, error)
	// CreateSession trades the code of the redirect for a session.
	CreateSession(ctx context.Context, code string) (Session, error)
	// EndSession ends a consent.
	EndSession(ctx context.Context, sessionID secret.String) error
	// Balance returns the most current balance of an account, or false when the bank sends none.
	Balance(ctx context.Context, uid string) (Balance, bool, error)
	// Transactions calls yield once per page. from is YYYY-MM-DD, or empty for the longest history
	// the bank gives. An error of yield ends the read and is returned.
	Transactions(ctx context.Context, uid, from string, yield func([]Transaction) error) error
}
