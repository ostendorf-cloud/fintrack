// SPDX-License-Identifier: Elastic-2.0

package category

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// Move moves an account to another space with its transactions. A value set by hand gets the
// category of the target that stands for the old one, which is created when it is missing. A
// recognized transfer stays one. The other automatic values are removed: call SortPerson after it.
//
// q must be a transaction of a member of both spaces that holds the lock of the household.
func Move(ctx context.Context, q *sqlcgen.Queries, accountID, from, to uuid.UUID) error {
	// The household is locked already, so locking both only adds the personal space.
	for _, space := range []uuid.UUID{from, to} {
		if err := lockSpace(ctx, q, space); err != nil {
			return err
		}
	}
	m, err := newMapping(ctx, q, from, to)
	if err != nil {
		return err
	}
	used, err := q.ListManualCategoriesOfAccount(ctx, accountID)
	if err != nil {
		return fmt.Errorf("list the categories set by hand: %w", err)
	}
	fromIDs, toIDs := []uuid.UUID{}, []uuid.UUID{}
	for _, id := range used {
		target, err := m.category(ctx, id)
		if err != nil {
			return err
		}
		fromIDs, toIDs = append(fromIDs, id), append(toIDs, target)
	}
	transfers, ok := m.byKey(keyTransfers)
	if !ok {
		return fmt.Errorf("a space has no category for transfers")
	}
	// A suggestion names a category of the source space. The target space asks again.
	if err := q.ClearSuggestionsOfAccount(ctx, accountID); err != nil {
		return fmt.Errorf("clear the suggestions of the account: %w", err)
	}
	if err := q.MoveAccount(ctx, sqlcgen.MoveAccountParams{ID: accountID, SpaceID: to}); err != nil {
		return fmt.Errorf("move the account: %w", err)
	}
	// The key from a transaction to its category is checked at the commit, so this order works.
	if err := q.MoveCategories(ctx, sqlcgen.MoveCategoriesParams{AccountID: accountID, FromIds: fromIDs, ToIds: toIDs, TransfersID: transfers.ID}); err != nil {
		return fmt.Errorf("move the categories: %w", err)
	}
	return nil
}

// mapping finds the category of the target space that stands for one of the source space.
type mapping struct {
	q              *sqlcgen.Queries
	to             uuid.UUID
	source, target []sqlcgen.ListCategoriesOfSpaceRow
}

func newMapping(ctx context.Context, q *sqlcgen.Queries, from, to uuid.UUID) (*mapping, error) {
	m := &mapping{q: q, to: to}
	var err error
	if m.source, err = q.ListCategoriesOfSpace(ctx, from); err != nil {
		return nil, fmt.Errorf("list the categories: %w", err)
	}
	if m.target, err = q.ListCategoriesOfSpace(ctx, to); err != nil {
		return nil, fmt.Errorf("list the categories of the target: %w", err)
	}
	return m, nil
}

func (m *mapping) byKey(key string) (sqlcgen.ListCategoriesOfSpaceRow, bool) {
	for _, c := range m.target {
		if c.Key != nil && *c.Key == key {
			return c, true
		}
	}
	return sqlcgen.ListCategoriesOfSpaceRow{}, false
}

// category returns the same key, else the oldest category of the same kind, parent and name without
// regard to case, else a new copy, with its parent first when that is missing too.
func (m *mapping) category(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	var c sqlcgen.ListCategoriesOfSpaceRow
	for _, s := range m.source {
		if s.ID == id {
			c = s
		}
	}
	if c.ID == uuid.Nil {
		return uuid.Nil, fmt.Errorf("a category of the source space is missing")
	}
	if c.Key != nil {
		if found, ok := m.byKey(*c.Key); ok {
			return found.ID, nil
		}
		// A personal space has no contributions: there they are transfers.
		if *c.Key == keyContributions {
			if found, ok := m.byKey(keyTransfers); ok {
				return found.ID, nil
			}
		}
	}
	var parent *uuid.UUID
	if c.ParentID != nil {
		found, err := m.category(ctx, *c.ParentID)
		if err != nil {
			return uuid.Nil, err
		}
		parent = &found
	}
	if c.Name != nil {
		// The target is listed oldest first.
		for _, t := range m.target {
			if t.Name != nil && t.Kind == c.Kind && same(t.ParentID, parent) && strings.EqualFold(*t.Name, *c.Name) {
				return t.ID, nil
			}
		}
	}
	// The limit of a space does not apply: a value set by hand is never lost.
	copied := sqlcgen.ListCategoriesOfSpaceRow{
		ID: uuid.Must(uuid.NewV7()), SpaceID: m.to, ParentID: parent, Key: c.Key, Name: c.Name, Kind: c.Kind, Position: c.Position,
	}
	if err := m.q.InsertCategory(ctx, sqlcgen.InsertCategoryParams(copied)); err != nil {
		return uuid.Nil, fmt.Errorf("copy a category: %w", err)
	}
	m.target = append(m.target, copied)
	return copied.ID, nil
}
