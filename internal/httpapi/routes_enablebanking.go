// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"net/http"

	"github.com/ostendorf-cloud/govue/api"
)

// registerEnableBanking serves the Enable Banking routes of docs/api.md. They
// are stubs for now: step 5 of issue 7 replaces them with the real handlers.
func registerEnableBanking(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/enablebanking/banks", route(a.authed(a.enableBankingStub)))
	mux.Handle("POST /api/v1/provider-connections/{id}/authorisation", route(a.authed(a.enableBankingStub)))
	mux.Handle("POST /api/v1/provider-connections/{id}/authorisation/finish", route(a.authed(a.enableBankingStub)))
}

func (a *app) enableBankingStub(http.ResponseWriter, *http.Request) error {
	return api.New(http.StatusNotImplemented, "not_implemented", "the Enable Banking route is built by issue 7").Exposed()
}
