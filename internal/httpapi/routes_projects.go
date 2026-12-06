// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

type projectBody struct {
	ID        uuid.UUID      `json:"id"`
	Name      string         `json:"name"`
	Budget    *money.Decimal `json:"budget"`
	Currency  string         `json:"currency"`
	TotalCost money.Decimal  `json:"total_cost"`
	Archived  bool           `json:"archived"`
}

func projectOf(p storage.Project) projectBody {
	return projectBody{
		ID: p.ID, Name: p.Name, Budget: p.Budget, Currency: p.Currency,
		TotalCost: p.TotalCost, Archived: p.Archived,
	}
}

type projectCreate struct {
	Name     string         `json:"name"`
	Budget   *money.Decimal `json:"budget"`
	Currency string         `json:"currency"`
}

type projectPatch struct {
	Name     *string                 `json:"name"`
	Budget   optional[money.Decimal] `json:"budget"`
	Archived *bool                   `json:"archived"`
}

func registerProjects(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/projects", route(a.authed(a.listProjects)))
	mux.Handle("POST /api/v1/projects", route(a.authed(a.createProject)))
	mux.Handle("GET /api/v1/projects/{id}", route(a.authed(a.getProject)))
	mux.Handle("PATCH /api/v1/projects/{id}", route(a.authed(a.patchProject)))
	mux.Handle("DELETE /api/v1/projects/{id}", route(a.authed(a.deleteProject)))
}

// validCurrency accepts three upper case ASCII letters.
func validCurrency(c string) bool {
	if len(c) != 3 {
		return false
	}

	for _, r := range c {
		if r < 'A' || r > 'Z' {
			return false
		}
	}

	return true
}

func validBudget(b *money.Decimal) error {
	if b != nil && b.Sign() < 0 {
		return api.Invalid("budget must not be negative")
	}

	return nil
}

func (a *app) listProjects(w http.ResponseWriter, r *http.Request) error {
	out := listResponse[projectBody]{Items: []projectBody{}}

	err := a.tenantRun(r, func(ctx context.Context) error {
		list, err := a.store.Projects().List(ctx)
		for _, p := range list {
			out.Items = append(out.Items, projectOf(p))
		}

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) getProject(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var p storage.Project

	err = a.tenantRun(r, func(ctx context.Context) error {
		var err error

		p, err = a.store.Projects().Get(ctx, id)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, projectOf(p))
}

func (a *app) createProject(w http.ResponseWriter, r *http.Request) error {
	var req projectCreate
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	name, err := cleanName(req.Name)
	if err != nil {
		return err
	}

	if !validCurrency(req.Currency) {
		return api.Invalid("currency must be an ISO 4217 code such as EUR")
	}

	if err := validBudget(req.Budget); err != nil {
		return err
	}

	var created storage.Project

	err = a.tenantRun(r, func(ctx context.Context) error {
		var err error

		created, err = a.store.Projects().Create(ctx, storage.Project{Name: name, Budget: req.Budget, Currency: req.Currency})

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusCreated, projectOf(created))
}

func (a *app) patchProject(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var req projectPatch
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	if err := validBudget(req.Budget.Value); err != nil {
		return err
	}

	var updated storage.Project

	err = a.tenantRun(r, func(ctx context.Context) error {
		repo := a.store.Projects()

		p, err := repo.Get(ctx, id)
		if err != nil {
			return err
		}

		if req.Name != nil {
			if p.Name, err = cleanName(*req.Name); err != nil {
				return err
			}
		}

		p.Budget = req.Budget.or(p.Budget)

		if req.Archived != nil {
			p.Archived = *req.Archived
		}

		updated, err = repo.Update(ctx, p)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, projectOf(updated))
}

func (a *app) deleteProject(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	if err := a.tenantRun(r, func(ctx context.Context) error {
		return a.store.Projects().Delete(ctx, id)
	}); err != nil {
		return err
	}

	api.NoContent(w)

	return nil
}
