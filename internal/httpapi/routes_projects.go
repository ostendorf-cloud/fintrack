// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerProjects(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_projects.go"

	for _, pattern := range []string{
		"GET /api/v1/projects",
		"POST /api/v1/projects",
		"GET /api/v1/projects/{id}",
		"PATCH /api/v1/projects/{id}",
		"DELETE /api/v1/projects/{id}",
	} {
		a.stub(mux, route, file, pattern, "issue #5")
	}
}
