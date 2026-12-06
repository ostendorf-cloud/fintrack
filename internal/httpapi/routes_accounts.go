// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerAccounts(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_accounts.go"

	for _, pattern := range []string{
		"GET /api/v1/accounts",
		"POST /api/v1/accounts",
		"GET /api/v1/accounts/{id}",
		"PATCH /api/v1/accounts/{id}",
		"GET /api/v1/accounts/{id}/balances",
		"POST /api/v1/accounts/{id}/balances",
	} {
		a.stub(mux, route, file, pattern, "issue #4")
	}
}
