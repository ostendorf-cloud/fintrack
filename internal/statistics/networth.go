// SPDX-License-Identifier: Elastic-2.0

package statistics

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// NetWorthAccount is what an account counts in the chosen month. Net is empty when no balance is
// known.
type NetWorthAccount struct {
	ID uuid.UUID
	sqlcgen.ListBalanceCourseRow
}

// NetWorthCurrency holds what is owned and owed in one currency.
type NetWorthCurrency struct {
	Currency string
	// Months holds only the months with a known balance, oldest first.
	Months []sqlcgen.ListBalanceCourseRow
	// Accounts are those of the chosen month.
	Accounts []NetWorthAccount
}

// NetWorth returns the net worth of a month and of the 12 before it, ordered by currency. A currency
// without any known balance in these months is left out.
func (s *Service) NetWorth(ctx context.Context, userID uuid.UUID, view, month string) ([]NetWorthCurrency, error) {
	day, err := firstDay(month)
	if err != nil {
		return nil, err
	}
	var rows []sqlcgen.ListBalanceCourseRow
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) (err error) {
		if err := checkView(ctx, q, userID, view); err != nil {
			return err
		}
		rows, err = s.course(ctx, q, userID, view, day)
		return err
	})
	if err != nil {
		return nil, err
	}
	return netWorth(rows)
}

// netWorth groups the rows by currency. They come ordered by currency and month, and the total of a
// month before its accounts.
func netWorth(rows []sqlcgen.ListBalanceCourseRow) ([]NetWorthCurrency, error) {
	var out []NetWorthCurrency
	var current NetWorthCurrency
	keep := func() {
		if len(current.Months) > 0 {
			out = append(out, current)
		}
	}
	for _, row := range rows {
		if row.Currency != current.Currency {
			keep()
			current = NetWorthCurrency{Currency: row.Currency}
		}
		switch {
		case row.AccountID != "":
			id, err := uuid.Parse(row.AccountID)
			if err != nil {
				return nil, fmt.Errorf("read the ID of an account: %w", err)
			}
			current.Accounts = append(current.Accounts, NetWorthAccount{ID: id, ListBalanceCourseRow: row})
		case row.Net != "":
			current.Months = append(current.Months, row)
		}
	}
	keep()
	return out, nil
}
