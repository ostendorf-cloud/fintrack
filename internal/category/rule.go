// SPDX-License-Identifier: Elastic-2.0

package category

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/fintrack/internal/db"
	"github.com/ostendorf-cloud/fintrack/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/fintrack/internal/events"
	"github.com/ostendorf-cloud/fintrack/internal/fault"
)

const maxConditionText = 200

var (
	ibanPattern   = regexp.MustCompile(`^[A-Z0-9]{1,34}$`)
	amountPattern = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,4})?$`)
	codePattern   = regexp.MustCompile(`^[0-9]{4}$`)
)

// RuleInput is a rule to store. A nil condition does not apply. The amounts are decimals.
type RuleInput struct {
	CategoryID           uuid.UUID
	Priority             int
	Counterparty         *string
	CounterpartyIBAN     *string
	Purpose              *string
	AmountMin            *string
	AmountMax            *string
	MerchantCategoryCode *string
}

// Match is a transaction the conditions of a rule hit.
type Match struct {
	// Transaction is as it was before the rule was saved.
	Transaction sqlcgen.ListTransactionsRow
	// Changed says that saving gives it another category or source.
	Changed bool
}

// Preview is what saving a rule does.
type Preview struct {
	Matched int
	Changed int
	// Items are the newest 50 transactions the conditions hit.
	Items []Match
}

// check returns the input in the form it is stored in.
func (in RuleInput) check() (RuleInput, error) {
	if in.Priority < 1 || in.Priority > 1000 {
		return in, fault.Invalid
	}
	conditions := 0
	for _, text := range []**string{&in.Counterparty, &in.Purpose} {
		if *text == nil {
			continue
		}
		value := strings.TrimSpace(**text)
		if value == "" || utf8.RuneCountInString(value) > maxConditionText || strings.ContainsRune(value, 0) {
			return in, fault.Invalid
		}
		*text = &value
		conditions++
	}
	if in.CounterpartyIBAN != nil {
		value := strings.ToUpper(strings.ReplaceAll(*in.CounterpartyIBAN, " ", ""))
		if !ibanPattern.MatchString(value) {
			return in, fault.Invalid
		}
		in.CounterpartyIBAN = &value
		conditions++
	}
	var amounts []*big.Rat
	for _, amount := range []*string{in.AmountMin, in.AmountMax} {
		if amount == nil {
			continue
		}
		value, ok := new(big.Rat).SetString(*amount)
		if !amountPattern.MatchString(*amount) || !ok {
			return in, fault.Invalid
		}
		amounts = append(amounts, value)
		conditions++
	}
	if len(amounts) == 2 && amounts[0].Cmp(amounts[1]) > 0 {
		return in, fault.Invalid
	}
	if in.MerchantCategoryCode != nil {
		if !codePattern.MatchString(*in.MerchantCategoryCode) {
			return in, fault.Invalid
		}
		conditions++
	}
	if conditions == 0 {
		return in, fault.Invalid
	}
	return in, nil
}

func findRule(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.ListCategoryRulesRow, error) {
	rows, err := q.ListCategoryRules(ctx, sqlcgen.ListCategoryRulesParams{UserID: userID, ID: &id})
	if err != nil {
		return sqlcgen.ListCategoryRulesRow{}, fmt.Errorf("find the rule: %w", err)
	}
	if len(rows) == 0 {
		return sqlcgen.ListCategoryRulesRow{}, fault.NotFound
	}
	return rows[0], nil
}

func lockRule(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.ListCategoryRulesRow, error) {
	row, err := findRule(ctx, q, userID, id)
	if err != nil {
		return row, err
	}
	if err := lockSpace(ctx, q, row.SpaceID); err != nil {
		return row, err
	}
	return findRule(ctx, q, userID, id)
}

// store writes a new rule, or the one with ruleID, and returns its ID and space. It locks the space
// and does not sort it. The input is checked.
func store(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, ruleID *uuid.UUID, in RuleInput) (id, spaceID uuid.UUID, err error) {
	if ruleID != nil {
		rule, err := lockRule(ctx, q, userID, *ruleID)
		if err != nil {
			return id, spaceID, err
		}
		category, err := find(ctx, q, userID, in.CategoryID)
		if err != nil {
			return id, spaceID, err
		}
		// The space of a rule never changes.
		if category.SpaceID != rule.SpaceID {
			return id, spaceID, fault.Invalid
		}
		if err := q.UpdateCategoryRule(ctx, sqlcgen.UpdateCategoryRuleParams{
			ID: rule.ID, SpaceID: rule.SpaceID, CategoryID: in.CategoryID,
			Priority:     int32(in.Priority), //nolint:gosec // At most 1000.
			Counterparty: in.Counterparty, CounterpartyIban: in.CounterpartyIBAN, Purpose: in.Purpose,
			AmountMin: in.AmountMin, AmountMax: in.AmountMax, MerchantCategoryCode: in.MerchantCategoryCode,
		}); err != nil {
			return id, spaceID, fmt.Errorf("change the rule: %w", err)
		}
		return rule.ID, rule.SpaceID, nil
	}
	category, err := lockCategory(ctx, q, userID, in.CategoryID)
	if err != nil {
		return id, spaceID, err
	}
	n, err := q.CountCategoryRules(ctx, category.SpaceID)
	if err != nil {
		return id, spaceID, fmt.Errorf("count the rules: %w", err)
	}
	if n >= maxRules {
		return id, spaceID, fault.LimitReached
	}
	id = uuid.Must(uuid.NewV7())
	if err := q.InsertCategoryRule(ctx, sqlcgen.InsertCategoryRuleParams{
		ID: id, SpaceID: category.SpaceID, CategoryID: in.CategoryID,
		Priority:     int32(in.Priority), //nolint:gosec // At most 1000.
		Counterparty: in.Counterparty, CounterpartyIban: in.CounterpartyIBAN, Purpose: in.Purpose,
		AmountMin: in.AmountMin, AmountMax: in.AmountMax, MerchantCategoryCode: in.MerchantCategoryCode,
	}); err != nil {
		return id, spaceID, fmt.Errorf("store the rule: %w", err)
	}
	return id, category.SpaceID, nil
}

// Rules returns the rules of the own spaces, or of one of them, in the order they apply.
func (s *Service) Rules(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID) (rows []sqlcgen.ListCategoryRulesRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListCategoryRules(ctx, sqlcgen.ListCategoryRulesParams{UserID: userID, SpaceID: spaceID})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the rules: %w", err)
	}
	return rows, nil
}

// SaveRule adds a rule, or changes the one with ruleID, and sorts its space.
func (s *Service) SaveRule(ctx context.Context, userID uuid.UUID, ruleID *uuid.UUID, in RuleInput) (out sqlcgen.ListCategoryRulesRow, err error) {
	if in, err = in.check(); err != nil {
		return out, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		id, spaceID, err := store(ctx, q, userID, ruleID, in)
		if err != nil {
			return err
		}
		if _, err := sortSpace(ctx, q, spaceID); err != nil {
			return err
		}
		if out, err = findRule(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// DeleteRule removes a rule and sorts its space.
func (s *Service) DeleteRule(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rule, err := lockRule(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.DeleteCategoryRule(ctx, sqlcgen.DeleteCategoryRuleParams{ID: id, SpaceID: rule.SpaceID}); err != nil {
			return fmt.Errorf("delete the rule: %w", err)
		}
		if _, err := sortSpace(ctx, q, rule.SpaceID); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
}

// errPreview rolls the transaction of a preview back.
var errPreview = errors.New("a preview stores nothing")

// Preview does what SaveRule does, reads the result and rolls everything back.
func (s *Service) Preview(ctx context.Context, userID uuid.UUID, ruleID *uuid.UUID, in RuleInput) (out Preview, err error) {
	if in, err = in.check(); err != nil {
		return out, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		id, spaceID, err := store(ctx, q, userID, ruleID, in)
		if err != nil {
			return err
		}
		matches, err := q.ListRuleMatches(ctx, sqlcgen.ListRuleMatchesParams{RuleID: id, SpaceID: spaceID})
		if err != nil {
			return fmt.Errorf("list the matches: %w", err)
		}
		ids := make([]uuid.UUID, 0, len(matches))
		for _, m := range matches {
			ids = append(ids, m.ID)
			out.Matched = int(m.Matched)
		}
		read := func() ([]sqlcgen.ListTransactionsRow, error) {
			rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: userID, Ids: ids, MaxRows: int32(len(ids))}) //nolint:gosec // At most 50.
			if err != nil {
				return nil, fmt.Errorf("read the matches: %w", err)
			}
			return rows, nil
		}
		before, err := read()
		if err != nil {
			return err
		}
		changed, err := sortSpace(ctx, q, spaceID)
		if err != nil {
			return err
		}
		out.Changed = int(changed)
		after, err := read()
		if err != nil {
			return err
		}
		sorted := map[uuid.UUID]sqlcgen.ListTransactionsRow{}
		for _, t := range after {
			sorted[t.ID] = t
		}
		out.Items = make([]Match, 0, len(before))
		for _, t := range before {
			now := sorted[t.ID]
			out.Items = append(out.Items, Match{
				Transaction: t,
				Changed:     t.CategorySource != now.CategorySource || !same(t.CategoryID, now.CategoryID),
			})
		}
		return errPreview
	})
	if errors.Is(err, errPreview) {
		return out, nil
	}
	return Preview{}, err
}

func same(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
