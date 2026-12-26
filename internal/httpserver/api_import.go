// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/importer"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/statement"
)

// maxFieldBytes is the largest field of an upload besides the file.
const maxFieldBytes = 1 << 16

func (a *api) CreateAccount(ctx context.Context, r gen.CreateAccountRequestObject) (gen.CreateAccountResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	x, err := a.Accounts.Create(ctx, userFrom(ctx).ID, account.NewAccount{
		Name: r.Body.Name, Kind: string(r.Body.Kind), Currency: r.Body.Currency, IBAN: r.Body.Iban,
		Balance: r.Body.Balance, Date: r.Body.Date,
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateAccount201JSONResponse(toAccount(x)), nil
}

func (a *api) SetAccountBalance(ctx context.Context, r gen.SetAccountBalanceRequestObject) (gen.SetAccountBalanceResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	x, err := a.Accounts.SetBalance(ctx, userFrom(ctx).ID, r.Id, r.Body.Amount, r.Body.Date)
	if err != nil {
		return nil, err
	}
	return gen.SetAccountBalance200JSONResponse(toAccount(x)), nil
}

func (a *api) CreateTransaction(ctx context.Context, r gen.CreateTransactionRequestObject) (gen.CreateTransactionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	b := r.Body
	t, err := a.Accounts.AddTransaction(ctx, userFrom(ctx).ID, b.AccountId, account.Entry{
		BookingDate: b.BookingDate, Amount: b.Amount, CounterpartyName: b.CounterpartyName, Purpose: b.Purpose,
	})
	if err != nil {
		return nil, err
	}
	return gen.CreateTransaction201JSONResponse(toTransaction(t)), nil
}

func (a *api) UpdateTransaction(ctx context.Context, r gen.UpdateTransactionRequestObject) (gen.UpdateTransactionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	b := r.Body
	t, err := a.Accounts.ChangeTransaction(ctx, userFrom(ctx).ID, r.Id, account.Entry{
		BookingDate: b.BookingDate, Amount: b.Amount, CounterpartyName: b.CounterpartyName, Purpose: b.Purpose,
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateTransaction200JSONResponse(toTransaction(t)), nil
}

func (a *api) DeleteTransaction(ctx context.Context, r gen.DeleteTransactionRequestObject) (gen.DeleteTransactionResponseObject, error) {
	if err := a.Accounts.RemoveTransaction(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteTransaction204Response{}, nil
}

// limited refuses a person who calls too often.
func (a *api) limited(limiter *auth.Limiter, userID uuid.UUID) error {
	if ok, retry := limiter.Allow(userID.String()); !ok {
		at := a.Now().Add(retry)
		return &fault.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", RetryAt: &at}
	}
	return nil
}

// badUpload keeps the error of a body that is too large and hides every other one, which can quote
// the request.
func badUpload(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return fault.TooLarge
	}
	return fault.Invalid
}

// readUpload reads the parts of a multipart body into memory. The file is never written to disk.
func readUpload(body *multipart.Reader) (statement.Upload, error) {
	var up statement.Upload
	if body == nil {
		return up, fault.Invalid
	}
	seen := map[string]bool{}
	for {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return up, badUpload(err)
		}
		name := part.FormName()
		limit := maxFieldBytes
		if name == "file" {
			limit = importer.MaxBytes
		}
		data, err := io.ReadAll(io.LimitReader(part, int64(limit)+1))
		if err != nil {
			return up, badUpload(err)
		}
		if len(data) > limit {
			return up, fault.TooLarge
		}
		if seen[name] {
			return up, fault.Invalid
		}
		seen[name] = true
		switch name {
		case "file":
			up.Data = data
		case "mapping":
			up.Mapping = &importer.Mapping{}
			decoder := json.NewDecoder(strings.NewReader(string(data)))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(up.Mapping); err != nil {
				return up, fault.Invalid
			}
		case "digest":
			up.Digest = string(data)
		case "include":
			if err := json.Unmarshal(data, &up.Include); err != nil || len(up.Include) > importer.MaxRows {
				return up, fault.Invalid
			}
		case "keep_mapping":
			up.KeepMapping = string(data) == "true"
		default:
			return up, fault.Invalid
		}
	}
	if !seen["file"] {
		return up, fault.Invalid
	}
	return up, nil
}

func toMapping(m *importer.Mapping) *gen.CsvMapping {
	if m == nil {
		return nil
	}
	out := &gen.CsvMapping{
		Delimiter: optional(m.Delimiter), DateFormat: optional(m.DateFormat), DecimalSeparator: optional(m.DecimalSeparator),
		BookingDate: optional(m.BookingDate), ValueDate: optional(m.ValueDate), Amount: optional(m.Amount),
		Direction: optional(m.Direction), Debit: optional(m.Debit), Credit: optional(m.Credit), Currency: optional(m.Currency),
		CounterpartyName: optional(m.CounterpartyName), CounterpartyIban: optional(m.CounterpartyIBAN), Purpose: optional(m.Purpose),
	}
	if m.HeaderLine != 0 {
		out.HeaderLine = &m.HeaderLine
	}
	return out
}

func toImportRow(r importer.Row) gen.ImportRow {
	return gen.ImportRow{
		Row: r.Number, BookingDate: r.BookingDate, ValueDate: optional(r.ValueDate), Amount: r.Amount, Currency: r.Currency,
		CounterpartyName: r.CounterpartyName, CounterpartyIban: r.CounterpartyIBAN, Purpose: r.Purpose,
	}
}

func toStored(r sqlcgen.ListComparableTransactionsRow) gen.ImportStoredRow {
	return gen.ImportStoredRow{
		Id: r.ID, BookingDate: r.BookingDate, Amount: r.Amount, Currency: r.Currency,
		CounterpartyName: r.CounterpartyName, Purpose: r.Purpose, Source: gen.TransactionSource(r.Source),
	}
}

func (a *api) PreviewImport(ctx context.Context, r gen.PreviewImportRequestObject) (gen.PreviewImportResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.upload, id); err != nil {
		return nil, err
	}
	up, err := readUpload(r.Body)
	if err != nil {
		return nil, err
	}
	p, err := a.Statements.Preview(ctx, id, r.Id, up)
	if err != nil {
		return nil, err
	}
	out := gen.PreviewImport200JSONResponse{
		Format: gen.ImportFormat(p.File.Format), Columns: p.File.Columns, Mapping: toMapping(p.File.Mapping),
		MappingComplete: p.File.Complete, Digest: p.Digest,
		Counts: gen.ImportCounts{New: p.New, Known: p.Known, Doubtful: p.Doubtful, Unreadable: len(p.File.Unreadable)},
		Sample: []gen.ImportRow{}, Doubtful: []gen.ImportDoubt{}, Unreadable: []gen.ImportUnreadableRow{},
	}
	for _, x := range p.Sample {
		out.Sample = append(out.Sample, toImportRow(x))
	}
	for _, x := range p.Doubts {
		out.Doubtful = append(out.Doubtful, gen.ImportDoubt{Row: toImportRow(x.Row), Stored: toStored(x.Stored)})
	}
	for _, x := range p.Unreadable {
		out.Unreadable = append(out.Unreadable, gen.ImportUnreadableRow{Line: x.Line, Field: x.Field})
	}
	return out, nil
}

func (a *api) CreateImport(ctx context.Context, r gen.CreateImportRequestObject) (gen.CreateImportResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.upload, id); err != nil {
		return nil, err
	}
	up, err := readUpload(r.Body)
	if err != nil {
		return nil, err
	}
	result, err := a.Statements.Import(ctx, id, r.Id, up)
	if err != nil {
		return nil, err
	}
	return gen.CreateImport201JSONResponse{ImportId: result.ImportID, Inserted: result.Inserted}, nil
}

func (a *api) ListImports(ctx context.Context, r gen.ListImportsRequestObject) (gen.ListImportsResponseObject, error) {
	rows, err := a.Statements.List(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(i sqlcgen.ListImportsRow) uuid.UUID { return i.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListImports200JSONResponse{Items: []gen.Import{}, NextCursor: next}
	for _, i := range rows {
		out.Items = append(out.Items, gen.Import{
			Id: i.ID, CreatedAt: i.CreatedAt, Format: gen.ImportFormat(i.Format), Inserted: int(i.Inserted),
			FirstDate: optional(i.FirstDate), LastDate: optional(i.LastDate),
		})
	}
	return out, nil
}

func (a *api) UndoImport(ctx context.Context, r gen.UndoImportRequestObject) (gen.UndoImportResponseObject, error) {
	if err := a.Statements.Undo(ctx, userFrom(ctx).ID, r.Id, r.ImportId); err != nil {
		return nil, err
	}
	return gen.UndoImport204Response{}, nil
}
