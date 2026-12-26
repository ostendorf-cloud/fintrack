// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/ai"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
	"github.com/ostendorf-cloud/cashflut/internal/budget"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/export"
	"github.com/ostendorf-cloud/cashflut/internal/forecast"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/household"
	"github.com/ostendorf-cloud/cashflut/internal/httpserver"
	"github.com/ostendorf-cloud/cashflut/internal/oidcstub"
	"github.com/ostendorf-cloud/cashflut/internal/project"
	"github.com/ostendorf-cloud/cashflut/internal/push"
	"github.com/ostendorf-cloud/cashflut/internal/question"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
	"github.com/ostendorf-cloud/cashflut/internal/statement"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
	"github.com/ostendorf-cloud/cashflut/internal/suggestion"
	"github.com/ostendorf-cloud/cashflut/internal/worker"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

const (
	apiURL = "https://api.example.com"
	appURL = "https://app.example.com"
	ada    = "ada@example.com"
	grace  = "grace@example.com"
	eve    = "eve@example.com"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type clock struct {
	mu     sync.Mutex
	offset time.Duration
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.offset).UTC()
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset += d
}

// fixture is the whole server on a database of its own, as the role of the server, with a fake
// sign-in provider, a fake bank and a log that the test can read.
type fixture struct {
	handler http.Handler
	// owner bypasses row-level security, for what a test looks at or changes behind the server.
	owner, pool *pgxpool.Pool
	stub        *oidcstub.Stub
	stubURL     string
	bank        *bankstub.Server
	worker      *worker.Worker
	connections *connection.Service
	// push is off until a test switches it on.
	push *push.Service
	// suggestions has no model until a test gives it one.
	suggestions *suggestion.Service
	questions   *question.Service
	// allQuestions are every service a test built, to stop them.
	allQuestions []*question.Service
	bus          *events.Bus
	clock        *clock
	log          *lockedBuffer
	logger       *slog.Logger
	cipher       *seal.Cipher
	key          string
	// hold sees every request to the bank before the stub answers it.
	hold atomic.Pointer[func(*http.Request)]
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	url := dbtest.NewMigrated(t)
	connect := func(u string) *pgxpool.Pool {
		pool, err := pgxpool.New(t.Context(), u)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	f := &fixture{owner: connect(url), pool: connect(dbtest.AppURL(t, url)), clock: &clock{}, log: &lockedBuffer{}}

	stub, err := oidcstub.New(oidcstub.Options{ClientID: "client", ClientSecret: "client-secret", RedirectURLs: []string{apiURL + auth.CallbackPath}})
	if err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(stub.Handler())
	t.Cleanup(provider.Close)
	stub.SetIssuer(provider.URL)
	f.stub, f.stubURL = stub, provider.URL

	bankServer := httptest.NewUnstartedServer(nil)
	f.bank = bankstub.New(bankstub.Options{BrowserURL: "http://" + bankServer.Listener.Addr().String()})
	bankServer.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hold := f.hold.Load(); hold != nil {
			(*hold)(r)
		}
		f.bank.ServeHTTP(w, r)
	})
	bankServer.Start()
	t.Cleanup(bankServer.Close)

	f.logger = slog.New(slog.NewJSONHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	if f.cipher, err = seal.New(bytes.Repeat([]byte{1}, seal.KeySize)); err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(rsaKey)
	if err != nil {
		t.Fatal(err)
	}
	f.key = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))

	connections := connection.New(connection.Options{
		Pool: f.pool, Cipher: f.cipher, Provider: enablebanking.New(bankServer.URL, nil),
		PublicURL: apiURL, Logger: f.logger, Now: f.clock.Now,
	})
	f.connections = connections
	f.worker = worker.New(worker.Options{Pool: f.pool, Cipher: f.cipher, Connections: connections, Logger: f.logger, Now: f.clock.Now})
	f.bus = events.NewBus(f.pool, f.logger)
	f.push = push.New(push.Options{Pool: f.pool, Logger: f.logger, Now: f.clock.Now})
	f.suggestions = suggestion.New(suggestion.Options{Pool: f.pool, Logger: f.logger, Now: f.clock.Now})
	// The answers in the background end before the pools close.
	t.Cleanup(func() {
		stopped, stop := context.WithCancel(context.Background())
		stop()
		for _, s := range f.allQuestions {
			s.Run(stopped)
		}
	})
	f.questions = f.newQuestions(nil, 0)
	f.handler = f.build(connections, ada, grace, eve)
	return f
}

// newQuestions builds the service of the questions, without a model when provider is nil.
func (f *fixture) newQuestions(provider ai.Provider, budget int64) *question.Service {
	s := question.New(question.Options{
		Pool: f.pool, Provider: provider, Model: "example-model", DailyTokens: budget,
		Statistics: statistics.New(f.pool, f.clock.Now), Contracts: contract.New(f.pool, f.clock.Now),
		Logger: f.logger, Now: f.clock.Now,
	})
	f.allQuestions = append(f.allQuestions, s)
	return s
}

func (f *fixture) build(connections *connection.Service, allowed ...string) http.Handler {
	return httpserver.New(httpserver.Options{
		Logger: f.logger, Pool: f.pool,
		Auth: auth.New(auth.Options{
			Pool: f.pool, Issuer: f.stubURL, ClientID: "client", ClientSecret: "client-secret", AllowedEmails: allowed,
			PublicURL: apiURL, SessionTTL: 24 * time.Hour, Now: f.clock.Now,
		}),
		Households: household.New(f.pool, f.clock.Now), Accounts: account.New(f.pool, f.cipher, f.clock.Now), Connections: connections, Categories: category.New(f.pool), Contracts: contract.New(f.pool, f.clock.Now), Budgets: budget.New(f.pool, f.clock.Now), Goals: goal.New(f.pool, f.clock.Now), Projects: project.New(f.pool), Forecasts: forecast.New(f.pool, contract.New(f.pool, f.clock.Now), f.clock.Now), Statistics: statistics.New(f.pool, f.clock.Now),
		Statements: statement.New(f.pool, f.cipher), Exports: export.New(f.pool), Push: f.push, Suggestions: f.suggestions, Questions: f.questions,
		Events: f.bus, Now: f.clock.Now, AppURL: appURL, AllowedHosts: []string{"api.example.com"},
	})
}

type call struct {
	method, path string
	body         any
	cookie       []*http.Cookie
	origin       string
}

func (f *fixture) send(t *testing.T, c call) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	contentType := "application/json"
	switch b := c.body.(type) {
	case nil:
	case upload:
		body, contentType = b.encode(t)
	case string:
		body = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		body = bytes.NewReader(raw)
	}
	req := httptest.NewRequestWithContext(t.Context(), c.method, apiURL+c.path, body)
	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	for _, cookie := range c.cookie {
		req.AddCookie(cookie)
	}
	if c.origin != "" {
		req.Header.Set("Origin", c.origin)
	}
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

// upload is the multipart body of a file, with the fields beside it.
type upload struct {
	file   string
	fields map[string]string
}

func (u upload) encode(t *testing.T) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	// The name of the file holds what no log line may.
	part, err := w.CreateFormFile("file", "DE89370400440532013000.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, u.file); err != nil {
		t.Fatal(err)
	}
	for name, value := range u.fields {
		if err := w.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, w.FormDataContentType()
}

// redirect follows a redirect of a fake server and returns where it sends the browser.
func redirect(t *testing.T, target string) *url.URL {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	back, err := resp.Location()
	if err != nil {
		t.Fatalf("%d without a redirect", resp.StatusCode)
	}
	return back
}

// person is a signed-in person of a test.
type person struct {
	f       *fixture
	t       *testing.T
	cookies []*http.Cookie
	me      gen.Me
}

func (f *fixture) signIn(t *testing.T, email string) *person {
	t.Helper()
	f.stub.SetClaims(map[string]any{"sub": "sub-" + email, "email": email, "email_verified": true, "name": strings.Split(email, "@")[0]})
	start := f.send(t, call{method: http.MethodGet, path: "/v1/auth/login"})
	back := redirect(t, start.Header().Get("Location"))
	rec := f.send(t, call{method: http.MethodGet, path: back.RequestURI(), cookie: start.Result().Cookies()})
	p := &person{f: f, t: t}
	for _, c := range rec.Result().Cookies() {
		if c.Value != "" {
			p.cookies = append(p.cookies, c)
		}
	}
	if len(p.cookies) != 1 {
		t.Fatalf("sign in of %s: %d to %s", email, rec.Code, rec.Header().Get("Location"))
	}
	p.get("/v1/me", &p.me)
	return p
}

func (p *person) send(method, path string, body any) *httptest.ResponseRecorder {
	p.t.Helper()
	return p.f.send(p.t, call{method: method, path: path, body: body, cookie: p.cookies, origin: appURL})
}

// do sends a request, expects a status and decodes the answer into out.
func (p *person) do(method, path string, body any, status int, out any) {
	p.t.Helper()
	rec := p.send(method, path, body)
	if rec.Code != status {
		p.t.Fatalf("%s %s = %d, want %d: %s", method, path, rec.Code, status, rec.Body)
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			p.t.Fatalf("decode %s: %v", rec.Body, err)
		}
	}
}

func (p *person) get(path string, out any) {
	p.t.Helper()
	p.do(http.MethodGet, path, nil, http.StatusOK, out)
}

// refused expects a problem with this status and code.
func (p *person) refused(method, path string, body any, status int, code gen.ProblemCode) gen.Problem {
	p.t.Helper()
	var problem gen.Problem
	p.do(method, path, body, status, &problem)
	if problem.Code != code {
		p.t.Errorf("%s %s: code %s, want %s", method, path, problem.Code, code)
	}
	return problem
}

func (p *person) addApplication() {
	p.t.Helper()
	p.do(http.MethodPost, "/v1/bank-applications", map[string]any{"application_id": "app-" + p.me.Name, "private_key": p.f.key}, http.StatusCreated, nil)
}

// authorize starts the consent of a connection and follows the bank to its redirect.
func (p *person) authorize(id string) *url.URL {
	p.t.Helper()
	var a gen.Authorization
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/authorize", map[string]any{"locale": "de-DE"}, http.StatusOK, &a)
	return redirect(p.t, a.AuthorizationUrl)
}

func (p *person) callback(back *url.URL) string {
	p.t.Helper()
	rec := p.f.send(p.t, call{method: http.MethodGet, path: back.RequestURI(), cookie: p.cookies})
	to, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil || to.Path != "/de-DE/bank-access" {
		p.t.Fatalf("callback = %d to %s", rec.Code, rec.Header().Get("Location"))
	}
	return to.Query().Get("result")
}

// connect adds the application, connects the stub bank and runs the first sync.
func (p *person) connect() gen.BankConnection {
	p.t.Helper()
	p.addApplication()
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": bankstub.BankCountry}, http.StatusCreated, &c)
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		p.t.Fatalf("result = %s, log: %s", got, p.f.log)
	}
	p.f.run(p.t)
	return p.connection()
}

func (p *person) connection() gen.BankConnection {
	p.t.Helper()
	var list gen.BankConnectionList
	p.get("/v1/bank-connections", &list)
	if len(list.Items) != 1 {
		p.t.Fatalf("%d connections", len(list.Items))
	}
	return list.Items[0]
}

// duringSync runs the next queued sync, holds it before the bank answers the second page, calls
// meanwhile and lets the sync go on.
func (f *fixture) duringSync(t *testing.T, meanwhile func()) {
	t.Helper()
	reached, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	hold := func(r *http.Request) {
		if r.URL.Query().Get("continuation_key") == "" {
			return
		}
		once.Do(func() {
			close(reached)
			<-release
		})
	}
	f.hold.Store(&hold)
	done := make(chan error, 1)
	ctx := context.WithoutCancel(t.Context())
	go func() {
		_, err := f.worker.Once(ctx)
		done <- err
	}()
	select {
	case <-reached:
	case err := <-done:
		t.Fatalf("the sync ended before the second page: %v, log: %s", err, f.log)
	}
	// A failed meanwhile must not leave the sync waiting.
	free := sync.OnceFunc(func() { close(release) })
	defer free()
	meanwhile()
	free()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// run runs every queued sync.
func (f *fixture) run(t *testing.T) {
	t.Helper()
	for {
		worked, err := f.worker.Once(context.WithoutCancel(t.Context()))
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

func (p *person) accounts() []gen.Account {
	p.t.Helper()
	var list gen.AccountList
	p.get("/v1/accounts", &list)
	return list.Items
}

// account returns the account with this IBAN.
func (p *person) account(iban string) gen.Account {
	p.t.Helper()
	for _, a := range p.accounts() {
		if a.Iban != nil && *a.Iban == iban {
			return a
		}
	}
	p.t.Fatalf("no account with %s", iban)
	return gen.Account{}
}

func (p *person) transactions(query string) []gen.Transaction {
	p.t.Helper()
	var list gen.TransactionList
	p.get("/v1/transactions?limit=200"+query, &list)
	return list.Items
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.owner.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.owner.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// holdInserts stops every transaction that inserts into the table until the returned function is
// called.
func (f *fixture) holdInserts(t *testing.T, table string) (open func()) {
	t.Helper()
	f.exec(t, `CREATE FUNCTION test_wait() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN PERFORM pg_advisory_xact_lock(1); RETURN NEW; END $$`)
	f.exec(t, "CREATE TRIGGER test_wait BEFORE INSERT ON "+pgx.Identifier{table}.Sanitize()+" FOR EACH ROW EXECUTE FUNCTION test_wait()")
	ctx := context.WithoutCancel(t.Context())
	gate, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gate.Rollback(ctx) })
	if _, err := gate.Exec(ctx, "SELECT pg_advisory_xact_lock(1)"); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := gate.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// waitingForLocks reports whether at least n sessions of the database wait for a lock.
func (f *fixture) waitingForLocks(t *testing.T, n int) func() bool {
	return func() bool {
		return f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") >= n
	}
}

// household makes a household of the first person and lets the second join it.
func makeHousehold(t *testing.T, first, second *person) gen.Household {
	t.Helper()
	var h gen.Household
	first.do(http.MethodPost, "/v1/households", map[string]any{"name": "Home"}, http.StatusCreated, &h)
	first.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/invitations", map[string]any{"email": second.me.Email}, http.StatusCreated, nil)
	var received gen.ReceivedInvitationList
	second.get("/v1/invitations", &received)
	if len(received.Items) != 1 {
		t.Fatalf("%d invitations", len(received.Items))
	}
	second.do(http.MethodPost, "/v1/invitations/"+received.Items[0].Id.String()+"/accept", nil, http.StatusOK, &h)
	return h
}

func (p *person) pending() []gen.PendingTransaction {
	p.t.Helper()
	var list gen.PendingTransactionList
	p.get("/v1/pending-transactions?limit=200", &list)
	return list.Items
}
