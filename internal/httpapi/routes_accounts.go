// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider/manual"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// accountKinds are the account kinds of docs/api.md.
var accountKinds = []string{"checking", "savings", "card", "depot", "wallet", "prepaid", "cash", "other"}

// userAccountConnections are the connection kinds that take an account made
// through the API. The accounts of every other kind come from the provider.
var userAccountConnections = []storage.ConnectionKind{storage.KindManual, storage.KindBalanceOnly, storage.KindFileImport}

var (
	minShare = money.MustParse("0.01")
	maxShare = money.MustParse("100")
)

type accountView struct {
	ID           uuid.UUID `json:"id"`
	ConnectionID uuid.UUID `json:"connection_id"`
	Name         string    `json:"name"`
	Currency     string    `json:"currency"`
	Kind         string    `json:"kind"`
	SharePercent string    `json:"share_percent"`
	Archived     bool      `json:"archived"`
}

func newAccountView(a storage.Account) accountView {
	return accountView{
		ID:           a.ID,
		ConnectionID: a.ConnectionID,
		Name:         a.Name,
		Currency:     a.Currency,
		Kind:         a.Kind,
		SharePercent: a.SharePercent.String(),
		Archived:     a.Archived,
	}
}

type createAccountRequest struct {
	ConnectionID uuid.UUID `json:"connection_id"`
	Name         string    `json:"name"`
	Currency     string    `json:"currency"`
	Kind         string    `json:"kind"`
	SharePercent *string   `json:"share_percent"`
	Archived     bool      `json:"archived"`
}

type patchAccountRequest struct {
	Name         *string `json:"name"`
	SharePercent *string `json:"share_percent"`
	Archived     *bool   `json:"archived"`
}

// balanceView is a balance. Unexplained is an addition to the contract: on an
// account of a balance_only connection it is the part of the change since the
// previous balance that no transaction explains.
type balanceView struct {
	ID          uuid.UUID `json:"id"`
	AccountID   uuid.UUID `json:"account_id"`
	Amount      string    `json:"amount"`
	Currency    string    `json:"currency"`
	AsOf        string    `json:"as_of"`
	Source      string    `json:"source"`
	Unexplained *string   `json:"unexplained,omitempty"`
}

func newBalanceView(b storage.Balance) balanceView {
	return balanceView{
		ID:        b.ID,
		AccountID: b.AccountID,
		Amount:    b.Amount.Fixed(2),
		Currency:  b.Currency,
		AsOf:      b.AsOf.UTC().Format(dateLayout),
		Source:    b.Source,
	}
}

type createBalanceRequest struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	AsOf     string `json:"as_of"`
}

func registerAccounts(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/accounts", route(handle(a.requireSession(a.listAccounts))))
	mux.Handle("POST /api/v1/accounts", route(handle(a.requireSession(a.createAccount))))
	mux.Handle("GET /api/v1/accounts/{id}", route(handle(a.requireSession(a.getAccount))))
	mux.Handle("PATCH /api/v1/accounts/{id}", route(handle(a.requireSession(a.patchAccount))))
	mux.Handle("GET /api/v1/accounts/{id}/balances", route(handle(a.requireSession(a.listBalances))))
	mux.Handle("POST /api/v1/accounts/{id}/balances", route(handle(a.requireSession(a.createBalance))))
}

// parseShare reads a share percent from "0.01" to "100".
func parseShare(s string) (money.Decimal, error) {
	d, err := parseAmount("share_percent", s)
	if err != nil {
		return money.Zero, err
	}

	if d.Cmp(minShare) < 0 || d.Cmp(maxShare) > 0 {
		return money.Zero, api.Invalid("share_percent must be between 0.01 and 100")
	}

	return d, nil
}

func (a *app) listAccounts(w http.ResponseWriter, r *http.Request) error {
	out := list[accountView]{Items: []accountView{}}

	err := a.scoped(r, func(ctx context.Context) error {
		rows, err := a.store.Accounts().List(ctx)
		if err != nil {
			return err
		}

		for _, row := range rows {
			out.Items = append(out.Items, newAccountView(row))
		}

		return nil
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) createAccount(w http.ResponseWriter, r *http.Request) error {
	var req createAccountRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	name, err := checkName("name", req.Name)
	if err != nil {
		return err
	}

	currency, err := parseCurrency(req.Currency)
	if err != nil {
		return err
	}

	if !slices.Contains(accountKinds, req.Kind) {
		return api.Invalid("kind must be one of checking, savings, card, depot, wallet, prepaid, cash, other")
	}

	share := maxShare
	if req.SharePercent != nil {
		if share, err = parseShare(*req.SharePercent); err != nil {
			return err
		}
	}

	var created storage.Account

	err = a.scoped(r, func(ctx context.Context) error {
		conn, err := a.store.Connections().Get(ctx, req.ConnectionID)
		if err != nil {
			return err
		}

		if !slices.Contains(userAccountConnections, conn.Kind) {
			return api.Conflict("the accounts of this kind of connection come from the provider")
		}

		created, err = a.store.Accounts().Create(ctx, storage.Account{
			ConnectionID: conn.ID,
			Name:         name,
			Currency:     currency,
			Kind:         req.Kind,
			SharePercent: share,
			Archived:     req.Archived,
		})

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusCreated, newAccountView(created))
}

func (a *app) getAccount(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var acc storage.Account

	err = a.scoped(r, func(ctx context.Context) error {
		var err error

		acc, err = a.store.Accounts().Get(ctx, id)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, newAccountView(acc))
}

func (a *app) patchAccount(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var req patchAccountRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	var patch storage.AccountPatch

	if req.Name != nil {
		name, err := checkName("name", *req.Name)
		if err != nil {
			return err
		}

		patch.Name = &name
	}

	if req.SharePercent != nil {
		share, err := parseShare(*req.SharePercent)
		if err != nil {
			return err
		}

		patch.SharePercent = &share
	}

	patch.Archived = req.Archived

	var acc storage.Account

	err = a.scoped(r, func(ctx context.Context) error {
		var err error

		acc, err = a.store.Accounts().Update(ctx, id, patch)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, newAccountView(acc))
}

func (a *app) listBalances(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var from, to time.Time

	if s := r.URL.Query().Get("from"); s != "" {
		if from, err = parseDate("from", s); err != nil {
			return err
		}
	}

	if s := r.URL.Query().Get("to"); s != "" {
		if to, err = parseDate("to", s); err != nil {
			return err
		}
	}

	out := list[balanceView]{Items: []balanceView{}}

	err = a.scoped(r, func(ctx context.Context) error {
		acc, err := a.store.Accounts().Get(ctx, id)
		if err != nil {
			return err
		}

		conn, err := a.store.Connections().Get(ctx, acc.ConnectionID)
		if err != nil {
			return err
		}

		rows, err := a.store.Balances().List(ctx, id, from, to)
		if err != nil {
			return err
		}

		for _, b := range rows {
			out.Items = append(out.Items, newBalanceView(b))
		}

		if conn.Kind != storage.KindBalanceOnly {
			return nil
		}

		return a.explain(ctx, id, out.Items)
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

// explain fills Unexplained on the balances of a balance_only account. It
// reads every balance and entry of the account, so a date range does not
// change the figure of a balance.
func (a *app) explain(ctx context.Context, accountID uuid.UUID, shown []balanceView) error {
	all, err := a.store.Balances().List(ctx, accountID, time.Time{}, time.Time{})
	if err != nil {
		return err
	}

	amounts, err := a.store.Transactions().Amounts(ctx, accountID)
	if err != nil {
		return err
	}

	balances := make([]manual.Balance, 0, len(all))
	for _, b := range all {
		balances = append(balances, manual.Balance{ID: b.ID.String(), Amount: b.Amount, AsOf: b.AsOf})
	}

	entries := make([]manual.Entry, 0, len(amounts))
	for _, e := range amounts {
		entries = append(entries, manual.Entry{Date: e.Date, Amount: e.Amount})
	}

	byID := map[string]string{}
	for _, c := range manual.Changes(balances, entries) {
		byID[c.Balance.ID] = c.Unexplained.Fixed(2)
	}

	for i := range shown {
		if s, ok := byID[shown[i].ID.String()]; ok {
			shown[i].Unexplained = &s
		}
	}

	return nil
}

func (a *app) createBalance(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var req createBalanceRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	amount, err := parseAmount("amount", req.Amount)
	if err != nil {
		return err
	}

	currency, err := parseCurrency(req.Currency)
	if err != nil {
		return err
	}

	asOf, err := parseDate("as_of", req.AsOf)
	if err != nil {
		return err
	}

	var created storage.Balance

	err = a.scoped(r, func(ctx context.Context) error {
		acc, err := a.store.Accounts().Get(ctx, id)
		if err != nil {
			return err
		}

		conn, err := a.store.Connections().Get(ctx, acc.ConnectionID)
		if err != nil {
			return err
		}

		if !conn.Kind.Entered() {
			return api.Conflict("the balances of this account come from the provider")
		}

		created, err = a.store.Balances().Create(ctx, storage.Balance{
			AccountID: id, Amount: amount, Currency: currency, AsOf: asOf,
		})

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusCreated, newBalanceView(created))
}
