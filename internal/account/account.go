// SPDX-License-Identifier: Elastic-2.0

// Package account reads accounts and transactions, and assigns accounts to a household.
package account

import (
	"context"
	"encoding/base64"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/fintrack/internal/category"
	"github.com/ostendorf-cloud/fintrack/internal/db"
	"github.com/ostendorf-cloud/fintrack/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/fintrack/internal/events"
	"github.com/ostendorf-cloud/fintrack/internal/fault"
	"github.com/ostendorf-cloud/fintrack/internal/household"
	"github.com/ostendorf-cloud/fintrack/internal/page"
	"github.com/ostendorf-cloud/fintrack/internal/seal"
)

// hundred is 100 percent in hundredths.
const hundred = 10000

// Share is the part of a household account that counts for a member.
type Share struct {
	UserID uuid.UUID
	Name   string
	Email  string
	// Percent has two digits after the point.
	Percent string
}

// Account is an account as one person sees it.
type Account struct {
	sqlcgen.ListAccountsRow
	// Shares has every member of the household, and is empty for a personal account.
	Shares     []Share
	Unassigned string
	// Connection is the own bank connection that reads the account, or nil.
	Connection *sqlcgen.ListAccountStatesRow
}

// Service reads and changes accounts.
type Service struct {
	pool   *pgxpool.Pool
	cipher *seal.Cipher
	now    func() time.Time
}

// New builds a Service. The cipher seals the payload of a transaction entered by hand. now is the
// clock, time.Now when nil.
func New(pool *pgxpool.Pool, cipher *seal.Cipher, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, cipher: cipher, now: now}
}

var percentPattern = regexp.MustCompile(`^(100(\.0{1,2})?|[0-9]{1,2}(\.[0-9]{1,2})?)$`)

// hundredths reads a percentage without a float.
func hundredths(percent string) (int, error) {
	if !percentPattern.MatchString(percent) {
		return 0, fault.SharesInvalid
	}
	whole, fraction, _ := strings.Cut(percent, ".")
	n, err := strconv.Atoi(whole + (fraction + "00")[:2])
	if err != nil {
		return 0, fault.SharesInvalid
	}
	return n, nil
}

func format(hundredths int) string { return fmt.Sprintf("%d.%02d", hundredths/100, hundredths%100) }

func list(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, id *uuid.UUID) ([]Account, error) {
	rows, err := q.ListAccounts(ctx, sqlcgen.ListAccountsParams{UserID: userID, ID: id})
	if err != nil {
		return nil, fmt.Errorf("list the accounts: %w", err)
	}
	shares, err := q.ListSharesOfSpaces(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the shares: %w", err)
	}
	states, err := q.ListAccountStates(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the connections: %w", err)
	}
	members := map[uuid.UUID][]sqlcgen.ListMembersRow{}
	out := make([]Account, 0, len(rows))
	for _, row := range rows {
		a := Account{ListAccountsRow: row, Shares: []Share{}, Unassigned: format(0)}
		if row.SpaceKind == "household" {
			if members[row.SpaceID] == nil {
				if members[row.SpaceID], err = q.ListMembers(ctx, row.SpaceID); err != nil {
					return nil, fmt.Errorf("list the members: %w", err)
				}
			}
			assigned := 0
			for _, m := range members[row.SpaceID] {
				share := Share{UserID: m.UserID, Name: m.Name, Email: m.Email, Percent: format(0)}
				for _, s := range shares {
					if s.AccountID == row.ID && s.UserID == m.UserID {
						share.Percent = s.Percent
						n, err := hundredths(s.Percent)
						if err != nil {
							return nil, fmt.Errorf("read a share: %w", err)
						}
						assigned += n
					}
				}
				a.Shares = append(a.Shares, share)
			}
			a.Unassigned = format(max(hundred-assigned, 0))
		}
		if i := slices.IndexFunc(states, func(s sqlcgen.ListAccountStatesRow) bool { return s.AccountID == row.ID }); i >= 0 {
			a.Connection = &states[i]
		}
		out = append(out, a)
	}
	return out, nil
}

func one(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (Account, error) {
	all, err := list(ctx, q, userID, &id)
	if err != nil {
		return Account{}, err
	}
	if len(all) == 0 {
		return Account{}, fault.NotFound
	}
	return all[0], nil
}

// List returns the own accounts and those of the household.
func (s *Service) List(ctx context.Context, userID uuid.UUID) (out []Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		out, err = list(ctx, q, userID, nil)
		return err
	})
	return out, err
}

// Get returns one account.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (a Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		a, err = one(ctx, q, userID, id)
		return err
	})
	return a, err
}

// lockHousehold locks the household of the person, before any account, so two changes never wait
// for each other. It returns uuid.Nil without a household.
func lockHousehold(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (uuid.UUID, error) {
	row, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "household"})
	if db.IsNoRows(err) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find the household: %w", err)
	}
	if _, err := q.LockSpace(ctx, row.ID); err != nil && !db.IsNoRows(err) {
		return uuid.Nil, fmt.Errorf("lock the household: %w", err)
	}
	return row.ID, nil
}

// lockPersonal locks the personal space after the household and before an account, because a
// move sorts it.
func lockPersonal(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	row, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
	if err != nil {
		return fmt.Errorf("find the personal space: %w", err)
	}
	if _, err := q.LockSpace(ctx, row.ID); err != nil {
		return fmt.Errorf("lock the personal space: %w", err)
	}
	return nil
}

// LockSpaces locks the household of a person and then their personal space. A change that sorts
// the transactions of an account calls it before it locks the account.
func LockSpaces(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	if _, err := lockHousehold(ctx, q, userID); err != nil {
		return err
	}
	return lockPersonal(ctx, q, userID)
}

func lock(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.LockAccountRow, error) {
	row, err := q.LockAccount(ctx, sqlcgen.LockAccountParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("lock the account: %w", err)
	}
	return row, nil
}

// CheckManaged is LockManaged for a read, which takes no lock.
func CheckManaged(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) error {
	a, err := one(ctx, q, userID, id)
	if err == nil && a.ManagedBy != userID {
		err = fault.NotManager
	}
	return err
}

// LockManaged locks an account for a change that only its manager may make. An account that is not
// visible is not found.
func LockManaged(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.LockAccountRow, error) {
	row, err := lock(ctx, q, userID, id)
	if err == nil && row.ManagedBy != userID {
		err = fault.NotManager
	}
	return row, err
}

// Rename changes the name. Only the manager may.
func (s *Service) Rename(ctx context.Context, userID, id uuid.UUID, name string) (a Account, err error) {
	if name, err = household.Name(name); err != nil {
		return a, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := LockManaged(ctx, q, userID, id); err != nil {
			return err
		}
		if err := q.RenameAccount(ctx, sqlcgen.RenameAccountParams{ID: id, Name: name}); err != nil {
			return fmt.Errorf("rename the account: %w", err)
		}
		if a, err = one(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return a, err
}

// Delete removes an account with its rows. Only the manager may, and not while it is connected.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := lockHousehold(ctx, q, userID); err != nil {
			return err
		}
		row, err := lock(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if row.ManagedBy != userID {
			return fault.NotManager
		}
		connected, err := q.IsAccountConnected(ctx, sqlcgen.IsAccountConnectedParams{AccountID: id, UserID: userID})
		if err != nil {
			return fmt.Errorf("look for a connection: %w", err)
		}
		if connected {
			return fault.AccountConnected
		}
		if err := q.DeleteAccount(ctx, sqlcgen.DeleteAccountParams{ID: id, ManagedBy: userID}); err != nil {
			return fmt.Errorf("delete the account: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}

// ShareInput is a share a person asks for.
type ShareInput struct {
	UserID  uuid.UUID
	Percent string
}

// Assign puts an account into the household or takes it back, which only the manager may, or
// changes the shares of a household account, which every member may. A nil householdID takes the
// account back. Without shares an assignment splits evenly between the members.
func (s *Service) Assign(ctx context.Context, userID, id uuid.UUID, householdID *uuid.UUID, shares []ShareInput) (a Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		own, err := lockHousehold(ctx, q, userID)
		if err != nil {
			return err
		}
		if err := lockPersonal(ctx, q, userID); err != nil {
			return err
		}
		row, err := lock(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if householdID == nil {
			err = takeBack(ctx, q, userID, row, shares)
		} else {
			if own == uuid.Nil || *householdID != own {
				return fault.NotFound
			}
			err = share(ctx, q, userID, row, own, shares)
		}
		if err != nil {
			return err
		}
		if a, err = one(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return a, err
}

func takeBack(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, row sqlcgen.LockAccountRow, shares []ShareInput) error {
	if row.ManagedBy != userID {
		return fault.NotManager
	}
	if shares != nil {
		return fault.SharesInvalid
	}
	if row.SpaceKind != "household" {
		return nil
	}
	personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
	if err != nil {
		return fmt.Errorf("find the personal space: %w", err)
	}
	if err := q.DeleteShares(ctx, row.ID); err != nil {
		return fmt.Errorf("delete the shares: %w", err)
	}
	if err := category.Move(ctx, q, row.ID, row.SpaceID, personal.ID); err != nil {
		return err
	}
	return category.SortPerson(ctx, q, userID)
}

func share(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, row sqlcgen.LockAccountRow, householdID uuid.UUID, shares []ShareInput) error {
	members, err := q.ListMembers(ctx, householdID)
	if err != nil {
		return fmt.Errorf("list the members: %w", err)
	}
	if row.SpaceID != householdID {
		if row.ManagedBy != userID {
			return fault.NotManager
		}
		_, err := q.FindSameAccount(ctx, sqlcgen.FindSameAccountParams{ID: row.ID, SpaceID: householdID})
		if err == nil {
			return fault.AccountAlreadyInHousehold
		}
		if !db.IsNoRows(err) {
			return fmt.Errorf("look for the same account: %w", err)
		}
		if err := category.Move(ctx, q, row.ID, row.SpaceID, householdID); err != nil {
			return err
		}
		if err := category.SortPerson(ctx, q, userID); err != nil {
			return err
		}
		if shares == nil {
			for _, m := range members {
				shares = append(shares, ShareInput{UserID: m.UserID, Percent: format(hundred / len(members))})
			}
		}
	}
	if shares == nil {
		return nil
	}
	total := 0
	seen := map[uuid.UUID]bool{}
	for _, in := range shares {
		n, err := hundredths(in.Percent)
		if err != nil {
			return err
		}
		member := slices.ContainsFunc(members, func(m sqlcgen.ListMembersRow) bool { return m.UserID == in.UserID })
		if !member || seen[in.UserID] {
			return fault.SharesInvalid
		}
		seen[in.UserID] = true
		total += n
	}
	if total > hundred {
		return fault.SharesExceed
	}
	if err := q.DeleteShares(ctx, row.ID); err != nil {
		return fmt.Errorf("delete the shares: %w", err)
	}
	for _, in := range shares {
		if err := q.InsertShare(ctx, sqlcgen.InsertShareParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: householdID, AccountID: row.ID, UserID: in.UserID, Percent: in.Percent,
		}); err != nil {
			return fmt.Errorf("store a share: %w", err)
		}
	}
	return nil
}

// Filter narrows the list of transactions. The dates are YYYY-MM-DD.
type Filter struct {
	AccountID, SpaceID *uuid.UUID
	From, To           *string
	Search             *string
	// CategoryID takes the subcategories of a main category with it.
	CategoryID *uuid.UUID
	// Unsorted keeps the transactions without a category, and does not go with CategoryID.
	Unsorted bool
	Limit    *int
	Cursor   *string
}

func cursor(row sqlcgen.ListTransactionsRow) string {
	return base64.RawURLEncoding.EncodeToString([]byte(row.BookingDate + " " + row.ID.String()))
}

func parseCursor(value string) (date string, id uuid.UUID, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return "", uuid.Nil, fault.Invalid
	}
	date, rest, _ := strings.Cut(string(raw), " ")
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return "", uuid.Nil, fault.Invalid
	}
	if id, err = uuid.Parse(rest); err != nil {
		return "", uuid.Nil, fault.Invalid
	}
	return date, id, nil
}

// pattern turns a search text into a pattern of ILIKE that holds the text as it is.
func pattern(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
}

// search checks a search text and returns its pattern, or nil without one.
func search(text *string) (*string, error) {
	if text == nil || *text == "" {
		return nil, nil
	}
	if len(*text) > 800 || strings.ContainsRune(*text, 0) {
		return nil, fault.Invalid
	}
	p := pattern(*text)
	return &p, nil
}

// Pending returns the pending entries, newest first. The limit and the cursor of the filter do not
// apply: the list is short and read as a whole.
func (s *Service) Pending(ctx context.Context, userID uuid.UUID, f Filter) (rows []sqlcgen.ListPendingTransactionsRow, err error) {
	params := sqlcgen.ListPendingTransactionsParams{UserID: userID, AccountID: f.AccountID, SpaceID: f.SpaceID, FromDate: f.From, ToDate: f.To}
	if params.Search, err = search(f.Search); err != nil {
		return nil, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListPendingTransactions(ctx, params)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the pending transactions: %w", err)
	}
	return rows, nil
}

// Transactions returns one page, newest first, and the cursor of the next page or nil.
func (s *Service) Transactions(ctx context.Context, userID uuid.UUID, f Filter) (rows []sqlcgen.ListTransactionsRow, next *string, err error) {
	limit, err := page.Limit(f.Limit)
	if err != nil {
		return nil, nil, fault.Invalid
	}
	params := sqlcgen.ListTransactionsParams{
		UserID: userID, AccountID: f.AccountID, SpaceID: f.SpaceID, FromDate: f.From, ToDate: f.To,
		CategoryID: f.CategoryID, Unsorted: f.Unsorted,
		MaxRows: int32(limit + 1), //nolint:gosec // At most 201.
	}
	if f.CategoryID != nil && f.Unsorted {
		return nil, nil, fault.Invalid
	}
	if params.Search, err = search(f.Search); err != nil {
		return nil, nil, err
	}
	if f.Cursor != nil && *f.Cursor != "" {
		date, id, err := parseCursor(*f.Cursor)
		if err != nil {
			return nil, nil, err
		}
		params.AfterDate, params.AfterID = &date, &id
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListTransactions(ctx, params)
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list the transactions: %w", err)
	}
	if len(rows) > limit {
		rows = rows[:limit]
		c := cursor(rows[limit-1])
		next = &c
	}
	return rows, next, nil
}

// Transaction returns one transaction.
func (s *Service) Transaction(ctx context.Context, userID, id uuid.UUID) (row sqlcgen.ListTransactionsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: userID, ID: &id, MaxRows: 1})
		if err != nil {
			return fmt.Errorf("find the transaction: %w", err)
		}
		if len(rows) == 0 {
			return fault.NotFound
		}
		row = rows[0]
		return nil
	})
	return row, err
}
