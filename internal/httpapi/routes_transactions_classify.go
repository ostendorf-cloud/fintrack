// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// This file holds the part of PATCH /transactions/{id} that issue 5 owns:
// category, project, tax flag and tags. Until issue 4 lands, patchTransaction
// serves the route. Issue 4 embeds classificationPatchBody in its own patch
// body, handles its own fields and calls patchClassification for these.

// classifiedTransaction is the transaction shape of docs/api.md as the
// classification routes answer it.
type classifiedTransaction struct {
	ID           uuid.UUID        `json:"id"`
	AccountID    uuid.UUID        `json:"account_id"`
	Status       string           `json:"status"`
	Amount       string           `json:"amount"`
	Currency     string           `json:"currency"`
	Creditor     string           `json:"creditor"`
	Debtor       string           `json:"debtor"`
	Remittance   string           `json:"remittance"`
	BankCode     string           `json:"bank_code"`
	ExternalID   string           `json:"external_id"`
	BookingDate  *string          `json:"booking_date"`
	ValueDate    *string          `json:"value_date"`
	CategoryID   *uuid.UUID       `json:"category_id"`
	ProjectID    *uuid.UUID       `json:"project_id"`
	TaxFlag      *storage.TaxFlag `json:"tax_flag"`
	ManualFields []string         `json:"manual_fields"`
	TagIDs       []uuid.UUID      `json:"tag_ids"`
	Source       string           `json:"source"`
}

func classifiedTransactionOf(v storage.TransactionView) classifiedTransaction {
	t := classifiedTransaction{
		ID: v.ID, AccountID: v.AccountID, Status: v.Status,
		Amount: v.Amount.String(), Currency: v.Currency,
		Creditor: v.Creditor, Debtor: v.Debtor, Remittance: v.Remittance,
		BankCode: v.BankCode, ExternalID: v.ExternalID,
		BookingDate: dateText(v.BookingDate), ValueDate: dateText(v.ValueDate),
		CategoryID: v.CategoryID, ProjectID: v.ProjectID, TaxFlag: v.TaxFlag,
		ManualFields: v.ManualFields, TagIDs: v.TagIDs, Source: v.Source,
	}

	if t.ManualFields == nil {
		t.ManualFields = []string{}
	}

	if t.TagIDs == nil {
		t.TagIDs = []uuid.UUID{}
	}

	return t
}

func dateText(t *time.Time) *string {
	if t == nil {
		return nil
	}

	s := t.Format(time.DateOnly)

	return &s
}

// classificationPatchBody is the part of the transaction patch that sets
// the classification. A key that is absent leaves the field alone, null
// clears it. Issue 4 decodes the body once into a struct that embeds this
// one next to its own manual fields.
type classificationPatchBody struct {
	CategoryID optional[uuid.UUID]       `json:"category_id"`
	ProjectID  optional[uuid.UUID]       `json:"project_id"`
	TaxFlag    optional[storage.TaxFlag] `json:"tax_flag"`
	TagIDs     *[]uuid.UUID              `json:"tag_ids"`
}

// empty reports whether the body names no classification field.
func (b classificationPatchBody) empty() bool {
	return !b.CategoryID.Set && !b.ProjectID.Set && !b.TaxFlag.Set && b.TagIDs == nil
}

// storagePatch validates the body and converts it.
func (b classificationPatchBody) storagePatch() (storage.ClassificationPatch, error) {
	if err := validTaxFlag(b.TaxFlag.Value); err != nil {
		return storage.ClassificationPatch{}, err
	}

	if b.TagIDs != nil && len(*b.TagIDs) > maxTagsPerTransaction {
		return storage.ClassificationPatch{}, api.Invalid("too many tags")
	}

	return storage.ClassificationPatch{
		Category: b.CategoryID.patch(),
		Project:  b.ProjectID.patch(),
		TaxFlag:  b.TaxFlag.patch(),
		TagIDs:   b.TagIDs,
	}, nil
}

const maxTagsPerTransaction = 100

// patchClassification applies the classification part of a patch inside the
// tenant scope of ctx and returns the transaction. An empty body is a no-op
// that returns the transaction as it is.
func (a *app) patchClassification(ctx context.Context, id uuid.UUID, b classificationPatchBody) (classifiedTransaction, error) {
	p, err := b.storagePatch()
	if err != nil {
		return classifiedTransaction{}, err
	}

	repo := a.store.Classification()

	var v storage.TransactionView

	if b.empty() {
		v, err = repo.Get(ctx, id)
	} else {
		v, err = repo.Patch(ctx, id, p)
	}

	if err != nil {
		return classifiedTransaction{}, storageError(err)
	}

	return classifiedTransactionOf(v), nil
}

// patchTransaction is the handler of PATCH /transactions/{id} for the
// classification fields.
func (a *app) patchTransaction(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var body classificationPatchBody
	if err := api.Decode(r, &body); err != nil {
		return err
	}

	var out classifiedTransaction

	err = a.tenantRun(r, func(ctx context.Context) error {
		var err error

		out, err = a.patchClassification(ctx, id, body)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}
