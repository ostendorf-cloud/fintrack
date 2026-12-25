// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var testAccount = uuid.MustParse("01970000-0000-7000-8000-0000000000aa")

func date(t *testing.T, text string) time.Time {
	t.Helper()
	d, err := parseDay(text)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// payments builds charges from "day amount [name]" entries, with IDs in the order given. The name is
// Streaming without one.
func payments(t *testing.T, entries ...string) []*Charge {
	t.Helper()
	out := make([]*Charge, len(entries))
	for i, entry := range entries {
		parts := strings.SplitN(entry, " ", 3)
		name := "Streaming"
		if len(parts) == 3 {
			name = parts[2]
		}
		out[i] = &Charge{
			ID: uuid.MustParse(fmt.Sprintf("01970000-0000-7000-8000-%012d", i+1)), AccountID: testAccount,
			Date: date(t, parts[0]), Amount: rat(parts[1]), Text: parts[1], Currency: "EUR", Party: Party{Name: name},
		}
	}
	return out
}

// every returns n charges of one amount, step days apart, from start on.
func every(t *testing.T, start string, step, n int, amount string) []string {
	t.Helper()
	out := make([]string, n)
	for i := range out {
		out[i] = date(t, start).AddDate(0, 0, i*step).Format(time.DateOnly) + " " + amount
	}
	return out
}

func describe(series []*Series) []string {
	out := []string{}
	for _, s := range series {
		text := fmt.Sprintf("%s %d %s", s.Interval, len(s.Charges), s.last().Text)
		if s.Unconfirmed {
			text += " unconfirmed"
		}
		out = append(out, text)
	}
	slices.Sort(out)
	return out
}

func TestDetect(t *testing.T) {
	t.Parallel()
	today := "2026-06-30"
	monthly := []string{"2026-01-05 12.99", "2026-02-05 12.99", "2026-03-05 12.99"}
	for _, tc := range []struct {
		name    string
		entries []string
		want    []string
	}{
		{"monthly, 25 days", every(t, "2026-01-01", 25, 3, "10"), []string{"monthly 3 10"}},
		{"monthly, 35 days", every(t, "2026-01-01", 35, 3, "10"), []string{"monthly 3 10"}},
		{"24 days", every(t, "2026-01-01", 24, 3, "10"), nil},
		{"36 days", every(t, "2026-01-01", 36, 3, "10"), nil},
		{"quarterly, 85 days", every(t, "2025-01-01", 85, 3, "10"), []string{"quarterly 3 10"}},
		{"quarterly, 98 days", every(t, "2025-01-01", 98, 3, "10"), []string{"quarterly 3 10"}},
		{"84 days", every(t, "2025-01-01", 84, 3, "10"), nil},
		{"99 days", every(t, "2025-01-01", 99, 3, "10"), nil},
		{"yearly, 355 days", every(t, "2024-01-01", 355, 2, "10"), []string{"yearly 2 10 unconfirmed"}},
		{"yearly, 375 days", every(t, "2024-01-01", 375, 2, "10"), []string{"yearly 2 10 unconfirmed"}},
		{"354 days", every(t, "2024-01-01", 354, 2, "10"), nil},
		{"376 days", every(t, "2024-01-01", 376, 2, "10"), nil},
		{"three yearly", every(t, "2023-09-01", 365, 3, "10"), []string{"yearly 3 10"}},
		{"two monthly", monthly[:2], nil},
		{"three monthly", monthly, []string{"monthly 3 12.99"}},
		{"older than three years", every(t, "2023-01-01", 30, 3, "10"), nil},
		{"exactly 10 percent", []string{"2026-01-05 10", "2026-02-05 11", "2026-03-05 9.9"}, []string{"monthly 3 9.9"}},
		{"more than 10 percent", []string{"2026-01-05 10", "2026-02-05 11.01", "2026-03-05 10"}, nil},
		{"a slow rise", []string{"2026-01-05 10", "2026-02-05 10.9", "2026-03-05 11.9", "2026-04-05 13"}, []string{"monthly 4 13"}},
		{
			"two contracts of one counterparty",
			[]string{"2026-01-05 10", "2026-01-07 30", "2026-02-05 10", "2026-02-07 30", "2026-03-05 10", "2026-03-07 30"},
			[]string{"monthly 3 10", "monthly 3 30"},
		},
		{"one extra purchase", append([]string{"2026-01-20 12.99", "2026-02-20 80"}, monthly...), []string{"monthly 3 12.99"}},
		{"weekly shopping", every(t, "2026-01-02", 7, 20, "50"), nil},
		{
			"a shop with many amounts",
			[]string{"2025-03-01 20", "2025-05-01 55", "2025-08-01 7", "2025-11-01 130", "2026-03-01 20"},
			nil,
		},
		{
			"a yearly one beside a monthly one",
			[]string{"2025-03-01 99", "2025-05-01 10", "2025-06-01 10", "2025-07-01 10", "2026-03-01 99"},
			[]string{"monthly 3 10", "yearly 2 99 unconfirmed"},
		},
		{"the name in another form", []string{"2026-01-05 10 Video  Club", "2026-02-05 10 video club ", "2026-03-05 10 VIDEO CLUB"}, []string{"monthly 3 10"}},
		{"without name and IBAN", []string{"2026-01-05 10 ", "2026-02-05 10 ", "2026-03-05 10 "}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := describe(Detect(payments(t, tc.entries...), date(t, today)))
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParty(t *testing.T) {
	t.Parallel()
	a := NewParty("One", "de89 3704", "")
	for _, tc := range []struct {
		name  string
		other Party
		want  bool
	}{
		{"equal IBANs, other names", NewParty("Two", "DE893704", ""), true},
		{"other IBAN, equal names", NewParty("One", "DE00", ""), false},
		{"no IBAN on one side", NewParty(" one ", "", ""), true},
		{"the own IBAN counts as none", NewParty("one", "DE11", "de11"), true},
		{"other name without IBAN", NewParty("Two", "", ""), false},
	} {
		if got := a.compared().same(tc.other.compared()); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}

func TestAddMonths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		from   string
		months int
		want   string
	}{
		{"2026-01-31", 1, "2026-02-28"},
		{"2028-01-31", 1, "2028-02-29"},
		{"2026-01-31", 2, "2026-03-31"},
		{"2026-03-31", -1, "2026-02-28"},
		{"2026-12-15", 1, "2027-01-15"},
		{"2024-02-29", 12, "2025-02-28"},
	} {
		if got := addMonths(date(t, tc.from), tc.months).Format(time.DateOnly); got != tc.want {
			t.Errorf("%s %+d: %s, want %s", tc.from, tc.months, got, tc.want)
		}
	}
}

func monthlyContract(t *testing.T, n int, amount, due string) Contract {
	t.Helper()
	return Contract{
		ID: uuid.MustParse(fmt.Sprintf("01970000-0000-7000-8000-%012d", 900+n)), Share: big.NewRat(1, 1),
		Terms: Terms{
			AccountID: testAccount, Name: fmt.Sprintf("c%d", n), Amount: amount, Currency: "EUR", Interval: Monthly,
			Due: date(t, due), Party: Party{Name: "Streaming"},
		},
	}
}

func follow(t *testing.T, today string, entries []string, contracts ...Contract) ([]State, map[uuid.UUID]bool, []*Series) {
	t.Helper()
	all := payments(t, entries...)
	series := Detect(all, date(t, today))
	states, claimed := Follow(contracts, all, series, date(t, today))
	return states, claimed, series
}

func dayText(d time.Time) string {
	if d.IsZero() {
		return ""
	}
	return d.Format(time.DateOnly)
}

func TestFollow(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, today          string
		entries              []string
		due, ends            string
		amount, next, latest string
	}{
		{
			name: "the next charge", today: "2026-03-10", due: "2026-03-05",
			entries: []string{"2026-02-05 10", "2026-03-06 10.50"}, amount: "10.50", next: "2026-04-06", latest: "2026-03-06",
		},
		{
			name: "a price jump", today: "2026-04-10", due: "2026-02-05",
			entries: []string{"2026-01-05 10", "2026-02-05 14", "2026-03-05 14"}, amount: "14", next: "2026-04-05", latest: "2026-03-05",
		},
		{
			name: "a jump above 50 percent", today: "2026-02-10", due: "2026-02-05",
			entries: []string{"2026-02-05 15.01"}, amount: "10", next: "2026-02-05",
		},
		{
			name: "a parallel series is not taken", today: "2026-04-10", due: "2026-04-05",
			entries: []string{"2026-01-07 13", "2026-02-07 13", "2026-03-07 13", "2026-04-07 13", "2026-03-05 10"},
			amount:  "10", next: "2026-04-05", latest: "2026-03-05",
		},
		{
			name: "a missed payment moves the due date", today: "2026-03-30", due: "2026-03-05",
			entries: []string{"2026-02-05 10"}, amount: "10", next: "2026-04-05", latest: "2026-02-05",
		},
		{
			name: "still in the window", today: "2026-03-19", due: "2026-03-05",
			amount: "10", next: "2026-03-05",
		},
		{
			name: "the end stops it", today: "2026-06-30", due: "2026-03-05", ends: "2026-03-31",
			entries: []string{"2026-03-05 10", "2026-04-05 10", "2026-05-05 10"}, amount: "10", next: "2026-04-05", latest: "2026-03-05",
		},
		{
			name: "a short month", today: "2026-02-01", due: "2026-01-31",
			entries: []string{"2026-01-31 10"}, amount: "10", next: "2026-02-28", latest: "2026-01-31",
		},
		{
			name: "the day returns after a short month", today: "2026-03-20", due: "2026-01-31",
			amount: "10", next: "2026-03-31",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := monthlyContract(t, 1, "10", tc.due)
			if tc.ends != "" {
				c.Ends = date(t, tc.ends)
			}
			states, _, _ := follow(t, tc.today, tc.entries, c)
			s := states[0]
			if s.Amount != tc.amount || dayText(s.NextDue()) != tc.next || dayText(s.LastCharge) != tc.latest {
				t.Errorf("amount %s, next %s, latest %s", s.Amount, dayText(s.NextDue()), dayText(s.LastCharge))
			}
		})
	}
}

func TestFollowClaimsEachChargeOnce(t *testing.T) {
	t.Parallel()
	entries := []string{"2026-02-05 10", "2026-02-05 10", "2026-03-05 10"}
	states, claimed, _ := follow(t, "2026-03-10", entries,
		monthlyContract(t, 2, "10", "2026-03-05"), monthlyContract(t, 1, "10", "2026-03-05"))
	// The contract with the lower ID is followed first.
	if len(claimed) != 3 || states[0].Name != "c1" || dayText(states[0].LastCharge) != "2026-03-05" ||
		dayText(states[1].LastCharge) != "2026-02-05" {
		t.Errorf("%d claimed, %+v", len(claimed), states)
	}
}

func TestCancelBy(t *testing.T) {
	t.Parallel()
	today := "2026-06-15"
	for _, tc := range []struct {
		name, ends string
		count      int
		unit       NoticeUnit
		renewal    int
		want       string
		ended      bool
	}{
		{name: "days", ends: "2026-12-31", count: 30, unit: Day, want: "2026-12-01"},
		{name: "weeks", ends: "2026-12-31", count: 2, unit: Week, want: "2026-12-17"},
		{name: "months", ends: "2026-12-31", count: 3, unit: Month, want: "2026-09-30"},
		{name: "past and final", ends: "2026-06-01", count: 1, unit: Month, want: "2026-05-01", ended: true},
		{name: "renews, still in time", ends: "2026-12-31", count: 3, unit: Month, renewal: 12, want: "2026-09-30"},
		{name: "renews, too late for this term", ends: "2026-07-31", count: 3, unit: Month, renewal: 12, want: "2027-04-30"},
		{name: "renewed several times", ends: "2025-01-31", count: 1, unit: Month, renewal: 1, want: "2026-06-30"},
		{name: "on the last day for notice", ends: "2026-07-15", count: 1, unit: Month, renewal: 12, want: "2026-06-15"},
		{name: "renews without a notice period", ends: "2025-01-31", renewal: 12},
		{name: "no notice period", ends: "2026-12-31"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := monthlyContract(t, 1, "10", "2026-07-01")
			c.Ends, c.NoticeCount, c.NoticeUnit, c.RenewalMonths = date(t, tc.ends), tc.count, tc.unit, tc.renewal
			states, _, _ := follow(t, today, nil, c)
			if got := dayText(states[0].CancelBy); got != tc.want || states[0].Ended != tc.ended {
				t.Errorf("cancel by %q ended %v, want %q %v", got, states[0].Ended, tc.want, tc.ended)
			}
		})
	}
}

func TestOffered(t *testing.T) {
	t.Parallel()
	monthly := []string{"2026-01-05 10", "2026-02-05 10", "2026-03-05 10"}
	rejected := Rejection{
		AccountID: testAccount, Party: Party{Name: "streaming"}, Amount: "10", Currency: "EUR", Interval: Monthly,
		LastCharge: date(t, "2026-03-05"),
	}
	for _, tc := range []struct {
		name, today string
		entries     []string
		rejections  []Rejection
		contracts   []Contract
		want        []string
	}{
		{name: "offered", today: "2026-03-10", entries: monthly, want: []string{"monthly 3 10"}},
		{name: "the last day of the grace period", today: "2026-04-19", entries: monthly, want: []string{"monthly 3 10"}},
		{name: "past the grace period", today: "2026-04-20", entries: monthly},
		{name: "paid by a contract", today: "2026-03-10", entries: monthly, contracts: []Contract{monthlyContract(t, 1, "10", "2026-04-05")}},
		{name: "rejected", today: "2026-03-10", entries: monthly, rejections: []Rejection{rejected}},
		{
			name: "after a new charge and a slow rise", today: "2026-05-10", rejections: []Rejection{rejected},
			entries: append([]string{"2026-04-05 10.90", "2026-05-05 11.80"}, monthly...),
		},
		{
			name: "after a jump of 30 percent", today: "2026-06-10", rejections: []Rejection{rejected},
			entries: append([]string{"2026-04-05 13", "2026-05-05 13", "2026-06-05 13"}, monthly...),
		},
		{
			name: "a parallel contract of the counterparty", today: "2026-03-10", rejections: []Rejection{rejected},
			entries: append([]string{"2026-01-07 30", "2026-02-07 30", "2026-03-07 30"}, monthly...),
			want:    []string{"monthly 3 30"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, claimed, series := follow(t, tc.today, tc.entries, tc.contracts...)
			if got := describe(Offered(series, claimed, tc.rejections, date(t, tc.today))); !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSummarize(t *testing.T) {
	t.Parallel()
	today := "2026-03-10"
	third := monthlyContract(t, 1, "10", "2026-03-31")
	third.Household, third.Share = true, big.NewRat(3333, 10000)
	dollars := monthlyContract(t, 2, "100", "2026-05-01")
	dollars.Currency, dollars.Interval = "USD", Yearly
	saving := monthlyContract(t, 3, "50", "2026-03-01")
	saving.Saving = true
	ended := monthlyContract(t, 4, "70", "2026-03-20")
	ended.Ends = date(t, "2026-03-09")
	renewing := monthlyContract(t, 5, "7", "2026-03-20")
	renewing.Ends, renewing.RenewalMonths = date(t, "2026-01-01"), 1
	nothing := monthlyContract(t, 6, "5", "2026-03-15")
	nothing.Household, nothing.Share = true, new(big.Rat)
	states, _, _ := follow(t, today, nil, third, dollars, saving, ended, renewing, nothing)

	for _, tc := range []struct {
		scope    Scope
		totals   []Total
		expected []string
	}{
		{
			Person,
			[]Total{
				{"EUR", "10.33", "124.00", "50.00", "600.00", "60.33"},
				{"USD", "8.33", "100.00", "0.00", "0.00", "0.00"},
			},
			[]string{"2026-03-01 50.00 c3", "2026-03-20 7.00 c5", "2026-03-31 3.33 c1"},
		},
		{
			Household,
			[]Total{{"EUR", "15.00", "180.00", "0.00", "0.00", "15.00"}},
			[]string{"2026-03-15 5.00 c6", "2026-03-31 10.00 c1"},
		},
	} {
		got := Summarize(states, tc.scope, date(t, today))
		var expected []string
		for _, x := range got.Expected {
			expected = append(expected, dayText(x.Due)+" "+x.Amount+" "+x.Name)
		}
		if !slices.Equal(got.Totals, tc.totals) || !slices.Equal(expected, tc.expected) || dayText(got.Until) != "2026-03-31" {
			t.Errorf("%s: %+v %q until %s", tc.scope, got.Totals, expected, dayText(got.Until))
		}
	}
}

// The share of a year is rounded, not the one of each payment.
func TestSummarizeHalfOfAYear(t *testing.T) {
	t.Parallel()
	c := monthlyContract(t, 1, "12.99", "2026-03-20")
	c.Household, c.Share = true, big.NewRat(1, 2)
	states, _, _ := follow(t, "2026-03-10", nil, c)
	got := Summarize(states, Person, date(t, "2026-03-10"))
	if got.Totals[0].FixedPerYear != "77.94" || got.Totals[0].FixedPerMonth != "6.50" || got.Expected[0].Amount != "6.50" {
		t.Errorf("%+v", got)
	}
}

// A due date far back and many payments must not make a read slow.
func TestFollowStaysFastWithManyPaymentsAndOldDueDates(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-06-30")
	var charges []*Charge
	for i := range 3000 {
		text := "10"
		charges = append(charges, &Charge{
			ID: uuid.Must(uuid.NewV7()), AccountID: testAccount, Currency: "EUR", Text: text, Amount: rat(text),
			Date: today.AddDate(0, 0, -(i % 1000)), Party: Party{Name: "Shop " + string(rune('A'+i%26))},
		})
	}
	// The one contract with payments of its own.
	charges = append(charges, payments(t, "2026-04-15 12.99", "2026-05-15 12.99", "2026-06-15 13.99")...)
	contracts := make([]Contract, 200)
	for i := range contracts {
		name := "Nobody"
		if i == 0 {
			name = " streaming "
		}
		contracts[i] = Contract{ID: uuid.Must(uuid.NewV7()), Share: big.NewRat(1, 1), Terms: Terms{
			AccountID: testAccount, Currency: "EUR", Amount: "12.99", Interval: Monthly,
			Due: date(t, "1901-01-15"), Party: Party{Name: name},
		}}
	}
	start := time.Now()
	states, _ := Follow(contracts, charges, nil, today)
	// Without an index this takes minutes, with one well under a second.
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("following took %s", took)
	}
	if got := states[0]; got.Amount != "13.99" || got.NextDue() != date(t, "2026-07-15") {
		t.Errorf("got %s due %s", got.Amount, got.NextDue().Format(time.DateOnly))
	}
}

// Many payments of different amounts to one counterparty must not make a read slow. Within 20 days
// none follows another, so each one starts a series that stays open.
func TestManyPaymentsToOneCounterpartyStayFast(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-06-30")
	charges := make([]*Charge, 100000)
	for i := range charges {
		text := fmt.Sprintf("%d.%02d", 1+i*7919%9973, i%100)
		charges[i] = &Charge{
			ID: uuid.Must(uuid.NewV7()), AccountID: testAccount, Currency: "EUR", Text: text, Amount: rat(text),
			Date: today.AddDate(0, 0, -(i % 20)), Party: Party{Name: "Streaming"},
		}
	}
	// These follow all of the above, a month later.
	charges = append(charges, payments(t, "2026-04-15 12.99", "2026-05-15 12.99", "2026-06-15 12.99")...)
	contracts := make([]Contract, 200)
	for i := range contracts {
		contracts[i] = monthlyContract(t, i, fmt.Sprintf("%d", 10+i), "2026-06-15")
	}
	start := time.Now()
	series := Detect(charges, today)
	states, _ := Follow(contracts, charges, series, today)
	// Comparing each charge with each open series takes minutes, this a few seconds at most.
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("took %s", took)
	}
	if len(states) != 200 || states[0].LastCharge.IsZero() {
		t.Errorf("%d states, the first without a payment", len(states))
	}
}

// The rejections of a counterparty must not be compared with each of its series.
func TestOfferedStaysFastWithManyRejections(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-06-30")
	charges := payments(t, "2026-04-15 12.99", "2026-05-15 12.99", "2026-06-15 12.99")
	series := make([]*Series, 20000)
	for i := range series {
		series[i] = &Series{Charges: charges, Interval: Monthly}
	}
	rejections := make([]Rejection, 5000)
	for i := range rejections {
		// No series has an amount like this one, so none of them covers a series.
		rejections[i] = Rejection{
			AccountID: testAccount, Party: Party{Name: "streaming"}, Currency: "EUR", Interval: Monthly,
			Amount: "1000000", LastCharge: today.AddDate(0, 0, -(i % 400)),
		}
	}
	start := time.Now()
	offered := Offered(series, nil, rejections, today)
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("took %s", took)
	}
	if len(offered) != len(series) {
		t.Errorf("%d offered", len(offered))
	}
}
