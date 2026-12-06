// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

type tagBody struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type tagCreate struct {
	Name string `json:"name"`
}

func registerTags(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/tags", route(a.authed(a.listTags)))
	mux.Handle("POST /api/v1/tags", route(a.authed(a.createTag)))
	mux.Handle("DELETE /api/v1/tags/{id}", route(a.authed(a.deleteTag)))
}

func (a *app) listTags(w http.ResponseWriter, r *http.Request) error {
	out := listResponse[tagBody]{Items: []tagBody{}}

	err := a.tenantRun(r, func(ctx context.Context) error {
		list, err := a.store.Tags().List(ctx)
		for _, t := range list {
			out.Items = append(out.Items, tagBody{ID: t.ID, Name: t.Name})
		}

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) createTag(w http.ResponseWriter, r *http.Request) error {
	var req tagCreate
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	name, err := cleanName(req.Name)
	if err != nil {
		return err
	}

	var created storage.Tag

	err = a.tenantRun(r, func(ctx context.Context) error {
		var err error

		created, err = a.store.Tags().Create(ctx, name)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusCreated, tagBody{ID: created.ID, Name: created.Name})
}

func (a *app) deleteTag(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	if err := a.tenantRun(r, func(ctx context.Context) error {
		return a.store.Tags().Delete(ctx, id)
	}); err != nil {
		return err
	}

	api.NoContent(w)

	return nil
}
