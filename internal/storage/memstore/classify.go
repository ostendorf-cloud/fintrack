// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package memstore

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// Refs tells the classification repository which categories, projects and
// tags exist. The store keeps none of them. A nil function means that none
// exists, like an empty table.
type Refs struct {
	Category func(uuid.UUID) bool
	Project  func(uuid.UUID) bool
	Tag      func(uuid.UUID) bool
}

func (r Refs) has(f func(uuid.UUID) bool, id uuid.UUID) bool {
	return f != nil && f(id)
}

// SetRefs installs the reference checks of the classification repository.
func (s *Store) SetRefs(r Refs) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refs = r
}

// Classification implements storage.ClassificationStore for the Get and
// Patch calls on the transactions of this store. The other methods of the
// repository are not modelled and panic.
func (s *Store) Classification() storage.ClassificationRepository {
	return classification{s: s}
}

type classification struct {
	// ClassificationRepository stays nil, so an unmodelled call panics.
	storage.ClassificationRepository

	s *Store
}

func setField(fields []string, name string, set bool) []string {
	fields = slices.DeleteFunc(slices.Clone(fields), func(f string) bool { return f == name })
	if set {
		fields = append(fields, name)
	}

	slices.Sort(fields)

	return fields
}

// Get returns one transaction, or ErrNotFound.
func (c classification) Get(ctx context.Context, id uuid.UUID) (storage.TransactionView, error) {
	l, i, err := transactions{c.s}.index(ctx, id)
	if err != nil {
		return storage.TransactionView{}, err
	}

	return l.transactions[i].View(), nil
}

// Patch applies p like the real store: it checks the references first, and
// it marks a set field in manual_fields.
func (c classification) Patch(ctx context.Context, id uuid.UUID, p storage.ClassificationPatch) (storage.TransactionView, error) {
	l, i, err := transactions{c.s}.index(ctx, id)
	if err != nil {
		return storage.TransactionView{}, err
	}

	c.s.mu.Lock()
	refs := c.s.refs
	c.s.mu.Unlock()

	if p.Category.Value != nil && !refs.has(refs.Category, *p.Category.Value) ||
		p.Project.Value != nil && !refs.has(refs.Project, *p.Project.Value) {
		return storage.TransactionView{}, storage.ErrBadReference
	}

	if p.TagIDs != nil {
		for _, tag := range *p.TagIDs {
			if !refs.has(refs.Tag, tag) {
				return storage.TransactionView{}, storage.ErrBadReference
			}
		}
	}

	t := &l.transactions[i]

	if p.Category.Set {
		t.CategoryID = p.Category.Value
		t.ManualFields = setField(t.ManualFields, storage.FieldCategory, p.Category.Value != nil)
	}

	if p.Project.Set {
		t.ProjectID = p.Project.Value
		t.ManualFields = setField(t.ManualFields, storage.FieldProject, p.Project.Value != nil)
	}

	if p.TaxFlag.Set {
		t.TaxYear, t.TaxNote = nil, ""

		if f := p.TaxFlag.Value; f != nil {
			year := f.TaxYear
			t.TaxYear, t.TaxNote = &year, f.Note
		}

		t.ManualFields = setField(t.ManualFields, storage.FieldTaxFlag, p.TaxFlag.Value != nil)
	}

	if p.TagIDs != nil {
		t.TagIDs = slices.Clone(*p.TagIDs)
	}

	return t.View(), nil
}
