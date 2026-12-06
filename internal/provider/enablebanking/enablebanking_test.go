// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package enablebanking_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/provider/enablebanking"
)

// The payloads below are invented. The shape follows the client's own tests,
// and the field models have never run against the live API. Ids and the IBAN
// are obviously fake.

const sessionJSON = `{"session_id":"fake-session-id","status":"AUTHORIZED",` +
	`"accounts":["uid-main","uid-card"],` +
	`"accounts_data":[{"uid":"uid-main","identification_hash":"hash-main"},` +
	`{"uid":"uid-card","identification_hash":"hash-card"}],` +
	`"access":{"valid_until":"2027-03-01T12:00:00Z"}}`

const sessionNoHashJSON = `{"session_id":"fake-session-id","status":"AUTHORIZED",` +
	`"accounts":["uid-main"],"access":{"valid_until":"2027-03-01T12:00:00Z"}}`

const sessionNoEndJSON = `{"session_id":"fake-session-id","status":"AUTHORIZED",` +
	`"accounts":["uid-main"],"accounts_data":[{"uid":"uid-main","identification_hash":"hash-main"}]}`

const mainDetailsJSON = `{"uid":"uid-main","account_id":{"iban":"DE00000000000000000000"},` +
	`"name":"Main account","currency":"EUR","cash_account_type":"CACC"}`

const cardDetailsJSON = `{"uid":"uid-card","account_id":{"other":{"identification":"0000"}},` +
	`"product":"Card product","currency":"EUR","cash_account_type":"CARD"}`

const balancesJSON = `{"balances":[` +
	`{"name":"available","balance_amount":{"currency":"EUR","amount":"900.00"},"balance_type":"ITAV","reference_date":"2026-12-05"},` +
	`{"name":"expected","balance_amount":{"currency":"EUR","amount":"1.00"},"balance_type":"XPCD","reference_date":"2026-12-05"},` +
	`{"name":"booked","balance_amount":{"currency":"EUR","amount":"1234.56"},"balance_type":"CLBD","reference_date":"2026-12-04"}]}`

const (
	debitTx = `{"entry_reference":"ref-1","transaction_amount":{"currency":"EUR","amount":"12.50"},` +
		`"creditor":{"name":"Shop Example"},"debtor":{"name":"Should Not Show"},` +
		`"credit_debit_indicator":"DBIT","status":"BOOK","booking_date":"2026-12-03","value_date":"2026-12-02",` +
		`"remittance_information":["Order","0001"],"bank_transaction_code":{"code":"12"}}`
	creditTx = `{"entry_reference":"ref-2","transaction_amount":{"currency":"EUR","amount":"100.00"},` +
		`"creditor":{"name":"Should Not Show"},"debtor":{"name":"Employer Example"},` +
		`"credit_debit_indicator":"CRDT","status":"BOOK","booking_date":"2026-12-04"}`
	pendingTx = `{"entry_reference":"ref-3","transaction_amount":{"currency":"EUR","amount":"3.20"},` +
		`"creditor":{"name":"Cafe Example"},"credit_debit_indicator":"DBIT","status":"PDNG"}`
	cancelledTx = `{"entry_reference":"ref-4","transaction_amount":{"currency":"EUR","amount":"9.99"},` +
		`"credit_debit_indicator":"DBIT","status":"CNCL"}`
	idOnlyTx = `{"transaction_id":"tx-5","transaction_amount":{"currency":"EUR","amount":"-7.00"},` +
		`"creditor":{"name":"Kiosk Example"},"credit_debit_indicator":"DBIT","status":"BOOK","booking_date":"2026-12-01"}`
	noIDTx        = `{"transaction_amount":{"currency":"EUR","amount":"1.00"},"credit_debit_indicator":"DBIT","status":"BOOK"}`
	noIndicatorTx = `{"entry_reference":"ref-6","transaction_amount":{"currency":"EUR","amount":"1.00"},"status":"BOOK"}`
	badAmountTx   = `{"entry_reference":"ref-7","transaction_amount":{"currency":"EUR","amount":"twelve"},"credit_debit_indicator":"DBIT","status":"BOOK"}`
)

var testKeyPEM = sync.OnceValue(func() []byte {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}

	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
})

// fakeAPI is a server for the routes the provider calls. A nil body for a
// route answers 404.
type fakeAPI struct {
	session  string
	details  map[string]string
	balances map[string]string
	// txHandler answers the transactions route of uid-main.
	txHandler http.HandlerFunc

	mu      sync.Mutex
	queries []url.Values
}

func (f *fakeAPI) handler() http.Handler {
	mux := http.NewServeMux()

	serve := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, body)
		}
	}

	if f.session != "" {
		mux.HandleFunc("GET /sessions/fake-session-id", serve(f.session))
	}

	for uid, body := range f.details {
		mux.HandleFunc("GET /accounts/"+uid+"/details", serve(body))
	}

	for uid, body := range f.balances {
		mux.HandleFunc("GET /accounts/"+uid+"/balances", serve(body))
	}

	if f.txHandler != nil {
		mux.HandleFunc("GET /accounts/uid-main/transactions", func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			f.queries = append(f.queries, r.URL.Query())
			f.mu.Unlock()

			f.txHandler(w, r)
		})
	}

	return mux
}

func (f *fakeAPI) lastQuery(t *testing.T) url.Values {
	t.Helper()

	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.queries) == 0 {
		t.Fatal("no transactions request reached the server")
	}

	return f.queries[len(f.queries)-1]
}

func newProvider(t *testing.T, f *fakeAPI) *enablebanking.Provider {
	t.Helper()

	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)

	signer, err := eb.NewSigner("fake-app-id", testKeyPEM())
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	client, err := eb.New(signer, eb.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	return enablebanking.New(client, "fake-session-id")
}

func defaultAPI() *fakeAPI {
	return &fakeAPI{
		session:  sessionJSON,
		details:  map[string]string{"uid-main": mainDetailsJSON, "uid-card": cardDetailsJSON},
		balances: map[string]string{"uid-main": balancesJSON},
	}
}

func page(key string, items ...string) string {
	body := `{"transactions":[` + strings.Join(items, ",") + `]`
	if key != "" {
		body += `,"continuation_key":"` + key + `"`
	}

	return body + `}`
}

func respond(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, body)
	}
}

// twoPages answers the first call with a continuation key and the second
// with the rest.
func twoPages(first, second string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("continuation_key") == "" {
			respond(first)(w, r)

			return
		}

		respond(second)(w, r)
	}
}

func TestProvider_Accounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		api  func() *fakeAPI
		want []provider.Account
	}{
		{
			name: "uses the identification hash",
			api:  defaultAPI,
			want: []provider.Account{
				{ExternalID: "hash-main", Name: "Main account", Currency: "EUR", Kind: provider.Checking},
				{ExternalID: "hash-card", Name: "Card product", Currency: "EUR", Kind: provider.Card},
			},
		},
		{
			name: "falls back to the uid without a hash",
			api: func() *fakeAPI {
				f := defaultAPI()
				f.session = sessionNoHashJSON

				return f
			},
			want: []provider.Account{{ExternalID: "uid-main", Name: "Main account", Currency: "EUR", Kind: provider.Checking}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := newProvider(t, tt.api()).Accounts(context.Background())
			if err != nil {
				t.Fatalf("Accounts: %v", err)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Accounts = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestProvider_Accounts_neverExposeTheIBAN(t *testing.T) {
	t.Parallel()

	got, err := newProvider(t, defaultAPI()).Accounts(context.Background())
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}

	if text := fmt.Sprintf("%+v", got); strings.Contains(text, "DE00") {
		t.Errorf("accounts carry the IBAN: %s", text)
	}
}

func TestProvider_Balances(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		balances string
		want     []provider.Balance
	}{
		{
			name:     "prefers the booked balance over the available one",
			balances: balancesJSON,
			want: []provider.Balance{{
				Amount: money.MustParse("1234.56"), Currency: "EUR",
				AsOf: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
			}},
		},
		{
			name: "falls back to the available balance",
			balances: `{"balances":[{"balance_amount":{"currency":"EUR","amount":"50.00"},` +
				`"balance_type":"ITAV","reference_date":"2026-12-05"}]}`,
			want: []provider.Balance{{
				Amount: money.MustParse("50.00"), Currency: "EUR",
				AsOf: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
			}},
		},
		{
			name: "debit indicator makes it negative",
			balances: `{"balances":[{"balance_amount":{"currency":"EUR","amount":"80.00"},` +
				`"balance_type":"CLBD","credit_debit_indicator":"DBIT","reference_date":"2026-12-05"}]}`,
			want: []provider.Balance{{
				Amount: money.MustParse("-80.00"), Currency: "EUR",
				AsOf: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC),
			}},
		},
		{
			name: "no date leaves AsOf zero",
			balances: `{"balances":[{"balance_amount":{"currency":"EUR","amount":"5.00"},` +
				`"balance_type":"CLBD"}]}`,
			want: []provider.Balance{{Amount: money.MustParse("5.00"), Currency: "EUR"}},
		},
		{
			name:     "only an unknown type gives no balance",
			balances: `{"balances":[{"balance_amount":{"currency":"EUR","amount":"5.00"},"balance_type":"XPCD"}]}`,
			want:     []provider.Balance{},
		},
		{
			name:     "no balances",
			balances: `{"balances":[]}`,
			want:     []provider.Balance{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := defaultAPI()
			f.balances = map[string]string{"uid-main": tt.balances}

			// The route is addressed by the uid, the caller by the external id.
			got, err := newProvider(t, f).Balances(context.Background(), "hash-main")
			if err != nil {
				t.Fatalf("Balances: %v", err)
			}

			if len(got) != len(tt.want) {
				t.Fatalf("Balances = %+v, want %+v", got, tt.want)
			}

			for i := range got {
				if !got[i].Amount.Equal(tt.want[i].Amount) || got[i].Currency != tt.want[i].Currency || !got[i].AsOf.Equal(tt.want[i].AsOf) {
					t.Errorf("Balances[%d] = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestProvider_Transactions_pagesAndMapping(t *testing.T) {
	t.Parallel()

	f := defaultAPI()
	f.txHandler = twoPages(page("key-2", debitTx, creditTx), page("", pendingTx, cancelledTx, idOnlyTx))

	p := newProvider(t, f)
	ctx := context.Background()

	first, err := p.Transactions(ctx, "hash-main", "")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}

	q := f.lastQuery(t)
	if q.Get("strategy") != "longest" || q.Get("date_from") != "" || q.Get("continuation_key") != "" {
		t.Errorf("first request query = %v, want the longest strategy only", q)
	}

	if !first.More || first.NextCursor == "" || len(first.Transactions) != 2 {
		t.Fatalf("first page = More %t, cursor set %t, %d rows", first.More, first.NextCursor != "", len(first.Transactions))
	}

	second, err := p.Transactions(ctx, "hash-main", first.NextCursor)
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	q = f.lastQuery(t)
	if q.Get("continuation_key") != "key-2" {
		t.Errorf("second request continuation_key = %q, want key-2", q.Get("continuation_key"))
	}

	if second.More {
		t.Error("the last page reports More")
	}

	// The cancelled row is dropped.
	if len(second.Transactions) != 2 {
		t.Fatalf("second page has %d rows, want 2", len(second.Transactions))
	}

	all := append(append([]provider.Transaction(nil), first.Transactions...), second.Transactions...)
	byID := map[string]provider.Transaction{}

	for _, tx := range all {
		byID[tx.ExternalID] = tx
	}

	tests := []struct {
		name       string
		id         string
		status     provider.Status
		amount     string
		creditor   string
		debtor     string
		remittance string
		bankCode   string
		booking    time.Time
	}{
		{"debit is negative and names the creditor", "ref-1", provider.Booked, "-12.50", "Shop Example", "", "Order 0001", "12", time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)},
		{"credit is positive and names the debtor", "ref-2", provider.Booked, "100.00", "", "Employer Example", "", "", time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)},
		{"pending row", "ref-3", provider.Pending, "-3.20", "Cafe Example", "", "", "", time.Time{}},
		{"transaction id when no entry reference", "tx-5", provider.Booked, "-7.00", "Kiosk Example", "", "", "", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tx, ok := byID[tt.id]
			if !ok {
				t.Fatalf("no row %s", tt.id)
			}

			if tx.Status != tt.status || !tx.Amount.Equal(money.MustParse(tt.amount)) || tx.Currency != "EUR" {
				t.Errorf("row = %+v, want status %s amount %s", tx, tt.status, tt.amount)
			}

			if tx.Creditor != tt.creditor || tx.Debtor != tt.debtor || tx.Remittance != tt.remittance || tx.BankCode != tt.bankCode {
				t.Errorf("row parties = %q %q %q %q", tx.Creditor, tx.Debtor, tx.Remittance, tx.BankCode)
			}

			if !tx.BookingDate.Equal(tt.booking) {
				t.Errorf("BookingDate = %v, want %v", tx.BookingDate, tt.booking)
			}

			var raw map[string]any
			if err := json.Unmarshal(tx.Raw, &raw); err != nil {
				t.Fatalf("Raw is not JSON: %v", err)
			}

			if raw["status"] == nil {
				t.Errorf("Raw lost the payload: %s", tx.Raw)
			}
		})
	}

	// The next window starts a week before the newest booked row, 2026-12-04.
	cur := second.NextCursor
	if cur == "" {
		t.Fatal("the last page returned no cursor")
	}

	if _, err := p.Transactions(ctx, "hash-main", cur); err != nil {
		t.Fatalf("third call: %v", err)
	}

	if got := f.lastQuery(t); got.Get("date_from") != "2026-11-27" || got.Get("strategy") != "" || got.Get("continuation_key") != "" {
		t.Errorf("third request query = %v, want date_from 2026-11-27", got)
	}
}

func TestProvider_Transactions_cursorKeepsTheWindowAcrossPages(t *testing.T) {
	t.Parallel()

	// The newest booked row sits on the first page. The last page holds a
	// pending row only. The final cursor still reflects the first page.
	f := defaultAPI()
	f.txHandler = twoPages(page("key-2", creditTx), page("", pendingTx))

	p := newProvider(t, f)
	ctx := context.Background()

	first, err := p.Transactions(ctx, "hash-main", "")
	if err != nil {
		t.Fatalf("first call: %v", err)
	}

	second, err := p.Transactions(ctx, "hash-main", first.NextCursor)
	if err != nil {
		t.Fatalf("second call: %v", err)
	}

	if _, err := p.Transactions(ctx, "hash-main", second.NextCursor); err != nil {
		t.Fatalf("third call: %v", err)
	}

	if got := f.lastQuery(t).Get("date_from"); got != "2026-11-27" {
		t.Errorf("date_from = %q, want 2026-11-27", got)
	}
}

func TestProvider_Transactions_emptyResultKeepsTheCursor(t *testing.T) {
	t.Parallel()

	f := defaultAPI()
	f.txHandler = respond(page(""))

	got, err := newProvider(t, f).Transactions(context.Background(), "hash-main", "")
	if err != nil {
		t.Fatalf("Transactions: %v", err)
	}

	if got.NextCursor != "" || got.More || len(got.Transactions) != 0 {
		t.Errorf("page = %+v, want an empty page that keeps the caller's cursor", got)
	}
}

func TestProvider_Transactions_failures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		body    string
		account string
		cursor  string
		want    error
	}{
		{"row without any id", page("", noIDTx), "hash-main", "", enablebanking.ErrNoTransactionID},
		{"row without indicator", page("", noIndicatorTx), "hash-main", "", enablebanking.ErrInvalidResponse},
		{"row with a bad amount", page("", badAmountTx), "hash-main", "", enablebanking.ErrInvalidResponse},
		{"cursor from elsewhere", page(""), "hash-main", "not-a-cursor", enablebanking.ErrInvalidCursor},
		{"unknown account", page(""), "hash-other", "", enablebanking.ErrUnknownAccount},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := defaultAPI()
			f.txHandler = respond(tt.body)

			_, err := newProvider(t, f).Transactions(context.Background(), tt.account, tt.cursor)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}

			if strings.Contains(err.Error(), "twelve") {
				t.Errorf("error carries the payload value: %v", err)
			}
		})
	}
}

func TestProvider_errorMapping(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		status     int
		body       string
		retryAfter string
		check      func(t *testing.T, err error)
	}{
		{
			name: "expired consent", status: 401, body: `{"error":"EXPIRED_SESSION","message":"expired"}`,
			check: func(t *testing.T, err error) {
				t.Helper()

				if !errors.Is(err, provider.ErrConsentExpired) {
					t.Errorf("err = %v, want provider.ErrConsentExpired", err)
				}
			},
		},
		{
			name: "revoked consent", status: 401, body: `{"error":"REVOKED_SESSION","message":"revoked"}`,
			check: func(t *testing.T, err error) {
				t.Helper()

				if !errors.Is(err, provider.ErrConsentExpired) {
					t.Errorf("err = %v, want provider.ErrConsentExpired", err)
				}
			},
		},
		{
			name: "rate limited with a wait hint", status: 429, body: `{"error":"ASPSP_RATE_LIMIT_EXCEEDED"}`, retryAfter: "120",
			check: func(t *testing.T, err error) {
				t.Helper()

				var rl *provider.RateLimitedError
				if !errors.As(err, &rl) {
					t.Fatalf("err = %v, want *provider.RateLimitedError", err)
				}

				if rl.RetryAfter != 2*time.Minute {
					t.Errorf("RetryAfter = %s, want 2m", rl.RetryAfter)
				}
			},
		},
		{
			name: "rate limited without a wait hint", status: 429, body: `{}`,
			check: func(t *testing.T, err error) {
				t.Helper()

				var rl *provider.RateLimitedError
				if !errors.As(err, &rl) {
					t.Fatalf("err = %v, want *provider.RateLimitedError", err)
				}

				if rl.RetryAfter != eb.DefaultRateLimitWait {
					t.Errorf("RetryAfter = %s, want the client default", rl.RetryAfter)
				}
			},
		},
		{
			name: "other failure stays a plain error", status: 502, body: `{"error":"ASPSP_ERROR"}`,
			check: func(t *testing.T, err error) {
				t.Helper()

				var rl *provider.RateLimitedError
				if errors.Is(err, provider.ErrConsentExpired) || errors.As(err, &rl) {
					t.Errorf("err = %v, want no neutral mapping", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := defaultAPI()
			f.txHandler = func(w http.ResponseWriter, _ *http.Request) {
				if tt.retryAfter != "" {
					w.Header().Set("Retry-After", tt.retryAfter)
				}

				w.WriteHeader(tt.status)
				_, _ = fmt.Fprint(w, tt.body)
			}

			_, err := newProvider(t, f).Transactions(context.Background(), "hash-main", "")
			if err == nil {
				t.Fatal("Transactions returned no error")
			}

			tt.check(t, err)
		})
	}
}

func TestProvider_sessionStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status string
		want   error
	}{
		{"expired", "EXPIRED", provider.ErrConsentExpired},
		{"closed", "CLOSED", provider.ErrConsentExpired},
		{"revoked", "REVOKED", provider.ErrConsentExpired},
		{"cancelled", "CANCELLED", provider.ErrConsentExpired},
		{"invalid", "INVALID", provider.ErrConsentExpired},
		{"pending authorization", "PENDING_AUTHORIZATION", enablebanking.ErrSessionNotAuthorised},
		{"returned from bank", "RETURNED_FROM_BANK", enablebanking.ErrSessionNotAuthorised},
		{"unknown status", "SOMETHING_NEW", enablebanking.ErrSessionNotAuthorised},
		{"empty status", "", enablebanking.ErrSessionNotAuthorised},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := defaultAPI()
			f.session = `{"session_id":"fake-session-id","status":"` + tt.status + `"}`

			p := newProvider(t, f)

			calls := map[string]func() error{
				"Accounts": func() error { _, err := p.Accounts(context.Background()); return err },
				"ConsentExpiry": func() error {
					_, _, err := p.ConsentExpiry(context.Background())

					return err
				},
			}

			for name, call := range calls {
				err := call()
				if !errors.Is(err, tt.want) {
					t.Errorf("%s err = %v, want %v", name, err, tt.want)
				}

				// Both cases match the neutral sentinel. Only a session that
				// is not authorised also matches the provider one.
				if !errors.Is(err, provider.ErrConsentExpired) {
					t.Errorf("%s err = %v, want provider.ErrConsentExpired too", name, err)
				}

				if got, want := errors.Is(err, enablebanking.ErrSessionNotAuthorised), errors.Is(tt.want, enablebanking.ErrSessionNotAuthorised); got != want {
					t.Errorf("%s matches ErrSessionNotAuthorised = %v, want %v", name, got, want)
				}

				if err != nil && strings.Contains(err.Error(), "fake-session-id") {
					t.Errorf("%s error carries the session id: %v", name, err)
				}
			}
		})
	}
}

func TestProvider_ConsentExpiry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		session string
		want    time.Time
		wantOK  bool
	}{
		{"valid until of the session", sessionJSON, time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC), true},
		{"no end named", sessionNoEndJSON, time.Time{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := defaultAPI()
			f.session = tt.session

			got, ok, err := newProvider(t, f).ConsentExpiry(context.Background())
			if err != nil {
				t.Fatalf("ConsentExpiry: %v", err)
			}

			if ok != tt.wantOK || !got.Equal(tt.want) {
				t.Errorf("ConsentExpiry = %v, %t, want %v, %t", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestProvider_cancelledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := newProvider(t, defaultAPI()).Accounts(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// TestProvider_noClientTypeInTheOutput walks the neutral types the interface
// returns and fails when any of them reaches a type of the client.
func TestProvider_noClientTypeInTheOutput(t *testing.T) {
	t.Parallel()

	for _, v := range []any{provider.Account{}, provider.Balance{}, provider.Transaction{}, provider.Page{}} {
		seen := map[reflect.Type]bool{}

		var walk func(reflect.Type)

		walk = func(rt reflect.Type) {
			if seen[rt] {
				return
			}

			seen[rt] = true

			if strings.Contains(rt.PkgPath(), "enablebanking-go") {
				t.Errorf("%T reaches the client type %s", v, rt)
			}

			switch rt.Kind() {
			case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Chan:
				walk(rt.Elem())
			case reflect.Map:
				walk(rt.Key())
				walk(rt.Elem())
			case reflect.Struct:
				for i := range rt.NumField() {
					walk(rt.Field(i).Type)
				}
			default:
			}
		}

		walk(reflect.TypeOf(v))
	}
}
