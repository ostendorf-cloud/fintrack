// SPDX-License-Identifier: Elastic-2.0

// Package project groups transactions that belong together, for example a holiday. What a project
// costs is added up by the database on each read.
//
// A change locks the spaces of the person first, in the order of the account package, so that no
// account moves while a project takes its transactions.
package project

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

const (
	// maxProjects is what a space holds, open and closed together.
	maxProjects = 100
	// MaxRows is above what the two spaces of a person can hold.
	MaxRows = 1000
	// maxSums is above the sums of all projects of a person per currency and category.
	maxSums = 200_000
	maxName = 100
	// MaxSelection is how many transactions one request adds or takes out.
	MaxSelection = 100

	personal  = "personal"
	household = "household"
)

// Why a transaction of a selection is skipped.
const (
	NotVisible         = "not_visible"
	NotHousehold       = "not_household"
	AlreadyInProject   = "already_in_project"
	OtherProjectClosed = "other_project_closed"
	NotInProject       = "not_in_project"
)

// reasons are all reasons in the order of a result.
var reasons = []string{NotVisible, NotHousehold, AlreadyInProject, OtherProjectClosed, NotInProject}

var (
	amountPattern   = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,4})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Budget is what a project may cost in one currency.
type Budget struct{ Amount, Currency string }

// Input is what a person enters for a project. The days are text, or nil.
type Input struct {
	Name             string
	StartsOn, EndsOn *string
	Budget           *Budget
}

// Amount is what a project costs in one currency.
type Amount struct{ Currency, Amount string }

// Project is a stored project with what it costs.
type Project struct {
	sqlcgen.ListProjectsRow
	Spent []Amount
}

// Category is the spending of a main category with the one of its subcategories.
type Category struct {
	IDs           []uuid.UUID
	Spent         string
	Subcategories []Category
}

// Currency is what a project costs in one currency, split by category.
type Currency struct {
	Currency, Spent string
	Categories      []Category
}

// Detail is a project with its split.
type Detail struct {
	Project    Project
	Currencies []Currency
}

// Item is a transaction of a project.
type Item struct {
	Transaction sqlcgen.ListTransactionsRow
	// Counted is what it counts, empty when it is no spending in the view of the project.
	Counted string
}

// Skipped are the transactions of a selection that one reason kept out.
type Skipped struct {
	Reason string
	Count  int
}

// Result is what happened to a selection.
type Result struct {
	// Changed were added or taken out, Moved of them came from another project of the space.
	Changed, Moved int
	Skipped        []Skipped
}

// Service reads and changes projects.
type Service struct {
	pool *pgxpool.Pool
}

// New builds a Service.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// checkDay refuses a text that is no day in the years that a period can have.
func checkDay(day *string) error {
	if day == nil {
		return nil
	}
	t, err := time.Parse(time.DateOnly, *day)
	if err != nil || t.Year() < 1900 || t.Year() > 2200 {
		return fault.Invalid
	}
	return nil
}

// check returns the input in the form it is stored in.
func (in Input) check() (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || !utf8.ValidString(in.Name) || utf8.RuneCountInString(in.Name) > maxName || strings.ContainsRune(in.Name, 0) {
		return in, fault.Invalid
	}
	if err := checkDay(in.StartsOn); err != nil {
		return in, err
	}
	if err := checkDay(in.EndsOn); err != nil {
		return in, err
	}
	// Both are YYYY-MM-DD, so the text compares as the days do.
	if in.StartsOn != nil && in.EndsOn != nil && *in.EndsOn < *in.StartsOn {
		return in, fault.Invalid
	}
	if b := in.Budget; b != nil {
		amount, ok := new(big.Rat).SetString(b.Amount)
		if !amountPattern.MatchString(b.Amount) || !ok || amount.Sign() <= 0 || !currencyPattern.MatchString(b.Currency) {
			return in, fault.Invalid
		}
	}
	return in, nil
}

func (in Input) budget() (amount, currency *string) {
	if in.Budget == nil {
		return nil, nil
	}
	return &in.Budget.Amount, &in.Budget.Currency
}

// sums reads what projects cost: of all of the person, of one space or one project.
func sums(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, spaceID, id *uuid.UUID, totalsOnly bool) ([]sqlcgen.ListProjectSumsRow, error) {
	rows, err := q.ListProjectSums(ctx, sqlcgen.ListProjectSumsParams{
		UserID: userID, SpaceID: spaceID, ID: id, TotalsOnly: totalsOnly, MaxRows: maxSums,
	})
	if err != nil {
		return nil, fmt.Errorf("add up the projects: %w", err)
	}
	return rows, nil
}

// join puts the totals into the projects.
func join(projects []sqlcgen.ListProjectsRow, rows []sqlcgen.ListProjectSumsRow) []Project {
	spent := map[uuid.UUID][]Amount{}
	for _, row := range rows {
		if row.IsTotal {
			spent[row.ProjectID] = append(spent[row.ProjectID], Amount{Currency: row.Currency, Amount: row.Spent})
		}
	}
	out := make([]Project, len(projects))
	for i, p := range projects {
		out[i] = Project{ListProjectsRow: p, Spent: spent[p.ID]}
	}
	return out
}

// split puts the sums of one project by currency, and the subcategories below their main category.
// A main category can come after its subcategories, when a refund lowers it.
func split(rows []sqlcgen.ListProjectSumsRow) []Currency {
	var out []Currency
	type main struct{ currency, name string }
	place := map[main]int{}
	currencies := map[string]int{}
	for _, row := range rows {
		if row.IsTotal {
			currencies[row.Currency] = len(out)
			out = append(out, Currency{Currency: row.Currency, Spent: row.Spent})
		}
	}
	for _, row := range rows {
		if row.IsMain {
			c := &out[currencies[row.Currency]]
			place[main{row.Currency, row.Main}] = len(c.Categories)
			c.Categories = append(c.Categories, Category{IDs: row.CategoryIds, Spent: row.Spent})
		}
	}
	for _, row := range rows {
		if i, ok := place[main{row.Currency, row.Main}]; ok && !row.IsMain && !row.IsTotal {
			c := &out[currencies[row.Currency]].Categories[i]
			c.Subcategories = append(c.Subcategories, Category{IDs: row.CategoryIds, Spent: row.Spent})
		}
	}
	return out
}

func list(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, spaceID, id *uuid.UUID) ([]sqlcgen.ListProjectsRow, error) {
	rows, err := q.ListProjects(ctx, sqlcgen.ListProjectsParams{UserID: userID, SpaceID: spaceID, ID: id, MaxRows: MaxRows})
	if err != nil {
		return nil, fmt.Errorf("read the projects: %w", err)
	}
	return rows, nil
}

// find returns one project with its totals.
func find(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (Project, error) {
	rows, err := list(ctx, q, userID, nil, &id)
	if err != nil {
		return Project{}, err
	}
	if len(rows) == 0 {
		return Project{}, fault.NotFound
	}
	totals, err := sums(ctx, q, userID, nil, &id, true)
	if err != nil {
		return Project{}, err
	}
	return join(rows, totals)[0], nil
}

// place is the space of a project and whether it is closed.
func place(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.FindProjectRow, error) {
	row, err := q.FindProject(ctx, sqlcgen.FindProjectParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("find the project: %w", err)
	}
	return row, nil
}

// open is place for a change that a closed project refuses.
func open(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.FindProjectRow, error) {
	row, err := place(ctx, q, userID, id)
	if err == nil && row.ClosedAt != nil {
		return row, fault.ProjectClosed
	}
	return row, err
}

// checkSpace refuses a space that is none of the person.
func checkSpace(ctx context.Context, q *sqlcgen.Queries, userID, spaceID uuid.UUID) error {
	for _, kind := range []string{personal, household} {
		space, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: kind})
		if db.IsNoRows(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("find the space: %w", err)
		}
		if space.ID == spaceID {
			return nil
		}
	}
	return fault.NotFound
}

// write runs a change that locks the spaces of the person first and tells the clients after.
func (s *Service) write(ctx context.Context, userID uuid.UUID, change func(*sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := account.LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		if err := change(q); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
}

// List returns the projects of the own spaces, or of one of them.
func (s *Service) List(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID) (out []Project, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := list(ctx, q, userID, spaceID, nil)
		if err != nil {
			return err
		}
		totals, err := sums(ctx, q, userID, spaceID, nil, true)
		if err != nil {
			return err
		}
		out = join(rows, totals)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Get returns a project with its spending per currency and category.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (out Detail, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := list(ctx, q, userID, nil, &id)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return fault.NotFound
		}
		all, err := sums(ctx, q, userID, nil, &id, false)
		if err != nil {
			return err
		}
		out = Detail{Project: join(rows, all)[0], Currencies: split(all)}
		return nil
	})
	return out, err
}

// Create adds a project to a space.
func (s *Service) Create(ctx context.Context, userID, spaceID uuid.UUID, in Input) (out Project, err error) {
	if in, err = in.check(); err != nil {
		return out, err
	}
	id := uuid.Must(uuid.NewV7())
	amount, currency := in.budget()
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		if err := checkSpace(ctx, q, userID, spaceID); err != nil {
			return err
		}
		n, err := q.CountProjects(ctx, spaceID)
		if err != nil {
			return fmt.Errorf("count the projects: %w", err)
		}
		if n >= maxProjects {
			return fault.LimitReached
		}
		if err := q.InsertProject(ctx, sqlcgen.InsertProjectParams{
			ID: id, SpaceID: spaceID, Name: in.Name, StartsOn: in.StartsOn, EndsOn: in.EndsOn,
			BudgetAmount: amount, BudgetCurrency: currency,
		}); err != nil {
			return fmt.Errorf("store the project: %w", err)
		}
		out, err = find(ctx, q, userID, id)
		return err
	})
	return out, err
}

// Update replaces all values of an open project except its space.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Input) (out Project, err error) {
	if in, err = in.check(); err != nil {
		return out, err
	}
	amount, currency := in.budget()
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := open(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.UpdateProject(ctx, sqlcgen.UpdateProjectParams{
			ID: id, SpaceID: row.SpaceID, Name: in.Name, StartsOn: in.StartsOn, EndsOn: in.EndsOn,
			BudgetAmount: amount, BudgetCurrency: currency,
		}); err != nil {
			return fmt.Errorf("store the project: %w", err)
		}
		out, err = find(ctx, q, userID, id)
		return err
	})
	return out, err
}

func (s *Service) setClosed(ctx context.Context, userID, id uuid.UUID, closed bool) (out Project, err error) {
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := place(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.SetProjectClosed(ctx, sqlcgen.SetProjectClosedParams{ID: id, SpaceID: row.SpaceID, Closed: closed}); err != nil {
			return fmt.Errorf("close or reopen the project: %w", err)
		}
		out, err = find(ctx, q, userID, id)
		return err
	})
	return out, err
}

// Close locks a project. A closed one stays as it is.
func (s *Service) Close(ctx context.Context, userID, id uuid.UUID) (Project, error) {
	return s.setClosed(ctx, userID, id, true)
}

// Reopen unlocks a project. An open one stays as it is.
func (s *Service) Reopen(ctx context.Context, userID, id uuid.UUID) (Project, error) {
	return s.setClosed(ctx, userID, id, false)
}

// Delete removes a project. Its transactions stay.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := place(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.DeleteProject(ctx, sqlcgen.DeleteProjectParams{ID: id, SpaceID: row.SpaceID}); err != nil {
			return fmt.Errorf("delete the project: %w", err)
		}
		return nil
	})
}

// Transactions returns one page of the transactions of a project, newest first, and the cursor of
// the next page or nil.
func (s *Service) Transactions(ctx context.Context, userID, id uuid.UUID, limit *int, cursor *string) (items []Item, next *string, err error) {
	size, err := page.Limit(limit)
	if err != nil {
		return nil, nil, fault.Invalid
	}
	params := sqlcgen.ListProjectTransactionsParams{UserID: userID, ProjectID: id, MaxRows: int32(size + 1)} //nolint:gosec // At most 201.
	if cursor != nil && *cursor != "" {
		date, after, err := page.ParseDated(*cursor)
		if err != nil {
			return nil, nil, fault.Invalid
		}
		params.AfterDate, params.AfterID = &date, &after
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := place(ctx, q, userID, id); err != nil {
			return err
		}
		links, err := q.ListProjectTransactions(ctx, params)
		if err != nil {
			return fmt.Errorf("list the transactions of the project: %w", err)
		}
		if len(links) > size {
			links = links[:size]
			last := links[size-1]
			c := page.Dated(last.BookingDate, last.TransactionID)
			next = &c
		}
		if len(links) == 0 {
			return nil
		}
		ids := make([]uuid.UUID, len(links))
		counted := make(map[uuid.UUID]string, len(links))
		for i, l := range links {
			ids[i], counted[l.TransactionID] = l.TransactionID, l.CountedAmount
		}
		rows, err := transactions(ctx, q, userID, ids)
		if err != nil {
			return err
		}
		// Both lists are ordered by booking date and ID.
		for _, t := range rows {
			items = append(items, Item{Transaction: t, Counted: counted[t.ID]})
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return items, next, nil
}

// transactions reads those of the IDs that the person sees.
func transactions(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, ids []uuid.UUID) ([]sqlcgen.ListTransactionsRow, error) {
	rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: userID, Ids: ids, MaxRows: int32(len(ids))}) //nolint:gosec // At most 200.
	if err != nil {
		return nil, fmt.Errorf("read the transactions: %w", err)
	}
	return rows, nil
}

// selection is what a request on some transactions of a project starts from.
type selection struct {
	// spaces holds the space of each transaction that the person sees.
	spaces map[uuid.UUID]uuid.UUID
	// links holds the project of the space of the project that each transaction is in.
	links map[uuid.UUID]sqlcgen.ListProjectLinksRow
}

func read(ctx context.Context, q *sqlcgen.Queries, userID, spaceID uuid.UUID, ids []uuid.UUID) (selection, error) {
	out := selection{spaces: map[uuid.UUID]uuid.UUID{}, links: map[uuid.UUID]sqlcgen.ListProjectLinksRow{}}
	rows, err := transactions(ctx, q, userID, ids)
	if err != nil {
		return out, err
	}
	for _, t := range rows {
		out.spaces[t.ID] = t.SpaceID
	}
	links, err := q.ListProjectLinks(ctx, sqlcgen.ListProjectLinksParams{SpaceID: spaceID, TransactionIds: ids, MaxRows: int32(len(ids))}) //nolint:gosec // At most 100.
	if err != nil {
		return out, fmt.Errorf("list the links: %w", err)
	}
	for _, l := range links {
		out.links[l.TransactionID] = l
	}
	return out, nil
}

// add puts the transactions into an open project and returns why it skipped the others.
func add(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID, ids []uuid.UUID) (skipped map[uuid.UUID]string, moved int, err error) {
	p, err := open(ctx, q, userID, id)
	if err != nil {
		return nil, 0, err
	}
	sel, err := read(ctx, q, userID, p.SpaceID, ids)
	if err != nil {
		return nil, 0, err
	}
	skipped = map[uuid.UUID]string{}
	params := sqlcgen.PutProjectTransactionsParams{SpaceID: p.SpaceID, ProjectID: id}
	for _, t := range ids {
		space, seen := sel.spaces[t]
		link, linked := sel.links[t]
		switch {
		case !seen:
			skipped[t] = NotVisible
		case p.SpaceKind == household && space != p.SpaceID:
			skipped[t] = NotHousehold
		case linked && link.ProjectID == id:
			skipped[t] = AlreadyInProject
		case linked && link.ClosedAt != nil:
			skipped[t] = OtherProjectClosed
		default:
			if linked {
				moved++
			}
			params.Ids = append(params.Ids, uuid.Must(uuid.NewV7()))
			params.TransactionIds = append(params.TransactionIds, t)
		}
	}
	if len(params.Ids) > 0 {
		if err := q.PutProjectTransactions(ctx, params); err != nil {
			return nil, 0, fmt.Errorf("add to the project: %w", err)
		}
	}
	return skipped, moved, nil
}

// remove takes the transactions out of an open project and returns why it skipped the others.
func remove(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID, ids []uuid.UUID) (skipped map[uuid.UUID]string, err error) {
	p, err := open(ctx, q, userID, id)
	if err != nil {
		return nil, err
	}
	sel, err := read(ctx, q, userID, p.SpaceID, ids)
	if err != nil {
		return nil, err
	}
	skipped = map[uuid.UUID]string{}
	var out []uuid.UUID
	for _, t := range ids {
		space, seen := sel.spaces[t]
		switch {
		case !seen:
			skipped[t] = NotVisible
		// A link of the household whose account left is hidden and stays.
		case sel.links[t].ProjectID != id, p.SpaceKind == household && space != p.SpaceID:
			skipped[t] = NotInProject
		default:
			out = append(out, t)
		}
	}
	if len(out) > 0 {
		params := sqlcgen.RemoveProjectTransactionsParams{SpaceID: p.SpaceID, ProjectID: id, TransactionIds: out}
		if err := q.RemoveProjectTransactions(ctx, params); err != nil {
			return nil, fmt.Errorf("take out of the project: %w", err)
		}
	}
	return skipped, nil
}

// Add puts one transaction into a project and returns it. From another project of the same space it
// moves.
func (s *Service) Add(ctx context.Context, userID, id, transactionID uuid.UUID) (out sqlcgen.ListTransactionsRow, err error) {
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		// What the person does not see answers before the state of the project.
		rows, err := transactions(ctx, q, userID, []uuid.UUID{transactionID})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return fault.NotFound
		}
		p, err := place(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if p.SpaceKind == household && rows[0].SpaceID != p.SpaceID {
			return fault.Invalid
		}
		skipped, _, err := add(ctx, q, userID, id, []uuid.UUID{transactionID})
		if err != nil {
			return err
		}
		if skipped[transactionID] == OtherProjectClosed {
			return fault.ProjectClosed
		}
		if rows, err = transactions(ctx, q, userID, []uuid.UUID{transactionID}); err != nil {
			return err
		}
		out = rows[0]
		return nil
	})
	return out, err
}

// Remove takes one transaction out of a project.
func (s *Service) Remove(ctx context.Context, userID, id, transactionID uuid.UUID) error {
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		p, err := place(ctx, q, userID, id)
		if err != nil {
			return err
		}
		sel, err := read(ctx, q, userID, p.SpaceID, []uuid.UUID{transactionID})
		if err != nil {
			return err
		}
		space, seen := sel.spaces[transactionID]
		if !seen || sel.links[transactionID].ProjectID != id || p.SpaceKind == household && space != p.SpaceID {
			return fault.NotFound
		}
		_, err = remove(ctx, q, userID, id, []uuid.UUID{transactionID})
		return err
	})
}

// check returns the selection without repeats.
func check(ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 || len(ids) > MaxSelection {
		return nil, fault.Invalid
	}
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(out), nil
}

// result counts the skipped transactions per reason.
func result(selected int, skipped map[uuid.UUID]string, moved int) Result {
	out := Result{Changed: selected - len(skipped), Moved: moved}
	counts := map[string]int{}
	for _, reason := range skipped {
		counts[reason]++
	}
	for _, reason := range reasons {
		if counts[reason] > 0 {
			out.Skipped = append(out.Skipped, Skipped{Reason: reason, Count: counts[reason]})
		}
	}
	return out
}

// AddSelection adds several transactions in one step and skips those that cannot be added.
func (s *Service) AddSelection(ctx context.Context, userID, id uuid.UUID, ids []uuid.UUID) (out Result, err error) {
	if ids, err = check(ids); err != nil {
		return out, err
	}
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		skipped, moved, err := add(ctx, q, userID, id, ids)
		if err != nil {
			return err
		}
		out = result(len(ids), skipped, moved)
		return nil
	})
	return out, err
}

// RemoveSelection takes several transactions out in one step and skips those that are not in it.
func (s *Service) RemoveSelection(ctx context.Context, userID, id uuid.UUID, ids []uuid.UUID) (out Result, err error) {
	if ids, err = check(ids); err != nil {
		return out, err
	}
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		skipped, err := remove(ctx, q, userID, id, ids)
		if err != nil {
			return err
		}
		out = result(len(ids), skipped, 0)
		return nil
	})
	return out, err
}
