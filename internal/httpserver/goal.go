// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

func toGoal(g goal.Goal) gen.Goal {
	return gen.Goal{
		Id: g.ID, SpaceId: g.SpaceID, Name: g.Name, Amount: g.Amount, Currency: g.Currency, DueOn: optional(g.DueOn),
		AccountId: g.AccountID, Saved: optional(g.Saved), Missing: optional(g.Missing), PerMonth: optional(g.PerMonth),
		State: gen.GoalState(g.State),
	}
}

// The goals take no turn at a gate: they are computed from the list of accounts only.
func (a *api) ListGoals(ctx context.Context, r gen.ListGoalsRequestObject) (gen.ListGoalsResponseObject, error) {
	rows, err := a.Goals.List(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(g goal.Goal) uuid.UUID { return g.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListGoals200JSONResponse{Items: []gen.Goal{}, NextCursor: next}
	for _, g := range rows {
		out.Items = append(out.Items, toGoal(g))
	}
	return out, nil
}

func (a *api) CreateGoal(ctx context.Context, r gen.CreateGoalRequestObject) (gen.CreateGoalResponseObject, error) {
	b := r.Body
	if b == nil {
		return nil, fault.Invalid
	}
	g, err := a.Goals.Create(ctx, userFrom(ctx).ID, b.SpaceId, b.Currency, goal.Input{
		Name: b.Name, Amount: b.Amount, DueOn: b.DueOn, AccountID: b.AccountId, Saved: b.Saved,
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateGoal201JSONResponse(toGoal(g)), nil
}

func (a *api) UpdateGoal(ctx context.Context, r gen.UpdateGoalRequestObject) (gen.UpdateGoalResponseObject, error) {
	b := r.Body
	if b == nil {
		return nil, fault.Invalid
	}
	g, err := a.Goals.Update(ctx, userFrom(ctx).ID, r.Id, goal.Input{
		Name: b.Name, Amount: b.Amount, DueOn: b.DueOn, AccountID: b.AccountId, Saved: b.Saved,
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateGoal200JSONResponse(toGoal(g)), nil
}

func (a *api) DeleteGoal(ctx context.Context, r gen.DeleteGoalRequestObject) (gen.DeleteGoalResponseObject, error) {
	if err := a.Goals.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteGoal204Response{}, nil
}
