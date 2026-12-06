// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"bytes"
	"context"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/rules"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// maxApplyBody bounds the body of POST /rules/apply, which holds one id.
const maxApplyBody = 4 << 10

type ruleBody struct {
	ID         uuid.UUID         `json:"id"`
	Match      storage.RuleMatch `json:"match"`
	CategoryID *uuid.UUID        `json:"category_id"`
	ProjectID  *uuid.UUID        `json:"project_id"`
	TaxFlag    *storage.TaxFlag  `json:"tax_flag"`
	Priority   int               `json:"priority"`
}

func ruleOf(r storage.Rule) ruleBody {
	return ruleBody{
		ID: r.ID, Match: r.Match, CategoryID: r.CategoryID, ProjectID: r.ProjectID,
		TaxFlag: r.TaxFlag, Priority: r.Priority,
	}
}

type ruleCreate struct {
	Match      storage.RuleMatch `json:"match"`
	CategoryID *uuid.UUID        `json:"category_id"`
	ProjectID  *uuid.UUID        `json:"project_id"`
	TaxFlag    *storage.TaxFlag  `json:"tax_flag"`
	Priority   int               `json:"priority"`
}

// rulePatch replaces the whole match when it names one.
type rulePatch struct {
	Match      *storage.RuleMatch        `json:"match"`
	CategoryID optional[uuid.UUID]       `json:"category_id"`
	ProjectID  optional[uuid.UUID]       `json:"project_id"`
	TaxFlag    optional[storage.TaxFlag] `json:"tax_flag"`
	Priority   *int                      `json:"priority"`
}

type applyRequest struct {
	RuleID *uuid.UUID `json:"rule_id"`
}

type applyResponse struct {
	Updated int `json:"updated"`
}

func registerRules(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/rules", route(a.authed(a.listRules)))
	mux.Handle("POST /api/v1/rules", route(a.authed(a.createRule)))
	mux.Handle("POST /api/v1/rules/apply", route(a.authed(a.applyRules)))
	mux.Handle("PATCH /api/v1/rules/{id}", route(a.authed(a.patchRule)))
	mux.Handle("DELETE /api/v1/rules/{id}", route(a.authed(a.deleteRule)))
}

// validRule refuses a rule that would match every transaction or sets nothing.
func validRule(r storage.Rule) error {
	if r.Match.IsEmpty() {
		return api.Invalid("match needs at least one condition")
	}

	if r.CategoryID == nil && r.ProjectID == nil && r.TaxFlag == nil {
		return api.Invalid("a rule must set a category, a project or a tax flag")
	}

	return validTaxFlag(r.TaxFlag)
}

func (a *app) listRules(w http.ResponseWriter, r *http.Request) error {
	out := listResponse[ruleBody]{Items: []ruleBody{}}

	err := a.tenantRun(r, func(ctx context.Context) error {
		list, err := a.store.Rules().List(ctx)
		for _, rule := range list {
			out.Items = append(out.Items, ruleOf(rule))
		}

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) createRule(w http.ResponseWriter, r *http.Request) error {
	var req ruleCreate
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	rule := storage.Rule{
		Match: req.Match, CategoryID: req.CategoryID, ProjectID: req.ProjectID,
		TaxFlag: req.TaxFlag, Priority: req.Priority,
	}
	if err := validRule(rule); err != nil {
		return err
	}

	var created storage.Rule

	err := a.tenantRun(r, func(ctx context.Context) error {
		var err error

		created, err = a.store.Rules().Create(ctx, rule)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusCreated, ruleOf(created))
}

func (a *app) patchRule(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var req rulePatch
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	var updated storage.Rule

	err = a.tenantRun(r, func(ctx context.Context) error {
		repo := a.store.Rules()

		rule, err := repo.Get(ctx, id)
		if err != nil {
			return err
		}

		if req.Match != nil {
			rule.Match = *req.Match
		}

		rule.CategoryID = req.CategoryID.or(rule.CategoryID)
		rule.ProjectID = req.ProjectID.or(rule.ProjectID)
		rule.TaxFlag = req.TaxFlag.or(rule.TaxFlag)

		if req.Priority != nil {
			rule.Priority = *req.Priority
		}

		if err := validRule(rule); err != nil {
			return err
		}

		updated, err = repo.Update(ctx, rule)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, ruleOf(updated))
}

func (a *app) deleteRule(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	if err := a.tenantRun(r, func(ctx context.Context) error {
		return a.store.Rules().Delete(ctx, id)
	}); err != nil {
		return err
	}

	api.NoContent(w)

	return nil
}

// readApplyRequest reads the optional body. An empty body means all rules.
func readApplyRequest(r *http.Request) (applyRequest, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxApplyBody))
	if err != nil {
		return applyRequest{}, api.Invalid("the body is too large or unreadable")
	}

	var req applyRequest

	if len(bytes.TrimSpace(raw)) == 0 {
		return req, nil
	}

	r.Body = io.NopCloser(bytes.NewReader(raw))

	if err := api.Decode(r, &req); err != nil {
		return applyRequest{}, err
	}

	return req, nil
}

// applyRules runs one rule or all rules on every transaction of the tenant.
// A rule never touches a field in manual_fields, see rules.Resolve.
func (a *app) applyRules(w http.ResponseWriter, r *http.Request) error {
	req, err := readApplyRequest(r)
	if err != nil {
		return err
	}

	var updated int

	err = a.tenantRun(r, func(ctx context.Context) error {
		var list []storage.Rule

		if req.RuleID != nil {
			one, err := a.store.Rules().Get(ctx, *req.RuleID)
			if err != nil {
				return err
			}

			list = []storage.Rule{one}
		} else {
			var err error

			if list, err = a.store.Rules().List(ctx); err != nil {
				return err
			}
		}

		repo := a.store.Classification()

		inputs, err := repo.RuleInputs(ctx)
		if err != nil {
			return err
		}

		var changes []storage.ClassificationUpdate

		for _, in := range inputs {
			if u, changed := rules.Resolve(list, in); changed {
				changes = append(changes, u)
			}
		}

		updated = len(changes)

		if updated == 0 {
			return nil
		}

		return repo.Apply(ctx, changes)
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, applyResponse{Updated: updated})
}
