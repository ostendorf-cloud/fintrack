// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Scope says whose contracts are summed up.
type Scope string

// The scopes.
const (
	// Person counts the own contracts in full and the own part of the household ones.
	Person Scope = "person"
	// Household counts the household contracts in full.
	Household Scope = "household"
)

// Total is the sums of one currency, as decimals with two digits.
type Total struct {
	Currency                                                   string
	FixedPerMonth, FixedPerYear, SavingPerMonth, SavingPerYear string
	Expected                                                   string
}

// Expected is a payment expected until the end of the month.
type Expected struct {
	ContractID             uuid.UUID
	Name, Amount, Currency string
	Due                    time.Time
	Saving                 bool
}

// Summary is what the contracts cost.
type Summary struct {
	Until    time.Time
	Totals   []Total
	Expected []Expected
}

// round2 rounds half away from zero to two decimals.
func round2(r *big.Rat) *big.Rat { return rat(r.FloatString(2)) }

// Summarize adds up the contracts that have not ended. Each contract is rounded on its own, the
// sum per month once.
func Summarize(states []State, scope Scope, today time.Time) Summary {
	out := Summary{
		Until:  time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, time.UTC),
		Totals: []Total{}, Expected: []Expected{},
	}
	type sums struct{ fixed, saving, expected *big.Rat }
	totals := map[string]sums{}
	for _, s := range states {
		if s.Ended || (scope == Household && !s.Household) {
			continue
		}
		factor := big.NewRat(1, 1)
		if scope == Person {
			factor = s.Share
		}
		if factor.Sign() == 0 {
			continue
		}
		part := new(big.Rat).Mul(rat(s.Amount), factor)
		total, ok := totals[s.Currency]
		if !ok {
			total = sums{new(big.Rat), new(big.Rat), new(big.Rat)}
			totals[s.Currency] = total
		}
		perYear := big.NewRat(int64(12/intervalRules[s.Interval].months), 1)
		year := round2(new(big.Rat).Mul(part, perYear))
		if s.Saving {
			total.saving.Add(total.saving, year)
		} else {
			total.fixed.Add(total.fixed, year)
		}
		once := round2(part)
		if once.Sign() == 0 {
			continue
		}
		for n := 0; ; n++ {
			due := s.due(n)
			if due.After(out.Until) || s.final(due) {
				break
			}
			total.expected.Add(total.expected, once)
			out.Expected = append(out.Expected, Expected{
				ContractID: s.ID, Name: s.Name, Amount: once.FloatString(2), Currency: s.Currency, Due: due, Saving: s.Saving,
			})
		}
	}
	month := func(year *big.Rat) string { return new(big.Rat).Quo(year, big.NewRat(12, 1)).FloatString(2) }
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		t := totals[currency]
		out.Totals = append(out.Totals, Total{
			Currency:      currency,
			FixedPerMonth: month(t.fixed), FixedPerYear: t.fixed.FloatString(2),
			SavingPerMonth: month(t.saving), SavingPerYear: t.saving.FloatString(2),
			Expected: t.expected.FloatString(2),
		})
	}
	slices.SortFunc(out.Expected, func(a, b Expected) int {
		return cmp.Or(a.Due.Compare(b.Due), cmp.Compare(a.Name, b.Name), slices.Compare(a.ContractID[:], b.ContractID[:]))
	})
	return out
}
