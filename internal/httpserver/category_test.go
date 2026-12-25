// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
)

func (p *person) categories(space uuid.UUID) []gen.Category {
	p.t.Helper()
	var list gen.CategoryList
	p.get("/v1/categories?limit=200&space_id="+space.String(), &list)
	return list.Items
}

// category returns the category of a space with this key, or without one with this name.
func (p *person) category(space uuid.UUID, keyOrName string) gen.Category {
	p.t.Helper()
	for _, c := range p.categories(space) {
		if (c.Key != nil && *c.Key == keyOrName) || (c.Key == nil && c.Name != nil && *c.Name == keyOrName) {
			return c
		}
	}
	p.t.Fatalf("no category %s", keyOrName)
	return gen.Category{}
}

func (p *person) addCategory(body map[string]any) gen.Category {
	p.t.Helper()
	var c gen.Category
	p.do(http.MethodPost, "/v1/categories", body, http.StatusCreated, &c)
	return c
}

func (p *person) addRule(category uuid.UUID, priority int, conditions map[string]any) gen.CategoryRule {
	p.t.Helper()
	var r gen.CategoryRule
	p.do(http.MethodPost, "/v1/category-rules", ruleBody(category, priority, conditions), http.StatusCreated, &r)
	return r
}

func ruleBody(category uuid.UUID, priority int, conditions map[string]any) map[string]any {
	body := map[string]any{"category_id": category, "priority": priority}
	for k, v := range conditions {
		body[k] = v
	}
	return body
}

func (p *person) previewRule(body map[string]any) gen.CategoryRulePreview {
	p.t.Helper()
	var out gen.CategoryRulePreview
	p.do(http.MethodPost, "/v1/category-rules/preview", body, http.StatusOK, &out)
	return out
}

func (p *person) setCategory(t gen.Transaction, category *uuid.UUID) {
	p.t.Helper()
	p.do(http.MethodPut, "/v1/transactions/"+t.Id.String()+"/category", map[string]any{"category_id": category}, http.StatusOK, nil)
}

func (p *person) transaction(id uuid.UUID) gen.Transaction {
	p.t.Helper()
	var out gen.Transaction
	p.get("/v1/transactions/"+id.String(), &out)
	return out
}

// entries returns the transactions of an account with this purpose, newest first.
func (p *person) entries(account uuid.UUID, purpose string) []gen.Transaction {
	p.t.Helper()
	var out []gen.Transaction
	for _, t := range p.transactions("&account_id=" + account.String()) {
		if t.Purpose == purpose {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		p.t.Fatalf("no entry %q", purpose)
	}
	return out
}

// sorted checks the category and the source of a transaction.
func (p *person) sorted(id uuid.UUID, category *uuid.UUID, source gen.CategorySource) {
	p.t.Helper()
	got := p.transaction(id)
	switch {
	case (got.CategoryId == nil) != (category == nil), category != nil && *got.CategoryId != *category:
		p.t.Errorf("%s: category %v, want %v", got.Purpose, got.CategoryId, category)
	case source == "" && got.CategorySource != nil:
		p.t.Errorf("%s: source %s, want none", got.Purpose, *got.CategorySource)
	case source != "" && (got.CategorySource == nil || *got.CategorySource != source):
		p.t.Errorf("%s: source %v, want %s", got.Purpose, got.CategorySource, source)
	}
}

// resort sorts a space again, as any change of its rules does.
func (p *person) resort(space uuid.UUID) {
	p.t.Helper()
	r := p.addRule(p.category(space, "health").Id, 1000, map[string]any{"purpose": "no entry has this purpose"})
	p.do(http.MethodDelete, "/v1/category-rules/"+r.Id.String(), nil, http.StatusNoContent, nil)
}

func TestEverySpaceStartsWithTheSameCategories(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	personal, shared := anna.categories(anna.me.PersonalSpaceId), anna.categories(h.Id)
	if len(personal) != 32 || len(shared) != 33 || len(ben.categories(h.Id)) != 33 {
		t.Fatalf("%d personal and %d household categories", len(personal), len(shared))
	}
	contributions := anna.category(h.Id, "contributions")
	if contributions.Kind != "contribution" || slices.ContainsFunc(personal, func(c gen.Category) bool { return c.Kind == "contribution" }) {
		t.Error("contributions belong to a household only")
	}
	groceries := anna.category(anna.me.PersonalSpaceId, "living.groceries")
	living := anna.category(anna.me.PersonalSpaceId, "living")
	if groceries.ParentId == nil || *groceries.ParentId != living.Id || groceries.Kind != "spending" || groceries.Name != nil {
		t.Errorf("%+v", groceries)
	}
	if personal[0].Key == nil || *personal[0].Key != "income" {
		t.Errorf("listed first: %+v", personal[0])
	}
	var all gen.CategoryList
	anna.get("/v1/categories?limit=200", &all)
	if len(all.Items) != 65 {
		t.Errorf("%d categories of both spaces", len(all.Items))
	}
	// Another person reaches no category and adds none.
	eva := f.signIn(t, eve)
	if len(eva.categories(h.Id)) != 0 {
		t.Error("a stranger sees the household")
	}
	eva.refused(http.MethodPost, "/v1/categories", map[string]any{"space_id": h.Id, "kind": "spending", "name": "x"}, 404, "not_found")
	eva.refused(http.MethodPost, "/v1/category-rules", ruleBody(groceries.Id, 1, map[string]any{"purpose": "x"}), 404, "not_found")
	eva.refused(http.MethodPost, "/v1/category-rules/preview", ruleBody(groceries.Id, 1, map[string]any{"purpose": "x"}), 404, "not_found")
}

// The preview runs the conditions a second time, so each one is compared with what saving does.
func TestEachConditionOfARule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	space := p.me.PersonalSpaceId
	target := p.category(space, "leisure.hobbies").Id
	for _, tc := range []struct {
		name       string
		conditions map[string]any
		want       int
	}{
		{"counterparty without case", map[string]any{"counterparty": "GROCERY"}, 1},
		{"purpose", map[string]any{"purpose": "card PAYMENT"}, 3},
		{"iban without spaces and case", map[string]any{"counterparty_iban": "de02 1005 0000 0054 5404 02"}, 1},
		{"a rule comes before a transfer", map[string]any{"counterparty_iban": bankstub.CurrentIBAN}, 2},
		{"at least, without the sign", map[string]any{"amount_min": "900"}, 4},
		{"at most, without the sign", map[string]any{"amount_max": bankstub.CoffeeAmount[1:]}, 2},
		{"a range", map[string]any{"amount_min": "40", "amount_max": "50.00"}, 1},
		{"merchant category code", map[string]any{"merchant_category_code": bankstub.GroceryCode}, 1},
		{"two conditions", map[string]any{"purpose": "card", "amount_max": "10"}, 2},
		{"two conditions that never meet", map[string]any{"purpose": "rent", "counterparty": "grocery"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &person{f: f, t: t, cookies: p.cookies, me: p.me}
			before := p.transactions("")
			preview := p.previewRule(ruleBody(target, 100, tc.conditions))
			var rules gen.CategoryRuleList
			p.get("/v1/category-rules", &rules)
			if len(rules.Items) != 0 || len(p.transactions("&category_id="+target.String())) != 0 {
				t.Fatal("the preview stored something")
			}
			rule := p.addRule(target, 100, tc.conditions)
			hit := p.transactions("&category_id=" + target.String())
			changed := 0
			for _, old := range before {
				now := p.transaction(old.Id)
				if (old.CategoryId == nil) != (now.CategoryId == nil) || (old.CategoryId != nil && *old.CategoryId != *now.CategoryId) {
					changed++
				}
			}
			if preview.Matched != tc.want || len(hit) != tc.want || preview.Changed != changed || changed != tc.want {
				t.Errorf("preview %d matched and %d changed, saving %d and %d, want %d", preview.Matched, preview.Changed, len(hit), changed, tc.want)
			}
			for i, m := range preview.Items {
				if i >= len(hit) || m.Transaction.Id != hit[i].Id || !m.Changed {
					t.Errorf("item %d of the preview: %+v", i, m)
				}
			}
			p.do(http.MethodDelete, "/v1/category-rules/"+rule.Id.String(), nil, http.StatusNoContent, nil)
			if len(p.transactions("&category_id="+target.String())) != 0 {
				t.Error("a deleted rule still sorts")
			}
		})
	}
}

func TestPriorityAndAge(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	space := p.me.PersonalSpaceId
	current := p.account(bankstub.CurrentIBAN).Id
	shop := p.entries(current, bankstub.ShopPurpose)[0].Id
	first, second, third := p.category(space, "health").Id, p.category(space, "gifts").Id, p.category(space, "living.groceries").Id
	old := p.addRule(first, 100, map[string]any{"counterparty": "grocery"})
	p.addRule(second, 100, map[string]any{"purpose": "groceries"})
	p.sorted(shop, &second, "rule")
	p.addRule(third, 50, map[string]any{"amount_min": "47.83", "amount_max": "47.83"})
	p.sorted(shop, &third, "rule")
	// A main category lists its subcategories too.
	living := p.category(space, "living").Id
	if got := p.transactions("&category_id=" + living.String()); len(got) != 1 || got[0].Id != shop {
		t.Errorf("%d entries of the main category", len(got))
	}
	// Changing a rule keeps its age, and the preview knows that the rule exists already.
	body := ruleBody(first, 10, map[string]any{"counterparty": "grocery"})
	draft := ruleBody(first, 10, map[string]any{"counterparty": "grocery"})
	draft["rule_id"] = old.Id
	if got := p.previewRule(draft); got.Matched != 1 || got.Changed != 1 || len(got.Items) != 1 || !got.Items[0].Changed {
		t.Errorf("preview of a change: %+v", got)
	}
	p.sorted(shop, &third, "rule")
	p.do(http.MethodPut, "/v1/category-rules/"+old.Id.String(), body, http.StatusOK, nil)
	p.sorted(shop, &first, "rule")
	var rules gen.CategoryRuleList
	p.get("/v1/category-rules?space_id="+space.String(), &rules)
	if len(rules.Items) != 3 || rules.Items[0].Id != old.Id || rules.Items[1].CategoryId != third {
		t.Errorf("the order of the rules: %+v", rules.Items)
	}
	if rules.Items[1].AmountMin == nil || *rules.Items[1].AmountMin != "47.8300" {
		t.Errorf("amount: %v", rules.Items[1].AmountMin)
	}
}

func TestInvalidRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	category := anna.category(anna.me.PersonalSpaceId, "health").Id
	for name, body := range map[string]map[string]any{
		"no condition":     ruleBody(category, 1, nil),
		"priority too low": ruleBody(category, 0, map[string]any{"purpose": "x"}),
		"priority too big": ruleBody(category, 1001, map[string]any{"purpose": "x"}),
		"blank text":       ruleBody(category, 1, map[string]any{"purpose": "  "}),
		"not an iban":      ruleBody(category, 1, map[string]any{"counterparty_iban": "DE-1"}),
		"negative amount":  ruleBody(category, 1, map[string]any{"amount_min": "-1"}),
		"too many digits":  ruleBody(category, 1, map[string]any{"amount_min": "1.00001"}),
		"empty range":      ruleBody(category, 1, map[string]any{"amount_min": "2", "amount_max": "1.99"}),
		"short code":       ruleBody(category, 1, map[string]any{"merchant_category_code": "541"}),
	} {
		t.Run(name, func(t *testing.T) {
			p := &person{f: f, t: t, cookies: anna.cookies, me: anna.me}
			p.refused(http.MethodPost, "/v1/category-rules", body, 400, "invalid_request")
			p.refused(http.MethodPost, "/v1/category-rules/preview", body, 400, "invalid_request")
		})
	}
	rule := anna.addRule(category, 1, map[string]any{"purpose": "x"})
	other := anna.category(h.Id, "health").Id
	anna.refused(http.MethodPut, "/v1/category-rules/"+rule.Id.String(), ruleBody(other, 1, map[string]any{"purpose": "x"}), 400, "invalid_request")
}

func TestAManualValueStays(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	space := p.me.PersonalSpaceId
	current := p.account(bankstub.CurrentIBAN).Id
	coffee := p.entries(current, bankstub.CoffeePurpose)
	health, gifts := p.category(space, "health").Id, p.category(space, "gifts").Id
	p.setCategory(coffee[0], &health)
	p.setCategory(coffee[1], nil)
	p.addRule(gifts, 1, map[string]any{"purpose": "coffee"})
	syncNow(p, c.Id.String())
	p.sorted(coffee[0].Id, &health, "manual")
	p.sorted(coffee[1].Id, nil, "manual")

	unsorted := p.transactions("&unsorted=true")
	if !slices.ContainsFunc(unsorted, func(t gen.Transaction) bool { return t.Id == coffee[1].Id }) ||
		slices.ContainsFunc(unsorted, func(t gen.Transaction) bool { return t.CategoryId != nil }) {
		t.Errorf("unsorted: %d entries", len(unsorted))
	}
	p.refused(http.MethodGet, "/v1/transactions?unsorted=true&category_id="+health.String(), nil, 400, "invalid_request")

	var h gen.Household
	p.do(http.MethodPost, "/v1/households", map[string]any{"name": "Home"}, http.StatusCreated, &h)
	p.refused(http.MethodPut, "/v1/transactions/"+coffee[0].Id.String()+"/category",
		map[string]any{"category_id": p.category(h.Id, "health").Id}, 400, "invalid_request")
	p.do(http.MethodPut, "/v1/accounts/"+current.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	shared := p.category(h.Id, "health").Id
	p.sorted(coffee[0].Id, &shared, "manual")
	p.sorted(coffee[1].Id, nil, "manual")

	// Sorting again takes the rules of the space, which has none for this.
	p.do(http.MethodDelete, "/v1/transactions/"+coffee[1].Id.String()+"/category", nil, http.StatusOK, nil)
	p.sorted(coffee[1].Id, nil, "")
	rule := p.addRule(p.category(h.Id, "gifts").Id, 1, map[string]any{"purpose": "coffee"})
	p.sorted(coffee[0].Id, &shared, "manual")
	p.sorted(coffee[1].Id, &rule.CategoryId, "rule")
	// Resetting a value of a rule changes nothing.
	p.do(http.MethodDelete, "/v1/transactions/"+coffee[1].Id.String()+"/category", nil, http.StatusOK, nil)
	p.sorted(coffee[1].Id, &rule.CategoryId, "rule")
}

func TestTransfersAndContributions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	savings := anna.account(bankstub.SavingsIBAN).Id
	transfers := anna.category(anna.me.PersonalSpaceId, "transfers").Id
	saved := anna.entries(savings, bankstub.SavingPurpose)
	anna.sorted(saved[0].Id, &transfers, "transfer")
	anna.sorted(anna.entries(savings, bankstub.InterestPurpose)[0].Id, nil, "")

	// Only the account of the other member has this IBAN from here on.
	f.exec(t, "UPDATE accounts SET iban = 'DE00000000000000000001' WHERE managed_by = $1 AND iban = $2", anna.me.Id, bankstub.CurrentIBAN)
	h := makeHousehold(t, anna, ben)
	anna.do(http.MethodPut, "/v1/accounts/"+savings.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	// The household does not know yet whose account the other side is.
	shared := anna.category(h.Id, "transfers").Id
	anna.sorted(saved[0].Id, &shared, "transfer")

	if err := f.bank.AddTransaction(bankstub.CurrentAccount, bankstub.Entry{
		Reference: "to-the-household", DaysAgo: 1, Amount: "-100.00", CounterpartyIBAN: bankstub.SavingsIBAN, Purpose: "To the joint account",
	}); err != nil {
		t.Fatal(err)
	}
	ben.connect()
	f.exec(t, "UPDATE accounts SET iban = 'DE00000000000000000002' WHERE managed_by = $1 AND iban = $2", ben.me.Id, bankstub.SavingsIBAN)
	ben.resort(ben.me.PersonalSpaceId)
	current := ben.account(bankstub.CurrentIBAN).Id
	paid := ben.entries(current, "To the joint account")[0]
	own := ben.category(ben.me.PersonalSpaceId, "transfers").Id
	ben.sorted(paid.Id, &own, "transfer")

	// A change in the household sorts it: now the other side is a private account of a member.
	ben.resort(h.Id)
	// The transfer was recognized before, and it is recognized again as what it is now.
	contributions := anna.category(h.Id, "contributions").Id
	anna.sorted(saved[0].Id, &contributions, "transfer")
	ben.sorted(saved[1].Id, &contributions, "transfer")
}

func TestATransferStaysOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	space := p.me.PersonalSpaceId
	current, savings := p.account(bankstub.CurrentIBAN).Id, p.account(bankstub.SavingsIBAN).Id
	saved := p.entries(savings, bankstub.SavingPurpose)[0]
	p.do(http.MethodDelete, "/v1/bank-connections/"+c.Id.String(), nil, http.StatusNoContent, nil)
	p.do(http.MethodDelete, "/v1/accounts/"+current.String(), nil, http.StatusNoContent, nil)
	p.resort(space)
	transfers := p.category(space, "transfers").Id
	p.sorted(saved.Id, &transfers, "transfer")

	// Also in another space, although the other account is gone.
	var h gen.Household
	p.do(http.MethodPost, "/v1/households", map[string]any{"name": "Home"}, http.StatusCreated, &h)
	p.do(http.MethodPut, "/v1/accounts/"+savings.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	shared := p.category(h.Id, "transfers").Id
	p.sorted(saved.Id, &shared, "transfer")
}

func TestATransferStaysAfterAMemberLeft(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	ben.connect()
	f.exec(t, "UPDATE accounts SET iban = 'DE00000000000000000001' WHERE managed_by = $1 AND iban = $2", anna.me.Id, bankstub.CurrentIBAN)
	h := makeHousehold(t, anna, ben)
	savings, current := anna.account(bankstub.SavingsIBAN).Id, ben.account(bankstub.CurrentIBAN).Id
	anna.do(http.MethodPut, "/v1/accounts/"+savings.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	ben.do(http.MethodPut, "/v1/accounts/"+current.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	saved := anna.entries(savings, bankstub.SavingPurpose)[0]
	transfers := anna.category(h.Id, "transfers").Id
	anna.sorted(saved.Id, &transfers, "transfer")

	ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	anna.resort(h.Id)
	// On the way out it was the private account of a member, and that stays.
	contributions := anna.category(h.Id, "contributions").Id
	anna.sorted(saved.Id, &contributions, "transfer")
}

func TestCategoriesTravelWithAnAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	h := makeHousehold(t, anna, ben)
	space := anna.me.PersonalSpaceId
	current, savings := anna.account(bankstub.CurrentIBAN).Id, anna.account(bankstub.SavingsIBAN).Id
	garden := anna.addCategory(map[string]any{"space_id": space, "kind": "spending", "name": "Garden"})
	seeds := anna.addCategory(map[string]any{"space_id": space, "parent_id": garden.Id, "name": "Seeds"})
	shop, coffee := anna.entries(current, bankstub.ShopPurpose)[0], anna.entries(current, bankstub.CoffeePurpose)[0]
	rent := anna.entries(current, bankstub.RentPurpose)[0]
	groceries := anna.category(space, "living.groceries").Id
	anna.setCategory(shop, &seeds.Id)
	anna.setCategory(coffee, &groceries)
	// The household has a category of this name already, written another way.
	ours := ben.addCategory(map[string]any{"space_id": h.Id, "kind": "spending", "name": "RENTING"})
	mine := anna.addCategory(map[string]any{"space_id": space, "kind": "spending", "name": "Renting"})
	anna.setCategory(rent, &mine.Id)

	anna.do(http.MethodPut, "/v1/accounts/"+current.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	sharedGarden, sharedSeeds := ben.category(h.Id, "Garden"), ben.category(h.Id, "Seeds")
	if sharedSeeds.ParentId == nil || *sharedSeeds.ParentId != sharedGarden.Id || sharedSeeds.Kind != "spending" {
		t.Errorf("%+v under %+v", sharedSeeds, sharedGarden)
	}
	shared := anna.category(h.Id, "living.groceries").Id
	ben.sorted(shop.Id, &sharedSeeds.Id, "manual")
	ben.sorted(coffee.Id, &shared, "manual")
	ben.sorted(rent.Id, &ours.Id, "manual")
	if n := len(anna.categories(h.Id)); n != 33+3 {
		t.Errorf("%d categories of the household", n)
	}

	anna.do(http.MethodPut, "/v1/accounts/"+savings.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	saved := anna.entries(savings, bankstub.SavingPurpose)[0]
	contributions := anna.category(h.Id, "contributions").Id
	anna.setCategory(saved, &contributions)

	anna.do(http.MethodPut, "/v1/accounts/"+current.String()+"/assignment", assign(nil), http.StatusOK, nil)
	anna.sorted(shop.Id, &seeds.Id, "manual")
	anna.sorted(coffee.Id, &groceries, "manual")
	anna.sorted(rent.Id, &mine.Id, "manual")

	// Leaving moves the accounts back: a contribution is a transfer of the person.
	anna.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	transfers := anna.category(space, "transfers").Id
	anna.sorted(saved.Id, &transfers, "manual")
	if n := len(anna.categories(space)); n != 32+3 {
		t.Errorf("%d personal categories", n)
	}
}

func TestDeleteACategory(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	space := p.me.PersonalSpaceId
	current := p.account(bankstub.CurrentIBAN).Id
	shop, coffee := p.entries(current, bankstub.ShopPurpose)[0], p.entries(current, bankstub.CoffeePurpose)[0]
	living, groceries := p.category(space, "living"), p.category(space, "living.groceries")
	gifts := p.category(space, "gifts")
	p.setCategory(shop, &groceries.Id)
	rule := p.addRule(living.Id, 1, map[string]any{"purpose": "coffee"})
	path := "/v1/categories/" + living.Id.String()

	p.refused(http.MethodDelete, path, nil, 409, "category_in_use")
	p.refused(http.MethodDelete, path+"?replacement_id="+groceries.Id.String(), nil, 400, "invalid_request")
	p.refused(http.MethodDelete, path+"?replacement_id="+uuid.NewString(), nil, 404, "not_found")
	p.do(http.MethodDelete, path+"?replacement_id="+gifts.Id.String(), nil, http.StatusNoContent, nil)
	p.sorted(shop.Id, &gifts.Id, "manual")
	p.sorted(coffee.Id, &gifts.Id, "rule")
	var rules gen.CategoryRuleList
	p.get("/v1/category-rules", &rules)
	if len(rules.Items) != 1 || rules.Items[0].Id != rule.Id || rules.Items[0].CategoryId != gifts.Id {
		t.Errorf("rules %+v", rules.Items)
	}
	if n := len(p.categories(space)); n != 32-4 {
		t.Errorf("%d categories after a main category and its subcategories went", n)
	}
	// An unused one needs no replacement.
	p.do(http.MethodDelete, "/v1/categories/"+p.category(space, "health").Id.String(), nil, http.StatusNoContent, nil)

	transfers := p.category(space, "transfers")
	p.refused(http.MethodDelete, "/v1/categories/"+transfers.Id.String(), nil, 409, "category_fixed")
	p.refused(http.MethodPost, "/v1/categories", map[string]any{"space_id": space, "parent_id": transfers.Id, "name": "x"}, 409, "category_fixed")

	// A default takes a name and gives it up again. An own category always has one.
	var renamed gen.Category
	p.do(http.MethodPatch, "/v1/categories/"+transfers.Id.String(), map[string]any{"name": " Moved "}, http.StatusOK, &renamed)
	if renamed.Name == nil || *renamed.Name != "Moved" {
		t.Errorf("%+v", renamed)
	}
	p.do(http.MethodPatch, "/v1/categories/"+transfers.Id.String(), map[string]any{"name": nil}, http.StatusOK, &renamed)
	if renamed.Name != nil {
		t.Errorf("%+v", renamed)
	}
	own := p.addCategory(map[string]any{"space_id": space, "kind": "saving", "name": "Own"})
	p.refused(http.MethodPatch, "/v1/categories/"+own.Id.String(), map[string]any{"name": nil}, 400, "invalid_request")
	p.refused(http.MethodPost, "/v1/categories", map[string]any{"space_id": space, "name": "x"}, 400, "invalid_request")
	p.refused(http.MethodPost, "/v1/categories", map[string]any{"space_id": space, "kind": "transfer", "name": "x"}, 400, "invalid_request")
	sub := p.addCategory(map[string]any{"space_id": space, "parent_id": own.Id, "name": "Sub"})
	p.refused(http.MethodPost, "/v1/categories", map[string]any{"space_id": space, "parent_id": sub.Id, "name": "x"}, 400, "invalid_request")
}

func TestLimitsAndTheEndOfASpace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	health := anna.category(h.Id, "health").Id
	add := func(n int) {
		f.exec(t, `INSERT INTO categories (id, space_id, name, kind)
			SELECT uuidv7(), $1, 'c' || i, 'spending' FROM generate_series(1, `+strconv.Itoa(n)+`) i`, h.Id)
	}
	add(200 - 33 - 1)
	anna.addCategory(map[string]any{"space_id": h.Id, "kind": "spending", "name": "last"})
	anna.refused(http.MethodPost, "/v1/categories", map[string]any{"space_id": h.Id, "kind": "spending", "name": "x"}, 409, "limit_reached")
	f.exec(t, `INSERT INTO category_rules (id, space_id, category_id, priority, purpose)
		SELECT uuidv7(), $1, $2, 1, 'r' || i FROM generate_series(1, 199) i`, h.Id, health)
	rule := anna.addRule(health, 1, map[string]any{"purpose": "x"})
	anna.refused(http.MethodPost, "/v1/category-rules", ruleBody(health, 1, map[string]any{"purpose": "y"}), 409, "limit_reached")
	// A full space still changes its rules.
	anna.do(http.MethodPut, "/v1/category-rules/"+rule.Id.String(), ruleBody(health, 2, map[string]any{"purpose": "y"}), http.StatusOK, nil)

	count := func() (int, int) {
		return f.count(t, "SELECT count(*) FROM categories WHERE space_id = $1", h.Id),
			f.count(t, "SELECT count(*) FROM category_rules WHERE space_id = $1", h.Id)
	}
	ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	if c, r := count(); c != 200 || r != 200 {
		t.Errorf("%d categories and %d rules while a member is left", c, r)
	}
	anna.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	if c, r := count(); c != 0 || r != 0 {
		t.Errorf("%d categories and %d rules of an ended household", c, r)
	}
	anna.addRule(anna.category(anna.me.PersonalSpaceId, "health").Id, 1, map[string]any{"purpose": "x"})
	anna.do(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	if f.count(t, "SELECT count(*) FROM categories") != 32 || f.count(t, "SELECT count(*) FROM category_rules") != 0 {
		t.Error("categories or rules of the deleted person stay")
	}
}

func TestAFailedSyncSortsWhatItStored(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.addApplication()
	gifts := p.category(p.me.PersonalSpaceId, "gifts").Id
	p.addRule(gifts, 1, map[string]any{"amount_min": "0"})
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, http.StatusCreated, &c)
	p.callback(p.authorize(c.Id.String()))
	f.bank.FailPage(2)
	f.run(t)
	if run := p.connection().LastRun; run.State != "failed" {
		t.Fatalf("run %+v", run)
	}
	all := p.transactions("")
	if len(all) == 0 || len(p.transactions("&category_id="+gifts.String())) != len(all) {
		t.Errorf("%d stored, not all sorted", len(all))
	}
}

// The last member may leave while the sort after a sync waits for the household. The sync worked,
// and the sort goes on with the personal space.
func TestAHouseholdThatEndsDuringASortLeavesTheSyncSucceeded(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	var h gen.Household
	p.do(http.MethodPost, "/v1/households", map[string]any{"name": "Home"}, http.StatusCreated, &h)
	// Without accounts no batch is written, so the sort is what waits.
	f.exec(t, "DELETE FROM accounts")
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)

	// Both wait for the household, the leave first.
	ctx := context.WithoutCancel(t.Context())
	gate, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gate.Rollback(ctx) })
	if _, err := gate.Exec(ctx, "SELECT id FROM spaces WHERE id = $1 FOR UPDATE", h.Id); err != nil {
		t.Fatal(err)
	}
	left := make(chan int, 1)
	go func() { left <- p.send(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil).Code }()
	until(t, f.waitingForLocks(t, 1))
	synced := make(chan error, 1)
	go func() {
		_, err := f.worker.Once(ctx)
		synced <- err
	}()
	until(t, f.waitingForLocks(t, 2))
	if err := gate.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	if got := <-left; got != http.StatusNoContent {
		t.Fatalf("status %d, log: %s", got, f.log)
	}
	if err := <-synced; err != nil {
		t.Fatal(err)
	}
	if run := p.connection().LastRun; run.State != "succeeded" {
		t.Errorf("run %+v, log: %s", run, f.log)
	}
}

// A renewal that brings a new account and an import into another one of the connection take their
// locks in the same order, so neither is a deadlock.
func TestAnImportDuringARenewalWithANewAccountSucceeds(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	accounts := p.accounts()
	if len(accounts) != 2 {
		t.Fatalf("%d accounts", len(accounts))
	}
	account := accounts[0].Id.String()
	f.exec(t, "DELETE FROM accounts WHERE id = $1", accounts[1].Id)
	file := csvFile([3]string{ago(3), "-2", "bread"})
	file.fields = map[string]string{"digest": p.preview(account, file).Digest}

	// The renewal stops where it stores the new account.
	open := f.holdInserts(t, "accounts")
	back := p.authorize(id)
	renewed := make(chan string, 1)
	go func() { renewed <- p.send(http.MethodGet, back.RequestURI(), nil).Header().Get("Location") }()
	until(t, f.waitingForLocks(t, 1))
	imported := make(chan int, 1)
	go func() { imported <- p.send(http.MethodPost, "/v1/accounts/"+account+"/imports", file).Code }()
	until(t, f.waitingForLocks(t, 2))
	open()

	if got := <-imported; got != http.StatusCreated {
		t.Errorf("the import = %d, log: %s", got, f.log)
	}
	if to := <-renewed; !strings.HasSuffix(to, "result=connected") {
		t.Errorf("the renewal leads to %s, log: %s", to, f.log)
	}
}

func TestImportsAndEntriesAreSorted(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	groceries := p.category(space, "living.groceries").Id
	p.addRule(groceries, 100, map[string]any{"purpose": "bread"})
	cash := p.manualAccount("Cash", "cash", "10")

	var added, changed gen.Transaction
	p.do(http.MethodPost, "/v1/transactions", entry(cash.Id, "-1", "bread"), http.StatusCreated, &added)
	if added.CategoryId == nil || *added.CategoryId != groceries || added.CategorySource == nil || *added.CategorySource != "rule" {
		t.Errorf("added: %v %v", added.CategoryId, added.CategorySource)
	}
	p.do(http.MethodPut, "/v1/transactions/"+added.Id.String(), change("-1", "nails"), http.StatusOK, &changed)
	if changed.CategoryId != nil || changed.CategorySource != nil {
		t.Errorf("changed: %v %v", changed.CategoryId, changed.CategorySource)
	}
	p.do(http.MethodPut, "/v1/transactions/"+added.Id.String(), change("-1", "more bread"), http.StatusOK, &changed)
	if changed.CategoryId == nil || *changed.CategoryId != groceries {
		t.Errorf("changed back: %v", changed.CategoryId)
	}

	imported := p.importFile(cash.Id.String(), csvFile([3]string{ago(3), "-2", "bread of the file"}))
	p.sorted(p.entries(cash.Id, "bread of the file")[0].Id, &groceries, "rule")

	// The undo of an import ends with a sort too.
	f.exec(t, "UPDATE transactions SET category_id = NULL, category_source = NULL WHERE id = $1", added.Id)
	p.undo(cash.Id.String(), imported)
	p.sorted(added.Id, &groceries, "rule")
}

func TestANewAccountWithAnIBANSortsThePaymentsToIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	const iban = "DE75512108001245126199"
	if err := f.bank.AddTransaction(bankstub.CurrentAccount, bankstub.Entry{
		Reference: "elsewhere", DaysAgo: 1, Amount: "-30.00", CounterpartyIBAN: iban, Purpose: "Elsewhere",
	}); err != nil {
		t.Fatal(err)
	}
	anna.connect()
	current := anna.account(bankstub.CurrentIBAN).Id
	paid := anna.entries(current, "Elsewhere")[0]
	anna.sorted(paid.Id, nil, "")
	h := makeHousehold(t, anna, ben)
	anna.do(http.MethodPut, "/v1/accounts/"+current.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)

	// The account of the other member has the IBAN: in the household the payment comes back from a member.
	ben.do(http.MethodPost, "/v1/accounts", map[string]any{
		"name": "Own", "kind": "current", "currency": "EUR", "iban": iban, "balance": "1", "date": today(),
	}, http.StatusCreated, nil)
	contributions := anna.category(h.Id, "contributions").Id
	anna.sorted(paid.Id, &contributions, "transfer")
}

// A change that sorts takes the locks of the spaces before the one of the account, as sharing and
// taking back do. Else the two can wait for each other.
func TestAChangeThatSortsLocksTheSpacesFirst(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "10")
	var added gen.Transaction
	p.do(http.MethodPost, "/v1/transactions", entry(cash.Id, "-1", "a"), http.StatusCreated, &added)
	file := csvFile([3]string{ago(3), "-2", "b"})
	digest := p.preview(cash.Id.String(), file).Digest
	imported := p.importFile(cash.Id.String(), csvFile([3]string{ago(9), "-3", "c"}))
	path := "/v1/accounts/" + cash.Id.String() + "/imports"

	for name, request := range map[string]struct {
		method, path string
		body         any
		status       int
	}{
		"add":    {http.MethodPost, "/v1/transactions", entry(cash.Id, "-1", "d"), http.StatusCreated},
		"change": {http.MethodPut, "/v1/transactions/" + added.Id.String(), change("-4", "e"), http.StatusOK},
		"import": {http.MethodPost, path, upload{file: file.file, fields: map[string]string{"digest": digest}}, http.StatusCreated},
		"undo":   {http.MethodDelete, path + "/" + imported.String(), nil, http.StatusNoContent},
	} {
		ctx := context.WithoutCancel(t.Context())
		gate, err := f.owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = gate.Rollback(ctx) })
		if _, err := gate.Exec(ctx, "SELECT id FROM spaces WHERE id = $1 FOR UPDATE", p.me.PersonalSpaceId); err != nil {
			t.Fatal(err)
		}
		done := make(chan int, 1)
		go func() { done <- p.send(request.method, request.path, request.body).Code }()
		until(t, f.waitingForLocks(t, 1))
		if _, err := gate.Exec(ctx, "SELECT id FROM accounts WHERE id = $1 FOR UPDATE NOWAIT", cash.Id); err != nil {
			t.Errorf("%s holds the account while it waits for the space: %v", name, err)
		}
		if err := gate.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if got := <-done; got != request.status {
			t.Errorf("%s: status %d, log: %s", name, got, f.log)
		}
	}
}

// A batch that matches imported rows and a sort change the same rows in different orders. The
// batch takes the locks of the spaces too, so a rule that is saved meanwhile waits for it.
func TestARuleSavedWhileASyncMatchesImportedRows(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// What the bank has, read by another installation of the same stub.
	other := newFixture(t)
	q := other.signIn(t, ada)
	q.connect()
	bankRows := q.transactions("&account_id=" + q.account(bankstub.CurrentIBAN).Id.String())

	p := f.signIn(t, ada)
	account := p.currentAccount().Id.String()
	var file [][3]string
	for _, r := range bankRows {
		file = append(file, [3]string{r.BookingDate, r.Amount, "from the file"})
	}
	// Oldest first, against the order in which the bank answers.
	slices.SortFunc(file, func(a, b [3]string) int { return strings.Compare(a[0], b[0]) })
	p.importFile(account, csvFile(file...))
	p.addApplication()
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections",
		map[string]any{"bank_name": bankstub.BankName, "bank_country": bankstub.BankCountry}, http.StatusCreated, &c)
	p.callback(p.authorize(c.Id.String()))

	// The batch stops at its second match, with another row of the same page still to go.
	f.exec(t, `CREATE FUNCTION test_wait() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF (SELECT count(*) FROM transactions WHERE matched_key IS NOT NULL) = 1 THEN PERFORM pg_advisory_xact_lock(1); END IF;
			RETURN NEW;
		END $$`)
	f.exec(t, "CREATE TRIGGER test_wait BEFORE UPDATE OF matched_key ON transactions FOR EACH ROW EXECUTE FUNCTION test_wait()")
	ctx := context.WithoutCancel(t.Context())
	gate, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gate.Rollback(ctx) })
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_xact_lock(1)"); err != nil {
		t.Fatal(err)
	}

	synced := make(chan error, 1)
	go func() { _, err := f.worker.Once(ctx); synced <- err }()
	until(t, f.waitingForLocks(t, 1))
	body := ruleBody(p.category(p.me.PersonalSpaceId, "living").Id, 100, map[string]any{"amount_min": "0"})
	saved := make(chan int, 1)
	go func() { saved <- p.send(http.MethodPost, "/v1/category-rules", body).Code }()
	until(t, f.waitingForLocks(t, 2))
	if err := gate.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	if got := <-saved; got != http.StatusCreated {
		t.Errorf("the rule = %d, log: %s", got, f.log)
	}
	if err := <-synced; err != nil {
		t.Fatal(err)
	}
	if run := p.connection().LastRun; run.State != "succeeded" {
		t.Errorf("run %+v, log: %s", run, f.log)
	}
}
