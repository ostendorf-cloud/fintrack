// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/budget"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

func toBudget(b sqlcgen.ListBudgetsRow) gen.Budget {
	return gen.Budget{
		Id: b.ID, SpaceId: b.SpaceID, CategoryId: b.CategoryID, CategoryIds: b.CategoryIds,
		Period: gen.BudgetPeriod(b.Period), Currency: b.Currency, Amount: b.Amount, CarryOver: b.CarryOver,
		Carried: b.Carried, Available: b.Available, Spent: b.Spent, Left: b.Remaining,
		Expected: optional(b.Expected), State: gen.BudgetState(b.State), From: b.FromMonth, To: b.ToMonth,
	}
}

func (a *api) ListBudgets(ctx context.Context, r gen.ListBudgetsRequestObject) (gen.ListBudgetsResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	rows, err := a.Budgets.List(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(b sqlcgen.ListBudgetsRow) uuid.UUID { return b.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListBudgets200JSONResponse{Items: []gen.Budget{}, NextCursor: next}
	for _, b := range rows {
		out.Items = append(out.Items, toBudget(b))
	}
	return out, nil
}

func (a *api) CreateBudget(ctx context.Context, r gen.CreateBudgetRequestObject) (gen.CreateBudgetResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	if r.Body == nil {
		return nil, fault.Invalid
	}
	b, err := a.Budgets.Create(ctx, userFrom(ctx).ID, budget.Input{
		CategoryID: r.Body.CategoryId, Period: string(r.Body.Period), Currency: r.Body.Currency,
		Amount: r.Body.Amount, CarryOver: r.Body.CarryOver,
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateBudget201JSONResponse(toBudget(b)), nil
}

func (a *api) UpdateBudget(ctx context.Context, r gen.UpdateBudgetRequestObject) (gen.UpdateBudgetResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	if r.Body == nil {
		return nil, fault.Invalid
	}
	b, err := a.Budgets.Update(ctx, userFrom(ctx).ID, r.Id, budget.Change{Amount: r.Body.Amount, CarryOver: r.Body.CarryOver})
	if err != nil {
		return nil, err
	}
	return gen.UpdateBudget200JSONResponse(toBudget(b)), nil
}

func (a *api) DeleteBudget(ctx context.Context, r gen.DeleteBudgetRequestObject) (gen.DeleteBudgetResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	if err := a.Budgets.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteBudget204Response{}, nil
}
