// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

type fakeHasher struct{}

func (fakeHasher) HashPassword(_ context.Context, password string) (string, error) {
	return "hash-of-" + password, nil
}

type fakeStore struct {
	// Store stays nil: the operator command touches tenants and users only,
	// and a call on any other repository panics loudly.
	storage.Store

	tenants []storage.Tenant
	users   []storage.User
	scopes  int
	userErr error
}

func (f *fakeStore) WithTenant(ctx context.Context, _ uuid.UUID, fn func(context.Context) error) error {
	f.scopes++

	return fn(ctx)
}

func (f *fakeStore) WithLogin(context.Context, string, func(context.Context) error) error {
	return errors.New("not used")
}
func (f *fakeStore) Tenants() storage.TenantRepository { return fakeTenants{f} }
func (f *fakeStore) Users() storage.UserRepository     { return fakeUsers{f} }

type fakeTenants struct{ s *fakeStore }

func (t fakeTenants) Create(_ context.Context, in storage.Tenant) (storage.Tenant, error) {
	t.s.tenants = append(t.s.tenants, in)

	return in, nil
}

func (fakeTenants) Get(context.Context, uuid.UUID) (storage.Tenant, error) {
	return storage.Tenant{}, storage.ErrNotFound
}

type fakeUsers struct{ s *fakeStore }

func (u fakeUsers) Create(_ context.Context, in storage.User) (storage.User, error) {
	if u.s.userErr != nil {
		return storage.User{}, u.s.userErr
	}

	u.s.users = append(u.s.users, in)

	return in, nil
}

func (fakeUsers) Get(context.Context, uuid.UUID) (storage.User, error) {
	return storage.User{}, storage.ErrNotFound
}

func (fakeUsers) FindByEmail(context.Context, string) (storage.User, error) {
	return storage.User{}, storage.ErrNotFound
}

func TestCreateOperator(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}

	user, err := createOperator(context.Background(), store, fakeHasher{}, " Operator@Example.org ", "Household", "fixture passphrase")
	if err != nil {
		t.Fatalf("createOperator: %v", err)
	}

	if user.Email != "operator@example.org" {
		t.Errorf("email = %q, want the lowercase address", user.Email)
	}

	if len(store.tenants) != 1 || store.tenants[0].ID != user.TenantID || store.tenants[0].Name != "Household" {
		t.Errorf("tenants = %+v", store.tenants)
	}

	if user.PasswordHash != "hash-of-fixture passphrase" {
		t.Errorf("password hash = %q", user.PasswordHash)
	}

	if store.scopes != 1 {
		t.Errorf("scopes = %d, want one transaction for both rows", store.scopes)
	}
}

func TestCreateOperator_refusals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		email  string
		tenant string
	}{
		{"empty email", "", "Household"},
		{"display name in address", "Op <op@example.org>", "Household"},
		{"empty tenant name", "op@example.org", "  "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			store := &fakeStore{}

			if _, err := createOperator(context.Background(), store, fakeHasher{}, tt.email, tt.tenant, "fixture passphrase"); err == nil {
				t.Fatal("createOperator accepted the input")
			}

			if len(store.tenants) != 0 {
				t.Error("a tenant was written for refused input")
			}
		})
	}
}

func TestCreateOperator_duplicateEmailIsConflict(t *testing.T) {
	t.Parallel()

	store := &fakeStore{userErr: storage.ErrConflict}

	_, err := createOperator(context.Background(), store, fakeHasher{}, "op@example.org", "Household", "fixture passphrase")
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
}

func TestDispatch(t *testing.T) {
	t.Parallel()

	served := false
	serve := func() error { served = true; return nil }

	if err := dispatch(nil, &bytes.Buffer{}, serve); err != nil || !served {
		t.Fatalf("no args: err %v, served %v", err, served)
	}

	out := &bytes.Buffer{}
	if err := dispatch([]string{"help"}, out, serve); err != nil || !strings.Contains(out.String(), "operator create") {
		t.Errorf("help: err %v, output %q", err, out)
	}

	if err := dispatch([]string{"register"}, &bytes.Buffer{}, serve); err == nil {
		t.Error("an unknown command was accepted")
	}
}

func TestOperatorCreate_emptyEnvironment(t *testing.T) {
	t.Parallel()

	err := operatorCreate([]string{"--email", "op@example.org"}, func(string) string { return "" }, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "OPERATOR_PASSWORD") {
		t.Fatalf("error = %v, want it to name OPERATOR_PASSWORD", err)
	}
}
