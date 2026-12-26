// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/project"
)

func toProjectBudget(amount, currency string) *gen.ProjectBudget {
	if amount == "" {
		return nil
	}
	return &gen.ProjectBudget{Amount: amount, Currency: currency}
}

func toProject(p project.Project) gen.Project {
	out := gen.Project{
		Id: p.ID, SpaceId: p.SpaceID, Name: p.Name, StartsOn: optional(p.StartsOn), EndsOn: optional(p.EndsOn),
		Budget: toProjectBudget(p.BudgetAmount, p.BudgetCurrency), BudgetLeft: optional(p.BudgetLeft),
		ClosedAt: p.ClosedAt, Transactions: int(p.Transactions), Spent: []gen.ProjectAmount{},
	}
	for _, a := range p.Spent {
		out.Spent = append(out.Spent, gen.ProjectAmount{Currency: a.Currency, Amount: a.Amount})
	}
	return out
}

func toProjectDetail(d project.Detail) gen.ProjectDetail {
	out := gen.ProjectDetail{Project: toProject(d.Project), Currencies: []gen.ProjectCurrency{}}
	for _, c := range d.Currencies {
		currency := gen.ProjectCurrency{Currency: c.Currency, Spent: c.Spent, Categories: []gen.ProjectCategory{}}
		for _, m := range c.Categories {
			category := gen.ProjectCategory{CategoryIds: nonNil(m.IDs), Spent: m.Spent, Subcategories: []gen.ProjectSubcategory{}}
			for _, sub := range m.Subcategories {
				category.Subcategories = append(category.Subcategories, gen.ProjectSubcategory{CategoryIds: nonNil(sub.IDs), Spent: sub.Spent})
			}
			currency.Categories = append(currency.Categories, category)
		}
		out.Currencies = append(out.Currencies, currency)
	}
	return out
}

// nonNil keeps an empty list of IDs a list in JSON.
func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

func toProjectInput(name string, startsOn, endsOn *string, budget *gen.ProjectBudget) project.Input {
	in := project.Input{Name: name, StartsOn: startsOn, EndsOn: endsOn}
	if budget != nil {
		in.Budget = &project.Budget{Amount: budget.Amount, Currency: budget.Currency}
	}
	return in
}

// The answers with figures and the list of transactions take a turn at the gate of the statistics:
// they are added up from the counted transactions.
func (a *api) ListProjects(ctx context.Context, r gen.ListProjectsRequestObject) (gen.ListProjectsResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	rows, err := a.Projects.List(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(p project.Project) uuid.UUID { return p.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListProjects200JSONResponse{Items: []gen.Project{}, NextCursor: next}
	for _, p := range rows {
		out.Items = append(out.Items, toProject(p))
	}
	return out, nil
}

func (a *api) CreateProject(ctx context.Context, r gen.CreateProjectRequestObject) (gen.CreateProjectResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	b := r.Body
	if b == nil {
		return nil, fault.Invalid
	}
	p, err := a.Projects.Create(ctx, userFrom(ctx).ID, b.SpaceId, toProjectInput(b.Name, b.StartsOn, b.EndsOn, b.Budget))
	if err != nil {
		return nil, err
	}
	return gen.CreateProject201JSONResponse(toProject(p)), nil
}

func (a *api) GetProject(ctx context.Context, r gen.GetProjectRequestObject) (gen.GetProjectResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	d, err := a.Projects.Get(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetProject200JSONResponse(toProjectDetail(d)), nil
}

func (a *api) UpdateProject(ctx context.Context, r gen.UpdateProjectRequestObject) (gen.UpdateProjectResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	b := r.Body
	if b == nil {
		return nil, fault.Invalid
	}
	p, err := a.Projects.Update(ctx, userFrom(ctx).ID, r.Id, toProjectInput(b.Name, b.StartsOn, b.EndsOn, b.Budget))
	if err != nil {
		return nil, err
	}
	return gen.UpdateProject200JSONResponse(toProject(p)), nil
}

func (a *api) DeleteProject(ctx context.Context, r gen.DeleteProjectRequestObject) (gen.DeleteProjectResponseObject, error) {
	if err := a.Projects.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteProject204Response{}, nil
}

func (a *api) CloseProject(ctx context.Context, r gen.CloseProjectRequestObject) (gen.CloseProjectResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	p, err := a.Projects.Close(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.CloseProject200JSONResponse(toProject(p)), nil
}

func (a *api) ReopenProject(ctx context.Context, r gen.ReopenProjectRequestObject) (gen.ReopenProjectResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	p, err := a.Projects.Reopen(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.ReopenProject200JSONResponse(toProject(p)), nil
}

func (a *api) ListProjectTransactions(ctx context.Context, r gen.ListProjectTransactionsRequestObject) (gen.ListProjectTransactionsResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	items, next, err := a.Projects.Transactions(ctx, userFrom(ctx).ID, r.Id, r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	out := gen.ListProjectTransactions200JSONResponse{Items: []gen.ProjectTransaction{}, NextCursor: next}
	for _, i := range items {
		out.Items = append(out.Items, gen.ProjectTransaction{Transaction: toTransaction(i.Transaction), CountedAmount: optional(i.Counted)})
	}
	return out, nil
}

func (a *api) AddProjectTransaction(ctx context.Context, r gen.AddProjectTransactionRequestObject) (gen.AddProjectTransactionResponseObject, error) {
	t, err := a.Projects.Add(ctx, userFrom(ctx).ID, r.Id, r.TransactionId)
	if err != nil {
		return nil, err
	}
	return gen.AddProjectTransaction200JSONResponse(toTransaction(t)), nil
}

func (a *api) RemoveProjectTransaction(ctx context.Context, r gen.RemoveProjectTransactionRequestObject) (gen.RemoveProjectTransactionResponseObject, error) {
	if err := a.Projects.Remove(ctx, userFrom(ctx).ID, r.Id, r.TransactionId); err != nil {
		return nil, err
	}
	return gen.RemoveProjectTransaction204Response{}, nil
}

func toSelectionResult(r project.Result) gen.ProjectSelectionResult {
	out := gen.ProjectSelectionResult{Changed: r.Changed, Moved: r.Moved, Skipped: []gen.ProjectSkipped{}}
	for _, s := range r.Skipped {
		out.Skipped = append(out.Skipped, gen.ProjectSkipped{Reason: gen.ProjectSkipReason(s.Reason), Count: s.Count})
	}
	return out
}

func (a *api) AddSelectionToProject(ctx context.Context, r gen.AddSelectionToProjectRequestObject) (gen.AddSelectionToProjectResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	res, err := a.Projects.AddSelection(ctx, userFrom(ctx).ID, r.Id, r.Body.TransactionIds)
	if err != nil {
		return nil, err
	}
	return gen.AddSelectionToProject200JSONResponse(toSelectionResult(res)), nil
}

func (a *api) RemoveSelectionFromProject(ctx context.Context, r gen.RemoveSelectionFromProjectRequestObject) (gen.RemoveSelectionFromProjectResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	res, err := a.Projects.RemoveSelection(ctx, userFrom(ctx).ID, r.Id, r.Body.TransactionIds)
	if err != nil {
		return nil, err
	}
	return gen.RemoveSelectionFromProject200JSONResponse(toSelectionResult(res)), nil
}
