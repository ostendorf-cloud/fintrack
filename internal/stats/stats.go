// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package stats computes the monthly leftover, its trend, spending by
// category and recurring charges. Every figure is a query over the ledger
// and is never stored. Only the share percent of each account counts, and
// all arithmetic is exact decimal.
//
// Definitions:
//
//   - A booked transaction with a positive amount is a refund when its
//     creditor equals, ignoring case and outer space, the creditor of a
//     negative transaction booked on the same day or earlier. The latest
//     such charge is the one it refunds. Any other positive amount is income.
//   - A refund lowers the cost sum its charge belongs to: fixed costs for a
//     recurring charge, spent for any other. It lowers the category amount of
//     its own category. A net negative sum is a net credit.
//   - A recurring charge is a run of negative transactions of one creditor
//     with the same interval and a similar amount, see detect.go.
//     Its charges are the fixed costs of their months.
//   - Spent is every other negative transaction of the month.
//   - Leftover is income minus fixed costs minus spent.
//   - In the running month the fixed costs also hold every running recurring
//     charge whose next due date falls in the month and that is not booked
//     yet. All amounts are positive costs.
//
// The split of a month into fixed costs and spent reads the whole history up
// to today, so it never depends on the range a request asks for.
//
// Amounts of a currency other than the home currency are left out, because
// the ledger holds no exchange rate yet. The home currency is the one most
// transactions of the last lookback window are booked in, the same for every
// statistic.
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
	// first month asked for. It must cover a running yearly charge: its
	// last booking lies up to 400 days back and three charges span up to
	// 750 days.
	lookbackMonths = 40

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

// load reads the entries from start to end, keeps those of the home currency
// and applies the shares.
func (s *Service) load(ctx context.Context, start, end time.Time) (entries []entry, currency string, err error) {
	currency, err = s.homeCurrency(ctx)
	if err != nil {
		return nil, "", err
	}

	raw, err := s.src.Entries(ctx, dateOnly(start), dateOnly(end))
	if err != nil {
		return nil, "", fmt.Errorf("read entries: %w", err)
	}

	return prepare(raw, currency), currency, nil
}

// homeCurrency is the currency most entries of the lookback window are
// booked in. Every statistic uses this one answer.
func (s *Service) homeCurrency(ctx context.Context) (string, error) {
	now := dateOnly(s.now())

	raw, err := s.src.Entries(ctx, now.AddDate(0, -lookbackMonths, 0), now)
	if err != nil {
		return "", fmt.Errorf("read entries: %w", err)
	}

	return mostUsedCurrency(raw), nil
}

// prepare keeps the entries of the currency and applies the shares.
func prepare(raw []storage.StatEntry, currency string) (entries []entry) {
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

	return entries
}

func mostUsedCurrency(raw []storage.StatEntry) string {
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

	// The history reaches to today whatever to is, so detection sees the same
	// charges for every request and a month splits the same way in /leftover
	// and /trend.
	now := dateOnly(s.now())

	end := to.last()
	if now.After(end) {
		end = now
	}

	entries, currency, err := s.load(ctx, start, end)
	if err != nil {
		return nil, err
	}

	fixed := fixedCharges(entries)
	expected := settleRunningMonth(entries, fixed, currency, now)
	refunds := refundLinks(entries)

	var out []Leftover

	for m := from; !to.before(m); m = m.next() {
		l := leftoverOf(entries, fixed, refunds, m, currency)

		if m == MonthOf(now) {
			l.addFixed(expected)
		}

		out = append(out, l)
	}

	return out, nil
}

// addFixed adds expected fixed costs and keeps the leftover consistent.
func (l *Leftover) addFixed(amount money.Decimal) {
	l.FixedCosts = l.FixedCosts.Add(amount)
	l.Leftover = l.Income.Sub(l.FixedCosts).Sub(l.Spent)
}

func monthsBetween(from, to Month) int {
	return (to.Year-from.Year)*12 + int(to.Month) - int(from.Month)
}

// refundLinks maps the index of every refund to the index of the charge it
// refunds. A positive entry is a refund when a negative entry of the same
// creditor lies on the same day or earlier. The latest such charge wins.
func refundLinks(entries []entry) map[int]int {
	links := map[int]int{}

	for i, e := range entries {
		name := strings.ToLower(strings.TrimSpace(e.creditor))
		if name == "" || e.amount.Sign() <= 0 {
			continue
		}

		best, found := 0, false

		for j, c := range entries {
			if c.amount.Sign() >= 0 || c.date.After(e.date) ||
				strings.ToLower(strings.TrimSpace(c.creditor)) != name {
				continue
			}

			if !found || c.date.After(entries[best].date) {
				best, found = j, true
			}
		}

		if found {
			links[i] = best
		}
	}

	return links
}

// leftoverOf sums one month. fixed marks the entries that are recurring
// charges and refunds links each refund to its charge, both by index into
// entries.
func leftoverOf(entries []entry, fixed map[int]bool, refunds map[int]int, m Month, currency string) Leftover {
	l := Leftover{Month: m, Currency: currency}

	for i, e := range entries {
		if MonthOf(e.date) != m {
			continue
		}

		charge, refund := refunds[i]

		switch {
		case refund && fixed[charge]:
			l.FixedCosts = l.FixedCosts.Sub(e.amount)
		case refund:
			l.Spent = l.Spent.Sub(e.amount)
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
// inclusive, largest first. An expense counts positive and a refund lowers
// the amount of its own category. A positive amount that refunds nothing is
// income and is left out. The history before from is read to find the charge
// of a refund.
func (s *Service) Categories(ctx context.Context, from, to time.Time) ([]CategorySpend, error) {
	if to.Before(from) {
		return nil, ErrRange
	}

	entries, currency, err := s.load(ctx, dateOnly(from).AddDate(0, -lookbackMonths, 0), to)
	if err != nil {
		return nil, err
	}

	refunds := refundLinks(entries)
	from, to = dateOnly(from), dateOnly(to)

	type key struct {
		id  uuid.UUID
		set bool
	}

	sums := map[key]money.Decimal{}

	for i, e := range entries {
		if e.date.Before(from) || e.date.After(to) {
			continue
		}

		if _, refund := refunds[i]; !refund && e.amount.Sign() >= 0 {
			continue
		}

		k := key{}
		if e.categoryID != nil {
			k = key{id: *e.categoryID, set: true}
		}

		sums[k] = sums[k].Sub(e.amount)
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

	entries, currency, err := s.load(ctx, now.AddDate(0, -lookbackMonths, 0), now)
	if err != nil {
		return nil, err
	}

	return activeSubscriptions(entries, currency, now), nil
}
