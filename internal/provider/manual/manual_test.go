// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package manual_test

import (
	"context"
	"testing"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider/manual"
)

func day(d int) time.Time { return time.Date(2026, time.December, d, 0, 0, 0, 0, time.UTC) }

func TestProvider_isEmpty(t *testing.T) {
	t.Parallel()

	var p manual.Provider

	accounts, err := p.Accounts(context.Background())
	if err != nil || len(accounts) != 0 {
		t.Errorf("Accounts = %v, %v", accounts, err)
	}

	page, err := p.Transactions(context.Background(), "x", "c1")
	if err != nil || len(page.Transactions) != 0 || page.More || page.NextCursor != "c1" {
		t.Errorf("Transactions = %+v, %v", page, err)
	}

	if _, ok, err := p.ConsentExpiry(context.Background()); ok || err != nil {
		t.Errorf("ConsentExpiry ok = %v, err = %v", ok, err)
	}
}

func TestChanges(t *testing.T) {
	t.Parallel()

	balance := func(amount string, d int) manual.Balance {
		return manual.Balance{Amount: money.MustParse(amount), AsOf: day(d)}
	}

	tests := []struct {
		name            string
		balances        []manual.Balance
		entries         []manual.Entry
		wantUnexplained []string
	}{
		{name: "no balance"},
		{name: "one balance has no change", balances: []manual.Balance{balance("100.00", 1)}},
		{
			name:            "a change without an entry is unexplained",
			balances:        []manual.Balance{balance("100.00", 1), balance("80.00", 5)},
			wantUnexplained: []string{"-20.00"},
		},
		{
			name:            "an entry explains the change",
			balances:        []manual.Balance{balance("100.00", 1), balance("80.00", 5)},
			entries:         []manual.Entry{{Date: day(3), Amount: money.MustParse("-20.00")}},
			wantUnexplained: []string{"0.00"},
		},
		{
			name:            "an entry explains part of the change",
			balances:        []manual.Balance{balance("100.00", 1), balance("50.00", 5)},
			entries:         []manual.Entry{{Date: day(2), Amount: money.MustParse("-20.00")}},
			wantUnexplained: []string{"-30.00"},
		},
		{
			name:            "the day of the earlier balance is outside, the later one inside",
			balances:        []manual.Balance{balance("100.00", 1), balance("90.00", 5)},
			entries:         []manual.Entry{{Date: day(1), Amount: money.MustParse("-4.00")}, {Date: day(5), Amount: money.MustParse("-10.00")}},
			wantUnexplained: []string{"0.00"},
		},
		{
			name:            "unsorted input",
			balances:        []manual.Balance{balance("70.00", 9), balance("100.00", 1), balance("80.00", 5)},
			entries:         []manual.Entry{{Date: day(7), Amount: money.MustParse("-10.00")}},
			wantUnexplained: []string{"-20.00", "0.00"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := manual.Changes(tt.balances, tt.entries)
			if len(got) != len(tt.wantUnexplained) {
				t.Fatalf("got %d changes, want %d", len(got), len(tt.wantUnexplained))
			}

			for i, c := range got {
				if !c.Unexplained.Equal(money.MustParse(tt.wantUnexplained[i])) {
					t.Errorf("change %d unexplained = %s, want %s", i, c.Unexplained, tt.wantUnexplained[i])
				}
			}
		})
	}
}
