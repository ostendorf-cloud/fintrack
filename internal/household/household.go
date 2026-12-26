// SPDX-License-Identifier: Elastic-2.0

// Package household holds households, their invitations and the deletion of a person.
package household

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

const (
	// InvitationTTL is how long an invitation stays open.
	InvitationTTL = 14 * 24 * time.Hour
	// maxOpenInvitations keeps one household from filling the table.
	maxOpenInvitations = 20
)

// Household is a household with its members.
type Household struct {
	ID      uuid.UUID
	Name    string
	Members []sqlcgen.ListMembersRow
}

// Service changes households.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// New builds a Service. now is time.Now when nil.
func New(pool *pgxpool.Pool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, now: now}
}

// Name checks the name of a household or an account.
func Name(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > 100 {
		return "", fault.Invalid
	}
	return value, nil
}

func load(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (Household, error) {
	row, err := q.GetHousehold(ctx, sqlcgen.GetHouseholdParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return Household{}, fault.NotFound
	}
	if err != nil {
		return Household{}, fmt.Errorf("find the household: %w", err)
	}
	members, err := q.ListMembers(ctx, id)
	if err != nil {
		return Household{}, fmt.Errorf("list the members: %w", err)
	}
	return Household{ID: row.ID, Name: row.Name, Members: members}, nil
}

// Get returns a household of the person.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (h Household, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		h, err = load(ctx, q, userID, id)
		return err
	})
	return h, err
}

// Create makes a household with the person as its first member.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, name string) (h Household, err error) {
	if name, err = Name(name); err != nil {
		return h, err
	}
	id := uuid.Must(uuid.NewV7())
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		err := q.CreateSpace(ctx, sqlcgen.CreateSpaceParams{SpaceID: id, MemberID: uuid.Must(uuid.NewV7()), Kind: "household", Name: name})
		if db.IsUniqueViolation(err) {
			return fault.HouseholdExists
		}
		if err != nil {
			return fmt.Errorf("create the household: %w", err)
		}
		if h, err = load(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return h, err
}

// Rename changes the name.
func (s *Service) Rename(ctx context.Context, userID, id uuid.UUID, name string) (h Household, err error) {
	if name, err = Name(name); err != nil {
		return h, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := load(ctx, q, userID, id); err != nil {
			return err
		}
		if err := q.RenameSpace(ctx, sqlcgen.RenameSpaceParams{ID: id, Name: name}); err != nil {
			return fmt.Errorf("rename the household: %w", err)
		}
		if h, err = load(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return h, err
}

// Leave takes the person out of the household. The accounts they manage move back to their personal
// space with all rows, and their shares go. The last member ends the household.
func (s *Service) Leave(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := load(ctx, q, userID, id); err != nil {
			return err
		}
		if err := events.Announce(ctx, q, userID); err != nil {
			return err
		}
		return leave(ctx, q, userID, id)
	})
}

func leave(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) error {
	if _, err := q.LockSpace(ctx, id); err != nil {
		return fmt.Errorf("lock the household: %w", err)
	}
	personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
	if err != nil {
		return fmt.Errorf("find the personal space: %w", err)
	}
	if _, err := q.LockSpace(ctx, personal.ID); err != nil {
		return fmt.Errorf("lock the personal space: %w", err)
	}
	accounts, err := q.ListManagedAccounts(ctx, sqlcgen.ListManagedAccountsParams{ManagedBy: userID, SpaceID: id})
	if err != nil {
		return fmt.Errorf("list the own accounts: %w", err)
	}
	for _, a := range accounts {
		if _, err := q.LockAccount(ctx, sqlcgen.LockAccountParams{ID: a.ID, UserID: userID}); err != nil {
			return fmt.Errorf("lock an account: %w", err)
		}
		if err := q.DeleteShares(ctx, a.ID); err != nil {
			return fmt.Errorf("delete the shares: %w", err)
		}
		if err := category.Move(ctx, q, a.ID, id, personal.ID); err != nil {
			return fmt.Errorf("move an account back: %w", err)
		}
	}
	// The own conversations that read data of this household go with it, for good: the person decided
	// to leave, and after that nothing of the household stays with them. No question can be stored in
	// between, because that takes the lock of the personal space.
	if err := q.DeleteConversationsOfHousehold(ctx, sqlcgen.DeleteConversationsOfHouseholdParams{UserID: userID, HouseholdID: id}); err != nil {
		return fmt.Errorf("delete the conversations of the household: %w", err)
	}
	if err := q.DeleteSharesOfUser(ctx, sqlcgen.DeleteSharesOfUserParams{SpaceID: id, UserID: userID}); err != nil {
		return fmt.Errorf("delete the own shares: %w", err)
	}
	// While the household is still visible, so that payments to and from it stay transfers.
	if err := category.SortPerson(ctx, q, userID); err != nil {
		return err
	}
	if err := q.LeaveSpace(ctx, id); err != nil {
		return fmt.Errorf("leave the household: %w", err)
	}
	return nil
}

// Email checks and normalizes an address.
func Email(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address != value || len(value) > 254 {
		return "", fault.Invalid
	}
	return value, nil
}

// Invite invites an address. It does not look whether the address may sign in or has an account.
func (s *Service) Invite(ctx context.Context, userID, id uuid.UUID, email string) (inv sqlcgen.GetOpenInvitationByEmailRow, err error) {
	if email, err = Email(email); err != nil {
		return inv, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := load(ctx, q, userID, id); err != nil {
			return err
		}
		open, err := q.CountOpenInvitations(ctx, id)
		if err != nil {
			return fmt.Errorf("count the invitations: %w", err)
		}
		if open >= maxOpenInvitations {
			return fault.Invalid
		}
		if err := q.InsertInvitation(ctx, sqlcgen.InsertInvitationParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: id, Email: email, InvitedBy: userID, ExpiresAt: s.now().Add(InvitationTTL),
		}); err != nil {
			return fmt.Errorf("store the invitation: %w", err)
		}
		inv, err = q.GetOpenInvitationByEmail(ctx, sqlcgen.GetOpenInvitationByEmailParams{SpaceID: id, Email: email})
		return err
	})
	return inv, err
}

// Invitations lists the invitations of a household.
func (s *Service) Invitations(ctx context.Context, userID, id uuid.UUID) (rows []sqlcgen.ListInvitationsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := load(ctx, q, userID, id); err != nil {
			return err
		}
		rows, err = q.ListInvitations(ctx, id)
		return err
	})
	return rows, err
}

// Withdraw ends an open invitation.
func (s *Service) Withdraw(ctx context.Context, userID, id, invitationID uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := load(ctx, q, userID, id); err != nil {
			return err
		}
		n, err := q.WithdrawInvitation(ctx, sqlcgen.WithdrawInvitationParams{ID: invitationID, SpaceID: id})
		if err == nil && n == 0 {
			return fault.NotFound
		}
		return err
	})
}

// Received lists the open invitations to the address of the person.
func (s *Service) Received(ctx context.Context, userID uuid.UUID) (rows []sqlcgen.ListReceivedInvitationsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListReceivedInvitations(ctx)
		return err
	})
	return rows, err
}

// Accept joins the household of an invitation to the address of the person.
func (s *Service) Accept(ctx context.Context, userID, invitationID uuid.UUID) (h Household, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		id, err := q.AcceptInvitation(ctx, sqlcgen.AcceptInvitationParams{InvitationID: invitationID, MemberID: uuid.Must(uuid.NewV7())})
		switch {
		case db.IsUniqueViolation(err):
			return fault.HouseholdExists
		case err != nil:
			return fmt.Errorf("accept the invitation: %w", err)
		case id == uuid.Nil:
			return fault.NotFound
		}
		if err := category.SortPerson(ctx, q, userID); err != nil {
			return err
		}
		if h, err = load(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return h, err
}

// Decline refuses an invitation to the address of the person.
func (s *Service) Decline(ctx context.Context, userID, invitationID uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		ok, err := q.DeclineInvitation(ctx, invitationID)
		if err == nil && !ok {
			return fault.NotFound
		}
		return err
	})
}

// DeletePerson leaves the household as above and deletes every row of the person. The caller ends
// the bank consents first. This deletes rows with history: they are personal data, and the person
// asks for it.
func (s *Service) DeletePerson(ctx context.Context, userID uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockUser(ctx, userID); err != nil {
			return fmt.Errorf("lock the account: %w", err)
		}
		for _, step := range []func(context.Context, uuid.UUID) error{
			q.DeleteSyncRunsOfUser, q.DeleteConnectionsOfUser, q.DeleteBankApplicationsOfUser, q.DeletePushSubscriptionsOfUser,
		} {
			if err := step(ctx, userID); err != nil {
				return fmt.Errorf("delete the bank access and the devices: %w", err)
			}
		}
		household, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "household"})
		switch {
		case err == nil:
			if err := events.Announce(ctx, q, userID); err != nil {
				return err
			}
			if err := leave(ctx, q, userID, household.ID); err != nil {
				return err
			}
		case !db.IsNoRows(err):
			return fmt.Errorf("find the household: %w", err)
		}
		if err := q.DeleteManagedAccounts(ctx, userID); err != nil {
			return fmt.Errorf("delete the accounts: %w", err)
		}
		if err := q.ForgetInvitations(ctx); err != nil {
			return fmt.Errorf("delete the invitations: %w", err)
		}
		personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
		if err != nil {
			return fmt.Errorf("find the personal space: %w", err)
		}
		// Storing an answer locks the personal space before the question, so the deletion does too and
		// neither waits for the other. The conversations go for good: the person asked for the deletion
		// of everything.
		if _, err := q.LockSpace(ctx, personal.ID); err != nil {
			return fmt.Errorf("lock the personal space: %w", err)
		}
		if err := q.DeleteConversationsOfUser(ctx, userID); err != nil {
			return fmt.Errorf("delete the conversations: %w", err)
		}
		if err := q.LeaveSpace(ctx, personal.ID); err != nil {
			return fmt.Errorf("delete the personal space: %w", err)
		}
		if err := q.DeleteSessionsOfUser(ctx, userID); err != nil {
			return fmt.Errorf("delete the sessions: %w", err)
		}
		return q.DeleteUser(ctx, userID)
	})
}
