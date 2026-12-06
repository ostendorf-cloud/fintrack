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

	// minCharges is how many charges make a run. A yearly charge is
	// recognised from two bookings, the others need three.
	minCharges int

	// grace is how many days after the last charge a run counts as running.
	grace int
}

var windows = []window{
	{interval: Monthly, min: 25, max: 35, minCharges: 3, grace: 45},
	{interval: Quarterly, min: 85, max: 98, minCharges: 3, grace: 120},
	{interval: Yearly, min: 355, max: 375, minCharges: 2, grace: 400},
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

// detectRuns finds every recurring run in the entries. A run is a series of
// charges of one creditor whose neighbours lie one interval apart and differ
// in amount by at most the tolerance. A run is valid from its minimum count.
func detectRuns(entries []entry) []run {
	var runs []run

	for _, idx := range chargeGroups(entries) {
		slices.SortStableFunc(idx, func(a, b int) int { return entries[a].date.Compare(entries[b].date) })

		var cur run

		flush := func() {
			if cur.win.interval != "" && len(cur.indexes) >= cur.win.minCharges {
				runs = append(runs, cur)
			}
		}

		for _, i := range idx {
			if len(cur.indexes) == 0 {
				cur = run{indexes: []int{i}}

				continue
			}

			prev := entries[cur.indexes[len(cur.indexes)-1]]
			days := int(entries[i].date.Sub(prev.date).Hours() / 24)

			w, ok := windowOf(days)
			if ok && (cur.win.interval == "" || cur.win.interval == w.interval) && similar(prev.amount, entries[i].amount) {
				cur.win = w
				cur.indexes = append(cur.indexes, i)

				continue
			}

			flush()

			cur = run{indexes: []int{i}}
		}

		flush()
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
