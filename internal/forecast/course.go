// SPDX-License-Identifier: Elastic-2.0

package forecast

import (
	"math/big"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// The months after the running one.
const horizon = 12

// The verdicts on the goals.
const (
	Enough = "enough"
	Short  = "short"
)

// course is what the points of one currency are computed from.
type course struct {
	today time.Time
	// balance is the one of today, net the usual change per month, rest its part after this day of
	// the month and variance the one of the monthly change.
	balance, net, rest, variance *big.Rat
	// payments are the ones of the contracts that are still due.
	payments []contract.Payment
}

// point is the balance expected at the end of a month, with the contracts due in it.
type point struct {
	month                        time.Time
	amount, low, high, contracts *big.Rat
}

func firstOfMonth(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// paid adds up the payments due from a day until before another one.
func paid(payments []contract.Payment, from, before time.Time, savings bool) *big.Rat {
	sum := new(big.Rat)
	for _, p := range payments {
		if !p.Due.Before(from) && p.Due.Before(before) && (savings || !p.Saving) {
			sum.Add(sum, p.Amount)
		}
	}
	return sum
}

// points are the ends of the running month and of the months after it. An overdue payment counts in
// the running month.
func (c course) points() []point {
	month := firstOfMonth(c.today)
	days := month.AddDate(0, 1, -1).Day()
	left := big.NewRat(int64(days-c.today.Day()), int64(days))
	out := make([]point, 0, horizon+1)
	amount, change, from := c.balance, c.rest, time.Time{}
	for i := range horizon + 1 {
		start, end := month.AddDate(0, i, 0), month.AddDate(0, i+1, 0)
		due := paid(c.payments, from, end, true)
		amount = new(big.Rat).Sub(new(big.Rat).Add(amount, change), due)
		around := spread(c.variance, new(big.Rat).Add(left, big.NewRat(int64(i), 1)))
		out = append(out, point{
			month: start, amount: amount, contracts: due,
			low: new(big.Rat).Sub(amount, around), high: new(big.Rat).Add(amount, around),
		})
		change, from = c.net, end
	}
	return out
}

// spread is the root of variance times months, in whole cents, rounded down.
func spread(variance, months *big.Rat) *big.Rat {
	x := new(big.Rat).Mul(new(big.Rat).Mul(variance, months), big.NewRat(10000, 1))
	return new(big.Rat).SetFrac(new(big.Int).Sqrt(new(big.Int).Quo(x.Num(), x.Denom())), big.NewInt(100))
}

// perMonth is the average of the contracts in the full months ahead, with or without the savings
// contracts.
func perMonth(payments []contract.Payment, today time.Time, savings bool) *big.Rat {
	next := firstOfMonth(today).AddDate(0, 1, 0)
	return new(big.Rat).Quo(paid(payments, next, next.AddDate(0, horizon, 0), savings), big.NewRat(horizon, 1))
}

// round2 rounds half away from zero to two decimals.
func round2(r *big.Rat) *big.Rat {
	out, _ := new(big.Rat).SetString(r.FloatString(2))
	return out
}

// left is what usually remains per month: income minus spending plus moved, minus the contracts that
// are no savings. It is rounded to the cent it is shown with, so that the verdict matches it.
func left(income, spending, moved, contracts *big.Rat) *big.Rat {
	out := new(big.Rat).Sub(income, spending)
	out.Add(out, moved)
	return round2(out.Sub(out, contracts))
}

// verdict says whether what is left is enough for what the goals need.
func verdict(goals, left *big.Rat) string {
	if goals.Cmp(left) <= 0 {
		return Enough
	}
	return Short
}
