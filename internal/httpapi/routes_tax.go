// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// taxHeader is the first row of the CSV export.
var taxHeader = []string{
	"id", "booking_date", "creditor", "debtor", "remittance",
	"amount", "currency", "tax_year", "note", "category_id", "project_id",
}

func registerTax(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/tax/{year}", route(a.authed(a.listTax)))
	mux.Handle("GET /api/v1/tax/{year}/export", route(a.authed(a.exportTax)))
}

func taxYear(r *http.Request) (int, error) {
	year, err := strconv.Atoi(r.PathValue("year"))
	if err != nil || year < 1900 || year > 2999 {
		return 0, api.Invalid("year must be a four digit year")
	}

	return year, nil
}

func (a *app) taxTransactions(r *http.Request) ([]storage.TransactionView, error) {
	year, err := taxYear(r)
	if err != nil {
		return nil, err
	}

	var list []storage.TransactionView

	err = a.tenantRun(r, func(ctx context.Context) error {
		var err error

		list, err = a.store.Classification().ListTax(ctx, year)

		return err
	})

	return list, err
}

func (a *app) listTax(w http.ResponseWriter, r *http.Request) error {
	list, err := a.taxTransactions(r)
	if err != nil {
		return err
	}

	out := listResponse[classifiedTransaction]{Items: make([]classifiedTransaction, 0, len(list))}
	for _, v := range list {
		out.Items = append(out.Items, classifiedTransactionOf(v))
	}

	return api.Write(w, http.StatusOK, out)
}

// safeCell keeps a text from the bank from running as a formula when a
// spreadsheet opens the file. A cell that starts with = + - @ tab or return
// gets a leading apostrophe.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}

	return s
}

func idCell[T fmt.Stringer](id *T) string {
	if id == nil {
		return ""
	}

	return (*id).String()
}

func (a *app) exportTax(w http.ResponseWriter, r *http.Request) error {
	year, err := taxYear(r)
	if err != nil {
		return err
	}

	list, err := a.taxTransactions(r)
	if err != nil {
		return err
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tax-%d.csv"`, year))
	w.Header().Set("Cache-Control", "no-store")

	out := csv.NewWriter(w)

	rows := make([][]string, 0, len(list)+1)
	rows = append(rows, taxHeader)

	for _, v := range list {
		date := ""
		if v.BookingDate != nil {
			date = v.BookingDate.Format("2006-01-02")
		}

		flagYear, note := "", ""
		if v.TaxFlag != nil {
			flagYear, note = strconv.Itoa(v.TaxFlag.TaxYear), v.TaxFlag.Note
		}

		rows = append(rows, []string{
			v.ID.String(), date, safeCell(v.Creditor), safeCell(v.Debtor), safeCell(v.Remittance),
			v.Amount.String(), v.Currency, flagYear, safeCell(note), idCell(v.CategoryID), idCell(v.ProjectID),
		})
	}

	if err := out.WriteAll(rows); err != nil {
		// The status line is gone, so the request log carries the failure.
		return api.Internal(err)
	}

	return nil
}
