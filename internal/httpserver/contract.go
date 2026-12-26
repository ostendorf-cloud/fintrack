// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

// compute admits a request that computes from all transactions of a person: it counts against the
// rate limit and then waits for a turn of the person. The caller takes it before any transaction
// and calls leave when the computation is done.
func (a *api) compute(ctx context.Context, userID uuid.UUID) (leave func(), err error) {
	if err := a.limited(a.limits.contract, userID); err != nil {
		return nil, err
	}
	return a.turn(ctx, a.limits.computing, userID)
}

// turn waits for a turn of the person at the gate, and refuses when too many requests wait already.
// The caller takes it before any transaction and calls leave when it is done.
func (a *api) turn(ctx context.Context, gate *auth.Gate, userID uuid.UUID) (leave func(), err error) {
	leave, err = gate.Enter(ctx, userID.String())
	if errors.Is(err, auth.ErrBusy) {
		at := a.Now().Add(time.Second)
		return nil, &fault.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", RetryAt: &at}
	}
	return leave, err
}

// contractDay is a day as text, or nil for the zero time.
func contractDay(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	return optional(t.Format(time.DateOnly))
}

func optionalNumber(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func toContract(s contract.State) gen.Contract {
	return gen.Contract{
		Id: s.ID, SpaceId: s.SpaceID, AccountId: s.AccountID, Name: s.Name, Amount: s.Amount, MyAmount: s.MyAmount(),
		Currency: s.Currency, Interval: gen.ContractInterval(s.Interval), NextDueOn: s.NextDue().Format(time.DateOnly),
		NoticeCount: optionalNumber(s.NoticeCount), NoticeUnit: (*gen.NoticeUnit)(optional(string(s.NoticeUnit))),
		EndsOn: contractDay(s.Ends), RenewalMonths: optionalNumber(s.RenewalMonths), PriceNote: s.PriceNote,
		Saving: s.Saving, CounterpartyName: s.Party.Name, CounterpartyIban: s.Party.IBAN,
		LastChargeOn: contractDay(s.LastCharge), CancelBy: contractDay(s.CancelBy), Ended: s.Ended,
	}
}

// contractTerms reads the input. The service checks the values.
func contractTerms(b *gen.ContractInput) (contract.Terms, error) {
	if b == nil {
		return contract.Terms{}, fault.Invalid
	}
	t := contract.Terms{
		AccountID: b.AccountId, Name: b.Name, Amount: b.Amount, Currency: b.Currency,
		Interval: contract.Interval(b.Interval), PriceNote: b.PriceNote, Saving: b.Saving,
		Party: contract.Party{Name: b.CounterpartyName, IBAN: b.CounterpartyIban},
	}
	var err error
	if t.Due, err = time.Parse(time.DateOnly, b.NextDueOn); err != nil {
		return t, fault.Invalid
	}
	if b.EndsOn != nil {
		if t.Ends, err = time.Parse(time.DateOnly, *b.EndsOn); err != nil {
			return t, fault.Invalid
		}
	}
	// A number that is present is never zero, which stands for absent.
	for _, n := range []*int{b.NoticeCount, b.RenewalMonths} {
		if n != nil && *n == 0 {
			return t, fault.Invalid
		}
	}
	if b.NoticeCount != nil {
		t.NoticeCount = *b.NoticeCount
	}
	if b.NoticeUnit != nil {
		t.NoticeUnit = contract.NoticeUnit(*b.NoticeUnit)
	}
	if b.RenewalMonths != nil {
		t.RenewalMonths = *b.RenewalMonths
	}
	return t, nil
}

func (a *api) ListContracts(ctx context.Context, r gen.ListContractsRequestObject) (gen.ListContractsResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	rows, err := a.Contracts.List(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(x contract.State) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListContracts200JSONResponse{Items: []gen.Contract{}, NextCursor: next}
	for _, x := range rows {
		out.Items = append(out.Items, toContract(x))
	}
	return out, nil
}

func (a *api) CreateContract(ctx context.Context, r gen.CreateContractRequestObject) (gen.CreateContractResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	terms, err := contractTerms(r.Body)
	if err != nil {
		return nil, err
	}
	x, err := a.Contracts.Create(ctx, userFrom(ctx).ID, terms)
	if err != nil {
		return nil, err
	}
	return gen.CreateContract201JSONResponse(toContract(x)), nil
}

func (a *api) UpdateContract(ctx context.Context, r gen.UpdateContractRequestObject) (gen.UpdateContractResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	terms, err := contractTerms(r.Body)
	if err != nil {
		return nil, err
	}
	x, err := a.Contracts.Update(ctx, userFrom(ctx).ID, r.Id, terms)
	if err != nil {
		return nil, err
	}
	return gen.UpdateContract200JSONResponse(toContract(x)), nil
}

func (a *api) DeleteContract(ctx context.Context, r gen.DeleteContractRequestObject) (gen.DeleteContractResponseObject, error) {
	if err := a.Contracts.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteContract204Response{}, nil
}

func (a *api) ListContractSuggestions(ctx context.Context, r gen.ListContractSuggestionsRequestObject) (gen.ListContractSuggestionsResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	rows, err := a.Contracts.Suggestions(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(x contract.Suggestion) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListContractSuggestions200JSONResponse{Items: []gen.ContractSuggestion{}, NextCursor: next}
	for _, x := range rows {
		out.Items = append(out.Items, gen.ContractSuggestion{
			Id: x.ID, SpaceId: x.SpaceID, AccountId: x.AccountID, Name: x.Name,
			CounterpartyName: x.Party.Name, CounterpartyIban: x.Party.IBAN, Amount: x.Amount, Currency: x.Currency,
			Interval: gen.ContractInterval(x.Interval), Charges: x.Charges, LastChargeOn: x.LastCharge.Format(time.DateOnly),
			NextDueOn: x.NextDue.Format(time.DateOnly), Unconfirmed: x.Unconfirmed, Saving: x.Saving,
		})
	}
	return out, nil
}

func (a *api) RejectContractSuggestion(ctx context.Context, r gen.RejectContractSuggestionRequestObject) (gen.RejectContractSuggestionResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	if err := a.Contracts.Reject(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.RejectContractSuggestion204Response{}, nil
}

func (a *api) ListContractRejections(ctx context.Context, r gen.ListContractRejectionsRequestObject) (gen.ListContractRejectionsResponseObject, error) {
	rows, err := a.Contracts.Rejections(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(x contract.Rejection) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListContractRejections200JSONResponse{Items: []gen.ContractRejection{}, NextCursor: next}
	for _, x := range rows {
		out.Items = append(out.Items, gen.ContractRejection{
			Id: x.ID, SpaceId: x.SpaceID, AccountId: x.AccountID, CounterpartyName: x.Party.Name, CounterpartyIban: x.Party.IBAN,
			Amount: x.Amount, Currency: x.Currency, Interval: gen.ContractInterval(x.Interval),
			LastChargeOn: x.LastCharge.Format(time.DateOnly),
		})
	}
	return out, nil
}

func (a *api) DeleteContractRejection(ctx context.Context, r gen.DeleteContractRejectionRequestObject) (gen.DeleteContractRejectionResponseObject, error) {
	if err := a.Contracts.Restore(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteContractRejection204Response{}, nil
}

func (a *api) GetContractSummary(ctx context.Context, r gen.GetContractSummaryRequestObject) (gen.GetContractSummaryResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	s, err := a.Contracts.Summary(ctx, userFrom(ctx).ID, contract.Scope(r.Params.Scope))
	if err != nil {
		return nil, err
	}
	out := gen.GetContractSummary200JSONResponse{
		Until: s.Until.Format(time.DateOnly), Totals: []gen.ContractTotal{}, Expected: []gen.ContractExpected{},
	}
	for _, t := range s.Totals {
		out.Totals = append(out.Totals, gen.ContractTotal{
			Currency: t.Currency, FixedPerMonth: t.FixedPerMonth, FixedPerYear: t.FixedPerYear,
			SavingPerMonth: t.SavingPerMonth, SavingPerYear: t.SavingPerYear, Expected: t.Expected,
		})
	}
	for _, x := range s.Expected {
		out.Expected = append(out.Expected, gen.ContractExpected{
			ContractId: x.ContractID, Name: x.Name, DueOn: x.Due.Format(time.DateOnly), Amount: x.Amount,
			Currency: x.Currency, Saving: x.Saving,
		})
	}
	return out, nil
}
