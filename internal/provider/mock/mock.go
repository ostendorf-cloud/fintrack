// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package mock is a provider with deterministic fixture data, so every
// feature is testable without a bank. All names and amounts are invented.
//
// The fixtures cover several accounts, a salary, fixed costs, a holiday, a
// subscription and a tax relevant payment. They span the last six calendar
// months before the injected clock. The same clock day always yields the same
// rows with the same external ids.
//
// The cursor is the booking date of the newest booked row. Transactions
// returns every row dated on or after it, so a row that was pending and is
// booked later comes back with the same external id and its new status.
package mock

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

const (
	// monthsBack is how many calendar months before the current one carry rows.
	monthsBack = 5

	// pageSize is small enough that the fixtures need several pages.
	pageSize = 40

	// pendingWindow is how long a row stays pending after its date.
	pendingWindow = 48 * time.Hour

	// consentDays is the lifetime of the mock consent from the clock.
	consentDays = 90

	cursorLayout = "2006-01-02"
)

// Account ids of the fixtures.
const (
	AccountGiro    = "mock-giro"
	AccountSavings = "mock-savings"
	AccountCard    = "mock-card"
	AccountDepot   = "mock-depot"
)

// Options tune the provider. The zero value is valid.
type Options struct {
	// Now is the clock. Nil is time.Now.
	Now func() time.Time

	// ConsentExpiresAt overrides the consent end. The zero value means 90
	// days after the clock.
	ConsentExpiresAt time.Time

	// Err is returned by Transactions from the call numbered FailAfter on,
	// counting from one. It lets a test cut a sync short.
	Err error

	// FailAfter is the number of Transactions calls that succeed before Err.
	FailAfter int
}

// Provider is the mock provider.
type Provider struct {
	opts  Options
	calls atomic.Int32
}

var _ provider.Provider = (*Provider)(nil)

// New returns a mock provider.
func New(opts Options) *Provider {
	if opts.Now == nil {
		opts.Now = time.Now
	}

	return &Provider{opts: opts}
}

type account struct {
	id       string
	name     string
	kind     provider.AccountKind
	opening  string
	fixedBal string // a depot has a balance and no transactions
}

var accounts = []account{
	{id: AccountGiro, name: "Giro Mock", kind: provider.Checking, opening: "1200.00"},
	{id: AccountSavings, name: "Tagesgeld Mock", kind: provider.Savings, opening: "5000.00"},
	{id: AccountCard, name: "Kreditkarte Mock", kind: provider.Card, opening: "-150.00"},
	{id: AccountDepot, name: "Depot Mock", kind: provider.Depot, fixedBal: "15000.00"},
}

// fixture is one recurring or one off row.
type fixture struct {
	slug       string
	account    string
	day        int
	amount     string
	creditor   string
	debtor     string
	remittance string
	// months lists the month offsets before the current month that carry the
	// row. Nil means every month.
	months []int
	// quarterly restricts the row to January, April, July and October.
	quarterly bool
	// monthName appends the month and year to the remittance.
	monthName bool
}

//nolint:gosec // invented fixture rows, G101 mistakes some names for credentials
var fixtures = []fixture{
	{slug: "salary", account: AccountGiro, day: 1, amount: "3200.00", debtor: "Example Corp GmbH", remittance: "Salary", monthName: true},
	{slug: "savings-out", account: AccountGiro, day: 2, amount: "-200.00", creditor: "Tagesgeld Mock", remittance: "Savings transfer"},
	{slug: "savings-in", account: AccountSavings, day: 2, amount: "200.00", debtor: "Giro Mock", remittance: "Savings transfer"},
	{slug: "rent", account: AccountGiro, day: 3, amount: "-950.00", creditor: "Muster Wohnungsbau", remittance: "Rent", monthName: true},
	{slug: "electricity", account: AccountGiro, day: 5, amount: "-64.00", creditor: "Stadtwerke Beispielstadt", remittance: "Electricity advance payment"},
	{slug: "internet", account: AccountGiro, day: 6, amount: "-39.99", creditor: "Netz Example GmbH", remittance: "Internet contract"},
	{slug: "grocery-a", account: AccountGiro, day: 8, amount: "-54.20", creditor: "Markt Beispiel", remittance: "Card payment groceries"},
	{slug: "streaming", account: AccountGiro, day: 10, amount: "-12.99", creditor: "Streamly", remittance: "Streamly subscription"},
	{slug: "gym", account: AccountGiro, day: 12, amount: "-29.90", creditor: "Fitness Muster", remittance: "Membership fee"},
	{slug: "insurance", account: AccountGiro, day: 15, amount: "-120.50", creditor: "Versicherung Beispiel AG", remittance: "Household insurance", quarterly: true},
	{slug: "grocery-b", account: AccountGiro, day: 16, amount: "-37.85", creditor: "Markt Beispiel", remittance: "Card payment groceries"},
	{slug: "grocery-c", account: AccountGiro, day: 23, amount: "-61.10", creditor: "Markt Beispiel", remittance: "Card payment groceries"},
	{slug: "holiday-hotel", account: AccountGiro, day: 14, amount: "-840.00", creditor: "Hotel Seeblick Beispiel", remittance: "Holiday lakeside hotel", months: []int{3}},
	{slug: "holiday-flight", account: AccountGiro, day: 25, amount: "-412.30", creditor: "Fluglinie Beispiel", remittance: "Holiday lakeside flights", months: []int{4}},
	{slug: "tax-advice", account: AccountGiro, day: 20, amount: "-240.00", creditor: "Beispiel Steuerberatung GmbH", remittance: "Tax advice annual return", months: []int{2}},
	{slug: "donation", account: AccountGiro, day: 21, amount: "-50.00", creditor: "Hilfsverein Beispiel e.V.", remittance: "Donation", months: []int{1}},
	{slug: "cloud", account: AccountCard, day: 9, amount: "-2.99", creditor: "Cloudbox", remittance: "Cloudbox storage subscription"},
	{slug: "shop", account: AccountCard, day: 18, amount: "-79.90", creditor: "Shop Beispiel", remittance: "Online order"},
	{slug: "cafe", account: AccountCard, day: 27, amount: "-4.80", creditor: "Cafe Beispiel", remittance: "Card payment cafe"},
	{slug: "holiday-dinner", account: AccountCard, day: 15, amount: "-86.40", creditor: "Strandbar Beispiel", remittance: "Holiday dinner", months: []int{3}},
	{slug: "holiday-boat", account: AccountCard, day: 17, amount: "-45.00", creditor: "Bootsverleih Beispiel", remittance: "Holiday boat rental", months: []int{3}},
}

// Accounts implements provider.Provider.
func (p *Provider) Accounts(ctx context.Context) ([]provider.Account, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("mock accounts: %w", err)
	}

	out := make([]provider.Account, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, provider.Account{ExternalID: a.id, Name: a.name, Currency: "EUR", Kind: a.kind})
	}

	return out, nil
}

// Balances implements provider.Provider. The balance is the opening amount
// plus every booked row up to the clock day.
func (p *Provider) Balances(ctx context.Context, accountID string) ([]provider.Balance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("mock balances: %w", err)
	}

	a, ok := findAccount(accountID)
	if !ok {
		return nil, fmt.Errorf("mock balances: unknown account %q", accountID)
	}

	start := a.opening
	if a.fixedBal != "" {
		start = a.fixedBal
	}

	total := money.MustParse(start)

	for _, tx := range p.rows(accountID) {
		if tx.Status == provider.Booked {
			total = total.Add(tx.Amount)
		}
	}

	return []provider.Balance{{Amount: total, Currency: "EUR", AsOf: p.today()}}, nil
}

// Transactions implements provider.Provider.
func (p *Provider) Transactions(ctx context.Context, accountID, cursor string) (provider.Page, error) {
	if err := ctx.Err(); err != nil {
		return provider.Page{}, fmt.Errorf("mock transactions: %w", err)
	}

	if p.opts.Err != nil && int(p.calls.Add(1)) > p.opts.FailAfter {
		return provider.Page{}, p.opts.Err
	}

	if _, ok := findAccount(accountID); !ok {
		return provider.Page{}, fmt.Errorf("mock transactions: unknown account %q", accountID)
	}

	fromText, skip, err := parseCursor(cursor)
	if err != nil {
		return provider.Page{}, fmt.Errorf("mock transactions: bad cursor: %w", err)
	}

	var rows []provider.Transaction

	newest := ""
	if cursor != "" {
		newest = fromText
	}

	for _, tx := range p.rows(accountID) {
		day := tx.BookingDate.Format(cursorLayout)
		if day < fromText {
			continue
		}

		rows = append(rows, tx)

		if tx.Status == provider.Booked && day > newest {
			newest = day
		}
	}

	if skip > len(rows) {
		skip = len(rows)
	}

	rows = rows[skip:]
	page := provider.Page{NextCursor: newest}

	if len(rows) > pageSize {
		rows, page.More = rows[:pageSize], true
		// A cursor inside a result set names where it starts and how many rows
		// to skip. The last page returns the plain date cursor.
		page.NextCursor = fmt.Sprintf("%s#%d", fromText, skip+pageSize)
	}

	page.Transactions = rows

	return page, nil
}

// parseCursor splits "date" or "date#skip". An empty cursor starts at the
// first row.
func parseCursor(cursor string) (from string, skip int, err error) {
	if cursor == "" {
		return "0001-01-01", 0, nil
	}

	date, skipText, hasSkip := strings.Cut(cursor, "#")

	if _, err := time.Parse(cursorLayout, date); err != nil {
		return "", 0, fmt.Errorf("parse date: %w", err)
	}

	if hasSkip {
		skip, err = strconv.Atoi(skipText)
		if err != nil || skip < 0 {
			return "", 0, fmt.Errorf("parse skip %q", skipText)
		}
	}

	return date, skip, nil
}

// ConsentExpiry implements provider.Provider.
func (p *Provider) ConsentExpiry(ctx context.Context) (time.Time, bool, error) {
	if err := ctx.Err(); err != nil {
		return time.Time{}, false, fmt.Errorf("mock consent: %w", err)
	}

	if !p.opts.ConsentExpiresAt.IsZero() {
		return p.opts.ConsentExpiresAt, true, nil
	}

	return p.today().AddDate(0, 0, consentDays), true, nil
}

func (p *Provider) today() time.Time {
	n := p.opts.Now().UTC()

	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func findAccount(id string) (account, bool) {
	for _, a := range accounts {
		if a.id == id {
			return a, true
		}
	}

	return account{}, false
}

// rows builds every row of one account up to the clock day, oldest first.
func (p *Provider) rows(accountID string) []provider.Transaction {
	today := p.today()
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)

	var out []provider.Transaction

	for offset := monthsBack; offset >= 0; offset-- {
		month := first.AddDate(0, -offset, 0)

		for _, f := range fixtures {
			if f.account != accountID || !f.inMonth(offset, month) {
				continue
			}

			booked := time.Date(month.Year(), month.Month(), f.day, 0, 0, 0, 0, time.UTC)
			if booked.After(today) {
				continue
			}

			out = append(out, f.transaction(month, booked, today))
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].BookingDate.Equal(out[j].BookingDate) {
			return out[i].BookingDate.Before(out[j].BookingDate)
		}

		return out[i].ExternalID < out[j].ExternalID
	})

	return out
}

func (f fixture) inMonth(offset int, month time.Time) bool {
	if f.quarterly && month.Month()%3 != 1 {
		return false
	}

	if f.months == nil {
		return true
	}

	for _, o := range f.months {
		if o == offset {
			return true
		}
	}

	return false
}

func (f fixture) transaction(month, booked, today time.Time) provider.Transaction {
	remittance := f.remittance
	if f.monthName {
		remittance += " " + month.Format("January 2006")
	}

	status := provider.Booked
	if f.slug == "cafe" && !booked.Before(today.Add(-pendingWindow)) {
		status = provider.Pending
	}

	raw, err := json.Marshal(map[string]string{
		"id":         f.slug + "-" + month.Format("200601"),
		"account":    f.account,
		"amount":     f.amount,
		"currency":   "EUR",
		"booked":     booked.Format(cursorLayout),
		"creditor":   f.creditor,
		"debtor":     f.debtor,
		"remittance": remittance,
		"state":      string(status),
	})
	if err != nil {
		// A map of strings always marshals. Keep the row without a payload.
		raw = []byte("{}")
	}

	return provider.Transaction{
		ExternalID:  f.account + "-" + month.Format("200601") + "-" + f.slug,
		Status:      status,
		Amount:      money.MustParse(f.amount),
		Currency:    "EUR",
		Creditor:    f.creditor,
		Debtor:      f.debtor,
		Remittance:  remittance,
		BankCode:    "MOCK",
		BookingDate: booked,
		ValueDate:   booked,
		Raw:         raw,
	}
}
