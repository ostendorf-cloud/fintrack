// SPDX-License-Identifier: Elastic-2.0

package goal_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
)

func TestFigures(t *testing.T) {
	t.Parallel()
	own, household, id := uuid.New(), uuid.New(), uuid.New()
	today := time.Date(2026, time.January, 31, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, due, entered, balance string
		household                   bool
		kind                        string
		want                        goal.Goal
	}{
		{name: "rounded up", due: "2026-04-30", entered: "0", want: goal.Goal{State: "open", Saved: "0.0000", Missing: "1000.0000", PerMonth: "333.34"}},
		{name: "a day short of a month", due: "2026-03-30", entered: "0", want: goal.Goal{State: "open", Saved: "0.0000", Missing: "1000.0000", PerMonth: "1000.00"}},
		{name: "less than a month left", due: "2026-02-01", entered: "400", want: goal.Goal{State: "open", Saved: "400.0000", Missing: "600.0000", PerMonth: "600.00"}},
		{name: "today", due: "2026-01-31", entered: "0", want: goal.Goal{State: "open", Saved: "0.0000", Missing: "1000.0000", PerMonth: "1000.00"}},
		{name: "no date", entered: "1", want: goal.Goal{State: "open", Saved: "1.0000", Missing: "999.0000"}},
		{name: "reached", due: "2025-01-01", entered: "1200", want: goal.Goal{State: "reached", Saved: "1200.0000", Missing: "0.0000"}},
		{name: "overdue", due: "2026-01-30", entered: "1", want: goal.Goal{State: "overdue", Saved: "1.0000", Missing: "999.0000"}},
		{name: "the own share", balance: "200.00", want: goal.Goal{State: "open", Saved: "100.0000", Missing: "900.0000"}},
		{name: "the household in full", balance: "200.00", household: true, want: goal.Goal{State: "open", Saved: "200.0000", Missing: "800.0000"}},
		{name: "a negative balance", balance: "-50.00", household: true, want: goal.Goal{State: "open", Saved: "-50.0000", Missing: "1050.0000"}},
		{name: "no balance", balance: "none", want: goal.Goal{State: "unknown"}},
		{name: "a deleted account", want: goal.Goal{State: "unlinked"}},
		{name: "a loan", balance: "1", kind: "loan", want: goal.Goal{State: "unlinked"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			row := sqlcgen.ListGoalsRow{
				SpaceID: own, SpaceKind: "personal", Amount: "1000.0000", Currency: "EUR", DueOn: tc.due, SavedAmount: tc.entered,
			}
			account := sqlcgen.ListAccountsRow{ID: id, SpaceID: household, Currency: "EUR", Kind: "savings"}
			if tc.household {
				row.SpaceID, row.SpaceKind = household, "household"
			}
			if tc.kind != "" {
				account.Kind = tc.kind
			}
			if tc.balance != "" {
				row.AccountID = &id
				if tc.balance != "none" {
					account.Balance = tc.balance
					account.MyBalance = map[string]string{"200.00": "100.00", "-50.00": "-25.00", "1": "1"}[tc.balance]
				}
			}
			got := goal.Figures(row, map[uuid.UUID]sqlcgen.ListAccountsRow{id: account}, today)
			if got.State != tc.want.State || got.Saved != tc.want.Saved || got.Missing != tc.want.Missing || got.PerMonth != tc.want.PerMonth {
				t.Errorf("%s saved %q missing %q per month %q", got.State, got.Saved, got.Missing, got.PerMonth)
			}
			if linked := got.AccountID != nil; linked != (tc.balance != "" && tc.want.State != "unlinked") {
				t.Errorf("account %v", got.AccountID)
			}
		})
	}
}
