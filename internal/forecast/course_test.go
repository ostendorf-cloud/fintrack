// SPDX-License-Identifier: Elastic-2.0

package forecast

import (
	"math/big"
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func rat(n int64) *big.Rat { return big.NewRat(n, 1) }

func payment(due time.Time, amount int64) contract.Payment {
	return contract.Payment{Due: due, Amount: rat(amount)}
}

func text(p point) string {
	return p.month.Format("2006-01") + " " + p.amount.FloatString(2) + " " + p.low.FloatString(2) + " " + p.high.FloatString(2)
}

func TestPoints(t *testing.T) {
	t.Parallel()
	c := course{
		today: day(2026, time.June, 15), balance: rat(1000), net: rat(200), rest: rat(50), variance: rat(10000),
		payments: []contract.Payment{
			payment(day(2026, time.June, 10), 10), payment(day(2026, time.June, 20), 10), payment(day(2026, time.September, 1), 600),
		},
	}
	got := c.points()
	if len(got) != 13 {
		t.Fatalf("%d points", len(got))
	}
	for i, want := range map[int]string{
		0:  "2026-06 1030.00 959.29 1100.71",
		3:  "2026-09 1030.00 842.92 1217.08",
		4:  "2026-10 1230.00 1017.87 1442.13",
		12: "2027-06 2830.00 2476.45 3183.55",
	} {
		if text(got[i]) != want {
			t.Errorf("point %d: %s, want %s", i, text(got[i]), want)
		}
	}
	if got[0].contracts.FloatString(2) != "20.00" || got[3].contracts.FloatString(2) != "600.00" {
		t.Errorf("contracts %s %s", got[0].contracts.FloatString(2), got[3].contracts.FloatString(2))
	}
}

// On the last day of a month nothing of it is left, and a variance of 0 gives no range.
func TestPointsWithoutRange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		variance *big.Rat
		first    string
		second   string
	}{
		{"the last day", rat(10000), "2026-06 1000.00 1000.00 1000.00", "2026-07 1200.00 1100.00 1300.00"},
		{"no variance", rat(0), "2026-06 1000.00 1000.00 1000.00", "2026-07 1200.00 1200.00 1200.00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := course{today: day(2026, time.June, 30), balance: rat(1000), net: rat(200), rest: rat(0), variance: tc.variance}.points()
			if text(got[0]) != tc.first || text(got[1]) != tc.second {
				t.Errorf("%s, %s", text(got[0]), text(got[1]))
			}
		})
	}
}

func TestLeftAndVerdict(t *testing.T) {
	t.Parallel()
	saving := payment(day(2026, time.August, 1), 1200)
	saving.Saving = true
	payments := []contract.Payment{
		// The running month and the thirteenth are not part of the average.
		payment(day(2026, time.June, 20), 999), payment(day(2026, time.July, 1), 600), payment(day(2027, time.June, 30), 600),
		payment(day(2027, time.July, 1), 999), saving,
	}
	today := day(2026, time.June, 15)
	if fixed, all := perMonth(payments, today, false), perMonth(payments, today, true); fixed.Cmp(rat(100)) != 0 || all.Cmp(rat(200)) != 0 {
		t.Fatalf("contracts per month %s and %s", fixed.FloatString(2), all.FloatString(2))
	}
	remains := left(rat(3000), rat(2000), rat(-380), rat(100))
	if remains.Cmp(rat(520)) != 0 {
		t.Fatalf("left %s", remains.FloatString(2))
	}
	for _, tc := range []struct {
		goals *big.Rat
		want  string
	}{{rat(400), Enough}, {rat(520), Enough}, {big.NewRat(52001, 100), Short}} {
		if got := verdict(tc.goals, remains); got != tc.want {
			t.Errorf("%s: %s", tc.goals.FloatString(2), got)
		}
	}
}
