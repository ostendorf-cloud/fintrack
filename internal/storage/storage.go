// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package storage defines the domain types and repository interfaces the
// service persists through. It imports no database driver. The only
// implementation is internal/storage/postgres.
package storage

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrNotFound means a lookup matched no row visible to the caller.
	ErrNotFound = errors.New("not found")

	// ErrConflict means a write clashed with a uniqueness rule.
	ErrConflict = errors.New("conflict")

	// ErrNoScope means a repository method ran outside WithTenant and
	// WithLogin. There is deliberately no unscoped fallback.
	ErrNoScope = errors.New("no tenant or login scope on the context")
)

// Tenant is the isolation unit. Every user owns one tenant.
type Tenant struct {
	ID        uuid.UUID
	Name      string
	CreatedAt time.Time
}

// User is a login identity.
type User struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Email        string
	PasswordHash string
	CreatedAt    time.Time
}

// Scope opens the transaction every repository call runs in. The database
// enforces the isolation through row level security, so a method called
// with a context from a Scope cannot see a row of another tenant.
type Scope interface {
	// WithTenant runs fn in a transaction scoped to tenantID. It commits
	// when fn returns nil and rolls back otherwise.
	WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(ctx context.Context) error) error

	// WithLogin runs fn in a transaction that can see the one user row of
	// email and nothing else. A login knows no tenant yet.
	WithLogin(ctx context.Context, email string, fn func(ctx context.Context) error) error
}

// TenantRepository creates tenants. A tenant is visible only inside its own
// scope, so Create runs in WithTenant of the new tenant's id.
type TenantRepository interface {
	Create(ctx context.Context, t Tenant) (Tenant, error)
	Get(ctx context.Context, id uuid.UUID) (Tenant, error)
}

// UserRepository reads and creates users.
type UserRepository interface {
	// Create stores u. A duplicate email answers ErrConflict.
	Create(ctx context.Context, u User) (User, error)
	Get(ctx context.Context, id uuid.UUID) (User, error)
	// FindByEmail answers ErrNotFound for an email with no visible row.
	FindByEmail(ctx context.Context, email string) (User, error)
}

// Store is every repository plus the scope.
type Store interface {
	Scope
	ClassificationStore
	Tenants() TenantRepository
	Users() UserRepository
	Connections() ConnectionRepository
	Accounts() AccountRepository
	Balances() BalanceRepository
	Transactions() TransactionRepository
	SyncRuns() SyncRunRepository
}
