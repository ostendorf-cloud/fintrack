// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package stats computes the monthly leftover, its trend, spending by
// category and recurring charges. Every figure is a query over the ledger
// and is never stored. Only the share percent of each account counts, and
// all arithmetic is exact decimal.
//
// Definitions:
//
//   - A booked transaction with a positive amount is income.
//   - A recurring charge is a run of negative transactions of one creditor
//     with the same interval and a similar amount, see detect.go.
//     Its charges are the fixed costs of their months.
//   - Spent is every other negative transaction of the month.
//   - Leftover is income minus fixed costs minus spent.
//
// Amounts of a currency other than the home currency are left out, because
// the ledger holds no exchange rate yet. The home currency is the one most
// transactions are booked in.
package stats

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

const (
	// defaultCurrency is the home currency of an empty ledger.
	defaultCurrency = "EUR"

	// lookbackMonths is how much history the detection reads before the
	// first month asked for. It must cover two yearly charges.
	lookbackMonths = 24

	// MaxTrendMonths bounds one trend request.
	MaxTrendMonths = 60
)

// ErrRange means a month range is reversed or longer than MaxTrendMonths.
var ErrRange = errors.New("invalid month range")

// Source supplies the booked transactions the statistics read.
// storage.StatsRepository satisfies it. The tests use a deterministic
// in-code fixture behind this interface, to be swapped for the mock
// provider's ledger once it exists.
type Source interface {
	Entries(ctx context.Context, from, to time.Time) ([]storage.StatEntry, error)
}

// Month is a calendar month.
type Month struct {
	Year  int
	Month time.Month
}

// ParseMonth reads "YYYY-MM".
func ParseMonth(s string) (Month, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return Month{}, fmt.Errorf("parse month %q: %w", s, err)
	}

	return Month{Year: t.Year(), Month: t.Month()}, nil
}

// MonthOf returns the month of t.
func MonthOf(t time.Time) Month { return Month{Year: t.Year(), Month: t.Month()} }

// String is "YYYY-MM".
func (m Month) String() string { return fmt.Sprintf("%04d-%02d", m.Year, int(m.Month)) }

func (m Month) first() time.Time { return time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, time.UTC) }

func (m Month) last() time.Time { return m.first().AddDate(0, 1, -1) }

func (m Month) next() Month { return MonthOf(m.first().AddDate(0, 1, 0)) }

func (m Month) before(o Month) bool { return m.first().Before(o.first()) }

// Leftover is the figure of one month.
type Leftover struct {
	Month      Month
	Currency   string
	Income     money.Decimal
	FixedCosts money.Decimal
	Spent      money.Decimal
	Leftover   money.Decimal
}

// CategorySpend is the spending of one category. CategoryID is nil for
// spending without a category.
type CategorySpend struct {
	CategoryID *uuid.UUID
	Amount     money.Decimal
	Currency   string
}

// Service answers the statistics queries from a Source.
type Service struct {
	src Source
	now func() time.Time
}

// New builds a Service. A nil now is time.Now.
func New(src Source, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}

	return &Service{src: src, now: now}
}

// entry is a transaction with its amount already reduced to the share.
type entry struct {
	date       time.Time
	amount     money.Decimal
	creditor   string
	categoryID *uuid.UUID
}

// prepare keeps the entries of the home currency and applies the shares.
func prepare(raw []storage.StatEntry) (entries []entry, currency string) {
	currency = homeCurrency(raw)

	for _, e := range raw {
		if e.Currency != currency {
			continue
		}

		entries = append(entries, entry{
			date:       dateOnly(e.Date),
			amount:     e.Amount.Percent(e.SharePercent),
			creditor:   e.Creditor,
			categoryID: e.CategoryID,
		})
	}

	return entries, currency
}

func homeCurrency(raw []storage.StatEntry) string {
	count := map[string]int{}
	for _, e := range raw {
		count[e.Currency]++
	}

	best := defaultCurrency

	for c, n := range count {
		if n > count[best] || (n == count[best] && c < best) {
			best = c
		}
	}

	return best
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Leftover answers the figure of one month.
func (s *Service) Leftover(ctx context.Context, m Month) (Leftover, error) {
	items, err := s.Trend(ctx, m, m)
	if err != nil {
		return Leftover{}, err
	}

	return items[0], nil
}

// Trend answers the leftover of every month from from to to, both inclusive.
func (s *Service) Trend(ctx context.Context, from, to Month) ([]Leftover, error) {
	if to.before(from) || monthsBetween(from, to) >= MaxTrendMonths {
		return nil, ErrRange
	}

	start := from.first().AddDate(0, -lookbackMonths, 0)

	raw, err := s.src.Entries(ctx, start, to.last())
	if err != nil {
		return nil, fmt.Errorf("read entries: %w", err)
	}

	entries, currency := prepare(raw)
	fixed := fixedCharges(entries)

	var out []Leftover

	for m := from; !to.before(m); m = m.next() {
		out = append(out, leftoverOf(entries, fixed, m, currency))
	}

	return out, nil
}

func monthsBetween(from, to Month) int {
	return (to.Year-from.Year)*12 + int(to.Month) - int(from.Month)
}

// leftoverOf sums one month. fixed marks the entries that are recurring
// charges, by index into entries.
func leftoverOf(entries []entry, fixed map[int]bool, m Month, currency string) Leftover {
	l := Leftover{Month: m, Currency: currency}

	for i, e := range entries {
		if MonthOf(e.date) != m {
			continue
		}

		switch {
		case e.amount.Sign() > 0:
			l.Income = l.Income.Add(e.amount)
		case fixed[i]:
			l.FixedCosts = l.FixedCosts.Add(e.amount.Neg())
		default:
			l.Spent = l.Spent.Add(e.amount.Neg())
		}
	}

	l.Leftover = l.Income.Sub(l.FixedCosts).Sub(l.Spent)

	return l
}

// Categories answers the spending per category from from to to, both
// inclusive, largest first. Only negative amounts count.
func (s *Service) Categories(ctx context.Context, from, to time.Time) ([]CategorySpend, error) {
	if to.Before(from) {
		return nil, ErrRange
	}

	raw, err := s.src.Entries(ctx, dateOnly(from), dateOnly(to))
	if err != nil {
		return nil, fmt.Errorf("read entries: %w", err)
	}

	entries, currency := prepare(raw)

	type key struct {
		id  uuid.UUID
		set bool
	}

	sums := map[key]money.Decimal{}

	for _, e := range entries {
		if e.amount.Sign() >= 0 {
			continue
		}

		k := key{}
		if e.categoryID != nil {
			k = key{id: *e.categoryID, set: true}
		}

		sums[k] = sums[k].Add(e.amount.Neg())
	}

	out := make([]CategorySpend, 0, len(sums))

	for k, amount := range sums {
		c := CategorySpend{Amount: amount, Currency: currency}

		if k.set {
			id := k.id
			c.CategoryID = &id
		}

		out = append(out, c)
	}

	slices.SortFunc(out, func(a, b CategorySpend) int {
		if c := b.Amount.Cmp(a.Amount); c != 0 {
			return c
		}

		return strings.Compare(idText(a.CategoryID), idText(b.CategoryID))
	})

	return out, nil
}

func idText(id *uuid.UUID) string {
	if id == nil {
		return ""
	}

	return id.String()
}

// Subscriptions answers the recurring charges that are still running.
func (s *Service) Subscriptions(ctx context.Context) ([]Subscription, error) {
	now := dateOnly(s.now())

	raw, err := s.src.Entries(ctx, now.AddDate(0, -lookbackMonths, 0), now)
	if err != nil {
		return nil, fmt.Errorf("read entries: %w", err)
	}

	entries, currency := prepare(raw)

	return activeSubscriptions(entries, currency, now), nil
}
