// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package rules decides which category, project and tax flag a rule run
// gives a transaction. It reads and writes nothing itself.
package rules

import (
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// Matches reports whether every set condition of m holds for in. Creditor
// and debtor compare equal and the remittance text compares as a part, all
// ignoring case. Amounts compare signed, so a spending is negative.
func Matches(m storage.RuleMatch, in storage.RuleInput) bool {
	if m.Creditor != "" && !strings.EqualFold(m.Creditor, in.Creditor) {
		return false
	}

	if m.Debtor != "" && !strings.EqualFold(m.Debtor, in.Debtor) {
		return false
	}

	if m.RemittanceContains != "" &&
		!strings.Contains(strings.ToLower(in.Remittance), strings.ToLower(m.RemittanceContains)) {
		return false
	}

	if m.MinAmount != nil && in.Amount.Cmp(*m.MinAmount) < 0 {
		return false
	}

	if m.MaxAmount != nil && in.Amount.Cmp(*m.MaxAmount) > 0 {
		return false
	}

	return true
}

// Resolve runs the rules on one transaction. A lower priority runs first and
// the first matching rule that sets a field wins it. A field listed in the
// transaction's manual fields is never touched. changed reports whether the
// result differs from the transaction as it is.
func Resolve(rules []storage.Rule, in storage.RuleInput) (u storage.ClassificationUpdate, changed bool) {
	ordered := slices.Clone(rules)
	slices.SortStableFunc(ordered, func(a, b storage.Rule) int { return a.Priority - b.Priority })

	u = storage.ClassificationUpdate{
		ID:         in.ID,
		CategoryID: in.CategoryID,
		ProjectID:  in.ProjectID,
		TaxFlag:    in.TaxFlag,
	}

	var doneCategory, doneProject, doneTax bool

	manual := func(field string) bool { return slices.Contains(in.ManualFields, field) }

	for _, r := range ordered {
		if !Matches(r.Match, in) {
			continue
		}

		if !doneCategory && r.CategoryID != nil && !manual(storage.FieldCategory) {
			u.CategoryID, doneCategory = r.CategoryID, true
		}

		if !doneProject && r.ProjectID != nil && !manual(storage.FieldProject) {
			u.ProjectID, doneProject = r.ProjectID, true
		}

		if !doneTax && r.TaxFlag != nil && !manual(storage.FieldTaxFlag) {
			u.TaxFlag, doneTax = r.TaxFlag, true
		}
	}

	changed = !sameID(u.CategoryID, in.CategoryID) ||
		!sameID(u.ProjectID, in.ProjectID) ||
		!sameFlag(u.TaxFlag, in.TaxFlag)

	return u, changed
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

func sameFlag(a, b *storage.TaxFlag) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}
