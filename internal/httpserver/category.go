// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

func toCategory(c sqlcgen.ListCategoriesRow) gen.Category {
	return gen.Category{Id: c.ID, SpaceId: c.SpaceID, ParentId: c.ParentID, Key: c.Key, Name: c.Name, Kind: gen.CategoryKind(c.Kind)}
}

func (a *api) ListCategories(ctx context.Context, r gen.ListCategoriesRequestObject) (gen.ListCategoriesResponseObject, error) {
	rows, err := a.Categories.List(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(c sqlcgen.ListCategoriesRow) uuid.UUID { return c.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListCategories200JSONResponse{Items: []gen.Category{}, NextCursor: next}
	for _, c := range rows {
		out.Items = append(out.Items, toCategory(c))
	}
	return out, nil
}

func (a *api) CreateCategory(ctx context.Context, r gen.CreateCategoryRequestObject) (gen.CreateCategoryResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	c, err := a.Categories.Create(ctx, userFrom(ctx).ID, category.Input{
		SpaceID: r.Body.SpaceId, ParentID: r.Body.ParentId, Kind: (*string)(r.Body.Kind), Name: r.Body.Name,
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateCategory201JSONResponse(toCategory(c)), nil
}

func (a *api) UpdateCategory(ctx context.Context, r gen.UpdateCategoryRequestObject) (gen.UpdateCategoryResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	c, err := a.Categories.Rename(ctx, userFrom(ctx).ID, r.Id, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.UpdateCategory200JSONResponse(toCategory(c)), nil
}

func (a *api) DeleteCategory(ctx context.Context, r gen.DeleteCategoryRequestObject) (gen.DeleteCategoryResponseObject, error) {
	if err := a.Categories.Delete(ctx, userFrom(ctx).ID, r.Id, r.Params.ReplacementId); err != nil {
		return nil, err
	}
	return gen.DeleteCategory204Response{}, nil
}

func toRule(r sqlcgen.ListCategoryRulesRow) gen.CategoryRule {
	return gen.CategoryRule{
		Id: r.ID, SpaceId: r.SpaceID, CategoryId: r.CategoryID, Priority: int(r.Priority),
		Counterparty: r.Counterparty, CounterpartyIban: r.CounterpartyIban, Purpose: r.Purpose,
		AmountMin: optional(r.AmountMin), AmountMax: optional(r.AmountMax), MerchantCategoryCode: r.MerchantCategoryCode,
	}
}

func ruleInput(b gen.CategoryRuleInput) category.RuleInput {
	return category.RuleInput{
		CategoryID: b.CategoryId, Priority: b.Priority,
		Counterparty: b.Counterparty, CounterpartyIBAN: b.CounterpartyIban, Purpose: b.Purpose,
		AmountMin: b.AmountMin, AmountMax: b.AmountMax, MerchantCategoryCode: b.MerchantCategoryCode,
	}
}

func (a *api) ListCategoryRules(ctx context.Context, r gen.ListCategoryRulesRequestObject) (gen.ListCategoryRulesResponseObject, error) {
	rows, err := a.Categories.Rules(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(x sqlcgen.ListCategoryRulesRow) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListCategoryRules200JSONResponse{Items: []gen.CategoryRule{}, NextCursor: next}
	for _, x := range rows {
		out.Items = append(out.Items, toRule(x))
	}
	return out, nil
}

func (a *api) CreateCategoryRule(ctx context.Context, r gen.CreateCategoryRuleRequestObject) (gen.CreateCategoryRuleResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	x, err := a.Categories.SaveRule(ctx, userFrom(ctx).ID, nil, ruleInput(*r.Body))
	if err != nil {
		return nil, err
	}
	return gen.CreateCategoryRule201JSONResponse(toRule(x)), nil
}

func (a *api) UpdateCategoryRule(ctx context.Context, r gen.UpdateCategoryRuleRequestObject) (gen.UpdateCategoryRuleResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	x, err := a.Categories.SaveRule(ctx, userFrom(ctx).ID, &r.Id, ruleInput(*r.Body))
	if err != nil {
		return nil, err
	}
	return gen.UpdateCategoryRule200JSONResponse(toRule(x)), nil
}

func (a *api) DeleteCategoryRule(ctx context.Context, r gen.DeleteCategoryRuleRequestObject) (gen.DeleteCategoryRuleResponseObject, error) {
	if err := a.Categories.DeleteRule(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteCategoryRule204Response{}, nil
}

func (a *api) PreviewCategoryRule(ctx context.Context, r gen.PreviewCategoryRuleRequestObject) (gen.PreviewCategoryRuleResponseObject, error) {
	b := r.Body
	if b == nil {
		return nil, fault.Invalid
	}
	preview, err := a.Categories.Preview(ctx, userFrom(ctx).ID, b.RuleId, category.RuleInput{
		CategoryID: b.CategoryId, Priority: b.Priority,
		Counterparty: b.Counterparty, CounterpartyIBAN: b.CounterpartyIban, Purpose: b.Purpose,
		AmountMin: b.AmountMin, AmountMax: b.AmountMax, MerchantCategoryCode: b.MerchantCategoryCode,
	})
	if err != nil {
		return nil, err
	}
	out := gen.PreviewCategoryRule200JSONResponse{Matched: preview.Matched, Changed: preview.Changed, Items: []gen.CategoryRuleMatch{}}
	for _, m := range preview.Items {
		out.Items = append(out.Items, gen.CategoryRuleMatch{Transaction: toTransaction(m.Transaction), Changed: m.Changed})
	}
	return out, nil
}

func (a *api) SetTransactionCategory(ctx context.Context, r gen.SetTransactionCategoryRequestObject) (gen.SetTransactionCategoryResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	t, err := a.Categories.Set(ctx, userFrom(ctx).ID, r.Id, r.Body.CategoryId)
	if err != nil {
		return nil, err
	}
	return gen.SetTransactionCategory200JSONResponse(toTransaction(t)), nil
}

func (a *api) ResetTransactionCategory(ctx context.Context, r gen.ResetTransactionCategoryRequestObject) (gen.ResetTransactionCategoryResponseObject, error) {
	t, err := a.Categories.Reset(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.ResetTransactionCategory200JSONResponse(toTransaction(t)), nil
}
