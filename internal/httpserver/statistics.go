// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

func toCategorySums(r sqlcgen.ListCategorySumsRow) gen.StatisticsSubcategory {
	ids := r.CategoryIds
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return gen.StatisticsSubcategory{
		CategoryIds: ids, Spent: r.Spent, PreviousMonth: optional(r.PreviousMonth),
		SameMonthLastYear: optional(r.SameMonthLastYear), Average: optional(r.Average),
	}
}

func toCurrency(c statistics.Currency) gen.StatisticsCurrency {
	out := gen.StatisticsCurrency{
		Currency: c.Currency, AverageMonths: c.AverageMonths, Months: []gen.StatisticsMonth{},
		Categories: []gen.StatisticsCategory{}, Counterparties: []gen.StatisticsCounterparty{}, Balances: []gen.StatisticsBalance{},
	}
	for _, m := range c.Months {
		out.Months = append(out.Months, gen.StatisticsMonth{
			Month: m.Month, Income: m.Income, Spending: m.Spending, Remaining: m.Remaining, Saved: m.Saved,
			SavingsRate: optional(m.SavingsRate),
		})
	}
	for _, x := range c.Categories {
		sums := toCategorySums(x.ListCategorySumsRow)
		category := gen.StatisticsCategory{
			CategoryIds: sums.CategoryIds, Spent: sums.Spent, PreviousMonth: sums.PreviousMonth,
			SameMonthLastYear: sums.SameMonthLastYear, Average: sums.Average, Subcategories: []gen.StatisticsSubcategory{},
		}
		for _, s := range x.Subcategories {
			category.Subcategories = append(category.Subcategories, toCategorySums(s))
		}
		out.Categories = append(out.Categories, category)
	}
	for _, x := range c.Counterparties {
		out.Counterparties = append(out.Counterparties, gen.StatisticsCounterparty{Name: x.Name, Spent: x.Spent})
	}
	for _, b := range c.Balances {
		out.Balances = append(out.Balances, gen.StatisticsBalance{
			Month: b.Month, Amount: b.Balance, Computed: b.Computed, AccountsMissing: int(b.AccountsMissing),
		})
	}
	return out
}

func (a *api) GetStatistics(ctx context.Context, r gen.GetStatisticsRequestObject) (gen.GetStatisticsResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	p := r.Params
	currencies, err := a.Statistics.Get(ctx, userFrom(ctx).ID, string(p.View), p.Month)
	if err != nil {
		return nil, err
	}
	out := gen.GetStatistics200JSONResponse{View: p.View, Month: p.Month, Currencies: []gen.StatisticsCurrency{}}
	for _, c := range currencies {
		out.Currencies = append(out.Currencies, toCurrency(c))
	}
	return out, nil
}

func (a *api) ListStatisticsTransactions(ctx context.Context, r gen.ListStatisticsTransactionsRequestObject) (gen.ListStatisticsTransactionsResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	p := r.Params
	f := statistics.Filter{
		View: string(p.View), Currency: p.Currency, Figure: string(p.Figure), From: p.From, To: p.To,
		Unsorted: p.Unsorted != nil && *p.Unsorted, Counterparty: p.Counterparty, SpaceID: p.SpaceId, Limit: p.Limit, Cursor: p.Cursor,
	}
	if p.CategoryId != nil {
		f.CategoryIDs = *p.CategoryId
	}
	items, next, err := a.Statistics.Transactions(ctx, userFrom(ctx).ID, f)
	if err != nil {
		return nil, err
	}
	out := gen.ListStatisticsTransactions200JSONResponse{Items: []gen.StatisticsTransaction{}, NextCursor: next}
	for _, item := range items {
		out.Items = append(out.Items, gen.StatisticsTransaction{Transaction: toTransaction(item.Transaction), CountedAmount: item.Counted})
	}
	return out, nil
}

func toNetWorthCurrency(c statistics.NetWorthCurrency) gen.NetWorthCurrency {
	out := gen.NetWorthCurrency{Currency: c.Currency, Months: []gen.NetWorthMonth{}, Accounts: []gen.NetWorthAccount{}}
	for _, m := range c.Months {
		out.Months = append(out.Months, gen.NetWorthMonth{
			Month: m.Month, Amount: m.Net, Assets: m.Assets, Debts: m.Debts, Computed: m.Computed,
			AccountsMissing: int(m.AccountsMissing),
		})
	}
	for _, x := range c.Accounts {
		out.Accounts = append(out.Accounts, gen.NetWorthAccount{
			Id: x.ID, Name: x.AccountName, Kind: gen.AccountKind(x.AccountKind), Amount: optional(x.Net), Computed: x.Computed,
		})
	}
	return out
}

func (a *api) GetNetWorth(ctx context.Context, r gen.GetNetWorthRequestObject) (gen.GetNetWorthResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	p := r.Params
	currencies, err := a.Statistics.NetWorth(ctx, userFrom(ctx).ID, string(p.View), p.Month)
	if err != nil {
		return nil, err
	}
	out := gen.GetNetWorth200JSONResponse{View: p.View, Month: p.Month, Currencies: []gen.NetWorthCurrency{}}
	for _, c := range currencies {
		out.Currencies = append(out.Currencies, toNetWorthCurrency(c))
	}
	return out, nil
}
