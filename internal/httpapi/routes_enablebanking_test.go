// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/fintrack/internal/httpapi"
	"github.com/ostendorf-cloud/fintrack/internal/sealedsession"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// Fixtures, not secrets. The test hunts for each of them in every answer and
// every log line.
const (
	fakeSessionID = "session-id-fixture-8f3a"
	fakeCode      = "code-fixture-71bd"
	fakeAuthURL   = "https://bank.example/authorise?x=1"
	fakeIBAN      = "DE00000000000000000000"
)

var sessionKey = bytes.Repeat([]byte{7}, sealedsession.KeyBytes)

// callbackURL is the redirect URL the test environments configure. It differs
// from the production default, so a constant in the handler would show.
const callbackURL = "https://sandbox.example.test/return"

var errUpstream = errors.New("upstream down")

// fakeBank is a canned Enable Banking client that records its requests.
type fakeBank struct {
	mu sync.Mutex

	banks      []enablebanking.ASPSP
	listErr    error
	startErr   error
	startURL   string
	session    *enablebanking.Session
	sessionErr error

	listed  []enablebanking.ListASPSPsOptions
	started []enablebanking.StartAuthRequest
	codes   []string
}

func newFakeBank() *fakeBank {
	return &fakeBank{
		banks: []enablebanking.ASPSP{
			{Name: "Test Bank", Country: "DE", BIC: "TESTDE00", MaximumConsentValidity: 30 * 24 * time.Hour},
			{Name: "Other Bank", Country: "DE"},
		},
		startURL: fakeAuthURL,
		session: &enablebanking.Session{
			ID:         fakeSessionID,
			Status:     enablebanking.SessionAuthorized,
			ValidUntil: time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC),
			Accounts: []enablebanking.AccountResource{
				{AccountID: enablebanking.AccountIdentification{IBAN: fakeIBAN}},
			},
		},
	}
}

func (f *fakeBank) ListASPSPs(_ context.Context, opts enablebanking.ListASPSPsOptions) ([]enablebanking.ASPSP, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.listed = append(f.listed, opts)

	return f.banks, f.listErr
}

func (f *fakeBank) StartAuth(_ context.Context, req enablebanking.StartAuthRequest) (*enablebanking.StartAuthResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.started = append(f.started, req)

	if f.startErr != nil {
		return nil, f.startErr
	}

	return &enablebanking.StartAuthResponse{URL: f.startURL}, nil
}

func (f *fakeBank) CreateSession(_ context.Context, code string) (*enablebanking.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.codes = append(f.codes, code)

	return f.session, f.sessionErr
}

// lastState is the state the API sent to the bank in the latest start.
func (f *fakeBank) lastState(t *testing.T) string {
	t.Helper()

	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.started) == 0 {
		t.Fatal("no authorisation was started")
	}

	return f.started[len(f.started)-1].State
}

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.now = c.now.Add(d)
}

// logBuffer collects log lines from any goroutine.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.String()
}

// ebEnv is a logged in caller of handlers with a fake bank.
type ebEnv struct {
	t     *testing.T
	h     http.Handler
	bank  *fakeBank
	store *fakeStore
	clock *fakeClock
	logs  *logBuffer

	cookies []*http.Cookie
	header  http.Header

	// answers collects every response body, to hunt for secrets.
	answers []string
}

// hashSlots limits how many environments hash a password at once. Every
// environment derives one Argon2 hash, and a burst of them starves the other
// login tests of the package, which then see a 503.
var hashSlots = make(chan struct{}, 2)

func newEBEnv(t *testing.T, enabled bool) *ebEnv {
	t.Helper()

	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()

	e := &ebEnv{
		t:     t,
		bank:  newFakeBank(),
		store: &fakeStore{},
		clock: &fakeClock{now: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)},
		logs:  &logBuffer{},
	}

	h, _ := buildHandlersWith(t, 100, 1000, e.store, func(d *httpapi.Deps) {
		d.Logger = slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
		d.Now = e.clock.Now

		if enabled {
			d.EnableBanking = e.bank
			d.SessionKey = sessionKey
			d.CallbackURL = callbackURL
		}
	})

	e.h = h.Public
	e.cookies = login(t, h.Public)

	me := do(h.Public, "GET", "/api/v1/me", "", e.cookies, nil)

	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	e.header = http.Header{"X-Csrf-Token": {body.CSRFToken}}

	return e
}

func (e *ebEnv) call(method, path, body string) *httptest.ResponseRecorder {
	e.t.Helper()

	rec := do(e.h, method, path, body, e.cookies, e.header)
	e.answers = append(e.answers, rec.Body.String())

	return rec
}

// connection creates a connection of kind and returns its id.
func (e *ebEnv) connection(kind string) string {
	e.t.Helper()

	rec := e.call("POST", "/api/v1/provider-connections", `{"kind":"`+kind+`","name":"Bank"}`)
	if rec.Code != http.StatusCreated {
		e.t.Fatalf("create connection = %d: %s", rec.Code, rec.Body)
	}

	return id(e.t, decodeMap(e.t, rec))
}

func (e *ebEnv) start(conn string) *httptest.ResponseRecorder {
	e.t.Helper()

	return e.call("POST", "/api/v1/provider-connections/"+conn+"/authorisation", `{"bank_name":"Test Bank","country":"DE"}`)
}

func (e *ebEnv) finish(conn, state, code string) *httptest.ResponseRecorder {
	e.t.Helper()

	body, err := json.Marshal(map[string]string{"state": state, "code": code})
	if err != nil {
		e.t.Fatal(err)
	}

	return e.call("POST", "/api/v1/provider-connections/"+conn+"/authorisation/finish", string(body))
}

// stored reads the connection from the store, as the sync will.
func (e *ebEnv) stored(conn string) storage.Connection {
	e.t.Helper()

	var got storage.Connection

	tenant := e.store.users[userEmail].TenantID

	err := e.store.WithTenant(context.Background(), tenant, func(ctx context.Context) error {
		for _, c := range mustList(ctx, e.store) {
			if c.ID.String() == conn {
				got = c
			}
		}

		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}

	return got
}

func mustList(ctx context.Context, s *fakeStore) []storage.Connection {
	list, err := s.Connections().List(ctx)
	if err != nil {
		panic(err)
	}

	return list
}

// setStatus stores a status the way a sync does.
func (e *ebEnv) setStatus(conn, status string) {
	e.t.Helper()

	tenant := e.store.users[userEmail].TenantID
	c := e.stored(conn)

	err := e.store.WithTenant(context.Background(), tenant, func(ctx context.Context) error {
		_, err := e.store.Connections().SetSync(ctx, c.ID, storage.ConnectionSync{Status: status, ConsentExpiresAt: c.ConsentExpiresAt})

		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
}

// noSecrets fails when an answer or a log line carries a secret value.
func (e *ebEnv) noSecrets(secrets ...string) {
	e.t.Helper()

	secrets = append(secrets, fakeSessionID, fakeCode, fakeIBAN)

	if len(e.bank.started) > 0 {
		secrets = append(secrets, e.bank.started[len(e.bank.started)-1].State)
	}

	hay := append([]string{e.logs.String()}, e.answers...)

	for _, s := range secrets {
		for _, h := range hay {
			if strings.Contains(h, s) {
				e.t.Errorf("a secret value appears in an answer or a log line: %q", h)
			}
		}
	}
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("answer is not JSON: %v: %s", err, rec.Body)
	}

	return m
}

func TestListBanks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		enabled  bool
		query    string
		listErr  error
		status   int
		wantCode string
	}{
		{name: "known country", enabled: true, query: "?country=DE", status: http.StatusOK},
		{name: "missing country", enabled: true, query: "", status: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "lower case", enabled: true, query: "?country=de", status: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "three letters", enabled: true, query: "?country=DEU", status: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "digit", enabled: true, query: "?country=D1", status: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "upstream fails", enabled: true, query: "?country=DE", listErr: errUpstream, status: http.StatusBadGateway, wantCode: "bad_gateway"},
		{name: "not configured", enabled: false, query: "?country=DE", status: http.StatusServiceUnavailable, wantCode: "unavailable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEBEnv(t, tt.enabled)
			e.bank.listErr = tt.listErr

			rec := e.call("GET", "/api/v1/enablebanking/banks"+tt.query, "")
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}

			if tt.wantCode != "" && errorCode(t, rec) != tt.wantCode {
				t.Errorf("code = %q, want %q", errorCode(t, rec), tt.wantCode)
			}

			if tt.status != http.StatusOK {
				return
			}

			if got := e.bank.listed[0].Country; got != "DE" {
				t.Errorf("client country = %q, want DE", got)
			}

			items, ok := decodeMap(t, rec)["items"].([]any)
			if !ok || len(items) != 2 {
				t.Fatalf("items = %v, want two banks", decodeMap(t, rec)["items"])
			}

			first := obj(t, items[0])
			if len(first) != 2 || first["name"] != "Test Bank" || first["country"] != "DE" {
				t.Errorf("first bank = %v, want only name and country", first)
			}
		})
	}
}

func TestCreateConnection_enableBankingStartsPending(t *testing.T) {
	t.Parallel()

	tests := []struct {
		kind       string
		wantStatus string
	}{
		{"enablebanking", "pending"},
		{"mock", "active"},
		{"manual", "active"},
		{"file_import", "active"},
	}

	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			t.Parallel()

			e := newEBEnv(t, true)
			rec := e.call("POST", "/api/v1/provider-connections", `{"kind":"`+tt.kind+`","name":"Bank"}`)

			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body)
			}

			got := decodeMap(t, rec)
			if got["status"] != tt.wantStatus {
				t.Errorf("status = %v, want %s", got["status"], tt.wantStatus)
			}

			if got["consent_expires_at"] != nil {
				t.Errorf("consent_expires_at = %v, want null", got["consent_expires_at"])
			}
		})
	}
}

func TestStartAuthorisation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		enabled  bool
		kind     string
		status   string
		body     string
		startErr error
		noURL    bool
		conn     string
		want     int
		wantCode string
	}{
		{name: "pending connection", enabled: true, kind: "enablebanking", want: http.StatusOK},
		{name: "expired connection", enabled: true, kind: "enablebanking", status: "expired", want: http.StatusOK},
		{name: "active connection", enabled: true, kind: "enablebanking", status: "active", want: http.StatusConflict, wantCode: "conflict"},
		{name: "error connection", enabled: true, kind: "enablebanking", status: "error", want: http.StatusConflict, wantCode: "conflict"},
		{name: "other kind", enabled: true, kind: "mock", want: http.StatusConflict, wantCode: "conflict"},
		{name: "unknown connection", enabled: true, kind: "enablebanking", conn: "00000000-0000-4000-8000-000000000000", want: http.StatusNotFound, wantCode: "not_found"},
		{name: "malformed id", enabled: true, kind: "enablebanking", conn: "nope", want: http.StatusNotFound, wantCode: "not_found"},
		{name: "unknown bank", enabled: true, kind: "enablebanking", body: `{"bank_name":"No Bank","country":"DE"}`, want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "bank of another country", enabled: true, kind: "enablebanking", body: `{"bank_name":"Test Bank","country":"FR"}`, want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "empty bank name", enabled: true, kind: "enablebanking", body: `{"bank_name":"","country":"DE"}`, want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "lower case country", enabled: true, kind: "enablebanking", body: `{"bank_name":"Test Bank","country":"de"}`, want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "unknown field", enabled: true, kind: "enablebanking", body: `{"bank_name":"Test Bank","country":"DE","x":1}`, want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "bank start fails", enabled: true, kind: "enablebanking", startErr: errUpstream, want: http.StatusBadGateway, wantCode: "bad_gateway"},
		{name: "bank answers no url", enabled: true, kind: "enablebanking", noURL: true, want: http.StatusBadGateway, wantCode: "bad_gateway"},
		{name: "not configured", enabled: false, kind: "enablebanking", want: http.StatusServiceUnavailable, wantCode: "unavailable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEBEnv(t, tt.enabled)
			e.bank.startErr = tt.startErr

			if tt.noURL {
				e.bank.startURL = ""
			}

			conn := e.connection(tt.kind)
			if tt.status != "" {
				e.setStatus(conn, tt.status)
			}

			if tt.conn != "" {
				conn = tt.conn
			}

			body := tt.body
			if body == "" {
				body = `{"bank_name":"Test Bank","country":"DE"}`
			}

			rec := e.call("POST", "/api/v1/provider-connections/"+conn+"/authorisation", body)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}

			if tt.wantCode != "" && errorCode(t, rec) != tt.wantCode {
				t.Errorf("code = %q, want %q", errorCode(t, rec), tt.wantCode)
			}

			e.noSecrets()

			if tt.want != http.StatusOK {
				if tt.conn == "" && e.stored(conn).Auth.Started() {
					t.Error("a refused start stored an authorisation")
				}

				return
			}

			got := decodeMap(t, rec)
			if len(got) != 1 || got["url"] != fakeAuthURL {
				t.Errorf("answer = %v, want only the bank url", got)
			}

			req := e.bank.started[0]
			if req.State == "" || req.RedirectURL != callbackURL {
				t.Errorf("start request = state %d bytes, redirect %q", len(req.State), req.RedirectURL)
			}

			// The bank caps the consent at 30 days.
			if want := e.clock.Now().Add(30 * 24 * time.Hour); !req.ValidUntil.Equal(want) {
				t.Errorf("valid until = %v, want %v", req.ValidUntil, want)
			}

			auth := e.stored(conn).Auth
			if !auth.Started() || auth.BankName != "Test Bank" || auth.BankCountry != "DE" {
				t.Errorf("stored authorisation = %+v", auth)
			}

			if want := e.clock.Now().Add(15 * time.Minute); !auth.ExpiresAt.Equal(want) {
				t.Errorf("state expires at %v, want %v", auth.ExpiresAt, want)
			}

			if bytes.Contains(auth.StateHash, []byte(req.State)) {
				t.Error("the stored value holds the state itself")
			}
		})
	}
}

func TestStartAuthorisation_stateIsRandom(t *testing.T) {
	t.Parallel()

	e := newEBEnv(t, true)
	conn := e.connection("enablebanking")

	seen := map[string]bool{}

	for range 3 {
		if rec := e.start(conn); rec.Code != http.StatusOK {
			t.Fatalf("start = %d: %s", rec.Code, rec.Body)
		}

		seen[e.bank.lastState(t)] = true
	}

	if len(seen) != 3 {
		t.Errorf("%d distinct states in 3 starts, want 3", len(seen))
	}
}

func TestFinishAuthorisation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		enabled  bool
		started  bool
		state    func(real string) string
		elapsed  time.Duration
		session  func(*enablebanking.Session)
		sessErr  error
		kind     string
		code     string
		want     int
		wantCode string
		wantLog  string
		active   bool
	}{
		{name: "right state", enabled: true, started: true, want: http.StatusOK, active: true},
		{name: "last moment of the window", enabled: true, started: true, elapsed: 15*time.Minute - time.Second, want: http.StatusOK, active: true},
		{name: "state expired", enabled: true, started: true, elapsed: 15 * time.Minute, want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "different state", enabled: true, started: true, state: func(string) string { return "other-state" }, want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "prefix of the state", enabled: true, started: true, state: func(s string) string { return s[:len(s)-1] }, want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "no authorisation started", enabled: true, want: http.StatusConflict, wantCode: "conflict"},
		{name: "other kind", enabled: true, kind: "mock", want: http.StatusConflict, wantCode: "conflict"},
		{name: "empty code", enabled: true, started: true, code: "-", want: http.StatusBadRequest, wantCode: "invalid_argument"},
		{name: "bank exchange fails", enabled: true, started: true, sessErr: errUpstream, want: http.StatusBadGateway, wantCode: "bad_gateway"},
		{name: "session has no status", enabled: true, started: true, session: func(s *enablebanking.Session) { s.Status = "" }, want: http.StatusOK, active: true},
		{name: "session authorised", enabled: true, started: true, session: func(s *enablebanking.Session) { s.Status = enablebanking.SessionAuthorized }, want: http.StatusOK, active: true},
		{name: "session cancelled", enabled: true, started: true, session: func(s *enablebanking.Session) { s.Status = enablebanking.SessionCancelled }, want: http.StatusBadRequest, wantCode: "invalid_argument", wantLog: "session_status=CANCELLED"},
		{name: "session pending", enabled: true, started: true, session: func(s *enablebanking.Session) { s.Status = enablebanking.SessionPendingAuthorization }, want: http.StatusBadRequest, wantCode: "invalid_argument", wantLog: "session_status=PENDING_AUTHORIZATION"},
		{name: "bank names no end", enabled: true, started: true, session: func(s *enablebanking.Session) { s.ValidUntil = time.Time{} }, want: http.StatusOK, active: true},
		{name: "not configured", enabled: false, want: http.StatusServiceUnavailable, wantCode: "unavailable"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEBEnv(t, tt.enabled)
			e.bank.sessionErr = tt.sessErr

			if tt.session != nil {
				tt.session(e.bank.session)
			}

			kind := tt.kind
			if kind == "" {
				kind = "enablebanking"
			}

			conn := e.connection(kind)
			state := "never-started"

			if tt.started {
				if rec := e.start(conn); rec.Code != http.StatusOK {
					t.Fatalf("start = %d: %s", rec.Code, rec.Body)
				}

				state = e.bank.lastState(t)
			}

			if tt.state != nil {
				state = tt.state(state)
			}

			e.clock.advance(tt.elapsed)

			code := fakeCode
			if tt.code == "-" {
				code = ""
			}

			rec := e.finish(conn, state, code)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}

			if tt.wantCode != "" && errorCode(t, rec) != tt.wantCode {
				t.Errorf("code = %q, want %q", errorCode(t, rec), tt.wantCode)
			}

			e.noSecrets(state)

			if tt.wantLog != "" && !strings.Contains(e.logs.String(), tt.wantLog) {
				t.Errorf("log lacks %q: %s", tt.wantLog, e.logs.String())
			}

			stored := e.stored(conn)

			if !tt.active {
				if stored.Status == storage.StatusActive && kind == "enablebanking" {
					t.Error("a refused finish activated the connection")
				}

				if len(stored.ProviderSession) != 0 {
					t.Error("a refused finish stored a session")
				}

				return
			}

			got := decodeMap(t, rec)
			if got["status"] != "active" || got["consent_expires_at"] == nil {
				t.Errorf("answer = %v, want active with a consent end", got)
			}

			for _, key := range []string{"session", "provider_session", "state", "auth_state_hash"} {
				if _, ok := got[key]; ok {
					t.Errorf("answer has the field %q", key)
				}
			}

			if stored.Auth.Started() {
				t.Error("the authorisation stays stored after finish")
			}

			if bytes.Contains(stored.ProviderSession, []byte(fakeSessionID)) {
				t.Error("the session id is stored in clear")
			}

			plain, err := sealedsession.Open(sessionKey, sealedsession.ConnectionAAD(stored.ID), stored.ProviderSession)
			if err != nil || string(plain) != fakeSessionID {
				t.Errorf("stored session opens to %q, %v", plain, err)
			}

			wantEnd := e.bank.session.ValidUntil
			if wantEnd.IsZero() {
				wantEnd = e.clock.Now().Add(90 * 24 * time.Hour)
			}

			if !stored.ConsentExpiresAt.Equal(wantEnd) {
				t.Errorf("consent ends %v, want %v", stored.ConsentExpiresAt, wantEnd)
			}

			if len(e.bank.codes) != 1 || e.bank.codes[0] != fakeCode {
				t.Errorf("the bank got codes %v, want the one from the request", e.bank.codes)
			}
		})
	}
}

func TestFinishAuthorisation_replay(t *testing.T) {
	t.Parallel()

	e := newEBEnv(t, true)
	conn := e.connection("enablebanking")

	if rec := e.start(conn); rec.Code != http.StatusOK {
		t.Fatalf("start = %d: %s", rec.Code, rec.Body)
	}

	state := e.bank.lastState(t)

	if rec := e.finish(conn, state, fakeCode); rec.Code != http.StatusOK {
		t.Fatalf("first finish = %d: %s", rec.Code, rec.Body)
	}

	rec := e.finish(conn, state, fakeCode)
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "conflict" {
		t.Errorf("replay = %d %s, want 409 conflict", rec.Code, rec.Body)
	}

	if len(e.bank.codes) != 1 {
		t.Errorf("the bank saw %d code exchanges, want 1", len(e.bank.codes))
	}

	// An active connection takes no new authorisation either.
	if rec := e.start(conn); rec.Code != http.StatusConflict {
		t.Errorf("start on an active connection = %d, want 409", rec.Code)
	}

	e.noSecrets(state)
}

func TestFinishAuthorisation_retryAfterBankFailure(t *testing.T) {
	t.Parallel()

	e := newEBEnv(t, true)
	conn := e.connection("enablebanking")

	if rec := e.start(conn); rec.Code != http.StatusOK {
		t.Fatalf("start = %d: %s", rec.Code, rec.Body)
	}

	state := e.bank.lastState(t)
	e.bank.sessionErr = errUpstream

	if rec := e.finish(conn, state, fakeCode); rec.Code != http.StatusBadGateway {
		t.Fatalf("failing finish = %d, want 502", rec.Code)
	}

	e.bank.sessionErr = nil

	if rec := e.finish(conn, state, fakeCode); rec.Code != http.StatusOK {
		t.Errorf("retry = %d, want 200: %s", rec.Code, rec.Body)
	}

	e.noSecrets(state)
}

func TestFinishAuthorisation_expiredConnectionReauthorises(t *testing.T) {
	t.Parallel()

	e := newEBEnv(t, true)
	conn := e.connection("enablebanking")

	if rec := e.start(conn); rec.Code != http.StatusOK {
		t.Fatalf("start = %d: %s", rec.Code, rec.Body)
	}

	if rec := e.finish(conn, e.bank.lastState(t), fakeCode); rec.Code != http.StatusOK {
		t.Fatalf("finish = %d: %s", rec.Code, rec.Body)
	}

	e.setStatus(conn, "expired")

	if rec := e.start(conn); rec.Code != http.StatusOK {
		t.Fatalf("start on expired = %d: %s", rec.Code, rec.Body)
	}

	if rec := e.finish(conn, e.bank.lastState(t), fakeCode); rec.Code != http.StatusOK {
		t.Fatalf("second finish = %d: %s", rec.Code, rec.Body)
	}

	if got := e.stored(conn).Status; got != storage.StatusActive {
		t.Errorf("status = %q, want active", got)
	}

	e.noSecrets()
}

func TestStartAuthorisation_lapsedConsent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status string
		left   time.Duration
		want   int
	}{
		{"stored expiring and lapsed", storage.StatusExpiring, -time.Hour, http.StatusOK},
		{"stored active and lapsed", storage.StatusActive, -time.Hour, http.StatusOK},
		{"stored expiring and running", storage.StatusExpiring, time.Hour, http.StatusConflict},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			e := newEBEnv(t, true)
			conn := e.connection("enablebanking")
			c := e.stored(conn)
			tenant := e.store.users[userEmail].TenantID

			err := e.store.WithTenant(context.Background(), tenant, func(ctx context.Context) error {
				_, err := e.store.Connections().SetSync(ctx, c.ID, storage.ConnectionSync{
					Status: tt.status, ConsentExpiresAt: e.clock.Now().Add(tt.left),
				})

				return err
			})
			if err != nil {
				t.Fatal(err)
			}

			if rec := e.start(conn); rec.Code != tt.want {
				t.Fatalf("start = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestEnableBankingRoutes_needASession(t *testing.T) {
	t.Parallel()

	e := newEBEnv(t, true)
	conn := e.connection("enablebanking")

	for _, route := range []string{
		"GET /api/v1/enablebanking/banks?country=DE",
		"POST /api/v1/provider-connections/" + conn + "/authorisation",
		"POST /api/v1/provider-connections/" + conn + "/authorisation/finish",
	} {
		method, path, _ := strings.Cut(route, " ")

		if rec := do(e.h, method, path, "", nil, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without session = %d, want 401", route, rec.Code)
		}
	}
}

func TestNewHandler_enableBankingNeedsAKey(t *testing.T) {
	t.Parallel()

	_, err := httpapi.NewHandler(httpapi.Deps{EnableBanking: newFakeBank(), SessionKey: []byte("short")})
	if err == nil || !strings.Contains(err.Error(), "session key") {
		t.Errorf("err = %v, want a session key problem", err)
	}
}

func TestNewHandler_enableBankingNeedsACallbackURL(t *testing.T) {
	t.Parallel()

	_, err := httpapi.NewHandler(httpapi.Deps{EnableBanking: newFakeBank(), SessionKey: sessionKey})
	if err == nil || !strings.Contains(err.Error(), "callback url") {
		t.Errorf("err = %v, want a callback url problem", err)
	}
}
