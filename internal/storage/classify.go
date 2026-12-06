// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package storage

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/money"
)

var (
	// ErrInUse means a delete would leave a row that still points at the
	// target, such as a category with transactions.
	ErrInUse = errors.New("still in use")

	// ErrBadReference means a write named a row that does not exist in the
	// tenant, such as an unknown category id.
	ErrBadReference = errors.New("unknown reference")
)

// Names of the fields a user sets by hand, as stored in manual_fields.
const (
	FieldCategory = "category_id"
	FieldProject  = "project_id"
	FieldTaxFlag  = "tax_flag"
)

// Category groups transactions. ParentID is nil for a top level category.
type Category struct {
	ID       uuid.UUID
	Name     string
	ParentID *uuid.UUID
}

// Tag is a free label on a transaction.
type Tag struct {
	ID   uuid.UUID
	Name string
}

// Project groups the transactions of one undertaking. Budget is nil when
// unset. TotalCost is read only and counts booked spending in the project
// currency.
type Project struct {
	ID        uuid.UUID
	Name      string
	Budget    *money.Decimal
	Currency  string
	Archived  bool
	TotalCost money.Decimal
}

// TaxFlag marks a transaction as tax relevant for one year.
type TaxFlag struct {
	TaxYear int    `json:"tax_year"`
	Note    string `json:"note"`
}

// RuleMatch holds the optional conditions of a rule. All set fields must
// match. Its JSON form is the stored form and the API form.
type RuleMatch struct {
	Creditor           string         `json:"creditor,omitempty"`
	Debtor             string         `json:"debtor,omitempty"`
	RemittanceContains string         `json:"remittance_contains,omitempty"`
	MinAmount          *money.Decimal `json:"min_amount,omitempty"`
	MaxAmount          *money.Decimal `json:"max_amount,omitempty"`
}

// IsEmpty reports whether no condition is set.
func (m RuleMatch) IsEmpty() bool {
	return m.Creditor == "" && m.Debtor == "" && m.RemittanceContains == "" &&
		m.MinAmount == nil && m.MaxAmount == nil
}

// Rule sets category, project and tax flag on matching transactions. A
// lower Priority runs first.
type Rule struct {
	ID         uuid.UUID
	Match      RuleMatch
	CategoryID *uuid.UUID
	ProjectID  *uuid.UUID
	TaxFlag    *TaxFlag
	Priority   int
}

// TransactionView is a transaction as the API shows it. The raw payload is
// never part of it.
type TransactionView struct {
	ID           uuid.UUID
	AccountID    uuid.UUID
	Source       string
	ExternalID   string
	Status       string
	Amount       money.Decimal
	Currency     string
	Creditor     string
	Debtor       string
	Remittance   string
	BankCode     string
	BookingDate  *time.Time
	ValueDate    *time.Time
	CategoryID   *uuid.UUID
	ProjectID    *uuid.UUID
	TaxFlag      *TaxFlag
	ManualFields []string
	TagIDs       []uuid.UUID
}

// Patch is one optional field of a patch. A zero Patch leaves the field
// alone. Set with a nil Value clears it.
type Patch[T any] struct {
	Set   bool
	Value *T
}

// ClassificationPatch is the patch of category, project, tax flag and tags.
// Setting a field adds it to manual_fields, clearing it removes it. TagIDs
// nil leaves the tags alone and an empty slice removes them all.
type ClassificationPatch struct {
	Category Patch[uuid.UUID]
	Project  Patch[uuid.UUID]
	TaxFlag  Patch[TaxFlag]
	TagIDs   *[]uuid.UUID
}

// RuleInput is what a rule reads of a transaction and what it may change.
type RuleInput struct {
	ID           uuid.UUID
	Amount       money.Decimal
	Creditor     string
	Debtor       string
	Remittance   string
	CategoryID   *uuid.UUID
	ProjectID    *uuid.UUID
	TaxFlag      *TaxFlag
	ManualFields []string
}

// ClassificationUpdate is the result of a rule run on one transaction.
type ClassificationUpdate struct {
	ID         uuid.UUID
	CategoryID *uuid.UUID
	ProjectID  *uuid.UUID
	TaxFlag    *TaxFlag
}

// StatEntry is one booked transaction with the share of its account, which
// is what the statistics read.
type StatEntry struct {
	Date         time.Time
	Amount       money.Decimal
	Currency     string
	Creditor     string
	CategoryID   *uuid.UUID
	SharePercent money.Decimal
}

// CategoryRepository stores categories. A delete of a used category answers
// ErrInUse. A parent that does not exist answers ErrBadReference.
type CategoryRepository interface {
	List(ctx context.Context) ([]Category, error)
	Get(ctx context.Context, id uuid.UUID) (Category, error)
	Create(ctx context.Context, c Category) (Category, error)
	Update(ctx context.Context, c Category) (Category, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// TagRepository stores tags. A duplicate name answers ErrConflict.
type TagRepository interface {
	List(ctx context.Context) ([]Tag, error)
	Create(ctx context.Context, name string) (Tag, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// ProjectRepository stores projects. A delete unassigns the transactions.
type ProjectRepository interface {
	List(ctx context.Context) ([]Project, error)
	Get(ctx context.Context, id uuid.UUID) (Project, error)
	Create(ctx context.Context, p Project) (Project, error)
	Update(ctx context.Context, p Project) (Project, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// RuleRepository stores rules. List answers them in run order.
type RuleRepository interface {
	List(ctx context.Context) ([]Rule, error)
	Get(ctx context.Context, id uuid.UUID) (Rule, error)
	Create(ctx context.Context, r Rule) (Rule, error)
	Update(ctx context.Context, r Rule) (Rule, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// ClassificationRepository reads and writes the classification of
// transactions. It owns no other transaction field.
type ClassificationRepository interface {
	// Get returns one transaction, or ErrNotFound.
	Get(ctx context.Context, id uuid.UUID) (TransactionView, error)

	// Patch applies p and returns the transaction. An unknown category,
	// project or tag answers ErrBadReference.
	Patch(ctx context.Context, id uuid.UUID, p ClassificationPatch) (TransactionView, error)

	// ListTax returns the transactions flagged for year, by booking date.
	ListTax(ctx context.Context, year int) ([]TransactionView, error)

	// RuleInputs returns every transaction of the tenant for a rule run.
	RuleInputs(ctx context.Context) ([]RuleInput, error)

	// Apply writes the results of a rule run. It touches only category,
	// project and tax flag, never manual_fields.
	Apply(ctx context.Context, updates []ClassificationUpdate) error
}

// StatsRepository reads what the statistics need.
type StatsRepository interface {
	// Entries returns booked transactions with a booking date from from to
	// to, both inclusive.
	Entries(ctx context.Context, from, to time.Time) ([]StatEntry, error)
}

// ClassificationStore is the part of Store that categories, projects, tags,
// rules, the tax flag and the statistics need.
type ClassificationStore interface {
	Categories() CategoryRepository
	Tags() TagRepository
	Projects() ProjectRepository
	Rules() RuleRepository
	Classification() ClassificationRepository
	Stats() StatsRepository
}
