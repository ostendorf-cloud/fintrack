// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerRules(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_rules.go"

	for _, pattern := range []string{
		"GET /api/v1/rules",
		"POST /api/v1/rules",
		"PATCH /api/v1/rules/{id}",
		"DELETE /api/v1/rules/{id}",
		"POST /api/v1/rules/apply",
	} {
		a.stub(mux, route, file, pattern, "issue #5")
	}
}
