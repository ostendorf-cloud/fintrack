// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/household"
)

// The most characters of the texts of an entry.
const (
	maxCounterparty = 200
	maxPurpose      = 1000
)

// numericOutOfRange is the SQLSTATE of a number that does not fit its column.
const numericOutOfRange = "22003"

var (
	amountPattern   = regexp.MustCompile(`^-?[0-9]{1,15}(\.[0-9]{1,4})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	ibanPattern     = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
)

// NewAccount is a manual account to add.
type NewAccount struct {
	Name, Kind, Currency string
	IBAN                 *string
	// Balance is the balance now, and Date is today where the person is.
	Balance, Date string
}

// Entry is a transaction entered by hand. The currency is the one of the account.
type Entry struct {
	BookingDate, Amount, CounterpartyName, Purpose string
}

// validIBAN checks the form and the check number of an IBAN without spaces.
func validIBAN(iban string) bool {
	if !ibanPattern.MatchString(iban) {
		return false
	}
	var digits strings.Builder
	for _, c := range iban[4:] + iban[:4] {
		if c >= 'A' {
			digits.WriteString(strconv.Itoa(int(c-'A') + 10))
		} else {
			digits.WriteRune(c)
		}
	}
	n, ok := new(big.Int).SetString(digits.String(), 10)
	return ok && new(big.Int).Mod(n, big.NewInt(97)).Int64() == 1
}

func day(value string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, value)
	if err != nil || t.Year() < 1900 {
		return t, fault.Invalid
	}
	return t, nil
}

func (s *Service) today() time.Time {
	return s.now().UTC().Truncate(24 * time.Hour)
}

// personsToday checks the day a person says it is, which differs from the one of the server by at
// most one.
func (s *Service) personsToday(value string) error {
	t, err := day(value)
	if err != nil {
		return err
	}
	if d := t.Sub(s.today()); d < -24*time.Hour || d > 24*time.Hour {
		return fault.Invalid
	}
	return nil
}

func (s *Service) entry(in Entry) (Entry, error) {
	booked, err := day(in.BookingDate)
	if err != nil {
		return in, err
	}
	in.CounterpartyName, in.Purpose = strings.TrimSpace(in.CounterpartyName), strings.TrimSpace(in.Purpose)
	switch {
	case booked.After(s.today().Add(24 * time.Hour)),
		!amountPattern.MatchString(in.Amount) || strings.Trim(in.Amount, "-0.") == "",
		in.CounterpartyName == "" && in.Purpose == "",
		utf8.RuneCountInString(in.CounterpartyName) > maxCounterparty || utf8.RuneCountInString(in.Purpose) > maxPurpose,
		strings.ContainsRune(in.CounterpartyName+in.Purpose, 0):
		return in, fault.Invalid
	}
	return in, nil
}

// Create adds a manual account to the personal space of the person, who manages it.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, in NewAccount) (a Account, err error) {
	name, err := household.Name(in.Name)
	if err != nil {
		return a, err
	}
	switch in.Kind {
	case "current", "savings", "card", "loan", "cash", "depot", "other":
	default:
		return a, fault.Invalid
	}
	if strings.ContainsRune(name, 0) || !currencyPattern.MatchString(in.Currency) || !amountPattern.MatchString(in.Balance) {
		return a, fault.Invalid
	}
	var iban *string
	if in.IBAN != nil {
		if v := strings.ToUpper(strings.ReplaceAll(*in.IBAN, " ", "")); v != "" {
			if in.Kind == "cash" || in.Kind == "depot" || !validIBAN(v) {
				return a, fault.Invalid
			}
			iban = &v
		}
	}
	if err := s.personsToday(in.Date); err != nil {
		return a, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
		if err != nil {
			return fmt.Errorf("find the personal space: %w", err)
		}
		if iban != nil {
			// The lock keeps two requests from adding the same account at once.
			if err := LockSpaces(ctx, q, userID); err != nil {
				return err
			}
			_, err := q.FindOwnAccountByIBAN(ctx, sqlcgen.FindOwnAccountByIBANParams{ManagedBy: userID, Iban: iban, Currency: in.Currency})
			if err == nil {
				return fault.AccountExists
			}
			if !db.IsNoRows(err) {
				return fmt.Errorf("look for the account: %w", err)
			}
		}
		id := uuid.Must(uuid.NewV7())
		if err := q.InsertAccount(ctx, sqlcgen.InsertAccountParams{
			ID: id, SpaceID: personal.ID, ManagedBy: userID, Name: name, Kind: in.Kind, Currency: in.Currency, Iban: iban,
		}); err != nil {
			return fmt.Errorf("add the account: %w", err)
		}
		if err := setBalance(ctx, q, personal.ID, id, in.Currency, in.Balance, in.Date); err != nil {
			return err
		}
		// Payments to the new IBAN are transfers from now on, and contributions in the household.
		if iban != nil {
			if err := category.SortPerson(ctx, q, userID); err != nil {
				return err
			}
		}
		if a, err = one(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return a, err
}

func setBalance(ctx context.Context, q *sqlcgen.Queries, spaceID, accountID uuid.UUID, currency, amount, date string) error {
	if err := q.SetManualBalance(ctx, sqlcgen.SetManualBalanceParams{
		ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, AccountID: accountID, Amount: amount, Currency: currency, Date: date,
	}); err != nil {
		// The given amount minus the later entries can be too large for the column.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == numericOutOfRange {
			return fault.Invalid
		}
		return fmt.Errorf("store the balance: %w", err)
	}
	return nil
}

// disconnected locks an account of the manager that no bank connection reads.
func disconnected(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.LockAccountRow, error) {
	row, err := LockManaged(ctx, q, userID, id)
	if err != nil {
		return row, err
	}
	connected, err := q.IsAccountConnected(ctx, sqlcgen.IsAccountConnectedParams{AccountID: id, UserID: userID})
	if err != nil {
		return row, fmt.Errorf("look for a connection: %w", err)
	}
	if connected {
		return row, fault.AccountConnected
	}
	return row, nil
}

// SetBalance stores the balance of an account without a connection, as it is now.
func (s *Service) SetBalance(ctx context.Context, userID, id uuid.UUID, amount, date string) (a Account, err error) {
	if !amountPattern.MatchString(amount) {
		return a, fault.Invalid
	}
	if err := s.personsToday(date); err != nil {
		return a, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		row, err := disconnected(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := setBalance(ctx, q, row.SpaceID, id, row.Currency, amount, date); err != nil {
			return err
		}
		if a, err = one(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return a, err
}

func transaction(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.ListTransactionsRow, error) {
	rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: userID, ID: &id, MaxRows: 1})
	if err != nil {
		return sqlcgen.ListTransactionsRow{}, fmt.Errorf("find the transaction: %w", err)
	}
	if len(rows) == 0 {
		return sqlcgen.ListTransactionsRow{}, fault.NotFound
	}
	return rows[0], nil
}

// AddTransaction enters a transaction on an account without a connection.
func (s *Service) AddTransaction(ctx context.Context, userID, accountID uuid.UUID, in Entry) (out sqlcgen.ListTransactionsRow, err error) {
	if in, err = s.entry(in); err != nil {
		return out, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		row, err := disconnected(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		id := uuid.Must(uuid.NewV7())
		sealed, keyID, err := s.cipher.Seal("{}", "transaction:"+id.String())
		if err != nil {
			return fmt.Errorf("seal an entry: %w", err)
		}
		if err := q.InsertManualTransaction(ctx, sqlcgen.InsertManualTransactionParams{
			ID: id, SpaceID: row.SpaceID, AccountID: accountID, SourceKey: "manual:" + id.String(),
			BookingDate: in.BookingDate, Amount: in.Amount, Currency: row.Currency,
			CounterpartyName: in.CounterpartyName, Purpose: in.Purpose, RawPayload: sealed, KeyID: keyID,
		}); err != nil {
			return fmt.Errorf("store the entry: %w", err)
		}
		if err := category.Sort(ctx, q, row.SpaceID); err != nil {
			return err
		}
		if out, err = transaction(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// manual locks the account of a transaction that was entered by hand, for its manager. It works also
// after a bank was connected, so that a person can clean up.
func manual(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (account sqlcgen.LockAccountRow, err error) {
	row, err := transaction(ctx, q, userID, id)
	if err != nil {
		return account, err
	}
	if account, err = LockManaged(ctx, q, userID, row.AccountID); err != nil {
		return account, err
	}
	source, err := q.GetTransactionOrigin(ctx, sqlcgen.GetTransactionOriginParams{AccountID: row.AccountID, ID: id})
	switch {
	case db.IsNoRows(err):
		return account, fault.NotFound
	case err != nil:
		return account, fmt.Errorf("find the transaction: %w", err)
	case source != "manual":
		return account, fault.TransactionNotManual
	}
	return account, nil
}

// ChangeTransaction changes a transaction that was entered by hand.
func (s *Service) ChangeTransaction(ctx context.Context, userID, id uuid.UUID, in Entry) (out sqlcgen.ListTransactionsRow, err error) {
	if in, err = s.entry(in); err != nil {
		return out, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		account, err := manual(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.UpdateManualTransaction(ctx, sqlcgen.UpdateManualTransactionParams{
			AccountID: account.ID, ID: id, BookingDate: in.BookingDate, Amount: in.Amount,
			CounterpartyName: in.CounterpartyName, Purpose: in.Purpose,
		}); err != nil {
			return fmt.Errorf("change the entry: %w", err)
		}
		if err := category.Sort(ctx, q, account.SpaceID); err != nil {
			return err
		}
		if out, err = transaction(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// RemoveTransaction deletes a transaction that was entered by hand.
func (s *Service) RemoveTransaction(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		account, err := manual(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.DeleteManualTransaction(ctx, sqlcgen.DeleteManualTransactionParams{AccountID: account.ID, ID: id}); err != nil {
			return fmt.Errorf("delete the entry: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}
