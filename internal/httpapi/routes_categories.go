// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerCategories(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_categories.go"

	for _, pattern := range []string{
		"GET /api/v1/categories",
		"POST /api/v1/categories",
		"PATCH /api/v1/categories/{id}",
		"DELETE /api/v1/categories/{id}",
	} {
		a.stub(mux, route, file, pattern, "issue #5")
	}
}
