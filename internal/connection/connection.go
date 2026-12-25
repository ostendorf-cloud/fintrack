// SPDX-License-Identifier: Elastic-2.0

// Package connection keeps the bank access of a person: the own application at the provider, the
// connections to banks and their consent. No request to a bank runs inside a database transaction,
// and no error or log line holds a key, a code or a session id.
package connection

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/fintrack/internal/account"
	"github.com/ostendorf-cloud/fintrack/internal/bank"
	"github.com/ostendorf-cloud/fintrack/internal/db"
	"github.com/ostendorf-cloud/fintrack/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/fintrack/internal/events"
	"github.com/ostendorf-cloud/fintrack/internal/fault"
	"github.com/ostendorf-cloud/fintrack/internal/seal"
	"github.com/ostendorf-cloud/fintrack/internal/secret"
	"github.com/ostendorf-cloud/fintrack/internal/token"
)

const (
	// CallbackPath is the path of the redirect address of the bank applications.
	CallbackPath = "/v1/bank-callback"
	// stateTTL is how long a started consent may take.
	stateTTL = 10 * time.Minute
	// maxConnections is the most connections of one person.
	maxConnections = 20
	// defaultCountry is asked when a new application is checked.
	defaultCountry = "DE"
	// codeRenewed and codeRemoved are the error codes of a running sync that a new session or the
	// removal of its connection ends.
	codeRenewed = "consent_renewed"
	codeRemoved = "bank_unavailable"
)

// The contexts that bind a sealed value to its row.

// ApplicationContext is the context of the private key of a bank application.
func ApplicationContext(id uuid.UUID) string { return "bank_application:" + id.String() }

// SessionContext is the context of the session id of a connection.
func SessionContext(id uuid.UUID) string { return "bank_connection:" + id.String() }

// Connection is a connection with what its syncs say.
type Connection struct {
	sqlcgen.ListConnectionsRow
	LastRun *sqlcgen.ListLatestRunsRow
	// NextSync is set while no sync can start: the limit is reached, or the bank limited the
	// requests.
	NextSync *time.Time
	// NextScheduled is when the next scheduled sync is due, which can be past. It is nil for a
	// connection that is not active and while a sync waits or runs.
	NextScheduled *time.Time
}

// Options are the inputs of a Service.
type Options struct {
	Pool     *pgxpool.Pool
	Cipher   *seal.Cipher
	Provider bank.Provider
	// PublicURL is the address of the API.
	PublicURL string
	Logger    *slog.Logger
	Now       func() time.Time
	// Allowed reports whether a person with this address is still admitted. The schedule skips the
	// others. Nil admits everyone.
	Allowed func(email string) bool
}

// Service keeps bank access.
type Service struct{ o Options }

// New builds a Service.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Service{o: o}
}

// RedirectURL is the address a person registers for their application.
func (s *Service) RedirectURL() string { return s.o.PublicURL + CallbackPath }

func (s *Service) tx(ctx context.Context, userID uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.o.Pool, userID, fn)
}

// bankError turns an error of a provider into a refusal. The cause is logged.
func (s *Service) bankError(ctx context.Context, what string, err error) error {
	switch {
	case errors.Is(err, bank.ErrRejected):
		return fault.ApplicationRejected
	case errors.Is(err, bank.ErrRateLimited):
		return fault.BankRateLimited
	case errors.Is(err, bank.ErrUnknownBank):
		return fault.UnknownBank
	}
	s.o.Logger.WarnContext(ctx, what, "error", err)
	return fault.BankUnavailable
}

// Applications lists the own applications.
func (s *Service) Applications(ctx context.Context, userID uuid.UUID) (rows []sqlcgen.ListBankApplicationsRow, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListBankApplications(ctx, userID)
		return err
	})
	return rows, err
}

// CreateApplication checks the pair with a request for the bank list, then stores the key sealed.
func (s *Service) CreateApplication(ctx context.Context, userID uuid.UUID, applicationID string, key secret.String) (row sqlcgen.InsertBankApplicationRow, err error) {
	applicationID = strings.TrimSpace(applicationID)
	if applicationID == "" || len(applicationID) > 100 || key == "" || len(key.Reveal()) > 10000 {
		return row, fault.Invalid
	}
	existing, err := s.Applications(ctx, userID)
	if err != nil {
		return row, err
	}
	if len(existing) > 0 {
		return row, fault.ApplicationExists
	}
	client, err := s.o.Provider.Client(bank.Credentials{ApplicationID: applicationID, PrivateKey: key})
	if err != nil {
		return row, s.bankError(ctx, "reading a bank application failed", err)
	}
	if _, err := client.Banks(ctx, defaultCountry); err != nil {
		return row, s.bankError(ctx, "checking a bank application failed", err)
	}
	id := uuid.Must(uuid.NewV7())
	sealed, keyID, err := s.o.Cipher.Seal(key, ApplicationContext(id))
	if err != nil {
		return row, fmt.Errorf("seal the key: %w", err)
	}
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err = q.InsertBankApplication(ctx, sqlcgen.InsertBankApplicationParams{
			ID: id, UserID: userID, Provider: bank.ProviderEnableBanking, ApplicationID: applicationID,
			PrivateKey: sealed, KeyID: keyID,
		})
		if db.IsUniqueViolation(err) {
			return fault.ApplicationExists
		}
		return err
	})
	return row, err
}

// DeleteApplication removes an application that no connection uses.
func (s *Service) DeleteApplication(ctx context.Context, userID, id uuid.UUID) error {
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		live, err := q.CountLiveConnectionsOfApplication(ctx, sqlcgen.CountLiveConnectionsOfApplicationParams{UserID: userID, BankApplicationID: &id})
		if err != nil {
			return fmt.Errorf("count the connections: %w", err)
		}
		if live > 0 {
			return fault.ApplicationInUse
		}
		n, err := q.DeleteBankApplication(ctx, sqlcgen.DeleteBankApplicationParams{ID: id, UserID: userID})
		if err == nil && n == 0 {
			return fault.NotFound
		}
		return err
	})
}

// Client returns the client of the own application of a person.
func (s *Service) Client(ctx context.Context, userID uuid.UUID) (bank.Client, uuid.UUID, error) {
	var row sqlcgen.GetBankApplicationRow
	err := s.tx(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		row, err = q.GetBankApplication(ctx, sqlcgen.GetBankApplicationParams{UserID: userID, Provider: bank.ProviderEnableBanking})
		return err
	})
	if db.IsNoRows(err) {
		return nil, uuid.Nil, fault.ApplicationMissing
	}
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("find the bank application: %w", err)
	}
	key, err := s.o.Cipher.Open(row.PrivateKey, row.KeyID, ApplicationContext(row.ID))
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("open the key: %w", err)
	}
	client, err := s.o.Provider.Client(bank.Credentials{ApplicationID: row.ApplicationID, PrivateKey: key})
	if err != nil {
		return nil, uuid.Nil, s.bankError(ctx, "reading a bank application failed", err)
	}
	return client, row.ID, nil
}

// Banks lists the banks of a country.
func (s *Service) Banks(ctx context.Context, userID uuid.UUID, country string) ([]bank.Bank, error) {
	client, _, err := s.Client(ctx, userID)
	if err != nil {
		return nil, err
	}
	banks, err := client.Banks(ctx, country)
	if err != nil {
		return nil, s.bankError(ctx, "listing the banks failed", err)
	}
	return banks, nil
}

func (s *Service) list(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, id *uuid.UUID) ([]Connection, error) {
	rows, err := q.ListConnections(ctx, sqlcgen.ListConnectionsParams{UserID: userID, ID: id})
	if err != nil {
		return nil, fmt.Errorf("list the connections: %w", err)
	}
	runs, err := q.ListLatestRuns(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the syncs: %w", err)
	}
	out := make([]Connection, 0, len(rows))
	for _, row := range rows {
		c := Connection{ListConnectionsRow: row}
		for i := range runs {
			if runs[i].BankConnectionID == row.ID {
				c.LastRun = &runs[i]
			}
		}
		recent, err := recentRuns(ctx, q, userID, row.ID)
		if err != nil {
			return nil, err
		}
		c.NextSync = s.pending(manualAt(recent))
		if row.State == "active" && !waiting(recent) {
			at := scheduledAt(recent)
			if at.IsZero() {
				at = s.o.Now()
			}
			at = at.UTC()
			c.NextScheduled = &at
		}
		out = append(out, c)
	}
	return out, nil
}

// Connections lists the own connections.
func (s *Service) Connections(ctx context.Context, userID uuid.UUID) (out []Connection, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		out, err = s.list(ctx, q, userID, nil)
		return err
	})
	return out, err
}

// Create adds a pending connection to a bank.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, name, country string) (c Connection, err error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 200 || len(country) != 2 || strings.ToUpper(country) != country {
		return c, fault.Invalid
	}
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		app, err := q.GetBankApplication(ctx, sqlcgen.GetBankApplicationParams{UserID: userID, Provider: bank.ProviderEnableBanking})
		if db.IsNoRows(err) {
			return fault.ApplicationMissing
		}
		if err != nil {
			return fmt.Errorf("find the bank application: %w", err)
		}
		n, err := q.CountConnections(ctx, userID)
		if err != nil {
			return fmt.Errorf("count the connections: %w", err)
		}
		if n >= maxConnections {
			return fault.Invalid
		}
		id := uuid.Must(uuid.NewV7())
		if err := q.InsertConnection(ctx, sqlcgen.InsertConnectionParams{
			ID: id, UserID: userID, BankApplicationID: &app.ID, BankName: name, BankCountry: country,
		}); err != nil {
			return fmt.Errorf("store the connection: %w", err)
		}
		all, err := s.list(ctx, q, userID, &id)
		if err != nil {
			return err
		}
		c = all[0]
		return nil
	})
	return c, err
}

func lockConnection(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.LockConnectionRow, error) {
	row, err := q.LockConnection(ctx, sqlcgen.LockConnectionParams{UserID: userID, ID: id})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("lock the connection: %w", err)
	}
	return row, nil
}

// lockAccounts locks the accounts a connection reads, before its running sync is ended.
func lockAccounts(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) error {
	if _, err := q.LockAccountsOfConnection(ctx, sqlcgen.LockAccountsOfConnectionParams{UserID: userID, BankConnectionID: id}); err != nil {
		return fmt.Errorf("lock the accounts: %w", err)
	}
	return nil
}

// Authorize starts the consent of a connection, also to renew an expired one. It returns the
// address of the bank. The state carries the language to return to.
func (s *Service) Authorize(ctx context.Context, userID, id uuid.UUID, locale string) (string, error) {
	client, applicationID, err := s.Client(ctx, userID)
	if err != nil {
		// Another person's connection is not told apart from a missing one.
		if _, ferr := s.find(ctx, userID, id); ferr != nil {
			return "", ferr
		}
		return "", err
	}
	state := locale + "." + token.New()
	expires := s.o.Now().Add(stateTTL)
	var row sqlcgen.LockConnectionRow
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if row, err = lockConnection(ctx, q, userID, id); err != nil {
			return err
		}
		if row.BankApplicationID == nil || *row.BankApplicationID != applicationID {
			return fault.ApplicationMissing
		}
		return q.SetAuthState(ctx, sqlcgen.SetAuthStateParams{
			UserID: userID, ID: id, AuthStateHash: token.Hash(state), AuthStateExpiresAt: &expires,
		})
	})
	if err != nil {
		return "", err
	}
	target, err := client.Authorize(ctx, bank.ConsentRequest{
		Bank: bank.Bank{Name: row.BankName, Country: row.BankCountry}, State: state, RedirectURL: s.RedirectURL(),
	})
	if err != nil {
		return "", s.bankError(ctx, "starting a consent failed", err)
	}
	return target, nil
}

func (s *Service) find(ctx context.Context, userID, id uuid.UUID) (c sqlcgen.ListConnectionsRow, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		rows, err := q.ListConnections(ctx, sqlcgen.ListConnectionsParams{UserID: userID, ID: &id})
		if err != nil {
			return fmt.Errorf("find the connection: %w", err)
		}
		if len(rows) == 0 {
			return fault.NotFound
		}
		c = rows[0]
		return nil
	})
	return c, err
}

// The results of a return from a bank, which the page Bank access shows.
const (
	Connected = "connected"
	Refused   = "refused"
	Failed    = "failed"
)

// Finish completes a consent: it takes the open state of the person, creates the session, stores
// the accounts and queues the first sync at once, because many banks give old history only right
// after the consent.
func (s *Service) Finish(ctx context.Context, userID uuid.UUID, state, code string) (string, error) {
	var id uuid.UUID
	err := s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := q.TakeAuthState(ctx, sqlcgen.TakeAuthStateParams{UserID: userID, AuthStateHash: token.Hash(state)})
		if err != nil {
			return err
		}
		if row.AuthStateExpiresAt == nil || !s.o.Now().Before(*row.AuthStateExpiresAt) {
			return nil
		}
		id = row.ID
		return nil
	})
	if db.IsNoRows(err) || (err == nil && id == uuid.Nil) {
		return Failed, nil
	}
	if err != nil {
		return Failed, fmt.Errorf("take the state: %w", err)
	}
	if code == "" {
		return Refused, nil
	}
	client, _, err := s.Client(ctx, userID)
	if err != nil {
		return Failed, err
	}
	session, err := client.CreateSession(ctx, code)
	if err != nil {
		return Failed, s.bankError(ctx, "creating a bank session failed", err)
	}
	var old secret.String
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		old, err = s.store(ctx, q, userID, id, session)
		return err
	})
	if err != nil {
		s.end(ctx, client, session.ID)
		return Failed, err
	}
	if old != "" && old != session.ID {
		s.end(ctx, client, old)
	}
	return Connected, nil
}

// store keeps a new session and its accounts, and returns the session it replaces.
func (s *Service) store(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID, session bank.Session) (secret.String, error) {
	row, err := lockConnection(ctx, q, userID, id)
	if err != nil {
		return "", err
	}
	// A new account of the consent waits for the personal space, which a change that sorts holds
	// before it locks an account. So the spaces come first.
	if err := account.LockSpaces(ctx, q, userID); err != nil {
		return "", err
	}
	// Also the accounts the new consent does not name: their pending rows go below.
	if err := lockAccounts(ctx, q, userID, id); err != nil {
		return "", err
	}
	old := s.openSession(row.ID, row.SessionID, row.KeyID)
	sealed, keyID, err := s.o.Cipher.Seal(session.ID, SessionContext(id))
	if err != nil {
		return "", fmt.Errorf("seal the session: %w", err)
	}
	// Without an end date from the bank, the end of the consent is not known.
	var validUntil *time.Time
	if !session.ValidUntil.IsZero() {
		validUntil = &session.ValidUntil
	}
	if _, err := q.ActivateConnection(ctx, sqlcgen.ActivateConnectionParams{
		UserID: userID, ID: id, SessionID: sealed, KeyID: &keyID, ConsentExpiresAt: validUntil,
	}); err != nil {
		return "", fmt.Errorf("activate the connection: %w", err)
	}
	personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
	if err != nil {
		return "", fmt.Errorf("find the personal space: %w", err)
	}
	kept := []uuid.UUID{}
	for _, a := range session.Accounts {
		accountID, err := storeAccount(ctx, q, userID, personal.ID, row.BankName, a)
		if err != nil {
			return "", err
		}
		kept = append(kept, accountID)
		if err := q.UpsertLink(ctx, sqlcgen.UpsertLinkParams{
			ID: uuid.Must(uuid.NewV7()), UserID: userID, BankConnectionID: id, AccountID: accountID, ProviderUid: a.UID,
		}); err != nil {
			return "", fmt.Errorf("link an account: %w", err)
		}
	}
	// A running sync reads with the replaced session, so it ends and a new one takes its place. This
	// comes after the accounts: a batch of that sync locks its account first and its run second.
	renewed := codeRenewed
	if err := q.EndRunningSyncRun(ctx, sqlcgen.EndRunningSyncRunParams{UserID: userID, BankConnectionID: id, ErrorCode: &renewed}); err != nil {
		return "", fmt.Errorf("end the running sync: %w", err)
	}
	// No sync replaces the pending rows of an account the new consent does not name.
	if err := q.DeletePendingOfConnection(ctx, sqlcgen.DeletePendingOfConnectionParams{UserID: userID, BankConnectionID: id, KeptAccountIds: kept}); err != nil {
		return "", fmt.Errorf("remove old pending entries: %w", err)
	}
	if err := q.DeleteStaleLinks(ctx, sqlcgen.DeleteStaleLinksParams{UserID: userID, BankConnectionID: id, AccountIds: kept}); err != nil {
		return "", fmt.Errorf("remove old links: %w", err)
	}
	recent, err := recentRuns(ctx, q, userID, id)
	if err != nil {
		return "", err
	}
	// Only the limit counts here, not the wait after a rate limit: many banks give old history only
	// right after the consent.
	if s.pending(limitFrees(recent)) == nil {
		if _, err := q.InsertSyncRun(ctx, sqlcgen.InsertSyncRunParams{ID: uuid.Must(uuid.NewV7()), UserID: userID, BankConnectionID: id}); err != nil {
			return "", fmt.Errorf("queue the sync: %w", err)
		}
	}
	return old, events.Announce(ctx, q, userID)
}

// storeAccount finds the row of an account by its identification hash, else by IBAN and currency,
// or adds it to the personal space. The uid of a session never identifies an account.
func storeAccount(ctx context.Context, q *sqlcgen.Queries, userID, personal uuid.UUID, bankName string, a bank.Account) (uuid.UUID, error) {
	var hash, iban *string
	if a.IdentificationHash != "" {
		hash = &a.IdentificationHash
	}
	if a.IBAN != "" {
		iban = &a.IBAN
	}
	var id uuid.UUID
	var err error
	found := false
	if hash != nil {
		var row sqlcgen.FindOwnAccountByExternalIDRow
		row, err = q.FindOwnAccountByExternalID(ctx, sqlcgen.FindOwnAccountByExternalIDParams{ManagedBy: userID, ExternalID: hash})
		id, found = row.ID, err == nil
	}
	if !found && iban != nil && (err == nil || db.IsNoRows(err)) {
		var row sqlcgen.FindOwnAccountByIBANRow
		row, err = q.FindOwnAccountByIBAN(ctx, sqlcgen.FindOwnAccountByIBANParams{
			ManagedBy: userID, Iban: iban, Currency: a.Currency, HasExternalID: hash != nil,
		})
		id, found = row.ID, err == nil
	}
	if err != nil && !db.IsNoRows(err) {
		return uuid.Nil, fmt.Errorf("look for the account: %w", err)
	}
	if found {
		if err := q.UpdateBankAccount(ctx, sqlcgen.UpdateBankAccountParams{ID: id, ManagedBy: userID, Iban: iban, ExternalID: hash}); err != nil {
			return uuid.Nil, fmt.Errorf("update the account: %w", err)
		}
		return id, nil
	}
	id = uuid.Must(uuid.NewV7())
	name := strings.TrimSpace(a.Name)
	if name == "" {
		name = bankName
	}
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	if err := q.InsertAccount(ctx, sqlcgen.InsertAccountParams{
		ID: id, SpaceID: personal, ManagedBy: userID, Name: name, Kind: a.Kind, Currency: a.Currency, Iban: iban, ExternalID: hash,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("add the account: %w", err)
	}
	return id, nil
}

func (s *Service) openSession(id uuid.UUID, sealed []byte, keyID *string) secret.String {
	if len(sealed) == 0 || keyID == nil {
		return ""
	}
	session, err := s.o.Cipher.Open(sealed, *keyID, SessionContext(id))
	if err != nil {
		return ""
	}
	return session
}

// end ends a consent at the provider as far as it answers.
func (s *Service) end(ctx context.Context, client bank.Client, session secret.String) {
	err := client.EndSession(context.WithoutCancel(ctx), session)
	if err != nil && !errors.Is(err, bank.ErrConsentExpired) && !errors.Is(err, bank.ErrConsentRevoked) {
		s.o.Logger.WarnContext(ctx, "ending a consent failed", "error", err)
	}
}

// Delete ends the consent and removes the connection with its session. Accounts and transactions
// stay.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	row, err := s.find(ctx, userID, id)
	if err != nil {
		return err
	}
	if session := s.openSession(id, row.SessionID, row.KeyID); session != "" {
		client, _, err := s.Client(ctx, userID)
		if err != nil {
			s.o.Logger.WarnContext(ctx, "ending a consent failed", "error", err)
		} else {
			s.end(ctx, client, session)
		}
	}
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if _, err := lockConnection(ctx, q, userID, id); err != nil {
			return err
		}
		if err := lockAccounts(ctx, q, userID, id); err != nil {
			return err
		}
		// A running sync writes nothing more. The accounts come first, as in a batch of that sync.
		removed := codeRemoved
		if err := q.EndRunningSyncRun(ctx, sqlcgen.EndRunningSyncRunParams{UserID: userID, BankConnectionID: id, ErrorCode: &removed}); err != nil {
			return fmt.Errorf("end the running sync: %w", err)
		}
		// The links say which accounts these are, so this comes first.
		if err := q.DeletePendingOfConnection(ctx, sqlcgen.DeletePendingOfConnectionParams{UserID: userID, BankConnectionID: id, KeptAccountIds: []uuid.UUID{}}); err != nil {
			return fmt.Errorf("delete the pending entries: %w", err)
		}
		if err := q.DeleteLinksOfConnection(ctx, sqlcgen.DeleteLinksOfConnectionParams{UserID: userID, BankConnectionID: id}); err != nil {
			return fmt.Errorf("delete the links: %w", err)
		}
		if err := q.RemoveConnection(ctx, sqlcgen.RemoveConnectionParams{UserID: userID, ID: id}); err != nil {
			return fmt.Errorf("remove the connection: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}

// EndAll ends every consent of a person as far as the bank answers, before the person is deleted.
func (s *Service) EndAll(ctx context.Context, userID uuid.UUID) error {
	connections, err := s.Connections(ctx, userID)
	if err != nil {
		return err
	}
	client, _, err := s.Client(ctx, userID)
	if err != nil {
		// Without an application there is nothing that could end a consent.
		if !errors.Is(err, fault.ApplicationMissing) {
			s.o.Logger.WarnContext(ctx, "ending the consents failed", "error", err)
		}
		return nil
	}
	for _, c := range connections {
		if session := s.openSession(c.ID, c.SessionID, c.KeyID); session != "" {
			s.end(ctx, client, session)
		}
	}
	return nil
}

// Sync queues a sync of a connection. One that already waits or runs stays the only one.
func (s *Service) Sync(ctx context.Context, userID, id uuid.UUID) error {
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := lockConnection(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if row.State != "active" {
			return fault.ConnectionNotActive
		}
		recent, err := recentRuns(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if waiting(recent) {
			return nil
		}
		if next := s.pending(manualAt(recent)); next != nil {
			return fault.SyncLimit(*next)
		}
		if _, err := q.InsertSyncRun(ctx, sqlcgen.InsertSyncRunParams{ID: uuid.Must(uuid.NewV7()), UserID: userID, BankConnectionID: id}); err != nil {
			return fmt.Errorf("queue the sync: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}
