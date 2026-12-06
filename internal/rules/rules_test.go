// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package rules_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/rules"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

func dec(t *testing.T, s string) *money.Decimal {
	t.Helper()

	d, err := money.Parse(s)
	if err != nil {
		t.Fatal(err)
	}

	return &d
}

func TestMatches(t *testing.T) {
	t.Parallel()

	in := storage.RuleInput{
		Amount:     *dec(t, "-49.90"),
		Creditor:   "Fixture Energy GmbH",
		Debtor:     "Jane Example",
		Remittance: "Abschlag Strom 03/2026",
	}

	tests := []struct {
		name  string
		match storage.RuleMatch
		want  bool
	}{
		{name: "creditor equal ignoring case", match: storage.RuleMatch{Creditor: "fixture energy gmbh"}, want: true},
		{name: "creditor is no substring match", match: storage.RuleMatch{Creditor: "Fixture"}, want: false},
		{name: "debtor", match: storage.RuleMatch{Debtor: "Jane Example"}, want: true},
		{name: "remittance part", match: storage.RuleMatch{RemittanceContains: "strom"}, want: true},
		{name: "remittance missing", match: storage.RuleMatch{RemittanceContains: "gas"}, want: false},
		{name: "min amount below", match: storage.RuleMatch{MinAmount: dec(t, "-50")}, want: true},
		{name: "min amount at boundary", match: storage.RuleMatch{MinAmount: dec(t, "-49.90")}, want: true},
		{name: "min amount above", match: storage.RuleMatch{MinAmount: dec(t, "-10")}, want: false},
		{name: "max amount at boundary", match: storage.RuleMatch{MaxAmount: dec(t, "-49.90")}, want: true},
		{name: "max amount below", match: storage.RuleMatch{MaxAmount: dec(t, "-60")}, want: false},
		{name: "all set fields must match", match: storage.RuleMatch{Creditor: "Fixture Energy GmbH", RemittanceContains: "gas"}, want: false},
		{name: "empty matches everything", match: storage.RuleMatch{}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := rules.Matches(tc.match, in); got != tc.want {
				t.Errorf("Matches = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()

	var (
		food    = uuid.New()
		energy  = uuid.New()
		holiday = uuid.New()
		flag    = &storage.TaxFlag{TaxYear: 2026}
	)

	base := storage.RuleInput{ID: uuid.New(), Amount: *dec(t, "-20"), Creditor: "Fixture Shop"}

	tests := []struct {
		name        string
		rules       []storage.Rule
		input       func(storage.RuleInput) storage.RuleInput
		wantCat     *uuid.UUID
		wantProject *uuid.UUID
		wantTax     *storage.TaxFlag
		wantChanged bool
	}{
		{
			name:        "no rule",
			wantChanged: false,
		},
		{
			name:        "matching rule sets all three",
			rules:       []storage.Rule{{Match: storage.RuleMatch{Creditor: "Fixture Shop"}, CategoryID: &food, ProjectID: &holiday, TaxFlag: flag}},
			wantCat:     &food,
			wantProject: &holiday,
			wantTax:     flag,
			wantChanged: true,
		},
		{
			name: "lower priority wins a field",
			rules: []storage.Rule{
				{Priority: 200, Match: storage.RuleMatch{Creditor: "Fixture Shop"}, CategoryID: &energy},
				{Priority: 10, Match: storage.RuleMatch{Creditor: "Fixture Shop"}, CategoryID: &food},
			},
			wantCat:     &food,
			wantChanged: true,
		},
		{
			name: "a later rule fills a field the first left open",
			rules: []storage.Rule{
				{Priority: 10, Match: storage.RuleMatch{Creditor: "Fixture Shop"}, CategoryID: &food},
				{Priority: 20, Match: storage.RuleMatch{Creditor: "Fixture Shop"}, ProjectID: &holiday},
			},
			wantCat:     &food,
			wantProject: &holiday,
			wantChanged: true,
		},
		{
			name:  "manual field is never overwritten",
			rules: []storage.Rule{{Match: storage.RuleMatch{Creditor: "Fixture Shop"}, CategoryID: &food, ProjectID: &holiday}},
			input: func(in storage.RuleInput) storage.RuleInput {
				in.CategoryID = &energy
				in.ManualFields = []string{storage.FieldCategory}

				return in
			},
			wantCat:     &energy,
			wantProject: &holiday,
			wantChanged: true,
		},
		{
			name:  "same result is no change",
			rules: []storage.Rule{{Match: storage.RuleMatch{Creditor: "Fixture Shop"}, CategoryID: &food}},
			input: func(in storage.RuleInput) storage.RuleInput {
				in.CategoryID = &food

				return in
			},
			wantCat:     &food,
			wantChanged: false,
		},
		{
			name:        "rule that does not match",
			rules:       []storage.Rule{{Match: storage.RuleMatch{Creditor: "Other"}, CategoryID: &food}},
			wantChanged: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			in := base
			if tc.input != nil {
				in = tc.input(in)
			}

			got, changed := rules.Resolve(tc.rules, in)

			if changed != tc.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tc.wantChanged)
			}

			if !sameID(got.CategoryID, tc.wantCat) || !sameID(got.ProjectID, tc.wantProject) {
				t.Errorf("category %v project %v, want %v and %v", got.CategoryID, got.ProjectID, tc.wantCat, tc.wantProject)
			}

			if (got.TaxFlag == nil) != (tc.wantTax == nil) {
				t.Errorf("tax flag = %v, want %v", got.TaxFlag, tc.wantTax)
			}
		})
	}
}

func sameID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}
