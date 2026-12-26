// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// Payment is one payment of a contract that is still expected.
type Payment struct {
	AccountID uuid.UUID
	Currency  string
	Due       time.Time
	// Amount is the part that the scope counts.
	Amount *big.Rat
	Saving bool
}

// Outlook is what the contracts say about the time ahead and about the past.
type Outlook struct {
	// Payments are the ones still due, the overdue ones included.
	Payments []Payment
	// Paid are the transactions that paid a contract.
	Paid []uuid.UUID
}

// Outlook returns the payments expected until a day and the transactions since a day that paid a
// contract. A person without a household has no household outlook.
func (s *Service) Outlook(ctx context.Context, userID uuid.UUID, scope Scope, since, until time.Time) (out Outlook, err error) {
	if scope != Person && scope != Household {
		return out, fault.Invalid
	}
	v, err := s.read(ctx, userID, needs(ctx, userID, scope))
	if err != nil {
		return out, fmt.Errorf("look ahead: %w", err)
	}
	for _, state := range v.states {
		amount, dues := state.expected(scope, until)
		for _, due := range dues {
			out.Payments = append(out.Payments, Payment{
				AccountID: state.AccountID, Currency: state.Currency, Due: due, Amount: amount, Saving: state.Saving,
			})
		}
	}
	out.Paid = paidBy(v.states, v.charges, v.claimed, since)
	return out, nil
}

// paidBy adds to the claimed charges those before the first one that Follow looks at: for each
// earlier due date the nearest amount within 50 % of the one after it. The search starts from the
// earliest claimed charge, because the current amount may be far from what was paid back then.
func paidBy(states []State, charges []*Charge, claimed map[uuid.UUID]bool, since time.Time) []uuid.UUID {
	all, found := maps.Clone(claimed), newIndex(charges, nil)
	if all == nil {
		all = map[uuid.UUID]bool{}
	}
	for _, s := range states {
		// Without a claimed charge the amount is still the one that was entered.
		rule, amount := intervalRules[s.Interval], cmp.Or(s.earliest, rat(s.Amount))
		lists := found.lists(s.AccountID, s.Currency, s.Party.compared())
		for n := 2; ; n++ {
			due := addMonths(s.Due, -n*rule.months)
			from, to := due.AddDate(0, 0, -rule.window), due.AddDate(0, 0, rule.window)
			if to.Before(since) {
				break
			}
			var fits []*Charge
			for _, list := range lists {
				i, _ := slices.BinarySearchFunc(list, from, func(d onDay, day time.Time) int { return d.date.Compare(day) })
				for ; i < len(list) && !list[i].date.After(to); i++ {
					l := list[i].first
					above, below := l.nearest(amount, func(c *Charge) bool { return all[c.ID] })
					for _, k := range []int{above, below} {
						if k >= 0 && around(amount, 50).has(l.items[k].Amount) {
							fits = append(fits, l.items[k])
						}
					}
				}
			}
			if len(fits) == 0 {
				continue
			}
			best := slices.MinFunc(fits, func(a, b *Charge) int {
				return cmp.Or(distance(a.Amount, amount).Cmp(distance(b.Amount, amount)),
					cmp.Compare(abs(days(due, a.Date)), abs(days(due, b.Date))), compareCharges(a, b))
			})
			all[best.ID], amount = true, best.Amount
		}
	}
	return slices.Collect(maps.Keys(all))
}

// expected returns the due dates of a contract that has not ended, until a day, and its amount as
// the scope counts it, rounded once. An overdue payment is still expected.
func (s *State) expected(scope Scope, until time.Time) (amount *big.Rat, dues []time.Time) {
	if s.Ended || (scope == Household && !s.Household) {
		return new(big.Rat), nil
	}
	amount = rat(s.Amount)
	if scope == Person {
		amount.Mul(amount, s.Share)
	}
	if amount = round2(amount); amount.Sign() == 0 {
		return amount, nil
	}
	for n := 0; ; n++ {
		due := s.due(n)
		if due.After(until) || s.final(due) {
			return amount, dues
		}
		dues = append(dues, due)
	}
}
