// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi_test

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/memstore"
)

// memLedger is an in-memory ledger behind the classification repositories.
// It checks references and keeps manual_fields like the real store, and
// nothing else.
type memLedger struct {
	mu         sync.Mutex
	categories []storage.Category
	tags       []storage.Tag
	projects   []storage.Project
	rules      []storage.Rule
	txs        []storage.TransactionView
	entries    []storage.StatEntry
}

func (f *fakeStore) Categories() storage.CategoryRepository { return memCategories{&f.ledger} }
func (f *fakeStore) Tags() storage.TagRepository            { return memTags{&f.ledger} }
func (f *fakeStore) Projects() storage.ProjectRepository    { return memProjects{&f.ledger} }
func (f *fakeStore) Rules() storage.RuleRepository          { return memRules{&f.ledger} }
func (f *fakeStore) Stats() storage.StatsRepository         { return memStats{&f.ledger} }

// Classification serves the transactions of the in memory store when
// onLedger is set, and the views of memLedger otherwise.
func (f *fakeStore) Classification() storage.ClassificationRepository {
	if f.onLedger {
		return f.Store.Classification()
	}

	return memClass{&f.ledger}
}

// refs lets the in memory store check references against memLedger.
func (f *fakeStore) refs() memstore.Refs {
	locked := func(has func(uuid.UUID) bool) func(uuid.UUID) bool {
		return func(id uuid.UUID) bool {
			f.ledger.mu.Lock()
			defer f.ledger.mu.Unlock()

			return has(id)
		}
	}

	return memstore.Refs{
		Category: locked(f.ledger.hasCategory),
		Project:  locked(f.ledger.hasProject),
		Tag:      locked(f.ledger.hasTag),
	}
}

func (l *memLedger) hasCategory(id uuid.UUID) bool {
	return slices.ContainsFunc(l.categories, func(c storage.Category) bool { return c.ID == id })
}

func (l *memLedger) hasProject(id uuid.UUID) bool {
	return slices.ContainsFunc(l.projects, func(p storage.Project) bool { return p.ID == id })
}

func (l *memLedger) hasTag(id uuid.UUID) bool {
	return slices.ContainsFunc(l.tags, func(t storage.Tag) bool { return t.ID == id })
}

type memCategories struct{ l *memLedger }

func (r memCategories) List(context.Context) ([]storage.Category, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	return slices.Clone(r.l.categories), nil
}

func (r memCategories) Get(_ context.Context, id uuid.UUID) (storage.Category, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for _, c := range r.l.categories {
		if c.ID == id {
			return c, nil
		}
	}

	return storage.Category{}, storage.ErrNotFound
}

func (r memCategories) Create(_ context.Context, c storage.Category) (storage.Category, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	if c.ParentID != nil && !r.l.hasCategory(*c.ParentID) {
		return storage.Category{}, storage.ErrBadReference
	}

	c.ID = uuid.New()
	r.l.categories = append(r.l.categories, c)

	return c, nil
}

func (r memCategories) Update(_ context.Context, c storage.Category) (storage.Category, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	if c.ParentID != nil && !r.l.hasCategory(*c.ParentID) {
		return storage.Category{}, storage.ErrBadReference
	}

	for i := range r.l.categories {
		if r.l.categories[i].ID == c.ID {
			r.l.categories[i] = c

			return c, nil
		}
	}

	return storage.Category{}, storage.ErrNotFound
}

func (r memCategories) Delete(_ context.Context, id uuid.UUID) error {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for _, tx := range r.l.txs {
		if tx.CategoryID != nil && *tx.CategoryID == id {
			return storage.ErrInUse
		}
	}

	for i, c := range r.l.categories {
		if c.ID == id {
			r.l.categories = slices.Delete(r.l.categories, i, i+1)

			return nil
		}
	}

	return storage.ErrNotFound
}

type memTags struct{ l *memLedger }

func (r memTags) List(context.Context) ([]storage.Tag, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	return slices.Clone(r.l.tags), nil
}

func (r memTags) Create(_ context.Context, name string) (storage.Tag, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	if slices.ContainsFunc(r.l.tags, func(t storage.Tag) bool { return t.Name == name }) {
		return storage.Tag{}, storage.ErrConflict
	}

	t := storage.Tag{ID: uuid.New(), Name: name}
	r.l.tags = append(r.l.tags, t)

	return t, nil
}

func (r memTags) Delete(_ context.Context, id uuid.UUID) error {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for i, t := range r.l.tags {
		if t.ID == id {
			r.l.tags = slices.Delete(r.l.tags, i, i+1)

			return nil
		}
	}

	return storage.ErrNotFound
}

type memProjects struct{ l *memLedger }

func (r memProjects) List(context.Context) ([]storage.Project, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	return slices.Clone(r.l.projects), nil
}

func (r memProjects) Get(_ context.Context, id uuid.UUID) (storage.Project, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for _, p := range r.l.projects {
		if p.ID == id {
			return p, nil
		}
	}

	return storage.Project{}, storage.ErrNotFound
}

func (r memProjects) Create(_ context.Context, p storage.Project) (storage.Project, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	p.ID = uuid.New()
	r.l.projects = append(r.l.projects, p)

	return p, nil
}

func (r memProjects) Update(_ context.Context, p storage.Project) (storage.Project, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for i := range r.l.projects {
		if r.l.projects[i].ID == p.ID {
			r.l.projects[i] = p

			return p, nil
		}
	}

	return storage.Project{}, storage.ErrNotFound
}

func (r memProjects) Delete(_ context.Context, id uuid.UUID) error {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for i, p := range r.l.projects {
		if p.ID == id {
			r.l.projects = slices.Delete(r.l.projects, i, i+1)

			return nil
		}
	}

	return storage.ErrNotFound
}

type memRules struct{ l *memLedger }

func (r memRules) List(context.Context) ([]storage.Rule, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	out := slices.Clone(r.l.rules)
	slices.SortStableFunc(out, func(a, b storage.Rule) int { return a.Priority - b.Priority })

	return out, nil
}

func (r memRules) Get(_ context.Context, id uuid.UUID) (storage.Rule, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for _, rule := range r.l.rules {
		if rule.ID == id {
			return rule, nil
		}
	}

	return storage.Rule{}, storage.ErrNotFound
}

func (r memRules) Create(_ context.Context, rule storage.Rule) (storage.Rule, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	if rule.CategoryID != nil && !r.l.hasCategory(*rule.CategoryID) {
		return storage.Rule{}, storage.ErrBadReference
	}

	rule.ID = uuid.New()
	r.l.rules = append(r.l.rules, rule)

	return rule, nil
}

func (r memRules) Update(_ context.Context, rule storage.Rule) (storage.Rule, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for i := range r.l.rules {
		if r.l.rules[i].ID == rule.ID {
			r.l.rules[i] = rule

			return rule, nil
		}
	}

	return storage.Rule{}, storage.ErrNotFound
}

func (r memRules) Delete(_ context.Context, id uuid.UUID) error {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for i, rule := range r.l.rules {
		if rule.ID == id {
			r.l.rules = slices.Delete(r.l.rules, i, i+1)

			return nil
		}
	}

	return storage.ErrNotFound
}

type memClass struct{ l *memLedger }

func (r memClass) find(id uuid.UUID) int {
	return slices.IndexFunc(r.l.txs, func(t storage.TransactionView) bool { return t.ID == id })
}

func (r memClass) Get(_ context.Context, id uuid.UUID) (storage.TransactionView, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	if i := r.find(id); i >= 0 {
		return r.l.txs[i], nil
	}

	return storage.TransactionView{}, storage.ErrNotFound
}

func setField(fields []string, name string, set bool) []string {
	fields = slices.DeleteFunc(slices.Clone(fields), func(f string) bool { return f == name })
	if set {
		fields = append(fields, name)
	}

	slices.Sort(fields)

	return fields
}

func (r memClass) Patch(_ context.Context, id uuid.UUID, p storage.ClassificationPatch) (storage.TransactionView, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	i := r.find(id)
	if i < 0 {
		return storage.TransactionView{}, storage.ErrNotFound
	}

	tx := r.l.txs[i]

	if p.Category.Set {
		if p.Category.Value != nil && !r.l.hasCategory(*p.Category.Value) {
			return storage.TransactionView{}, storage.ErrBadReference
		}

		tx.CategoryID = p.Category.Value
		tx.ManualFields = setField(tx.ManualFields, storage.FieldCategory, p.Category.Value != nil)
	}

	if p.Project.Set {
		if p.Project.Value != nil && !r.l.hasProject(*p.Project.Value) {
			return storage.TransactionView{}, storage.ErrBadReference
		}

		tx.ProjectID = p.Project.Value
		tx.ManualFields = setField(tx.ManualFields, storage.FieldProject, p.Project.Value != nil)
	}

	if p.TaxFlag.Set {
		tx.TaxFlag = p.TaxFlag.Value
		tx.ManualFields = setField(tx.ManualFields, storage.FieldTaxFlag, p.TaxFlag.Value != nil)
	}

	if p.TagIDs != nil {
		for _, t := range *p.TagIDs {
			if !r.l.hasTag(t) {
				return storage.TransactionView{}, storage.ErrBadReference
			}
		}

		tx.TagIDs = slices.Clone(*p.TagIDs)
	}

	r.l.txs[i] = tx

	return tx, nil
}

func (r memClass) ListTax(_ context.Context, year int) ([]storage.TransactionView, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	var out []storage.TransactionView

	for _, tx := range r.l.txs {
		if tx.TaxFlag != nil && tx.TaxFlag.TaxYear == year {
			out = append(out, tx)
		}
	}

	return out, nil
}

func (r memClass) RuleInputs(context.Context) ([]storage.RuleInput, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	out := make([]storage.RuleInput, 0, len(r.l.txs))
	for _, tx := range r.l.txs {
		out = append(out, storage.RuleInput{
			ID: tx.ID, Amount: tx.Amount, Creditor: tx.Creditor, Debtor: tx.Debtor,
			Remittance: tx.Remittance, CategoryID: tx.CategoryID, ProjectID: tx.ProjectID,
			TaxFlag: tx.TaxFlag, ManualFields: tx.ManualFields,
		})
	}

	return out, nil
}

func (r memClass) Apply(_ context.Context, updates []storage.ClassificationUpdate) error {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	for _, u := range updates {
		i := r.find(u.ID)
		if i < 0 {
			return storage.ErrNotFound
		}

		r.l.txs[i].CategoryID, r.l.txs[i].ProjectID, r.l.txs[i].TaxFlag = u.CategoryID, u.ProjectID, u.TaxFlag
	}

	return nil
}

type memStats struct{ l *memLedger }

func (r memStats) Entries(_ context.Context, from, to time.Time) ([]storage.StatEntry, error) {
	r.l.mu.Lock()
	defer r.l.mu.Unlock()

	var out []storage.StatEntry

	for _, e := range r.l.entries {
		if !e.Date.Before(from) && !e.Date.After(to) {
			out = append(out, e)
		}
	}

	return out, nil
}

// mustMoney parses a fixture amount.
func mustMoney(s string) money.Decimal {
	d, err := money.Parse(s)
	if err != nil {
		panic(err)
	}

	return d
}
