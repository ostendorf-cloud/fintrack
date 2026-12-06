// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/ostendorf-cloud/govue/account"
	"github.com/ostendorf-cloud/govue/api"
	"github.com/ostendorf-cloud/govue/csrf"
	"github.com/ostendorf-cloud/govue/session"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type meResponse struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	CSRFToken string `json:"csrf_token"`
}

func registerAuth(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("POST /api/v1/auth/login", route(api.Handle(a.login)))
	mux.Handle("POST /api/v1/auth/logout", route(api.Handle(a.logout)))
	mux.Handle("GET /api/v1/me", route(api.Handle(a.me)))
}

// login answers one error for every wrong login, so the response never says
// whether the address exists.
func (a *app) login(w http.ResponseWriter, r *http.Request) error {
	var req loginRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" || req.Password == "" {
		return api.Invalid("email and password are required")
	}

	if ok, wait := a.loginByIP.Take(a.clientIPs.Resolve(r).String()); !ok {
		return api.TooManyRequests(wait)
	}

	if ok, wait := a.loginByEmail.Take(email); !ok {
		return api.TooManyRequests(wait)
	}

	var user storage.User

	found := true

	err := a.store.WithLogin(r.Context(), email, func(ctx context.Context) error {
		u, err := a.store.Users().FindByEmail(ctx, email)
		if err != nil {
			return err
		}

		user = u

		return nil
	})

	switch {
	case errors.Is(err, storage.ErrNotFound):
		found = false
	case err != nil:
		return api.Internal(err)
	}

	hash := ""
	if found {
		hash = user.PasswordHash
	}

	// An unknown address still runs one derivation, so the timing does not
	// tell the two cases apart.
	check, err := a.hasher.VerifyPassword(r.Context(), hash, req.Password)

	switch {
	case errors.Is(err, account.ErrPasswordTooLong):
		return api.Unauthenticated("wrong email or password")
	case errors.Is(err, account.ErrHashingBusy):
		return api.Unavailable("try again in a moment")
	case err != nil:
		return api.Internal(err)
	}

	if !found || !check.Match {
		return api.Unauthenticated("wrong email or password")
	}

	_, err = a.sessions.Start(r.Context(), w, session.Session{
		Subject: user.ID.String(),
		Email:   user.Email,
		Data:    map[string]string{tenantKey: user.TenantID.String()},
	})
	if err != nil {
		return api.Internal(err)
	}

	api.NoContent(w)

	return nil
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.requireCaller(r); err != nil {
		return err
	}

	if err := a.sessions.End(r.Context(), w, r); err != nil {
		return api.Internal(err)
	}

	api.NoContent(w)

	return nil
}

func (a *app) me(w http.ResponseWriter, r *http.Request) error {
	c, err := a.requireCaller(r)
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, meResponse{
		ID:        c.UserID.String(),
		Email:     c.Session.Email,
		CSRFToken: csrf.Token(a.csrfKey, c.Session.ID),
	})
}
