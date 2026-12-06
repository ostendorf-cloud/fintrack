// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

const maxNameLen = 200

type categoryBody struct {
	ID       uuid.UUID  `json:"id"`
	Name     string     `json:"name"`
	ParentID *uuid.UUID `json:"parent_id"`
}

func categoryOf(c storage.Category) categoryBody {
	return categoryBody{ID: c.ID, Name: c.Name, ParentID: c.ParentID}
}

type categoryCreate struct {
	Name     string     `json:"name"`
	ParentID *uuid.UUID `json:"parent_id"`
}

type categoryPatch struct {
	Name     *string             `json:"name"`
	ParentID optional[uuid.UUID] `json:"parent_id"`
}

func registerCategories(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/categories", route(a.authed(a.listCategories)))
	mux.Handle("POST /api/v1/categories", route(a.authed(a.createCategory)))
	mux.Handle("PATCH /api/v1/categories/{id}", route(a.authed(a.patchCategory)))
	mux.Handle("DELETE /api/v1/categories/{id}", route(a.authed(a.deleteCategory)))
}

// cleanName trims a name and refuses an empty or oversized one.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxNameLen {
		return "", api.Invalid("name must have 1 to 200 characters")
	}

	return name, nil
}

func (a *app) listCategories(w http.ResponseWriter, r *http.Request) error {
	out := listResponse[categoryBody]{Items: []categoryBody{}}

	err := a.tenantRun(r, func(ctx context.Context) error {
		list, err := a.store.Categories().List(ctx)
		for _, c := range list {
			out.Items = append(out.Items, categoryOf(c))
		}

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) createCategory(w http.ResponseWriter, r *http.Request) error {
	var req categoryCreate
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	name, err := cleanName(req.Name)
	if err != nil {
		return err
	}

	var created storage.Category

	err = a.tenantRun(r, func(ctx context.Context) error {
		var err error

		created, err = a.store.Categories().Create(ctx, storage.Category{Name: name, ParentID: req.ParentID})

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusCreated, categoryOf(created))
}

func (a *app) patchCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var req categoryPatch
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	var updated storage.Category

	err = a.tenantRun(r, func(ctx context.Context) error {
		repo := a.store.Categories()

		c, err := repo.Get(ctx, id)
		if err != nil {
			return err
		}

		if req.Name != nil {
			if c.Name, err = cleanName(*req.Name); err != nil {
				return err
			}
		}

		c.ParentID = req.ParentID.or(c.ParentID)

		if c.ParentID != nil {
			if err := a.refuseCycle(ctx, id, *c.ParentID); err != nil {
				return err
			}
		}

		updated, err = repo.Update(ctx, c)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, categoryOf(updated))
}

// refuseCycle answers 400 when making parent the parent of id would put id
// above itself.
func (a *app) refuseCycle(ctx context.Context, id, parent uuid.UUID) error {
	all, err := a.store.Categories().List(ctx)
	if err != nil {
		return err
	}

	parents := make(map[uuid.UUID]*uuid.UUID, len(all))
	for _, c := range all {
		parents[c.ID] = c.ParentID
	}

	// The walk is bounded by the number of categories, so even stored data
	// that already holds a cycle ends it.
	for range len(all) + 1 {
		if parent == id {
			return api.Invalid("a category cannot be its own ancestor")
		}

		next, ok := parents[parent]
		if !ok || next == nil {
			return nil
		}

		parent = *next
	}

	return nil
}

func (a *app) deleteCategory(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	if err := a.tenantRun(r, func(ctx context.Context) error {
		return a.store.Categories().Delete(ctx, id)
	}); err != nil {
		return err
	}

	api.NoContent(w)

	return nil
}
