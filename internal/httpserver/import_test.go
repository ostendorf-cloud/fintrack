// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
)

func today() string { return time.Now().UTC().Format(time.DateOnly) }

func ago(days int) string { return time.Now().UTC().AddDate(0, 0, -days).Format(time.DateOnly) }

func change(amount, purpose string) map[string]any {
	return map[string]any{"booking_date": today(), "amount": amount, "counterparty_name": "", "purpose": purpose}
}

func entry(account uuid.UUID, amount, purpose string) map[string]any {
	out := change(amount, purpose)
	out["account_id"] = account
	return out
}

func (p *person) manualAccount(name, kind, balance string) gen.Account {
	p.t.Helper()
	var a gen.Account
	p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": name, "kind": kind, "currency": "EUR", "balance": balance, "date": today()}, http.StatusCreated, &a)
	return a
}

func (p *person) get1(id uuid.UUID) gen.Account {
	p.t.Helper()
	var a gen.Account
	p.get("/v1/accounts/"+id.String(), &a)
	return a
}

// balance is the balance of an account.
func (p *person) balance(id uuid.UUID) string {
	p.t.Helper()
	a := p.get1(id)
	if a.Balance == nil {
		return ""
	}
	return a.Balance.Amount
}

func (p *person) preview(account string, file upload) gen.ImportPreview {
	p.t.Helper()
	var out gen.ImportPreview
	p.do(http.MethodPost, "/v1/accounts/"+account+"/import-preview", file, http.StatusOK, &out)
	return out
}

// commit imports a file with the digest of its preview and the doubtful rows to include.
func (p *person) commit(account string, file upload, include ...int) gen.ImportResult {
	p.t.Helper()
	fields := map[string]string{"digest": p.preview(account, file).Digest}
	for name, value := range file.fields {
		fields[name] = value
	}
	if include != nil {
		raw, err := json.Marshal(include)
		if err != nil {
			p.t.Fatal(err)
		}
		fields["include"] = string(raw)
	}
	var out gen.ImportResult
	p.do(http.MethodPost, "/v1/accounts/"+account+"/imports", upload{file: file.file, fields: fields}, http.StatusCreated, &out)
	return out
}

// importFile imports a file that stores something and returns the import.
func (p *person) importFile(account string, file upload) uuid.UUID {
	p.t.Helper()
	out := p.commit(account, file)
	if out.ImportId == nil {
		p.t.Fatalf("nothing imported, log: %s", p.f.log)
	}
	return *out.ImportId
}

func (p *person) imports(account string) []gen.Import {
	p.t.Helper()
	var list gen.ImportList
	p.get("/v1/accounts/"+account+"/imports", &list)
	return list.Items
}

func (p *person) undo(account string, id uuid.UUID) {
	p.t.Helper()
	p.do(http.MethodDelete, "/v1/accounts/"+account+"/imports/"+id.String(), nil, http.StatusNoContent, nil)
}

func counts(t *testing.T, got gen.ImportPreview, fresh, known, doubtful int) {
	t.Helper()
	want := gen.ImportCounts{New: fresh, Known: known, Doubtful: doubtful, Unreadable: got.Counts.Unreadable}
	if got.Counts != want {
		t.Errorf("counts %+v, want %+v", got.Counts, want)
	}
}

func camtFile(balance string, entries ...[2]string) upload {
	var out strings.Builder
	out.WriteString(`<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.08"><BkToCstmrStmt><Stmt><Acct><Id><IBAN>` + bankstub.CurrentIBAN + `</IBAN></Id></Acct>`)
	fmt.Fprintf(&out, `<Bal><Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp><Amt Ccy="EUR">%s</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>%s</Dt></Dt></Bal>`, balance, ago(5))
	for _, e := range entries {
		amount, debit := strings.CutPrefix(e[1], "-")
		indicator := "CRDT"
		if debit {
			indicator = "DBIT"
		}
		fmt.Fprintf(&out, `<Ntry><Amt Ccy="EUR">%s</Amt><CdtDbtInd>%s</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts><BookgDt><Dt>%s</Dt></BookgDt><AddtlNtryInf>from CAMT</AddtlNtryInf></Ntry>`,
			amount, indicator, e[0])
	}
	out.WriteString(`</Stmt></BkToCstmrStmt></Document>`)
	return upload{file: out.String()}
}

// csvFile is a file with the columns date, amount and purpose.
func csvFile(rows ...[3]string) upload {
	out := "Date,Amount,Purpose\n"
	for _, r := range rows {
		out += strings.Join(r[:], ",") + "\n"
	}
	return upload{file: out}
}

func (p *person) currentAccount() gen.Account {
	p.t.Helper()
	var a gen.Account
	p.do(http.MethodPost, "/v1/accounts", map[string]any{
		"name": "Current", "kind": "current", "currency": "EUR", "iban": bankstub.CurrentIBAN, "balance": "100", "date": today(),
	}, http.StatusCreated, &a)
	return a
}

func TestImportAddsEachRowOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.manualAccount("Card", "card", "10").Id.String()
	two := csvFile([3]string{ago(3), "-1.00", "coffee"}, [3]string{ago(3), "-1.00", "coffee"}, [3]string{"", "1", "footer"})
	got := p.preview(id, two)
	counts(t, got, 2, 0, 0)
	if got.Counts.Unreadable != 1 || got.Unreadable[0].Field != "booking_date" || got.Unreadable[0].Line != 4 || len(got.Sample) != 2 || !got.MappingComplete {
		t.Errorf("preview %+v", got)
	}
	if n := f.count(t, "SELECT count(*) FROM transactions"); n != 0 {
		t.Fatalf("a preview stores %d rows", n)
	}
	if out := p.commit(id, two); out.Inserted != 2 {
		t.Fatalf("inserted %d", out.Inserted)
	}
	counts(t, p.preview(id, two), 0, 2, 0)
	if out := p.commit(id, two); out.Inserted != 0 || out.ImportId != nil {
		t.Errorf("the same file again: %+v", out)
	}
	overlapping := csvFile([3]string{ago(3), "-1.00", "coffee"}, [3]string{ago(20), "-2.00", "older"})
	counts(t, p.preview(id, overlapping), 1, 1, 0)
	if out := p.commit(id, overlapping); out.Inserted != 1 {
		t.Errorf("an overlapping file adds %d", out.Inserted)
	}
	list := p.imports(id)
	if len(list) != 2 || list[0].Inserted != 1 || list[1].Inserted != 2 || *list[1].FirstDate != ago(3) || list[1].Format != "csv" {
		t.Errorf("imports %+v", list)
	}
	rows := p.transactions("&account_id=" + id)
	if len(rows) != 3 || rows[0].Source != "import" {
		t.Errorf("rows %+v", rows)
	}
	var page gen.ImportList
	p.get("/v1/accounts/"+id+"/imports?limit=1", &page)
	if len(page.Items) != 1 || page.NextCursor == nil {
		t.Errorf("page %+v", page)
	}
}

func TestImportOfTheSamePeriodAsCSVAndCAMT(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.currentAccount().Id.String()
	p.importFile(id, csvFile([3]string{ago(10), "-5.00", "from CSV"}))
	file := camtFile("7.00", [2]string{ago(9), "-5.00"})
	got := p.preview(id, file)
	counts(t, got, 0, 0, 1)
	if len(got.Doubtful) != 1 || got.Doubtful[0].Stored.Purpose != "from CSV" || got.Doubtful[0].Row.Purpose != "from CAMT" ||
		got.Format != "camt053" || got.Mapping != nil {
		t.Fatalf("preview %+v", got)
	}
	if out := p.commit(id, file); out.Inserted != 0 {
		t.Errorf("a doubtful row is stored without a choice: %+v", out)
	}
	if out := p.commit(id, file, got.Doubtful[0].Row.Row); out.Inserted != 1 {
		t.Errorf("an included row: %+v", out)
	}
	// Three days apart is doubtful, four is not.
	counts(t, p.preview(id, csvFile([3]string{ago(13), "-5.00", "a"}, [3]string{ago(14), "-5.00", "b"})), 1, 0, 1)
}

func TestImportAfterASyncIsDoubtful(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	account := p.account(bankstub.CurrentIBAN)
	rows := p.transactions("&account_id=" + account.Id.String())
	var file [][3]string
	for _, r := range rows {
		file = append(file, [3]string{r.BookingDate, r.Amount, "from the file"})
	}
	got := p.preview(account.Id.String(), csvFile(file...))
	counts(t, got, 0, 0, len(rows))
	if got.Doubtful[0].Stored.Source != "bank" {
		t.Errorf("%+v", got.Doubtful[0])
	}
}

func TestSyncAfterAnImportAddsNoDouble(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// What the bank has, read by another installation of the same stub.
	other := newFixture(t)
	q := other.signIn(t, ada)
	q.connect()
	bankRows := q.transactions("&account_id=" + q.account(bankstub.CurrentIBAN).Id.String())

	p := f.signIn(t, ada)
	account := p.currentAccount()
	id := account.Id.String()
	var file [][3]string
	for _, r := range bankRows {
		file = append(file, [3]string{r.BookingDate, r.Amount, "from the file"})
	}
	imported := p.importFile(id, csvFile(file...))
	// One row the bank does not have.
	p.importFile(id, csvFile([3]string{ago(300), "-4321.00", "only in the file"}))

	c := p.connect()
	after := p.transactions("&account_id=" + id)
	if len(after) != len(bankRows)+1 {
		t.Fatalf("%d rows after the sync, %d of the bank, log: %s", len(after), len(bankRows), f.log)
	}
	for _, r := range after {
		if r.Source != "import" || (r.Purpose == "from the file") {
			t.Errorf("a matched row: %+v", r)
		}
	}
	f.exec(t, "UPDATE account_links SET synced_until = NULL")
	syncNow(p, c.Id.String())
	if again := p.transactions("&account_id=" + id); len(again) != len(after) {
		t.Errorf("a second sync gives %d rows", len(again))
	}

	// The undo keeps what the bank has confirmed, and the next sync adds nothing.
	p.undo(id, imported)
	left := p.transactions("&account_id=" + id)
	if len(left) != len(bankRows)+1 {
		t.Fatalf("%d rows after the undo", len(left))
	}
	banked := 0
	for _, r := range left {
		if r.Source == "bank" {
			banked++
		}
	}
	if banked != len(bankRows) {
		t.Errorf("%d rows of the bank", banked)
	}
	f.exec(t, "UPDATE account_links SET synced_until = NULL")
	f.exec(t, "UPDATE sync_runs SET created_at = created_at - interval '2 days'")
	syncNow(p, c.Id.String())
	if again := p.transactions("&account_id=" + id); len(again) != len(left) {
		t.Errorf("a sync after the undo gives %d rows", len(again))
	}
}

func TestUndoRemovesRowsAndBalance(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	account := p.currentAccount()
	id := account.Id.String()
	f.exec(t, "DELETE FROM balances")
	imported := p.importFile(id, camtFile("70.00", [2]string{ago(7), "-5.00"}))
	// The closing balance of the file, and no row after its day.
	if got := p.get1(account.Id).Balance; got == nil || got.Amount != "70.0000" || got.AsOf != ago(5) {
		t.Errorf("balance %+v", got)
	}
	p.undo(id, imported)
	if len(p.transactions("")) != 0 || p.balance(account.Id) != "" || len(p.imports(id)) != 0 {
		t.Error("the undo leaves something")
	}
	p.refused(http.MethodDelete, "/v1/accounts/"+id+"/imports/"+imported.String(), nil, http.StatusNotFound, "not_found")
	// A balance of the same day stays as it is.
	f.exec(t, "INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) SELECT gen_random_uuid(), space_id, id, $1, 33, 'EUR' FROM accounts", ago(5))
	imported = p.importFile(id, camtFile("70.00", [2]string{ago(7), "-5.00"}))
	p.undo(id, imported)
	if got := p.balance(account.Id); got != "33.0000" {
		t.Errorf("balance %s", got)
	}
}

func TestAChangedAccountNeedsANewPreview(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	account := p.manualAccount("Card", "card", "10")
	id := account.Id.String()
	file := csvFile([3]string{today(), "-1.00", "x"})
	digest := p.preview(id, file).Digest
	p.do(http.MethodPost, "/v1/transactions", entry(account.Id, "-1", "typed"), http.StatusCreated, nil)
	file.fields = map[string]string{"digest": digest}
	p.refused(http.MethodPost, "/v1/accounts/"+id+"/imports", file, http.StatusConflict, "preview_changed")
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE source = 'import'"); n != 0 {
		t.Error("something is stored")
	}
}

func TestImportKeepsTheMapping(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.manualAccount("Card", "card", "10").Id.String()
	file := upload{file: "a;b\n" + today() + ";-1,50\n"}
	if got := p.preview(id, file); got.MappingComplete || got.Mapping == nil || !slices.Equal(got.Columns, []string{"a", "b"}) {
		t.Fatalf("%+v", got)
	}
	p.refused(http.MethodPost, "/v1/accounts/"+id+"/imports", upload{file: file.file, fields: map[string]string{"digest": "x"}}, 400, "invalid_request")
	file.fields = map[string]string{"mapping": `{"header_line":1,"delimiter":";","booking_date":"a","amount":"b"}`, "keep_mapping": "true"}
	p.commit(id, file)
	got := p.preview(id, upload{file: "a;b\n" + ago(30) + ";-2,00\n"})
	if !got.MappingComplete || *got.Mapping.BookingDate != "a" {
		t.Errorf("the mapping is not kept: %+v", got.Mapping)
	}
	for _, fields := range []map[string]string{{"mapping": "{"}, {"mapping": `{"x":1}`}, {"include": "x"}, {"other": "x"}} {
		p.refused(http.MethodPost, "/v1/accounts/"+id+"/import-preview", upload{file: file.file, fields: fields}, 400, "invalid_request")
	}
}

func TestBalanceOfAManualAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	account := p.manualAccount("Cash box", "cash", "50")
	want := func(amount string) {
		t.Helper()
		if got := p.balance(account.Id); got != amount {
			t.Errorf("balance %s, want %s", got, amount)
		}
	}
	want("50.0000")
	var spent gen.Transaction
	p.do(http.MethodPost, "/v1/transactions", entry(account.Id, "-5", "bread"), http.StatusCreated, &spent)
	if spent.Source != "manual" || spent.Currency != "EUR" {
		t.Errorf("%+v", spent)
	}
	want("45.0000")
	if got := p.get1(account.Id); got.Balance.AsOf != today() || *got.MyBalance != "45.00" {
		t.Errorf("%+v %v", got.Balance, got.MyBalance)
	}
	p.do(http.MethodPut, "/v1/transactions/"+spent.Id.String(), change("-7.5", "more bread"), http.StatusOK, &spent)
	want("42.5000")
	p.do(http.MethodDelete, "/v1/transactions/"+spent.Id.String(), nil, http.StatusNoContent, nil)
	want("50.0000")
	p.do(http.MethodPost, "/v1/transactions", entry(account.Id, "-1", "x"), http.StatusCreated, &spent)
	p.do(http.MethodPut, "/v1/accounts/"+account.Id.String()+"/balance", map[string]any{"amount": "20", "date": today()}, http.StatusOK, nil)
	want("20.0000")
	p.do(http.MethodPost, "/v1/transactions", entry(account.Id, "2", "found"), http.StatusCreated, nil)
	want("22.0000")
	// The balance for the day before would not fit its column.
	const most = "999999999999999"
	p.do(http.MethodPost, "/v1/transactions", entry(account.Id, "-"+most, "large"), http.StatusCreated, &spent)
	p.refused(http.MethodPut, "/v1/accounts/"+account.Id.String()+"/balance", map[string]any{"amount": most, "date": today()}, 400, "invalid_request")
	p.do(http.MethodDelete, "/v1/transactions/"+spent.Id.String(), nil, http.StatusNoContent, nil)

	for _, bad := range []map[string]any{
		entry(account.Id, "0.00", "x"), entry(account.Id, "1.00001", "x"), entry(account.Id, "1", ""),
		entry(account.Id, "1", strings.Repeat("a", 1001)),
		{"account_id": account.Id, "booking_date": ago(-2), "amount": "1", "counterparty_name": "", "purpose": "x"},
	} {
		p.refused(http.MethodPost, "/v1/transactions", bad, 400, "invalid_request")
	}
	create := func(change map[string]any) map[string]any {
		body := map[string]any{"name": "n", "kind": "current", "currency": "EUR", "balance": "1", "date": today()}
		for k, v := range change {
			body[k] = v
		}
		return body
	}
	for _, bad := range []map[string]any{
		{"kind": "x"},
		{"currency": "eur"},
		{"balance": "1,0"},
		{"date": ago(3)},
		{"name": " "},
		{"iban": "DE89370400440532013001"},
		{"kind": "cash", "iban": bankstub.CurrentIBAN},
		{"kind": "depot", "iban": bankstub.CurrentIBAN},
	} {
		p.refused(http.MethodPost, "/v1/accounts", create(bad), 400, "invalid_request")
	}
	if depot := p.manualAccount("Depot", "depot", "5000"); depot.Kind != "depot" {
		t.Errorf("kind %s, want depot", depot.Kind)
	}
	p.do(http.MethodPost, "/v1/accounts", create(map[string]any{"iban": "de89 3704 0044 0532 0130 00"}), http.StatusCreated, nil)
	p.account(bankstub.CurrentIBAN)
	p.refused(http.MethodPost, "/v1/accounts", create(map[string]any{"iban": bankstub.CurrentIBAN}), 409, "account_exists")
}

func TestAConnectedAccountTakesNoHandEntry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	account := p.currentAccount()
	var typed gen.Transaction
	p.do(http.MethodPost, "/v1/transactions", entry(account.Id, "-3", "typed"), http.StatusCreated, &typed)
	p.connect()
	// A synced account shows the balance of its bank, without the rows of the bank added again.
	var stored, asOf string
	if err := f.owner.QueryRow(t.Context(), "SELECT amount::text, as_of::text FROM balances WHERE account_id = $1 ORDER BY as_of DESC LIMIT 1",
		account.Id).Scan(&stored, &asOf); err != nil {
		t.Fatal(err)
	}
	if got := p.get1(account.Id).Balance; got == nil || got.Amount != stored || got.AsOf != asOf {
		t.Fatalf("balance %+v, the bank says %s on %s", got, stored, asOf)
	}
	p.refused(http.MethodPost, "/v1/transactions", entry(account.Id, "-1", "x"), 409, "account_connected")
	p.refused(http.MethodPut, "/v1/accounts/"+account.Id.String()+"/balance", map[string]any{"amount": "1", "date": today()}, 409, "account_connected")
	bank := p.transactions("&q=rent")[0]
	p.refused(http.MethodPut, "/v1/transactions/"+bank.Id.String(), change("-1", "x"), 409, "transaction_not_manual")
	p.refused(http.MethodDelete, "/v1/transactions/"+bank.Id.String(), nil, 409, "transaction_not_manual")
	p.do(http.MethodDelete, "/v1/transactions/"+typed.Id.String(), nil, http.StatusNoContent, nil)
}

func TestTheListOfImportsDoesNotWaitForTheAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.manualAccount("Card", "card", "10").Id.String()
	// An import holds this lock while it runs.
	tx, err := f.owner.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), "SELECT id FROM accounts FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	code := make(chan int, 1)
	go func() { code <- p.send(http.MethodGet, "/v1/accounts/"+id+"/imports", nil).Code }()
	select {
	case got := <-code:
		if got != http.StatusOK {
			t.Errorf("list = %d", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("the list waits for the lock")
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestMembersOnlyReadAHouseholdAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	account := anna.manualAccount("Box", "cash", "10")
	id := account.Id.String()
	file := upload{file: "Date,Amount\n" + today() + ",-1\n", fields: map[string]string{"keep_mapping": "true"}}
	imported := anna.importFile(id, file)
	var typed gen.Transaction
	anna.do(http.MethodPost, "/v1/transactions", entry(account.Id, "-1", "x"), http.StatusCreated, &typed)
	anna.do(http.MethodPut, "/v1/accounts/"+id+"/assignment", assign(&h.Id), http.StatusOK, nil)

	if len(ben.transactions("&account_id="+id)) != 2 || ben.balance(account.Id) != anna.balance(account.Id) {
		t.Error("a member does not see the rows")
	}
	digest := map[string]string{"digest": "x"}
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, "/v1/accounts/" + id + "/balance", map[string]any{"amount": "1", "date": today()}},
		{http.MethodPost, "/v1/transactions", entry(account.Id, "-1", "x")},
		{http.MethodPut, "/v1/transactions/" + typed.Id.String(), change("-1", "x")},
		{http.MethodDelete, "/v1/transactions/" + typed.Id.String(), nil},
		{http.MethodPost, "/v1/accounts/" + id + "/import-preview", file},
		{http.MethodPost, "/v1/accounts/" + id + "/imports", upload{file: file.file, fields: digest}},
		{http.MethodGet, "/v1/accounts/" + id + "/imports", nil},
		{http.MethodDelete, "/v1/accounts/" + id + "/imports/" + imported.String(), nil},
	} {
		ben.refused(c.method, c.path, c.body, http.StatusForbidden, "not_manager")
	}

	// Moving the account to the household and back keeps its imports and its mapping.
	if len(anna.imports(id)) != 1 {
		t.Error("the import is gone in the household")
	}
	anna.do(http.MethodPut, "/v1/accounts/"+id+"/assignment", map[string]any{"household_id": nil}, http.StatusOK, nil)
	if len(anna.imports(id)) != 1 || f.count(t, "SELECT count(*) FROM csv_mappings m JOIN accounts a ON a.id = m.account_id AND a.space_id = m.space_id") != 1 {
		t.Error("moving lost the import or the mapping")
	}
	anna.do(http.MethodDelete, "/v1/accounts/"+id, nil, http.StatusNoContent, nil)
	if n := f.count(t, "SELECT (SELECT count(*) FROM imports) + (SELECT count(*) FROM csv_mappings) + (SELECT count(*) FROM transactions)"); n != 0 {
		t.Errorf("%d rows of a deleted account", n)
	}
}

func TestUploadLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.manualAccount("Card", "card", "10").Id.String()
	path := "/v1/accounts/" + id + "/import-preview"
	// A file of more than 64 KiB is read.
	long := upload{file: "Date,Amount,Purpose\n" + strings.Repeat(today()+",1,"+strings.Repeat("a", 100)+"\n", 1000)}
	counts(t, p.preview(id, long), 1000, 0, 0)
	for _, size := range []int{10<<20 + 1, 11 << 20} {
		p.refused(http.MethodPost, path, upload{file: strings.Repeat("a", size)}, http.StatusRequestEntityTooLarge, "too_large")
	}
	p.refused(http.MethodPost, "/v1/transactions", `{"purpose":"`+strings.Repeat("a", 1<<16)+`"}`, http.StatusRequestEntityTooLarge, "too_large")
	for range 30 {
		p.send(http.MethodPost, path, upload{file: "x"})
	}
	p.refused(http.MethodPost, path, upload{file: "x"}, http.StatusTooManyRequests, "rate_limited")
}

func TestExport(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	c := anna.connect()
	h := makeHousehold(t, anna, ben)
	mine := ben.manualAccount("=HYPERLINK(1)", "cash", "5")
	ben.do(http.MethodPost, "/v1/transactions", map[string]any{
		"account_id": mine.Id, "booking_date": today(), "amount": "-1", "counterparty_name": "+Ben", "purpose": "@sum",
	}, http.StatusCreated, nil)
	ben.importFile(mine.Id.String(), upload{file: "Date,Amount,Purpose\n" + ago(40) + ",-2,\"-x\ty\"\n", fields: map[string]string{"keep_mapping": "true"}})
	shared := anna.account(bankstub.CurrentIBAN)
	anna.do(http.MethodPut, "/v1/accounts/"+shared.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)

	own := ben.addCategory(map[string]any{"space_id": ben.me.PersonalSpaceId, "kind": "spending", "name": "=Own"}).Id
	groceries := ben.category(ben.me.PersonalSpaceId, "living.groceries").Id
	ben.setCategory(ben.entries(mine.Id, "-x\ty")[0], &groceries)
	ben.setCategory(ben.entries(mine.Id, "@sum")[0], &own)

	read := func(path, name string) [][]string {
		t.Helper()
		rec := ben.send(http.MethodGet, path, nil)
		if rec.Code != 200 || rec.Header().Get("Content-Disposition") != "attachment; filename="+name ||
			!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
			t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body)
		}
		content, marked := strings.CutPrefix(rec.Body.String(), "\ufeff")
		rows, err := csv.NewReader(strings.NewReader(content)).ReadAll()
		if err != nil || !marked {
			t.Fatal(err, marked)
		}
		return rows
	}
	accounts := read("/v1/exports/accounts", "accounts.csv")
	if len(accounts) != 2 || accounts[1][0] != "'=HYPERLINK(1)" || accounts[1][5] != "4.0000" {
		t.Errorf("accounts %q", accounts)
	}
	rows := read("/v1/exports/transactions", "transactions.csv")
	if len(rows) != 3 || rows[1][3] != "-2.0000" || rows[1][7] != "'-x\ty" || rows[2][5] != "'+Ben" || rows[2][7] != "'@sum" ||
		!slices.Equal(rows[0][11:], []string{"category_key", "category_name", "category_source"}) ||
		!slices.Equal(rows[1][11:], []string{"living.groceries", "", "manual"}) || !slices.Equal(rows[2][11:], []string{"", "'=Own", "manual"}) {
		t.Errorf("transactions %q", rows)
	}

	ben.addBudget(budgetBody(groceries, "monthly", "100", true))
	ben.addBudget(budgetBody(anna.category(h.Id, "living").Id, "yearly", "900", false))
	anna.addBudget(budgetBody(anna.category(anna.me.PersonalSpaceId, "health").Id, "monthly", "77", false))

	ben.addGoal(goalBody(ben.me.PersonalSpaceId, "Own goal", "10", &mine.Id, ""))
	ben.addGoal(goalBody(h.Id, "Home goal", "20", nil, "5"))
	anna.addGoal(goalBody(anna.me.PersonalSpaceId, "Goal of Ada", "30", nil, "0"))

	rec := ben.send(http.MethodGet, "/v1/exports/data", nil)
	var data gen.DataExport
	if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
		t.Fatal(err, rec.Body)
	}
	if data.Person.Email != grace || data.Household == nil || len(data.Accounts) != 1 || len(data.Accounts[0].Transactions) != 2 ||
		len(data.Accounts[0].Imports) != 1 || data.Accounts[0].CsvMapping == nil || len(data.Accounts[0].Balances) != 1 {
		t.Errorf("data %s", rec.Body)
	}
	first, second := data.Accounts[0].Transactions[0], data.Accounts[0].Transactions[1]
	if first.CategoryKey == nil || *first.CategoryKey != "living.groceries" || first.CategoryName != nil ||
		second.CategoryKey != nil || second.CategoryName == nil || *second.CategoryName != "=Own" ||
		second.CategorySource == nil || *second.CategorySource != "manual" {
		t.Errorf("categories %s", rec.Body)
	}
	// The own budgets and those of the household, not the personal ones of another member.
	if len(data.Budgets) != 2 {
		t.Fatalf("budgets %+v", data.Budgets)
	}
	for _, b := range data.Budgets {
		switch {
		case b.Space.Kind == "personal":
			if *b.CategoryKey != "living.groceries" || b.CarryOverSince == nil || len(b.Limits) != 1 || b.Limits[0].Amount != "100.0000" {
				t.Errorf("own budget %+v", b)
			}
		case *b.CategoryKey != "living" || b.Period != "yearly" || b.CarryOverSince != nil || b.Limits[0].Amount != "900.0000":
			t.Errorf("budget of the household %+v", b)
		}
	}
	// The own goals and those of the household, with the name of a linked account.
	if len(data.Goals) != 2 || data.Goals[0].Name != "Own goal" || text(data.Goals[0].AccountName) != mine.Name ||
		data.Goals[0].Saved != nil || data.Goals[1].Name != "Home goal" || text(data.Goals[1].Saved) != "5.0000" {
		t.Errorf("goals %+v", data.Goals)
	}
	// The account of another member is there with the own share only.
	if len(data.Shares) != 1 || data.Shares[0].AccountId != shared.Id || data.Shares[0].Percent != "50.00" {
		t.Errorf("shares %+v", data.Shares)
	}
	for _, other := range []string{bankstub.CurrentIBAN, shared.Name, ada, c.Id.String(), "PRIVATE KEY"} {
		if strings.Contains(rec.Body.String(), other) {
			t.Errorf("the export holds %q", other)
		}
	}
	mineData := anna.send(http.MethodGet, "/v1/exports/data", nil).Body.String()
	var owner gen.DataExport
	if err := json.Unmarshal([]byte(mineData), &owner); err != nil {
		t.Fatal(err)
	}
	if len(owner.BankApplications) != 1 || len(owner.BankConnections) != 1 || len(owner.Accounts) != 2 ||
		strings.Contains(mineData, "PRIVATE KEY") || strings.Contains(mineData, "session") || strings.Contains(mineData, "Ben") {
		t.Errorf("data %s", mineData)
	}
	for i := range 10 {
		if rec := ben.send(http.MethodGet, "/v1/exports/accounts", nil); rec.Code == http.StatusTooManyRequests {
			return
		}
		if i == 9 {
			t.Error("no limit after " + strconv.Itoa(i+4) + " exports")
		}
	}
}
