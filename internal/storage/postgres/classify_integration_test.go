//go:build integration

// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// seedTransaction inserts one booked transaction through the admin
// connection and returns its id.
func (e env) seedTransaction(t *testing.T, tenantID, accountID uuid.UUID, amount, booking, creditor string) uuid.UUID {
	t.Helper()

	id := uuid.New()

	_, err := e.admin.Exec(context.Background(),
		`INSERT INTO transactions (id, tenant_id, account_id, source, status, amount, currency, creditor, booking_date)
		 VALUES ($1, $2, $3, 'manual', 'booked', $4::numeric, 'EUR', $5, $6::date)`,
		id, tenantID, accountID, amount, creditor, booking)
	if err != nil {
		t.Fatalf("seed transaction: %v", err)
	}

	return id
}

func TestClassification_repositories(t *testing.T) {
	e := setUp(t)
	ctx := context.Background()

	tenant, _ := e.seedTenant(t)
	other, _ := e.seedTenant(t)
	accountID, _ := e.seedLedger(t, tenant.ID)
	txID := e.seedTransaction(t, tenant.ID, accountID, "-100.00", "2026-03-05", "Fixture Travel")

	var (
		cat     storage.Category
		project storage.Project
		tag     storage.Tag
	)

	err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
		var err error

		cat, err = e.store.Categories().Create(ctx, storage.Category{Name: "Travel"})
		if err != nil {
			return err
		}

		budget, _ := money.Parse("500")

		project, err = e.store.Projects().Create(ctx, storage.Project{Name: "Holiday", Budget: &budget, Currency: "EUR"})
		if err != nil {
			return err
		}

		tag, err = e.store.Tags().Create(ctx, "summer")

		return err
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if project.TotalCost.String() != "0.00" || project.Budget == nil || project.Budget.String() != "500.00" {
		t.Errorf("new project = %+v", project)
	}

	t.Run("patch sets fields and manual_fields", func(t *testing.T) {
		flag := storage.TaxFlag{TaxYear: 2026, Note: "fixture"}
		tags := []uuid.UUID{tag.ID}

		var got storage.TransactionView

		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			var err error

			got, err = e.store.Classification().Patch(ctx, txID, storage.ClassificationPatch{
				Category: storage.Patch[uuid.UUID]{Set: true, Value: &cat.ID},
				Project:  storage.Patch[uuid.UUID]{Set: true, Value: &project.ID},
				TaxFlag:  storage.Patch[storage.TaxFlag]{Set: true, Value: &flag},
				TagIDs:   &tags,
			})

			return err
		})
		if err != nil {
			t.Fatalf("Patch: %v", err)
		}

		want := []string{"category_id", "project_id", "tax_flag"}
		if !slices.Equal(got.ManualFields, want) || len(got.TagIDs) != 1 || got.TaxFlag == nil || got.TaxFlag.TaxYear != 2026 {
			t.Errorf("patched = %+v", got)
		}

		// Clearing one field removes it from manual_fields and leaves the rest.
		err = e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			var err error

			got, err = e.store.Classification().Patch(ctx, txID, storage.ClassificationPatch{
				Project: storage.Patch[uuid.UUID]{Set: true},
			})

			return err
		})
		if err != nil {
			t.Fatalf("Patch clear: %v", err)
		}

		if got.ProjectID != nil || slices.Contains(got.ManualFields, "project_id") || got.CategoryID == nil {
			t.Errorf("after clear = %+v", got)
		}
	})

	t.Run("project total cost counts booked spending", func(t *testing.T) {
		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			_, err := e.store.Classification().Patch(ctx, txID, storage.ClassificationPatch{
				Project: storage.Patch[uuid.UUID]{Set: true, Value: &project.ID},
			})
			if err != nil {
				return err
			}

			got, err := e.store.Projects().Get(ctx, project.ID)
			if err != nil {
				return err
			}

			if got.TotalCost.String() != "100.00" {
				t.Errorf("TotalCost = %s, want 100.00", got.TotalCost)
			}

			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("used category cannot be deleted", func(t *testing.T) {
		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			return e.store.Categories().Delete(ctx, cat.ID)
		})
		if !errors.Is(err, storage.ErrInUse) {
			t.Errorf("Delete = %v, want ErrInUse", err)
		}
	})

	t.Run("duplicate tag conflicts", func(t *testing.T) {
		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			_, err := e.store.Tags().Create(ctx, "summer")

			return err
		})
		if !errors.Is(err, storage.ErrConflict) {
			t.Errorf("Create = %v, want ErrConflict", err)
		}
	})

	t.Run("unknown tag is a bad reference", func(t *testing.T) {
		tags := []uuid.UUID{uuid.New()}

		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			_, err := e.store.Classification().Patch(ctx, txID, storage.ClassificationPatch{TagIDs: &tags})

			return err
		})
		if !errors.Is(err, storage.ErrBadReference) {
			t.Errorf("Patch = %v, want ErrBadReference", err)
		}
	})

	t.Run("another tenant sees nothing", func(t *testing.T) {
		err := e.store.WithTenant(ctx, other.ID, func(ctx context.Context) error {
			if _, err := e.store.Categories().Get(ctx, cat.ID); !errors.Is(err, storage.ErrNotFound) {
				t.Errorf("Categories.Get = %v, want ErrNotFound", err)
			}

			if _, err := e.store.Classification().Get(ctx, txID); !errors.Is(err, storage.ErrNotFound) {
				t.Errorf("Classification.Get = %v, want ErrNotFound", err)
			}

			if tags, err := e.store.Tags().List(ctx); err != nil || len(tags) != 0 {
				t.Errorf("Tags.List = %v, %v, want none", tags, err)
			}

			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a foreign parent category is a bad reference", func(t *testing.T) {
		// The failed insert aborts the transaction, so the scope must return
		// the error instead of trying to commit.
		err := e.store.WithTenant(ctx, other.ID, func(ctx context.Context) error {
			_, err := e.store.Categories().Create(ctx, storage.Category{Name: "Child", ParentID: &cat.ID})

			return err
		})
		if !errors.Is(err, storage.ErrBadReference) {
			t.Errorf("Create with foreign parent = %v, want ErrBadReference", err)
		}
	})

	t.Run("rule store round trip", func(t *testing.T) {
		min, _ := money.Parse("-200")

		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			created, err := e.store.Rules().Create(ctx, storage.Rule{
				Match:      storage.RuleMatch{Creditor: "Fixture Travel", MinAmount: &min},
				CategoryID: &cat.ID,
				TaxFlag:    &storage.TaxFlag{TaxYear: 2026},
				Priority:   10,
			})
			if err != nil {
				return err
			}

			got, err := e.store.Rules().Get(ctx, created.ID)
			if err != nil {
				return err
			}

			if got.Match.MinAmount == nil || got.Match.MinAmount.String() != "-200.00" || got.Priority != 10 || got.TaxFlag == nil {
				t.Errorf("rule = %+v", got)
			}

			inputs, err := e.store.Classification().RuleInputs(ctx)
			if err != nil || len(inputs) == 0 {
				t.Errorf("RuleInputs = %v, %v", inputs, err)
			}

			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a rule run keeps a field set by hand after the read", func(t *testing.T) {
		id := e.seedTransaction(t, tenant.ID, accountID, "-30.00", "2026-04-06", "Fixture Cafe")

		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			// The rule run read the row without a manual field.
			inputs, err := e.store.Classification().RuleInputs(ctx)
			if err != nil || len(inputs) == 0 {
				return errors.Join(err, errors.New("no rule inputs"))
			}

			// A patch commits between the read and the write.
			if _, err := e.admin.Exec(ctx,
				`UPDATE transactions SET category_id = $2, manual_fields = ARRAY['category_id'] WHERE id = $1`,
				id, cat.ID); err != nil {
				return err
			}

			return e.store.Classification().Apply(ctx, []storage.ClassificationUpdate{{ID: id, TaxFlag: &storage.TaxFlag{TaxYear: 2026}}})
		})
		if err != nil {
			t.Fatal(err)
		}

		var category *uuid.UUID

		var year *int

		if err := e.admin.QueryRow(ctx, `SELECT category_id, tax_year FROM transactions WHERE id = $1`, id).Scan(&category, &year); err != nil {
			t.Fatal(err)
		}

		if category == nil || *category != cat.ID {
			t.Errorf("category = %v, want the manual value %v", category, cat.ID)
		}

		if year == nil || *year != 2026 {
			t.Errorf("tax_year = %v, want 2026 from the rule", year)
		}
	})

	t.Run("stats entries carry the account share", func(t *testing.T) {
		if _, err := e.admin.Exec(ctx, `UPDATE accounts SET share_percent = 50 WHERE id = $1`, accountID); err != nil {
			t.Fatal(err)
		}

		from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
		to := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)

		err := e.store.WithTenant(ctx, tenant.ID, func(ctx context.Context) error {
			entries, err := e.store.Stats().Entries(ctx, from, to)
			if err != nil {
				return err
			}

			if len(entries) != 1 || entries[0].SharePercent.String() != "50.00" || entries[0].Amount.String() != "-100.00" {
				t.Errorf("entries = %+v", entries)
			}

			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}
