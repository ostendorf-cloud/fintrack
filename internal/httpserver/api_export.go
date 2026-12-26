// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"mime"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/export"
)

// attachment tells the browser to save the answer under this name.
func attachment(name string) *string {
	v := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	return &v
}

func (a *api) ExportAccounts(ctx context.Context, _ gen.ExportAccountsRequestObject) (gen.ExportAccountsResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.export, id); err != nil {
		return nil, err
	}
	// The file is built before the first byte, so a failure is an error and not a cut file.
	data, err := a.Exports.Accounts(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.ExportAccounts200TextcsvResponse{
		Body: bytes.NewReader(data), ContentLength: int64(len(data)),
		Headers: gen.ExportAccounts200ResponseHeaders{ContentDisposition: attachment("accounts.csv")},
	}, nil
}

func (a *api) ExportTransactions(ctx context.Context, _ gen.ExportTransactionsRequestObject) (gen.ExportTransactionsResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.export, id); err != nil {
		return nil, err
	}
	data, err := a.Exports.Transactions(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.ExportTransactions200TextcsvResponse{
		Body: bytes.NewReader(data), ContentLength: int64(len(data)),
		Headers: gen.ExportTransactions200ResponseHeaders{ContentDisposition: attachment("transactions.csv")},
	}, nil
}

func (a *api) ExportData(ctx context.Context, _ gen.ExportDataRequestObject) (gen.ExportDataResponseObject, error) {
	u := userFrom(ctx)
	if err := a.limited(a.limits.export, u.ID); err != nil {
		return nil, err
	}
	data, err := a.Exports.Data(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := toDataExport(data)
	for _, c := range data.Conversations {
		conversation, err := convert[gen.ConversationDetail](c)
		if err != nil {
			return nil, err
		}
		out.Conversations = append(out.Conversations, conversation)
	}
	out.Person = gen.ExportPerson{Email: u.Email, Name: u.Name}
	return gen.ExportData200JSONResponse{
		Body: out, Headers: gen.ExportData200ResponseHeaders{ContentDisposition: attachment("data.json")},
	}, nil
}

func exportNumber(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

func toDataExport(data export.Data) gen.DataExport {
	out := gen.DataExport{
		BankApplications: []gen.BankApplication{}, BankConnections: []gen.ExportConnection{},
		Accounts: []gen.ExportAccount{}, Shares: []gen.ExportShare{}, Budgets: []gen.ExportBudget{}, Goals: []gen.ExportGoal{},
		Projects:      []gen.ExportProject{},
		Conversations: []gen.ConversationDetail{},
	}
	if data.Household != "" {
		out.Household = &gen.ExportHousehold{Name: data.Household}
	}
	for _, x := range data.Applications {
		out.BankApplications = append(out.BankApplications, toApplication(x.ID, x.Provider, x.ApplicationID, x.CreatedAt))
	}
	for _, c := range data.Connections {
		out.BankConnections = append(out.BankConnections, gen.ExportConnection{
			Id: c.ID, BankName: c.BankName, BankCountry: c.BankCountry, State: gen.ConnectionState(c.State),
			ConsentExpiresAt: c.ConsentExpiresAt, LastSyncedAt: c.LastSyncedAt,
		})
	}
	for _, s := range data.Shares {
		out.Shares = append(out.Shares, gen.ExportShare{AccountId: s.AccountID, Percent: s.Percent})
	}
	for _, b := range data.Budgets {
		budget := gen.ExportBudget{
			Id: b.ID, Space: gen.SpaceRef{Id: b.SpaceID, Kind: gen.SpaceKind(b.SpaceKind), Name: b.SpaceName},
			CategoryKey: optional(b.CategoryKey), CategoryName: optional(b.CategoryName),
			Period: gen.BudgetPeriod(b.Period), Currency: b.Currency, CarryOverSince: optional(b.CarryOverSince),
			Limits: []gen.ExportBudgetLimit{},
		}
		for _, l := range b.Limits {
			budget.Limits = append(budget.Limits, gen.ExportBudgetLimit{ValidFrom: l.ValidFrom, Amount: l.Amount})
		}
		out.Budgets = append(out.Budgets, budget)
	}
	for _, g := range data.Goals {
		out.Goals = append(out.Goals, gen.ExportGoal{
			Id: g.ID, Space: gen.SpaceRef{Id: g.SpaceID, Kind: gen.SpaceKind(g.SpaceKind), Name: g.SpaceName},
			Name: g.Name, Amount: g.Amount, Currency: g.Currency, DueOn: optional(g.DueOn),
			AccountName: optional(g.AccountName), Saved: optional(g.SavedAmount),
		})
	}
	for _, p := range data.Projects {
		out.Projects = append(out.Projects, gen.ExportProject{
			Id: p.ID, Space: gen.SpaceRef{Id: p.SpaceID, Kind: gen.SpaceKind(p.SpaceKind), Name: p.SpaceName},
			Name: p.Name, StartsOn: optional(p.StartsOn), EndsOn: optional(p.EndsOn),
			Budget: toProjectBudget(p.BudgetAmount, p.BudgetCurrency), ClosedAt: p.ClosedAt,
			TransactionIds: nonNil(p.TransactionIDs),
		})
	}
	for _, x := range data.Accounts {
		acc := gen.ExportAccount{
			Id: x.ID, Name: x.Name, Kind: gen.AccountKind(x.Kind), Currency: x.Currency, Iban: x.Iban,
			Space:    gen.SpaceRef{Id: x.SpaceID, Kind: gen.SpaceKind(x.SpaceKind), Name: x.SpaceName},
			Balances: []gen.Balance{}, Transactions: []gen.ExportTransaction{}, Imports: []gen.ExportImport{},
			CsvMapping: toMapping(x.Mapping),
			Contracts:  []gen.ExportContract{}, ContractRejections: []gen.ExportContractRejection{},
		}
		for _, c := range x.Contracts {
			acc.Contracts = append(acc.Contracts, gen.ExportContract{
				Id: c.ID, Name: c.Name, Amount: c.Amount, Currency: c.Currency, Interval: gen.ContractInterval(c.BillingInterval),
				DueOn: c.DueOn, NoticeCount: exportNumber(c.NoticeCount), NoticeUnit: (*gen.NoticeUnit)(c.NoticeUnit),
				EndsOn: optional(c.EndsOn), RenewalMonths: exportNumber(c.RenewalMonths), PriceNote: c.PriceNote,
				Saving: c.IsSaving, CounterpartyName: c.CounterpartyName, CounterpartyIban: c.CounterpartyIban,
			})
		}
		for _, r := range x.Rejections {
			acc.ContractRejections = append(acc.ContractRejections, gen.ExportContractRejection{
				Id: r.ID, CounterpartyName: r.CounterpartyName, CounterpartyIban: r.CounterpartyIban, Amount: r.Amount,
				Currency: r.Currency, Interval: gen.ContractInterval(r.BillingInterval), LastChargeOn: r.LastChargeOn,
			})
		}
		for _, b := range x.Balances {
			acc.Balances = append(acc.Balances, gen.Balance{Amount: b.Amount, AsOf: b.AsOf})
		}
		for _, t := range x.Transactions {
			acc.Transactions = append(acc.Transactions, gen.ExportTransaction{
				Id: t.ID, BookingDate: t.BookingDate, ValueDate: optional(t.ValueDate), Amount: t.Amount, Currency: t.Currency,
				CounterpartyName: t.CounterpartyName, CounterpartyIban: t.CounterpartyIban, Purpose: t.Purpose,
				BankCode: t.BankCode, MerchantCategoryCode: t.MerchantCategoryCode, Source: gen.TransactionSource(t.Source),
				CategoryKey: optional(t.CategoryKey), CategoryName: optional(t.CategoryName),
				CategorySource:       (*gen.CategorySource)(optional(t.CategorySource)),
				SuggestedCategoryKey: optional(t.SuggestedCategoryKey), SuggestedCategoryName: optional(t.SuggestedCategoryName),
				SuggestionSource: (*gen.SuggestionSource)(optional(t.SuggestionSource)),
			})
		}
		for _, i := range x.Imports {
			acc.Imports = append(acc.Imports, gen.ExportImport{
				Id: i.ID, CreatedAt: i.CreatedAt, Format: gen.ImportFormat(i.Format), Inserted: int(i.Inserted),
				FirstDate: optional(i.FirstDate), LastDate: optional(i.LastDate), UndoneAt: i.UndoneAt,
			})
		}
		out.Accounts = append(out.Accounts, acc)
	}
	return out
}
