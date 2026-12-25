// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/api/gen"
	"github.com/ostendorf-cloud/fintrack/internal/bankstub"
)

// booked is every booked entry of the stub: both pages of both accounts.
func booked(t *testing.T, p *person) []gen.Transaction {
	t.Helper()
	all := p.transactions("")
	if len(all) == 0 {
		t.Fatalf("no transactions, log: %s", p.f.log)
	}
	return all
}

func syncNow(p *person, id string) {
	p.t.Helper()
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)
	p.f.run(p.t)
}

func TestSyncReadsEveryBookedEntryOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	if c.State != "active" || c.LastRun == nil || c.LastRun.State != "succeeded" {
		t.Fatalf("connection %+v, log: %s", c, f.log)
	}
	first := booked(t, p)
	if c.LastRun.Inserted != len(first) {
		t.Errorf("inserted %d, listed %d", c.LastRun.Inserted, len(first))
	}
	for _, x := range first {
		if strings.TrimRight(x.Amount, "0") == bankstub.PendingAmount {
			t.Error("a pending entry is stored")
		}
	}
	// The duplicate reference of the stub stands for two entries, and one entry has no reference.
	if n := f.count(t, "SELECT count(*) FROM (SELECT account_id, booking_date, amount FROM transactions GROUP BY 1, 2, 3 HAVING count(*) > 1) d"); n == 0 {
		t.Error("the two entries with one reference are one")
	}
	// The stub gives every entry a new transaction id on every call.
	syncNow(p, c.Id.String())
	if again := booked(t, p); len(again) != len(first) || p.connection().LastRun.Inserted != 0 {
		t.Errorf("a second sync gives %d entries, first %d", len(again), len(first))
	}

	// A renewal gives the accounts new uids and keeps their rows.
	before := p.accounts()
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	f.run(t)
	after := p.accounts()
	if len(before) != 2 || len(after) != 2 || before[0].Id != after[0].Id || before[1].Id != after[1].Id {
		t.Errorf("accounts %v, then %v", before, after)
	}
	if len(booked(t, p)) != len(first) {
		t.Error("the renewal added entries")
	}
	if f.bank.EndedSessions() != 1 {
		t.Errorf("ended sessions: %d, want the replaced one", f.bank.EndedSessions())
	}

	// A new entry at the bank arrives with the next sync.
	if err := f.bank.AddTransaction(bankstub.CurrentAccount, bankstub.Entry{Reference: "new", Amount: "-1.00", Purpose: "new"}); err != nil {
		t.Fatal(err)
	}
	f.exec(t, "UPDATE sync_runs SET created_at = created_at - interval '2 days'")
	syncNow(p, c.Id.String())
	if len(booked(t, p)) != len(first)+1 {
		t.Error("the new entry is missing")
	}
}

func TestSyncStartsAgainAfterACrash(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.addApplication()
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, http.StatusCreated, &c)
	p.callback(p.authorize(c.Id.String()))

	// The second page fails: the run fails and the window is not moved.
	f.bank.FailPage(2)
	f.run(t)
	if run := p.connection().LastRun; run.State != "failed" || *run.ErrorCode != "bank_unavailable" {
		t.Fatalf("run %+v", run)
	}
	partial := len(p.transactions(""))
	if n := f.count(t, "SELECT count(*) FROM account_links WHERE synced_until IS NOT NULL"); n != 0 {
		t.Error("a failed read moved the window")
	}
	f.bank.FailPage(0)

	// A process that died holds its run until the lease ends.
	f.exec(t, "UPDATE sync_runs SET state = 'running', finished_at = NULL, error_code = NULL, lease_expires_at = now() + interval '1 hour'")
	f.run(t)
	if len(p.transactions("")) != partial {
		t.Error("a run with a lease was taken")
	}
	f.exec(t, "UPDATE sync_runs SET lease_expires_at = now() - interval '1 second'")
	f.run(t)
	if run := p.connection().LastRun; run.State != "succeeded" {
		t.Fatalf("run %+v, log: %s", run, f.log)
	}
	complete := len(booked(t, p))
	if complete <= partial {
		t.Errorf("%d entries, %d before", complete, partial)
	}
	syncNow(p, c.Id.String())
	if len(booked(t, p)) != complete {
		t.Error("the window read twice doubles entries")
	}
}

func TestSyncLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	for range 3 {
		syncNow(p, id)
	}
	problem := p.refused(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusTooManyRequests, "sync_limit_reached")
	if problem.RetryAt == nil || problem.RetryAt.Before(time.Now().Add(23*time.Hour)) {
		t.Errorf("retry at %v", problem.RetryAt)
	}
	if c := p.connection(); c.NextSyncPossibleAt == nil {
		t.Error("the connection does not say when")
	}
	f.exec(t, "UPDATE sync_runs SET created_at = created_at - interval '25 hours'")
	syncNow(p, id)
}

func TestSyncErrorsOfTheBank(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		breaks func(*bankstub.Server)
		code   string
		state  gen.ConnectionState
	}{
		"expired":    {(*bankstub.Server).ExpireSessions, "consent_expired", "expired"},
		"revoked":    {(*bankstub.Server).RevokeSessions, "consent_revoked", "revoked"},
		"rate limit": {func(s *bankstub.Server) { s.SetRateLimited(true) }, "bank_rate_limited", "active"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			id := p.connect().Id.String()
			tc.breaks(f.bank)
			syncNow(p, id)
			c := p.connection()
			if c.State != tc.state || c.LastRun.ErrorCode == nil || *c.LastRun.ErrorCode != tc.code {
				t.Fatalf("state %s, run %+v, log: %s", c.State, c.LastRun, f.log)
			}
			if tc.state == "active" {
				return
			}
			p.refused(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusConflict, "connection_not_active")
			if got := p.callback(p.authorize(id)); got != "connected" {
				t.Fatal(got)
			}
			f.run(t)
			if c := p.connection(); c.State != "active" || c.LastRun.State != "succeeded" {
				t.Errorf("after the renewal: %s %+v", c.State, c.LastRun)
			}
		})
	}
}

// A renewal ends the session that a running sync reads with.
func TestRenewalDuringASync(t *testing.T) {
	t.Parallel()
	for name, first := range map[string]bool{"the first sync": true, "a later sync": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			p.addApplication()
			var c gen.BankConnection
			p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, http.StatusCreated, &c)
			id := c.Id.String()
			if got := p.callback(p.authorize(id)); got != "connected" {
				t.Fatal(got)
			}
			if !first {
				f.run(t)
				p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)
			}

			f.duringSync(t, func() {
				if got := p.callback(p.authorize(id)); got != "connected" {
					t.Fatal(got)
				}
			})
			if c := p.connection(); c.State != "active" || c.LastRun.State != "queued" {
				t.Fatalf("after the old sync: %s %+v, log: %s", c.State, c.LastRun, f.log)
			}
			f.run(t)
			if c := p.connection(); c.State != "active" || c.LastRun.State != "succeeded" {
				t.Fatalf("after the new sync: %s %+v, log: %s", c.State, c.LastRun, f.log)
			}
			complete := len(booked(t, p))
			f.exec(t, "UPDATE sync_runs SET created_at = created_at - interval '2 days'")
			f.exec(t, "UPDATE account_links SET synced_until = NULL")
			syncNow(p, id)
			if got := len(booked(t, p)); got != complete {
				t.Errorf("%d entries, the whole history has %d", complete, got)
			}
		})
	}
}

// A sync that is claimed while a renewal stores its session waits for it and reads with the new one.
func TestASyncClaimedDuringARenewalReadsTheNewSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)

	// The renewal stops at its last statement, before it commits.
	open := f.holdInserts(t, "sync_runs")
	ctx := context.WithoutCancel(t.Context())
	back := p.authorize(id)
	renewed := make(chan string, 1)
	go func() { renewed <- p.send(http.MethodGet, back.RequestURI(), nil).Header().Get("Location") }()
	until(t, f.waitingForLocks(t, 1))

	// The sync does not reach the bank before the renewal is done.
	reached, release := make(chan struct{}, 100), make(chan struct{})
	hold := func(r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/accounts/") {
			reached <- struct{}{}
			<-release
		}
	}
	f.hold.Store(&hold)
	synced := make(chan error, 1)
	go func() {
		_, err := f.worker.Once(ctx)
		synced <- err
	}()
	until(t, func() bool { return len(reached) > 0 || f.waitingForLocks(t, 2)() })
	open()
	if to := <-renewed; !strings.HasSuffix(to, "result=connected") {
		t.Errorf("the renewal leads to %s", to)
	}
	close(release)
	if err := <-synced; err != nil {
		t.Fatal(err)
	}
	if c := p.connection(); c.State != "active" || c.LastRun.State != "succeeded" {
		t.Errorf("connection %s, run %+v, log: %s", c.State, c.LastRun, f.log)
	}
}

func until(t *testing.T, done func() bool) {
	t.Helper()
	for range 1000 {
		if done() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the wait has no end")
}

// The old session can still answer, when the bank did not end it. The old sync stores nothing more.
func TestAReplacedSyncWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)
	f.exec(t, "DELETE FROM transactions")
	f.exec(t, "UPDATE account_links SET synced_until = NULL")
	var stored int
	f.duringSync(t, func() {
		stored = len(p.transactions(""))
		f.exec(t, "UPDATE sync_runs SET state = 'succeeded' WHERE state = 'running'")
	})
	if got := len(p.transactions("")); got != stored {
		t.Errorf("%d entries, %d before the sync was replaced", got, stored)
	}
	if n := f.count(t, "SELECT count(*) FROM account_links WHERE synced_until IS NOT NULL"); n != 0 {
		t.Error("a replaced sync moved the window")
	}
	if n := f.count(t, "SELECT count(*) FROM sync_runs WHERE state = 'succeeded'"); n != 2 {
		t.Errorf("%d succeeded runs, the replaced one has its result", n)
	}
}

func TestRenewalAtTheSyncLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	for range 2 {
		syncNow(p, id)
	}
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)
	f.duringSync(t, func() {
		if got := p.callback(p.authorize(id)); got != "connected" {
			t.Fatal(got)
		}
	})
	f.run(t)
	c := p.connection()
	if c.State != "active" || c.LastRun.State != "failed" || *c.LastRun.ErrorCode != "consent_renewed" || c.NextSyncPossibleAt == nil {
		t.Errorf("connection %s %+v", c.State, c.LastRun)
	}
	if n := f.count(t, "SELECT count(*) FROM sync_runs"); n != 4 {
		t.Errorf("%d runs, the limit is 4", n)
	}
}

func TestBankCallbackNeedsTheOwnOpenState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	p.addApplication()
	other.addApplication()
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, http.StatusCreated, &c)

	back := p.authorize(c.Id.String())
	rec := f.send(t, call{method: http.MethodGet, path: back.RequestURI()})
	if got := rec.Header().Get("Location"); got != appURL+"/de-DE/sign-in" {
		t.Errorf("without a session: %d to %s", rec.Code, got)
	}
	if got := other.callback(back); got != "failed" {
		t.Errorf("a foreign state: %s", got)
	}
	if got := p.callback(back); got != "connected" {
		t.Errorf("the own state: %s", got)
	}
	if got := p.callback(back); got != "failed" {
		t.Errorf("a used state: %s", got)
	}
	late := p.authorize(c.Id.String())
	f.clock.Advance(11 * time.Minute)
	if got := p.callback(late); got != "failed" {
		t.Errorf("an expired state: %s", got)
	}
	refused := p.authorize(c.Id.String())
	q := refused.Query()
	q.Del("code")
	q.Set("error", "access_denied")
	refused.RawQuery = q.Encode()
	if got := p.callback(refused); got != "refused" {
		t.Errorf("a refusal: %s", got)
	}
}

func TestBankApplicationsAndRemoval(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.refused(http.MethodGet, "/v1/banks?country=DE", nil, http.StatusConflict, "application_missing")
	p.refused(http.MethodPost, "/v1/bank-applications", map[string]any{"application_id": "a", "private_key": "not a key"}, 422, "application_rejected")
	f.bank.SetRejectApplications(true)
	p.refused(http.MethodPost, "/v1/bank-applications", map[string]any{"application_id": "a", "private_key": f.key}, 422, "application_rejected")
	f.bank.SetRejectApplications(false)
	c := p.connect()
	p.refused(http.MethodPost, "/v1/bank-applications", map[string]any{"application_id": "b", "private_key": f.key}, 409, "application_exists")

	var applications gen.BankApplicationList
	p.get("/v1/bank-applications", &applications)
	if applications.RedirectUrl != apiURL+"/v1/bank-callback" || len(applications.Items) != 1 {
		t.Fatalf("%+v", applications)
	}
	app := applications.Items[0].Id.String()
	p.refused(http.MethodDelete, "/v1/bank-applications/"+app, nil, 409, "application_in_use")
	account := p.account(bankstub.CurrentIBAN)
	p.refused(http.MethodDelete, "/v1/accounts/"+account.Id.String(), nil, 409, "account_connected")

	entries := len(booked(t, p))
	p.do(http.MethodDelete, "/v1/bank-connections/"+c.Id.String(), nil, http.StatusNoContent, nil)
	if f.bank.EndedSessions() != 1 || f.count(t, "SELECT count(*) FROM bank_connections WHERE session_id IS NOT NULL") != 0 {
		t.Error("the consent or the session stays")
	}
	if len(booked(t, p)) != entries || p.account(bankstub.CurrentIBAN).Connected {
		t.Error("accounts and transactions stay, without a connection")
	}
	p.do(http.MethodDelete, "/v1/accounts/"+account.Id.String(), nil, http.StatusNoContent, nil)
	if len(booked(t, p)) >= entries {
		t.Error("the transactions of the deleted account stay")
	}
	p.do(http.MethodDelete, "/v1/bank-applications/"+app, nil, http.StatusNoContent, nil)
}

func TestSecretsAndPersonalDataStayInside(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	syncNow(p, c.Id.String())
	// An import, a broken file and an export put nothing into the log or into another answer.
	current := p.account(bankstub.CurrentIBAN).Id.String()
	p.importFile(current, upload{file: "Date,Amount,Payee,Purpose\n2020-01-15,-7.77,Secret Payee,secret purpose\n"})
	for _, broken := range []string{"Date,Amount\n\"Secret Payee\n", "<Secret Payee></x>", "Secret Payee\x00"} {
		p.refused(http.MethodPost, "/v1/accounts/"+current+"/import-preview", upload{file: broken}, 422, "import_unreadable")
	}
	// A date that the database would refuse and quote never reaches it.
	early := camtFile("1.00", [2]string{"0000-01-12", "-1.00"})
	p.refused(http.MethodPost, "/v1/accounts/"+current+"/import-preview", early, 422, "import_unreadable")
	for _, path := range []string{"/v1/exports/accounts", "/v1/exports/transactions", "/v1/exports/data"} {
		if rec := p.send(http.MethodGet, path, nil); rec.Code != http.StatusOK {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	// What a person writes into a category or a rule stays out of the log too.
	own := []string{"Zebra enclosure", "zebra feed", "Zebra Supplies Ltd", "DE75512108001245126199", "7777.77"}
	category := p.addCategory(map[string]any{"space_id": p.me.PersonalSpaceId, "kind": "spending", "name": own[0]}).Id
	conditions := map[string]any{"purpose": own[1], "counterparty": own[2], "counterparty_iban": own[3], "amount_max": own[4]}
	p.addRule(category, 1, conditions)
	p.previewRule(ruleBody(category, 1, conditions))
	p.setCategory(p.transactions("")[0], &category)
	p.refused(http.MethodPost, "/v1/categories", map[string]any{"space_id": uuid.New(), "kind": "spending", "name": own[0]}, 404, "not_found")

	var sessionIDs []string
	rows, err := f.owner.Query(t.Context(), `
		SELECT private_key FROM bank_applications UNION ALL SELECT session_id FROM bank_connections
		UNION ALL SELECT raw_payload FROM transactions`)
	if err != nil {
		t.Fatal(err)
	}
	keyLine := strings.Split(f.key, "\n")[1]
	for rows.Next() {
		var sealed []byte
		if err := rows.Scan(&sealed); err != nil {
			t.Fatal(err)
		}
		for _, plain := range append(bankstub.Sensitive(), keyLine, "entry_reference") {
			if strings.Contains(string(sealed), plain) {
				t.Errorf("a sealed column holds %q", plain)
			}
		}
	}
	// The session id of the stub, opened with the key of the installation.
	var sealed []byte
	var keyID, id string
	if err := f.owner.QueryRow(context.WithoutCancel(t.Context()), "SELECT session_id, key_id, id::text FROM bank_connections").Scan(&sealed, &keyID, &id); err != nil {
		t.Fatal(err)
	}
	session, err := f.cipher.Open(sealed, keyID, "bank_connection:"+id)
	if err != nil {
		t.Fatal(err)
	}
	sessionIDs = append(sessionIDs, session.Reveal())

	for _, path := range []string{"/v1/bank-applications", "/v1/bank-connections", "/v1/accounts", "/v1/transactions", "/v1/pending-transactions", "/v1/me", "/v1/exports/data"} {
		body := p.send(http.MethodGet, path, nil).Body.String()
		for _, secret := range append(slices.Clone(sessionIDs), keyLine, "PRIVATE KEY") {
			if strings.Contains(body, secret) {
				t.Errorf("%s answers a secret", path)
			}
		}
	}
	log := searchable(t, f.log.String())
	for _, secret := range append(append(append(bankstub.Sensitive(), sessionIDs...), own...), keyLine, "PRIVATE KEY", "Secret Payee", "secret purpose", "7.77", "0000-01-12") {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}

// searchable is the log without the time and the duration of each line. Both are digits that change
// from run to run and can hold a short amount such as 3.95 by chance.
func searchable(t *testing.T, log string) string {
	t.Helper()
	var out strings.Builder
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	dec := json.NewDecoder(strings.NewReader(log))
	dec.UseNumber()
	for dec.More() {
		var line map[string]any
		if err := dec.Decode(&line); err != nil {
			t.Fatal(err)
		}
		delete(line, slog.TimeKey)
		delete(line, "duration_ms")
		if err := enc.Encode(line); err != nil {
			t.Fatal(err)
		}
	}
	return out.String()
}

func TestSearchableLogKeepsAllButTimeAndDuration(t *testing.T) {
	t.Parallel()
	got := searchable(t, `{"time":"2026-01-02T03:04:13.954Z","msg":"a <b>","duration_ms":3.954}
{"time":"2026-01-02T03:04:12.345Z","amount":"12.34","sum":-3.95}
`)
	want := `{"msg":"a <b>"}
{"amount":"12.34","sum":-3.95}
`
	if got != want {
		t.Errorf("got %s", got)
	}
}
