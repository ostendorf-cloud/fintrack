// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerTags(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_tags.go"

	for _, pattern := range []string{
		"GET /api/v1/tags",
		"POST /api/v1/tags",
		"DELETE /api/v1/tags/{id}",
	} {
		a.stub(mux, route, file, pattern, "issue #5")
	}
}
