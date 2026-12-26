// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/forecast"
)

func toForecastCurrency(c forecast.Currency) gen.ForecastCurrency {
	out := gen.ForecastCurrency{
		Currency: c.Currency, Balance: optional(c.Balance), AccountsMissing: c.AccountsMissing, FullMonths: c.FullMonths,
		Months: []gen.ForecastMonth{}, LeftPerMonth: optional(c.LeftPerMonth), GoalsPerMonth: optional(c.GoalsPerMonth),
		GoalsState: (*gen.GoalsState)(optional(c.GoalsState)),
	}
	if u := c.Usual; u != nil {
		out.Usual = &gen.ForecastUsual{
			Income: u.Income, Spending: u.Spending, Saved: u.Saved, Moved: u.Moved, Contracts: u.Contracts,
		}
	}
	for _, m := range c.Months {
		out.Months = append(out.Months, gen.ForecastMonth{Month: m.Month, Amount: m.Amount, Low: m.Low, High: m.High, Contracts: m.Contracts})
	}
	return out
}

// GetForecast loads the same payments as the contracts, so it takes the same turn.
func (a *api) GetForecast(ctx context.Context, r gen.GetForecastRequestObject) (gen.GetForecastResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	f, err := a.Forecasts.Get(ctx, userFrom(ctx).ID, string(r.Params.View))
	if err != nil {
		return nil, err
	}
	out := gen.GetForecast200JSONResponse{
		View: gen.StatisticsView(f.View), Today: f.Today.Format(time.DateOnly), Currencies: []gen.ForecastCurrency{},
	}
	for _, c := range f.Currencies {
		out.Currencies = append(out.Currencies, toForecastCurrency(c))
	}
	return out, nil
}
