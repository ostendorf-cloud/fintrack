// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPaidBy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		entries []string
		// today is 2026-02-10 when empty.
		today string
		// want are the positions of the paying entries, from 1.
		want []int
	}{
		{
			name:    "a contract entered late",
			entries: []string{"2025-09-05 10", "2025-10-05 10", "2025-11-05 10", "2025-12-05 10", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{1, 2, 3, 4, 5, 6},
		},
		{
			name:    "before a price change",
			entries: []string{"2025-11-05 8", "2025-12-05 8", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{1, 2, 3, 4},
		},
		{
			name: "after the price fell a lot",
			entries: []string{
				"2025-09-05 10", "2025-10-05 10", "2025-11-05 10", "2025-12-05 10", "2026-01-05 10", "2026-02-05 10",
				"2026-03-05 6", "2026-04-05 6",
			},
			today: "2026-04-10",
			want:  []int{1, 2, 3, 4, 5, 6, 7, 8},
		},
		{
			name: "after the price rose a lot",
			entries: []string{
				"2025-09-05 10", "2025-10-05 10", "2025-11-05 10", "2025-12-05 10", "2026-01-05 10", "2026-02-05 10",
				"2026-03-05 15", "2026-04-05 22",
			},
			today: "2026-04-10",
			want:  []int{1, 2, 3, 4, 5, 6, 7, 8},
		},
		{
			name:    "after a missing month",
			entries: []string{"2025-10-05 10", "2025-12-05 10", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{1, 2, 3, 4},
		},
		{
			name:    "another amount and another counterparty",
			entries: []string{"2025-10-05 40", "2025-11-05 10 Shop", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{3, 4},
		},
		{
			name:    "nothing before since",
			entries: []string{"2024-10-05 10", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{2, 3},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			charges := payments(t, tc.entries...)
			today := date(t, cmp.Or(tc.today, "2026-02-10"))
			states, claimed := Follow([]Contract{monthlyContract(t, 1, "10", "2026-02-05")}, charges, nil, today)
			paid := paidBy(states, charges, claimed, date(t, "2025-02-01"))
			var got []int
			for i, c := range charges {
				if slices.Contains(paid, c.ID) {
					got = append(got, i+1)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("paid %v, want %v", got, tc.want)
			}
		})
	}
}

func TestExpected(t *testing.T) {
	t.Parallel()
	today, until := "2026-06-15", "2027-06-30"
	for _, tc := range []struct {
		name     string
		change   func(*Contract)
		scope    Scope
		amount   string
		count    int
		first    string
		lastWant string
	}{
		{name: "monthly", scope: Person, amount: "10.00", count: 13, first: "2026-06-20", lastWant: "2027-06-20"},
		{
			name: "quarterly", scope: Person, amount: "10.00", count: 5, first: "2026-06-20", lastWant: "2027-06-20",
			change: func(c *Contract) { c.Interval = Quarterly },
		},
		{
			name: "yearly", scope: Person, amount: "10.00", count: 1, first: "2026-09-01", lastWant: "2026-09-01",
			change: func(c *Contract) { c.Interval, c.Due = Yearly, date(t, "2026-09-01") },
		},
		{
			name: "a final end", scope: Person, amount: "10.00", count: 3, first: "2026-06-20", lastWant: "2026-08-20",
			change: func(c *Contract) { c.Ends = date(t, "2026-08-31") },
		},
		{
			name: "a renewal", scope: Person, amount: "10.00", count: 13, first: "2026-06-20", lastWant: "2027-06-20",
			change: func(c *Contract) { c.Ends, c.RenewalMonths = date(t, "2026-08-31"), 12 },
		},
		{
			name: "overdue", scope: Person, amount: "10.00", count: 13, first: "2026-06-10", lastWant: "2027-06-10",
			change: func(c *Contract) { c.Due = date(t, "2026-06-10") },
		},
		{
			name: "a share", scope: Person, amount: "3.33", count: 13, first: "2026-06-20", lastWant: "2027-06-20",
			change: func(c *Contract) { c.Household, c.Share = true, big.NewRat(3333, 10000) },
		},
		{
			name: "the household in full", scope: Household, amount: "10.00", count: 13, first: "2026-06-20", lastWant: "2027-06-20",
			change: func(c *Contract) { c.Household, c.Share = true, big.NewRat(3333, 10000) },
		},
		{name: "no own contract of the household", scope: Household, amount: "0.00"},
		{
			name: "no share", scope: Person, amount: "0.00",
			change: func(c *Contract) { c.Household, c.Share = true, new(big.Rat) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := monthlyContract(t, 1, "10", "2026-06-20")
			if tc.change != nil {
				tc.change(&c)
			}
			states, _, _ := follow(t, today, nil, c)
			amount, dues := states[0].expected(tc.scope, date(t, until))
			first, last := "", ""
			if len(dues) > 0 {
				first, last = dayText(dues[0]), dayText(dues[len(dues)-1])
			}
			if amount.FloatString(2) != tc.amount || len(dues) != tc.count || first != tc.first || last != tc.lastWant {
				t.Errorf("%s, %d from %s to %s", amount.FloatString(2), len(dues), first, last)
			}
		})
	}
}

// Many contracts and payments must not make a forecast slow.
func TestPaidByStaysFast(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-06-30")
	charges := make([]*Charge, 100000)
	for i := range charges {
		text := fmt.Sprintf("%d.%02d", 1+i*7919%9973, i%100)
		charges[i] = &Charge{
			ID: uuid.Must(uuid.NewV7()), AccountID: testAccount, Currency: "EUR", Text: text, Amount: rat(text),
			Date: today.AddDate(0, 0, -(i % 400)), Party: Party{Name: "Streaming"},
		}
	}
	contracts := make([]Contract, 200)
	for i := range contracts {
		contracts[i] = monthlyContract(t, i, fmt.Sprintf("%d", 10+i), "2026-06-15")
	}
	states, claimed := Follow(contracts, charges, nil, today)
	start := time.Now()
	paid := paidBy(states, charges, claimed, date(t, "2025-06-01"))
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("took %s", took)
	}
	if len(paid) <= len(claimed) {
		t.Errorf("%d paid, %d claimed", len(paid), len(claimed))
	}
}
