// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/postgres/sqlcgen"
)

type tenants struct{}

// Create inserts a tenant inside the current scope.
func (tenants) Create(ctx context.Context, t storage.Tenant) (storage.Tenant, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Tenant{}, err
	}

	row, err := q.CreateTenant(ctx, sqlcgen.CreateTenantParams{ID: t.ID, Name: t.Name})
	if err != nil {
		return storage.Tenant{}, mapError(err)
	}

	return storage.Tenant{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt.Time}, nil
}

// Get returns one tenant, or storage.ErrNotFound.
func (tenants) Get(ctx context.Context, id uuid.UUID) (storage.Tenant, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Tenant{}, err
	}

	row, err := q.GetTenant(ctx, id)
	if err != nil {
		return storage.Tenant{}, mapError(err)
	}

	return storage.Tenant{ID: row.ID, Name: row.Name, CreatedAt: row.CreatedAt.Time}, nil
}

type users struct{}

// Create inserts a user, or returns storage.ErrConflict for a taken email.
func (users) Create(ctx context.Context, u storage.User) (storage.User, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.User{}, err
	}

	row, err := q.CreateUser(ctx, sqlcgen.CreateUserParams{
		ID:           u.ID,
		TenantID:     u.TenantID,
		Email:        u.Email,
		PasswordHash: u.PasswordHash,
	})
	if err != nil {
		return storage.User{}, mapError(err)
	}

	return toUser(row), nil
}

// Get returns one user of the current tenant, or storage.ErrNotFound.
func (users) Get(ctx context.Context, id uuid.UUID) (storage.User, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.User{}, err
	}

	row, err := q.GetUser(ctx, id)
	if err != nil {
		return storage.User{}, mapError(err)
	}

	return toUser(row), nil
}

// FindByEmail looks a user up inside a login scope, or returns storage.ErrNotFound.
func (users) FindByEmail(ctx context.Context, email string) (storage.User, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.User{}, err
	}

	row, err := q.GetUserByEmail(ctx, email)
	if err != nil {
		return storage.User{}, mapError(err)
	}

	return toUser(row), nil
}

func toUser(row sqlcgen.User) storage.User {
	return storage.User{
		ID:           row.ID,
		TenantID:     row.TenantID,
		Email:        row.Email,
		PasswordHash: row.PasswordHash,
		CreatedAt:    row.CreatedAt.Time,
	}
}
