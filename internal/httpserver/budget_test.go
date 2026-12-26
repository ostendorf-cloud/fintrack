// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/budget"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

func budgetBody(category uuid.UUID, period, amount string, carryOver bool) map[string]any {
	return map[string]any{"category_id": category, "period": period, "currency": "EUR", "amount": amount, "carry_over": carryOver}
}

func (p *person) addBudget(body map[string]any) gen.Budget {
	p.t.Helper()
	var b gen.Budget
	p.do(http.MethodPost, "/v1/budgets", body, http.StatusCreated, &b)
	return b
}

func (p *person) budgets(query string) []gen.Budget {
	p.t.Helper()
	var list gen.BudgetList
	p.get("/v1/budgets?limit=200"+query, &list)
	return list.Items
}

// budgetsOn is the budget service with a clock that stands on a day, so that no test depends on the
// day it runs.
func (f *fixture) budgetsOn(t *testing.T, day string) *budget.Service {
	t.Helper()
	at, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	return budget.New(f.pool, func() time.Time { return at.Add(12 * time.Hour) })
}

func (p *person) budgetOn(day string, category uuid.UUID, period, currency, amount string, carryOver bool) sqlcgen.ListBudgetsRow {
	p.t.Helper()
	b, err := p.f.budgetsOn(p.t, day).Create(p.t.Context(), p.me.Id, budget.Input{
		CategoryID: category, Period: period, Currency: currency, Amount: amount, CarryOver: carryOver,
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return b
}

func (p *person) readBudget(day string, id uuid.UUID) sqlcgen.ListBudgetsRow {
	p.t.Helper()
	rows, err := p.f.budgetsOn(p.t, day).List(p.t.Context(), p.me.Id, nil)
	if err != nil {
		p.t.Fatal(err)
	}
	i := slices.IndexFunc(rows, func(b sqlcgen.ListBudgetsRow) bool { return b.ID == id })
	if i < 0 {
		p.t.Fatalf("no budget %s on %s", id, day)
	}
	return rows[i]
}

type figures struct{ Carried, Available, Spent, Left, Expected, State string }

func figuresOf(b sqlcgen.ListBudgetsRow) figures {
	return figures{b.Carried, b.Available, b.Spent, b.Remaining, b.Expected, b.State}
}

func TestBudgetsCountWhatTheListShows(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	giro := anna.newAccount("Giro", "EUR", giroIBAN)
	joint := anna.newAccount("Joint", "EUR", jointIBAN)
	dollars := anna.newAccount("Dollars", "USD", "")
	anna.share(joint.Id, h.Id, nil)

	own, shared := anna.me.PersonalSpaceId, h.Id
	living, commonLiving := anna.category(own, "living").Id, anna.category(shared, "living").Id
	groceries, commonGroceries := anna.category(own, "living.groceries").Id, anna.category(shared, "living.groceries").Id
	market := anna.addCategory(map[string]any{"space_id": own, "name": "Market", "parent_id": living}).Id
	bakery := anna.addCategory(map[string]any{"space_id": shared, "name": "Bakery", "parent_id": commonLiving}).Id
	transfers := anna.category(own, "transfers").Id

	anna.book(giro.Id, "2025-06-03", "-10.01", "Shop", groceries)
	anna.book(giro.Id, "2025-06-04", "-2", "Stall", market)
	anna.book(giro.Id, "2025-06-05", "-500", "Own account", transfers)
	anna.book(giro.Id, "2025-05-31", "-99", "Shop", groceries)
	anna.book(giro.Id, "2025-07-01", "-99", "Shop", groceries)
	anna.book(joint.Id, "2025-06-05", "-10.01", "Shop", commonGroceries)
	anna.book(joint.Id, "2025-06-07", "4", "Shop", commonGroceries)
	anna.book(joint.Id, "2025-06-08", "-3", "Bakery", bakery)
	anna.book(dollars.Id, "2025-06-09", "-7", "Shop", groceries)

	personal := anna.budgetOn("2025-06-15", groceries, "monthly", "EUR", "100", false)
	main := anna.budgetOn("2025-06-15", living, "monthly", "EUR", "100", false)
	usd := anna.budgetOn("2025-06-15", groceries, "monthly", "USD", "100", false)
	yearly := anna.budgetOn("2025-06-15", groceries, "yearly", "EUR", "1000", false)
	common := anna.budgetOn("2025-06-15", commonGroceries, "monthly", "EUR", "100", false)

	for _, tc := range []struct {
		name, view string
		id         uuid.UUID
		categories []uuid.UUID
		from       string
		spent      string
	}{
		// 10.01 of the own account and the halves of -10.01 and 4, each rounded: 5.01 and -2.
		{"personal subcategory", "person", personal.ID, []uuid.UUID{groceries, commonGroceries}, "2025-06", "13.0200"},
		// Also 2 of the own subcategory and half of 3 of the one of the household.
		{"main category", "person", main.ID, []uuid.UUID{living, commonLiving}, "2025-06", "16.5200"},
		{"other currency", "person", usd.ID, []uuid.UUID{groceries, commonGroceries}, "2025-06", "7.0000"},
		{"yearly", "person", yearly.ID, []uuid.UUID{groceries, commonGroceries}, "2025-01", "112.0200"},
		{"household", "household", common.ID, []uuid.UUID{commonGroceries}, "2025-06", "6.0100"},
	} {
		got := anna.readBudget("2025-06-15", tc.id)
		if got.Spent != tc.spent {
			t.Errorf("%s: spent %s, want %s", tc.name, got.Spent, tc.spent)
		}
		if diff := cmp.Diff(tc.categories, got.CategoryIds); diff != "" {
			t.Errorf("%s: categories:\n%s", tc.name, diff)
		}
		if got.FromMonth != tc.from || got.ToMonth != "2025-06" {
			t.Errorf("%s: from %s to %s", tc.name, got.FromMonth, got.ToMonth)
		}
		listed, _ := anna.counted(tc.view, "currency="+got.Currency+"&figure=spending&from="+got.FromMonth+"&to="+got.ToMonth+ofCategories(got.CategoryIds))
		if want := negated(t, got.Spent); listed != want {
			t.Errorf("%s: the list adds up to %s, want %s", tc.name, listed, want)
		}
	}

	// The household sees its budget and none of the personal ones, and the figures are the same.
	rows, err := f.budgetsOn(t, "2025-06-15").List(t.Context(), ben.me.Id, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].ID != common.ID || rows[0].Spent != "6.0100" {
		t.Errorf("budgets of the other member: %+v", rows)
	}
}

type booking struct{ date, amount string }

func TestBudgetExpectation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	groceries := p.category(p.me.PersonalSpaceId, "living.groceries").Id

	// Each case has a currency of its own, so that the history of one is not the one of another.
	for i, tc := range []struct {
		name, today, period, amount string
		bookings                    []booking
		want                        figures
	}{
		{
			"the example", "2025-06-15", "monthly", "70",
			[]booking{{"2025-02-01", "-1"}, {"2025-03-20", "-30"}, {"2025-04-20", "-60"}, {"2025-06-10", "-50"}},
			figures{"0.0000", "70.0000", "50.0000", "20.0000", "80.00", "tight"},
		},
		{
			"two full months", "2025-06-15", "monthly", "70",
			[]booking{{"2025-03-05", "-1"}, {"2025-04-20", "-60"}, {"2025-06-10", "-50"}},
			figures{"0.0000", "70.0000", "50.0000", "20.0000", "", "ok"},
		},
		{
			"the last day of February after a longer January", "2025-02-28", "monthly", "70",
			[]booking{{"2024-10-01", "-1"}, {"2024-12-31", "-10"}, {"2025-01-31", "-40"}, {"2025-02-10", "-50"}},
			figures{"0.0000", "70.0000", "50.0000", "20.0000", "50.00", "ok"},
		},
		{
			"a third is rounded", "2025-06-15", "monthly", "70",
			[]booking{{"2025-02-01", "-1"}, {"2025-05-16", "-2"}, {"2025-05-15", "-100"}},
			figures{"0.0000", "70.0000", "0.0000", "70.0000", "0.67", "ok"},
		},
		{
			"exactly the limit", "2025-06-15", "monthly", "50",
			[]booking{{"2025-06-10", "-50"}},
			figures{"0.0000", "50.0000", "50.0000", "0.0000", "", "ok"},
		},
		{
			"expected exactly the limit", "2025-06-15", "monthly", "80",
			[]booking{{"2025-02-01", "-1"}, {"2025-03-20", "-90"}, {"2025-06-10", "-50"}},
			figures{"0.0000", "80.0000", "50.0000", "30.0000", "80.00", "ok"},
		},
		{
			"over", "2025-06-15", "monthly", "50",
			[]booking{{"2025-06-10", "-60"}},
			figures{"0.0000", "50.0000", "60.0000", "-10.0000", "", "over"},
		},
		{
			"yearly with last year", "2025-06-15", "yearly", "160",
			[]booking{{"2024-06-15", "-5"}, {"2024-06-16", "-100"}, {"2024-12-31", "-20"}, {"2025-03-01", "-50"}},
			figures{"0.0000", "160.0000", "50.0000", "110.0000", "170.00", "tight"},
		},
		{
			"yearly without last year", "2025-06-15", "yearly", "160",
			[]booking{{"2024-06-16", "-100"}, {"2025-03-01", "-50"}},
			figures{"0.0000", "160.0000", "50.0000", "110.0000", "", "ok"},
		},
		{
			"yearly on the last day", "2025-12-31", "yearly", "160",
			[]booking{{"2024-12-31", "-7"}, {"2025-12-31", "-3"}},
			figures{"0.0000", "160.0000", "3.0000", "157.0000", "3.00", "ok"},
		},
	} {
		currency := "XA" + string(rune('A'+i))
		account := p.newAccount(tc.name, currency, "")
		for _, b := range tc.bookings {
			p.book(account.Id, b.date, b.amount, "Shop", groceries)
		}
		created := p.budgetOn(tc.today, groceries, tc.period, currency, tc.amount, false)
		if diff := cmp.Diff(tc.want, figuresOf(created)); diff != "" {
			t.Errorf("%s:\n%s", tc.name, diff)
		}
	}
}

func TestBudgetCarryOver(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	groceries := p.category(p.me.PersonalSpaceId, "living.groceries").Id
	account := p.newAccount("Giro", "EUR", giroIBAN)
	for _, b := range []booking{{"2025-02-10", "-900"}, {"2025-03-02", "-40"}, {"2025-05-10", "-300"}, {"2025-06-10", "-30"}} {
		p.book(account.Id, b.date, b.amount, "Shop", groceries)
	}
	id := p.budgetOn("2025-03-10", groceries, "monthly", "EUR", "100", true).ID

	check := func(step, day, carried, available string) {
		t.Helper()
		got := p.readBudget(day, id)
		if got.Carried != carried || got.Available != available {
			t.Errorf("%s: carried %s of %s, want %s of %s", step, got.Carried, got.Available, carried, available)
		}
	}
	update := func(day, amount string, carryOver bool) {
		t.Helper()
		if _, err := f.budgetsOn(t, day).Update(t.Context(), p.me.Id, id, budget.Change{Amount: amount, CarryOver: carryOver}); err != nil {
			t.Fatal(err)
		}
	}
	check("the first month", "2025-03-31", "0.0000", "100.0000")
	check("the rest of March", "2025-04-15", "60.0000", "160.0000")
	check("April without a transaction", "2025-05-15", "160.0000", "260.0000")
	check("after overspending", "2025-06-15", "0.0000", "100.0000")
	update("2025-06-15", "200", true)
	check("a new limit", "2025-06-15", "0.0000", "200.0000")
	check("an earlier month keeps its limit", "2025-04-15", "60.0000", "160.0000")
	check("the rest of June", "2025-07-15", "170.0000", "370.0000")
	update("2025-07-15", "200", false)
	check("switched off", "2025-07-15", "0.0000", "200.0000")
	update("2025-07-15", "200", true)
	check("switched on again", "2025-07-15", "0.0000", "200.0000")
	check("starts anew", "2025-08-15", "200.0000", "400.0000")
	update("2025-08-15", "200", true)
	check("saving keeps the start", "2025-08-15", "200.0000", "400.0000")
}

func TestBudgetsRefuse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben, stranger := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	h := makeHousehold(t, anna, ben)
	own := anna.me.PersonalSpaceId
	groceries := anna.category(own, "living.groceries").Id

	with := func(field string, value any) map[string]any {
		body := budgetBody(groceries, "monthly", "10", false)
		body[field] = value
		return body
	}
	for name, body := range map[string]map[string]any{
		"an income category": with("category_id", anna.category(own, "income").Id),
		"zero":               with("amount", "0.00"),
		"below zero":         with("amount", "-1"),
		"five decimals":      with("amount", "1.00000"),
		"sixteen digits":     with("amount", "1234567890123456"),
		"no number":          with("amount", "1e3"),
		"a bad currency":     with("currency", "eur"),
		"a bad period":       with("period", "weekly"),
		"yearly carry over":  budgetBody(groceries, "yearly", "10", true),
	} {
		t.Run(name, func(t *testing.T) {
			anna.t = t
			anna.refused(http.MethodPost, "/v1/budgets", body, http.StatusBadRequest, "invalid_request")
		})
	}
	anna.t = t
	anna.refused(http.MethodPost, "/v1/budgets", with("category_id", uuid.New()), http.StatusNotFound, "not_found")
	stranger.refused(http.MethodPost, "/v1/budgets", with("category_id", groceries), http.StatusNotFound, "not_found")
	ben.refused(http.MethodPost, "/v1/budgets", with("category_id", groceries), http.StatusNotFound, "not_found")

	first := anna.addBudget(budgetBody(groceries, "monthly", "10", false))
	anna.refused(http.MethodPost, "/v1/budgets", budgetBody(groceries, "monthly", "20", false), http.StatusConflict, "budget_exists")
	yearly := anna.addBudget(budgetBody(groceries, "yearly", "10", false))
	anna.refused(http.MethodPut, "/v1/budgets/"+yearly.Id.String(), map[string]any{"amount": "10", "carry_over": true}, http.StatusBadRequest, "invalid_request")
	anna.refused(http.MethodPut, "/v1/budgets/"+first.Id.String(), map[string]any{"amount": "0", "carry_over": false}, http.StatusBadRequest, "invalid_request")

	// Every member changes and deletes a budget of the household.
	common := anna.addBudget(budgetBody(anna.category(h.Id, "living").Id, "monthly", "300", false))
	var changed gen.Budget
	ben.do(http.MethodPut, "/v1/budgets/"+common.Id.String(), map[string]any{"amount": "350.5", "carry_over": true}, http.StatusOK, &changed)
	if changed.Amount != "350.5000" || !changed.CarryOver || changed.SpaceId != h.Id {
		t.Errorf("changed %+v", changed)
	}
	if got := ben.budgets("&space_id=" + h.Id.String()); len(got) != 1 || got[0].Id != common.Id {
		t.Errorf("of the household: %+v", got)
	}
	if got := anna.budgets(""); len(got) != 3 || got[0].Id != first.Id || got[1].Id != yearly.Id || got[2].Id != common.Id {
		t.Errorf("order %+v", got)
	}
	ben.do(http.MethodDelete, "/v1/budgets/"+common.Id.String(), nil, http.StatusNoContent, nil)
	anna.refused(http.MethodDelete, "/v1/budgets/"+common.Id.String(), nil, http.StatusNotFound, "not_found")

	// The service holds the limit of a space.
	service := budget.New(f.pool, f.clock.Now)
	add := func(currency string) error {
		_, err := service.Create(context.WithoutCancel(t.Context()), anna.me.Id, budget.Input{
			CategoryID: groceries, Period: budget.Monthly, Currency: currency, Amount: "1",
		})
		return err
	}
	for i := range 98 {
		if err := add("Z" + string(rune('A'+i/26)) + string(rune('A'+i%26))); err != nil {
			t.Fatal(err)
		}
	}
	if err := add("CHF"); !errors.Is(err, fault.LimitReached) {
		t.Errorf("the 101st budget: %v", err)
	}
}

func TestBudgetsEndWithTheirCategoryAndSpace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	own := anna.me.PersonalSpaceId
	groceries := anna.category(own, "living.groceries").Id
	left := func() int { return f.count(t, "SELECT count(*) FROM budgets") }

	// A main category takes the budgets of its subcategories along, also with a replacement.
	living := anna.category(own, "living").Id
	anna.addBudget(budgetBody(living, "monthly", "10", false))
	anna.addBudget(budgetBody(groceries, "monthly", "10", false))
	anna.do(http.MethodDelete, "/v1/categories/"+living.String(), nil, http.StatusNoContent, nil)
	if n := left(); n != 0 {
		t.Errorf("%d budgets after the category", n)
	}
	health := anna.category(own, "health").Id
	anna.addBudget(budgetBody(health, "monthly", "10", false))
	anna.do(http.MethodDelete, "/v1/categories/"+health.String()+"?replacement_id="+anna.category(own, "shopping").Id.String(), nil, http.StatusNoContent, nil)
	if n := left() + f.count(t, "SELECT count(*) FROM budget_limits"); n != 0 {
		t.Errorf("%d rows after the category with a replacement", n)
	}

	mine := ben.addBudget(budgetBody(ben.category(ben.me.PersonalSpaceId, "leisure").Id, "monthly", "10", false))
	common := anna.addBudget(budgetBody(anna.category(h.Id, "leisure").Id, "monthly", "10", false))
	ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	if got := ben.budgets(""); len(got) != 1 || got[0].Id != mine.Id || len(got[0].CategoryIds) != 1 {
		t.Errorf("after leaving: %+v", got)
	}
	if got := anna.budgets(""); len(got) != 1 || got[0].Id != common.Id {
		t.Errorf("of the household after a member left: %+v", got)
	}
	// The last member ends the household.
	anna.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	if n := left(); n != 1 {
		t.Errorf("%d budgets after the household ended", n)
	}
	ben.do(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	if n := left(); n != 0 {
		t.Errorf("%d budgets after the person", n)
	}
}

func TestBudgetRequestsOfAPersonDoNotAllRunAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	groceries, health := p.category(p.me.PersonalSpaceId, "living.groceries"), p.category(p.me.PersonalSpaceId, "health")
	one := "/v1/budgets/" + p.addBudget(budgetBody(groceries.Id, budget.Monthly, "100", false)).Id.String()

	// A lock on the budgets holds every request that reads or changes one.
	ctx := context.WithoutCancel(t.Context())
	lock, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Rollback(ctx) })
	if _, err := lock.Exec(ctx, "LOCK TABLE budgets IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}

	const sent = 20
	requests := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/v1/budgets", nil},
		{http.MethodPost, "/v1/budgets", budgetBody(health.Id, budget.Monthly, "100", false)},
		{http.MethodPut, one, map[string]any{"amount": "50", "carry_over": false}},
		{http.MethodDelete, one, nil},
	}
	answers := make(chan int, sent)
	for i := range sent {
		r := requests[i%len(requests)]
		go func() { answers <- p.send(r.method, r.path, r.body).Code }()
	}
	next := func() int {
		t.Helper()
		select {
		case code := <-answers:
			return code
		case <-time.After(20 * time.Second):
			t.Fatal("no answer")
			return 0
		}
	}
	// One runs and ten wait, so the others are answered while the lock is still held.
	for range sent - 11 {
		if code := next(); code != http.StatusTooManyRequests {
			t.Errorf("answered %d while one runs", code)
		}
	}
	until(t, f.waitingForLocks(t, 1))
	if n := f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'"); n != 1 {
		t.Errorf("%d requests hold a connection, want 1", n)
	}
	// The statistics share the turn, so no place is left for them either.
	if code := p.send(http.MethodGet, "/v1/statistics?view=person&month="+chosen, nil).Code; code != http.StatusTooManyRequests {
		t.Errorf("the statistics: %d", code)
	}

	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for range 11 {
		// Which of them run first is open, so a budget may be gone or there already.
		if code := next(); code == http.StatusTooManyRequests || code >= http.StatusInternalServerError {
			t.Errorf("a waiting request: %d", code)
		}
	}
}
