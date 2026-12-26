// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
)

type route struct{ method, path string }

// routes reads every operation of the contract.
func routes(t *testing.T) []route {
	t.Helper()
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var out []route
	for path, operations := range doc.Paths {
		for method := range operations {
			out = append(out, route{strings.ToUpper(method), path})
		}
	}
	slices.SortFunc(out, func(a, b route) int { return strings.Compare(a.path+a.method, b.path+b.method) })
	return out
}

func TestEveryProtectedRouteNeedsASessionAndTheOrigin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	public := []string{"/v1/auth/login", "/v1/auth/callback", "/v1/bank-callback"}
	id := "01970000-0000-7000-8000-000000000001"
	for _, r := range routes(t) {
		if slices.Contains(public, r.path) {
			continue
		}
		path := strings.NewReplacer("{id}", id, "{invitation_id}", id, "{import_id}", id, "{transaction_id}", id).Replace(r.path)
		switch path {
		case "/v1/banks":
			path += "?country=DE"
		case "/v1/statistics":
			path += "?view=person&month=2026-01"
		case "/v1/net-worth":
			path += "?view=person&month=2026-01"
		case "/v1/forecast":
			path += "?view=person"
		case "/v1/statistics/transactions":
			path += "?view=person&currency=EUR&figure=spending&from=2026-01&to=2026-01"
		}
		if rec := f.send(t, call{method: r.method, path: path, origin: appURL}); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session = %d", r.method, path, rec.Code)
		}
		if r.method == http.MethodGet {
			continue
		}
		for _, origin := range []string{"https://evil.example.com", ""} {
			if rec := f.send(t, call{method: r.method, path: path, cookie: p.cookies, origin: origin}); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s with the origin %q = %d", r.method, path, origin, rec.Code)
			}
		}
	}
}

// TestRoutesOfAnotherPerson calls every route with an id as a stranger and as a member of the
// household, for objects the owner does not share.
func TestRoutesOfAnotherPerson(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, member, stranger := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	c := anna.connect()
	h := makeHousehold(t, anna, member)
	private := anna.account(bankstub.CurrentIBAN)
	var applications gen.BankApplicationList
	anna.get("/v1/bank-applications", &applications)
	var invitation gen.Invitation
	anna.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/invitations", map[string]any{"email": "x@example.org"}, http.StatusCreated, &invitation)
	transaction := anna.transactions("&account_id=" + private.Id.String())[0].Id.String()
	category := anna.addCategory(map[string]any{"space_id": anna.me.PersonalSpaceId, "kind": "spending", "name": "Private"}).Id
	rule := anna.addRule(category, 1, map[string]any{"purpose": "x"}).Id
	member.addApplication()
	stranger.addApplication()
	file := upload{file: "Date,Amount\n2026-01-15,-1.00\n"}
	imported := anna.importFile(private.Id.String(), file)
	var manual gen.Transaction
	cash := anna.manualAccount("Cash", "cash", "1")
	anna.do(http.MethodPost, "/v1/transactions", entry(cash.Id, "-1", "x"), http.StatusCreated, &manual)
	push, _ := f.withPush(t)
	var device gen.PushSubscription
	anna.do(http.MethodPost, "/v1/push/subscriptions", subscription(push, "/a"), http.StatusCreated, &device)

	terms := contractBody(private.Id, "Private", "1", "monthly", today())
	var owned gen.Contract
	anna.do(http.MethodPost, "/v1/contracts", terms, http.StatusCreated, &owned)
	// A suggestion and a rejection of the private account.
	for _, days := range []int{62, 31, 0} {
		anna.pay(cash.Id, "-7", "Club", ago(days))
		anna.pay(cash.Id, "-9", "Paper", ago(days))
	}
	suggested := anna.suggestions()
	anna.do(http.MethodPost, "/v1/contract-suggestions/"+suggested[0].Id.String()+"/reject", nil, http.StatusNoContent, nil)

	var limit gen.Budget
	anna.do(http.MethodPost, "/v1/budgets", budgetBody(category, "monthly", "10", false), http.StatusCreated, &limit)

	saving := anna.addGoal(goalBody(anna.me.PersonalSpaceId, "Private", "1", nil, "0"))

	trip := anna.addProject(projectBody(anna.me.PersonalSpaceId, "Private", ""))

	f.withModel(t)
	anna.switchAI(anna.me.PersonalSpaceId, true)
	asked, _ := anna.ask("Private")

	ids := map[string]string{
		"/v1/conversations/": asked.String(),
		"/v1/budgets/":       limit.Id.String(),
		"/v1/goals/":         saving.Id.String(),
		"/v1/projects/":      trip.Id.String(),
		"/v1/contracts/":     owned.Id.String(), "/v1/contract-suggestions/": suggested[1].Id.String(),
		"/v1/contract-rejections/": anna.rejections()[0].Id.String(),
		"/v1/accounts/":            private.Id.String(), "/v1/transactions/": transaction, "/v1/bank-connections/": c.Id.String(),
		"/v1/bank-applications/": applications.Items[0].Id.String(), "/v1/households/": h.Id.String(), "/v1/invitations/": invitation.Id.String(),
		"/v1/push/subscriptions/": device.Id.String(),
		"/v1/categories/":         category.String(), "/v1/category-rules/": rule.String(),
		"/v1/spaces/": anna.me.PersonalSpaceId.String(),
	}
	bodies := map[string]any{
		"PATCH /v1/accounts/{id}": map[string]any{"name": "x"}, "PUT /v1/accounts/{id}/assignment": map[string]any{"household_id": nil},
		"POST /v1/bank-connections/{id}/authorize": map[string]any{"locale": "en-US"}, "PATCH /v1/households/{id}": map[string]any{"name": "x"},
		"POST /v1/households/{id}/invitations":       map[string]any{"email": "y@example.org"},
		"PUT /v1/accounts/{id}/balance":              map[string]any{"amount": "1", "date": today()},
		"PUT /v1/transactions/{id}":                  change("-2", "x"),
		"DELETE /v1/transactions/{id}":               nil,
		"POST /v1/accounts/{id}/import-preview":      file,
		"POST /v1/accounts/{id}/imports":             upload{file: file.file, fields: map[string]string{"digest": "x"}},
		"PATCH /v1/categories/{id}":                  map[string]any{"name": "x"},
		"PUT /v1/category-rules/{id}":                ruleBody(category, 1, map[string]any{"purpose": "y"}),
		"PUT /v1/transactions/{id}/category":         map[string]any{"category_id": nil},
		"PUT /v1/contracts/{id}":                     terms,
		"PUT /v1/budgets/{id}":                       map[string]any{"amount": "1", "carry_over": false},
		"PUT /v1/goals/{id}":                         map[string]any{"name": "x", "amount": "1", "due_on": nil, "account_id": nil, "saved": "0"},
		"PUT /v1/projects/{id}":                      map[string]any{"name": "x", "starts_on": nil, "ends_on": nil, "budget": nil},
		"POST /v1/projects/{id}/add-transactions":    map[string]any{"transaction_ids": []string{transaction}},
		"POST /v1/projects/{id}/remove-transactions": map[string]any{"transaction_ids": []string{transaction}},
		"PUT /v1/spaces/{id}/ai":                     map[string]any{"enabled": false},
		"POST /v1/conversations/{id}/questions":      map[string]any{"question": "x"},
	}
	called := 0
	for _, r := range routes(t) {
		if !strings.Contains(r.path, "{id}") {
			continue
		}
		prefix, _, _ := strings.Cut(r.path, "{id}")
		id, ok := ids[prefix]
		if !ok {
			t.Fatalf("no object for %s", r.path)
		}
		path := strings.NewReplacer("{id}", id, "{invitation_id}", invitation.Id.String(), "{import_id}", imported.String(), "{transaction_id}", transaction).Replace(r.path)
		callers := []*person{stranger}
		// The household is shared with the member.
		if prefix != "/v1/households/" {
			callers = append(callers, member)
		}
		for _, p := range callers {
			called++
			if rec := p.send(r.method, path, bodies[r.method+" "+r.path]); rec.Code != http.StatusNotFound {
				t.Errorf("%s %s as %s = %d: %s", r.method, r.path, p.me.Name, rec.Code, rec.Body)
			}
		}
	}
	for _, p := range []*person{stranger, member} {
		p.refused(http.MethodPut, "/v1/transactions/"+manual.Id.String(), change("-2", "x"), http.StatusNotFound, "not_found")
		p.refused(http.MethodDelete, "/v1/transactions/"+manual.Id.String(), nil, http.StatusNotFound, "not_found")
		p.refused(http.MethodPost, "/v1/transactions", entry(cash.Id, "-1", "x"), http.StatusNotFound, "not_found")
	}
	if called < 30 {
		t.Errorf("only %d calls", called)
	}
	if len(member.transactions("&account_id="+private.Id.String())) != 0 {
		t.Error("the filter shows a private account")
	}
}

func TestAnAddressTakenOffTheListIsOutAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	f.handler = f.build(connection.New(connection.Options{Pool: f.pool}), grace)
	if rec := p.send(http.MethodGet, "/v1/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("= %d", rec.Code)
	}
}

func TestTransactionsAreFilteredAndPaged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	all := p.transactions("")
	var got []gen.Transaction
	cursor := ""
	for {
		var page gen.TransactionList
		p.get("/v1/transactions?limit=3"+cursor, &page)
		got = append(got, page.Items...)
		if page.NextCursor == nil {
			break
		}
		cursor = "&cursor=" + *page.NextCursor
	}
	if len(got) != len(all) {
		t.Fatalf("%d paged, %d in all", len(got), len(all))
	}
	for i := range all {
		if got[i].Id != all[i].Id || (i > 0 && all[i].BookingDate > all[i-1].BookingDate) {
			t.Fatalf("the order differs at %d", i)
		}
	}
	day := all[len(all)/2].BookingDate
	for _, x := range p.transactions("&from=" + day + "&to=" + day) {
		if x.BookingDate != day {
			t.Errorf("booked %s", x.BookingDate)
		}
	}
	if found := p.transactions("&q=rent"); len(found) == 0 || len(found) == len(all) {
		t.Errorf("%d found", len(found))
	}
	if found := p.transactions("&q=%25"); len(found) != 0 {
		t.Errorf("a percent sign is a wildcard: %d", len(found))
	}
	p.refused(http.MethodGet, "/v1/transactions?cursor=nonsense", nil, 400, "invalid_request")
	p.refused(http.MethodGet, "/v1/transactions?limit=1000", nil, 400, "invalid_request")
}
