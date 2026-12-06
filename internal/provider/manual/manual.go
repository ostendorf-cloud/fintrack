// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package manual serves the sources without a bank connection: the manual
// account, where the user enters every transaction, and the balance only
// account, where the user enters the balance and the app asks which
// transaction caused a change.
//
// Both implement provider.Provider with empty answers. Their data comes from
// the API, never from a sync.
package manual

import (
	"context"
	"sort"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

// Provider answers every call with nothing.
type Provider struct{}

var _ provider.Provider = Provider{}

// Accounts implements provider.Provider.
func (Provider) Accounts(context.Context) ([]provider.Account, error) { return nil, nil }

// Balances implements provider.Provider.
func (Provider) Balances(context.Context, string) ([]provider.Balance, error) { return nil, nil }

// Transactions implements provider.Provider.
func (Provider) Transactions(_ context.Context, _, cursor string) (provider.Page, error) {
	return provider.Page{NextCursor: cursor}, nil
}

// ConsentExpiry implements provider.Provider. A manual source has no consent.
func (Provider) ConsentExpiry(context.Context) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

// Entry is one transaction of a balance only account.
type Entry struct {
	Date   time.Time
	Amount money.Decimal
}

// Balance is a balance entered by the user.
type Balance struct {
	ID     string
	Amount money.Decimal
	AsOf   time.Time
}

// Change is the move from one balance to the next.
type Change struct {
	// Balance is the later of the two balances.
	Balance Balance
	// Delta is the later balance minus the earlier one.
	Delta money.Decimal
	// Explained is the sum of the entries dated after the earlier balance and
	// up to the day of the later one.
	Explained money.Decimal
	// Unexplained is Delta minus Explained. The app asks the user which
	// transaction caused it when this is not zero.
	Unexplained money.Decimal
}

// Changes pairs every balance with its predecessor. The first balance has no
// predecessor and no change. The input may arrive in any order.
func Changes(balances []Balance, entries []Entry) []Change {
	sorted := make([]Balance, len(balances))
	copy(sorted, balances)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].AsOf.Before(sorted[j].AsOf) })

	var out []Change

	for i := 1; i < len(sorted); i++ {
		prev, cur := sorted[i-1], sorted[i]
		delta := cur.Amount.Sub(prev.Amount)

		explained := money.Zero

		for _, e := range entries {
			if e.Date.After(prev.AsOf) && !e.Date.After(cur.AsOf) {
				explained = explained.Add(e.Amount)
			}
		}

		out = append(out, Change{
			Balance:     cur,
			Delta:       delta,
			Explained:   explained,
			Unexplained: delta.Sub(explained),
		})
	}

	return out
}
