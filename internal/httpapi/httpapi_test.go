// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/account"
	"github.com/ostendorf-cloud/govue/health"
	"github.com/ostendorf-cloud/govue/session"

	"github.com/ostendorf-cloud/fintrack/internal/httpapi"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/memstore"
	ledgersync "github.com/ostendorf-cloud/fintrack/internal/sync"
)

// testKey is a fixture, not a secret.
var testKey = []byte("0123456789abcdef0123456789abcdef")

const (
	userEmail    = "operator@example.org"
	userPassword = "correct horse battery staple"
)

type fakeStore struct {
	// The in memory store serves the ledger repositories and the tenant
	// scope. Users and login stay with the fake.
	*memstore.Store

	users map[string]storage.User

	// ledger backs the classification repositories, see store_classify_test.go.
	ledger memLedger

	// onLedger makes Classification serve the transactions of the in memory
	// store, which the ledger routes write, instead of memLedger.
	onLedger bool
}

func (f *fakeStore) WithLogin(ctx context.Context, _ string, fn func(context.Context) error) error {
	return fn(ctx)
}

func (f *fakeStore) Tenants() storage.TenantRepository { return nil }
func (f *fakeStore) Users() storage.UserRepository     { return fakeUsers{f} }

type fakeUsers struct{ s *fakeStore }

func (fakeUsers) Create(context.Context, storage.User) (storage.User, error) {
	return storage.User{}, nil
}

func (fakeUsers) Get(context.Context, uuid.UUID) (storage.User, error) {
	return storage.User{}, storage.ErrNotFound
}

func (u fakeUsers) FindByEmail(_ context.Context, email string) (storage.User, error) {
	user, ok := u.s.users[email]
	if !ok {
		return storage.User{}, storage.ErrNotFound
	}

	return user, nil
}

func newHandlers(t *testing.T, loginBurst int) httpapi.Handlers {
	t.Helper()

	return newHandlersWithRate(t, loginBurst, 1000)
}

func newHandlersWithRate(t *testing.T, loginBurst, rateBurst int) httpapi.Handlers {
	t.Helper()

	return newHandlersWithStore(t, loginBurst, rateBurst, &fakeStore{})
}

// newHandlersWithStore builds the handlers on store, so a test can seed it.
func newHandlersWithStore(t *testing.T, loginBurst, rateBurst int, store *fakeStore) httpapi.Handlers {
	t.Helper()

	h, _ := buildHandlers(t, loginBurst, rateBurst, store)

	return h
}

// buildHandlers also returns the sync service, so a test can wait for a run.
func buildHandlers(t *testing.T, loginBurst, rateBurst int, store *fakeStore) (httpapi.Handlers, *ledgersync.Service) {
	t.Helper()

	return buildHandlersWith(t, loginBurst, rateBurst, store, nil)
}

// buildHandlersWith lets a test change the dependencies before the build.
func buildHandlersWith(t *testing.T, loginBurst, rateBurst int, store *fakeStore, tweak func(*httpapi.Deps)) (httpapi.Handlers, *ledgersync.Service) {
	t.Helper()

	hasher, err := account.NewHasher(account.HasherConfig{})
	if err != nil {
		t.Fatalf("NewHasher: %v", err)
	}

	hash, err := hasher.HashPassword(context.Background(), userPassword)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	sessions, err := session.New(session.Config{Store: session.NewMemoryStore(nil, 10), AllowPlainHTTP: true})
	if err != nil {
		t.Fatalf("session.New: %v", err)
	}

	if store.Store == nil {
		store.Store = memstore.New()
	}

	store.users = map[string]storage.User{
		userEmail: {ID: uuid.New(), TenantID: uuid.New(), Email: userEmail, PasswordHash: hash},
	}

	syncer := ledgersync.New(store, ledgersync.MockFactory(time.Now), slog.New(slog.DiscardHandler), time.Now)

	deps := httpapi.Deps{
		Logger:         slog.New(slog.DiscardHandler),
		Store:          store,
		Sessions:       sessions,
		Hasher:         hasher,
		Health:         health.New(),
		Sync:           syncer,
		CSRFKey:        testKey,
		AllowPlainHTTP: true,
		RateLimitBurst: rateBurst,
		RateLimitPer:   time.Minute,
		LoginBurst:     loginBurst,
		LoginPer:       time.Minute,
	}

	if tweak != nil {
		tweak(&deps)
	}

	h, err := httpapi.NewHandler(deps)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}

	return h, syncer
}

func do(h http.Handler, method, path, body string, cookies []*http.Cookie, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	for _, c := range cookies {
		req.AddCookie(c)
	}

	for k, v := range header {
		req.Header[k] = v
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func loginBody(email, password string) string {
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})

	return string(b)
}

func login(t *testing.T, h http.Handler) []*http.Cookie {
	t.Helper()

	rec := do(h, "POST", "/api/v1/auth/login", loginBody(userEmail, userPassword), nil, nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("login status = %d, body %s", rec.Code, rec.Body)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login set no cookie")
	}

	return cookies
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %v: %s", err, rec.Body)
	}

	return body.Error.Code
}

func TestLogin(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 100)

	tests := []struct {
		name     string
		body     string
		status   int
		wantCode string
	}{
		{"right credentials", loginBody(userEmail, userPassword), http.StatusNoContent, ""},
		{"email case is ignored", loginBody("Operator@Example.org", userPassword), http.StatusNoContent, ""},
		{"wrong password", loginBody(userEmail, "not the password"), http.StatusUnauthorized, "unauthenticated"},
		{"unknown user", loginBody("nobody@example.org", userPassword), http.StatusUnauthorized, "unauthenticated"},
		{"missing password", loginBody(userEmail, ""), http.StatusBadRequest, "invalid_argument"},
		{"unknown field", `{"email":"a@example.org","password":"x","totp":"1"}`, http.StatusBadRequest, "invalid_argument"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := do(h.Public, "POST", "/api/v1/auth/login", tt.body, nil, nil)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tt.status, rec.Body)
			}

			if tt.wantCode != "" && errorCode(t, rec) != tt.wantCode {
				t.Errorf("code = %q, want %q", errorCode(t, rec), tt.wantCode)
			}
		})
	}
}

func TestLogin_rateLimitedPerEmail(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 2)

	var last *httptest.ResponseRecorder

	for range 3 {
		last = do(h.Public, "POST", "/api/v1/auth/login", loginBody(userEmail, "wrong"), nil, nil)
	}

	if last.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", last.Code)
	}

	if got := errorCode(t, last); got != "rate_limited" {
		t.Errorf("code = %q, want rate_limited", got)
	}

	if last.Header().Get("Retry-After") == "" {
		t.Error("429 carries no Retry-After header")
	}
}

func TestSharedRateLimit_usesContractCode(t *testing.T) {
	t.Parallel()

	h := newHandlersWithRate(t, 100, 1)

	var last *httptest.ResponseRecorder

	for range 2 {
		last = do(h.Public, "GET", "/api/v1/me", "", nil, nil)
	}

	if last.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", last.Code)
	}

	if got := errorCode(t, last); got != "rate_limited" {
		t.Errorf("code = %q, want rate_limited", got)
	}

	if last.Header().Get("Retry-After") == "" {
		t.Error("429 carries no Retry-After header")
	}
}

func TestLogin_oversizedBody(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 100)
	body := `{"email":"` + strings.Repeat("a", 2<<20) + `"}`

	rec := do(h.Public, "POST", "/api/v1/auth/login", body, nil, nil)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}

	if got := errorCode(t, rec); got != "payload_too_large" {
		t.Errorf("code = %q, want payload_too_large", got)
	}
}

func TestMe(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 100)

	if rec := do(h.Public, "GET", "/api/v1/me", "", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without session status = %d, want 401", rec.Code)
	}

	rec := do(h.Public, "GET", "/api/v1/me", "", login(t, h.Public), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}

	var me struct {
		ID        string `json:"id"`
		Email     string `json:"email"`
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}

	if me.Email != userEmail || me.ID == "" || me.CSRFToken == "" {
		t.Errorf("me = %+v", me)
	}
}

func TestLogout(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 100)
	cookies := login(t, h.Public)

	me := do(h.Public, "GET", "/api/v1/me", "", cookies, nil)

	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if rec := do(h.Public, "POST", "/api/v1/auth/logout", "", cookies, nil); rec.Code != http.StatusForbidden || errorCode(t, rec) != "permission_denied" {
		t.Fatalf("logout without token = %d %s, want 403 permission_denied", rec.Code, rec.Body)
	}

	header := http.Header{"X-Csrf-Token": {body.CSRFToken}}
	if rec := do(h.Public, "POST", "/api/v1/auth/logout", "", cookies, header); rec.Code != http.StatusNoContent {
		t.Fatalf("logout with token = %d, want 204", rec.Code)
	}

	if rec := do(h.Public, "GET", "/api/v1/me", "", cookies, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("session survived logout, status %d", rec.Code)
	}
}

func TestRegisterRouteDoesNotExist(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 100)

	for _, path := range []string{"/api/v1/auth/register", "/api/v1/register", "/register"} {
		if rec := do(h.Public, "POST", path, `{}`, nil, nil); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestPublicHidesAdminPaths(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 100)

	for _, path := range []string{"/metrics", "/healthz", "/readyz"} {
		if rec := do(h.Public, "GET", path, "", nil, nil); rec.Code != http.StatusNotFound {
			t.Errorf("public GET %s = %d, want 404", path, rec.Code)
		}

		if rec := do(h.Admin, "GET", path, "", nil, nil); rec.Code != http.StatusOK {
			t.Errorf("admin GET %s = %d, want 200", path, rec.Code)
		}
	}
}

// documentedRoutes reads every route table row of docs/api.md.
func documentedRoutes(t *testing.T) []string {
	t.Helper()

	raw, err := os.ReadFile("../../docs/api.md")
	if err != nil {
		t.Fatalf("read docs/api.md: %v", err)
	}

	row := regexp.MustCompile("(?m)^\\| (GET|POST|PATCH|PUT|DELETE)\\s+\\| `(/api/v1[^`]*)`")

	var routes []string

	for _, m := range row.FindAllStringSubmatch(string(raw), -1) {
		routes = append(routes, m[1]+" "+m[2])
	}

	if len(routes) == 0 {
		t.Fatal("docs/api.md lists no route")
	}

	return routes
}

func TestEveryDocumentedRouteIsServed(t *testing.T) {
	t.Parallel()

	h := newHandlers(t, 100)
	cookies := login(t, h.Public)

	me := do(h.Public, "GET", "/api/v1/me", "", cookies, nil)

	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(me.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	header := http.Header{"X-Csrf-Token": {body.CSRFToken}}
	idPart := regexp.MustCompile(`\{[a-z]+\}`)

	implemented := map[string]bool{
		"POST /api/v1/auth/login":  true,
		"POST /api/v1/auth/logout": true,
		"GET /api/v1/me":           true,
	}

	// The routes of issue 5 have their own tests in classify_test.go.
	for _, route := range classifyRoutes {
		implemented[route] = true
	}

	// The routes of issue 4 have their own tests in ledger_test.go. They still
	// answer 401 without a session, before any validation.
	ledger := func(route string) bool {
		return strings.Contains(route, "/provider-connections") || strings.Contains(route, "/accounts") ||
			strings.Contains(route, "/transactions") || strings.Contains(route, "/enablebanking/")
	}

	for _, route := range documentedRoutes(t) {
		if implemented[route] {
			continue
		}

		method, path, _ := strings.Cut(route, " ")
		path = idPart.ReplaceAllString(path, "2026")

		if rec := do(h.Public, method, path, "", nil, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without session = %d, want 401", route, rec.Code)
		}

		if ledger(route) {
			continue
		}

		rec := do(h.Public, method, path, "", cookies, header)
		if rec.Code != http.StatusNotImplemented || errorCode(t, rec) != "not_implemented" {
			t.Errorf("%s with session = %d %s, want 501 not_implemented", route, rec.Code, rec.Body)
		}
	}
}

func TestNewHandler_reportsEveryMissingDependency(t *testing.T) {
	t.Parallel()

	_, err := httpapi.NewHandler(httpapi.Deps{})
	if err == nil {
		t.Fatal("NewHandler accepted empty dependencies")
	}

	for _, want := range []string{"logger", "store", "sessions", "hasher", "health", "sync", "csrf key"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q: %v", want, err)
		}
	}
}
