// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package stats_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/stats"
)

func june(d int) func() time.Time {
	return func() time.Time { return day(2026, time.June, d) }
}

func TestService_Leftover_expectedFixedCosts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		today     int
		wantFixed string
		wantLeft  string
	}{
		{name: "rent due on the 28th counts on the 10th", today: 10, wantFixed: "800.00", wantLeft: "2100.00"},
		{name: "booked rent counts once", today: 30, wantFixed: "800.00", wantLeft: "2100.00"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b := &builder{t: t}
			b.monthly(2026, time.March, 28, 3, "-800.00", "Fixture Landlord")
			b.add(day(2026, time.June, 1), "3000.00", "Fixture Employer", "EUR", "100", nil)
			b.add(day(2026, time.June, 5), "-100.00", "Fixture Market", "EUR", "100", nil)

			if tc.today >= 28 {
				b.add(day(2026, time.June, 28), "-800.00", "Fixture Landlord", "EUR", "100", nil)
			}

			got, err := stats.New(fixture{b.entries}, june(tc.today)).Leftover(context.Background(), stats.Month{Year: 2026, Month: time.June})
			if err != nil {
				t.Fatal(err)
			}

			if got.FixedCosts.String() != tc.wantFixed || got.Spent.String() != "100.00" || got.Leftover.String() != tc.wantLeft {
				t.Errorf("leftover = %+v, want fixed %s leftover %s", got, tc.wantFixed, tc.wantLeft)
			}
		})
	}
}

func TestService_Leftover_bookedChargeCountsOnce(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		build     func(b *builder)
		today     int
		wantFixed string
		wantSpent string
	}{
		{
			name: "price rise",
			build: func(b *builder) {
				b.monthly(2026, time.March, 3, 3, "-13.99", "Fixture Stream")
				b.add(day(2026, time.June, 4), "-17.99", "Fixture Stream", "EUR", "100", nil)
			},
			today: 10, wantFixed: "17.99", wantSpent: "0.00",
		},
		{
			name: "rent booked early",
			build: func(b *builder) {
				b.monthly(2026, time.March, 28, 3, "-800.00", "Fixture Landlord")
				b.add(day(2026, time.June, 20), "-800.00", "Fixture Landlord", "EUR", "100", nil)
			},
			today: 25, wantFixed: "800.00", wantSpent: "0.00",
		},
		{
			name: "yearly charge due this month and booked",
			build: func(b *builder) {
				b.add(day(2023, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "100", nil)
				b.add(day(2024, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "100", nil)
				b.add(day(2025, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "100", nil)
				b.add(day(2026, time.June, 12), "-130.00", "Fixture Insurance", "EUR", "100", nil)
			},
			today: 20, wantFixed: "130.00", wantSpent: "0.00",
		},
		{
			name: "yearly charge due this month and not booked",
			build: func(b *builder) {
				b.add(day(2023, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "100", nil)
				b.add(day(2024, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "100", nil)
				b.add(day(2025, time.June, 15), "-120.00", "Fixture Insurance", "EUR", "100", nil)
				b.add(day(2026, time.June, 2), "-5.00", "Fixture Cafe", "EUR", "100", nil)
			},
			today: 10, wantFixed: "120.00", wantSpent: "5.00",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b := &builder{t: t}
			tc.build(b)

			got, err := stats.New(fixture{b.entries}, june(tc.today)).Leftover(context.Background(), stats.Month{Year: 2026, Month: time.June})
			if err != nil {
				t.Fatal(err)
			}

			if got.FixedCosts.String() != tc.wantFixed || got.Spent.String() != tc.wantSpent {
				t.Errorf("fixed %s spent %s, want fixed %s spent %s", got.FixedCosts, got.Spent, tc.wantFixed, tc.wantSpent)
			}
		})
	}
}

func TestService_Leftover_otherBookingsOfTheCreditor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		build     func(b *builder)
		wantFixed string
		wantSpent string
	}{
		{
			name: "purchase before the charge is due",
			build: func(b *builder) {
				b.add(day(2026, time.June, 4), "-500.00", "Fixture Stream", "EUR", "100", nil)
			},
			wantFixed: "8.99", wantSpent: "500.00",
		},
		{
			name: "purchase after the charge booked",
			build: func(b *builder) {
				b.add(day(2026, time.June, 3), "-8.99", "Fixture Stream", "EUR", "100", nil)
				b.add(day(2026, time.June, 8), "-500.00", "Fixture Stream", "EUR", "100", nil)
			},
			wantFixed: "8.99", wantSpent: "500.00",
		},
		{
			name: "two bookings in the band, the closest wins",
			build: func(b *builder) {
				b.add(day(2026, time.June, 3), "-12.00", "Fixture Stream", "EUR", "100", nil)
				b.add(day(2026, time.June, 5), "-9.49", "Fixture Stream", "EUR", "100", nil)
			},
			wantFixed: "9.49", wantSpent: "12.00",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b := &builder{t: t}
			b.monthly(2026, time.March, 3, 3, "-8.99", "Fixture Stream")
			tc.build(b)

			got, err := stats.New(fixture{b.entries}, june(10)).Leftover(context.Background(), stats.Month{Year: 2026, Month: time.June})
			if err != nil {
				t.Fatal(err)
			}

			if got.FixedCosts.String() != tc.wantFixed || got.Spent.String() != tc.wantSpent {
				t.Errorf("fixed %s spent %s, want fixed %s spent %s", got.FixedCosts, got.Spent, tc.wantFixed, tc.wantSpent)
			}
		})
	}
}

func TestService_Leftover_dueDayOfMonthEnd(t *testing.T) {
	t.Parallel()

	// A charge booked on the 31st falls due on the last day of February.
	b := &builder{t: t}
	b.add(day(2026, time.November, 30), "-50.00", "Fixture Gym", "EUR", "100", nil)
	b.add(day(2026, time.December, 31), "-50.00", "Fixture Gym", "EUR", "100", nil)
	b.add(day(2027, time.January, 31), "-50.00", "Fixture Gym", "EUR", "100", nil)

	now := func() time.Time { return day(2027, time.February, 10) }

	got, err := stats.New(fixture{b.entries}, now).Leftover(context.Background(), stats.Month{Year: 2027, Month: time.February})
	if err != nil {
		t.Fatal(err)
	}

	if got.FixedCosts.String() != "50.00" {
		t.Errorf("fixed = %s, want 50.00", got.FixedCosts)
	}
}

func TestService_Leftover_pastMonthHasNoExpectedCosts(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	b.monthly(2026, time.January, 28, 3, "-800.00", "Fixture Landlord")
	b.add(day(2026, time.May, 1), "3000.00", "Fixture Employer", "EUR", "100", nil)

	got, err := stats.New(fixture{b.entries}, june(10)).Leftover(context.Background(), stats.Month{Year: 2026, Month: time.May})
	if err != nil {
		t.Fatal(err)
	}

	if got.FixedCosts.String() != "0.00" || got.Leftover.String() != "3000.00" {
		t.Errorf("leftover = %+v", got)
	}
}

func TestService_Leftover_matchesTrend(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	b.monthly(2026, time.January, 3, 4, "-20.00", "Fixture Stream")
	b.add(day(2026, time.January, 1), "1000.00", "Fixture Employer", "EUR", "100", nil)

	svc := stats.New(fixture{b.entries}, june(10))
	jan := stats.Month{Year: 2026, Month: time.January}

	alone, err := svc.Leftover(context.Background(), jan)
	if err != nil {
		t.Fatal(err)
	}

	trend, err := svc.Trend(context.Background(), jan, stats.Month{Year: 2026, Month: time.April})
	if err != nil {
		t.Fatal(err)
	}

	if alone.FixedCosts.String() != "20.00" || alone.Spent.String() != "0.00" {
		t.Errorf("January alone = %+v, want fixed 20.00", alone)
	}

	if fmt.Sprintf("%+v", trend[0]) != fmt.Sprintf("%+v", alone) {
		t.Errorf("trend January = %+v, alone = %+v", trend[0], alone)
	}
}

func TestService_homeCurrencyIsShared(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	b.monthly(2026, time.January, 3, 4, "-20.00", "Fixture Stream USD")

	for i := range b.entries {
		b.entries[i].Currency = "USD"
	}

	b.add(day(2026, time.June, 2), "-5.00", "Fixture Cafe", "EUR", "100", nil)

	svc := stats.New(fixture{b.entries}, june(10))

	l, err := svc.Leftover(context.Background(), stats.Month{Year: 2026, Month: time.June})
	if err != nil {
		t.Fatal(err)
	}

	c, err := svc.Categories(context.Background(), day(2026, time.June, 1), day(2026, time.June, 30))
	if err != nil {
		t.Fatal(err)
	}

	if l.Currency != "USD" {
		t.Errorf("leftover currency = %s, want USD", l.Currency)
	}

	if len(c) != 0 {
		t.Errorf("categories = %+v, want none because the euro entry is left out", c)
	}
}

func TestDetect_outlierDoesNotBreakARun(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	b.monthly(2026, time.January, 3, 4, "-8.99", "Fixture Stream")
	b.add(day(2026, time.February, 20), "-500.00", "Fixture Stream", "EUR", "100", nil)

	svc := stats.New(fixture{b.entries}, june(10))

	trend, err := svc.Trend(context.Background(), stats.Month{Year: 2026, Month: time.January}, stats.Month{Year: 2026, Month: time.April})
	if err != nil {
		t.Fatal(err)
	}

	for _, l := range trend {
		wantSpent := "0.00"
		if l.Month.Month == time.February {
			wantSpent = "500.00"
		}

		if l.FixedCosts.String() != "8.99" || l.Spent.String() != wantSpent {
			t.Errorf("%s = fixed %s spent %s, want fixed 8.99 spent %s", l.Month, l.FixedCosts, l.Spent, wantSpent)
		}
	}
}

func TestDetect_priceChangeStartsANewRun(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	b.monthly(2026, time.January, 3, 3, "-10.00", "Fixture Stream")
	b.monthly(2026, time.April, 3, 3, "-20.00", "Fixture Stream")

	subs, err := stats.New(fixture{b.entries}, june(10)).Subscriptions(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if len(subs) != 1 || subs[0].Amount.String() != "20.00" {
		t.Errorf("subscriptions = %+v, want one at 20.00", subs)
	}
}

func TestDetect_yearlyNeedsThreeCharges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		years []int
		want  int
	}{
		{name: "two payments a year apart", years: []int{2025, 2026}, want: 0},
		{name: "three payments", years: []int{2024, 2025, 2026}, want: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b := &builder{t: t}
			for _, y := range tc.years {
				b.add(day(y, time.March, 10), "-800.00", "Fixture Garage", "EUR", "100", nil)
			}

			subs, err := stats.New(fixture{b.entries}, june(10)).Subscriptions(context.Background())
			if err != nil {
				t.Fatal(err)
			}

			if len(subs) != tc.want {
				t.Errorf("subscriptions = %+v, want %d", subs, tc.want)
			}

			l, err := stats.New(fixture{b.entries}, june(10)).Leftover(context.Background(), stats.Month{Year: 2026, Month: time.March})
			if err != nil {
				t.Fatal(err)
			}

			wantFixed := "0.00"
			if tc.want > 0 {
				wantFixed = "800.00"
			}

			if l.FixedCosts.String() != wantFixed {
				t.Errorf("fixed costs = %s, want %s", l.FixedCosts, wantFixed)
			}
		})
	}
}
