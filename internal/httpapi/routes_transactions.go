// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

const (
	statusBooked  = "booked"
	statusPending = "pending"
)

type taxFlagView struct {
	TaxYear int    `json:"tax_year"`
	Note    string `json:"note"`
}

type transactionView struct {
	ID           uuid.UUID    `json:"id"`
	AccountID    uuid.UUID    `json:"account_id"`
	Status       string       `json:"status"`
	Amount       string       `json:"amount"`
	Currency     string       `json:"currency"`
	Creditor     string       `json:"creditor"`
	Debtor       string       `json:"debtor"`
	Remittance   string       `json:"remittance"`
	BankCode     string       `json:"bank_code"`
	ExternalID   string       `json:"external_id"`
	BookingDate  *string      `json:"booking_date"`
	ValueDate    *string      `json:"value_date"`
	CategoryID   *uuid.UUID   `json:"category_id"`
	ProjectID    *uuid.UUID   `json:"project_id"`
	TaxFlag      *taxFlagView `json:"tax_flag"`
	ManualFields []string     `json:"manual_fields"`
	TagIDs       []uuid.UUID  `json:"tag_ids"`
	Source       string       `json:"source"`
}

// newTransactionView never carries the raw payload.
func newTransactionView(t storage.Transaction) transactionView {
	v := transactionView{
		ID:           t.ID,
		AccountID:    t.AccountID,
		Status:       t.Status,
		Amount:       t.Amount.Fixed(2),
		Currency:     t.Currency,
		Creditor:     t.Creditor,
		Debtor:       t.Debtor,
		Remittance:   t.Remittance,
		BankCode:     t.BankCode,
		ExternalID:   t.ExternalID,
		BookingDate:  optionalDate(t.BookingDate),
		ValueDate:    optionalDate(t.ValueDate),
		CategoryID:   t.CategoryID,
		ProjectID:    t.ProjectID,
		ManualFields: t.ManualFields,
		// Issue #5 fills the tags.
		TagIDs: []uuid.UUID{},
		Source: t.Source,
	}

	if v.ManualFields == nil {
		v.ManualFields = []string{}
	}

	if t.TaxYear != nil {
		v.TaxFlag = &taxFlagView{TaxYear: *t.TaxYear, Note: t.TaxNote}
	}

	return v
}

type createTransactionRequest struct {
	Status      string  `json:"status"`
	Amount      string  `json:"amount"`
	Currency    string  `json:"currency"`
	Creditor    string  `json:"creditor"`
	Debtor      string  `json:"debtor"`
	Remittance  string  `json:"remittance"`
	BankCode    string  `json:"bank_code"`
	BookingDate string  `json:"booking_date"`
	ValueDate   *string `json:"value_date"`

	deferred
}

// patchTransactionRequest holds the own fields of a manual transaction. The
// embedded fields belong to issue #5.
type patchTransactionRequest struct {
	Status      *string `json:"status"`
	Amount      *string `json:"amount"`
	Currency    *string `json:"currency"`
	Creditor    *string `json:"creditor"`
	Debtor      *string `json:"debtor"`
	Remittance  *string `json:"remittance"`
	BookingDate *string `json:"booking_date"`
	ValueDate   *string `json:"value_date"`

	deferred
}

func registerTransactions(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/transactions", route(handle(a.requireSession(a.listTransactions))))
	mux.Handle("GET /api/v1/transactions/{id}", route(handle(a.requireSession(a.getTransaction))))
	mux.Handle("PATCH /api/v1/transactions/{id}", route(handle(a.requireSession(a.patchManualTransaction))))
	mux.Handle("POST /api/v1/accounts/{id}/transactions", route(handle(a.requireSession(a.createTransaction))))
	mux.Handle("DELETE /api/v1/transactions/{id}", route(handle(a.requireSession(a.deleteTransaction))))
}

func checkStatus(field, s string) (string, error) {
	if s != statusBooked && s != statusPending {
		return "", api.Invalid(field + " must be booked or pending")
	}

	return s, nil
}

// parseTransactionFilter reads the query of the list route.
func parseTransactionFilter(q url.Values) (storage.TransactionFilter, error) {
	var (
		f   storage.TransactionFilter
		err error
	)

	for _, p := range []struct {
		name string
		into **uuid.UUID
	}{
		{"account_id", &f.AccountID},
		{"category_id", &f.CategoryID},
		{"project_id", &f.ProjectID},
	} {
		raw := q.Get(p.name)
		if raw == "" {
			continue
		}

		id, perr := uuid.Parse(raw)
		if perr != nil {
			return f, api.Invalid(p.name + " must be a UUID")
		}

		*p.into = &id
	}

	if q.Get("tag_id") != "" {
		return f, errDeferred()
	}

	if raw := q.Get("status"); raw != "" {
		if f.Status, err = checkStatus("status", raw); err != nil {
			return f, err
		}
	}

	if raw := q.Get("from"); raw != "" {
		if f.From, err = parseDate("from", raw); err != nil {
			return f, err
		}
	}

	if raw := q.Get("to"); raw != "" {
		if f.To, err = parseDate("to", raw); err != nil {
			return f, err
		}
	}

	for _, p := range []struct {
		name string
		into **money.Decimal
	}{
		{"min_amount", &f.MinAmount},
		{"max_amount", &f.MaxAmount},
	} {
		raw := q.Get(p.name)
		if raw == "" {
			continue
		}

		d, perr := parseAmount(p.name, raw)
		if perr != nil {
			return f, perr
		}

		*p.into = &d
	}

	if raw := q.Get("tax_flag"); raw != "" {
		b, perr := strconv.ParseBool(raw)
		if perr != nil {
			return f, api.Invalid("tax_flag must be true or false")
		}

		f.TaxFlag = &b
	}

	f.Query = q.Get("q")
	if err := checkText("q", f.Query, maxName); err != nil {
		return f, err
	}

	return f, nil
}

func (a *app) listTransactions(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()

	f, err := parseTransactionFilter(q)
	if err != nil {
		return err
	}

	limit, err := parseLimit(r)
	if err != nil {
		return err
	}

	if raw := q.Get("cursor"); raw != "" {
		c, err := decodeCursor(raw)
		if err != nil {
			return err
		}

		f.After = &c
	}

	// One row more tells whether another page follows.
	f.Limit = limit + 1

	out := list[transactionView]{Items: []transactionView{}}

	err = a.scoped(r, func(ctx context.Context) error {
		rows, err := a.store.Transactions().List(ctx, f)
		if err != nil {
			return err
		}

		if len(rows) > limit {
			rows = rows[:limit]
			last := rows[limit-1]
			out.NextCursor = encodeCursor(storage.TransactionCursor{Date: last.BookingDate, ID: last.ID})
		}

		for _, t := range rows {
			out.Items = append(out.Items, newTransactionView(t))
		}

		return nil
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) getTransaction(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var t storage.Transaction

	err = a.scoped(r, func(ctx context.Context) error {
		var err error

		t, err = a.store.Transactions().Get(ctx, id)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, newTransactionView(t))
}

func (a *app) createTransaction(w http.ResponseWriter, r *http.Request) error {
	accountID, err := pathID(r)
	if err != nil {
		return err
	}

	var req createTransactionRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	if req.present(false) {
		return errDeferred()
	}

	row, err := req.row()
	if err != nil {
		return err
	}

	var created storage.Transaction

	err = a.scoped(r, func(ctx context.Context) error {
		acc, err := a.store.Accounts().Get(ctx, accountID)
		if err != nil {
			return err
		}

		conn, err := a.store.Connections().Get(ctx, acc.ConnectionID)
		if err != nil {
			return err
		}

		if !conn.Kind.Entered() {
			return api.Conflict("the transactions of this account come from the provider")
		}

		row.AccountID = acc.ID
		if row.Currency == "" {
			row.Currency = acc.Currency
		}

		created, err = a.store.Transactions().CreateManual(ctx, row)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusCreated, newTransactionView(created))
}

// row validates the request and builds the ledger row. An empty currency is
// left for the account to fill.
func (req createTransactionRequest) row() (storage.Transaction, error) {
	var (
		t   storage.Transaction
		err error
	)

	t.Status = statusBooked
	if req.Status != "" {
		if t.Status, err = checkStatus("status", req.Status); err != nil {
			return t, err
		}
	}

	if t.Amount, err = parseAmount("amount", req.Amount); err != nil {
		return t, err
	}

	if req.Currency != "" {
		if t.Currency, err = parseCurrency(req.Currency); err != nil {
			return t, err
		}
	}

	if req.BookingDate == "" {
		return t, api.Invalid("booking_date is required")
	}

	if t.BookingDate, err = parseDate("booking_date", req.BookingDate); err != nil {
		return t, err
	}

	if req.ValueDate != nil {
		if t.ValueDate, err = parseDate("value_date", *req.ValueDate); err != nil {
			return t, err
		}
	}

	for _, f := range []struct {
		name string
		in   string
		out  *string
	}{
		{"creditor", req.Creditor, &t.Creditor},
		{"debtor", req.Debtor, &t.Debtor},
		{"remittance", req.Remittance, &t.Remittance},
		{"bank_code", req.BankCode, &t.BankCode},
	} {
		if err := checkText(f.name, f.in, maxText); err != nil {
			return t, err
		}

		*f.out = f.in
	}

	return t, nil
}

func (a *app) deleteTransaction(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	err = a.scoped(r, func(ctx context.Context) error {
		t, err := a.store.Transactions().Get(ctx, id)
		if err != nil {
			return err
		}

		if t.Source != storage.SourceManual {
			return api.Conflict("a transaction of a provider cannot be deleted")
		}

		return a.store.Transactions().DeleteManual(ctx, id)
	})
	if err != nil {
		return err
	}

	api.NoContent(w)

	return nil
}

// patchManualTransaction changes the own fields of a manual transaction. The fields
// category_id, project_id, tax_flag and tag_ids belong to issue #5 and answer
// 501 until it replaces this check with its own handling.
func (a *app) patchManualTransaction(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var req patchTransactionRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	if req.present(true) {
		return errDeferred()
	}

	patch, err := req.patch()
	if err != nil {
		return err
	}

	var updated storage.Transaction

	err = a.scoped(r, func(ctx context.Context) error {
		t, err := a.store.Transactions().Get(ctx, id)
		if err != nil {
			return err
		}

		if t.Source != storage.SourceManual {
			return api.Conflict("the amount, the dates and the parties of a provider transaction are read only")
		}

		updated, err = a.store.Transactions().UpdateManual(ctx, id, patch)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, newTransactionView(updated))
}

// patch validates the own fields. A date cannot be cleared.
func (req patchTransactionRequest) patch() (storage.TransactionPatch, error) {
	var p storage.TransactionPatch

	if req.Status != nil {
		status, err := checkStatus("status", *req.Status)
		if err != nil {
			return p, err
		}

		p.Status = &status
	}

	if req.Amount != nil {
		amount, err := parseAmount("amount", *req.Amount)
		if err != nil {
			return p, err
		}

		p.Amount = &amount
	}

	if req.Currency != nil {
		currency, err := parseCurrency(*req.Currency)
		if err != nil {
			return p, err
		}

		p.Currency = &currency
	}

	for _, d := range []struct {
		name string
		in   *string
		out  **string
	}{
		{"creditor", req.Creditor, &p.Creditor},
		{"debtor", req.Debtor, &p.Debtor},
		{"remittance", req.Remittance, &p.Remittance},
	} {
		if d.in == nil {
			continue
		}

		if err := checkText(d.name, *d.in, maxText); err != nil {
			return p, err
		}

		*d.out = d.in
	}

	if req.BookingDate != nil {
		t, err := parseDate("booking_date", *req.BookingDate)
		if err != nil {
			return p, err
		}

		p.BookingDate = &t
	}

	if req.ValueDate != nil {
		t, err := parseDate("value_date", *req.ValueDate)
		if err != nil {
			return p, err
		}

		p.ValueDate = &t
	}

	return p, nil
}
