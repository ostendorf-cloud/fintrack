// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"mime"

	"github.com/ostendorf-cloud/fintrack/internal/api/gen"
	"github.com/ostendorf-cloud/fintrack/internal/export"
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
	out.Person = gen.ExportPerson{Email: u.Email, Name: u.Name}
	return gen.ExportData200JSONResponse{
		Body: out, Headers: gen.ExportData200ResponseHeaders{ContentDisposition: attachment("data.json")},
	}, nil
}

func toDataExport(data export.Data) gen.DataExport {
	out := gen.DataExport{
		BankApplications: []gen.BankApplication{}, BankConnections: []gen.ExportConnection{},
		Accounts: []gen.ExportAccount{}, Shares: []gen.ExportShare{},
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
	for _, x := range data.Accounts {
		acc := gen.ExportAccount{
			Id: x.ID, Name: x.Name, Kind: gen.AccountKind(x.Kind), Currency: x.Currency, Iban: x.Iban,
			Space:    gen.SpaceRef{Id: x.SpaceID, Kind: gen.SpaceKind(x.SpaceKind), Name: x.SpaceName},
			Balances: []gen.Balance{}, Transactions: []gen.ExportTransaction{}, Imports: []gen.ExportImport{},
			CsvMapping: toMapping(x.Mapping),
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
				CategorySource: (*gen.CategorySource)(optional(t.CategorySource)),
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
