// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerTransactions(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_transactions.go"

	for _, pattern := range []string{
		"GET /api/v1/transactions",
		"GET /api/v1/transactions/{id}",
		"POST /api/v1/accounts/{id}/transactions",
		"DELETE /api/v1/transactions/{id}",
	} {
		a.stub(mux, route, file, pattern, "issue #4")
	}

	// Issue 4 extends this handler with the own fields of a manual
	// transaction. The classification fields live in
	// routes_transactions_classify.go.
	mux.Handle("PATCH /api/v1/transactions/{id}", route(a.authed(a.patchTransaction)))
}
