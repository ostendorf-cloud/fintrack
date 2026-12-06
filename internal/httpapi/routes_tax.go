// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerTax(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_tax.go"

	for _, pattern := range []string{
		"GET /api/v1/tax/{year}",
		"GET /api/v1/tax/{year}/export",
	} {
		a.stub(mux, route, file, pattern, "a later issue")
	}
}
