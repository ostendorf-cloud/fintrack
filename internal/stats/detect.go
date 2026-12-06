// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package stats

import (
	"slices"
	"strings"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/money"
)

// Interval is how often a recurring charge repeats.
type Interval string

// The detected intervals.
const (
	Monthly   Interval = "monthly"
	Quarterly Interval = "quarterly"
	Yearly    Interval = "yearly"
)

// window is the range of days between two charges of one interval. A
// booking date moves by a few days over a weekend or a holiday.
type window struct {
	interval Interval
	min, max int

	// minCharges is how many charges make a run. Every interval needs three,
	// so two similar one-off payments a year apart are no fixed cost.
	minCharges int

	// grace is how many days after the last charge a run counts as running.
	grace int
}

var windows = []window{
	{interval: Monthly, min: 25, max: 35, minCharges: 3, grace: 45},
	{interval: Quarterly, min: 85, max: 98, minCharges: 3, grace: 120},
	{interval: Yearly, min: 355, max: 375, minCharges: 3, grace: 400},
}

// months is the nominal distance of two charges of the interval.
func (i Interval) months() int {
	switch i {
	case Quarterly:
		return 3
	case Yearly:
		return 12
	default:
		return 1
	}
}

// addMonths adds n months and keeps the day, or the last day of a shorter month.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	lastDay := first.AddDate(0, 1, -1).Day()

	return time.Date(first.Year(), first.Month(), min(t.Day(), lastDay), 0, 0, 0, 0, time.UTC)
}

// tolerancePercent is the largest change between two charges, in percent of
// the earlier one, that still counts as the same subscription.
const tolerancePercent = "10"

func windowOf(days int) (window, bool) {
	for _, w := range windows {
		if days >= w.min && days <= w.max {
			return w, true
		}
	}

	return window{}, false
}

// Subscription is a recurring charge. Amount is the latest charge as a
// positive number, reduced to the account share.
type Subscription struct {
	Creditor        string
	Amount          money.Decimal
	Currency        string
	Interval        Interval
	LastBookingDate time.Time
}

// run is a series of charges of one creditor.
type run struct {
	win     window
	indexes []int
}

// group of the charges of one creditor, as indexes into the entries.
func chargeGroups(entries []entry) map[string][]int {
	groups := map[string][]int{}

	for i, e := range entries {
		name := strings.ToLower(strings.TrimSpace(e.creditor))
		if name == "" || e.amount.Sign() >= 0 {
			continue
		}

		groups[name] = append(groups[name], i)
	}

	return groups
}

// extend adds charge i to the run when it lies one interval after the last
// charge of the run and is similar in amount. It reports whether it did.
func (r *run) extend(entries []entry, i int) bool {
	prev := entries[r.indexes[len(r.indexes)-1]]
	days := int(entries[i].date.Sub(prev.date).Hours() / 24)

	w, ok := windowOf(days)
	if !ok || (r.win.interval != "" && r.win.interval != w.interval) || !similar(prev.amount, entries[i].amount) {
		return false
	}

	r.win = w
	r.indexes = append(r.indexes, i)

	return true
}

// detectRuns finds every recurring run in the entries. A run is a series of
// charges of one creditor whose neighbours lie one interval apart and differ
// in amount by at most the tolerance. A run is valid from its minimum count.
//
// A charge that does not fit an established run, such as one extra purchase
// from the same creditor, does not end the run. It waits as a candidate for a
// new run. The old run goes on when the next charge fits it, and the
// candidate is then dropped. The candidate takes over when it gets a second
// charge, which is a lasting price change.
func detectRuns(entries []entry) []run {
	var runs []run

	for _, idx := range chargeGroups(entries) {
		slices.SortStableFunc(idx, func(a, b int) int { return entries[a].date.Compare(entries[b].date) })

		var cur, alt run

		flush := func(r run) {
			if r.win.interval != "" && len(r.indexes) >= r.win.minCharges {
				runs = append(runs, r)
			}
		}

		for _, i := range idx {
			switch {
			case len(cur.indexes) == 0:
				cur = run{indexes: []int{i}}
			case cur.extend(entries, i):
				// The charge was a stray if a candidate waited, so drop it.
				alt = run{}
			case len(alt.indexes) > 0 && alt.extend(entries, i):
				flush(cur)

				cur, alt = alt, run{}
			default:
				flush(alt)

				alt = run{indexes: []int{i}}
			}
		}

		flush(cur)
		flush(alt)
	}

	return runs
}

// similar reports whether two negative amounts differ by at most the tolerance.
func similar(prev, next money.Decimal) bool {
	diff := next.Sub(prev).Abs()

	pct, err := money.Parse(tolerancePercent)
	if err != nil {
		return false
	}

	return diff.Cmp(prev.Abs().Percent(pct)) <= 0
}

// fixedCharges marks every entry that belongs to a recurring run.
func fixedCharges(entries []entry) map[int]bool {
	fixed := map[int]bool{}

	for _, r := range detectRuns(entries) {
		for _, i := range r.indexes {
			fixed[i] = true
		}
	}

	return fixed
}

// activeSubscriptions answers the runs whose last charge lies within the
// grace of its interval before asOf. The latest run of a creditor wins.
func activeSubscriptions(entries []entry, currency string, asOf time.Time) []Subscription {
	latest := map[string]Subscription{}

	for _, r := range detectRuns(entries) {
		last := entries[r.indexes[len(r.indexes)-1]]

		if int(asOf.Sub(last.date).Hours()/24) > r.win.grace {
			continue
		}

		key := strings.ToLower(strings.TrimSpace(last.creditor))

		if have, ok := latest[key]; ok && !have.LastBookingDate.Before(last.date) {
			continue
		}

		latest[key] = Subscription{
			Creditor:        strings.TrimSpace(last.creditor),
			Amount:          last.amount.Neg(),
			Currency:        currency,
			Interval:        r.win.interval,
			LastBookingDate: last.date,
		}
	}

	out := make([]Subscription, 0, len(latest))
	for _, s := range latest {
		out = append(out, s)
	}

	slices.SortFunc(out, func(a, b Subscription) int {
		return strings.Compare(strings.ToLower(a.Creditor), strings.ToLower(b.Creditor))
	})

	return out
}

// matchBandPercent is how far a booking may differ from the expected amount
// of a recurring charge, in percent of it, and still be that charge. It is
// wide enough for a price rise of about 29 percent.
const matchBandPercent = "50"

// bandOf is the largest difference to amount that still matches.
func bandOf(amount money.Decimal) money.Decimal {
	pct, err := money.Parse(matchBandPercent)
	if err != nil {
		return money.Decimal{}
	}

	return amount.Percent(pct)
}

// settleRunningMonth handles the running recurring charges of the month of
// asOf whose next due date falls in that month while their last charge of
// the run lies in an earlier month. The one booking of the creditor in the
// month closest to the expected amount counts as the fixed cost with its
// booked amount, whatever the day gap, if it lies within the match band.
// Every other booking stays spent. Without such a booking the charge is
// expected, and the sum of those is returned.
func settleRunningMonth(entries []entry, fixed map[int]bool, currency string, asOf time.Time) money.Decimal {
	month := MonthOf(asOf)

	var expected money.Decimal

	for _, s := range activeSubscriptions(entries, currency, asOf) {
		due := MonthOf(addMonths(s.LastBookingDate, s.Interval.months()))
		if due != month || !MonthOf(s.LastBookingDate).before(due) {
			continue
		}

		key := strings.ToLower(strings.TrimSpace(s.Creditor))
		best, found := 0, false

		var bestDiff money.Decimal

		for i, e := range entries {
			if e.amount.Sign() >= 0 || MonthOf(e.date) != month || strings.ToLower(strings.TrimSpace(e.creditor)) != key {
				continue
			}

			diff := e.amount.Neg().Sub(s.Amount).Abs()
			if diff.Cmp(bandOf(s.Amount)) > 0 || (found && diff.Cmp(bestDiff) >= 0) {
				continue
			}

			best, bestDiff, found = i, diff, true
		}

		if found {
			fixed[best] = true
		} else {
			expected = expected.Add(s.Amount)
		}
	}

	return expected
}
