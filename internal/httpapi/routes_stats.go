// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerStats(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_stats.go"

	for _, pattern := range []string{
		"GET /api/v1/stats/leftover",
		"GET /api/v1/stats/trend",
		"GET /api/v1/stats/categories",
		"GET /api/v1/stats/subscriptions",
	} {
		a.stub(mux, route, file, pattern, "a later issue")
	}
}
