// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"math/big"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

// projectBody is a project without a period, with a budget in euros when amount is set.
func projectBody(space uuid.UUID, name, amount string) map[string]any {
	body := map[string]any{"space_id": space, "name": name, "starts_on": nil, "ends_on": nil, "budget": nil}
	if amount != "" {
		body["budget"] = map[string]any{"amount": amount, "currency": "EUR"}
	}
	return body
}

func (p *person) addProject(body map[string]any) gen.Project {
	p.t.Helper()
	var out gen.Project
	p.do(http.MethodPost, "/v1/projects", body, http.StatusCreated, &out)
	return out
}

func (p *person) projects(query string) []gen.Project {
	p.t.Helper()
	var out gen.ProjectList
	p.get("/v1/projects"+query, &out)
	return out.Items
}

func (p *person) project(id uuid.UUID) gen.ProjectDetail {
	p.t.Helper()
	var out gen.ProjectDetail
	p.get("/v1/projects/"+id.String(), &out)
	return out
}

func projectPath(project uuid.UUID, rest string) string {
	return "/v1/projects/" + project.String() + rest
}

func (p *person) addTo(project uuid.UUID, transaction gen.Transaction) gen.Transaction {
	p.t.Helper()
	var out gen.Transaction
	p.do(http.MethodPut, projectPath(project, "/transactions/"+transaction.Id.String()), nil, http.StatusOK, &out)
	return out
}

func (p *person) takeOut(project uuid.UUID, transaction gen.Transaction) {
	p.t.Helper()
	p.do(http.MethodDelete, projectPath(project, "/transactions/"+transaction.Id.String()), nil, http.StatusNoContent, nil)
}

func (p *person) projectTransactions(project uuid.UUID) []gen.ProjectTransaction {
	p.t.Helper()
	var out gen.ProjectTransactionList
	p.get(projectPath(project, "/transactions?limit=200"), &out)
	return out.Items
}

// selected adds or takes out several transactions.
func (p *person) selected(project uuid.UUID, action string, ids ...uuid.UUID) gen.ProjectSelectionResult {
	p.t.Helper()
	var out gen.ProjectSelectionResult
	p.do(http.MethodPost, projectPath(project, "/"+action+"-transactions"), map[string]any{"transaction_ids": ids}, http.StatusOK, &out)
	return out
}

// spentOf is what a project costs per currency.
func spentOf(p gen.Project) map[string]string {
	out := map[string]string{}
	for _, a := range p.Spent {
		out[a.Currency] = a.Amount
	}
	return out
}

// countedSum adds up what the list of a project says each transaction counts, per currency, with the
// sign of spending.
func countedSum(t *testing.T, items []gen.ProjectTransaction) map[string]string {
	t.Helper()
	sums := map[string]*big.Rat{}
	for _, i := range items {
		if i.CountedAmount == nil {
			continue
		}
		amount, ok := new(big.Rat).SetString(*i.CountedAmount)
		if !ok {
			t.Fatalf("amount %q", *i.CountedAmount)
		}
		if sums[i.Transaction.Currency] == nil {
			sums[i.Transaction.Currency] = new(big.Rat)
		}
		sums[i.Transaction.Currency].Sub(sums[i.Transaction.Currency], amount)
	}
	out := map[string]string{}
	for currency, sum := range sums {
		out[currency] = sum.FloatString(4)
	}
	return out
}

func TestProjectsAreCreatedClosedAndDeleted(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna := f.signIn(t, ada)
	mine := anna.me.PersonalSpaceId
	cash := anna.manualAccount("Cash", "cash", "1000")
	hotel := anna.book(cash.Id, ago(2), "-120", "Hotel")

	body := projectBody(mine, "  Holiday ", "500")
	body["starts_on"], body["ends_on"] = ago(10), ago(1)
	got := anna.addProject(body)
	if got.Name != "Holiday" || got.SpaceId != mine || text(got.BudgetLeft) != "500.0000" || got.ClosedAt != nil || len(got.Spent) != 0 {
		t.Errorf("%+v", got)
	}
	anna.addTo(got.Id, hotel)

	change := map[string]any{"name": "Trip", "starts_on": nil, "ends_on": nil, "budget": map[string]any{"amount": "100", "currency": "EUR"}}
	var changed gen.Project
	anna.do(http.MethodPut, projectPath(got.Id, ""), change, http.StatusOK, &changed)
	if changed.Name != "Trip" || changed.StartsOn != nil || text(changed.BudgetLeft) != "-20.0000" || changed.Transactions != 1 {
		t.Errorf("%+v", changed)
	}

	var closed, again, reopened gen.Project
	anna.do(http.MethodPost, projectPath(got.Id, "/close"), nil, http.StatusOK, &closed)
	anna.do(http.MethodPost, projectPath(got.Id, "/close"), nil, http.StatusOK, &again)
	if closed.ClosedAt == nil || again.ClosedAt == nil || !closed.ClosedAt.Equal(*again.ClosedAt) {
		t.Errorf("closed at %v, then %v", closed.ClosedAt, again.ClosedAt)
	}
	path := projectPath(got.Id, "/transactions/"+hotel.Id.String())
	anna.refused(http.MethodPut, projectPath(got.Id, ""), change, 409, "project_closed")
	anna.refused(http.MethodPut, path, nil, 409, "project_closed")
	anna.refused(http.MethodDelete, path, nil, 409, "project_closed")
	one := map[string]any{"transaction_ids": []uuid.UUID{hotel.Id}}
	anna.refused(http.MethodPost, projectPath(got.Id, "/add-transactions"), one, 409, "project_closed")
	anna.refused(http.MethodPost, projectPath(got.Id, "/remove-transactions"), one, 409, "project_closed")
	anna.do(http.MethodPost, projectPath(got.Id, "/reopen"), nil, http.StatusOK, &reopened)
	if reopened.ClosedAt != nil {
		t.Errorf("%+v", reopened)
	}
	anna.takeOut(got.Id, hotel)
	anna.refused(http.MethodDelete, path, nil, 404, "not_found")

	anna.addTo(got.Id, hotel)
	anna.do(http.MethodPost, projectPath(got.Id, "/close"), nil, http.StatusOK, nil)
	anna.do(http.MethodDelete, projectPath(got.Id, ""), nil, http.StatusNoContent, nil)
	if n := len(anna.projects("")); n != 0 {
		t.Errorf("%d projects after the delete", n)
	}
	if got := anna.transaction(hotel.Id); len(got.ProjectIds) != 0 {
		t.Errorf("the transaction keeps %v", got.ProjectIds)
	}
}

func TestProjectsRefuse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	mine := anna.me.PersonalSpaceId

	backwards := projectBody(mine, "p", "")
	backwards["starts_on"], backwards["ends_on"] = "2026-02-02", "2026-02-01"
	noDay := projectBody(mine, "p", "")
	noDay["starts_on"] = "2026-02-30"
	currency := projectBody(mine, "p", "")
	currency["budget"] = map[string]any{"amount": "1", "currency": "eur"}
	for name, body := range map[string]map[string]any{
		"no name": projectBody(mine, " ", ""), "a long name": projectBody(mine, strings.Repeat("x", 101), ""),
		"an end before the start": backwards, "no day": noDay, "a budget of nothing": projectBody(mine, "p", "0"),
		"a negative budget": projectBody(mine, "p", "-1"), "no currency": currency,
	} {
		if rec := anna.send(http.MethodPost, "/v1/projects", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	anna.refused(http.MethodPost, "/v1/projects", projectBody(ben.me.PersonalSpaceId, "p", ""), 404, "not_found")

	p := anna.addProject(projectBody(mine, "p", ""))
	for name, ids := range map[string][]uuid.UUID{"none": {}, "too many": make([]uuid.UUID, 101)} {
		rec := anna.send(http.MethodPost, projectPath(p.Id, "/add-transactions"), map[string]any{"transaction_ids": ids})
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}

	f.exec(t, `INSERT INTO projects (id, space_id, name, closed_at)
		SELECT uuidv7(), $1, 'p', now() FROM generate_series(1, 99)`, mine)
	anna.refused(http.MethodPost, "/v1/projects", projectBody(mine, "101st", ""), 409, "limit_reached")
}

func TestAProjectAddsUpWhatItHolds(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	mine := anna.me.PersonalSpaceId
	own := anna.manualAccount("Own", "current", "1000")
	joint := anna.manualAccount("Joint", "current", "1000")
	dollars := anna.newAccount("Dollars", "USD", "")
	anna.share(joint.Id, h.Id, nil)

	groceries, jointGroceries := anna.category(mine, "living.groceries"), anna.category(h.Id, "living.groceries")
	transfers := anna.category(mine, "transfers")
	food := anna.book(own.Id, ago(5), "-40", "Market", groceries.Id)
	refund := anna.book(own.Id, ago(4), "5", "Market", groceries.Id)
	// Half of 10.01 counts 5.01: halves are rounded away from zero.
	shared := anna.book(joint.Id, ago(3), "-10.01", "Market", jointGroceries.Id)
	moved := anna.book(own.Id, ago(2), "-99", "Savings", transfers.Id)
	abroad := anna.book(dollars.Id, ago(1), "-7", "Diner")

	p := anna.addProject(projectBody(mine, "Holiday", "100"))
	for _, tx := range []gen.Transaction{food, refund, shared, moved, abroad} {
		if got := anna.addTo(p.Id, tx); !slices.Equal(got.ProjectIds, []uuid.UUID{p.Id}) {
			t.Errorf("projects of the transaction %v", got.ProjectIds)
		}
	}
	// Adding it again changes nothing.
	anna.addTo(p.Id, food)

	detail := anna.project(p.Id)
	want := map[string]string{"EUR": "40.0100", "USD": "7.0000"}
	if diff := cmp.Diff(want, spentOf(detail.Project)); diff != "" {
		t.Error(diff)
	}
	if detail.Project.Transactions != 5 || text(detail.Project.BudgetLeft) != "59.9900" {
		t.Errorf("%+v", detail.Project)
	}
	listed := anna.projects("")
	if diff := cmp.Diff(want, spentOf(listed[0])); diff != "" {
		t.Error(diff)
	}
	items := anna.projectTransactions(p.Id)
	if diff := cmp.Diff(want, countedSum(t, items)); diff != "" {
		t.Error(diff)
	}
	for _, i := range items {
		if (i.CountedAmount == nil) != (i.Transaction.Id == moved.Id) {
			t.Errorf("%s counts %s", i.Transaction.CounterpartyName, text(i.CountedAmount))
		}
	}
	// Groceries of both spaces are one entry.
	eur := detail.Currencies[0]
	if eur.Currency != "EUR" || eur.Spent != "40.0100" || len(eur.Categories) != 1 || len(eur.Categories[0].CategoryIds) != 2 || eur.Categories[0].Spent != "40.0100" ||
		len(eur.Categories[0].Subcategories) != 1 || len(eur.Categories[0].Subcategories[0].CategoryIds) != 2 {
		t.Errorf("%+v", eur)
	}
	if usd := detail.Currencies[1]; len(usd.Categories) != 1 || len(usd.Categories[0].CategoryIds) != 0 {
		t.Errorf("unsorted %+v", usd)
	}

	// Pages of one show the same list.
	var page gen.ProjectTransactionList
	anna.get(projectPath(p.Id, "/transactions?limit=1"), &page)
	if len(page.Items) != 1 || page.NextCursor == nil || page.Items[0].Transaction.Id != abroad.Id {
		t.Fatalf("%+v", page)
	}
	anna.get(projectPath(p.Id, "/transactions?limit=1&cursor="+*page.NextCursor), &page)
	if len(page.Items) != 1 || page.Items[0].Transaction.Id != moved.Id {
		t.Errorf("%+v", page)
	}
}

func TestATransactionIsInOneProjectOfASpace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	mine := anna.me.PersonalSpaceId
	own := anna.manualAccount("Own", "current", "1000")
	joint := anna.manualAccount("Joint", "current", "1000")
	anna.share(joint.Id, h.Id, nil)
	private := anna.book(own.Id, ago(2), "-10", "Kiosk")
	shared := anna.book(joint.Id, ago(1), "-30", "Market")

	first := anna.addProject(projectBody(mine, "first", ""))
	second := anna.addProject(projectBody(mine, "second", ""))
	home := anna.addProject(projectBody(h.Id, "home", ""))

	anna.addTo(first.Id, shared)
	anna.addTo(home.Id, shared)
	if got := anna.addTo(second.Id, shared); !slices.Equal(got.ProjectIds, []uuid.UUID{second.Id, home.Id}) {
		t.Errorf("personal first, got %v", got.ProjectIds)
	}
	if n := anna.project(first.Id).Project.Transactions; n != 0 {
		t.Errorf("the first keeps %d", n)
	}
	anna.refused(http.MethodPut, projectPath(home.Id, "/transactions/"+private.Id.String()), nil, 400, "invalid_request")

	anna.do(http.MethodPost, projectPath(second.Id, "/close"), nil, http.StatusOK, nil)
	// Out of a closed project nothing moves, and into one nothing goes.
	anna.refused(http.MethodPut, projectPath(first.Id, "/transactions/"+shared.Id.String()), nil, 409, "project_closed")
	anna.refused(http.MethodPut, projectPath(second.Id, "/transactions/"+private.Id.String()), nil, 409, "project_closed")
}

func TestSeveralTransactionsEnterAndLeaveAProject(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	own := anna.manualAccount("Own", "current", "1000")
	joint := anna.manualAccount("Joint", "current", "1000")
	anna.share(joint.Id, h.Id, nil)
	private := anna.book(own.Id, ago(5), "-10", "Kiosk")
	there := anna.book(joint.Id, ago(4), "-1", "there")
	elsewhere := anna.book(joint.Id, ago(3), "-2", "elsewhere")
	locked := anna.book(joint.Id, ago(2), "-4", "locked")
	fresh := anna.book(joint.Id, ago(1), "-8", "fresh")
	unknown := uuid.New()

	home := anna.addProject(projectBody(h.Id, "home", ""))
	other := anna.addProject(projectBody(h.Id, "other", ""))
	done := anna.addProject(projectBody(h.Id, "done", ""))
	anna.addTo(home.Id, there)
	anna.addTo(other.Id, elsewhere)
	anna.addTo(done.Id, locked)
	anna.do(http.MethodPost, projectPath(done.Id, "/close"), nil, http.StatusOK, nil)

	got := anna.selected(home.Id, "add", private.Id, there.Id, elsewhere.Id, locked.Id, fresh.Id, fresh.Id, unknown)
	want := gen.ProjectSelectionResult{Changed: 2, Moved: 1, Skipped: []gen.ProjectSkipped{
		{Reason: "not_visible", Count: 1},
		{Reason: "not_household", Count: 1},
		{Reason: "already_in_project", Count: 1},
		{Reason: "other_project_closed", Count: 1},
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
	if got := spentOf(anna.project(home.Id).Project); got["EUR"] != "11.0000" {
		t.Errorf("spent %v", got)
	}

	// Ben never sees the private account of Anna.
	got = ben.selected(home.Id, "remove", private.Id, there.Id, elsewhere.Id, locked.Id)
	want = gen.ProjectSelectionResult{Changed: 2, Skipped: []gen.ProjectSkipped{
		{Reason: "not_visible", Count: 1}, {Reason: "not_in_project", Count: 1},
	}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
	if n := anna.project(home.Id).Project.Transactions; n != 1 {
		t.Errorf("%d transactions are left", n)
	}
}

func TestProjectsOfAHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	joint := anna.manualAccount("Joint", "current", "1000")
	anna.share(joint.Id, h.Id, nil)
	groceries := anna.category(h.Id, "living.groceries")
	shared := anna.book(joint.Id, today(), "-30", "Market", groceries.Id)
	var limit gen.Budget
	anna.do(http.MethodPost, "/v1/budgets", budgetBody(groceries.Id, "monthly", "100", false), http.StatusCreated, &limit)

	home := anna.addProject(projectBody(h.Id, "home", ""))
	annas := anna.addProject(projectBody(anna.me.PersonalSpaceId, "of anna", ""))
	bens := ben.addProject(projectBody(ben.me.PersonalSpaceId, "of ben", ""))
	ben.addTo(home.Id, shared)
	anna.addTo(annas.Id, shared)
	ben.addTo(bens.Id, shared)

	for _, c := range []struct {
		p    *person
		own  uuid.UUID
		name string
	}{{anna, annas.Id, "anna"}, {ben, bens.Id, "ben"}} {
		var ids []uuid.UUID
		for _, p := range c.p.projects("") {
			ids = append(ids, p.Id)
		}
		if diff := cmp.Diff([]uuid.UUID{c.own, home.Id}, ids); diff != "" {
			t.Errorf("%s: %s", c.name, diff)
		}
		if diff := cmp.Diff([]uuid.UUID{c.own, home.Id}, c.p.transaction(shared.Id).ProjectIds); diff != "" {
			t.Errorf("%s: %s", c.name, diff)
		}
	}
	// The household counts it in full, a person with the own share.
	if got := spentOf(ben.project(home.Id).Project); got["EUR"] != "30.0000" {
		t.Errorf("home %v", got)
	}
	if got := spentOf(anna.project(annas.Id).Project); got["EUR"] != "15.0000" {
		t.Errorf("of anna %v", got)
	}
	ben.refused(http.MethodGet, projectPath(annas.Id, ""), nil, 404, "not_found")
	// The list of one space holds its projects only, with their sums.
	for _, c := range []struct {
		space, project uuid.UUID
		spent          string
	}{{anna.me.PersonalSpaceId, annas.Id, "15.0000"}, {h.Id, home.Id, "30.0000"}} {
		got := anna.projects("?space_id=" + c.space.String())
		if len(got) != 1 || got[0].Id != c.project || spentOf(got[0])["EUR"] != c.spent {
			t.Errorf("projects of the space %s: %+v", c.space, got)
		}
	}
	// A budget of a category does not change with a project.
	if got := anna.budgets(""); len(got) != 1 || got[0].Spent != "30.0000" && got[0].Spent != "30.00" {
		t.Errorf("budget %+v", got)
	}

	// Taken back, the account leaves the projects of the household and those of other members.
	assignment := "/v1/accounts/" + joint.Id.String() + "/assignment"
	anna.do(http.MethodPut, assignment, map[string]any{"household_id": nil}, http.StatusOK, nil)
	for name, got := range map[string]gen.Project{"home": anna.project(home.Id).Project, "of ben": ben.project(bens.Id).Project} {
		if got.Transactions != 0 || len(got.Spent) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if n := len(ben.projectTransactions(home.Id)); n != 0 {
		t.Errorf("%d transactions of a private account show", n)
	}
	if diff := cmp.Diff([]uuid.UUID{annas.Id}, anna.transaction(shared.Id).ProjectIds); diff != "" {
		t.Error(diff)
	}
	if got := spentOf(anna.project(annas.Id).Project); got["EUR"] != "30.0000" {
		t.Errorf("of anna, now private %v", got)
	}
	anna.refused(http.MethodDelete, projectPath(home.Id, "/transactions/"+shared.Id.String()), nil, 404, "not_found")

	anna.share(joint.Id, h.Id, nil)
	if got := spentOf(ben.project(home.Id).Project); got["EUR"] != "30.0000" {
		t.Errorf("back %v", got)
	}
}

func TestProjectsAreExported(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	own := anna.manualAccount("Own", "current", "1000")
	joint := anna.manualAccount("Joint", "current", "1000")
	anna.share(joint.Id, h.Id, nil)
	private := anna.book(own.Id, ago(2), "-10", "Kiosk")
	shared := anna.book(joint.Id, ago(1), "-30", "Market")
	annas := anna.addProject(projectBody(anna.me.PersonalSpaceId, "Secret trip", "10"))
	home := anna.addProject(projectBody(h.Id, "home", ""))
	anna.addTo(annas.Id, private)
	anna.addTo(home.Id, shared)

	var mine, other gen.DataExport
	anna.get("/v1/exports/data", &mine)
	ben.get("/v1/exports/data", &other)
	held := func(d gen.DataExport) map[string][]uuid.UUID {
		out := map[string][]uuid.UUID{}
		for _, p := range d.Projects {
			out[p.Name] = p.TransactionIds
		}
		return out
	}
	if diff := cmp.Diff(map[string][]uuid.UUID{"Secret trip": {private.Id}, "home": {shared.Id}}, held(mine)); diff != "" {
		t.Error(diff)
	}
	// Ben manages none of the accounts.
	if diff := cmp.Diff(map[string][]uuid.UUID{"home": {}}, held(other)); diff != "" {
		t.Error(diff)
	}
}

func TestAProjectLosesDeletedTransactions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna := f.signIn(t, ada)
	cash := anna.manualAccount("Cash", "cash", "100")
	entered := anna.book(cash.Id, ago(2), "-10", "Kiosk")
	imported := anna.importFile(cash.Id.String(), upload{file: "Date,Amount\n" + ago(1) + ",-1.00\n"})
	p := anna.addProject(projectBody(anna.me.PersonalSpaceId, "p", ""))
	for _, tx := range anna.transactions("") {
		anna.addTo(p.Id, tx)
	}
	if n := anna.project(p.Id).Project.Transactions; n != 2 {
		t.Fatalf("%d transactions", n)
	}
	anna.do(http.MethodDelete, "/v1/transactions/"+entered.Id.String(), nil, http.StatusNoContent, nil)
	anna.undo(cash.Id.String(), imported)
	if n := f.count(t, "SELECT count(*) FROM project_transactions"); n != 0 {
		t.Errorf("%d links are left", n)
	}
}
