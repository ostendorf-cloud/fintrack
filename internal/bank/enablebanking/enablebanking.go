// SPDX-License-Identifier: Elastic-2.0

// Package enablebanking is the bank.Provider on top of the Enable Banking API.
package enablebanking

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

const (
	psuType = "personal"
	service = "AIS"
	// defaultConsent is asked for when the bank names no maximum.
	defaultConsent = 90 * 24 * time.Hour
	// consentMargin keeps the asked end below the limit when clocks differ a little.
	consentMargin = time.Minute
	// maxPages bounds one transaction read.
	maxPages = 1000
)

var (
	_ bank.Provider = (*Provider)(nil)
	_ bank.Client   = (*client)(nil)
)

// Provider makes Enable Banking clients.
type Provider struct {
	baseURL string
	http    *http.Client
	now     func() time.Time
}

// New returns a Provider for the API at baseURL. An empty baseURL means the production API and a
// nil httpClient a client with a timeout. Redirects are never followed. Plain http is accepted for
// a loopback host and for a host name without a dot, such as a Compose service.
func New(baseURL string, httpClient *http.Client) *Provider {
	if baseURL == "" {
		baseURL = eb.ProductionURL
	}

	h := &http.Client{Timeout: 30 * time.Second}
	if httpClient != nil {
		copied := *httpClient
		h = &copied
	}
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	// The library takes plain http for loopback names only, so a service name is swapped in below.
	if u, err := url.Parse(baseURL); err == nil && u.Scheme == "http" && isServiceName(u.Hostname()) {
		next := h.Transport
		if next == nil {
			next = http.DefaultTransport
		}
		h.Transport = hostRewrite{host: u.Host, next: next}
		u.Host = "localhost"
		baseURL = u.String()
	}

	return &Provider{baseURL: baseURL, http: h, now: time.Now}
}

func isServiceName(host string) bool {
	return host != "" && host != "localhost" && !strings.ContainsAny(host, ".:")
}

type hostRewrite struct {
	host string
	next http.RoundTripper
}

func (t hostRewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Host, r.Host = t.host, t.host

	return t.next.RoundTrip(r)
}

// Client implements bank.Provider. It sends no request.
func (p *Provider) Client(c bank.Credentials) (bank.Client, error) {
	signer, err := eb.NewSigner(c.ApplicationID, []byte(c.PrivateKey.Reveal()))
	if err != nil {
		return nil, fmt.Errorf("enablebanking: read key: %w", bank.ErrRejected)
	}

	api, err := eb.New(signer, eb.WithBaseURL(p.baseURL), eb.WithHTTPClient(p.http))
	if err != nil {
		return nil, errors.New("enablebanking: invalid base URL")
	}

	return &client{api: api, now: p.now}, nil
}

type client struct {
	api *eb.Client
	now func() time.Time
}

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

func (c *client) aspsps(ctx context.Context, country string) ([]eb.ASPSP, error) {
	list, err := c.api.ListASPSPs(ctx, eb.ListASPSPsOptions{Country: country, PSUType: psuType, Service: service})
	if err != nil {
		return nil, mapError(err)
	}

	return list, nil
}

// Banks implements bank.Client.
func (c *client) Banks(ctx context.Context, country string) ([]bank.Bank, error) {
	if !countryPattern.MatchString(country) {
		return nil, errors.New("enablebanking: list banks: invalid country")
	}

	list, err := c.aspsps(ctx, country)
	if err != nil {
		return nil, err
	}

	out := make([]bank.Bank, 0, len(list))
	for _, a := range list {
		out = append(out, bank.Bank{Name: a.Name, Country: a.Country})
	}

	return out, nil
}

// Authorize implements bank.Client.
func (c *client) Authorize(ctx context.Context, r bank.ConsentRequest) (string, error) {
	if !countryPattern.MatchString(r.Bank.Country) {
		return "", bank.ErrUnknownBank
	}

	list, err := c.aspsps(ctx, r.Bank.Country)
	if err != nil {
		return "", err
	}

	for _, a := range list {
		if a.Name != r.Bank.Name || a.Country != r.Bank.Country {
			continue
		}

		validity := a.MaximumConsentValidity
		if validity <= 0 {
			validity = defaultConsent
		}
		if validity > 2*consentMargin {
			validity -= consentMargin
		}

		resp, err := c.api.StartAuth(ctx, eb.StartAuthRequest{
			ASPSP:       eb.ASPSPRef{Name: a.Name, Country: a.Country},
			State:       r.State,
			RedirectURL: r.RedirectURL,
			ValidUntil:  c.now().UTC().Add(validity),
			PSUType:     psuType,
		})
		if err != nil {
			return "", mapError(err)
		}

		// The person's browser opens this address, so no other scheme passes.
		if u, err := url.Parse(resp.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return "", errors.New("enablebanking: start auth: invalid address")
		}

		return resp.URL, nil
	}

	return "", bank.ErrUnknownBank
}

// CreateSession implements bank.Client.
func (c *client) CreateSession(ctx context.Context, code string) (bank.Session, error) {
	s, err := c.api.CreateSession(ctx, code)
	if err != nil {
		return bank.Session{}, mapError(err)
	}

	out := bank.Session{ID: secret.String(s.ID), ValidUntil: s.ValidUntil, Accounts: []bank.Account{}}
	for _, a := range s.Accounts {
		// Without a uid the bank gives no access to the account.
		if a.UID == "" {
			continue
		}
		out.Accounts = append(out.Accounts, mapAccount(a))
	}

	return out, nil
}

// EndSession implements bank.Client.
func (c *client) EndSession(ctx context.Context, sessionID secret.String) error {
	if err := c.api.DeleteSession(ctx, sessionID.Reveal()); err != nil {
		return mapError(err)
	}

	return nil
}

// balanceOrder puts booked balances before available ones and, among them, the most current
// first: interim booked, closing booked, opening booked, previously closed booked, interim
// available, closing available, expected.
var balanceOrder = []eb.BalanceType{
	eb.BalanceInterimBooked,
	eb.BalanceClosingBooked,
	eb.BalanceOpeningBooked,
	eb.BalancePreviouslyClosedBooked,
	eb.BalanceInterimAvailable,
	eb.BalanceClosingAvailable,
	eb.BalanceExpected,
}

// Balance implements bank.Client. A balance without a date counts for today.
func (c *client) Balance(ctx context.Context, uid string) (bank.Balance, bool, error) {
	all, err := c.api.GetBalances(ctx, uid)
	if err != nil {
		return bank.Balance{}, false, mapError(err)
	}

	b, ok := eb.PickBalance(all, balanceOrder...)
	if !ok {
		return bank.Balance{}, false, nil
	}

	if !amountPattern.MatchString(b.Amount.Value) || !currencyPattern.MatchString(b.Amount.Currency) {
		return bank.Balance{}, false, errors.New("enablebanking: get balances: invalid amount")
	}

	amount := b.Amount.Value
	if b.CreditDebitIndicator == string(eb.CreditDebitDebit) {
		amount = signed(amount, true)
	}

	day := b.ReferenceDate
	if day.IsZero() {
		day = b.LastChangeDateTime
	}
	if day.IsZero() {
		day = c.now().UTC()
	}

	return bank.Balance{Amount: amount, Currency: b.Amount.Currency, Date: day.Format(time.DateOnly)}, true, nil
}

// Transactions implements bank.Client.
func (c *client) Transactions(ctx context.Context, uid, from string, yield func([]bank.Transaction) error) error {
	req := eb.TransactionsRequest{AccountUID: uid}
	if from == "" {
		req.Strategy = eb.StrategyLongest
	} else {
		day, err := time.Parse(time.DateOnly, from)
		if err != nil {
			return errors.New("enablebanking: get transactions: invalid start date")
		}
		req.DateFrom = day
	}

	seen := map[string]bool{}
	for range maxPages {
		page, err := c.api.GetTransactions(ctx, req)
		if err != nil {
			return mapError(err)
		}

		rows, err := mapPage(page.Transactions, from)
		if err != nil {
			return err
		}

		if err := yield(rows); err != nil {
			return err
		}

		if page.ContinuationKey == "" {
			return nil
		}
		if seen[page.ContinuationKey] {
			break
		}
		seen[page.ContinuationKey] = true
		req.ContinuationKey = page.ContinuationKey
	}

	return errors.New("enablebanking: get transactions: the pages do not end")
}
