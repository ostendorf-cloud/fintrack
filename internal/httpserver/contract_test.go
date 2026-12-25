// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/api/gen"
)

// pay enters a payment by hand.
func (p *person) pay(account uuid.UUID, amount, name, day string) gen.Transaction {
	p.t.Helper()
	var out gen.Transaction
	p.do(http.MethodPost, "/v1/transactions", map[string]any{
		"account_id": account, "booking_date": day, "amount": amount, "counterparty_name": name, "purpose": "",
	}, http.StatusCreated, &out)
	return out
}

// monthly enters three payments a month apart, the latest today.
func (p *person) monthly(account uuid.UUID, amount, name string) {
	p.t.Helper()
	for _, days := range []int{62, 31, 0} {
		p.pay(account, amount, name, ago(days))
	}
}

func contractBody(account uuid.UUID, name, amount, interval, due string) map[string]any {
	return map[string]any{
		"account_id": account, "name": name, "amount": amount, "currency": "EUR", "interval": interval, "next_due_on": due,
		"notice_count": nil, "notice_unit": nil, "ends_on": nil, "renewal_months": nil, "price_note": "", "saving": false,
		"counterparty_name": "", "counterparty_iban": "",
	}
}

// confirm makes a contract of a suggestion, with the values it has.
func (p *person) confirm(s gen.ContractSuggestion) gen.Contract {
	p.t.Helper()
	body := contractBody(s.AccountId, s.Name, s.Amount, string(s.Interval), s.NextDueOn)
	body["counterparty_name"], body["counterparty_iban"] = s.CounterpartyName, s.CounterpartyIban
	var out gen.Contract
	p.do(http.MethodPost, "/v1/contracts", body, http.StatusCreated, &out)
	return out
}

func (p *person) contracts(query string) []gen.Contract {
	p.t.Helper()
	var list gen.ContractList
	p.get("/v1/contracts?limit=200"+query, &list)
	return list.Items
}

func (p *person) suggestions() []gen.ContractSuggestion {
	p.t.Helper()
	var list gen.ContractSuggestionList
	p.get("/v1/contract-suggestions?limit=200", &list)
	return list.Items
}

func (p *person) rejections() []gen.ContractRejection {
	p.t.Helper()
	var list gen.ContractRejectionList
	p.get("/v1/contract-rejections?limit=200", &list)
	return list.Items
}

func (p *person) summary(scope string) gen.ContractSummary {
	p.t.Helper()
	var out gen.ContractSummary
	p.get("/v1/contract-summary?scope="+scope, &out)
	return out
}

func names(suggestions []gen.ContractSuggestion) []string {
	out := []string{}
	for _, s := range suggestions {
		out = append(out, s.Name)
	}
	slices.Sort(out)
	return out
}

func TestContractsFromSuggestions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	p.pay(cash.Id, "-12.99", "Streaming", ago(93))
	p.pay(cash.Id, "-12.99", "Streaming", ago(62))
	if got := p.suggestions(); len(got) != 0 {
		t.Fatalf("two payments give %+v", got)
	}
	latest := p.pay(cash.Id, "-12.99", "Streaming", ago(31))
	found := p.suggestions()
	if len(found) != 1 || found[0].Id != latest.Id || found[0].Charges != 3 || found[0].Interval != "monthly" ||
		found[0].Amount != "12.9900" || found[0].Unconfirmed || found[0].Name != "Streaming" {
		t.Fatalf("%+v", found)
	}
	if got := p.summary("person"); len(got.Totals) != 0 || len(got.Expected) != 0 {
		t.Errorf("a suggestion counts: %+v", got)
	}

	c := p.confirm(found[0])
	if c.LastChargeOn == nil || *c.LastChargeOn != ago(31) || c.MyAmount != "12.99" || c.Ended {
		t.Errorf("%+v", c)
	}
	if len(p.suggestions()) != 0 {
		t.Error("the contract is still suggested")
	}
	got := p.summary("person")
	if len(got.Totals) != 1 || got.Totals[0].FixedPerMonth != "12.99" || got.Totals[0].FixedPerYear != "155.88" {
		t.Errorf("%+v", got)
	}
	p.refused(http.MethodGet, "/v1/contract-summary?scope=household", nil, 404, "not_found")

	p.pay(cash.Id, "-13.99", "streaming", today())
	after := p.contracts("")[0]
	if after.Amount != "13.9900" || after.LastChargeOn == nil || *after.LastChargeOn != today() || after.NextDueOn <= c.NextDueOn {
		t.Errorf("after the next charge: %+v", after)
	}
	if sums := p.summary("person"); sums.Totals[0].FixedPerYear != "167.88" {
		t.Errorf("%+v", sums)
	}

	// The values just read change nothing.
	body := contractBody(after.AccountId, after.Name, after.Amount, string(after.Interval), after.NextDueOn)
	body["counterparty_name"] = after.CounterpartyName
	var changed gen.Contract
	p.do(http.MethodPut, "/v1/contracts/"+after.Id.String(), body, http.StatusOK, &changed)
	if changed.Amount != after.Amount || changed.NextDueOn != after.NextDueOn || *changed.LastChargeOn != *after.LastChargeOn {
		t.Errorf("got %+v, want %+v", changed, after)
	}
	p.do(http.MethodDelete, "/v1/contracts/"+after.Id.String(), nil, http.StatusNoContent, nil)
	if len(p.contracts("")) != 0 || len(p.suggestions()) != 1 {
		t.Error("a deleted contract is not suggested again")
	}
}

func TestARejectedSuggestionCanBeBroughtBack(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	p.monthly(cash.Id, "-10", "Club")
	p.pay(cash.Id, "-99", "Insurer", ago(365))
	p.pay(cash.Id, "-99", "Insurer", ago(0))
	found := p.suggestions()
	if !slices.Equal(names(found), []string{"Club", "Insurer"}) {
		t.Fatalf("%+v", found)
	}
	for _, s := range found {
		if s.Unconfirmed != (s.Name == "Insurer") {
			t.Errorf("%+v", s)
		}
		p.do(http.MethodPost, "/v1/contract-suggestions/"+s.Id.String()+"/reject", nil, http.StatusNoContent, nil)
		p.refused(http.MethodPost, "/v1/contract-suggestions/"+s.Id.String()+"/reject", nil, 404, "not_found")
	}
	if len(p.suggestions()) != 0 {
		t.Fatal("a rejected suggestion is offered")
	}
	rejected := p.rejections()
	if len(rejected) != 2 {
		t.Fatalf("%+v", rejected)
	}
	p.do(http.MethodDelete, "/v1/contract-rejections/"+rejected[0].Id.String(), nil, http.StatusNoContent, nil)
	if len(p.suggestions()) != 1 || len(p.rejections()) != 1 {
		t.Error("the suggestion did not come back")
	}
	p.refused(http.MethodDelete, "/v1/contract-rejections/"+rejected[0].Id.String(), nil, 404, "not_found")
}

func TestTransfersContributionsAndIncomeAreNeverSuggested(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	cash, box := anna.manualAccount("Cash", "cash", "1000"), anna.manualAccount("Box", "cash", "0")
	anna.do(http.MethodPut, "/v1/accounts/"+box.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	anna.monthly(cash.Id, "1000", "Employer")
	for account, category := range map[uuid.UUID]uuid.UUID{
		cash.Id: anna.category(anna.me.PersonalSpaceId, "transfers").Id,
		box.Id:  anna.category(h.Id, "contributions").Id,
	} {
		for _, days := range []int{62, 31, 0} {
			id := anna.pay(account, "-50", "Standing order", ago(days)).Id
			anna.do(http.MethodPut, "/v1/transactions/"+id.String()+"/category", map[string]any{"category_id": category}, http.StatusOK, nil)
		}
	}
	if got := anna.suggestions(); len(got) != 0 {
		t.Errorf("suggested: %+v", got)
	}
	for _, days := range []int{62, 31, 0} {
		id := anna.pay(cash.Id, "-25", "Fund", ago(days)).Id
		anna.do(http.MethodPut, "/v1/transactions/"+id.String()+"/category",
			map[string]any{"category_id": anna.category(anna.me.PersonalSpaceId, "savings").Id}, http.StatusOK, nil)
	}
	if got := anna.suggestions(); len(got) != 1 || !got[0].Saving {
		t.Errorf("a saving: %+v", got)
	}
}

func TestContractsOfAHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	shared, private := anna.manualAccount("Box", "cash", "100"), anna.manualAccount("Cash", "cash", "100")
	anna.monthly(shared.Id, "-12.99", "Streaming")
	anna.monthly(shared.Id, "-5", "Paper")
	anna.monthly(private.Id, "-30", "Gym")
	for _, s := range anna.suggestions() {
		switch s.Name {
		case "Streaming", "Gym":
			anna.confirm(s)
		case "Paper":
			anna.do(http.MethodPost, "/v1/contract-suggestions/"+s.Id.String()+"/reject", nil, http.StatusNoContent, nil)
		}
	}
	anna.monthly(private.Id, "-4", "Secret")

	// The account takes its contracts and rejections into the household.
	anna.do(http.MethodPut, "/v1/accounts/"+shared.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	seen := ben.contracts("")
	if len(seen) != 1 || seen[0].SpaceId != h.Id || seen[0].MyAmount != "6.50" || len(ben.rejections()) != 1 {
		t.Fatalf("ben sees %+v and %+v", seen, ben.rejections())
	}
	if len(ben.suggestions()) != 0 {
		t.Error("ben sees a private suggestion")
	}
	if len(anna.contracts("&space_id="+h.Id.String())) != 1 || len(anna.contracts("")) != 2 {
		t.Error("the filter by space")
	}
	for p, want := range map[*person]string{anna: "437.94", ben: "77.94"} {
		if got := p.summary("person"); got.Totals[0].FixedPerYear != want {
			t.Errorf("%s: %+v, want %s", p.me.Name, got.Totals, want)
		}
		if got := p.summary("household"); got.Totals[0].FixedPerYear != "155.88" {
			t.Errorf("%s: household %+v", p.me.Name, got.Totals)
		}
	}

	// Every member changes a household contract.
	body := contractBody(shared.Id, "Films", "12.99", "monthly", seen[0].NextDueOn)
	ben.do(http.MethodPut, "/v1/contracts/"+seen[0].Id.String(), body, http.StatusOK, nil)
	if got := anna.contracts("&space_id=" + h.Id.String()); got[0].Name != "Films" {
		t.Errorf("%+v", got)
	}

	// Leaving keeps the household rows, and taking the account back takes them along.
	ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	if len(ben.contracts("")) != 0 {
		t.Error("ben still sees the household contract")
	}
	anna.do(http.MethodPut, "/v1/accounts/"+shared.Id.String()+"/assignment", map[string]any{"household_id": nil}, http.StatusOK, nil)
	got := anna.contracts("")
	if len(got) != 2 || got[0].SpaceId != anna.me.PersonalSpaceId || got[1].SpaceId != anna.me.PersonalSpaceId || len(anna.rejections()) != 1 {
		t.Fatalf("%+v", got)
	}
	anna.do(http.MethodDelete, "/v1/accounts/"+shared.Id.String(), nil, http.StatusNoContent, nil)
	if len(anna.contracts("")) != 1 || len(anna.rejections()) != 0 {
		t.Error("the deleted account left rows")
	}
	anna.do(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	if n := f.count(t, "SELECT (SELECT count(*) FROM contracts) + (SELECT count(*) FROM contract_rejections)"); n != 0 {
		t.Errorf("%d rows of a deleted person", n)
	}
}

func TestInvalidContracts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1")
	valid := func() map[string]any { return contractBody(cash.Id, "Phone", "10", "monthly", today()) }
	for field, value := range map[string]any{
		"name": " ", "amount": "0", "currency": "eur", "interval": "weekly", "next_due_on": "1.1.2026", "notice_count": 3,
		"notice_unit": "day", "ends_on": "soon", "renewal_months": 12, "price_note": strings.Repeat("x", 1001),
		"counterparty_name": strings.Repeat("x", 201), "counterparty_iban": "DE-1",
	} {
		body := valid()
		body[field] = value
		p.refused(http.MethodPost, "/v1/contracts", body, 400, "invalid_request")
	}
	body := valid()
	body["next_due_on"] = ago(11 * 366)
	p.refused(http.MethodPost, "/v1/contracts", body, 400, "invalid_request")
	body = valid()
	body["account_id"] = uuid.New()
	p.refused(http.MethodPost, "/v1/contracts", body, 404, "not_found")
	p.refused(http.MethodPost, "/v1/contract-suggestions/"+uuid.NewString()+"/reject", nil, 404, "not_found")
	p.refused(http.MethodGet, "/v1/contract-summary?scope=all", nil, 400, "invalid_request")

	// A contract without a counterparty, with all optional values.
	body = valid()
	body["ends_on"], body["renewal_months"], body["notice_count"], body["notice_unit"] = "2020-01-31", 12, 3, "month"
	body["counterparty_iban"] = "de02 1203 0000 0000 2020 51"
	var c gen.Contract
	p.do(http.MethodPost, "/v1/contracts", body, http.StatusCreated, &c)
	if c.Ended || c.CancelBy == nil || *c.CancelBy < today() || c.CounterpartyIban != "DE02120300000000202051" {
		t.Errorf("renews: %+v", c)
	}
	body["renewal_months"] = nil
	p.do(http.MethodPut, "/v1/contracts/"+c.Id.String(), body, http.StatusOK, &c)
	if !c.Ended || c.CancelBy == nil || *c.CancelBy != "2019-10-31" || len(p.summary("person").Totals) != 0 {
		t.Errorf("ended: %+v", c)
	}

	f.exec(t, `INSERT INTO contracts (id, space_id, account_id, name, amount, currency, billing_interval, due_on)
		SELECT uuidv7(), space_id, id, 'x', 1, 'EUR', 'monthly', current_date FROM accounts, generate_series(1, 199)`)
	p.refused(http.MethodPost, "/v1/contracts", valid(), 409, "limit_reached")
}

// A file can hold an account number in place of an IBAN, and names longer than a contract takes.
func TestSuggestionsWithUnusualCounterpartiesCanBeConfirmedAndRejected(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("Long  name ", 30)
	for _, tc := range []struct{ name, payee, number, wantName, wantNumber string }{
		{"an account number", "Club", "1234567/890", "Club", "1234567890"},
		{"a number without a name", "", "12-345 678/9", "123456789", "123456789"},
		{"a number longer than an IBAN", "Club", strings.Repeat("12/", 30), "Club", strings.Repeat("12", 17)},
		{"a long name", long, "", strings.TrimSpace(strings.Repeat("Long name ", 10)), ""},
	} {
		for _, action := range []string{"confirm", "reject"} {
			t.Run(tc.name+", "+action, func(t *testing.T) {
				t.Parallel()
				f := newFixture(t)
				p := f.signIn(t, ada)
				cash := p.manualAccount("Cash", "cash", "1000")
				store := func() {
					f.exec(t, "UPDATE transactions SET counterparty_name = $1, counterparty_iban = $2", tc.payee, tc.number)
				}
				p.pay(cash.Id, "-10", "Club", ago(93))
				p.pay(cash.Id, "-10", "Club", ago(62))
				p.pay(cash.Id, "-10", "Club", ago(31))
				store()
				found := p.suggestions()
				if len(found) != 1 || found[0].Name != tc.wantName || found[0].CounterpartyIban != tc.wantNumber {
					t.Fatalf("%+v", found)
				}
				if action == "confirm" {
					if c := p.confirm(found[0]); c.LastChargeOn == nil || *c.LastChargeOn != ago(31) {
						t.Errorf("the payments are not recognized: %+v", c)
					}
				} else {
					p.do(http.MethodPost, "/v1/contract-suggestions/"+found[0].Id.String()+"/reject", nil, http.StatusNoContent, nil)
				}
				p.pay(cash.Id, "-10", "Club", today())
				store()
				if got := p.suggestions(); len(got) != 0 {
					t.Errorf("still suggested: %+v", got)
				}
				if action == "confirm" {
					if got := p.contracts(""); *got[0].LastChargeOn != today() {
						t.Errorf("the next payment is not recognized: %+v", got[0])
					}
				}
			})
		}
	}
}

func TestRejectingASuggestionTwiceAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.monthly(p.manualAccount("Cash", "cash", "1000").Id, "-5", "Magazine")
	path := "/v1/contract-suggestions/" + p.suggestions()[0].Id.String() + "/reject"

	codes := make([]int, 8)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = p.send(http.MethodPost, path, nil).Code })
	}
	wg.Wait()
	slices.Sort(codes)
	want := append([]int{204}, slices.Repeat([]int{404}, len(codes)-1)...)
	if got := p.rejections(); len(got) != 1 || !slices.Equal(codes, want) {
		t.Errorf("answers %v, %d rejections", codes, len(got))
	}
}

func TestContractRequestsAreLimitedPerPerson(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	for range 120 {
		p.summary("person")
	}
	account := p.manualAccount("Cash", "cash", "1000")
	for _, call := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/v1/contracts", nil},
		{http.MethodGet, "/v1/contract-suggestions", nil},
		{http.MethodGet, "/v1/contract-summary?scope=person", nil},
		{http.MethodPost, "/v1/contracts", contractBody(account.Id, "Rent", "1", "monthly", today())},
		{http.MethodPut, "/v1/contracts/" + account.Id.String(), contractBody(account.Id, "Rent", "1", "monthly", today())},
		{http.MethodPost, "/v1/contract-suggestions/" + account.Id.String() + "/reject", nil},
	} {
		p.refused(call.method, call.path, call.body, http.StatusTooManyRequests, "rate_limited")
	}
	other.summary("person")
	f.clock.Advance(time.Minute)
	p.summary("person")
}

func TestContractRequestsOfAPersonDoNotAllRunAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)

	// A lock on the contracts holds every request that computes inside its transaction.
	ctx := context.WithoutCancel(t.Context())
	lock, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Rollback(ctx) })
	if _, err := lock.Exec(ctx, "LOCK TABLE contracts IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}

	const sent = 20
	answers := make(chan int, sent)
	for range sent {
		go func() { answers <- p.send(http.MethodGet, "/v1/contract-summary?scope=person", nil).Code }()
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
	// Two run and ten wait, so the others are answered while the lock is still held.
	for range sent - 12 {
		if code := next(); code != http.StatusTooManyRequests {
			t.Errorf("answered %d while two run", code)
		}
	}
	until(t, f.waitingForLocks(t, 2))
	if n := f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'"); n != 2 {
		t.Errorf("%d requests hold a connection, want 2", n)
	}
	other.accounts()

	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for range 12 {
		if code := next(); code != http.StatusOK {
			t.Errorf("a waiting request: %d", code)
		}
	}
	p.summary("person")
}

func TestContractsAreExported(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	shared := anna.manualAccount("Box", "cash", "100")
	anna.monthly(shared.Id, "-10", "Club")
	anna.monthly(shared.Id, "-20", "Paper")
	found := anna.suggestions()
	anna.confirm(found[0])
	anna.do(http.MethodPost, "/v1/contract-suggestions/"+found[1].Id.String()+"/reject", nil, http.StatusNoContent, nil)
	anna.do(http.MethodPut, "/v1/accounts/"+shared.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)

	var data gen.DataExport
	anna.get("/v1/exports/data", &data)
	if len(data.Accounts) != 1 || len(data.Accounts[0].Contracts) != 1 || len(data.Accounts[0].ContractRejections) != 1 ||
		data.Accounts[0].Contracts[0].Amount != found[0].Amount {
		t.Errorf("%+v", data.Accounts)
	}
	// A member who does not manage the account takes nothing of it along.
	var other gen.DataExport
	ben.get("/v1/exports/data", &other)
	if len(other.Accounts) != 0 {
		t.Errorf("%+v", other.Accounts)
	}
}
