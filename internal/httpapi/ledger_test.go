// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	ledgersync "github.com/ostendorf-cloud/fintrack/internal/sync"
)

// ledgerClient is a logged in caller of one handler.
type ledgerClient struct {
	t       *testing.T
	store   *fakeStore
	h       http.Handler
	syncer  *ledgersync.Service
	cookies []*http.Cookie
	header  http.Header
}

func newLedgerClient(t *testing.T) *ledgerClient {
	t.Helper()

	store := &fakeStore{onLedger: true}
	h, syncer := buildHandlers(t, 100, 1000, store)
	store.SetRefs(store.refs())
	cookies := login(t, h.Public)

	me := do(h.Public, "GET", "/api/v1/me", "", cookies, nil)

	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	return &ledgerClient{t: t, store: store, h: h.Public, syncer: syncer, cookies: cookies, header: http.Header{"X-Csrf-Token": {body.CSRFToken}}}
}

// call sends a JSON request and returns the recorder.
func (c *ledgerClient) call(method, path, body string) *httptest.ResponseRecorder {
	c.t.Helper()

	return do(c.h, method, path, body, c.cookies, c.header)
}

// expect sends a request, checks the status and decodes the JSON answer.
func (c *ledgerClient) expect(status int, method, path, body string) map[string]any {
	c.t.Helper()

	rec := c.call(method, path, body)
	if rec.Code != status {
		c.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, status, rec.Body)
	}

	if rec.Body.Len() == 0 {
		return nil
	}

	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		c.t.Fatalf("%s %s: answer is not JSON: %v", method, path, err)
	}

	return out
}

func (c *ledgerClient) wait() {
	c.t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := c.syncer.Wait(ctx); err != nil {
		c.t.Fatalf("wait for sync: %v", err)
	}
}

func id(t *testing.T, m map[string]any) string {
	t.Helper()

	s, ok := m["id"].(string)
	if !ok || s == "" {
		t.Fatalf("answer has no id: %v", m)
	}

	return s
}

// obj asserts that v is a JSON object.
func obj(t *testing.T, v any) map[string]any {
	t.Helper()

	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%v is not an object", v)
	}

	return m
}

// str asserts that v is a JSON string.
func str(t *testing.T, v any) string {
	t.Helper()

	s, ok := v.(string)
	if !ok {
		t.Fatalf("%v is not a string", v)
	}

	return s
}

func items(t *testing.T, m map[string]any) []any {
	t.Helper()

	l, ok := m["items"].([]any)
	if !ok {
		t.Fatalf("answer has no items: %v", m)
	}

	return l
}

func (c *ledgerClient) connection(kind string) string {
	c.t.Helper()

	return id(c.t, c.expect(http.StatusCreated, "POST", "/api/v1/provider-connections", `{"kind":"`+kind+`","name":"Demo"}`))
}

func (c *ledgerClient) account(connection, kind string) string {
	c.t.Helper()

	body := `{"connection_id":"` + connection + `","name":"Wallet","currency":"EUR","kind":"` + kind + `"}`

	return id(c.t, c.expect(http.StatusCreated, "POST", "/api/v1/accounts", body))
}

// upload sends a multipart import request.
func (c *ledgerClient) upload(path string, fields map[string]string, file string) *httptest.ResponseRecorder {
	c.t.Helper()

	var body bytes.Buffer

	mw := multipart.NewWriter(&body)

	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			c.t.Fatal(err)
		}
	}

	if file != "" {
		fw, err := mw.CreateFormFile("file", "statement.csv")
		if err != nil {
			c.t.Fatal(err)
		}

		if _, err := fw.Write([]byte(file)); err != nil {
			c.t.Fatal(err)
		}
	}

	if err := mw.Close(); err != nil {
		c.t.Fatal(err)
	}

	req := httptest.NewRequestWithContext(context.Background(), "POST", path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}

	for k, v := range c.header {
		req.Header[k] = v
	}

	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)

	return rec
}

func TestConnections(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)

	for name, body := range map[string]string{
		"unknown kind": `{"kind":"bitcoin","name":"x"}`,
		"empty name":   `{"kind":"manual","name":" "}`,
		"unknown key":  `{"kind":"manual","name":"x","status":"active"}`,
	} {
		if rec := c.call("POST", "/api/v1/provider-connections", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", name, rec.Code)
		}
	}

	conn := c.connection("manual")

	got := c.expect(http.StatusOK, "GET", "/api/v1/provider-connections/"+conn, "")
	if got["kind"] != "manual" || got["status"] != "active" || got["consent_expires_at"] != nil {
		t.Errorf("connection = %v", got)
	}

	if n := len(items(t, c.expect(http.StatusOK, "GET", "/api/v1/provider-connections", ""))); n != 1 {
		t.Errorf("list has %d connections, want 1", n)
	}

	c.expect(http.StatusNoContent, "DELETE", "/api/v1/provider-connections/"+conn, "")
	c.expect(http.StatusNotFound, "GET", "/api/v1/provider-connections/"+conn, "")
	c.expect(http.StatusNotFound, "GET", "/api/v1/provider-connections/not-a-uuid", "")
}

func TestSync_providerRetryHint(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)
	conn := c.connection("mock")

	// The route and the service share the clock of the test, which is the wall clock.
	until := time.Now().Add(time.Hour)

	err := c.store.WithTenant(context.Background(), c.store.users[userEmail].TenantID, func(ctx context.Context) error {
		id, err := uuid.Parse(conn)
		if err != nil {
			return err
		}

		_, err = c.store.Connections().SetRetryNotBefore(ctx, id, until)

		return err
	})
	if err != nil {
		t.Fatalf("SetRetryNotBefore: %v", err)
	}

	rec := c.call("POST", "/api/v1/provider-connections/"+conn+"/sync", "")
	if rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "rate_limited" {
		t.Fatalf("sync = %d %s, want 429 rate_limited", rec.Code, rec.Body)
	}

	secs, err := strconv.Atoi(rec.Header().Get("Retry-After"))
	if err != nil || secs < 3590 || secs > 3601 {
		t.Errorf("Retry-After = %q, want about 3600 seconds", rec.Header().Get("Retry-After"))
	}
}

func TestSync(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)

	if rec := c.call("POST", "/api/v1/provider-connections/"+c.connection("manual")+"/sync", ""); rec.Code != http.StatusConflict {
		t.Errorf("sync of a manual connection = %d, want 409", rec.Code)
	}

	conn := c.connection("mock")
	path := "/api/v1/provider-connections/" + conn + "/sync"

	for i := range ledgersync.MaxRuns {
		got := c.expect(http.StatusAccepted, "POST", path, "")
		if got["id"] != conn {
			t.Fatalf("run %d answered %v", i, got)
		}

		c.wait()
	}

	rec := c.call("POST", path, "")
	if rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "rate_limited" || rec.Header().Get("Retry-After") == "" {
		t.Errorf("fifth sync = %d %s, retry-after %q", rec.Code, rec.Body, rec.Header().Get("Retry-After"))
	}

	got := c.expect(http.StatusOK, "GET", "/api/v1/provider-connections/"+conn, "")
	if got["last_synced_at"] == nil || got["consent_expires_at"] == nil {
		t.Errorf("connection after sync = %v", got)
	}

	if n := len(items(t, c.expect(http.StatusOK, "GET", "/api/v1/accounts", ""))); n == 0 {
		t.Error("sync created no account")
	}

	txs := c.expect(http.StatusOK, "GET", "/api/v1/transactions?limit=500", "")
	if len(items(t, txs)) == 0 {
		t.Fatal("sync stored no transaction")
	}

	for _, it := range items(t, txs) {
		row := obj(t, it)
		if _, leaked := row["raw"]; leaked || row["source"] != "provider" {
			t.Errorf("transaction = %v", row)
		}
	}
}

const csvFile = "booking_date,amount,currency,creditor,remittance\n" +
	"2026-11-03,-12.50,EUR,Bakery Example,Bread\n" +
	"2026-11-04,1200.00,EUR,,Invented refund\n"

func TestImport(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)
	conn := c.connection("file_import")
	path := "/api/v1/provider-connections/" + conn + "/import"
	acc := c.account(conn, "checking")

	rec := c.upload(path, map[string]string{"account_id": acc}, csvFile)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"imported":2,"skipped":0}` {
		t.Fatalf("import = %d %s", rec.Code, rec.Body)
	}

	rec = c.upload(path, map[string]string{"account_id": acc}, csvFile)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"imported":0,"skipped":2}` {
		t.Errorf("second import = %d %s", rec.Code, rec.Body)
	}

	tests := []struct {
		name   string
		path   string
		fields map[string]string
		file   string
		status int
		code   string
	}{
		{"no account for a csv", path, nil, csvFile, http.StatusBadRequest, "invalid_argument"},
		{"no file", path, map[string]string{"account_id": acc}, "", http.StatusBadRequest, "invalid_argument"},
		{"not a statement", path, map[string]string{"account_id": acc}, "nothing useful\n", http.StatusBadRequest, "invalid_argument"},
		{"bad account id", path, map[string]string{"account_id": "x"}, csvFile, http.StatusBadRequest, "invalid_argument"},
		{"unknown account", path, map[string]string{"account_id": "6f1c2d4e-0000-4000-8000-000000000001"}, csvFile, http.StatusNotFound, "not_found"},
		{"wrong kind", "/api/v1/provider-connections/" + c.connection("manual") + "/import", map[string]string{"account_id": acc}, csvFile, http.StatusConflict, "conflict"},
		{"file over the limit", path, map[string]string{"account_id": acc}, strings.Repeat("a", 10<<20+1), http.StatusRequestEntityTooLarge, "payload_too_large"},
	}

	for _, tt := range tests {
		rec := c.upload(tt.path, tt.fields, tt.file)
		if rec.Code != tt.status || errorCode(t, rec) != tt.code {
			t.Errorf("%s = %d %s, want %d %s", tt.name, rec.Code, rec.Body, tt.status, tt.code)
		}
	}
}

func TestAccountsAndBalances(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)
	manual := c.connection("manual")
	acc := c.account(manual, "cash")

	got := c.expect(http.StatusOK, "GET", "/api/v1/accounts/"+acc, "")
	if got["share_percent"] != "100.00" || got["archived"] != false || got["connection_id"] != manual {
		t.Errorf("account = %v", got)
	}

	for name, body := range map[string]string{
		"share too small":   `{"connection_id":"` + manual + `","name":"a","currency":"EUR","kind":"cash","share_percent":"0"}`,
		"share too large":   `{"connection_id":"` + manual + `","name":"a","currency":"EUR","kind":"cash","share_percent":"100.01"}`,
		"share not decimal": `{"connection_id":"` + manual + `","name":"a","currency":"EUR","kind":"cash","share_percent":"1e2"}`,
		"unknown kind":      `{"connection_id":"` + manual + `","name":"a","currency":"EUR","kind":"gold"}`,
		"bad currency":      `{"connection_id":"` + manual + `","name":"a","currency":"euro","kind":"cash"}`,
	} {
		if rec := c.call("POST", "/api/v1/accounts", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", name, rec.Code)
		}
	}

	mock := c.connection("mock")

	rec := c.call("POST", "/api/v1/accounts", `{"connection_id":"`+mock+`","name":"a","currency":"EUR","kind":"cash"}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("account on a mock connection = %d, want 409", rec.Code)
	}

	rec = c.call("POST", "/api/v1/accounts", `{"connection_id":"6f1c2d4e-0000-4000-8000-000000000001","name":"a","currency":"EUR","kind":"cash"}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("account on an unknown connection = %d, want 404", rec.Code)
	}

	patched := c.expect(http.StatusOK, "PATCH", "/api/v1/accounts/"+acc, `{"name":"Cash box","share_percent":"50","archived":true}`)
	if patched["name"] != "Cash box" || patched["share_percent"] != "50.00" || patched["archived"] != true {
		t.Errorf("patched account = %v", patched)
	}

	if rec := c.call("PATCH", "/api/v1/accounts/"+acc, `{"share_percent":"101"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("patch with a share of 101 = %d, want 400", rec.Code)
	}

	balances := "/api/v1/accounts/" + acc + "/balances"

	created := c.expect(http.StatusCreated, "POST", balances, `{"amount":"20","currency":"EUR","as_of":"2026-11-01"}`)
	if created["amount"] != "20.00" || created["source"] != "manual" || created["as_of"] != "2026-11-01" {
		t.Errorf("balance = %v", created)
	}

	if rec := c.call("POST", balances, `{"amount":"21","currency":"EUR","as_of":"2026-11-01"}`); rec.Code != http.StatusConflict {
		t.Errorf("second balance of one day = %d, want 409", rec.Code)
	}

	if rec := c.call("POST", balances, `{"amount":"1.5x","currency":"EUR","as_of":"2026-11-02"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("balance with a bad amount = %d, want 400", rec.Code)
	}

	c.expect(http.StatusCreated, "POST", balances, `{"amount":"35.50","currency":"EUR","as_of":"2026-11-10"}`)

	if n := len(items(t, c.expect(http.StatusOK, "GET", balances+"?from=2026-11-05", ""))); n != 1 {
		t.Errorf("balances from 2026-11-05 = %d, want 1", n)
	}

	if rec := c.call("GET", balances+"?from=yesterday", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("balances with a bad date = %d, want 400", rec.Code)
	}

	// The balances of a provider account are read only.
	c.expect(http.StatusAccepted, "POST", "/api/v1/provider-connections/"+mock+"/sync", "")
	c.wait()

	var providerAcc string

	for _, it := range items(t, c.expect(http.StatusOK, "GET", "/api/v1/accounts", "")) {
		if row := obj(t, it); row["connection_id"] == mock {
			providerAcc = str(t, row["id"])
		}
	}

	if providerAcc == "" {
		t.Fatal("the mock sync created no account")
	}

	rec = c.call("POST", "/api/v1/accounts/"+providerAcc+"/balances", `{"amount":"1","currency":"EUR","as_of":"2026-11-02"}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("manual balance on a provider account = %d, want 409", rec.Code)
	}
}

func TestBalanceOnlyAsksWhichTransaction(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)
	acc := c.account(c.connection("balance_only"), "savings")
	balances := "/api/v1/accounts/" + acc + "/balances"

	c.expect(http.StatusCreated, "POST", balances, `{"amount":"100","currency":"EUR","as_of":"2026-11-01"}`)
	c.expect(http.StatusCreated, "POST", balances, `{"amount":"160","currency":"EUR","as_of":"2026-11-10"}`)

	explained := func() []any { return items(t, c.expect(http.StatusOK, "GET", balances, "")) }

	rows := explained()
	if _, ok := obj(t, rows[0])["unexplained"]; ok {
		t.Error("the first balance has a change")
	}

	if got := obj(t, rows[1])["unexplained"]; got != "60.00" {
		t.Errorf("unexplained = %v, want 60.00", got)
	}

	c.expect(http.StatusCreated, "POST", "/api/v1/accounts/"+acc+"/transactions",
		`{"amount":"60","currency":"EUR","booking_date":"2026-11-05","remittance":"Invented gift"}`)

	if got := obj(t, explained()[1])["unexplained"]; got != "0.00" {
		t.Errorf("unexplained after the entry = %v, want 0.00", got)
	}
}

func TestTransactions(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)
	acc := c.account(c.connection("manual"), "cash")
	create := "/api/v1/accounts/" + acc + "/transactions"

	first := c.expect(http.StatusCreated, "POST", create,
		`{"amount":"-12.5","booking_date":"2026-11-03","creditor":"Bakery Example","remittance":"Bread"}`)
	if first["source"] != "manual" || first["status"] != "booked" || first["currency"] != "EUR" ||
		first["amount"] != "-12.50" || first["booking_date"] != "2026-11-03" || first["value_date"] != nil {
		t.Errorf("created transaction = %v", first)
	}

	c.expect(http.StatusCreated, "POST", create, `{"amount":"1200","booking_date":"2026-11-04","debtor":"Employer Example","status":"pending"}`)
	c.expect(http.StatusCreated, "POST", create, `{"amount":"-3","booking_date":"2026-11-05","creditor":"Kiosk"}`)

	for name, body := range map[string]string{
		"no date":            `{"amount":"1"}`,
		"bad amount":         `{"amount":"abc","booking_date":"2026-11-03"}`,
		"bad status":         `{"amount":"1","booking_date":"2026-11-03","status":"done"}`,
		"unknown field":      `{"amount":"1","booking_date":"2026-11-03","source":"provider"}`,
		"float amount":       `{"amount":1.5,"booking_date":"2026-11-03"}`,
		"bad currency":       `{"amount":"1","booking_date":"2026-11-03","currency":"eur"}`,
		"bad booking date":   `{"amount":"1","booking_date":"03.11.2026"}`,
		"creditor too large": `{"amount":"1","booking_date":"2026-11-03","creditor":"` + strings.Repeat("x", 1001) + `"}`,
	} {
		if rec := c.call("POST", create, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", name, rec.Code)
		}
	}

	filters := []struct {
		query string
		want  int
	}{
		{"", 3},
		{"?status=pending", 1},
		{"?from=2026-11-04", 2},
		{"?to=2026-11-03", 1},
		{"?min_amount=0", 1},
		{"?max_amount=-5", 1},
		{"?q=bakery", 1},
		{"?q=employer", 1},
		{"?account_id=" + acc, 3},
		{"?account_id=6f1c2d4e-0000-4000-8000-000000000001", 0},
		{"?tax_flag=true", 0},
	}

	for _, f := range filters {
		if got := len(items(t, c.expect(http.StatusOK, "GET", "/api/v1/transactions"+f.query, ""))); got != f.want {
			t.Errorf("filter %q returned %d rows, want %d", f.query, got, f.want)
		}
	}

	for _, bad := range []string{"?status=done", "?from=x", "?min_amount=a", "?tax_flag=maybe", "?account_id=x", "?limit=0", "?limit=501", "?cursor=zzz"} {
		if rec := c.call("GET", "/api/v1/transactions"+bad, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %q = %d, want 400", bad, rec.Code)
		}
	}

	// Paging walks newest first and ends without a cursor.
	var dates []string

	cursor := ""

	for range 5 {
		page := c.expect(http.StatusOK, "GET", "/api/v1/transactions?limit=2&cursor="+cursor, "")
		for _, it := range items(t, page) {
			dates = append(dates, str(t, obj(t, it)["booking_date"]))
		}

		next, _ := page["next_cursor"].(string)
		if next == "" {
			break
		}

		cursor = next
	}

	if strings.Join(dates, ",") != "2026-11-05,2026-11-04,2026-11-03" {
		t.Errorf("paged dates = %v", dates)
	}

	one := id(t, first)

	if got := c.expect(http.StatusOK, "GET", "/api/v1/transactions/"+one, ""); got["creditor"] != "Bakery Example" || got["tag_ids"] == nil {
		t.Errorf("transaction = %v", got)
	}

	patched := c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+one, `{"amount":"-13","creditor":"Bakery Two","status":"pending","value_date":"2026-11-04"}`)
	if patched["amount"] != "-13.00" || patched["creditor"] != "Bakery Two" || patched["status"] != "pending" || patched["value_date"] != "2026-11-04" {
		t.Errorf("patched transaction = %v", patched)
	}

	for _, body := range []string{`{"amount":"x"}`, `{"status":"done"}`, `{"booking_date":"x"}`, `{"source":"provider"}`} {
		if rec := c.call("PATCH", "/api/v1/transactions/"+one, body); rec.Code != http.StatusBadRequest {
			t.Errorf("PATCH %s = %d, want 400", body, rec.Code)
		}
	}

	c.expect(http.StatusNoContent, "DELETE", "/api/v1/transactions/"+one, "")
	c.expect(http.StatusNotFound, "GET", "/api/v1/transactions/"+one, "")
	c.expect(http.StatusNotFound, "DELETE", "/api/v1/transactions/"+one, "")
	c.expect(http.StatusNotFound, "POST", "/api/v1/accounts/6f1c2d4e-0000-4000-8000-000000000001/transactions", `{"amount":"1","booking_date":"2026-11-03"}`)
}

func TestTransactionClassification(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)
	acc := c.account(c.connection("manual"), "cash")
	create := "/api/v1/accounts/" + acc + "/transactions"

	category := id(t, c.expect(http.StatusCreated, "POST", "/api/v1/categories", `{"name":"Food"}`))
	project := id(t, c.expect(http.StatusCreated, "POST", "/api/v1/projects", `{"name":"Move","currency":"EUR"}`))
	tag := id(t, c.expect(http.StatusCreated, "POST", "/api/v1/tags", `{"name":"shared"}`))

	got := c.expect(http.StatusCreated, "POST", create, `{"amount":"-4","booking_date":"2026-11-03","category_id":"`+category+
		`","project_id":"`+project+`","tax_flag":{"tax_year":2026,"note":"receipt"},"tag_ids":["`+tag+`"]}`)
	if got["category_id"] != category || got["project_id"] != project || got["amount"] != "-4.00" {
		t.Errorf("created = %v", got)
	}

	if flag, _ := got["tax_flag"].(map[string]any); flag["tax_year"] != float64(2026) || flag["note"] != "receipt" {
		t.Errorf("tax flag = %v", got["tax_flag"])
	}

	if tags, _ := got["tag_ids"].([]any); len(tags) != 1 || tags[0] != tag {
		t.Errorf("tags = %v", got["tag_ids"])
	}

	fields, _ := got["manual_fields"].([]any)
	if len(fields) != 3 {
		t.Errorf("manual fields = %v", got["manual_fields"])
	}

	plain := id(t, c.expect(http.StatusCreated, "POST", create, `{"amount":"-1","booking_date":"2026-11-04"}`))

	byTag := items(t, c.expect(http.StatusOK, "GET", "/api/v1/transactions?tag_id="+tag, ""))
	if len(byTag) != 1 || id(t, obj(t, byTag[0])) != id(t, got) {
		t.Errorf("tag_id filter = %v", byTag)
	}

	if rows := items(t, c.expect(http.StatusOK, "GET", "/api/v1/transactions?category_id="+category, "")); len(rows) != 1 {
		t.Errorf("category filter returned %d rows, want 1", len(rows))
	}

	// One PATCH changes an own field and the classification together.
	patched := c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+plain, `{"creditor":"Kiosk","category_id":"`+category+`","tag_ids":[]}`)
	if patched["creditor"] != "Kiosk" || patched["category_id"] != category {
		t.Errorf("patched = %v", patched)
	}

	cleared := c.expect(http.StatusOK, "PATCH", "/api/v1/transactions/"+plain, `{"category_id":null}`)
	if cleared["category_id"] != nil {
		t.Errorf("cleared = %v", cleared)
	}

	for name, body := range map[string]string{
		"unknown category": `{"category_id":"6f1c2d4e-0000-4000-8000-000000000001"}`,
		"unknown project":  `{"project_id":"6f1c2d4e-0000-4000-8000-000000000001"}`,
		"unknown tag":      `{"tag_ids":["6f1c2d4e-0000-4000-8000-000000000001"]}`,
		"bad tax year":     `{"tax_flag":{"tax_year":0}}`,
	} {
		if rec := c.call("PATCH", "/api/v1/transactions/"+plain, body); rec.Code != http.StatusBadRequest {
			t.Errorf("PATCH %s = %d, want 400", name, rec.Code)
		}
	}

	if rec := c.call("POST", create, `{"amount":"1","booking_date":"2026-11-03","category_id":"6f1c2d4e-0000-4000-8000-000000000001"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("create with an unknown category = %d, want 400", rec.Code)
	}

	if rec := c.call("GET", "/api/v1/transactions?tag_id=x", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("tag_id x = %d, want 400", rec.Code)
	}
}

func TestProviderTransactionsAreReadOnly(t *testing.T) {
	t.Parallel()

	c := newLedgerClient(t)
	mock := c.connection("mock")

	c.expect(http.StatusAccepted, "POST", "/api/v1/provider-connections/"+mock+"/sync", "")
	c.wait()

	rows := items(t, c.expect(http.StatusOK, "GET", "/api/v1/transactions?limit=1", ""))
	if len(rows) != 1 {
		t.Fatal("the mock sync stored no transaction")
	}

	row := obj(t, rows[0])
	one := str(t, row["id"])

	if rec := c.call("DELETE", "/api/v1/transactions/"+one, ""); rec.Code != http.StatusConflict {
		t.Errorf("delete of a provider transaction = %d, want 409", rec.Code)
	}

	if rec := c.call("PATCH", "/api/v1/transactions/"+one, `{"amount":"1"}`); rec.Code != http.StatusConflict {
		t.Errorf("patch of a provider transaction = %d, want 409", rec.Code)
	}

	acc := str(t, row["account_id"])
	if rec := c.call("POST", "/api/v1/accounts/"+acc+"/transactions", `{"amount":"1","booking_date":"2026-11-03"}`); rec.Code != http.StatusConflict {
		t.Errorf("manual entry on a provider account = %d, want 409", rec.Code)
	}
}
