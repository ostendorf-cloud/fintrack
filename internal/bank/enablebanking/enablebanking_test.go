// SPDX-License-Identifier: Elastic-2.0

package enablebanking_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/fintrack/internal/bank"
	"github.com/ostendorf-cloud/fintrack/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/fintrack/internal/bankstub"
	"github.com/ostendorf-cloud/fintrack/internal/secret"
)

var testKey = sync.OnceValue(func() secret.String {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}

	return secret.String(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
})

var today = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

func newClient(t *testing.T, baseURL string, h *http.Client) bank.Client {
	t.Helper()

	c, err := enablebanking.New(baseURL, h).Client(bank.Credentials{ApplicationID: "app", PrivateKey: testKey()})
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func serve(t *testing.T, h http.Handler) string {
	t.Helper()

	server := httptest.NewServer(h)
	t.Cleanup(server.Close)

	return server.URL
}

func setup(t *testing.T) (*bankstub.Server, bank.Client) {
	t.Helper()

	stub := bankstub.New(bankstub.Options{Now: func() time.Time { return today }})

	return stub, newClient(t, serve(t, stub), nil)
}

var request = bank.ConsentRequest{
	Bank:        bank.Bank{Name: bankstub.BankName, Country: bankstub.BankCountry},
	State:       "the-state",
	RedirectURL: "http://app.test/callback",
}

func connect(t *testing.T, c bank.Client) bank.Session {
	t.Helper()

	address, err := c.Authorize(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	back, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || back.Query().Get("state") != request.State {
		t.Fatalf("redirect: %v", resp.Header.Get("Location"))
	}

	session, err := c.CreateSession(t.Context(), back.Query().Get("code"))
	if err != nil {
		t.Fatal(err)
	}

	return session
}

func read(ctx context.Context, c bank.Client, uid, from string) (pages [][]bank.Transaction, err error) {
	err = c.Transactions(ctx, uid, from, func(p []bank.Transaction) error {
		pages = append(pages, p)

		return nil
	})

	return pages, err
}

func checkClean(t *testing.T, err error, more ...string) {
	t.Helper()

	for _, s := range append(bankstub.Sensitive(), more...) {
		if s != "" && strings.Contains(err.Error(), s) {
			t.Errorf("error %q holds %q", err, s)
		}
	}
}

func TestConnectAndRead(t *testing.T) {
	t.Parallel()

	_, c := setup(t)

	banks, err := c.Banks(t.Context(), "DE")
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]bank.Bank{request.Bank}, banks); diff != "" {
		t.Error(diff)
	}

	session := connect(t, c)
	if left := time.Until(session.ValidUntil); left <= 0 {
		t.Error("no end of the consent")
	}
	if len(session.Accounts) != 2 {
		t.Fatalf("accounts: %d", len(session.Accounts))
	}
	current := session.Accounts[0]
	want := bank.Account{
		UID: current.UID, IdentificationHash: "stub-hash-current", IBAN: bankstub.CurrentIBAN,
		Name: bankstub.CurrentName, Currency: "EUR", Kind: bank.KindCurrent,
	}
	if diff := cmp.Diff(want, current); diff != "" {
		t.Error(diff)
	}

	again := connect(t, c).Accounts[0]
	if again.UID == current.UID || again.IdentificationHash != current.IdentificationHash {
		t.Error("a new session needs a new uid and the same hash")
	}

	balance, ok, err := c.Balance(t.Context(), current.UID)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if balance.Currency != "EUR" || balance.Date != "2026-12-25" || balance.Amount == "" {
		t.Errorf("balance: %+v", balance)
	}

	pages, err := read(t.Context(), c, current.UID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 {
		t.Fatalf("pages: %d", len(pages))
	}

	var booked, pending, duplicates, unreferenced int
	for _, p := range pages {
		for _, tx := range p {
			if !tx.Booked {
				pending++

				continue
			}
			booked++
			switch tx.Reference {
			case bankstub.DuplicateReference:
				duplicates++
			case "":
				unreferenced++
				if tx.Amount != bankstub.ShopAmount || tx.CounterpartyName != bankstub.ShopName ||
					tx.CounterpartyIBAN != bankstub.ShopIBAN || tx.Purpose != bankstub.ShopPurpose ||
					tx.BookingDate != "2026-12-20" || len(tx.Raw) == 0 {
					t.Errorf("debit: %+v", tx)
				}
			case "STUB-C-2":
				if tx.Amount != bankstub.SalaryAmount || tx.CounterpartyName != bankstub.EmployerName {
					t.Errorf("credit: %+v", tx)
				}
			}
		}
	}
	if booked != 7 || pending != 1 || duplicates != 2 || unreferenced != 1 {
		t.Errorf("booked %d, pending %d, duplicates %d, unreferenced %d", booked, pending, duplicates, unreferenced)
	}

	pages, err = read(t.Context(), c, current.UID, "2026-12-13")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		for _, tx := range p {
			if tx.BookingDate < "2026-12-13" {
				t.Errorf("row before the start: %s", tx.BookingDate)
			}
		}
	}

	if err := c.EndSession(t.Context(), session.ID); err != nil {
		t.Fatal(err)
	}
	_, _, err = c.Balance(t.Context(), current.UID)
	if !errors.Is(err, bank.ErrConsentRevoked) {
		t.Errorf("after the end: %v", err)
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		breakIt func(*bankstub.Server)
		want    error
	}{
		"expired":      {(*bankstub.Server).ExpireSessions, bank.ErrConsentExpired},
		"revoked":      {(*bankstub.Server).RevokeSessions, bank.ErrConsentRevoked},
		"rate limited": {func(s *bankstub.Server) { s.SetRateLimited(true) }, bank.ErrRateLimited},
		"rejected":     {func(s *bankstub.Server) { s.SetRejectApplications(true) }, bank.ErrRejected},
		"failed page":  {func(s *bankstub.Server) { s.FailPage(2) }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			stub, c := setup(t)
			session := connect(t, c)
			uid := session.Accounts[0].UID
			tc.breakIt(stub)

			_, err := read(t.Context(), c, uid, "")
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("got %v", err)
			}
			checkClean(t, err, uid, session.ID.Reveal())
		})
	}
}

func TestUnknownBankAndBadKey(t *testing.T) {
	t.Parallel()

	_, c := setup(t)
	r := request
	r.Bank.Name = "Other Bank"
	if _, err := c.Authorize(t.Context(), r); !errors.Is(err, bank.ErrUnknownBank) {
		t.Errorf("got %v", err)
	}

	_, err := enablebanking.New("", nil).Client(bank.Credentials{ApplicationID: "app", PrivateKey: "not a key"})
	if !errors.Is(err, bank.ErrRejected) {
		t.Errorf("got %v", err)
	}
}

func TestYieldErrorEndsRead(t *testing.T) {
	t.Parallel()

	_, c := setup(t)
	uid := connect(t, c).Accounts[0].UID
	stop := errors.New("stop")
	calls := 0
	err := c.Transactions(t.Context(), uid, "", func([]bank.Transaction) error {
		calls++

		return stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("calls %d, %v", calls, err)
	}
}

func answer(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
}

func TestMapping(t *testing.T) {
	t.Parallel()

	const rest = `"transaction_amount":{"currency":"EUR","amount":"7.77"},"credit_debit_indicator":"DBIT"`

	for name, tc := range map[string]struct {
		entry   string
		want    []string // booking date and amount
		invalid bool
	}{
		"value date":           {`{"status":"BOOK",` + rest + `,"value_date":"2026-12-01"}`, []string{"2026-12-01 -7.77"}, false},
		"transaction date":     {`{"status":"BOOK",` + rest + `,"transaction_date":"2026-12-02"}`, []string{"2026-12-02 -7.77"}, false},
		"no date":              {`{"status":"BOOK",` + rest + `}`, nil, true},
		"bad amount":           {`{"status":"BOOK","booking_date":"2026-12-01","transaction_amount":{"currency":"EUR","amount":"7,77"},"credit_debit_indicator":"DBIT"}`, nil, true},
		"no direction":         {`{"status":"BOOK","booking_date":"2026-12-01","transaction_amount":{"currency":"EUR","amount":"7.77"}}`, nil, true},
		"pending without date": {`{"status":"PDNG",` + rest + `}`, nil, false},
		"canceled":             {`{"status":"CNCL","booking_date":"2026-12-01",` + rest + `}`, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c := newClient(t, serve(t, answer(`{"transactions":[`+tc.entry+`]}`)), nil)
			pages, err := read(t.Context(), c, "uid", "")
			if tc.invalid {
				if err == nil {
					t.Fatal("no error")
				}
				checkClean(t, err, "7.77", "7,77")

				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, p := range pages {
				for _, tx := range p {
					got = append(got, tx.BookingDate+" "+tx.Amount)
				}
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestBalanceOrder(t *testing.T) {
	t.Parallel()

	balance := func(kind, amount string) string {
		return `{"balance_type":"` + kind + `","balance_amount":{"currency":"EUR","amount":"` + amount + `"}}`
	}
	c := newClient(t, serve(t, answer(`{"balances":[`+balance("ITAV", "1")+`,`+balance("CLBD", "2")+`,`+balance("ITBD", "3")+`]}`)), nil)

	got, ok, err := c.Balance(t.Context(), "uid")
	if err != nil || !ok || got.Amount != "3" {
		t.Errorf("got %+v %v %v", got, ok, err)
	}

	c = newClient(t, serve(t, answer(`{"balances":[]}`)), nil)
	if _, ok, err := c.Balance(t.Context(), "uid"); ok || err != nil {
		t.Errorf("empty: %v %v", ok, err)
	}
}

func TestNoRedirect(t *testing.T) {
	t.Parallel()

	followed := false
	target := serve(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	c := newClient(t, serve(t, http.RedirectHandler(target, http.StatusTemporaryRedirect)), &http.Client{})

	err := c.EndSession(t.Context(), "session-secret")
	if err == nil || followed {
		t.Fatalf("followed %v, %v", followed, err)
	}
	checkClean(t, err, "session-secret")
}

func TestServiceNameOverHTTP(t *testing.T) {
	t.Parallel()

	address := strings.TrimPrefix(serve(t, bankstub.New(bankstub.Options{})), "http://")
	h := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}}

	if _, err := newClient(t, "http://bank-stub:8091", h).Banks(t.Context(), "DE"); err != nil {
		t.Fatal(err)
	}

	_, err := enablebanking.New("http://bank.example.com", nil).Client(bank.Credentials{ApplicationID: "app", PrivateKey: testKey()})
	if err == nil {
		t.Error("plain http to a public host passed")
	}
}

// The text of a transport error names the address, which holds the id of a session or an account.
func TestNetworkErrorsHoldNoIdentifier(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	c, err := enablebanking.New(server.URL, nil).Client(bank.Credentials{ApplicationID: "app", PrivateKey: testKey()})
	if err != nil {
		t.Fatal(err)
	}
	_, _, balance := c.Balance(t.Context(), "account-uid-1")
	for name, err := range map[string]error{
		"end session": c.EndSession(t.Context(), "session-id-1"),
		"balance":     balance,
		"transactions": c.Transactions(t.Context(), "account-uid-1", "", func([]bank.Transaction) error {
			return nil
		}),
	} {
		if err == nil || strings.Contains(err.Error(), "session-id-1") || strings.Contains(err.Error(), "account-uid-1") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
