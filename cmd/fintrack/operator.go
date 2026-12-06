// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/mail"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/account"

	"github.com/ostendorf-cloud/fintrack/internal/config"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/postgres"
)

// passwordHasher is the part of the govue hasher the command needs.
type passwordHasher interface {
	HashPassword(ctx context.Context, password string) (string, error)
}

func operatorCreate(args []string, getenv func(string) string, stdout io.Writer) error {
	fs := flag.NewFlagSet("operator create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	email := fs.String("email", "", "login address of the operator")
	tenantName := fs.String("tenant-name", "Personal", "name of the tenant")

	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("fintrack: operator create: %w", err)
	}

	password, err := config.OperatorPassword(getenv)
	if err != nil {
		return fmt.Errorf("fintrack: operator create: %w", err)
	}

	dbCfg, err := config.LoadDatabase(getenv)
	if err != nil {
		return fmt.Errorf("fintrack: operator create: %w", err)
	}

	hasher, err := account.NewHasher(account.HasherConfig{})
	if err != nil {
		return fmt.Errorf("fintrack: operator create: build password hasher: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, dbCfg.URL, dbCfg.User, dbCfg.Password)
	if err != nil {
		return fmt.Errorf("fintrack: operator create: open database: %w", err)
	}
	defer pool.Close()

	user, err := createOperator(ctx, postgres.NewStore(pool), hasher, *email, *tenantName, password)
	if err != nil {
		return fmt.Errorf("fintrack: operator create: %w", err)
	}

	_, err = fmt.Fprintf(stdout, "created operator %s in tenant %s\n", user.Email, user.TenantID)

	return err
}

// createOperator creates a tenant and its one user. It never prints or logs
// the password.
func createOperator(ctx context.Context, store storage.Store, hasher passwordHasher, email, tenantName, password string) (storage.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return storage.User{}, errors.New("--email must be a plain address such as name@example.org")
	}

	tenantName = strings.TrimSpace(tenantName)
	if tenantName == "" {
		return storage.User{}, errors.New("--tenant-name must not be empty")
	}

	hash, err := hasher.HashPassword(ctx, password)
	if err != nil {
		return storage.User{}, fmt.Errorf("hash password: %w", err)
	}

	tenantID := uuid.New()

	var user storage.User

	// The scope is the new tenant, so the row level policies accept both
	// inserts.
	err = store.WithTenant(ctx, tenantID, func(ctx context.Context) error {
		if _, err := store.Tenants().Create(ctx, storage.Tenant{ID: tenantID, Name: tenantName}); err != nil {
			return fmt.Errorf("create tenant: %w", err)
		}

		u, err := store.Users().Create(ctx, storage.User{
			ID:           uuid.New(),
			TenantID:     tenantID,
			Email:        email,
			PasswordHash: hash,
		})
		if err != nil {
			return fmt.Errorf("create user: %w", err)
		}

		user = u

		return nil
	})
	if err != nil {
		return storage.User{}, err
	}

	return user, nil
}
