// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi_test

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// classifyRoutes are the routes issue 5 serves.
var classifyRoutes = []string{
	"PATCH /api/v1/transactions/{id}",
	"GET /api/v1/categories",
	"POST /api/v1/categories",
	"PATCH /api/v1/categories/{id}",
	"DELETE /api/v1/categories/{id}",
	"GET /api/v1/tags",
	"POST /api/v1/tags",
	"DELETE /api/v1/tags/{id}",
	"GET /api/v1/projects",
	"POST /api/v1/projects",
	"GET /api/v1/projects/{id}",
	"PATCH /api/v1/projects/{id}",
	"DELETE /api/v1/projects/{id}",
	"GET /api/v1/rules",
	"POST /api/v1/rules",
	"PATCH /api/v1/rules/{id}",
	"DELETE /api/v1/rules/{id}",
	"POST /api/v1/rules/apply",
	"GET /api/v1/tax/{year}",
	"GET /api/v1/tax/{year}/export",
	"GET /api/v1/stats/leftover",
	"GET /api/v1/stats/trend",
	"GET /api/v1/stats/categories",
	"GET /api/v1/stats/subscriptions",
}

// client is a logged in caller of the handlers.
type client struct {
	t       *testing.T
	h       http.Handler
	cookies []*http.Cookie
	header  http.Header
	store   *fakeStore
}

func newClient(t *testing.T) *client {
	t.Helper()

	store := &fakeStore{}
	h := newHandlersWithStore(t, 100, 1000, store)
	cookies := login(t, h.Public)

	me := do(h.Public, "GET", "/api/v1/me", "", cookies, nil)

	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	return &client{t: t, h: h.Public, cookies: cookies, header: http.Header{"X-Csrf-Token": {body.CSRFToken}}, store: store}
}

func (c *client) do(method, path, body string) *httptest.ResponseRecorder {
	c.t.Helper()

	return do(c.h, method, path, body, c.cookies, c.header)
}

// expect sends a request and checks the status.
func (c *client) expect(status int, method, path, body string) *httptest.ResponseRecorder {
	c.t.Helper()

	rec := c.do(method, path, body)
	if rec.Code != status {
		c.t.Fatalf("%s %s = %d, want %d, body %s", method, path, rec.Code, status, rec.Body)
	}

	return rec
}

// create posts body and returns the id of the created row.
func (c *client) create(path, body string) string {
	c.t.Helper()

	var got struct {
		ID string `json:"id"`
	}

	if err := json.Unmarshal(c.expect(http.StatusCreated, "POST", path, body).Body.Bytes(), &got); err != nil {
		c.t.Fatal(err)
	}

	return got.ID
}

func decodeInto(t *testing.T, rec *httptest.ResponseRecorder, into any) {
	t.Helper()

	if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
		t.Fatalf("body is not the expected JSON: %v: %s", err, rec.Body)
	}
}

func (c *client) seedTransaction(tx storage.TransactionView) uuid.UUID {
	c.t.Helper()

	tx.ID = uuid.New()
	tx.AccountID = uuid.New()

	if tx.Status == "" {
		tx.Status = "booked"
	}

	if tx.Currency == "" {
		tx.Currency = "EUR"
	}

	if tx.Source == "" {
		tx.Source = "manual"
	}

	c.store.ledger.txs = append(c.store.ledger.txs, tx)

	return tx.ID
}

func TestClassifyRoutes_needSession(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 100)

	for _, route := range classifyRoutes {
		method, path, _ := strings.Cut(route, " ")
		path = strings.NewReplacer("{id}", uuid.NewString(), "{year}", "2026").Replace(path)

		if rec := do(h.Public, method, path, "", nil, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without session = %d, want 401", route, rec.Code)
		}
	}
}

func TestCategories(t *testing.T) {
	t.Parallel()

	c := newClient(t)

	parent := c.create("/api/v1/categories", `{"name":" Housing "}`)
	child := c.create("/api/v1/categories", `{"name":"Rent","parent_id":"`+parent+`"}`)

	var list struct {
		Items []struct {
			ID       string  `json:"id"`
			Name     string  `json:"name"`
			ParentID *string `json:"parent_id"`
		} `json:"items"`
	}

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/categories", ""), &list)

	if len(list.Items) != 2 || list.Items[0].Name != "Housing" || list.Items[1].ParentID == nil || *list.Items[1].ParentID != parent {
		t.Errorf("list = %+v", list)
	}

	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"empty name", "POST", "/api/v1/categories", `{"name":"  "}`, http.StatusBadRequest, "invalid_argument"},
		{"unknown field", "POST", "/api/v1/categories", `{"name":"x","color":"red"}`, http.StatusBadRequest, "invalid_argument"},
		{"unknown parent", "POST", "/api/v1/categories", `{"name":"x","parent_id":"` + uuid.NewString() + `"}`, http.StatusBadRequest, "invalid_argument"},
		{"own parent", "PATCH", "/api/v1/categories/" + parent, `{"parent_id":"` + parent + `"}`, http.StatusBadRequest, "invalid_argument"},
		{"cycle", "PATCH", "/api/v1/categories/" + parent, `{"parent_id":"` + child + `"}`, http.StatusBadRequest, "invalid_argument"},
		{"unknown id", "PATCH", "/api/v1/categories/" + uuid.NewString(), `{"name":"x"}`, http.StatusNotFound, "not_found"},
		{"malformed id", "DELETE", "/api/v1/categories/2026", "", http.StatusNotFound, "not_found"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := c.expect(tt.status, tt.method, tt.path, tt.body)
			if got := errorCode(t, rec); got != tt.code {
				t.Errorf("code = %q, want %q", got, tt.code)
			}
		})
	}

	// Clearing the parent works and a category that moves keeps its name.
	rec := c.expect(http.StatusOK, "PATCH", "/api/v1/categories/"+child, `{"parent_id":null}`)

	var got struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}

	decodeInto(t, rec, &got)

	if got.ParentID != nil || got.Name != "Rent" {
		t.Errorf("after clear = %+v", got)
	}
}

func TestCategories_usedCategoryCannotBeDeleted(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	cat := c.create("/api/v1/categories", `{"name":"Food"}`)
	tx := c.seedTransaction(storage.TransactionView{Amount: mustMoney("-5.00")})

	c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+tx.String(), `{"category_id":"`+cat+`"}`)

	rec := c.expect(http.StatusConflict, "DELETE", "/api/v1/categories/"+cat, "")
	if got := errorCode(t, rec); got != "conflict" {
		t.Errorf("code = %q, want conflict", got)
	}

	c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+tx.String(), `{"category_id":null}`)
	c.expect(http.StatusNoContent, "DELETE", "/api/v1/categories/"+cat, "")
}

func TestTags(t *testing.T) {
	t.Parallel()

	c := newClient(t)

	id := c.create("/api/v1/tags", `{"name":"summer"}`)

	if got := errorCode(t, c.expect(http.StatusConflict, "POST", "/api/v1/tags", `{"name":"summer"}`)); got != "conflict" {
		t.Errorf("duplicate code = %q", got)
	}

	c.expect(http.StatusBadRequest, "POST", "/api/v1/tags", `{"name":""}`)

	var list struct {
		Items []struct{ Name string } `json:"items"`
	}

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/tags", ""), &list)

	if len(list.Items) != 1 || list.Items[0].Name != "summer" {
		t.Errorf("list = %+v", list)
	}

	c.expect(http.StatusNoContent, "DELETE", "/api/v1/tags/"+id, "")
	c.expect(http.StatusNotFound, "DELETE", "/api/v1/tags/"+id, "")
}

func TestProjects(t *testing.T) {
	t.Parallel()

	c := newClient(t)

	id := c.create("/api/v1/projects", `{"name":"Holiday","budget":"500","currency":"EUR"}`)

	var p struct {
		Budget    *string `json:"budget"`
		TotalCost string  `json:"total_cost"`
		Archived  bool    `json:"archived"`
	}

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/projects/"+id, ""), &p)

	if p.Budget == nil || *p.Budget != "500.00" || p.TotalCost != "0.00" || p.Archived {
		t.Errorf("project = %+v", p)
	}

	decodeInto(t, c.expect(http.StatusOK, "PATCH", "/api/v1/projects/"+id, `{"budget":null,"archived":true}`), &p)

	if p.Budget != nil || !p.Archived {
		t.Errorf("after patch = %+v", p)
	}

	for name, body := range map[string]string{
		"no currency":      `{"name":"x"}`,
		"lower currency":   `{"name":"x","currency":"eur"}`,
		"negative budget":  `{"name":"x","currency":"EUR","budget":"-1"}`,
		"budget not a sum": `{"name":"x","currency":"EUR","budget":"12,50"}`,
		"float budget":     `{"name":"x","currency":"EUR","budget":12.5}`,
	} {
		if rec := c.do("POST", "/api/v1/projects", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400, body %s", name, rec.Code, rec.Body)
		}
	}

	c.expect(http.StatusNoContent, "DELETE", "/api/v1/projects/"+id, "")
	c.expect(http.StatusNotFound, "GET", "/api/v1/projects/"+id, "")
}

func TestRules(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	cat := c.create("/api/v1/categories", `{"name":"Groceries"}`)

	id := c.create("/api/v1/rules", `{"match":{"creditor":"Fixture Market","min_amount":"-200"},"category_id":"`+cat+`","priority":5}`)

	var rule struct {
		Match struct {
			Creditor  string  `json:"creditor"`
			MinAmount *string `json:"min_amount"`
		} `json:"match"`
		Priority int `json:"priority"`
	}

	decodeInto(t, c.expect(http.StatusOK, "PATCH", "/api/v1/rules/"+id, `{"priority":1}`), &rule)

	if rule.Priority != 1 || rule.Match.Creditor != "Fixture Market" || rule.Match.MinAmount == nil || *rule.Match.MinAmount != "-200.00" {
		t.Errorf("rule = %+v", rule)
	}

	tests := []struct {
		name string
		body string
	}{
		{"empty match", `{"match":{},"category_id":"` + cat + `"}`},
		{"no match", `{"category_id":"` + cat + `"}`},
		{"sets nothing", `{"match":{"creditor":"x"}}`},
		{"unknown match field", `{"match":{"colour":"x"},"category_id":"` + cat + `"}`},
		{"unknown category", `{"match":{"creditor":"x"},"category_id":"` + uuid.NewString() + `"}`},
		{"bad tax year", `{"match":{"creditor":"x"},"tax_flag":{"tax_year":26}}`},
		{"unknown tax flag field", `{"match":{"creditor":"x"},"tax_flag":{"tax_year":2026,"x":1}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := c.do("POST", "/api/v1/rules", tt.body); rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400, body %s", rec.Code, rec.Body)
			}
		})
	}

	// A patch may not leave the rule without a match.
	c.expect(http.StatusBadRequest, "PATCH", "/api/v1/rules/"+id, `{"match":{}}`)
	c.expect(http.StatusNoContent, "DELETE", "/api/v1/rules/"+id, "")
	c.expect(http.StatusNotFound, "PATCH", "/api/v1/rules/"+id, `{"priority":2}`)
}

func TestRules_apply(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	food := c.create("/api/v1/categories", `{"name":"Food"}`)
	manual := c.create("/api/v1/categories", `{"name":"Manual"}`)

	c.create("/api/v1/rules", `{"match":{"creditor":"fixture market"},"category_id":"`+food+`"}`)
	only := c.create("/api/v1/rules", `{"match":{"remittance_contains":"deductible"},"tax_flag":{"tax_year":2026,"note":"fixture"}}`)

	plain := c.seedTransaction(storage.TransactionView{Amount: mustMoney("-12.00"), Creditor: "Fixture Market", Remittance: "weekly deductible"})
	chosen := c.seedTransaction(storage.TransactionView{Amount: mustMoney("-9.00"), Creditor: "Fixture Market"})
	other := c.seedTransaction(storage.TransactionView{Amount: mustMoney("-1.00"), Creditor: "Somebody Else"})

	// The user picked a category by hand, so no rule may change it.
	c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+chosen.String(), `{"category_id":"`+manual+`"}`)

	var res struct {
		Updated int `json:"updated"`
	}

	decodeInto(t, c.expect(http.StatusOK, "POST", "/api/v1/rules/apply", `{"rule_id":"`+only+`"}`), &res)

	if res.Updated != 1 {
		t.Errorf("one rule updated %d, want 1", res.Updated)
	}

	// An empty body runs every rule.
	decodeInto(t, c.expect(http.StatusOK, "POST", "/api/v1/rules/apply", ""), &res)

	if res.Updated != 1 {
		t.Errorf("all rules updated %d, want 1 (the category of the first)", res.Updated)
	}

	// A second run finds nothing to do.
	decodeInto(t, c.expect(http.StatusOK, "POST", "/api/v1/rules/apply", `{}`), &res)

	if res.Updated != 0 {
		t.Errorf("repeat updated %d, want 0", res.Updated)
	}

	check := func(id uuid.UUID, wantCat string, wantFlag bool) {
		t.Helper()

		var tx struct {
			CategoryID *string `json:"category_id"`
			TaxFlag    *struct {
				TaxYear int `json:"tax_year"`
			} `json:"tax_flag"`
		}

		decodeInto(t, c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+id.String(), `{}`), &tx)

		if (tx.CategoryID == nil) != (wantCat == "") || (tx.CategoryID != nil && *tx.CategoryID != wantCat) {
			t.Errorf("category of %s = %v, want %q", id, tx.CategoryID, wantCat)
		}

		if (tx.TaxFlag != nil) != wantFlag {
			t.Errorf("tax flag of %s = %v, want set %v", id, tx.TaxFlag, wantFlag)
		}
	}

	check(plain, food, true)
	check(chosen, manual, false)
	check(other, "", false)

	c.expect(http.StatusNotFound, "POST", "/api/v1/rules/apply", `{"rule_id":"`+uuid.NewString()+`"}`)
	c.expect(http.StatusBadRequest, "POST", "/api/v1/rules/apply", `{"rule":"x"}`)
	c.expect(http.StatusBadRequest, "POST", "/api/v1/rules/apply", `{"rule_id":"not-a-uuid"}`)
}

func TestPatchTransaction(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	cat := c.create("/api/v1/categories", `{"name":"Travel"}`)
	project := c.create("/api/v1/projects", `{"name":"Holiday","currency":"EUR"}`)
	tag := c.create("/api/v1/tags", `{"name":"summer"}`)
	id := c.seedTransaction(storage.TransactionView{Amount: mustMoney("-100.00"), Creditor: "Fixture Travel"}).String()

	type txBody struct {
		Amount       string   `json:"amount"`
		CategoryID   *string  `json:"category_id"`
		ProjectID    *string  `json:"project_id"`
		ManualFields []string `json:"manual_fields"`
		TagIDs       []string `json:"tag_ids"`
		TaxFlag      *struct {
			TaxYear int    `json:"tax_year"`
			Note    string `json:"note"`
		} `json:"tax_flag"`
	}

	var tx txBody

	decodeInto(t, c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+id,
		`{"category_id":"`+cat+`","project_id":"`+project+`","tax_flag":{"tax_year":2026,"note":"fixture"},"tag_ids":["`+tag+`"]}`), &tx)

	if tx.CategoryID == nil || *tx.CategoryID != cat || tx.ProjectID == nil || tx.TaxFlag == nil || tx.TaxFlag.TaxYear != 2026 ||
		len(tx.TagIDs) != 1 || strings.Join(tx.ManualFields, ",") != "category_id,project_id,tax_flag" || tx.Amount != "-100.00" {
		t.Errorf("patched = %+v", tx)
	}

	// An absent key leaves the field alone, null clears it.
	tx = txBody{}
	decodeInto(t, c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+id, `{"project_id":null,"tag_ids":[]}`), &tx)

	if tx.ProjectID != nil || tx.CategoryID == nil || tx.TaxFlag == nil || tx.TagIDs == nil || len(tx.TagIDs) != 0 ||
		strings.Join(tx.ManualFields, ",") != "category_id,tax_flag" {
		t.Errorf("after clear = %+v", tx)
	}

	tests := []struct {
		name   string
		path   string
		body   string
		status int
	}{
		{"unknown category", id, `{"category_id":"` + uuid.NewString() + `"}`, http.StatusBadRequest},
		{"unknown project", id, `{"project_id":"` + uuid.NewString() + `"}`, http.StatusBadRequest},
		{"unknown tag", id, `{"tag_ids":["` + uuid.NewString() + `"]}`, http.StatusBadRequest},
		{"bad tax year", id, `{"tax_flag":{"tax_year":0}}`, http.StatusBadRequest},
		{"unknown field", id, `{"amount":"1.00"}`, http.StatusBadRequest},
		{"category id not a uuid", id, `{"category_id":"x"}`, http.StatusBadRequest},
		{"tag ids not a list", id, `{"tag_ids":"x"}`, http.StatusBadRequest},
		{"no such transaction", uuid.NewString(), `{"category_id":null}`, http.StatusNotFound},
		{"malformed id", "2026", `{"category_id":null}`, http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := c.do("PATCH", "/api/v1/transactions/"+tt.path, tt.body); rec.Code != tt.status {
				t.Errorf("status = %d, want %d, body %s", rec.Code, tt.status, rec.Body)
			}
		})
	}

	// A refused patch changed nothing.
	tx = txBody{}
	decodeInto(t, c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+id, `{}`), &tx)

	if tx.CategoryID == nil || *tx.CategoryID != cat {
		t.Errorf("a refused patch changed the transaction: %+v", tx)
	}
}

func TestTax(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	booked := time.Date(2026, time.March, 4, 0, 0, 0, 0, time.UTC)

	flagged := storage.TransactionView{Amount: mustMoney("-1234.5"), BookingDate: &booked}
	flagged.Creditor = `Fixture "Quoted", Inc`
	flagged.Remittance = "line one\nline two"
	flagged.TaxFlag = &storage.TaxFlag{TaxYear: 2026, Note: "=1+1"}
	c.seedTransaction(flagged)
	c.seedTransaction(storage.TransactionView{Amount: mustMoney("-3.00"), Creditor: "Other Year", TaxFlag: &storage.TaxFlag{TaxYear: 2025}})
	c.seedTransaction(storage.TransactionView{Amount: mustMoney("-4.00"), Creditor: "Not Flagged"})

	var list struct {
		Items []struct {
			Creditor string `json:"creditor"`
		} `json:"items"`
	}

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/tax/2026", ""), &list)

	if len(list.Items) != 1 {
		t.Fatalf("list = %+v", list)
	}

	rec := c.expect(http.StatusOK, "GET", "/api/v1/tax/2026/export", "")

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("content type = %q", ct)
	}

	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil {
		t.Fatalf("export is not CSV: %v", err)
	}

	if len(rows) != 2 || rows[0][0] != "id" {
		t.Fatalf("rows = %q", rows)
	}

	row := rows[1]
	if row[1] != "2026-03-04" || row[2] != `Fixture "Quoted", Inc` || row[4] != "line one\nline two" ||
		row[5] != "-1234.50" || row[6] != "EUR" || row[7] != "2026" || row[8] != "'=1+1" {
		t.Errorf("row = %q", row)
	}

	c.expect(http.StatusBadRequest, "GET", "/api/v1/tax/20x6", "")
	c.expect(http.StatusBadRequest, "GET", "/api/v1/tax/20x6/export", "")

	empty := c.expect(http.StatusOK, "GET", "/api/v1/tax/2030/export", "")
	if rows, _ := csv.NewReader(empty.Body).ReadAll(); len(rows) != 1 {
		t.Errorf("empty export = %q, want only the header", rows)
	}
}

func (c *client) seedEntry(date time.Time, amount, creditor, share string) {
	c.t.Helper()

	c.store.ledger.entries = append(c.store.ledger.entries, storage.StatEntry{
		Date: date, Amount: mustMoney(amount), Currency: "EUR", Creditor: creditor, SharePercent: mustMoney(share),
	})
}

func TestStats(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }

	c.seedEntry(day(time.May, 1), "2000.00", "Fixture Employer", "100")
	c.seedEntry(day(time.May, 10), "-80.00", "Fixture Market", "100")
	c.seedEntry(day(time.May, 11), "-60.00", "Fixture Shared", "50")
	c.seedEntry(day(time.June, 1), "2100.00", "Fixture Employer", "100")

	type leftover struct {
		Month      string `json:"month"`
		Currency   string `json:"currency"`
		Income     string `json:"income"`
		FixedCosts string `json:"fixed_costs"`
		Spent      string `json:"spent"`
		Leftover   string `json:"leftover"`
	}

	var l leftover

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/stats/leftover?month=2026-05", ""), &l)

	if l != (leftover{"2026-05", "EUR", "2000.00", "0.00", "110.00", "1890.00"}) {
		t.Errorf("leftover = %+v", l)
	}

	var trend struct {
		Items []leftover `json:"items"`
	}

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/stats/trend?from=2026-05&to=2026-06", ""), &trend)

	if len(trend.Items) != 2 || trend.Items[1].Leftover != "2100.00" {
		t.Errorf("trend = %+v", trend)
	}

	var cats struct {
		Items []struct {
			CategoryID *string `json:"category_id"`
			Amount     string  `json:"amount"`
		} `json:"items"`
	}

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/stats/categories?from=2026-05&to=2026-05", ""), &cats)

	if len(cats.Items) != 1 || cats.Items[0].CategoryID != nil || cats.Items[0].Amount != "110.00" {
		t.Errorf("categories = %+v", cats)
	}

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/stats/categories?from=2026-05-10&to=2026-05-10", ""), &cats)

	if len(cats.Items) != 1 || cats.Items[0].Amount != "80.00" {
		t.Errorf("one day = %+v", cats)
	}

	var subs struct {
		Items []any `json:"items"`
	}

	decodeInto(t, c.expect(http.StatusOK, "GET", "/api/v1/stats/subscriptions", ""), &subs)

	if subs.Items == nil || len(subs.Items) != 0 {
		t.Errorf("subscriptions = %+v, want an empty list", subs)
	}
}

func TestStats_badParameters(t *testing.T) {
	t.Parallel()

	c := newClient(t)

	for _, path := range []string{
		"/api/v1/stats/leftover",
		"/api/v1/stats/leftover?month=2026-13",
		"/api/v1/stats/leftover?month=2026-5-1",
		"/api/v1/stats/trend?from=2026-05",
		"/api/v1/stats/trend?from=2026-06&to=2026-05",
		"/api/v1/stats/trend?from=2020-01&to=2030-01",
		"/api/v1/stats/categories?from=2026-05",
		"/api/v1/stats/categories?from=yesterday&to=today",
		"/api/v1/stats/categories?from=2026-06-02&to=2026-06-01",
	} {
		rec := c.do("GET", path, "")
		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "invalid_argument" {
			t.Errorf("GET %s = %d %s, want 400 invalid_argument", path, rec.Code, rec.Body)
		}
	}
}
