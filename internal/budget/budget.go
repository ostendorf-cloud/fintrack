// SPDX-License-Identifier: Elastic-2.0

// Package budget holds the limits of a space per category and reads what of them is spent. The
// database does every sum: the view counted_transactions says what counts.
//
// Every change locks its space first, as in the category package, so that a category cannot end
// while a budget gets it.
package budget

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// The periods.
const (
	Monthly = "monthly"
	Yearly  = "yearly"
)

const (
	// maxBudgets keeps the list one bounded query.
	maxBudgets = 100
	// maxRows is above what the two spaces of a person can hold.
	maxRows = 1000
)

var (
	amountPattern   = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,4})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Service reads and changes budgets.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// New builds a Service. now is the clock, time.Now when nil.
func New(pool *pgxpool.Pool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, now: now}
}

// Input is a budget to add. Its space is the one of the category.
type Input struct {
	CategoryID               uuid.UUID
	Period, Currency, Amount string
	CarryOver                bool
}

// Change is what can change of a budget.
type Change struct {
	Amount    string
	CarryOver bool
}

// day is the UTC day of the clock, read once per call so that one change sees one period.
type day struct{ time.Time }

func (s *Service) today() day { return day{s.now().UTC()} }

func (d day) text() string { return d.Format(time.DateOnly) }

// month is the first day of the month.
func (d day) month() string {
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

// start is the first day of the running period.
func (d day) start(period string) string {
	if period == Yearly {
		return time.Date(d.Year(), time.January, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	}
	return d.month()
}

// check refuses a limit that is no decimal above zero, and a carry over of a yearly budget.
func check(period, amount string, carryOver bool) error {
	value, ok := new(big.Rat).SetString(amount)
	if !amountPattern.MatchString(amount) || !ok || value.Sign() <= 0 || carryOver && period != Monthly {
		return fault.Invalid
	}
	return nil
}

func list(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, today day, spaceID, id *uuid.UUID) ([]sqlcgen.ListBudgetsRow, error) {
	rows, err := q.ListBudgets(ctx, sqlcgen.ListBudgetsParams{
		UserID: userID, Today: today.text(), SpaceID: spaceID, ID: id, MaxRows: maxRows,
	})
	if err != nil {
		return nil, fmt.Errorf("read the budgets: %w", err)
	}
	return rows, nil
}

func find(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, today day, id uuid.UUID) (sqlcgen.ListBudgetsRow, error) {
	rows, err := list(ctx, q, userID, today, nil, &id)
	if err != nil {
		return sqlcgen.ListBudgetsRow{}, err
	}
	if len(rows) == 0 {
		return sqlcgen.ListBudgetsRow{}, fault.NotFound
	}
	return rows[0], nil
}

func lockSpace(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) error {
	_, err := q.LockSpace(ctx, id)
	if db.IsNoRows(err) {
		return fault.NotFound
	}
	if err != nil {
		return fmt.Errorf("lock the space: %w", err)
	}
	return nil
}

// lockBudget locks the space of a budget and reads the budget again, because another change may
// have ended it in between.
func lockBudget(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.FindBudgetRow, error) {
	row, err := findPlace(ctx, q, userID, id)
	if err != nil {
		return row, err
	}
	if err := lockSpace(ctx, q, row.SpaceID); err != nil {
		return row, err
	}
	return findPlace(ctx, q, userID, id)
}

func findPlace(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.FindBudgetRow, error) {
	row, err := q.FindBudget(ctx, sqlcgen.FindBudgetParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("find the budget: %w", err)
	}
	return row, nil
}

func findCategory(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.ListCategoriesRow, error) {
	rows, err := q.ListCategories(ctx, sqlcgen.ListCategoriesParams{UserID: userID, ID: &id})
	if err != nil {
		return sqlcgen.ListCategoriesRow{}, fmt.Errorf("find the category: %w", err)
	}
	if len(rows) == 0 {
		return sqlcgen.ListCategoriesRow{}, fault.NotFound
	}
	return rows[0], nil
}

func setLimit(ctx context.Context, q *sqlcgen.Queries, spaceID, budgetID uuid.UUID, validFrom, amount string) error {
	if err := q.SetBudgetLimit(ctx, sqlcgen.SetBudgetLimitParams{
		ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, BudgetID: budgetID, ValidFrom: validFrom, Amount: amount,
	}); err != nil {
		return fmt.Errorf("store the limit: %w", err)
	}
	return nil
}

// List returns the budgets of the own spaces, or of one of them.
func (s *Service) List(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID) (rows []sqlcgen.ListBudgetsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err = list(ctx, q, userID, s.today(), spaceID, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// Create adds a budget for a spending category.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, in Input) (out sqlcgen.ListBudgetsRow, err error) {
	if in.Period != Monthly && in.Period != Yearly || !currencyPattern.MatchString(in.Currency) {
		return out, fault.Invalid
	}
	if err := check(in.Period, in.Amount, in.CarryOver); err != nil {
		return out, err
	}
	id, today := uuid.Must(uuid.NewV7()), s.today()
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		category, err := findCategory(ctx, q, userID, in.CategoryID)
		if err != nil {
			return err
		}
		if err := lockSpace(ctx, q, category.SpaceID); err != nil {
			return err
		}
		if category, err = findCategory(ctx, q, userID, in.CategoryID); err != nil {
			return err
		}
		if category.Kind != "spending" {
			return fault.Invalid
		}
		n, err := q.CountBudgets(ctx, category.SpaceID)
		if err != nil {
			return fmt.Errorf("count the budgets: %w", err)
		}
		if n >= maxBudgets {
			return fault.LimitReached
		}
		var since *string
		if in.CarryOver {
			month := today.month()
			since = &month
		}
		err = q.InsertBudget(ctx, sqlcgen.InsertBudgetParams{
			ID: id, SpaceID: category.SpaceID, CategoryID: category.ID, Period: in.Period, Currency: in.Currency,
			CarryOverSince: since,
		})
		if db.IsUniqueViolation(err) {
			return fault.BudgetExists
		}
		if err != nil {
			return fmt.Errorf("store the budget: %w", err)
		}
		if err := setLimit(ctx, q, category.SpaceID, id, today.start(in.Period), in.Amount); err != nil {
			return err
		}
		if out, err = find(ctx, q, userID, today, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// Update changes the limit of the running period and the later ones, and the carry over.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Change) (out sqlcgen.ListBudgetsRow, err error) {
	today := s.today()
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		row, err := lockBudget(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := check(row.Period, in.Amount, in.CarryOver); err != nil {
			return err
		}
		if err := q.SetBudgetCarryOver(ctx, sqlcgen.SetBudgetCarryOverParams{
			ID: id, SpaceID: row.SpaceID, CarryOver: in.CarryOver, Month: today.month(),
		}); err != nil {
			return fmt.Errorf("change the carry over: %w", err)
		}
		if err := setLimit(ctx, q, row.SpaceID, id, today.start(row.Period), in.Amount); err != nil {
			return err
		}
		if out, err = find(ctx, q, userID, today, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// Delete removes a budget with its limits.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		row, err := lockBudget(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.DeleteBudget(ctx, sqlcgen.DeleteBudgetParams{ID: id, SpaceID: row.SpaceID}); err != nil {
			return fmt.Errorf("delete the budget: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}
