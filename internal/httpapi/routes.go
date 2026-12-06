// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"
	"github.com/ostendorf-cloud/govue/clientip"
	"github.com/ostendorf-cloud/govue/ratelimit"
	"github.com/ostendorf-cloud/govue/session"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
	ledgersync "github.com/ostendorf-cloud/fintrack/internal/sync"
)

// tenantKey is the session data key that holds the tenant id.
const tenantKey = "tenant_id"

// app holds what the route handlers share.
type app struct {
	logger       *slog.Logger
	store        storage.Store
	sessions     *session.Manager
	hasher       PasswordVerifier
	sync         *ledgersync.Service
	csrfKey      []byte
	clientIPs    *clientip.Resolver
	loginByIP    *ratelimit.Limiter
	loginByEmail *ratelimit.Limiter

	// reserved records each stub pattern with the file that owns it.
	reserved map[string]string
}

// registration adds the routes of one resource to the mux. route wraps a
// handler in the per route chain.
type registration func(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app)

// registrations is the index of every resource. A feature adds its routes in
// its own routes_<resource>.go file and one line here.
var registrations = []registration{
	registerAuth,
	registerProviderConnections,
	registerAccounts,
	registerTransactions,
	registerCategories,
	registerTags,
	registerProjects,
	registerRules,
	registerTax,
	registerStats,
}

// caller is the logged in operator, read from the session.
type caller struct {
	Session  session.Session
	UserID   uuid.UUID
	TenantID uuid.UUID
}

// requireCaller reads the session and answers 401 when there is none.
func (a *app) requireCaller(r *http.Request) (caller, error) {
	s, ok, err := a.sessions.Read(r.Context(), r)
	if err != nil {
		return caller{}, api.Internal(err)
	}

	if !ok {
		return caller{}, api.Unauthenticated("no valid session")
	}

	userID, uerr := uuid.Parse(s.Subject)
	tenantID, terr := uuid.Parse(s.Data[tenantKey])

	if uerr != nil || terr != nil {
		return caller{}, api.Unauthenticated("no valid session")
	}

	return caller{Session: s, UserID: userID, TenantID: tenantID}, nil
}

// stub registers a route that answers 501 to a logged in caller and 401 to
// anyone else. The issue that builds the route replaces the call to stub in
// its own routes_<resource>.go file.
func (a *app) stub(mux *http.ServeMux, route func(http.Handler) http.Handler, file, pattern, issue string) {
	a.reserved[pattern] = file

	mux.Handle(pattern, route(handle(func(_ http.ResponseWriter, r *http.Request) error {
		if _, err := a.requireCaller(r); err != nil {
			return err
		}

		return api.New(http.StatusNotImplemented, "not_implemented", "this endpoint is built by "+issue).Exposed()
	})))
}
