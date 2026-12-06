// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	"github.com/ostendorf-cloud/fintrack/internal/storage/postgres/sqlcgen"
)

// pgForeignKeyViolation is the SQLSTATE of a foreign key violation.
const pgForeignKeyViolation = "23503"

var _ storage.ClassificationStore = (*Store)(nil)

// Categories returns the category repository.
func (s *Store) Categories() storage.CategoryRepository { return categories{} }

// Tags returns the tag repository.
func (s *Store) Tags() storage.TagRepository { return tags{} }

// Projects returns the project repository.
func (s *Store) Projects() storage.ProjectRepository { return projects{} }

// Rules returns the rule repository.
func (s *Store) Rules() storage.RuleRepository { return rules{} }

// Classification returns the repository of the transaction classification.
func (s *Store) Classification() storage.ClassificationRepository { return classification{} }

// Stats returns the repository the statistics read.
func (s *Store) Stats() storage.StatsRepository { return stats{} }

// mapWrite is mapError for an insert or update. A foreign key violation
// there means the request named a row that does not exist.
func mapWrite(err error) error {
	if hasCode(err, pgForeignKeyViolation) {
		return storage.ErrBadReference
	}

	return mapError(err)
}

// mapDelete is mapError for a delete. A foreign key violation there means
// another row still points at the target.
func mapDelete(err error) error {
	if hasCode(err, pgForeignKeyViolation) {
		return storage.ErrInUse
	}

	return mapError(err)
}

func hasCode(err error, code string) bool {
	var pgErr *pgconn.PgError

	return errors.As(err, &pgErr) && pgErr.Code == code
}

// deleted turns the row count of a delete into ErrNotFound for none.
func deleted(n int64, err error) error {
	if err != nil {
		return mapDelete(err)
	}

	if n == 0 {
		return storage.ErrNotFound
	}

	return nil
}

func pgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}

	return pgtype.UUID{Bytes: *id, Valid: true}
}

func fromPgUUID(id pgtype.UUID) *uuid.UUID {
	if !id.Valid {
		return nil
	}

	u := uuid.UUID(id.Bytes)

	return &u
}

func pgTaxYear(f *storage.TaxFlag) (pgtype.Int4, string) {
	if f == nil {
		return pgtype.Int4{}, ""
	}

	return pgtype.Int4{Int32: int32(f.TaxYear), Valid: true}, f.Note //nolint:gosec // a tax year is validated to four digits
}

func fromTaxYear(year pgtype.Int4, note string) *storage.TaxFlag {
	if !year.Valid {
		return nil
	}

	return &storage.TaxFlag{TaxYear: int(year.Int32), Note: note}
}

func parseMoney(s string) (money.Decimal, error) {
	d, err := money.Parse(s)
	if err != nil {
		return money.Decimal{}, fmt.Errorf("postgres: read amount: %w", err)
	}

	return d, nil
}

type categories struct{}

func toCategory(c sqlcgen.Category) storage.Category {
	return storage.Category{ID: c.ID, Name: c.Name, ParentID: fromPgUUID(c.ParentID)}
}

// List returns every category by name.
func (categories) List(ctx context.Context) ([]storage.Category, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListCategories(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, toCategory(r))
	}

	return out, nil
}

// Get returns one category, or storage.ErrNotFound.
func (categories) Get(ctx context.Context, id uuid.UUID) (storage.Category, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Category{}, err
	}

	row, err := q.GetCategory(ctx, id)
	if err != nil {
		return storage.Category{}, mapError(err)
	}

	return toCategory(row), nil
}

// Create inserts a category, or returns storage.ErrBadReference for an unknown parent.
func (categories) Create(ctx context.Context, c storage.Category) (storage.Category, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Category{}, err
	}

	row, err := q.CreateCategory(ctx, sqlcgen.CreateCategoryParams{Name: c.Name, ParentID: pgUUID(c.ParentID)})
	if err != nil {
		return storage.Category{}, mapWrite(err)
	}

	return toCategory(row), nil
}

// Update replaces name and parent, or returns storage.ErrNotFound.
func (categories) Update(ctx context.Context, c storage.Category) (storage.Category, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Category{}, err
	}

	row, err := q.UpdateCategory(ctx, sqlcgen.UpdateCategoryParams{ID: c.ID, Name: c.Name, ParentID: pgUUID(c.ParentID)})
	if err != nil {
		return storage.Category{}, mapWrite(err)
	}

	return toCategory(row), nil
}

// Delete removes a category, or returns storage.ErrInUse while rows point at it.
func (categories) Delete(ctx context.Context, id uuid.UUID) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	return deleted(q.DeleteCategory(ctx, id))
}

type tags struct{}

// List returns every tag by name.
func (tags) List(ctx context.Context) ([]storage.Tag, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListTags(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.Tag, 0, len(rows))
	for _, r := range rows {
		out = append(out, storage.Tag{ID: r.ID, Name: r.Name})
	}

	return out, nil
}

// Create inserts a tag, or returns storage.ErrConflict for a taken name.
func (tags) Create(ctx context.Context, name string) (storage.Tag, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Tag{}, err
	}

	row, err := q.CreateTag(ctx, name)
	if err != nil {
		return storage.Tag{}, mapError(err)
	}

	return storage.Tag{ID: row.ID, Name: row.Name}, nil
}

// Delete removes a tag and its links to transactions.
func (tags) Delete(ctx context.Context, id uuid.UUID) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	return deleted(q.DeleteTag(ctx, id))
}

type projects struct{}

func toProject(id uuid.UUID, name, budget, currency string, archived bool, totalCost string) (storage.Project, error) {
	p := storage.Project{ID: id, Name: name, Currency: currency, Archived: archived}

	if budget != "" {
		b, err := parseMoney(budget)
		if err != nil {
			return storage.Project{}, err
		}

		p.Budget = &b
	}

	cost, err := parseMoney(totalCost)
	if err != nil {
		return storage.Project{}, err
	}

	p.TotalCost = cost

	return p, nil
}

func pgBudget(b *money.Decimal) pgtype.Text {
	if b == nil {
		return pgtype.Text{}
	}

	return pgtype.Text{String: b.String(), Valid: true}
}

// List returns every project with its total cost.
func (projects) List(ctx context.Context) ([]storage.Project, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListProjects(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.Project, 0, len(rows))

	for _, r := range rows {
		p, err := toProject(r.ID, r.Name, r.Budget, r.Currency, r.Archived, r.TotalCost)
		if err != nil {
			return nil, err
		}

		out = append(out, p)
	}

	return out, nil
}

// Get returns one project with its total cost, or storage.ErrNotFound.
func (projects) Get(ctx context.Context, id uuid.UUID) (storage.Project, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Project{}, err
	}

	r, err := q.GetProject(ctx, id)
	if err != nil {
		return storage.Project{}, mapError(err)
	}

	return toProject(r.ID, r.Name, r.Budget, r.Currency, r.Archived, r.TotalCost)
}

// Create inserts a project and returns it.
func (p projects) Create(ctx context.Context, in storage.Project) (storage.Project, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Project{}, err
	}

	id, err := q.CreateProject(ctx, sqlcgen.CreateProjectParams{Name: in.Name, Currency: in.Currency, Budget: pgBudget(in.Budget)})
	if err != nil {
		return storage.Project{}, mapWrite(err)
	}

	return p.Get(ctx, id)
}

// Update replaces name, budget and archived, or returns storage.ErrNotFound.
func (p projects) Update(ctx context.Context, in storage.Project) (storage.Project, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Project{}, err
	}

	n, err := q.UpdateProject(ctx, sqlcgen.UpdateProjectParams{ID: in.ID, Name: in.Name, Archived: in.Archived, Budget: pgBudget(in.Budget)})
	if err != nil {
		return storage.Project{}, mapWrite(err)
	}

	if n == 0 {
		return storage.Project{}, storage.ErrNotFound
	}

	return p.Get(ctx, in.ID)
}

// Delete removes a project. The database unassigns its transactions.
func (projects) Delete(ctx context.Context, id uuid.UUID) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	return deleted(q.DeleteProject(ctx, id))
}

type rules struct{}

func toRule(r sqlcgen.Rule) (storage.Rule, error) {
	out := storage.Rule{
		ID:         r.ID,
		CategoryID: fromPgUUID(r.CategoryID),
		ProjectID:  fromPgUUID(r.ProjectID),
		TaxFlag:    fromTaxYear(r.TaxYear, r.TaxNote),
		Priority:   int(r.Priority),
	}

	if err := json.Unmarshal(r.Match, &out.Match); err != nil {
		return storage.Rule{}, fmt.Errorf("postgres: read rule match: %w", err)
	}

	return out, nil
}

// List returns the rules in run order.
func (rules) List(ctx context.Context) ([]storage.Rule, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListRules(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.Rule, 0, len(rows))

	for _, r := range rows {
		rule, err := toRule(r)
		if err != nil {
			return nil, err
		}

		out = append(out, rule)
	}

	return out, nil
}

// Get returns one rule, or storage.ErrNotFound.
func (rules) Get(ctx context.Context, id uuid.UUID) (storage.Rule, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Rule{}, err
	}

	row, err := q.GetRule(ctx, id)
	if err != nil {
		return storage.Rule{}, mapError(err)
	}

	return toRule(row)
}

// Create inserts a rule, or returns storage.ErrBadReference for an unknown category or project.
func (rules) Create(ctx context.Context, in storage.Rule) (storage.Rule, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Rule{}, err
	}

	match, err := json.Marshal(in.Match)
	if err != nil {
		return storage.Rule{}, fmt.Errorf("postgres: write rule match: %w", err)
	}

	year, note := pgTaxYear(in.TaxFlag)

	row, err := q.CreateRule(ctx, sqlcgen.CreateRuleParams{
		Match:      match,
		CategoryID: pgUUID(in.CategoryID),
		ProjectID:  pgUUID(in.ProjectID),
		TaxYear:    year,
		TaxNote:    note,
		Priority:   int32(in.Priority), //nolint:gosec // the priority is validated to a small range
	})
	if err != nil {
		return storage.Rule{}, mapWrite(err)
	}

	return toRule(row)
}

// Update replaces every field of a rule, or returns storage.ErrNotFound.
func (rules) Update(ctx context.Context, in storage.Rule) (storage.Rule, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.Rule{}, err
	}

	match, err := json.Marshal(in.Match)
	if err != nil {
		return storage.Rule{}, fmt.Errorf("postgres: write rule match: %w", err)
	}

	year, note := pgTaxYear(in.TaxFlag)

	row, err := q.UpdateRule(ctx, sqlcgen.UpdateRuleParams{
		ID:         in.ID,
		Match:      match,
		CategoryID: pgUUID(in.CategoryID),
		ProjectID:  pgUUID(in.ProjectID),
		TaxYear:    year,
		TaxNote:    note,
		Priority:   int32(in.Priority), //nolint:gosec // the priority is validated to a small range
	})
	if err != nil {
		return storage.Rule{}, mapWrite(err)
	}

	return toRule(row)
}

// Delete removes a rule.
func (rules) Delete(ctx context.Context, id uuid.UUID) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	return deleted(q.DeleteRule(ctx, id))
}

type classification struct{}

func dateOf(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}

	t := d.Time

	return &t
}

// Get returns one transaction in the API shape, or storage.ErrNotFound.
func (classification) Get(ctx context.Context, id uuid.UUID) (storage.TransactionView, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.TransactionView{}, err
	}

	r, err := q.GetTransactionView(ctx, id)
	if err != nil {
		return storage.TransactionView{}, mapError(err)
	}

	return toView(sqlcgen.ListTaxTransactionsRow(r))
}

// toView converts the shared column set of the transaction view queries.
func toView(r sqlcgen.ListTaxTransactionsRow) (storage.TransactionView, error) {
	amount, err := parseMoney(r.Amount)
	if err != nil {
		return storage.TransactionView{}, err
	}

	return storage.TransactionView{
		ID:           r.ID,
		AccountID:    r.AccountID,
		Source:       r.Source,
		ExternalID:   r.ExternalID.String,
		Status:       r.Status,
		Amount:       amount,
		Currency:     r.Currency,
		Creditor:     r.Creditor,
		Debtor:       r.Debtor,
		Remittance:   r.Remittance,
		BankCode:     r.BankCode,
		BookingDate:  dateOf(r.BookingDate),
		ValueDate:    dateOf(r.ValueDate),
		CategoryID:   fromPgUUID(r.CategoryID),
		ProjectID:    fromPgUUID(r.ProjectID),
		TaxFlag:      fromTaxYear(r.TaxYear, r.TaxNote),
		ManualFields: r.ManualFields,
		TagIDs:       r.TagIds,
	}, nil
}

// Patch applies the classification patch under a row lock and returns the transaction.
func (c classification) Patch(ctx context.Context, id uuid.UUID, p storage.ClassificationPatch) (storage.TransactionView, error) {
	q, err := queries(ctx)
	if err != nil {
		return storage.TransactionView{}, err
	}

	row, err := q.LockTransactionClassification(ctx, id)
	if err != nil {
		return storage.TransactionView{}, mapError(err)
	}

	category := fromPgUUID(row.CategoryID)
	project := fromPgUUID(row.ProjectID)
	flag := fromTaxYear(row.TaxYear, row.TaxNote)
	manual := slices.Clone(row.ManualFields)

	// A set field joins manual_fields, a cleared one leaves it.
	mark := func(cleared bool, field string) {
		manual = slices.DeleteFunc(manual, func(f string) bool { return f == field })

		if !cleared {
			manual = append(manual, field)
		}
	}

	if p.Category.Set {
		category = p.Category.Value
		mark(category == nil, storage.FieldCategory)
	}

	if p.Project.Set {
		project = p.Project.Value
		mark(project == nil, storage.FieldProject)
	}

	if p.TaxFlag.Set {
		flag = p.TaxFlag.Value
		mark(flag == nil, storage.FieldTaxFlag)
	}

	slices.Sort(manual)

	year, note := pgTaxYear(flag)

	err = q.SetTransactionClassification(ctx, sqlcgen.SetTransactionClassificationParams{
		ID:           id,
		CategoryID:   pgUUID(category),
		ProjectID:    pgUUID(project),
		TaxYear:      year,
		TaxNote:      note,
		ManualFields: manual,
	})
	if err != nil {
		return storage.TransactionView{}, mapWrite(err)
	}

	if p.TagIDs != nil {
		if err := q.ClearTransactionTags(ctx, id); err != nil {
			return storage.TransactionView{}, mapError(err)
		}

		if len(*p.TagIDs) > 0 {
			if err := q.AddTransactionTags(ctx, sqlcgen.AddTransactionTagsParams{TransactionID: id, Column2: *p.TagIDs}); err != nil {
				return storage.TransactionView{}, mapWrite(err)
			}
		}
	}

	return c.Get(ctx, id)
}

// ListTax returns the transactions flagged for one tax year.
func (classification) ListTax(ctx context.Context, year int) ([]storage.TransactionView, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListTaxTransactions(ctx, pgtype.Int4{Int32: int32(year), Valid: true}) //nolint:gosec // the year is validated to four digits
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.TransactionView, 0, len(rows))

	for _, r := range rows {
		v, err := toView(r)
		if err != nil {
			return nil, err
		}

		out = append(out, v)
	}

	return out, nil
}

// RuleInputs returns every transaction with the fields a rule reads.
func (classification) RuleInputs(ctx context.Context) ([]storage.RuleInput, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListRuleInputs(ctx)
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.RuleInput, 0, len(rows))

	for _, r := range rows {
		amount, err := parseMoney(r.Amount)
		if err != nil {
			return nil, err
		}

		out = append(out, storage.RuleInput{
			ID:           r.ID,
			Amount:       amount,
			Creditor:     r.Creditor,
			Debtor:       r.Debtor,
			Remittance:   r.Remittance,
			CategoryID:   fromPgUUID(r.CategoryID),
			ProjectID:    fromPgUUID(r.ProjectID),
			TaxFlag:      fromTaxYear(r.TaxYear, r.TaxNote),
			ManualFields: r.ManualFields,
		})
	}

	return out, nil
}

// Apply writes the result of a rule run.
func (classification) Apply(ctx context.Context, updates []storage.ClassificationUpdate) error {
	q, err := queries(ctx)
	if err != nil {
		return err
	}

	for _, u := range updates {
		year, note := pgTaxYear(u.TaxFlag)

		// manual_fields stays as it is: the rule run never sets a manual field
		// and so never needs to change the list.
		err := q.ApplyRuleResult(ctx, sqlcgen.ApplyRuleResultParams{
			ID:         u.ID,
			CategoryID: pgUUID(u.CategoryID),
			ProjectID:  pgUUID(u.ProjectID),
			TaxYear:    year,
			TaxNote:    note,
		})
		if err != nil {
			return mapWrite(err)
		}
	}

	return nil
}

type stats struct{}

// Entries returns the booked transactions from from to to with their account share.
func (stats) Entries(ctx context.Context, from, to time.Time) ([]storage.StatEntry, error) {
	q, err := queries(ctx)
	if err != nil {
		return nil, err
	}

	rows, err := q.ListStatEntries(ctx, sqlcgen.ListStatEntriesParams{
		FromDate: pgtype.Date{Time: from, Valid: true},
		ToDate:   pgtype.Date{Time: to, Valid: true},
	})
	if err != nil {
		return nil, mapError(err)
	}

	out := make([]storage.StatEntry, 0, len(rows))

	for _, r := range rows {
		amount, err := parseMoney(r.Amount)
		if err != nil {
			return nil, err
		}

		share, err := parseMoney(r.SharePercent)
		if err != nil {
			return nil, err
		}

		out = append(out, storage.StatEntry{
			Date:         r.BookingDate.Time,
			Amount:       amount,
			Currency:     r.Currency,
			Creditor:     r.Creditor,
			CategoryID:   fromPgUUID(r.CategoryID),
			SharePercent: share,
		})
	}

	return out, nil
}
