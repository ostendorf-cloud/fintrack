// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

// goalBody is a goal by hand, or of an account when account is not nil.
func goalBody(space uuid.UUID, name, amount string, account *uuid.UUID, saved string) map[string]any {
	body := map[string]any{
		"space_id": space, "name": name, "amount": amount, "currency": "EUR", "due_on": nil, "account_id": account, "saved": nil,
	}
	if saved != "" {
		body["saved"] = saved
	}
	return body
}

func (p *person) addGoal(body map[string]any) gen.Goal {
	p.t.Helper()
	var out gen.Goal
	p.do(http.MethodPost, "/v1/goals", body, http.StatusCreated, &out)
	return out
}

func (p *person) goals(query string) []gen.Goal {
	p.t.Helper()
	var out gen.GoalList
	p.get("/v1/goals"+query, &out)
	return out.Items
}

// goalFigures is what a test compares of a goal.
type goalFigures struct {
	State, Saved, Missing string
	Linked                bool
}

func figuresOfGoal(g gen.Goal) goalFigures {
	return goalFigures{State: string(g.State), Saved: text(g.Saved), Missing: text(g.Missing), Linked: g.AccountId != nil}
}

func TestGoalsOfAPersonAndAHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	mine := anna.me.PersonalSpaceId
	own := anna.manualAccount("Own savings", "savings", "300")
	joint := anna.manualAccount("Joint savings", "savings", "1000.01")
	anna.share(joint.Id, h.Id, nil)

	byHand := goalBody(mine, "  Holiday ", "1500", nil, "600")
	byHand["due_on"] = ago(-400)
	got := anna.addGoal(byHand)
	if got.Name != "Holiday" || got.PerMonth == nil {
		t.Errorf("%+v", got)
	}
	want := goalFigures{"open", "600.0000", "900.0000", false}
	if diff := cmp.Diff(want, figuresOfGoal(got)); diff != "" {
		t.Error(diff)
	}
	// A personal goal counts an own account in full and a household account with the own share.
	ownGoal := anna.addGoal(goalBody(mine, "Car", "200", &own.Id, ""))
	if diff := cmp.Diff(goalFigures{"reached", "300.0000", "0.0000", true}, figuresOfGoal(ownGoal)); diff != "" {
		t.Error(diff)
	}
	shared := anna.addGoal(goalBody(mine, "Bike", "1000", &joint.Id, ""))
	if diff := cmp.Diff(goalFigures{"open", "500.0100", "499.9900", true}, figuresOfGoal(shared)); diff != "" {
		t.Error(diff)
	}
	// The household counts it in full, also beside the goal of a person with the same account.
	home := ben.addGoal(goalBody(h.Id, "Roof", "2000", &joint.Id, ""))
	if diff := cmp.Diff(goalFigures{"open", "1000.0100", "999.9900", true}, figuresOfGoal(home)); diff != "" {
		t.Error(diff)
	}

	if n := len(anna.goals("")); n != 4 {
		t.Errorf("%d goals of anna", n)
	}
	if got := ben.goals(""); len(got) != 1 || got[0].Id != home.Id {
		t.Errorf("goals of ben %+v", got)
	}
	if got := anna.goals("?space_id=" + h.Id.String()); len(got) != 1 || got[0].Id != home.Id {
		t.Errorf("goals of the household %+v", got)
	}

	// Every member changes a goal of the household, which replaces all values.
	change := map[string]any{"name": "New roof", "amount": "900", "due_on": nil, "account_id": nil, "saved": "1"}
	var changed gen.Goal
	anna.do(http.MethodPut, "/v1/goals/"+home.Id.String(), change, http.StatusOK, &changed)
	if changed.Name != "New roof" || changed.SpaceId != h.Id || changed.Currency != "EUR" || changed.AccountId != nil {
		t.Errorf("%+v", changed)
	}
	anna.do(http.MethodDelete, "/v1/goals/"+home.Id.String(), nil, http.StatusNoContent, nil)
	if got := ben.goals(""); len(got) != 0 {
		t.Errorf("after the delete %+v", got)
	}
}

func TestGoalsRefuse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	mine := anna.me.PersonalSpaceId
	own := anna.manualAccount("Own", "savings", "1")
	loan := anna.manualAccount("Loan", "loan", "1")
	dollars := anna.newAccount("Dollars", "USD", "")
	hidden := ben.manualAccount("Hidden", "savings", "1")

	both := goalBody(mine, "g", "1", &own.Id, "1")
	for name, body := range map[string]map[string]any{
		"both": both, "neither": goalBody(mine, "g", "1", nil, ""),
		"a loan": goalBody(mine, "g", "1", &loan.Id, ""), "another currency": goalBody(mine, "g", "1", &dollars.Id, ""),
		"a private account for the household": goalBody(h.Id, "g", "1", &own.Id, ""),
		"no name":                             goalBody(mine, " ", "1", nil, "0"), "no amount": goalBody(mine, "g", "0", nil, "0"),
		"a negative saved amount": goalBody(mine, "g", "1", nil, "-1"),
	} {
		if rec := anna.send(http.MethodPost, "/v1/goals", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	day := goalBody(mine, "g", "1", nil, "0")
	day["due_on"] = "2026-02-30"
	anna.refused(http.MethodPost, "/v1/goals", day, 400, "invalid_request")
	anna.refused(http.MethodPost, "/v1/goals", goalBody(mine, "g", "1", &hidden.Id, ""), 404, "not_found")
	anna.refused(http.MethodPost, "/v1/goals", goalBody(ben.me.PersonalSpaceId, "g", "1", nil, "0"), 404, "not_found")

	anna.addGoal(goalBody(mine, "first", "1", &own.Id, ""))
	anna.refused(http.MethodPost, "/v1/goals", goalBody(mine, "second", "1", &own.Id, ""), 409, "goal_account_used")
	other := anna.addGoal(goalBody(mine, "other", "1", nil, "0"))
	change := map[string]any{"name": "other", "amount": "1", "due_on": nil, "account_id": own.Id, "saved": nil}
	anna.refused(http.MethodPut, "/v1/goals/"+other.Id.String(), change, 409, "goal_account_used")

	f.exec(t, `INSERT INTO goals (id, space_id, name, amount, currency, saved_amount)
		SELECT uuidv7(), $1, 'g', 1, 'EUR', 0 FROM generate_series(1, 98)`, mine)
	anna.refused(http.MethodPost, "/v1/goals", goalBody(mine, "101st", "1", nil, "0"), 409, "limit_reached")
}

func TestGoalWhoseAccountIsGone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	account := anna.manualAccount("Secret savings", "savings", "4321")
	anna.share(account.Id, h.Id, nil)
	anna.addGoal(goalBody(h.Id, "Roof", "9000", &account.Id, ""))
	mine := anna.addGoal(goalBody(anna.me.PersonalSpaceId, "Car", "9000", &account.Id, ""))

	// Taken back, the household goal may not count it any more.
	assignment := "/v1/accounts/" + account.Id.String() + "/assignment"
	anna.do(http.MethodPut, assignment, map[string]any{"household_id": nil}, http.StatusOK, nil)
	body := ben.send(http.MethodGet, "/v1/goals", nil).Body.String()
	var seen gen.GoalList
	if err := json.Unmarshal([]byte(body), &seen); err != nil {
		t.Fatal(err)
	}
	if len(seen.Items) != 1 {
		t.Fatalf("%s", body)
	}
	if diff := cmp.Diff(goalFigures{State: "unlinked", Saved: "null", Missing: "null"}, figuresOfGoal(seen.Items[0])); diff != "" {
		t.Error(diff)
	}
	export := ben.send(http.MethodGet, "/v1/exports/data", nil).Body.String()
	for _, secret := range []string{account.Id.String(), "Secret savings", "4321"} {
		if strings.Contains(body, secret) || strings.Contains(export, secret) {
			t.Errorf("another member learns %q", secret)
		}
	}
	// The own goal counts it in full now, and the household goal again when it comes back.
	for _, g := range anna.goals("") {
		if g.Id == mine.Id && text(g.Saved) != "4321.0000" {
			t.Errorf("own goal %+v", g)
		}
	}
	anna.share(account.Id, h.Id, nil)
	if got := ben.goals(""); got[0].State != "open" || text(got[0].Saved) != "4321.0000" {
		t.Errorf("back %+v", got)
	}

	anna.do(http.MethodDelete, "/v1/accounts/"+account.Id.String(), nil, http.StatusNoContent, nil)
	for _, g := range anna.goals("") {
		if diff := cmp.Diff(goalFigures{State: "unlinked", Saved: "null", Missing: "null"}, figuresOfGoal(g)); diff != "" {
			t.Error(diff)
		}
	}
}
