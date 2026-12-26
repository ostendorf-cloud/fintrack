// SPDX-License-Identifier: Elastic-2.0

package question

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/ai"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/importer"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

// The tools.
const (
	categorySums       = "category_sums"
	comparePeriods     = "compare_periods"
	contractsTool      = "contracts"
	searchTransactions = "search_transactions"
)

const (
	// maxText is how much of a text the model gets.
	maxText = 200
	// The most rows of a result, and the most categories and ids of an argument.
	maxCategoryRows = 40
	maxContractRows = 40
	maxFound        = 20
	maxLabels       = 5
	maxIDs          = 10
	maxSearch       = 200
	// firstYear is before the oldest booking any bank still reports.
	firstYear = 1900
)

// Query is a query that ran for a question, with its result as the page shows it: the texts are the
// original ones.
type Query struct {
	Tool        string      `json:"tool"`
	View        string      `json:"view"`
	From        string      `json:"from"`
	To          string      `json:"to"`
	CompareFrom string      `json:"compare_from"`
	CompareTo   string      `json:"compare_to"`
	CategoryIDs []uuid.UUID `json:"category_ids"`
	Text        string      `json:"text"`
	// SpaceID is set when the query was limited to the personal space.
	SpaceID        *uuid.UUID    `json:"space_id"`
	Truncated      bool          `json:"truncated"`
	Totals         []Total       `json:"totals"`
	Categories     []CategorySum `json:"categories"`
	Contracts      []Contract    `json:"contracts"`
	ContractTotals []ContractSum `json:"contract_totals"`
	Transactions   []Found       `json:"transactions"`
	SearchTotals   []SearchTotal `json:"search_totals"`
}

// Figure is a sum, with the compared period when there is one.
type Figure struct {
	Amount        string  `json:"amount"`
	Compared      *string `json:"compared"`
	Difference    *string `json:"difference"`
	ChangePercent *string `json:"change_percent"`
}

// Total is the figures of one currency.
type Total struct {
	Currency  string `json:"currency"`
	Income    Figure `json:"income"`
	Spending  Figure `json:"spending"`
	Remaining Figure `json:"remaining"`
	Saved     Figure `json:"saved"`
}

// CategorySum is the sum of one category.
type CategorySum struct {
	Currency    string      `json:"currency"`
	Side        string      `json:"side"`
	IsMain      bool        `json:"is_main"`
	CategoryIDs []uuid.UUID `json:"category_ids"`
	Figure
}

// Contract is a contract in a result.
type Contract struct {
	Name     string `json:"name"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
	Interval string `json:"interval"`
	NextDue  string `json:"next_due"`
}

// ContractSum is what the contracts of one currency cost.
type ContractSum struct {
	Currency       string `json:"currency"`
	FixedPerMonth  string `json:"fixed_per_month"`
	FixedPerYear   string `json:"fixed_per_year"`
	SavingPerMonth string `json:"saving_per_month"`
	SavingPerYear  string `json:"saving_per_year"`
	Expected       string `json:"expected"`
}

// Found is a transaction of a search.
type Found struct {
	ID               uuid.UUID `json:"id"`
	BookingDate      string    `json:"booking_date"`
	CounterpartyName string    `json:"counterparty_name"`
	Purpose          string    `json:"purpose"`
	Amount           string    `json:"amount"`
	Currency         string    `json:"currency"`
}

// SearchTotal is what all payments that match a search add up to in one currency.
type SearchTotal struct {
	Currency string `json:"currency"`
	Count    int    `json:"count"`
	Spent    string `json:"spent"`
	Received string `json:"received"`
	Saved    string `json:"saved"`
}

func emptyQuery(tool string) Query {
	return Query{
		Tool: tool, CategoryIDs: []uuid.UUID{}, Totals: []Total{}, Categories: []CategorySum{}, Contracts: []Contract{},
		ContractTotals: []ContractSum{}, Transactions: []Found{}, SearchTotals: []SearchTotal{},
	}
}

// categories are what the model may name.
type categories struct {
	labels  []string
	byLabel map[string][]uuid.UUID
	labelOf map[uuid.UUID]string
}

// readCategories returns the categories of the spaces by their labels. A label can stand for one
// category in each space. Transfers and contributions add up to nothing.
func readCategories(ctx context.Context, q *sqlcgen.Queries, spaces []uuid.UUID, redactor *ai.Redactor) (categories, error) {
	out := categories{labels: []string{}, byLabel: map[string][]uuid.UUID{}, labelOf: map[uuid.UUID]string{}}
	for _, space := range spaces {
		rows, err := q.ListCategoriesOfSpace(ctx, space)
		if err != nil {
			return out, fmt.Errorf("list the categories: %w", err)
		}
		slices.SortFunc(rows, func(a, b sqlcgen.ListCategoriesOfSpaceRow) int {
			return cmp.Or(cmp.Compare(a.Position, b.Position), bytes.Compare(a.ID[:], b.ID[:]))
		})
		byID := map[uuid.UUID]sqlcgen.ListCategoriesOfSpaceRow{}
		for _, c := range rows {
			byID[c.ID] = c
		}
		for _, c := range rows {
			if c.Kind == "transfer" || c.Kind == "contribution" {
				continue
			}
			label := category.Label(c.Name, c.Key)
			if c.ParentID != nil {
				parent := byID[*c.ParentID]
				label = category.Label(parent.Name, parent.Key) + " / " + label
			}
			runes := []rune(redactor.Clean(label))
			label = string(runes[:min(len(runes), maxText)])
			if _, ok := out.byLabel[label]; !ok {
				out.labels = append(out.labels, label)
			}
			out.byLabel[label] = append(out.byLabel[label], c.ID)
			out.labelOf[c.ID] = label
		}
	}
	return out, nil
}

func schema(required []string, properties map[string]any) json.RawMessage {
	out, err := json.Marshal(map[string]any{
		"type": "object", "properties": properties, "required": required, "additionalProperties": false,
	})
	if err != nil {
		panic(err) // Only maps, slices and strings.
	}
	return out
}

// toolList is what the model may call.
func toolList(household bool) []ai.Tool {
	views := []string{statistics.Person}
	if household {
		views = append(views, statistics.Household)
	}
	view := map[string]any{"type": "string", "enum": views}
	month := map[string]any{"type": "string", "description": "A month as YYYY-MM."}
	day := map[string]any{"type": "string", "description": "A day as YYYY-MM-DD."}
	labels := map[string]any{
		"type": "array", "items": map[string]any{"type": "string"}, "maxItems": maxLabels,
		"description": "Only these categories of the list, copied exactly.",
	}
	return []ai.Tool{
		{
			Name: categorySums, Description: "Income, spending and savings of whole months, in total and per category.",
			Parameters: schema([]string{"view", "from", "to"}, map[string]any{"view": view, "from": month, "to": month, "categories": labels}),
		},
		{
			Name: comparePeriods, Description: "The same sums for a period and for one to compare with, with the difference and the change.",
			Parameters: schema([]string{"view", "from", "to", "compare_from", "compare_to"}, map[string]any{
				"view": view, "from": month, "to": month, "compare_from": month, "compare_to": month, "categories": labels,
			}),
		},
		{
			Name: contractsTool, Description: "The running contracts and recurring payments with what they cost per month and year.",
			Parameters: schema([]string{"view"}, map[string]any{"view": view}),
		},
		{
			Name: searchTransactions, Description: "Booked transactions whose counterparty or purpose holds a text, newest first, " +
				"with the number and sum of all matching payments, for example of one shop.",
			Parameters: schema([]string{"text"}, map[string]any{
				"text": map[string]any{"type": "string", "description": "1 to 200 characters."}, "from": day, "to": day,
			}),
		},
	}
}

// errCall is a call that runs nothing.
var errCall = errors.New("the call is not valid")

// decode reads the arguments strictly: an unknown field refuses the call.
func decode(text string, into any) error {
	d := json.NewDecoder(bytes.NewReader([]byte(text)))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return errCall
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errCall
	}
	return nil
}

// call runs one tool call and returns its result towards the model. A call that is not valid runs
// nothing and is not shown.
func (r *run) call(ctx context.Context, c ai.ToolCall) (string, error) {
	var on switches
	err := db.InUserTx(ctx, r.s.o.Pool, r.userID, func(q *sqlcgen.Queries) (err error) {
		if err := r.stillRuns(ctx, q); err != nil {
			return err
		}
		on, err = readSwitches(ctx, q, r.userID)
		return err
	})
	if err != nil {
		return "", err
	}
	// Leaving a household ends a run that read its data, also when the person is in another one by now.
	// Otherwise a later query would mark the conversation with that one and keep the rows of the first.
	if r.household != nil && (on.householdID == nil || *on.householdID != *r.household) {
		r.household, r.queries = nil, []Query{}
		return "", refusal(Interrupted)
	}
	if !on.personal {
		return "", refusal(SwitchedOff)
	}
	var (
		query     Query
		result    any
		household bool
	)
	switch c.Name {
	case categorySums, comparePeriods:
		query, result, household, err = r.sums(ctx, on, c)
	case contractsTool:
		query, result, household, err = r.contracts(ctx, on, c)
	case searchTransactions:
		query, result, household, err = r.search(ctx, on, c)
	default:
		err = errCall
	}
	if errors.Is(err, errCall) || errors.Is(err, fault.Invalid) || errors.Is(err, fault.NotFound) {
		return invalidCall, nil
	}
	if err != nil {
		return "", err
	}
	if household && on.householdID != nil {
		r.household = on.householdID
	}
	r.queries = append(r.queries, query)
	encoded, err := ai.Encode(result)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// others says that rows come from a space besides the personal one.
func others(on switches, spaces []uuid.UUID) bool {
	return slices.ContainsFunc(spaces, func(id uuid.UUID) bool { return id != on.spaceID })
}

// limitTo keeps a query to the personal space while the household is off.
func limitTo(on switches) *uuid.UUID {
	if on.household {
		return nil
	}
	id := on.spaceID
	return &id
}

func checkView(on switches, view string) error {
	if view == statistics.Person || view == statistics.Household && on.household {
		return nil
	}
	return errCall
}

type sumArguments struct {
	View       string   `json:"view"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	Categories []string `json:"categories"`
}

type compareArguments struct {
	sumArguments
	CompareFrom string `json:"compare_from"`
	CompareTo   string `json:"compare_to"`
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// figure reads the columns of a sum. Without a compared period only the amount counts.
func figure(compared bool, amount, before, difference, percent string) Figure {
	out := Figure{Amount: importer.Normalize(amount)}
	if compared {
		before, difference = importer.Normalize(before), importer.Normalize(difference)
		out.Compared, out.Difference, out.ChangePercent = &before, &difference, optional(percent)
	}
	return out
}

// namedFigure is a Figure towards the model.
type namedFigure struct {
	Amount        *named `json:"amount"`
	Compared      *named `json:"compared,omitempty"`
	Difference    *named `json:"difference,omitempty"`
	ChangePercent *named `json:"change_percent,omitempty"`
}

func (v values) figure(currency string, f Figure) namedFigure {
	amount := func(s *string) *named {
		if s == nil {
			return nil
		}
		return v.add(Part{Kind: amountPart, Value: *s, Currency: currency})
	}
	out := namedFigure{Amount: amount(&f.Amount), Compared: amount(f.Compared), Difference: amount(f.Difference)}
	if f.ChangePercent != nil {
		out.ChangePercent = v.add(Part{Kind: percentPart, Value: *f.ChangePercent})
	}
	return out
}

func (v values) month(value string) *named { return v.add(Part{Kind: monthPart, Value: value}) }

func (v values) date(value string) *named { return v.add(Part{Kind: datePart, Value: value}) }

type periodResult struct {
	From *named `json:"from"`
	To   *named `json:"to"`
}

type totalResult struct {
	Currency  string      `json:"currency"`
	Income    namedFigure `json:"income"`
	Spending  namedFigure `json:"spending"`
	Remaining namedFigure `json:"remaining"`
	Saved     namedFigure `json:"saved"`
}

type categoryResult struct {
	// Category is missing for the transactions without one.
	Category *named `json:"category,omitempty"`
	Currency string `json:"currency"`
	Side     string `json:"side"`
	Level    string `json:"level"`
	namedFigure
}

type sumsResult struct {
	Period     periodResult     `json:"period"`
	Compared   *periodResult    `json:"compared_period,omitempty"`
	Totals     []totalResult    `json:"totals"`
	Categories []categoryResult `json:"categories"`
	More       bool             `json:"more_categories"`
}

func (r *run) sums(ctx context.Context, on switches, c ai.ToolCall) (query Query, result any, household bool, err error) {
	var in compareArguments
	compared := c.Name == comparePeriods
	if compared {
		err = decode(c.Arguments, &in)
		if err == nil && (in.CompareFrom == "" || in.CompareTo == "") {
			err = errCall
		}
	} else {
		err = decode(c.Arguments, &in.sumArguments)
	}
	if err != nil {
		return query, nil, false, err
	}
	if err := checkView(on, in.View); err != nil {
		return query, nil, false, err
	}
	var ids []uuid.UUID
	if len(in.Categories) > maxLabels {
		return query, nil, false, errCall
	}
	for _, label := range in.Categories {
		found, ok := r.categories.byLabel[label]
		if !ok {
			return query, nil, false, errCall
		}
		for _, id := range found {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) > maxIDs {
		return query, nil, false, errCall
	}
	filter := statistics.SumsFilter{
		View: in.View, From: in.From, To: in.To, CompareFrom: in.CompareFrom, CompareTo: in.CompareTo, CategoryIDs: ids,
	}
	if in.View == statistics.Person {
		filter.SpaceID = limitTo(on)
	}
	sums, err := r.s.o.Statistics.Sums(ctx, r.userID, filter)
	if err != nil {
		return query, nil, false, err
	}

	query = emptyQuery(c.Name)
	query.View, query.From, query.To = in.View, in.From, in.To
	query.CompareFrom, query.CompareTo, query.SpaceID = in.CompareFrom, in.CompareTo, filter.SpaceID
	query.CategoryIDs = append(query.CategoryIDs, ids...)
	household = in.View == statistics.Household

	out := sumsResult{
		Period: periodResult{From: r.values.month(in.From), To: r.values.month(in.To)}, Totals: []totalResult{},
		Categories: []categoryResult{},
	}
	if compared {
		out.Compared = &periodResult{From: r.values.month(in.CompareFrom), To: r.values.month(in.CompareTo)}
	}
	// The rows of a currency come in the order of the four figures.
	for _, row := range sums.Totals {
		household = household || others(on, row.SpaceIds)
		if len(query.Totals) == 0 || query.Totals[len(query.Totals)-1].Currency != row.Currency {
			query.Totals = append(query.Totals, Total{Currency: row.Currency})
		}
		total := &query.Totals[len(query.Totals)-1]
		f := figure(compared, row.Amount, row.Compared, row.Difference, row.ChangePercent)
		switch row.Figure {
		case "income":
			total.Income = f
		case "spending":
			total.Spending = f
		case "remaining":
			total.Remaining = f
		case "saved":
			total.Saved = f
		}
	}
	for _, t := range query.Totals {
		out.Totals = append(out.Totals, totalResult{
			Currency: t.Currency, Income: r.values.figure(t.Currency, t.Income), Spending: r.values.figure(t.Currency, t.Spending),
			Remaining: r.values.figure(t.Currency, t.Remaining), Saved: r.values.figure(t.Currency, t.Saved),
		})
	}

	// Spending first, so that a cut takes the other sides.
	order := map[string]int{"spending": 0, "income": 1, "saved": 2}
	rows := sums.Categories
	slices.SortStableFunc(rows, func(a, b sqlcgen.ListPeriodCategorySumsRow) int { return cmp.Compare(order[a.Side], order[b.Side]) })
	for _, row := range rows {
		// A main category that was not asked for would show only a part of it.
		if len(ids) > 0 && row.IsMain && !slices.ContainsFunc(row.CategoryIds, func(id uuid.UUID) bool { return slices.Contains(ids, id) }) {
			continue
		}
		if len(query.Categories) == maxCategoryRows {
			query.Truncated, out.More = true, true
			break
		}
		sum := CategorySum{
			Currency: row.Currency, Side: row.Side, IsMain: row.IsMain, CategoryIDs: append([]uuid.UUID{}, row.CategoryIds...),
			Figure: figure(compared, row.Amount, row.Compared, row.Difference, row.ChangePercent),
		}
		query.Categories = append(query.Categories, sum)
		level := "subcategory"
		if row.IsMain {
			level = "main category"
		}
		item := categoryResult{Currency: row.Currency, Side: row.Side, Level: level, namedFigure: r.values.figure(row.Currency, sum.Figure)}
		for _, id := range sum.CategoryIDs {
			if label, ok := r.categories.labelOf[id]; ok {
				item.Category = r.values.add(Part{Kind: categoryPart, Value: label, CategoryIDs: sum.CategoryIDs})
				break
			}
		}
		out.Categories = append(out.Categories, item)
	}
	return query, out, household, nil
}

type contractArguments struct {
	View string `json:"view"`
}

type contractResult struct {
	Name     string `json:"name"`
	Amount   *named `json:"amount"`
	Interval string `json:"interval"`
	NextDue  *named `json:"next_due"`
}

type contractTotalResult struct {
	Currency       string `json:"currency"`
	FixedPerMonth  *named `json:"fixed_per_month"`
	FixedPerYear   *named `json:"fixed_per_year"`
	SavingPerMonth *named `json:"saving_per_month"`
	SavingPerYear  *named `json:"saving_per_year"`
	Expected       *named `json:"expected_until_end_of_month"`
}

type contractsResult struct {
	Totals    []contractTotalResult `json:"totals"`
	Contracts []contractResult      `json:"contracts"`
	More      bool                  `json:"more_contracts"`
}

func (r *run) contracts(ctx context.Context, on switches, c ai.ToolCall) (query Query, result any, household bool, err error) {
	var in contractArguments
	if err := decode(c.Arguments, &in); err != nil {
		return query, nil, false, err
	}
	if err := checkView(on, in.View); err != nil {
		return query, nil, false, err
	}
	states, summary, err := r.s.o.Contracts.Overview(ctx, r.userID, contract.Scope(in.View), on.household)
	if err != nil {
		return query, nil, false, err
	}
	query = emptyQuery(c.Name)
	query.View = in.View
	if in.View == statistics.Person {
		query.SpaceID = limitTo(on)
	}
	household = in.View == statistics.Household

	out := contractsResult{Totals: []contractTotalResult{}, Contracts: []contractResult{}}
	for _, t := range summary.Totals {
		sum := ContractSum{
			Currency: t.Currency, FixedPerMonth: importer.Normalize(t.FixedPerMonth), FixedPerYear: importer.Normalize(t.FixedPerYear),
			SavingPerMonth: importer.Normalize(t.SavingPerMonth), SavingPerYear: importer.Normalize(t.SavingPerYear),
			Expected: importer.Normalize(t.Expected),
		}
		query.ContractTotals = append(query.ContractTotals, sum)
		amount := func(value string) *named {
			return r.values.add(Part{Kind: amountPart, Value: value, Currency: t.Currency})
		}
		out.Totals = append(out.Totals, contractTotalResult{
			Currency: t.Currency, FixedPerMonth: amount(sum.FixedPerMonth), FixedPerYear: amount(sum.FixedPerYear),
			SavingPerMonth: amount(sum.SavingPerMonth), SavingPerYear: amount(sum.SavingPerYear), Expected: amount(sum.Expected),
		})
	}
	slices.SortStableFunc(states, func(a, b contract.State) int {
		return cmp.Or(a.NextDue().Compare(b.NextDue()), cmp.Compare(a.Name, b.Name))
	})
	for _, s := range states {
		household = household || s.Household
		if len(query.Contracts) == maxContractRows {
			query.Truncated, out.More = true, true
			continue
		}
		amount := s.Amount
		if in.View == statistics.Person {
			amount = s.MyAmount()
		}
		item := Contract{
			Name: s.Name, Amount: importer.Normalize(amount), Currency: s.Currency, Interval: string(s.Interval),
			NextDue: s.NextDue().Format(time.DateOnly),
		}
		query.Contracts = append(query.Contracts, item)
		out.Contracts = append(out.Contracts, contractResult{
			Name: r.clean(item.Name), Amount: r.values.add(Part{Kind: amountPart, Value: item.Amount, Currency: item.Currency}),
			Interval: item.Interval, NextDue: r.values.date(item.NextDue),
		})
	}
	return query, out, household, nil
}

type searchArguments struct {
	Text string `json:"text"`
	From string `json:"from"`
	To   string `json:"to"`
}

type foundResult struct {
	Date         *named `json:"date"`
	Counterparty string `json:"counterparty"`
	Purpose      string `json:"purpose"`
	Amount       *named `json:"amount"`
}

type searchTotalResult struct {
	Currency string `json:"currency"`
	Count    *named `json:"number_of_payments"`
	Spent    *named `json:"spent"`
	Received *named `json:"received_as_income"`
	Saved    *named `json:"saved"`
}

type searchResult struct {
	From         *named              `json:"from,omitempty"`
	To           *named              `json:"to,omitempty"`
	AllPayments  []searchTotalResult `json:"all_matching_payments"`
	Transactions []foundResult       `json:"newest_transactions"`
	More         bool                `json:"more_transactions"`
}

func checkDay(day string) (*string, error) {
	if day == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, day)
	if err != nil || t.Year() < firstYear {
		return nil, errCall
	}
	return &day, nil
}

func (r *run) search(ctx context.Context, on switches, c ai.ToolCall) (query Query, result any, household bool, err error) {
	var in searchArguments
	if err := decode(c.Arguments, &in); err != nil {
		return query, nil, false, err
	}
	if in.Text == "" || utf8.RuneCountInString(in.Text) > maxSearch {
		return query, nil, false, errCall
	}
	from, err := checkDay(in.From)
	if err != nil {
		return query, nil, false, err
	}
	to, err := checkDay(in.To)
	if err != nil {
		return query, nil, false, err
	}
	if from != nil && to != nil && *from > *to {
		return query, nil, false, errCall
	}
	pattern, err := account.SearchPattern(&in.Text)
	if err != nil {
		return query, nil, false, err
	}
	spaceID := limitTo(on)
	var rows []sqlcgen.ListTransactionsRow
	var totals []sqlcgen.SumFoundTransactionsRow
	err = db.InUserTx(ctx, r.s.o.Pool, r.userID, func(q *sqlcgen.Queries) (err error) {
		rows, err = q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{
			UserID: r.userID, SpaceID: spaceID, FromDate: from, ToDate: to, Search: pattern, MaxRows: maxFound + 1,
		})
		if err != nil {
			return fmt.Errorf("search the transactions: %w", err)
		}
		totals, err = q.SumFoundTransactions(ctx, sqlcgen.SumFoundTransactionsParams{
			UserID: r.userID, SpaceID: spaceID, FromDate: from, ToDate: to, Search: *pattern,
		})
		if err != nil {
			return fmt.Errorf("add up the found transactions: %w", err)
		}
		return nil
	})
	if err != nil {
		return query, nil, false, err
	}

	query = emptyQuery(c.Name)
	query.From, query.To, query.Text, query.SpaceID = in.From, in.To, in.Text, spaceID
	out := searchResult{
		From: r.values.date(in.From), To: r.values.date(in.To), AllPayments: []searchTotalResult{}, Transactions: []foundResult{},
	}
	for _, t := range totals {
		household = household || others(on, t.SpaceIds)
		sum := SearchTotal{
			Currency: t.Currency, Count: int(t.Payments), Spent: importer.Normalize(t.Spent),
			Received: importer.Normalize(t.Received), Saved: importer.Normalize(t.Saved),
		}
		query.SearchTotals = append(query.SearchTotals, sum)
		amount := func(value string) *named {
			return r.values.add(Part{Kind: amountPart, Value: value, Currency: t.Currency})
		}
		out.AllPayments = append(out.AllPayments, searchTotalResult{
			Currency: t.Currency, Count: r.values.add(Part{Kind: countPart, Value: strconv.Itoa(sum.Count)}),
			Spent: amount(sum.Spent), Received: amount(sum.Received), Saved: amount(sum.Saved),
		})
	}
	if len(rows) > maxFound {
		rows, query.Truncated, out.More = rows[:maxFound], true, true
	}
	for _, t := range rows {
		household = household || t.SpaceID != on.spaceID
		found := Found{
			ID: t.ID, BookingDate: t.BookingDate, CounterpartyName: t.CounterpartyName, Purpose: t.Purpose,
			Amount: importer.Normalize(t.Amount), Currency: t.Currency,
		}
		query.Transactions = append(query.Transactions, found)
		out.Transactions = append(out.Transactions, foundResult{
			Date: r.values.date(found.BookingDate), Counterparty: r.clean(found.CounterpartyName), Purpose: r.clean(found.Purpose),
			Amount: r.values.add(Part{Kind: amountPart, Value: found.Amount, Currency: found.Currency}),
		})
	}
	return query, out, household, nil
}
