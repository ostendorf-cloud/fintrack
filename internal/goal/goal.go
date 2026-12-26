// SPDX-License-Identifier: Elastic-2.0

// Package goal holds what a space saves toward. Saved is the balance of one account or an amount
// entered by hand. The figures are computed from the list of accounts on each read.
//
// A change locks the spaces of the person first, in the order of the account package, so that an
// account cannot leave while a goal gets it.
package goal

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

const (
	// maxGoals keeps the list one bounded query.
	maxGoals = 100
	// MaxRows is above what the two spaces of a person can hold.
	MaxRows = 1000
	maxName = 100
)

var (
	amountPattern   = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,4})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Service reads and changes goals.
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

// today is the UTC day of the clock.
func (s *Service) today() time.Time {
	y, m, d := s.now().UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Input is what a person enters for a goal. Exactly one of AccountID and Saved is set.
type Input struct {
	Name, Amount string
	// DueOn is a day as text, or nil.
	DueOn     *string
	AccountID *uuid.UUID
	Saved     *string
}

// check returns the input in the form it is stored in.
func (in Input) check() (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	amount, ok := new(big.Rat).SetString(in.Amount)
	switch {
	case in.Name == "" || !utf8.ValidString(in.Name) || utf8.RuneCountInString(in.Name) > maxName || strings.ContainsRune(in.Name, 0),
		!amountPattern.MatchString(in.Amount) || !ok || amount.Sign() <= 0,
		(in.AccountID == nil) == (in.Saved == nil),
		in.Saved != nil && !amountPattern.MatchString(*in.Saved):
		return in, fault.Invalid
	}
	if in.DueOn != nil {
		day, err := time.Parse(time.DateOnly, *in.DueOn)
		if err != nil || day.Year() < 1900 || day.Year() > 2200 {
			return in, fault.Invalid
		}
	}
	return in, nil
}

// Accounts are the accounts that a person sees, by ID.
func Accounts(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (map[uuid.UUID]sqlcgen.ListAccountsRow, error) {
	rows, err := q.ListAccounts(ctx, sqlcgen.ListAccountsParams{UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list the accounts: %w", err)
	}
	out := make(map[uuid.UUID]sqlcgen.ListAccountsRow, len(rows))
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}

func (s *Service) list(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, spaceID, id *uuid.UUID) ([]Goal, error) {
	rows, err := q.ListGoals(ctx, sqlcgen.ListGoalsParams{UserID: userID, SpaceID: spaceID, ID: id, MaxRows: MaxRows})
	if err != nil {
		return nil, fmt.Errorf("read the goals: %w", err)
	}
	accounts, err := Accounts(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Goal, 0, len(rows))
	for _, row := range rows {
		out = append(out, Figures(row, accounts, s.today()))
	}
	return out, nil
}

func (s *Service) find(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (Goal, error) {
	rows, err := s.list(ctx, q, userID, nil, &id)
	if err != nil {
		return Goal{}, err
	}
	if len(rows) == 0 {
		return Goal{}, fault.NotFound
	}
	return rows[0], nil
}

// spaceKind is the kind of a space of the person.
func spaceKind(ctx context.Context, q *sqlcgen.Queries, userID, spaceID uuid.UUID) (string, error) {
	for _, kind := range []string{personal, "household"} {
		space, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: kind})
		if db.IsNoRows(err) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("find the space: %w", err)
		}
		if space.ID == spaceID {
			return kind, nil
		}
	}
	return "", fault.NotFound
}

// checkAccount refuses an account that the person does not see, or that the goal may not count.
func checkAccount(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, id *uuid.UUID, kind string, spaceID uuid.UUID, currency string) error {
	if id == nil {
		return nil
	}
	accounts, err := Accounts(ctx, q, userID)
	if err != nil {
		return err
	}
	a, ok := accounts[*id]
	if !ok {
		return fault.NotFound
	}
	if !counts(kind, spaceID, currency, a) {
		return fault.Invalid
	}
	return nil
}

// stored turns the refusal of the unique key into the one of the API.
func stored(err error) error {
	if db.IsUniqueViolation(err) {
		return fault.GoalAccountUsed
	}
	if err != nil {
		return fmt.Errorf("store the goal: %w", err)
	}
	return nil
}

// write runs a change that locks the spaces of the person first and tells the clients after.
func (s *Service) write(ctx context.Context, userID uuid.UUID, change func(*sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := account.LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		if err := change(q); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
}

// List returns the goals of the own spaces, or of one of them.
func (s *Service) List(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID) (out []Goal, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		out, err = s.list(ctx, q, userID, spaceID, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Create adds a goal to a space.
func (s *Service) Create(ctx context.Context, userID, spaceID uuid.UUID, currency string, in Input) (out Goal, err error) {
	if !currencyPattern.MatchString(currency) {
		return out, fault.Invalid
	}
	if in, err = in.check(); err != nil {
		return out, err
	}
	id := uuid.Must(uuid.NewV7())
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		kind, err := spaceKind(ctx, q, userID, spaceID)
		if err != nil {
			return err
		}
		if err := checkAccount(ctx, q, userID, in.AccountID, kind, spaceID, currency); err != nil {
			return err
		}
		n, err := q.CountGoals(ctx, spaceID)
		if err != nil {
			return fmt.Errorf("count the goals: %w", err)
		}
		if n >= maxGoals {
			return fault.LimitReached
		}
		if err := stored(q.InsertGoal(ctx, sqlcgen.InsertGoalParams{
			ID: id, SpaceID: spaceID, Name: in.Name, Amount: in.Amount, Currency: currency,
			DueOn: in.DueOn, AccountID: in.AccountID, SavedAmount: in.Saved,
		})); err != nil {
			return err
		}
		out, err = s.find(ctx, q, userID, id)
		return err
	})
	return out, err
}

// Update replaces all values of a goal except its space and currency.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Input) (out Goal, err error) {
	if in, err = in.check(); err != nil {
		return out, err
	}
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := findPlace(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := checkAccount(ctx, q, userID, in.AccountID, row.SpaceKind, row.SpaceID, row.Currency); err != nil {
			return err
		}
		if err := stored(q.UpdateGoal(ctx, sqlcgen.UpdateGoalParams{
			ID: id, SpaceID: row.SpaceID, Name: in.Name, Amount: in.Amount,
			DueOn: in.DueOn, AccountID: in.AccountID, SavedAmount: in.Saved,
		})); err != nil {
			return err
		}
		out, err = s.find(ctx, q, userID, id)
		return err
	})
	return out, err
}

func findPlace(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.FindGoalRow, error) {
	row, err := q.FindGoal(ctx, sqlcgen.FindGoalParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("find the goal: %w", err)
	}
	return row, nil
}

// Delete removes a goal.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := findPlace(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.DeleteGoal(ctx, sqlcgen.DeleteGoalParams{ID: id, SpaceID: row.SpaceID}); err != nil {
			return fmt.Errorf("delete the goal: %w", err)
		}
		return nil
	})
}
