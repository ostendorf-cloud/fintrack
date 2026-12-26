// SPDX-License-Identifier: Elastic-2.0

package statistics

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// SumsFilter says which sums of whole months to read. The months are YYYY-MM, both included.
type SumsFilter struct {
	View, From, To string
	// CompareFrom and CompareTo are both set or both empty.
	CompareFrom, CompareTo string
	// CategoryIDs takes the subcategories of a main category with it.
	CategoryIDs []uuid.UUID
	// SpaceID keeps the accounts of one space.
	SpaceID *uuid.UUID
}

// Sums are the figures of a period per currency and per category.
type Sums struct {
	Totals     []sqlcgen.ListPeriodTotalsRow
	Categories []sqlcgen.ListPeriodCategorySumsRow
}

func period(from, to string) (string, string, error) {
	a, err := firstDay(from)
	if err != nil {
		return "", "", err
	}
	b, err := firstDay(to)
	if err != nil {
		return "", "", err
	}
	if a > b {
		return "", "", fault.Invalid
	}
	return a, b, nil
}

// params checks a filter and returns the parameters of the queries.
func (f SumsFilter) params(userID uuid.UUID) (p sqlcgen.ListPeriodTotalsParams, err error) {
	p = sqlcgen.ListPeriodTotalsParams{UserID: userID, View: f.View, SpaceID: f.SpaceID}
	if len(f.CategoryIDs) > maxCategories {
		return p, fault.Invalid
	}
	if len(f.CategoryIDs) > 0 {
		p.CategoryIds = f.CategoryIDs
	}
	if p.FromMonth, p.ToMonth, err = period(f.From, f.To); err != nil {
		return p, err
	}
	if f.CompareFrom == "" && f.CompareTo == "" {
		return p, nil
	}
	a, b, err := period(f.CompareFrom, f.CompareTo)
	if err != nil {
		return p, err
	}
	p.CompareFrom, p.CompareTo = &a, &b
	return p, nil
}

// Sums adds up whole months, with a second period to compare when the filter has one.
func (s *Service) Sums(ctx context.Context, userID uuid.UUID, f SumsFilter) (out Sums, err error) {
	params, err := f.params(userID)
	if err != nil {
		return out, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) (err error) {
		if err := checkView(ctx, q, userID, f.View); err != nil {
			return err
		}
		if out.Totals, err = q.ListPeriodTotals(ctx, params); err != nil {
			return fmt.Errorf("add up the period: %w", err)
		}
		if out.Categories, err = q.ListPeriodCategorySums(ctx, sqlcgen.ListPeriodCategorySumsParams(params)); err != nil {
			return fmt.Errorf("add up the categories of the period: %w", err)
		}
		return nil
	})
	return out, err
}
