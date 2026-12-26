// SPDX-License-Identifier: Elastic-2.0

// Package statistics adds up the transactions and balances of a person or a household. The database
// does every sum: the view counted_transactions says what counts.
package statistics

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

// The views.
const (
	Person    = "person"
	Household = "household"
)

const (
	// maxCounterparty is above the longest name a file or a person can store.
	maxCounterparty = 4000
	maxCategories   = 10
	// firstYear is before the oldest booking any bank still reports.
	firstYear = 1900
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// sides are the sides of the view counted_transactions that add up to a figure.
var sides = map[string][]string{
	"income":    {"income"},
	"spending":  {"spending"},
	"remaining": {"income", "spending"},
	"saved":     {"saved"},
}

// Category is the spending of a main category with the one of its subcategories.
type Category struct {
	sqlcgen.ListCategorySumsRow
	Subcategories []sqlcgen.ListCategorySumsRow
}

// Currency holds the figures of one currency.
type Currency struct {
	Currency string
	// Months are the chosen month and up to 12 before it, oldest first.
	Months []sqlcgen.ListMonthlySumsRow
	// AverageMonths is how many full months the averages of the categories cover.
	AverageMonths  int
	Categories     []Category
	Counterparties []sqlcgen.ListCounterpartySumsRow
	// Balances holds only the months with a known balance.
	Balances []sqlcgen.ListBalanceCourseRow
}

// Item is a transaction behind a figure.
type Item struct {
	Transaction sqlcgen.ListTransactionsRow
	// Counted is what it counts in the view.
	Counted string
}

// Filter says which transactions make up a figure. The months are YYYY-MM, both included.
type Filter struct {
	View, Currency, Figure, From, To string
	// CategoryIDs takes the subcategories of a main category with it.
	CategoryIDs []uuid.UUID
	// Unsorted keeps the transactions without a category, and does not go with CategoryIDs.
	Unsorted     bool
	Counterparty *string
	// SpaceID keeps the accounts of one space.
	SpaceID *uuid.UUID
	Limit   *int
	Cursor  *string
}

// Service reads the statistics.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// New builds a Service. now is the clock, time.Now when nil.
func New(pool *pgxpool.Pool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, now: now}
}

// firstDay returns the first day of a month given as YYYY-MM.
func firstDay(month string) (string, error) {
	t, err := time.Parse("2006-01", month)
	if err != nil || t.Year() < firstYear {
		return "", fault.Invalid
	}
	return t.Format(time.DateOnly), nil
}

// checkView refuses an unknown view, and the one of the household for a person without one.
func checkView(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, view string) error {
	switch view {
	case Person:
		return nil
	case Household:
		_, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: Household})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("find the household: %w", err)
		}
		return nil
	default:
		return fault.Invalid
	}
}

// course reads the balances at the end of the month that starts on day and of the 12 before it.
func (s *Service) course(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, view, day string) ([]sqlcgen.ListBalanceCourseRow, error) {
	rows, err := q.ListBalanceCourse(ctx, sqlcgen.ListBalanceCourseParams{
		Month: day, Today: s.now().UTC().Format(time.DateOnly), View: view, UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("add up the balances: %w", err)
	}
	return rows, nil
}

// Get returns the figures of a month, ordered by currency.
func (s *Service) Get(ctx context.Context, userID uuid.UUID, view, month string) ([]Currency, error) {
	day, err := firstDay(month)
	if err != nil {
		return nil, err
	}
	var (
		months         []sqlcgen.ListMonthlySumsRow
		categories     []sqlcgen.ListCategorySumsRow
		counterparties []sqlcgen.ListCounterpartySumsRow
		balances       []sqlcgen.ListBalanceCourseRow
	)
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) (err error) {
		if err := checkView(ctx, q, userID, view); err != nil {
			return err
		}
		if months, err = q.ListMonthlySums(ctx, sqlcgen.ListMonthlySumsParams{Month: day, UserID: userID, View: view}); err != nil {
			return fmt.Errorf("add up the months: %w", err)
		}
		if categories, err = q.ListCategorySums(ctx, sqlcgen.ListCategorySumsParams{Month: day, UserID: userID, View: view}); err != nil {
			return fmt.Errorf("add up the categories: %w", err)
		}
		if counterparties, err = q.ListCounterpartySums(ctx, sqlcgen.ListCounterpartySumsParams{UserID: userID, View: view, Month: day}); err != nil {
			return fmt.Errorf("add up the counterparties: %w", err)
		}
		balances, err = s.course(ctx, q, userID, view, day)
		return err
	})
	if err != nil {
		return nil, err
	}
	return join(months, categories, counterparties, balances), nil
}

// join puts the rows of the four sums together by currency, and the subcategories below their main
// category. A main category can come after its subcategories, when a refund lowers it.
func join(
	months []sqlcgen.ListMonthlySumsRow, categories []sqlcgen.ListCategorySumsRow,
	counterparties []sqlcgen.ListCounterpartySumsRow, balances []sqlcgen.ListBalanceCourseRow,
) []Currency {
	currencies := map[string]*Currency{}
	of := func(currency string) *Currency {
		c := currencies[currency]
		if c == nil {
			c = &Currency{Currency: currency}
			currencies[currency] = c
		}
		return c
	}
	for _, row := range months {
		c := of(row.Currency)
		c.Months, c.AverageMonths = append(c.Months, row), int(row.AverageMonths)
	}
	for _, row := range balances {
		// The rows of single accounts are for the net worth. Without a value there is no point to show.
		if row.AccountID == "" && row.Balance != "" {
			c := of(row.Currency)
			c.Balances = append(c.Balances, row)
		}
	}
	type main struct{ currency, name string }
	place := map[main]int{}
	for _, row := range categories {
		if row.IsMain {
			c := of(row.Currency)
			place[main{row.Currency, row.Main}] = len(c.Categories)
			c.Categories = append(c.Categories, Category{ListCategorySumsRow: row})
		}
	}
	for _, row := range categories {
		if i, ok := place[main{row.Currency, row.Main}]; ok && !row.IsMain {
			c := of(row.Currency)
			c.Categories[i].Subcategories = append(c.Categories[i].Subcategories, row)
		}
	}
	for _, row := range counterparties {
		c := of(row.Currency)
		c.Counterparties = append(c.Counterparties, row)
	}
	out := make([]Currency, 0, len(currencies))
	for _, currency := range slices.Sorted(maps.Keys(currencies)) {
		out = append(out, *currencies[currency])
	}
	return out
}

// params checks a filter and returns the parameters of the query.
func (f Filter) params(userID uuid.UUID) (p sqlcgen.ListCountedTransactionsParams, limit int, err error) {
	if limit, err = page.Limit(f.Limit); err != nil {
		return p, 0, fault.Invalid
	}
	p = sqlcgen.ListCountedTransactionsParams{
		UserID: userID, View: f.View, Currency: f.Currency, Sides: sides[f.Figure], Unsorted: f.Unsorted, SpaceID: f.SpaceID,
		MaxRows: int32(limit + 1), //nolint:gosec // At most 201.
	}
	if p.FromMonth, err = firstDay(f.From); err != nil {
		return p, 0, err
	}
	if p.ToMonth, err = firstDay(f.To); err != nil {
		return p, 0, err
	}
	switch {
	case p.FromMonth > p.ToMonth, !currencyPattern.MatchString(f.Currency), p.Sides == nil,
		len(f.CategoryIDs) > maxCategories, len(f.CategoryIDs) > 0 && f.Unsorted:
		return p, 0, fault.Invalid
	}
	if len(f.CategoryIDs) > 0 {
		p.CategoryIds = f.CategoryIDs
	}
	if name := f.Counterparty; name != nil && *name != "" {
		if len(*name) > maxCounterparty || strings.ContainsRune(*name, 0) {
			return p, 0, fault.Invalid
		}
		p.Counterparty = name
	}
	if f.Cursor != nil && *f.Cursor != "" {
		date, id, err := page.ParseDated(*f.Cursor)
		if err != nil {
			return p, 0, fault.Invalid
		}
		p.AfterDate, p.AfterID = &date, &id
	}
	return p, limit, nil
}

// Transactions returns one page of the transactions behind a figure, newest first, and the cursor of
// the next page or nil.
func (s *Service) Transactions(ctx context.Context, userID uuid.UUID, f Filter) (items []Item, next *string, err error) {
	params, limit, err := f.params(userID)
	if err != nil {
		return nil, nil, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := checkView(ctx, q, userID, f.View); err != nil {
			return err
		}
		counted, err := q.ListCountedTransactions(ctx, params)
		if err != nil {
			return fmt.Errorf("list the counted transactions: %w", err)
		}
		if len(counted) > limit {
			counted = counted[:limit]
			last := counted[limit-1]
			c := page.Dated(last.BookingDate, last.TransactionID)
			next = &c
		}
		if len(counted) == 0 {
			return nil
		}
		ids := make([]uuid.UUID, len(counted))
		amounts := make(map[uuid.UUID]string, len(counted))
		for i, row := range counted {
			ids[i], amounts[row.TransactionID] = row.TransactionID, row.CountedAmount
		}
		rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: userID, Ids: ids, MaxRows: int32(len(ids))}) //nolint:gosec // At most 200.
		if err != nil {
			return fmt.Errorf("read the transactions: %w", err)
		}
		// Both lists are ordered by booking date and ID.
		for _, t := range rows {
			items = append(items, Item{Transaction: t, Counted: amounts[t.ID]})
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return items, next, nil
}
