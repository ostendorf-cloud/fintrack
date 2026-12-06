// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import "net/http"

func registerProviderConnections(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	const file = "routes_provider_connections.go"

	for _, pattern := range []string{
		"GET /api/v1/provider-connections",
		"POST /api/v1/provider-connections",
		"GET /api/v1/provider-connections/{id}",
		"DELETE /api/v1/provider-connections/{id}",
		"POST /api/v1/provider-connections/{id}/sync",
		"POST /api/v1/provider-connections/{id}/import",
	} {
		a.stub(mux, route, file, pattern, "issue #4")
	}
}
