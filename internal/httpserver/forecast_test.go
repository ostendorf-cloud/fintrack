// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

// monthStart is the first day of a month before or after the running one. Bookings on it leave
// nothing for the rest of a month.
func monthStart(offset int) string {
	y, m, _ := time.Now().UTC().Date()
	return time.Date(y, m+time.Month(offset), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

func (p *person) forecast(view string) []gen.ForecastCurrency {
	p.t.Helper()
	var out gen.Forecast
	p.get("/v1/forecast?view="+view, &out)
	return out.Currencies
}

func (p *person) euros(view string) gen.ForecastCurrency {
	p.t.Helper()
	for _, c := range p.forecast(view) {
		if c.Currency == "EUR" {
			return c
		}
	}
	p.t.Fatal("no forecast in EUR")
	return gen.ForecastCurrency{}
}

// history books the same amounts on the first day of each of the past months. One month more than
// the average covers, because it starts after the month of the oldest booking.
func (p *person) history(account uuid.UUID, months int, rows map[string]string, category ...uuid.UUID) {
	p.t.Helper()
	for i := months + 1; i >= 1; i-- {
		for name, amount := range rows {
			p.book(account, monthStart(-i), amount, name, category...)
		}
	}
}

func usual(income, spending, saved, moved, contracts string) *gen.ForecastUsual {
	return &gen.ForecastUsual{Income: income, Spending: spending, Saved: saved, Moved: moved, Contracts: contracts}
}

func TestForecastOfAPersonAndAHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	current := anna.manualAccount("Current", "current", "1000")
	joint := anna.manualAccount("Joint", "current", "400")
	anna.manualAccount("Depot", "depot", "5000")
	anna.share(joint.Id, h.Id, nil)
	anna.history(current.Id, 4, map[string]string{"Employer": "3000", "Market": "-500", "Rent": "-1000"})
	anna.history(joint.Id, 4, map[string]string{"Power": "-100"})
	// Entered after many payments: none of them counts as usual spending as well.
	rent := contractBody(current.Id, "Rent", "1000", "monthly", monthStart(1))
	rent["counterparty_name"] = "Rent"
	anna.do(http.MethodPost, "/v1/contracts", rent, http.StatusCreated, nil)

	got := anna.euros("person")
	if got.FullMonths != 4 || text(got.Balance) != "1200.00" || got.AccountsMissing != 0 || len(got.Months) != 13 {
		t.Fatalf("%+v", got)
	}
	if diff := cmp.Diff(usual("3000.00", "550.00", "0.00", "0.00", "1000.00"), got.Usual); diff != "" {
		t.Error(diff)
	}
	if text(got.LeftPerMonth) != "1450.00" || got.GoalsPerMonth != nil || got.GoalsState != nil {
		t.Errorf("left %s, goals %v", text(got.LeftPerMonth), got.GoalsPerMonth)
	}
	// Nothing varies, so there is no range.
	for i, want := range map[int]gen.ForecastMonth{
		0:  {Month: monthStart(0)[:7], Amount: "1200.00", Low: "1200.00", High: "1200.00", Contracts: "0.00"},
		1:  {Month: monthStart(1)[:7], Amount: "2650.00", Low: "2650.00", High: "2650.00", Contracts: "1000.00"},
		12: {Month: monthStart(12)[:7], Amount: "18600.00", Low: "18600.00", High: "18600.00", Contracts: "1000.00"},
	} {
		if diff := cmp.Diff(want, got.Months[i]); diff != "" {
			t.Errorf("month %d: %s", i, diff)
		}
	}

	home := ben.euros("household")
	if text(home.Balance) != "400.00" || text(home.LeftPerMonth) != "-100.00" {
		t.Errorf("household %+v", home)
	}
	// The balance of today is what the accounts say.
	for _, p := range []*person{anna, ben} {
		sum := new(big.Rat)
		for _, a := range p.accounts() {
			if a.Kind == "depot" {
				continue
			}
			r, ok := new(big.Rat).SetString(*a.MyBalance)
			if !ok {
				t.Fatal(*a.MyBalance)
			}
			sum.Add(sum, r)
		}
		if got := text(p.euros("person").Balance); got != sum.FloatString(2) {
			t.Errorf("balance %s, accounts %s", got, sum.FloatString(2))
		}
	}

	// The private account of another member changes nothing in either view.
	before := [][]gen.ForecastCurrency{anna.forecast("person"), anna.forecast("household")}
	private := ben.manualAccount("Private", "savings", "999")
	ben.history(private.Id, 4, map[string]string{"Hobby": "-77"})
	ben.addGoal(goalBody(ben.me.PersonalSpaceId, "Secret", "50000", nil, "0"))
	after := [][]gen.ForecastCurrency{anna.forecast("person"), anna.forecast("household")}
	if diff := cmp.Diff(before, after); diff != "" {
		t.Error(diff)
	}

	// The goals of the matching space together, against what is left.
	for _, amount := range []string{"2000", "3000"} {
		body := goalBody(anna.me.PersonalSpaceId, amount, amount, nil, "0")
		body["due_on"] = monthStart(2)
		anna.addGoal(body)
	}
	got = anna.euros("person")
	if got.GoalsState == nil || *got.GoalsState != "short" || got.GoalsPerMonth == nil {
		t.Errorf("goals %v %v", text(got.GoalsPerMonth), got.GoalsState)
	}
	if home := anna.euros("household"); home.GoalsPerMonth != nil {
		t.Errorf("goals of the household %s", text(home.GoalsPerMonth))
	}
	small := goalBody(h.Id, "Small", "1", nil, "0")
	small["due_on"] = monthStart(2)
	anna.addGoal(small)
	if home := anna.euros("household"); home.GoalsState == nil || *home.GoalsState != "short" {
		t.Errorf("household with nothing left %+v", home)
	}
}

func TestForecastCountsTransfersByWhereTheyGo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	current := p.manualAccount("Current", "current", "1000")
	savings := p.manualAccount("Savings", "savings", "0")
	loan := p.manualAccount("Loan", "loan", "-5000")
	transfers := p.category(p.me.PersonalSpaceId, "transfers").Id
	p.history(current.Id, 3, map[string]string{"Employer": "2000"})
	before := p.euros("person")

	p.history(current.Id, 3, map[string]string{"Own": "-100"}, transfers)
	p.history(savings.Id, 3, map[string]string{"Own": "100"}, transfers)
	if diff := cmp.Diff(before, p.euros("person")); diff != "" {
		t.Errorf("between two counted accounts: %s", diff)
	}

	p.history(current.Id, 3, map[string]string{"Bank": "-300"}, transfers)
	p.history(loan.Id, 3, map[string]string{"Bank": "300"}, transfers)
	got := p.euros("person")
	if diff := cmp.Diff(usual("2000.00", "0.00", "0.00", "-300.00", "0.00"), got.Usual); diff != "" {
		t.Error(diff)
	}
	if text(got.LeftPerMonth) != "1700.00" || got.Months[1].Amount != "2700.00" {
		t.Errorf("left %s, next %+v", text(got.LeftPerMonth), got.Months[1])
	}
}

func TestForecastWithoutEnoughOfSomething(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	if got := p.forecast("person"); len(got) != 0 {
		t.Errorf("without accounts: %+v", got)
	}
	current := p.manualAccount("Current", "current", "10")
	p.history(current.Id, 2, map[string]string{"Market": "-1"})
	got := p.euros("person")
	if got.FullMonths != 2 || got.Usual != nil || len(got.Months) != 0 || got.LeftPerMonth != nil || text(got.Balance) != "10.00" {
		t.Errorf("two months: %+v", got)
	}

	// A second currency, and an account without a balance.
	p.newAccount("Dollars", "USD", "")
	unknown := p.manualAccount("Unknown", "cash", "5")
	f.exec(t, `DELETE FROM balances WHERE account_id = $1`, unknown.Id)
	all := p.forecast("person")
	if len(all) != 2 || all[0].Currency != "EUR" || all[0].AccountsMissing != 1 || text(all[0].Balance) != "10.00" ||
		all[1].Currency != "USD" || text(all[1].Balance) != "0.00" {
		t.Errorf("%+v", all)
	}

	p.refused(http.MethodGet, "/v1/forecast?view=household", nil, 404, "not_found")
	p.refused(http.MethodGet, "/v1/forecast", nil, 400, "invalid_request")
	p.refused(http.MethodGet, "/v1/forecast?view=all", nil, 400, "invalid_request")
}
