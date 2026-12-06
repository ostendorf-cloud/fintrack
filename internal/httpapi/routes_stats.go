// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/stats"
)

type leftoverBody struct {
	Month      string        `json:"month"`
	Currency   string        `json:"currency"`
	Income     money.Decimal `json:"income"`
	FixedCosts money.Decimal `json:"fixed_costs"`
	Spent      money.Decimal `json:"spent"`
	Leftover   money.Decimal `json:"leftover"`
}

func leftoverOf(l stats.Leftover) leftoverBody {
	return leftoverBody{
		Month: l.Month.String(), Currency: l.Currency, Income: l.Income,
		FixedCosts: l.FixedCosts, Spent: l.Spent, Leftover: l.Leftover,
	}
}

type categorySpendBody struct {
	CategoryID *uuid.UUID    `json:"category_id"`
	Amount     money.Decimal `json:"amount"`
	Currency   string        `json:"currency"`
}

type subscriptionBody struct {
	Creditor        string        `json:"creditor"`
	Amount          money.Decimal `json:"amount"`
	Currency        string        `json:"currency"`
	Interval        string        `json:"interval"`
	LastBookingDate string        `json:"last_booking_date"`
}

func registerStats(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/stats/leftover", route(a.authed(a.statsLeftover)))
	mux.Handle("GET /api/v1/stats/trend", route(a.authed(a.statsTrend)))
	mux.Handle("GET /api/v1/stats/categories", route(a.authed(a.statsCategories)))
	mux.Handle("GET /api/v1/stats/subscriptions", route(a.authed(a.statsSubscriptions)))
}

// statsRun runs fn with a statistics service on the tenant's ledger.
func (a *app) statsRun(r *http.Request, fn func(ctx context.Context, s *stats.Service) error) error {
	return a.tenantRun(r, func(ctx context.Context) error {
		return fn(ctx, stats.New(a.store.Stats(), nil))
	})
}

// statsError turns a bad range into a 400.
func statsError(err error) error {
	if errors.Is(err, stats.ErrRange) {
		return api.Invalid("the range is reversed or longer than 60 months")
	}

	return err
}

func monthParam(r *http.Request, name string) (stats.Month, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return stats.Month{}, api.Invalid(name + " is required, as YYYY-MM")
	}

	m, err := stats.ParseMonth(raw)
	if err != nil {
		return stats.Month{}, api.Invalid(name + " must be a month as YYYY-MM")
	}

	return m, nil
}

// dayParam reads a date as YYYY-MM-DD. A month as YYYY-MM stands for its
// first day, or for its last day when end is true.
func dayParam(r *http.Request, name string, end bool) (time.Time, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return time.Time{}, api.Invalid(name + " is required")
	}

	if d, err := time.Parse(time.DateOnly, raw); err == nil {
		return d, nil
	}

	m, err := stats.ParseMonth(raw)
	if err != nil {
		return time.Time{}, api.Invalid(name + " must be a date as YYYY-MM-DD or a month as YYYY-MM")
	}

	d := time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, time.UTC)
	if end {
		d = d.AddDate(0, 1, -1)
	}

	return d, nil
}

func (a *app) statsLeftover(w http.ResponseWriter, r *http.Request) error {
	m, err := monthParam(r, "month")
	if err != nil {
		return err
	}

	var out leftoverBody

	err = a.statsRun(r, func(ctx context.Context, s *stats.Service) error {
		l, err := s.Leftover(ctx, m)
		out = leftoverOf(l)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) statsTrend(w http.ResponseWriter, r *http.Request) error {
	from, err := monthParam(r, "from")
	if err != nil {
		return err
	}

	to, err := monthParam(r, "to")
	if err != nil {
		return err
	}

	out := listResponse[leftoverBody]{Items: []leftoverBody{}}

	err = a.statsRun(r, func(ctx context.Context, s *stats.Service) error {
		list, err := s.Trend(ctx, from, to)
		if err != nil {
			return statsError(err)
		}

		for _, l := range list {
			out.Items = append(out.Items, leftoverOf(l))
		}

		return nil
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) statsCategories(w http.ResponseWriter, r *http.Request) error {
	from, err := dayParam(r, "from", false)
	if err != nil {
		return err
	}

	to, err := dayParam(r, "to", true)
	if err != nil {
		return err
	}

	out := listResponse[categorySpendBody]{Items: []categorySpendBody{}}

	err = a.statsRun(r, func(ctx context.Context, s *stats.Service) error {
		list, err := s.Categories(ctx, from, to)
		if err != nil {
			return statsError(err)
		}

		for _, c := range list {
			out.Items = append(out.Items, categorySpendBody{CategoryID: c.CategoryID, Amount: c.Amount, Currency: c.Currency})
		}

		return nil
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) statsSubscriptions(w http.ResponseWriter, r *http.Request) error {
	out := listResponse[subscriptionBody]{Items: []subscriptionBody{}}

	err := a.statsRun(r, func(ctx context.Context, s *stats.Service) error {
		list, err := s.Subscriptions(ctx)
		if err != nil {
			return err
		}

		for _, sub := range list {
			out.Items = append(out.Items, subscriptionBody{
				Creditor: sub.Creditor, Amount: sub.Amount, Currency: sub.Currency,
				Interval: string(sub.Interval), LastBookingDate: sub.LastBookingDate.Format(time.DateOnly),
			})
		}

		return nil
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}
