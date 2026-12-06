// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// Helpers of the classification routes: categories, tags, projects, rules,
// tax and statistics, and the classification patch of a transaction.

// listResponse is the list shape of the contract. The lists of these
// resources are small, so they answer in one page and carry no next_cursor.
type listResponse[T any] struct {
	Items []T `json:"items"`
}

// tenantRun runs fn inside the tenant scope of the logged in caller. A
// storage error leaves as the matching API error.
func (a *app) tenantRun(r *http.Request, fn func(ctx context.Context) error) error {
	c, err := a.requireCaller(r)
	if err != nil {
		return err
	}

	return storageError(a.store.WithTenant(r.Context(), c.TenantID, fn))
}

// authed is handle with the session check first, so a caller without a
// session gets 401 before the body or a parameter is looked at.
func (a *app) authed(h api.HandlerFunc) http.HandlerFunc {
	return handle(func(w http.ResponseWriter, r *http.Request) error {
		if _, err := a.requireCaller(r); err != nil {
			return err
		}

		return h(w, r)
	})
}

// storageError maps the sentinel errors of the storage layer to the
// contract. An API error passes through unchanged.
func storageError(err error) error {
	var apiErr *api.Error

	switch {
	case err == nil:
		return nil
	case errors.As(err, &apiErr):
		return err
	case errors.Is(err, storage.ErrNotFound):
		return api.NotFound("no such row")
	case errors.Is(err, storage.ErrConflict):
		return api.Conflict("a row with this value exists already")
	case errors.Is(err, storage.ErrInUse):
		return api.Conflict("the row is still in use")
	case errors.Is(err, storage.ErrBadReference):
		return api.Invalid("a referenced row does not exist")
	default:
		return api.Internal(err)
	}
}

// pathID reads the {id} path value.
func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		// A malformed id names no row of this tenant.
		return uuid.Nil, api.NotFound("no such row")
	}

	return id, nil
}

// optional is a JSON field that tells absent from null. Set is true when
// the key is present, and Value is nil for null.
type optional[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON implements json.Unmarshaler. It refuses unknown fields of a
// nested object like the outer decoder does.
func (o *optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true

	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Value = nil

		return nil
	}

	var v T

	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()

	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("invalid value: %w", err)
	}

	o.Value = &v

	return nil
}

// patch converts to the storage form.
func (o optional[T]) patch() storage.Patch[T] {
	return storage.Patch[T]{Set: o.Set, Value: o.Value}
}

// or returns the stored value unless the patch names the field.
func (o optional[T]) or(current *T) *T {
	if o.Set {
		return o.Value
	}

	return current
}

// validTaxFlag validates a tax flag from a request.
func validTaxFlag(f *storage.TaxFlag) error {
	if f == nil {
		return nil
	}

	if f.TaxYear < 1900 || f.TaxYear > 2999 {
		return api.Invalid("tax_year must be a four digit year")
	}

	return nil
}
