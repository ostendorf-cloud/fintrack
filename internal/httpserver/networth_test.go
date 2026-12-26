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

func (p *person) netWorth(view, month string) []gen.NetWorthCurrency {
	p.t.Helper()
	var out gen.NetWorth
	p.get("/v1/net-worth?view="+view+"&month="+month, &out)
	return out.Currencies
}

func thisMonth() string { return time.Now().UTC().Format("2006-01") }

// storedOnly replaces every stored balance with those the test adds, on days in the past, which no
// request can set.
func (f *fixture) storedOnly(t *testing.T) func(account uuid.UUID, day, amount string) {
	t.Helper()
	f.exec(t, `DELETE FROM balances`)
	return func(account uuid.UUID, day, amount string) {
		t.Helper()
		f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency)
			SELECT uuidv7(), space_id, id, $2, $3, currency FROM accounts WHERE id = $1`, account, day, amount)
	}
}

// listed are the accounts of a currency with what they count.
func listed(t *testing.T, c gen.NetWorthCurrency) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, a := range c.Accounts {
		out[a.Name] = rounded(t, a.Amount)
	}
	return out
}

func worth(month, amount, assets, debts string, missing int) gen.NetWorthMonth {
	return gen.NetWorthMonth{Month: month, Amount: amount, Assets: assets, Debts: debts, AccountsMissing: missing}
}

func TestNetWorthOfAPersonAndAHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	anna.manualAccount("Current", "current", "1000")
	// A loan counts as a minus, however it was entered.
	anna.manualAccount("Loan entered as owed", "loan", "-200")
	anna.manualAccount("Loan entered as a figure", "loan", "300")
	anna.manualAccount("Depot", "depot", "5000")
	joint := anna.manualAccount("Joint", "current", "100.01")
	jointLoan := anna.manualAccount("Joint loan", "loan", "50.01")
	anna.share(joint.Id, h.Id, nil)
	anna.share(jointLoan.Id, h.Id, nil)
	ben.manualAccount("Private of Ben", "savings", "999")

	only := func(p *person, view string) gen.NetWorthCurrency {
		t.Helper()
		got := p.netWorth(view, thisMonth())
		if len(got) != 1 || got[0].Currency != "EUR" || len(got[0].Months) == 0 {
			t.Fatalf("%s: %+v", view, got)
		}
		return got[0]
	}
	for _, c := range []struct {
		name     string
		who      *person
		view     string
		want     gen.NetWorthMonth
		accounts map[string]string
	}{
		{
			// Each half is rounded before it is added: 50.01 and 25.01.
			"person", anna, "person", worth(thisMonth(), "5525.00", "6050.01", "-525.01", 0),
			map[string]string{
				"Current": "1000.00", "Loan entered as owed": "-200.00", "Loan entered as a figure": "-300.00",
				"Depot": "5000.00", "Joint": "50.01", "Joint loan": "-25.01",
			},
		},
		{
			"household", anna, "household", worth(thisMonth(), "50.00", "100.01", "-50.01", 0),
			map[string]string{"Joint": "100.01", "Joint loan": "-50.01"},
		},
		{
			"person of the other member", ben, "person", worth(thisMonth(), "1024.00", "1049.01", "-25.01", 0),
			map[string]string{"Private of Ben": "999.00", "Joint": "50.01", "Joint loan": "-25.01"},
		},
		{
			"household of the other member", ben, "household", worth(thisMonth(), "50.00", "100.01", "-50.01", 0),
			map[string]string{"Joint": "100.01", "Joint loan": "-50.01"},
		},
	} {
		got := only(c.who, c.view)
		if diff := cmp.Diff(c.want, got.Months[len(got.Months)-1], cmpAmounts()); diff != "" {
			t.Errorf("%s: %s", c.name, diff)
		}
		if diff := cmp.Diff(c.accounts, listed(t, got)); diff != "" {
			t.Errorf("%s: %s", c.name, diff)
		}
	}

	// The accounts of the running month are what the accounts say, apart from the sign of a loan.
	mine := map[uuid.UUID]string{}
	for _, a := range anna.accounts() {
		r, ok := new(big.Rat).SetString(*a.MyBalance)
		if !ok {
			t.Fatal(*a.MyBalance)
		}
		if a.Kind == "loan" {
			r.Abs(r).Neg(r)
		}
		mine[a.Id] = r.FloatString(2)
	}
	counted := map[uuid.UUID]string{}
	for _, a := range only(anna, "person").Accounts {
		counted[a.Id] = rounded(t, a.Amount)
	}
	if diff := cmp.Diff(mine, counted); diff != "" {
		t.Error(diff)
	}
}

func TestNetWorthCourseOfADepot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	depot := p.manualAccount("Depot", "depot", "0")
	current := p.manualAccount("Current", "current", "0")
	stored := f.storedOnly(t)
	stored(depot.Id, "2025-02-10", "5000")
	stored(depot.Id, "2025-05-31", "6000")
	stored(current.Id, "2025-03-31", "500")
	stored(current.Id, "2025-05-10", "700")
	p.book(current.Id, "2025-04-10", "-50", "x")
	p.book(current.Id, "2025-05-20", "-30", "x")

	got := p.netWorth("person", chosen)
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	want := []gen.NetWorthMonth{
		// Before the first value of the depot it is missing. Before the first transaction the current
		// account is missing too, so these months have no point.
		worth("2025-02", "5000.00", "5000.00", "0", 1),
		worth("2025-03", "5500.00", "5500.00", "0", 0),
		// The depot keeps its value. The current account is the next stored balance.
		worth("2025-04", "5700.00", "5700.00", "0", 0),
		worth("2025-05", "6670.00", "6670.00", "0", 0),
		worth("2025-06", "6670.00", "6670.00", "0", 0),
	}
	if diff := cmp.Diff(want, got[0].Months, cmpAmounts()); diff != "" {
		t.Error(diff)
	}
	if diff := cmp.Diff(map[string]string{"Current": "670.00", "Depot": "6000.00"}, listed(t, got[0])); diff != "" {
		t.Error(diff)
	}

	// The balances of the statistics have the same values of the depot.
	balances := p.currency("person", chosen, "EUR").Balances
	if len(balances) != len(got[0].Months) {
		t.Fatalf("%d balances, %d months", len(balances), len(got[0].Months))
	}
	for i, b := range balances {
		if fixed(t, b.Amount) != fixed(t, got[0].Months[i].Amount) {
			t.Errorf("%s: balance %s, net worth %s", b.Month, b.Amount, got[0].Months[i].Amount)
		}
	}

	// An account without a balance in the chosen month is listed without an amount.
	early := p.netWorth("person", "2025-02")
	if len(early) != 1 {
		t.Fatalf("%+v", early)
	}
	if diff := cmp.Diff(map[string]string{"Current": "null", "Depot": "5000.00"}, listed(t, early[0])); diff != "" {
		t.Error(diff)
	}
	// Without any value in the 13 months there is no currency.
	if before := p.netWorth("person", "2024-01"); len(before) != 0 {
		t.Errorf("before the first value: %+v", before)
	}
}

func TestNetWorthKeepsTheCurrenciesApart(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.manualAccount("Current", "current", "10")
	p.newAccount("Dollars", "USD", "")

	got := p.netWorth("person", thisMonth())
	if len(got) != 2 || got[0].Currency != "EUR" || got[1].Currency != "USD" {
		t.Fatalf("%+v", got)
	}
	for i, want := range []string{"10.00", "0.00"} {
		months := got[i].Months
		if len(months) == 0 || fixed(t, months[len(months)-1].Amount) != want || len(got[i].Accounts) != 1 {
			t.Errorf("%s: %+v", got[i].Currency, got[i])
		}
	}
}

func TestNetWorthRefusals(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	if got := p.netWorth("person", chosen); len(got) != 0 {
		t.Errorf("without accounts: %+v", got)
	}
	p.refused(http.MethodGet, "/v1/net-worth?view=household&month="+chosen, nil, 404, "not_found")
	for _, query := range []string{
		"view=person", "month=" + chosen, "view=all&month=" + chosen, "view=person&month=2025-13", "view=person&month=0000-01",
	} {
		p.refused(http.MethodGet, "/v1/net-worth?"+query, nil, 400, "invalid_request")
	}
}
