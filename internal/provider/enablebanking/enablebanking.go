// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package enablebanking is the provider on top of the Enable Banking API. It
// maps the client's accounts, balances and transactions into the neutral types
// of package provider. No client type leaves the package.
//
// A Provider belongs to one session, the user's consent at one bank. The
// session id is a credential. The Provider never logs it and never puts it in
// an error.
//
// The field models of the client come from the vendor reference and have never
// run against the live API. Every Transaction keeps the original JSON in Raw,
// so a later remapping needs no new bank call.
//
// The call limit per day and the handling of provider.ErrConsentExpired belong
// to the caller, see internal/sync. This package only reports them.
//
// Identifiers:
//   - Account.ExternalID is the identification hash of the account when the
//     session names one, else the account uid. The uid changes with every new
//     session, the hash matches the same account across sessions. The ledger
//     keys rows by account, so a renewed consent must keep the account.
//   - Transaction.ExternalID is the entry reference, else the transaction id.
//     A row with neither is an error, no id is made up.
//
// The cursor is opaque. It carries the first day of the window, the
// continuation key of an unfinished page run and the newest booking date seen
// so far. See cursor.
package enablebanking

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

// ErrNoTransactionID means a transaction carries neither an entry reference
// nor a transaction id, so the ledger has no stable key for it.
var ErrNoTransactionID = errors.New("transaction has no entry reference and no transaction id")

// ErrInvalidResponse means the API answered with a value the provider cannot
// map. The text never carries the value.
var ErrInvalidResponse = errors.New("invalid response")

// ErrSessionNotAuthorised means the session is not authorised yet, or its
// status is unknown. The error also matches provider.ErrConsentExpired, so a
// caller that knows only the neutral sentinel sees a consent the user must
// grant again. A caller that must tell the two apart checks this one.
var ErrSessionNotAuthorised = errors.New("session not authorised")

// ErrUnknownAccount means the account id is not one of the session's accounts.
var ErrUnknownAccount = errors.New("enablebanking: unknown account")

// ErrInvalidCursor means the cursor does not come from this provider.
var ErrInvalidCursor = errors.New("invalid cursor")

// overlap is how far a finished run rewinds the next window. A pending row
// books later, and a bank may add a row late, so the next run reads some days
// again. The caller stores each row once by its ExternalID.
const overlap = 7 * 24 * time.Hour

const (
	cursorVersion = 1
	dateLayout    = "2006-01-02"
)

// Client is the part of the Enable Banking client the provider uses.
// *enablebanking.Client implements it.
type Client interface {
	GetSession(ctx context.Context, sessionID string) (*eb.Session, error)
	GetAccountDetails(ctx context.Context, accountUID string) (*eb.AccountDetails, error)
	GetBalances(ctx context.Context, accountUID string) ([]eb.Balance, error)
	GetTransactions(ctx context.Context, req eb.TransactionsRequest) (*eb.TransactionsPage, error)
}

var (
	_ provider.Provider = (*Provider)(nil)
	_ Client            = (*eb.Client)(nil)
)

// Provider reads one Enable Banking session.
type Provider struct {
	client    Client
	sessionID string

	mu      sync.Mutex
	session *sessionInfo
}

// sessionInfo is what one successful GetSession yields. The accounts of a
// session do not change, so it is read once.
type sessionInfo struct {
	// uids maps an ExternalID to the account uid the API needs in a path.
	uids       map[string]string
	order      []string
	validUntil time.Time
}

// New returns a Provider for the session. The caller owns the client and the
// session id.
func New(client Client, sessionID string) *Provider {
	return &Provider{client: client, sessionID: sessionID}
}

// load reads the session once. A failed read is not cached.
func (p *Provider) load(ctx context.Context) (*sessionInfo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.session != nil {
		return p.session, nil
	}

	s, err := p.client.GetSession(ctx, p.sessionID)
	if err != nil {
		return nil, mapError("get session", err)
	}

	// Only an authorised session is usable. A session that ended can come back
	// as a value and not as an error. One that is not yet authorised has
	// nothing to renew, and reading it would show no accounts as a success.
	switch s.Status {
	case eb.SessionAuthorized:
	case eb.SessionExpired, eb.SessionClosed, eb.SessionRevoked, eb.SessionCancelled, eb.SessionInvalid:
		return nil, fmt.Errorf("enablebanking: get session: status %s: %w", s.Status, provider.ErrConsentExpired)
	default:
		name := string(s.Status)
		if name == "" {
			name = "empty"
		}

		return nil, fmt.Errorf("enablebanking: get session: status %s: %w: %w", name, ErrSessionNotAuthorised, provider.ErrConsentExpired)
	}

	info := &sessionInfo{uids: map[string]string{}, validUntil: s.ValidUntil}

	add := func(uid, hash string) {
		if uid == "" {
			// The bank gives no access to this account.
			return
		}

		id := hash
		if id == "" {
			id = uid
		}

		if _, dup := info.uids[id]; !dup {
			info.order = append(info.order, id)
		}

		info.uids[id] = uid
	}

	switch {
	case len(s.Accounts) > 0:
		for _, a := range s.Accounts {
			add(a.UID, a.IdentificationHash)
		}
	case len(s.AccountsData) > 0:
		for _, a := range s.AccountsData {
			add(a.UID, a.IdentificationHash)
		}
	default:
		for _, uid := range s.AccountUIDs {
			add(uid, "")
		}
	}

	p.session = info

	return info, nil
}

func (s *sessionInfo) uid(accountID string) (string, error) {
	uid, ok := s.uids[accountID]
	if !ok {
		return "", ErrUnknownAccount
	}

	return uid, nil
}

// Accounts implements provider.Provider.
func (p *Provider) Accounts(ctx context.Context) ([]provider.Account, error) {
	info, err := p.load(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]provider.Account, 0, len(info.order))

	for _, id := range info.order {
		d, err := p.client.GetAccountDetails(ctx, info.uids[id])
		if err != nil {
			return nil, mapError("get account details", err)
		}

		out = append(out, provider.Account{
			ExternalID: id,
			Name:       accountName(d),
			Currency:   d.Currency,
			Kind:       accountKind(d.CashAccountType),
		})
	}

	return out, nil
}

// accountName prefers the name the bank gives and falls back to what else
// describes the account. It never uses an IBAN.
func accountName(d *eb.AccountDetails) string {
	for _, s := range []string{d.Name, d.Product, d.Details} {
		if s != "" {
			return s
		}
	}

	return ""
}

func accountKind(cashAccountType string) provider.AccountKind {
	switch cashAccountType {
	case "CACC":
		return provider.Checking
	case "SVGS":
		return provider.Savings
	case "CARD":
		return provider.Card
	case "CASH":
		return provider.Cash
	default:
		return provider.Other
	}
}

// balancePreference lists the balance types in the order the provider picks
// one. Booked balances come first, because the ledger is booked.
var balancePreference = []eb.BalanceType{
	eb.BalanceClosingBooked,
	eb.BalanceInterimBooked,
	eb.BalanceInterimAvailable,
	eb.BalanceClosingAvailable,
}

// Balances implements provider.Provider. It returns the one balance
// PickBalance chooses, or none when the bank sends no balance of a known type.
func (p *Provider) Balances(ctx context.Context, accountID string) ([]provider.Balance, error) {
	info, err := p.load(ctx)
	if err != nil {
		return nil, err
	}

	uid, err := info.uid(accountID)
	if err != nil {
		return nil, err
	}

	all, err := p.client.GetBalances(ctx, uid)
	if err != nil {
		return nil, mapError("get balances", err)
	}

	b, ok := eb.PickBalance(all, balancePreference...)
	if !ok {
		return []provider.Balance{}, nil
	}

	amount, err := parseAmount(b.Amount.Value)
	if err != nil {
		return nil, fmt.Errorf("enablebanking: balance: %w", err)
	}

	// A balance carries an indicator only on some banks. Without one the value
	// is taken as signed.
	if b.CreditDebitIndicator == string(eb.CreditDebitDebit) {
		amount = amount.Abs().Neg()
	}

	asOf := b.ReferenceDate
	if asOf.IsZero() {
		asOf = b.LastChangeDateTime
	}

	if !asOf.IsZero() {
		asOf = asOf.UTC().Truncate(24 * time.Hour)
	}

	return []provider.Balance{{Amount: amount, Currency: b.Amount.Currency, AsOf: asOf}}, nil
}

// cursor is the state between two Transactions calls. It travels as
// base64url JSON.
type cursor struct {
	V int `json:"v"`
	// From is the first day of the window, empty for the longest the bank gives.
	From string `json:"f,omitempty"`
	// Key is the continuation key of an unfinished run.
	Key string `json:"k,omitempty"`
	// Newest is the newest booking date seen in this run.
	Newest string `json:"n,omitempty"`
}

func decodeCursor(s string) (cursor, error) {
	if s == "" {
		return cursor{V: cursorVersion}, nil
	}

	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return cursor{}, ErrInvalidCursor
	}

	var c cursor
	if err := json.Unmarshal(raw, &c); err != nil || c.V != cursorVersion {
		return cursor{}, ErrInvalidCursor
	}

	for _, d := range []string{c.From, c.Newest} {
		if d == "" {
			continue
		}

		if _, err := time.Parse(dateLayout, d); err != nil {
			return cursor{}, ErrInvalidCursor
		}
	}

	return c, nil
}

func (c cursor) encode() string {
	// A struct of strings and an int always marshals.
	raw, _ := json.Marshal(c)

	return base64.RawURLEncoding.EncodeToString(raw)
}

// Transactions implements provider.Provider. One call fetches one page. While
// the API names a continuation key, More is true and NextCursor resumes there.
// The last page returns a cursor that starts a week before the newest booked
// row, so a pending row that books later comes back with its new status.
func (p *Provider) Transactions(ctx context.Context, accountID, cursorText string) (provider.Page, error) {
	info, err := p.load(ctx)
	if err != nil {
		return provider.Page{}, err
	}

	uid, err := info.uid(accountID)
	if err != nil {
		return provider.Page{}, err
	}

	cur, err := decodeCursor(cursorText)
	if err != nil {
		return provider.Page{}, fmt.Errorf("enablebanking: transactions: %w", err)
	}

	req := eb.TransactionsRequest{AccountUID: uid, ContinuationKey: cur.Key}

	if cur.From != "" {
		// The format was checked in decodeCursor.
		req.DateFrom, _ = time.Parse(dateLayout, cur.From)
	} else {
		req.Strategy = eb.StrategyLongest
	}

	page, err := p.client.GetTransactions(ctx, req)
	if err != nil {
		return provider.Page{}, mapError("get transactions", err)
	}

	newest := cur.Newest
	rows := make([]provider.Transaction, 0, len(page.Transactions))

	for _, t := range page.Transactions {
		row, ok, err := mapTransaction(t)
		if err != nil {
			return provider.Page{}, err
		}

		if !ok {
			continue
		}

		rows = append(rows, row)

		if row.Status == provider.Booked && !row.BookingDate.IsZero() {
			if day := row.BookingDate.UTC().Format(dateLayout); day > newest {
				newest = day
			}
		}
	}

	out := provider.Page{Transactions: rows}

	if page.ContinuationKey != "" {
		out.More = true
		out.NextCursor = cursor{V: cursorVersion, From: cur.From, Key: page.ContinuationKey, Newest: newest}.encode()

		return out, nil
	}

	next := cursor{V: cursorVersion, From: cur.From}

	if newest != "" {
		day, _ := time.Parse(dateLayout, newest)
		next.From = day.Add(-overlap).Format(dateLayout)
	}

	// Nothing booked and no earlier window: keep the caller's cursor.
	if next.From != "" {
		out.NextCursor = next.encode()
	}

	return out, nil
}

// mapTransaction maps one client transaction. ok is false for a row that does
// not belong in the ledger: cancelled, rejected, scheduled or of unknown
// status. Such a row never moved money.
func mapTransaction(t eb.Transaction) (provider.Transaction, bool, error) {
	var status provider.Status

	switch t.Status {
	case eb.TransactionStatusBooked:
		status = provider.Booked
	case eb.TransactionStatusPending, eb.TransactionStatusHold:
		status = provider.Pending
	default:
		return provider.Transaction{}, false, nil
	}

	id := t.EntryReference
	if id == "" {
		id = t.TransactionID
	}

	if id == "" {
		return provider.Transaction{}, false, fmt.Errorf("enablebanking: transaction: %w", ErrNoTransactionID)
	}

	amount, err := parseAmount(t.Amount.Value)
	if err != nil {
		return provider.Transaction{}, false, fmt.Errorf("enablebanking: transaction: %w", err)
	}

	row := provider.Transaction{
		ExternalID:  id,
		Status:      status,
		Currency:    t.Amount.Currency,
		Remittance:  strings.Join(t.RemittanceInformation, " "),
		BankCode:    t.BankTransactionCode.Code,
		BookingDate: t.BookingDate,
		ValueDate:   t.ValueDate,
		Raw:         append([]byte(nil), t.Raw...),
	}

	// The API sends the amount without a sign. The indicator gives the
	// direction. A spent amount is negative and names the creditor, a received
	// one is positive and names the debtor, like the other providers.
	switch t.CreditDebitIndicator {
	case eb.CreditDebitDebit:
		row.Amount = amount.Abs().Neg()
		row.Creditor = t.Creditor.Name
	case eb.CreditDebitCredit:
		row.Amount = amount.Abs()
		row.Debtor = t.Debtor.Name
	default:
		return provider.Transaction{}, false, fmt.Errorf("enablebanking: transaction: %w: no credit or debit indicator", ErrInvalidResponse)
	}

	return row, true, nil
}

// parseAmount reads a decimal string. The error never carries the value.
func parseAmount(s string) (money.Decimal, error) {
	d, err := money.Parse(s)
	if err != nil {
		return money.Decimal{}, fmt.Errorf("%w: amount is not a decimal number", ErrInvalidResponse)
	}

	return d, nil
}

// ConsentExpiry implements provider.Provider. It reads the session once and
// returns its ValidUntil. ok is false when the API names no end, which the
// client reports as the zero time.
func (p *Provider) ConsentExpiry(ctx context.Context) (time.Time, bool, error) {
	info, err := p.load(ctx)
	if err != nil {
		return time.Time{}, false, err
	}

	if info.validUntil.IsZero() {
		return time.Time{}, false, nil
	}

	return info.validUntil, true, nil
}

// mapError turns a client error into a neutral one. A revoked or closed
// consent maps to provider.ErrConsentExpired too: the user has to grant it
// again either way and the caller needs no second case. The other errors keep
// their chain, which carries the operation and status and no secret.
func mapError(op string, err error) error {
	switch {
	case errors.Is(err, eb.ErrConsentExpired), errors.Is(err, eb.ErrConsentRevoked):
		return fmt.Errorf("enablebanking: %s: %w", op, provider.ErrConsentExpired)
	case errors.Is(err, eb.ErrRateLimited):
		wait := eb.DefaultRateLimitWait

		var apiErr *eb.APIError
		if errors.As(err, &apiErr) && apiErr.RetryAfter > 0 {
			wait = apiErr.RetryAfter
		}

		return fmt.Errorf("enablebanking: %s: %w", op, &provider.RateLimitedError{RetryAfter: wait})
	default:
		return fmt.Errorf("enablebanking: %s: %w", op, err)
	}
}
