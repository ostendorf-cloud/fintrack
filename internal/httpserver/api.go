// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/household"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// api implements the operations of the contract. A refusal is an error, which responseError turns
// into a problem.
type api struct{ *server }

var _ gen.StrictServerInterface = (*api)(nil)

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (a *api) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	u := userFrom(ctx)
	me := gen.Me{Id: u.ID, Email: u.Email, Name: u.Name}
	err := db.InUserTx(ctx, a.Pool, u.ID, func(q *sqlcgen.Queries) error {
		personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: u.ID, Kind: "personal"})
		if err != nil {
			return fmt.Errorf("find the personal space: %w", err)
		}
		me.PersonalSpaceId = personal.ID
		h, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: u.ID, Kind: "household"})
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the household: %w", err)
		}
		me.Household = &gen.HouseholdRef{Id: h.ID, Name: h.Name}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse(me), nil
}

func (a *api) DeleteMe(ctx context.Context, _ gen.DeleteMeRequestObject) (gen.DeleteMeResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.Connections.EndAll(ctx, id); err != nil {
		return nil, err
	}
	if err := a.Households.DeletePerson(ctx, id); err != nil {
		return nil, err
	}
	return gen.DeleteMe204Response{}, nil
}

func toHousehold(h household.Household) gen.Household {
	out := gen.Household{Id: h.ID, Name: h.Name, Members: []gen.Person{}}
	for _, m := range h.Members {
		out.Members = append(out.Members, gen.Person{UserId: m.UserID, Name: m.Name, Email: m.Email})
	}
	return out
}

func (a *api) CreateHousehold(ctx context.Context, r gen.CreateHouseholdRequestObject) (gen.CreateHouseholdResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	h, err := a.Households.Create(ctx, userFrom(ctx).ID, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.CreateHousehold201JSONResponse(toHousehold(h)), nil
}

func (a *api) GetHousehold(ctx context.Context, r gen.GetHouseholdRequestObject) (gen.GetHouseholdResponseObject, error) {
	h, err := a.Households.Get(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetHousehold200JSONResponse(toHousehold(h)), nil
}

func (a *api) UpdateHousehold(ctx context.Context, r gen.UpdateHouseholdRequestObject) (gen.UpdateHouseholdResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	h, err := a.Households.Rename(ctx, userFrom(ctx).ID, r.Id, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.UpdateHousehold200JSONResponse(toHousehold(h)), nil
}

func (a *api) LeaveHousehold(ctx context.Context, r gen.LeaveHouseholdRequestObject) (gen.LeaveHouseholdResponseObject, error) {
	if err := a.Households.Leave(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.LeaveHousehold204Response{}, nil
}

// invitationState says expired for an open invitation whose end has passed.
func (a *api) invitationState(state string, expires time.Time) gen.InvitationState {
	if state == "open" && !a.Now().Before(expires) {
		return "expired"
	}
	return gen.InvitationState(state)
}

func (a *api) ListInvitations(ctx context.Context, r gen.ListInvitationsRequestObject) (gen.ListInvitationsResponseObject, error) {
	rows, err := a.Households.Invitations(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(i sqlcgen.ListInvitationsRow) uuid.UUID { return i.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListInvitations200JSONResponse{Items: []gen.Invitation{}, NextCursor: next}
	for _, i := range rows {
		out.Items = append(out.Items, gen.Invitation{Id: i.ID, Email: i.Email, State: a.invitationState(i.State, i.ExpiresAt), InvitedByName: i.InvitedByName, ExpiresAt: i.ExpiresAt})
	}
	return out, nil
}

func (a *api) CreateInvitation(ctx context.Context, r gen.CreateInvitationRequestObject) (gen.CreateInvitationResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	u := userFrom(ctx)
	i, err := a.Households.Invite(ctx, u.ID, r.Id, r.Body.Email)
	if err != nil {
		return nil, err
	}
	return gen.CreateInvitation201JSONResponse{Id: i.ID, Email: i.Email, State: gen.InvitationState(i.State), InvitedByName: u.Name, ExpiresAt: i.ExpiresAt}, nil
}

func (a *api) WithdrawInvitation(ctx context.Context, r gen.WithdrawInvitationRequestObject) (gen.WithdrawInvitationResponseObject, error) {
	if err := a.Households.Withdraw(ctx, userFrom(ctx).ID, r.Id, r.InvitationId); err != nil {
		return nil, err
	}
	return gen.WithdrawInvitation204Response{}, nil
}

func (a *api) ListReceivedInvitations(ctx context.Context, r gen.ListReceivedInvitationsRequestObject) (gen.ListReceivedInvitationsResponseObject, error) {
	rows, err := a.Households.Received(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(i sqlcgen.ListReceivedInvitationsRow) uuid.UUID { return i.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListReceivedInvitations200JSONResponse{Items: []gen.ReceivedInvitation{}, NextCursor: next}
	for _, i := range rows {
		out.Items = append(out.Items, gen.ReceivedInvitation{
			Id: i.ID, HouseholdId: i.SpaceID, HouseholdName: i.SpaceName,
			InvitedByName: i.InvitedByName, InvitedByEmail: i.InvitedByEmail, ExpiresAt: i.ExpiresAt,
		})
	}
	return out, nil
}

func (a *api) AcceptInvitation(ctx context.Context, r gen.AcceptInvitationRequestObject) (gen.AcceptInvitationResponseObject, error) {
	h, err := a.Households.Accept(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.AcceptInvitation200JSONResponse(toHousehold(h)), nil
}

func (a *api) DeclineInvitation(ctx context.Context, r gen.DeclineInvitationRequestObject) (gen.DeclineInvitationResponseObject, error) {
	if err := a.Households.Decline(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeclineInvitation204Response{}, nil
}

func toApplication(id uuid.UUID, provider, applicationID string, created time.Time) gen.BankApplication {
	return gen.BankApplication{Id: id, Provider: provider, ApplicationId: applicationID, CreatedAt: created}
}

func (a *api) ListBankApplications(ctx context.Context, r gen.ListBankApplicationsRequestObject) (gen.ListBankApplicationsResponseObject, error) {
	rows, err := a.Connections.Applications(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(x sqlcgen.ListBankApplicationsRow) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListBankApplications200JSONResponse{Items: []gen.BankApplication{}, NextCursor: next, RedirectUrl: a.Connections.RedirectURL()}
	for _, x := range rows {
		out.Items = append(out.Items, toApplication(x.ID, x.Provider, x.ApplicationID, x.CreatedAt))
	}
	return out, nil
}

func (a *api) CreateBankApplication(ctx context.Context, r gen.CreateBankApplicationRequestObject) (gen.CreateBankApplicationResponseObject, error) {
	if r.Body == nil || r.Body.PrivateKey == nil {
		return nil, fault.Invalid
	}
	id := userFrom(ctx).ID
	if ok, retry := a.limits.application.Allow(id.String()); !ok {
		at := a.Now().Add(retry)
		return nil, &fault.Error{Status: 429, Code: "rate_limited", RetryAt: &at}
	}
	x, err := a.Connections.CreateApplication(ctx, id, r.Body.ApplicationId, secret.String(*r.Body.PrivateKey))
	if err != nil {
		return nil, err
	}
	return gen.CreateBankApplication201JSONResponse(toApplication(x.ID, x.Provider, x.ApplicationID, x.CreatedAt)), nil
}

func (a *api) DeleteBankApplication(ctx context.Context, r gen.DeleteBankApplicationRequestObject) (gen.DeleteBankApplicationResponseObject, error) {
	if err := a.Connections.DeleteApplication(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteBankApplication204Response{}, nil
}

func (a *api) ListBanks(ctx context.Context, r gen.ListBanksRequestObject) (gen.ListBanksResponseObject, error) {
	country := r.Params.Country
	if len(country) != 2 || strings.ToUpper(country) != country {
		return nil, fault.Invalid
	}
	banks, err := a.Connections.Banks(ctx, userFrom(ctx).ID, country)
	if err != nil {
		return nil, err
	}
	// A bank has no id, so the cursor is one made of its name.
	id := func(b bank.Bank) uuid.UUID { return uuid.NewSHA1(uuid.NameSpaceOID, []byte(b.Country+" "+b.Name)) }
	banks, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, banks, id)
	if err != nil {
		return nil, err
	}
	out := gen.ListBanks200JSONResponse{Items: []gen.Bank{}, NextCursor: next}
	for _, b := range banks {
		out.Items = append(out.Items, gen.Bank{Name: b.Name, Country: b.Country})
	}
	return out, nil
}

func toConnection(c connection.Connection) gen.BankConnection {
	out := gen.BankConnection{
		Id: c.ID, BankName: c.BankName, BankCountry: c.BankCountry, State: gen.ConnectionState(c.State),
		ConsentExpiresAt: c.ConsentExpiresAt, LastSyncedAt: c.LastSyncedAt, NextSyncPossibleAt: c.NextSync,
		NextScheduledSyncAt: c.NextScheduled,
	}
	if r := c.LastRun; r != nil {
		out.LastRun = &gen.SyncRun{State: gen.SyncState(r.State), ErrorCode: r.ErrorCode, Inserted: int(r.Inserted), FinishedAt: r.FinishedAt}
	}
	return out
}

func (a *api) ListBankConnections(ctx context.Context, r gen.ListBankConnectionsRequestObject) (gen.ListBankConnectionsResponseObject, error) {
	rows, err := a.Connections.Connections(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(c connection.Connection) uuid.UUID { return c.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListBankConnections200JSONResponse{Items: []gen.BankConnection{}, NextCursor: next}
	for _, c := range rows {
		out.Items = append(out.Items, toConnection(c))
	}
	return out, nil
}

func (a *api) CreateBankConnection(ctx context.Context, r gen.CreateBankConnectionRequestObject) (gen.CreateBankConnectionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	c, err := a.Connections.Create(ctx, userFrom(ctx).ID, r.Body.BankName, r.Body.BankCountry)
	if err != nil {
		return nil, err
	}
	return gen.CreateBankConnection201JSONResponse(toConnection(c)), nil
}

func (a *api) DeleteBankConnection(ctx context.Context, r gen.DeleteBankConnectionRequestObject) (gen.DeleteBankConnectionResponseObject, error) {
	if err := a.Connections.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteBankConnection204Response{}, nil
}

func (a *api) AuthorizeBankConnection(ctx context.Context, r gen.AuthorizeBankConnectionRequestObject) (gen.AuthorizeBankConnectionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	target, err := a.Connections.Authorize(ctx, userFrom(ctx).ID, r.Id, locale(string(r.Body.Locale)))
	if err != nil {
		return nil, err
	}
	return gen.AuthorizeBankConnection200JSONResponse{AuthorizationUrl: target}, nil
}

func (a *api) SyncBankConnection(ctx context.Context, r gen.SyncBankConnectionRequestObject) (gen.SyncBankConnectionResponseObject, error) {
	if err := a.Connections.Sync(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.SyncBankConnection202Response{}, nil
}

func toAccount(x account.Account) gen.Account {
	out := gen.Account{
		Id: x.ID, Name: x.Name, Kind: gen.AccountKind(x.Kind), Currency: x.Currency, Iban: x.Iban,
		Space:     gen.SpaceRef{Id: x.SpaceID, Kind: gen.SpaceKind(x.SpaceKind), Name: x.SpaceName},
		ManagedBy: gen.Person{UserId: x.ManagedBy, Name: x.ManagerName, Email: x.ManagerEmail},
		Shares:    []gen.Share{}, MySharePercent: x.MySharePercent, UnassignedPercent: x.Unassigned, MyBalance: optional(x.MyBalance),
	}
	for _, s := range x.Shares {
		out.Shares = append(out.Shares, gen.Share{UserId: s.UserID, Name: s.Name, Email: s.Email, Percent: s.Percent})
	}
	if x.Balance != "" {
		out.Balance = &gen.Balance{Amount: x.Balance, AsOf: x.BalanceAsOf}
	}
	if c := x.Connection; c != nil {
		state := gen.ConnectionState(c.State)
		out.Connected, out.ConnectionState, out.SyncedAt = true, &state, c.LastSyncedAt
	}
	return out
}

func (a *api) ListAccounts(ctx context.Context, r gen.ListAccountsRequestObject) (gen.ListAccountsResponseObject, error) {
	rows, err := a.Accounts.List(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(x account.Account) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListAccounts200JSONResponse{Items: []gen.Account{}, NextCursor: next}
	for _, x := range rows {
		out.Items = append(out.Items, toAccount(x))
	}
	return out, nil
}

func (a *api) GetAccount(ctx context.Context, r gen.GetAccountRequestObject) (gen.GetAccountResponseObject, error) {
	x, err := a.Accounts.Get(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetAccount200JSONResponse(toAccount(x)), nil
}

func (a *api) UpdateAccount(ctx context.Context, r gen.UpdateAccountRequestObject) (gen.UpdateAccountResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	x, err := a.Accounts.Rename(ctx, userFrom(ctx).ID, r.Id, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.UpdateAccount200JSONResponse(toAccount(x)), nil
}

func (a *api) DeleteAccount(ctx context.Context, r gen.DeleteAccountRequestObject) (gen.DeleteAccountResponseObject, error) {
	if err := a.Accounts.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteAccount204Response{}, nil
}

func (a *api) AssignAccount(ctx context.Context, r gen.AssignAccountRequestObject) (gen.AssignAccountResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	var shares []account.ShareInput
	if r.Body.Shares != nil {
		shares = []account.ShareInput{}
		for _, s := range *r.Body.Shares {
			shares = append(shares, account.ShareInput{UserID: s.UserId, Percent: s.Percent})
		}
	}
	x, err := a.Accounts.Assign(ctx, userFrom(ctx).ID, r.Id, r.Body.HouseholdId, shares)
	if err != nil {
		return nil, err
	}
	return gen.AssignAccount200JSONResponse(toAccount(x)), nil
}

// toSuggestion returns the suggestion that a person sees: only while nothing sorted the
// transaction.
func toSuggestion(t sqlcgen.ListTransactionsRow) *gen.CategorySuggestion {
	if t.CategorySource != "" || t.SuggestedCategoryID == nil {
		return nil
	}
	return &gen.CategorySuggestion{CategoryId: *t.SuggestedCategoryID, Source: gen.SuggestionSource(t.SuggestionSource)}
}

func toTransaction(t sqlcgen.ListTransactionsRow) gen.Transaction {
	return gen.Transaction{
		Id: t.ID, AccountId: t.AccountID, AccountName: t.AccountName, SpaceId: t.SpaceID,
		BookingDate: t.BookingDate, ValueDate: optional(t.ValueDate), Amount: t.Amount, Currency: t.Currency,
		CounterpartyName: t.CounterpartyName, CounterpartyIban: t.CounterpartyIban, Purpose: t.Purpose,
		BankCode: t.BankCode, MerchantCategoryCode: t.MerchantCategoryCode, Source: gen.TransactionSource(t.Source),
		CategoryId: t.CategoryID, CategorySource: (*gen.CategorySource)(optional(t.CategorySource)),
		Suggestion: toSuggestion(t), ProjectIds: nonNil(t.ProjectIds),
	}
}

func (a *api) ListTransactions(ctx context.Context, r gen.ListTransactionsRequestObject) (gen.ListTransactionsResponseObject, error) {
	p := r.Params
	f := account.Filter{AccountID: p.AccountId, SpaceID: p.SpaceId, Search: p.Q, Limit: p.Limit, Cursor: p.Cursor, CategoryID: p.CategoryId}
	f.Unsorted = p.Unsorted != nil && *p.Unsorted
	if p.From != nil {
		from := p.From.Format(time.DateOnly)
		f.From = &from
	}
	if p.To != nil {
		to := p.To.Format(time.DateOnly)
		f.To = &to
	}
	rows, next, err := a.Accounts.Transactions(ctx, userFrom(ctx).ID, f)
	if err != nil {
		return nil, err
	}
	out := gen.ListTransactions200JSONResponse{Items: []gen.Transaction{}, NextCursor: next}
	for _, t := range rows {
		out.Items = append(out.Items, toTransaction(t))
	}
	return out, nil
}

func (a *api) GetTransaction(ctx context.Context, r gen.GetTransactionRequestObject) (gen.GetTransactionResponseObject, error) {
	t, err := a.Accounts.Transaction(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetTransaction200JSONResponse(toTransaction(t)), nil
}

func toPending(t sqlcgen.ListPendingTransactionsRow) gen.PendingTransaction {
	return gen.PendingTransaction{
		Id: t.ID, AccountId: t.AccountID, AccountName: t.AccountName, SpaceId: t.SpaceID,
		Date: t.EntryDate, Amount: t.Amount, Currency: t.Currency,
		CounterpartyName: t.CounterpartyName, CounterpartyIban: t.CounterpartyIban, Purpose: t.Purpose,
	}
}

func (a *api) ListPendingTransactions(ctx context.Context, r gen.ListPendingTransactionsRequestObject) (gen.ListPendingTransactionsResponseObject, error) {
	p := r.Params
	f := account.Filter{AccountID: p.AccountId, SpaceID: p.SpaceId, Search: p.Q}
	if p.From != nil {
		from := p.From.Format(time.DateOnly)
		f.From = &from
	}
	if p.To != nil {
		to := p.To.Format(time.DateOnly)
		f.To = &to
	}
	rows, err := a.Accounts.Pending(ctx, userFrom(ctx).ID, f)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(p.Limit, p.Cursor, rows, func(t sqlcgen.ListPendingTransactionsRow) uuid.UUID { return t.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListPendingTransactions200JSONResponse{Items: []gen.PendingTransaction{}, NextCursor: next}
	for _, t := range rows {
		out.Items = append(out.Items, toPending(t))
	}
	return out, nil
}
