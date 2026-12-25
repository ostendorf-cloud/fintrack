// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
)

type share struct {
	User    any    `json:"user_id"`
	Percent string `json:"percent"`
}

func assign(household *uuid.UUID, shares ...share) map[string]any {
	body := map[string]any{"household_id": household}
	if len(shares) > 0 {
		body["shares"] = shares
	}
	return body
}

func TestHouseholdSharesAnAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	h := makeHousehold(t, anna, ben)
	current, savings := anna.account(bankstub.CurrentIBAN), anna.account(bankstub.SavingsIBAN)
	path := "/v1/accounts/" + current.Id.String()
	own := len(anna.transactions("&account_id=" + current.Id.String()))
	if len(ben.accounts()) != 0 || len(ben.transactions("")) != 0 {
		t.Fatal("a member sees private accounts")
	}

	var a gen.Account
	anna.do(http.MethodPut, path+"/assignment", assign(&h.Id), http.StatusOK, &a)
	if a.Space.Kind != "household" || a.MySharePercent != "50.00" || a.UnassignedPercent != "0.00" || len(a.Shares) != 2 || a.Shares[0].Email == "" || a.Shares[1].Email == "" {
		t.Fatalf("%+v", a)
	}
	seen := ben.account(bankstub.CurrentIBAN)
	if seen.Connected || seen.MySharePercent != "50.00" || len(ben.accounts()) != 1 || len(ben.transactions("")) != own {
		t.Errorf("the member sees %+v and %d entries", seen, len(ben.transactions("")))
	}
	ben.refused(http.MethodGet, "/v1/accounts/"+savings.Id.String(), nil, 404, "not_found")
	ben.refused(http.MethodPut, path+"/assignment", assign(nil), 403, "not_manager")
	ben.refused(http.MethodPatch, path, map[string]any{"name": "x"}, 403, "not_manager")
	ben.refused(http.MethodDelete, path, nil, 403, "not_manager")

	// A member changes the shares. The rest stays unassigned.
	ben.do(http.MethodPut, path+"/assignment", assign(&h.Id, share{anna.me.Id, "33.33"}, share{ben.me.Id, "33.33"}), http.StatusOK, &a)
	if a.UnassignedPercent != "33.34" || a.MySharePercent != "33.33" {
		t.Errorf("%+v", a)
	}
	ben.refused(http.MethodPut, path+"/assignment", assign(&h.Id, share{anna.me.Id, "60"}, share{ben.me.Id, "40.01"}), 422, "shares_exceed")
	ben.refused(http.MethodPut, path+"/assignment", assign(&h.Id, share{uuid.New(), "1"}), 422, "invalid_request")

	// Two changes at once never add up to more than 100 percent.
	var wg sync.WaitGroup
	for _, shares := range []share{{anna.me.Id, "90"}, {ben.me.Id, "90"}} {
		wg.Go(func() { anna.send(http.MethodPut, path+"/assignment", assign(&h.Id, shares)) })
	}
	wg.Wait()
	if n := f.count(t, "SELECT COALESCE(sum(percent), 0)::int FROM account_shares WHERE account_id = $1", current.Id); n != 90 {
		t.Errorf("shares add up to %d", n)
	}

	// Taking it back removes the shares and the others no longer see it.
	anna.do(http.MethodPut, path+"/assignment", assign(nil), http.StatusOK, &a)
	if a.Space.Kind != "personal" || a.MySharePercent != "100.00" || len(a.Shares) != 0 || len(ben.accounts()) != 0 || len(ben.transactions("")) != 0 {
		t.Errorf("%+v", a)
	}
	if len(anna.transactions("&account_id="+current.Id.String())) != own {
		t.Error("the move lost entries")
	}
}

func TestMoneyIsExact(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	h := makeHousehold(t, anna, ben)
	current := anna.account(bankstub.CurrentIBAN)
	path := "/v1/accounts/" + current.Id.String() + "/assignment"
	for _, tc := range []struct{ balance, percent, want string }{
		{"100.0000", "33.33", "33.33"},
		{"-100.0100", "50", "-50.01"}, // half away from zero
		{"0.0300", "50", "0.02"},
		{"999999999999.9900", "33.33", "333300000000.00"},
	} {
		f.exec(t, "UPDATE balances SET amount = $1::text::numeric WHERE account_id = $2", tc.balance, current.Id)
		var a gen.Account
		anna.do(http.MethodPut, path, assign(&h.Id, share{anna.me.Id, tc.percent}), http.StatusOK, &a)
		if a.MyBalance == nil || *a.MyBalance != tc.want || a.Balance.Amount != tc.balance {
			t.Errorf("%s of %s%%: %v, balance %v", tc.balance, tc.percent, a.MyBalance, a.Balance)
		}
	}
}

func TestLeaveAndDelete(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	ben.connect()
	h := makeHousehold(t, anna, ben)
	mine := anna.account(bankstub.CurrentIBAN)
	anna.do(http.MethodPut, "/v1/accounts/"+mine.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	// Both connected the same bank account.
	same := ""
	for _, a := range ben.accounts() {
		if a.Space.Kind == "personal" && *a.Iban == bankstub.CurrentIBAN {
			same = a.Id.String()
		}
	}
	ben.refused(http.MethodPut, "/v1/accounts/"+same+"/assignment", assign(&h.Id), 409, "account_already_in_household")
	theirs := ben.account(bankstub.SavingsIBAN)
	ben.do(http.MethodPut, "/v1/accounts/"+theirs.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	if len(anna.accounts()) != 3 {
		t.Fatalf("%d accounts", len(anna.accounts()))
	}

	ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	if len(anna.accounts()) != 2 || len(ben.accounts()) != 2 {
		t.Errorf("after leaving: %d and %d accounts", len(anna.accounts()), len(ben.accounts()))
	}
	ben.refused(http.MethodGet, "/v1/households/"+h.Id.String(), nil, 404, "not_found")
	if n := f.count(t, "SELECT count(*) FROM account_shares WHERE user_id = $1", ben.me.Id); n != 0 {
		t.Errorf("%d shares of the member who left", n)
	}

	// The last member ends the household, and the deletion removes every row of the person.
	anna.do(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	if f.bank.EndedSessions() != 1 {
		t.Errorf("ended sessions: %d", f.bank.EndedSessions())
	}
	if rec := anna.send(http.MethodGet, "/v1/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("the session stays: %d", rec.Code)
	}
	for _, table := range []string{"users", "spaces", "space_members", "accounts", "bank_connections", "bank_applications"} {
		want := map[string]int{"users": 1, "spaces": 1, "space_members": 1, "accounts": 2, "bank_connections": 1, "bank_applications": 1}[table]
		if got := f.count(t, "SELECT count(*) FROM "+table); got != want {
			t.Errorf("%s: %d rows, want %d", table, got, want)
		}
	}
}

func TestDeleteWithAnAccountInTheHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	h := makeHousehold(t, anna, ben)
	mine := anna.account(bankstub.CurrentIBAN)
	anna.do(http.MethodPut, "/v1/accounts/"+mine.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/invitations", map[string]any{"email": eve}, http.StatusCreated, nil)
	anna.do(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	if len(ben.accounts()) != 0 || f.count(t, "SELECT count(*) FROM transactions") != 0 {
		t.Error("rows of the deleted person stay")
	}
	var left gen.Household
	ben.get("/v1/households/"+h.Id.String(), &left)
	if len(left.Members) != 1 {
		t.Errorf("%d members", len(left.Members))
	}
}

func TestInvitations(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben, other := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	var h gen.Household
	anna.do(http.MethodPost, "/v1/households", map[string]any{"name": "Home"}, http.StatusCreated, &h)
	anna.refused(http.MethodPost, "/v1/households", map[string]any{"name": "Two"}, 409, "household_exists")
	path := "/v1/households/" + h.Id.String() + "/invitations"

	// The answer does not tell whether an address may sign in.
	var known, unknown gen.Invitation
	anna.do(http.MethodPost, path, map[string]any{"email": " Grace@Example.com "}, http.StatusCreated, &known)
	anna.do(http.MethodPost, path, map[string]any{"email": "nobody@example.org"}, http.StatusCreated, &unknown)
	if known.State != unknown.State || known.Email != grace {
		t.Errorf("%+v and %+v", known, unknown)
	}

	// Only the invited address answers it.
	var received gen.ReceivedInvitationList
	other.get("/v1/invitations", &received)
	if len(received.Items) != 0 {
		t.Fatal("another address sees the invitation")
	}
	accept := "/v1/invitations/" + known.Id.String() + "/accept"
	other.refused(http.MethodPost, accept, nil, 404, "not_found")
	other.refused(http.MethodPost, "/v1/invitations/"+known.Id.String()+"/decline", nil, 404, "not_found")

	f.exec(t, "UPDATE household_invitations SET expires_at = now() - interval '1 second' WHERE id = $1", known.Id)
	ben.refused(http.MethodPost, accept, nil, 404, "not_found")
	ben.get("/v1/invitations", &received)
	if len(received.Items) != 0 {
		t.Error("an expired invitation is shown")
	}

	anna.do(http.MethodDelete, path+"/"+unknown.Id.String(), nil, http.StatusNoContent, nil)
	anna.do(http.MethodPost, path, map[string]any{"email": eve}, http.StatusCreated, &known)
	other.do(http.MethodPost, "/v1/invitations/"+known.Id.String()+"/decline", nil, http.StatusNoContent, nil)
	var list gen.InvitationList
	anna.get(path, &list)
	states := map[gen.InvitationState]int{}
	for _, i := range list.Items {
		states[i.State]++
	}
	if states["declined"] != 1 || states["withdrawn"] != 1 || states["expired"] != 1 {
		t.Errorf("%v", states)
	}
	other.refused(http.MethodGet, path, nil, 404, "not_found")
}
