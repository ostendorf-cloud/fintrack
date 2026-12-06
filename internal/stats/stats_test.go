// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package stats_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/stats"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// fixture is a deterministic in-code ledger behind stats.Source.
type fixture struct{ entries []storage.StatEntry }

func (f fixture) Entries(_ context.Context, from, to time.Time) ([]storage.StatEntry, error) {
	var out []storage.StatEntry

	for _, e := range f.entries {
		if !e.Date.Before(from) && !e.Date.After(to) {
			out = append(out, e)
		}
	}

	return out, nil
}

type failing struct{}

func (failing) Entries(context.Context, time.Time, time.Time) ([]storage.StatEntry, error) {
	return nil, errors.New("down")
}

func dec(t *testing.T, s string) money.Decimal {
	t.Helper()

	d, err := money.Parse(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}

	return d
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// build makes entries with a 100 percent share unless share is set.
type builder struct {
	t       *testing.T
	entries []storage.StatEntry
}

func (b *builder) add(date time.Time, amount, creditor, currency, share string, cat *uuid.UUID) {
	b.t.Helper()

	b.entries = append(b.entries, storage.StatEntry{
		Date: date, Amount: dec(b.t, amount), Currency: currency, Creditor: creditor,
		CategoryID: cat, SharePercent: dec(b.t, share),
	})
}

// monthly adds one charge per month from start for n months, on day d.
func (b *builder) monthly(y int, m time.Month, d, n int, amount, creditor string) {
	for i := range n {
		b.add(day(y, m+time.Month(i), d), amount, creditor, "EUR", "100", nil)
	}
}

func TestService_Leftover(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	b.monthly(2026, time.January, 3, 6, "-12.00", "Fixture Stream")
	b.add(day(2026, time.June, 1), "3000.00", "Fixture Employer", "EUR", "100", nil)
	b.add(day(2026, time.June, 10), "-80.50", "Fixture Market", "EUR", "100", nil)
	b.add(day(2026, time.June, 20), "-19.50", "Fixture Cafe", "EUR", "100", nil)
	b.add(day(2026, time.June, 21), "-40.00", "Fixture Shared", "EUR", "50", nil)
	b.add(day(2026, time.June, 22), "-9.99", "Fixture USD Shop", "USD", "100", nil)

	svc := stats.New(fixture{b.entries}, nil)

	got, err := svc.Leftover(context.Background(), stats.Month{Year: 2026, Month: time.June})
	if err != nil {
		t.Fatalf("Leftover: %v", err)
	}

	// Income 3000, fixed 12, spent 80.50 + 19.50 + 20 (half share) = 120.
	if got.Income.String() != "3000.00" || got.FixedCosts.String() != "12.00" ||
		got.Spent.String() != "120.00" || got.Leftover.String() != "2868.00" {
		t.Errorf("leftover = %+v", got)
	}

	if got.Currency != "EUR" {
		t.Errorf("currency = %s", got.Currency)
	}
}

func TestService_Leftover_emptyMonth(t *testing.T) {
	t.Parallel()

	got, err := stats.New(fixture{}, nil).Leftover(context.Background(), stats.Month{Year: 2026, Month: time.March})
	if err != nil {
		t.Fatal(err)
	}

	if got.Leftover.String() != "0.00" || got.Income.String() != "0.00" || got.Currency != "EUR" {
		t.Errorf("empty month = %+v", got)
	}
}

func TestService_Trend(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	b.monthly(2026, time.January, 5, 4, "-50.00", "Fixture Gym")
	b.add(day(2026, time.February, 1), "1000.00", "Fixture Employer", "EUR", "100", nil)
	b.add(day(2026, time.April, 1), "1000.00", "Fixture Employer", "EUR", "100", nil)

	svc := stats.New(fixture{b.entries}, nil)

	got, err := svc.Trend(context.Background(), stats.Month{Year: 2026, Month: time.January}, stats.Month{Year: 2026, Month: time.April})
	if err != nil {
		t.Fatalf("Trend: %v", err)
	}

	want := []string{"-50.00", "950.00", "-50.00", "950.00"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}

	for i, w := range want {
		if got[i].Leftover.String() != w {
			t.Errorf("month %s leftover = %s, want %s", got[i].Month, got[i].Leftover, w)
		}
	}
}

func TestService_Trend_range(t *testing.T) {
	t.Parallel()

	svc := stats.New(fixture{}, nil)
	jan := stats.Month{Year: 2026, Month: time.January}
	feb := stats.Month{Year: 2026, Month: time.February}

	tests := []struct {
		name     string
		from, to stats.Month
	}{
		{"reversed", feb, jan},
		{"too long", jan, stats.Month{Year: 2031, Month: time.January}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := svc.Trend(context.Background(), tt.from, tt.to); !errors.Is(err, stats.ErrRange) {
				t.Errorf("error = %v, want ErrRange", err)
			}
		})
	}
}

func TestService_sourceError(t *testing.T) {
	t.Parallel()

	svc := stats.New(failing{}, nil)

	if _, err := svc.Leftover(context.Background(), stats.Month{Year: 2026, Month: time.June}); err == nil {
		t.Error("Leftover hid the source error")
	}

	if _, err := svc.Subscriptions(context.Background()); err == nil {
		t.Error("Subscriptions hid the source error")
	}
}

func TestService_Categories(t *testing.T) {
	t.Parallel()

	food, travel := uuid.New(), uuid.New()
	b := &builder{t: t}
	b.add(day(2026, time.June, 2), "-30.00", "A", "EUR", "100", &food)
	b.add(day(2026, time.June, 3), "-10.00", "B", "EUR", "100", &food)
	b.add(day(2026, time.June, 4), "-100.00", "C", "EUR", "50", &travel)
	b.add(day(2026, time.June, 5), "-5.00", "D", "EUR", "100", nil)
	b.add(day(2026, time.June, 6), "20.00", "a", "EUR", "100", &food)
	b.add(day(2026, time.June, 7), "500.00", "Fixture Employer", "EUR", "100", &food)
	b.add(day(2026, time.July, 1), "-999.00", "Outside", "EUR", "100", &food)

	got, err := stats.New(fixture{b.entries}, nil).Categories(context.Background(), day(2026, time.June, 1), day(2026, time.June, 30))
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 3 {
		t.Fatalf("got %d groups: %+v", len(got), got)
	}

	if *got[0].CategoryID != travel || got[0].Amount.String() != "50.00" {
		t.Errorf("first = %+v, want travel at the half share", got[0])
	}

	if *got[1].CategoryID != food || got[1].Amount.String() != "20.00" {
		t.Errorf("second = %+v, want food 20.00 after the refund, income left out", got[1])
	}

	if got[2].CategoryID != nil || got[2].Amount.String() != "5.00" {
		t.Errorf("third = %+v, want uncategorised 5.00", got[2])
	}

	if _, err := stats.New(fixture{}, nil).Categories(context.Background(), day(2026, time.June, 2), day(2026, time.June, 1)); !errors.Is(err, stats.ErrRange) {
		t.Errorf("reversed range = %v", err)
	}
}

func TestService_Categories_netCredit(t *testing.T) {
	t.Parallel()

	food := uuid.New()
	b := &builder{t: t}
	// The charge lies before the range, the refund inside it.
	b.add(day(2026, time.May, 20), "-10.00", "Fixture Market", "EUR", "100", &food)
	b.add(day(2026, time.June, 5), "25.00", "Fixture Market", "EUR", "100", &food)

	got, err := stats.New(fixture{b.entries}, nil).Categories(context.Background(), day(2026, time.June, 1), day(2026, time.June, 30))
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || got[0].Amount.String() != "-25.00" {
		t.Errorf("got %+v, want one category at -25.00", got)
	}
}

func TestService_Leftover_refunds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                       string
		build                      func(b *builder)
		income, fixed, spent, left string
	}{
		{
			name: "refund lowers spent",
			build: func(b *builder) {
				b.add(day(2026, time.June, 2), "-80.00", "Fixture Shop", "EUR", "100", nil)
				b.add(day(2026, time.June, 9), "30.00", "fixture shop", "EUR", "100", nil)
			},
			income: "0.00", fixed: "0.00", spent: "50.00", left: "-50.00",
		},
		{
			name: "refund lowers fixed costs",
			build: func(b *builder) {
				b.monthly(2026, time.January, 3, 6, "-12.00", "Fixture Stream")
				b.add(day(2026, time.June, 10), "5.00", "Fixture Stream", "EUR", "100", nil)
			},
			income: "0.00", fixed: "7.00", spent: "0.00", left: "-7.00",
		},
		{
			name: "net credit stays negative",
			build: func(b *builder) {
				b.add(day(2026, time.May, 2), "-20.00", "Fixture Shop", "EUR", "100", nil)
				b.add(day(2026, time.June, 9), "35.00", "Fixture Shop", "EUR", "100", nil)
			},
			income: "0.00", fixed: "0.00", spent: "-35.00", left: "35.00",
		},
		{
			name: "payment of an unknown creditor is income",
			build: func(b *builder) {
				b.add(day(2026, time.June, 2), "-80.00", "Fixture Shop", "EUR", "100", nil)
				b.add(day(2026, time.June, 9), "30.00", "Fixture Employer", "EUR", "100", nil)
			},
			income: "30.00", fixed: "0.00", spent: "80.00", left: "-50.00",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := &builder{t: t}
			tt.build(b)

			now := func() time.Time { return day(2026, time.June, 30) }

			got, err := stats.New(fixture{b.entries}, now).Leftover(context.Background(), stats.Month{Year: 2026, Month: time.June})
			if err != nil {
				t.Fatal(err)
			}

			if got.Income.String() != tt.income || got.FixedCosts.String() != tt.fixed ||
				got.Spent.String() != tt.spent || got.Leftover.String() != tt.left {
				t.Errorf("leftover = %+v, want income %s fixed %s spent %s leftover %s",
					got, tt.income, tt.fixed, tt.spent, tt.left)
			}
		})
	}
}

func TestService_Subscriptions(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	// Running monthly charge, booking day drifts a few days.
	b.add(day(2026, time.March, 3), "-9.99", "Fixture Stream", "EUR", "100", nil)
	b.add(day(2026, time.April, 5), "-9.99", "fixture stream", "EUR", "100", nil)
	b.add(day(2026, time.May, 3), "-10.49", "Fixture Stream", "EUR", "100", nil)
	b.add(day(2026, time.June, 3), "-10.49", "Fixture Stream", "EUR", "100", nil)
	// Ended: last charge long ago.
	b.monthly(2025, time.January, 10, 4, "-5.00", "Fixture Old")
	// Varying amounts are no subscription.
	b.add(day(2026, time.March, 8), "-20.00", "Fixture Market", "EUR", "100", nil)
	b.add(day(2026, time.April, 8), "-75.00", "Fixture Market", "EUR", "100", nil)
	b.add(day(2026, time.May, 8), "-31.00", "Fixture Market", "EUR", "100", nil)
	// Yearly charge from three bookings, half share.
	b.add(day(2024, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "50", nil)
	b.add(day(2025, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "50", nil)
	b.add(day(2026, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "50", nil)

	now := func() time.Time { return day(2026, time.June, 20) }

	got, err := stats.New(fixture{b.entries}, now).Subscriptions(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 {
		t.Fatalf("got %+v, want two subscriptions", got)
	}

	if got[0].Creditor != "Fixture Insurance" || got[0].Interval != stats.Yearly || got[0].Amount.String() != "60.00" {
		t.Errorf("first = %+v", got[0])
	}

	if got[1].Creditor != "Fixture Stream" || got[1].Interval != stats.Monthly || got[1].Amount.String() != "10.49" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestParseMonth(t *testing.T) {
	t.Parallel()

	m, err := stats.ParseMonth("2026-06")
	if err != nil || m.String() != "2026-06" {
		t.Errorf("ParseMonth = %v, %v", m, err)
	}

	if _, err := stats.ParseMonth("2026-13"); err == nil {
		t.Error("accepted month 13")
	}
}
