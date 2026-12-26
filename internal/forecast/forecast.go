// SPDX-License-Identifier: Elastic-2.0

// Package forecast estimates how the liquid money of a person or a household develops over the next
// months, and whether what usually remains is enough for the savings goals. Nothing is stored.
package forecast

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
)

// The views.
const (
	Person    = "person"
	Household = "household"
)

const (
	// history is how many full months the averages cover at most, and minMonths the fewest.
	history   = 12
	minMonths = 3
)

// kinds are the accounts of liquid money.
var kinds = []string{"current", "savings", "cash", "card"}

var errNumber = errors.New("read a number")

// Service computes forecasts.
type Service struct {
	pool      *pgxpool.Pool
	contracts *contract.Service
	now       func() time.Time
}

// New builds a Service. now is the clock, time.Now when nil.
func New(pool *pgxpool.Pool, contracts *contract.Service, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, contracts: contracts, now: now}
}

// Forecast is the one of a view. Every amount is a decimal with two digits.
type Forecast struct {
	View       string
	Today      time.Time
	Currencies []Currency
}

// Currency is the forecast of one currency.
type Currency struct {
	Currency string
	// Balance is empty when no account has a known balance.
	Balance                     string
	AccountsMissing, FullMonths int
	// Usual is nil and Months is empty without enough history.
	Usual  *Usual
	Months []Month
	// LeftPerMonth, GoalsPerMonth and GoalsState are empty without enough history, the last two also
	// without a goal that needs an amount per month.
	LeftPerMonth, GoalsPerMonth, GoalsState string
}

// Usual is what usually changes the balance per month.
type Usual struct{ Income, Spending, Saved, Moved, Contracts string }

// Month is the balance expected at the end of a month, as "2006-01".
type Month struct{ Month, Amount, Low, High, Contracts string }

// counted are the accounts of one currency.
type counted struct {
	balance *big.Rat
	missing int
}

// data is what one read of the database returns.
type data struct {
	currencies map[string]*counted
	// ids are the counted accounts.
	ids   []uuid.UUID
	flows map[string]sqlcgen.ListUsualFlowsRow
	// needs are the amounts per month of the goals, by currency.
	needs map[string]*big.Rat
}

func number(text string) (*big.Rat, error) {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, errNumber
	}
	return r, nil
}

// numbers reads several decimals.
func numbers(texts ...string) ([]*big.Rat, error) {
	out := make([]*big.Rat, len(texts))
	for i, text := range texts {
		var err error
		if out[i], err = number(text); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// accounts picks the ones of liquid money in a view and adds up their balances. It returns the IDs of
// those with a known balance.
func accounts(view string, all map[uuid.UUID]sqlcgen.ListAccountsRow) (map[string]*counted, []uuid.UUID, error) {
	// Never nil: the database reads a missing list as one that matches nothing.
	ids := []uuid.UUID{}
	out := map[string]*counted{}
	for _, id := range slices.SortedFunc(maps.Keys(all), func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) }) {
		a := all[id]
		if !slices.Contains(kinds, a.Kind) || view == Household && a.SpaceKind != Household {
			continue
		}
		balance := a.Balance
		if view == Person {
			share, err := number(a.MySharePercent)
			if err != nil {
				return nil, nil, err
			}
			if share.Sign() == 0 {
				continue
			}
			balance = a.MyBalance
		}
		c := out[a.Currency]
		if c == nil {
			c = &counted{}
			out[a.Currency] = c
		}
		if balance == "" {
			c.missing++
			continue
		}
		amount, err := number(balance)
		if err != nil {
			return nil, nil, err
		}
		if c.balance == nil {
			c.balance = new(big.Rat)
		}
		c.balance.Add(c.balance, amount)
		ids = append(ids, id)
	}
	return out, ids, nil
}

func (s *Service) read(ctx context.Context, userID uuid.UUID, view string, today time.Time, paidIDs []uuid.UUID) (out data, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		all, err := goal.Accounts(ctx, q, userID)
		if err != nil {
			return err
		}
		currencies, ids, err := accounts(view, all)
		if err != nil {
			return err
		}
		out = data{currencies: currencies, ids: ids, flows: map[string]sqlcgen.ListUsualFlowsRow{}, needs: map[string]*big.Rat{}}
		flows, err := q.ListUsualFlows(ctx, sqlcgen.ListUsualFlowsParams{
			Today: today.Format(time.DateOnly), View: view, UserID: userID, AccountIds: ids, PaidIds: paidIDs,
		})
		if err != nil {
			return fmt.Errorf("read the usual flows: %w", err)
		}
		for _, row := range flows {
			out.flows[row.Currency] = row
		}
		goals, err := q.ListGoals(ctx, sqlcgen.ListGoalsParams{UserID: userID, MaxRows: goal.MaxRows})
		if err != nil {
			return fmt.Errorf("read the goals: %w", err)
		}
		for _, row := range goals {
			// The view of a person counts the goals of the personal space only.
			if (row.SpaceKind == Household) != (view == Household) {
				continue
			}
			g := goal.Figures(row, all, today)
			if g.PerMonth == "" {
				continue
			}
			amount, err := number(g.PerMonth)
			if err != nil {
				return err
			}
			if out.needs[g.Currency] == nil {
				out.needs[g.Currency] = new(big.Rat)
			}
			out.needs[g.Currency].Add(out.needs[g.Currency], amount)
		}
		return nil
	})
	return out, err
}

// currency puts the forecast of one currency together.
func (d data) currency(code string, today time.Time, payments []contract.Payment) (Currency, error) {
	c := d.currencies[code]
	out := Currency{Currency: code, AccountsMissing: c.missing, Months: []Month{}}
	if c.balance == nil {
		return out, nil
	}
	out.Balance = c.balance.FloatString(2)
	flow, ok := d.flows[code]
	if !ok {
		return out, nil
	}
	out.FullMonths = int(flow.FullMonths)
	if out.FullMonths < minMonths {
		return out, nil
	}
	n, err := numbers(flow.Net, flow.Rest, flow.Variance, flow.Income, flow.Spending, flow.Saved, flow.Moved)
	if err != nil {
		return out, err
	}
	net, rest, variance, income, spending, saved, moved := n[0], n[1], n[2], n[3], n[4], n[5], n[6]
	out.Usual = &Usual{
		Income: income.FloatString(2), Spending: spending.FloatString(2), Saved: saved.FloatString(2),
		Moved: moved.FloatString(2), Contracts: perMonth(payments, today, true).FloatString(2),
	}
	for _, p := range (course{today: today, balance: c.balance, net: net, rest: rest, variance: variance, payments: payments}).points() {
		out.Months = append(out.Months, Month{
			Month: p.month.Format("2006-01"), Amount: p.amount.FloatString(2), Low: p.low.FloatString(2),
			High: p.high.FloatString(2), Contracts: p.contracts.FloatString(2),
		})
	}
	remains := left(income, spending, moved, perMonth(payments, today, false))
	out.LeftPerMonth = remains.FloatString(2)
	if need := d.needs[code]; need != nil {
		out.GoalsPerMonth, out.GoalsState = need.FloatString(2), verdict(need, remains)
	}
	return out, nil
}

// Get returns the forecast of a view. A person without a household has none of the household.
func (s *Service) Get(ctx context.Context, userID uuid.UUID, view string) (out Forecast, err error) {
	if view != Person && view != Household {
		return out, fault.Invalid
	}
	y, m, d := s.now().UTC().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	month := firstOfMonth(today)
	outlook, err := s.contracts.Outlook(ctx, userID, contract.Scope(view),
		month.AddDate(0, -history, 0), month.AddDate(0, horizon+1, -1))
	if err != nil {
		return out, err
	}
	paidIDs := append([]uuid.UUID{}, outlook.Paid...)
	got, err := s.read(ctx, userID, view, today, paidIDs)
	if err != nil {
		return out, err
	}
	// Only the contracts of the counted accounts.
	payments := map[string][]contract.Payment{}
	for _, p := range outlook.Payments {
		if slices.Contains(got.ids, p.AccountID) {
			payments[p.Currency] = append(payments[p.Currency], p)
		}
	}
	out = Forecast{View: view, Today: today, Currencies: []Currency{}}
	for _, code := range slices.Sorted(maps.Keys(got.currencies)) {
		c, err := got.currency(code, today, payments[code])
		if err != nil {
			return out, err
		}
		out.Currencies = append(out.Currencies, c)
	}
	return out, nil
}
