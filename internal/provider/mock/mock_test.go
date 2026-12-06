// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package mock_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/provider/mock"
)

var clock = time.Date(2026, time.December, 15, 10, 0, 0, 0, time.UTC)

func newProvider(opts mock.Options) *mock.Provider {
	opts.Now = func() time.Time { return clock }

	return mock.New(opts)
}

// all follows the cursor until the provider reports no more rows.
func all(t *testing.T, p *mock.Provider, account string) []provider.Transaction {
	t.Helper()

	var (
		out    []provider.Transaction
		cursor string
	)

	for range 20 {
		page, err := p.Transactions(context.Background(), account, cursor)
		if err != nil {
			t.Fatalf("Transactions: %v", err)
		}

		out = append(out, page.Transactions...)
		cursor = page.NextCursor

		if !page.More {
			return out
		}
	}

	t.Fatal("paging did not end")

	return nil
}

func TestProvider_Accounts(t *testing.T) {
	t.Parallel()

	got, err := newProvider(mock.Options{}).Accounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if len(got) < 3 {
		t.Fatalf("got %d accounts, want several", len(got))
	}

	seen := map[string]bool{}

	for _, a := range got {
		if seen[a.ExternalID] || a.ExternalID == "" || a.Currency != "EUR" {
			t.Errorf("bad account %+v", a)
		}

		seen[a.ExternalID] = true
	}
}

func TestProvider_fixturesCoverTheScenarios(t *testing.T) {
	t.Parallel()

	txs := all(t, newProvider(mock.Options{}), mock.AccountGiro)
	txs = append(txs, all(t, newProvider(mock.Options{}), mock.AccountCard)...)

	// Two days after the cafe row of the month, so one row is still pending.
	late := mock.New(mock.Options{Now: func() time.Time { return time.Date(2026, time.December, 28, 9, 0, 0, 0, time.UTC) }})
	txs = append(txs, all(t, late, mock.AccountCard)...)

	tests := []struct {
		name  string
		match func(provider.Transaction) bool
	}{
		{"salary", func(tx provider.Transaction) bool { return tx.Debtor == "Example Corp GmbH" && tx.Amount.Sign() > 0 }},
		{"fixed cost", func(tx provider.Transaction) bool { return strings.Contains(tx.Remittance, "Rent") }},
		{"holiday", func(tx provider.Transaction) bool { return strings.Contains(tx.Remittance, "Holiday") }},
		{"subscription", func(tx provider.Transaction) bool { return strings.Contains(tx.Remittance, "subscription") }},
		{"tax relevant payment", func(tx provider.Transaction) bool { return strings.Contains(tx.Remittance, "Tax advice") }},
		{"pending row", func(tx provider.Transaction) bool { return tx.Status == provider.Pending }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for _, tx := range txs {
				if tt.match(tx) {
					return
				}
			}

			t.Error("no fixture row matches")
		})
	}
}

func TestProvider_deterministic(t *testing.T) {
	t.Parallel()

	a := all(t, newProvider(mock.Options{}), mock.AccountGiro)
	b := all(t, newProvider(mock.Options{}), mock.AccountGiro)

	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("lengths %d and %d", len(a), len(b))
	}

	ids := map[string]bool{}

	for i := range a {
		if a[i].ExternalID != b[i].ExternalID || !a[i].Amount.Equal(b[i].Amount) {
			t.Fatalf("row %d differs: %+v and %+v", i, a[i], b[i])
		}

		if ids[a[i].ExternalID] {
			t.Errorf("external id %s repeats", a[i].ExternalID)
		}

		ids[a[i].ExternalID] = true

		if !json.Valid(a[i].Raw) {
			t.Errorf("row %s carries no JSON payload", a[i].ExternalID)
		}
	}
}

func TestProvider_Transactions_paging(t *testing.T) {
	t.Parallel()

	p := newProvider(mock.Options{})

	first, err := p.Transactions(context.Background(), mock.AccountGiro, "")
	if err != nil {
		t.Fatal(err)
	}

	if !first.More || first.NextCursor == "" {
		t.Fatalf("first page = %d rows, more %v, cursor %q", len(first.Transactions), first.More, first.NextCursor)
	}

	if got := len(all(t, p, mock.AccountGiro)); got <= len(first.Transactions) {
		t.Errorf("paging returned %d rows, first page has %d", got, len(first.Transactions))
	}
}

func TestProvider_Transactions_cursor(t *testing.T) {
	t.Parallel()

	p := newProvider(mock.Options{})

	tests := []struct {
		name    string
		cursor  string
		wantErr bool
		minDate string
	}{
		{name: "empty cursor starts at the beginning"},
		{name: "cursor filters older rows", cursor: "2026-12-01", minDate: "2026-12-01"},
		{name: "bad cursor", cursor: "yesterday", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			page, err := p.Transactions(context.Background(), mock.AccountGiro, tt.cursor)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}

			for _, tx := range page.Transactions {
				if d := tx.BookingDate.Format("2006-01-02"); d < tt.minDate {
					t.Errorf("row %s dated %s is before the cursor", tx.ExternalID, d)
				}
			}
		})
	}
}

func TestProvider_pendingBecomesBooked(t *testing.T) {
	t.Parallel()

	cafeOf := func(now time.Time) provider.Transaction {
		p := mock.New(mock.Options{Now: func() time.Time { return now }})

		for _, tx := range all(t, p, mock.AccountCard) {
			if strings.Contains(tx.ExternalID, "202611-cafe") {
				return tx
			}
		}

		t.Fatal("no cafe row for November")

		return provider.Transaction{}
	}

	early := cafeOf(time.Date(2026, time.November, 28, 8, 0, 0, 0, time.UTC))
	late := cafeOf(time.Date(2026, time.December, 10, 8, 0, 0, 0, time.UTC))

	if early.Status != provider.Pending || late.Status != provider.Booked {
		t.Fatalf("status early %s, late %s", early.Status, late.Status)
	}

	if early.ExternalID != late.ExternalID {
		t.Errorf("external id changed from %s to %s", early.ExternalID, late.ExternalID)
	}
}

func TestProvider_Balances(t *testing.T) {
	t.Parallel()

	p := newProvider(mock.Options{})

	tests := []struct {
		name    string
		account string
		wantErr bool
	}{
		{name: "checking", account: mock.AccountGiro},
		{name: "depot with a fixed balance", account: mock.AccountDepot},
		{name: "unknown account", account: "nope", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := p.Balances(context.Background(), tt.account)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}

			if !tt.wantErr && (len(got) != 1 || got[0].Currency != "EUR") {
				t.Errorf("balances = %+v", got)
			}
		})
	}

	depot, err := p.Balances(context.Background(), mock.AccountDepot)
	if err != nil || !depot[0].Amount.Equal(money.MustParse("15000")) {
		t.Errorf("depot balance = %v, %v", depot, err)
	}
}

func TestProvider_ConsentExpiry(t *testing.T) {
	t.Parallel()

	got, ok, err := newProvider(mock.Options{}).ConsentExpiry(context.Background())
	if err != nil || !ok {
		t.Fatalf("ConsentExpiry = %v, %v, %v", got, ok, err)
	}

	if want := time.Date(2027, time.March, 15, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("expiry = %s, want %s", got, want)
	}

	fixed := time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC)

	got, _, _ = newProvider(mock.Options{ConsentExpiresAt: fixed}).ConsentExpiry(context.Background())
	if !got.Equal(fixed) {
		t.Errorf("override ignored: %s", got)
	}
}

func TestProvider_failureAndCancel(t *testing.T) {
	t.Parallel()

	boom := errors.New("bank down")
	p := newProvider(mock.Options{Err: boom, FailAfter: 1})

	if _, err := p.Transactions(context.Background(), mock.AccountGiro, ""); err != nil {
		t.Fatalf("first call: %v", err)
	}

	if _, err := p.Transactions(context.Background(), mock.AccountGiro, ""); !errors.Is(err, boom) {
		t.Fatalf("second call error = %v, want the injected one", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := newProvider(mock.Options{}).Accounts(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Accounts error = %v", err)
	}
}
