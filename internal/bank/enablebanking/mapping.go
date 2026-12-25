// SPDX-License-Identifier: Elastic-2.0

package enablebanking

import (
	"errors"
	"regexp"
	"strings"
	"time"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/fintrack/internal/bank"
)

var (
	amountPattern   = regexp.MustCompile(`^-?[0-9]{1,15}(\.[0-9]{1,4})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// signed sets the sign of a valid amount. Zero carries none.
func signed(amount string, negative bool) string {
	amount = strings.TrimPrefix(amount, "-")
	if negative && strings.Trim(amount, "0.") != "" {
		return "-" + amount
	}

	return amount
}

func mapAccount(a eb.AccountResource) bank.Account {
	name := a.Name
	if name == "" {
		name = a.Product
	}
	if name == "" {
		name = a.Details
	}

	// XXX is the code for no currency. Failing here would lose a session whose code is spent.
	currency := strings.ToUpper(a.Currency)
	if !currencyPattern.MatchString(currency) {
		currency = "XXX"
	}

	kind := bank.KindOther
	switch a.CashAccountType {
	case "CACC":
		kind = bank.KindCurrent
	case "SVGS":
		kind = bank.KindSavings
	case "CARD":
		kind = bank.KindCard
	case "LOAN":
		kind = bank.KindLoan
	}

	return bank.Account{
		UID:                a.UID,
		IdentificationHash: a.IdentificationHash,
		IBAN:               a.AccountID.IBAN,
		Name:               name,
		Currency:           currency,
		Kind:               kind,
	}
}

// mapPage maps one page. Canceled, rejected, scheduled and unknown entries moved no money and are
// left out, as are booked entries before from. A pending entry that cannot be mapped is left out
// too, since it counts for nothing yet.
func mapPage(in []eb.Transaction, from string) ([]bank.Transaction, error) {
	out := make([]bank.Transaction, 0, len(in))
	for _, t := range in {
		booked := t.IsBooked()
		if !booked && !t.IsPending() && t.Status != eb.TransactionStatusHold {
			continue
		}

		row, err := mapTransaction(t)
		if err != nil {
			if booked {
				return nil, err
			}

			continue
		}

		if booked && from != "" && row.BookingDate < from {
			continue
		}

		row.Booked = booked
		out = append(out, row)
	}

	return out, nil
}

func formatDate(d time.Time) string {
	if d.IsZero() {
		return ""
	}

	return d.Format(time.DateOnly)
}

// mapTransaction maps one entry. Its errors hold nothing of the entry.
func mapTransaction(t eb.Transaction) (bank.Transaction, error) {
	booking := formatDate(t.BookingDate)
	if booking == "" {
		booking = formatDate(t.ValueDate)
	}
	if booking == "" {
		booking = formatDate(t.TransactionDate)
	}
	if booking == "" {
		return bank.Transaction{}, errors.New("enablebanking: get transactions: an entry has no date")
	}

	if !amountPattern.MatchString(t.Amount.Value) || !currencyPattern.MatchString(t.Amount.Currency) {
		return bank.Transaction{}, errors.New("enablebanking: get transactions: an entry has an invalid amount")
	}

	row := bank.Transaction{
		Reference:            t.EntryReference,
		BookingDate:          booking,
		ValueDate:            formatDate(t.ValueDate),
		Currency:             t.Amount.Currency,
		Purpose:              strings.Join(t.RemittanceInformation, " "),
		BankCode:             t.BankTransactionCode.Code,
		MerchantCategoryCode: t.MerchantCategoryCode,
		Raw:                  t.Raw,
	}

	// The indicator alone gives the direction.
	switch t.CreditDebitIndicator {
	case eb.CreditDebitDebit:
		row.Amount = signed(t.Amount.Value, true)
		row.CounterpartyName, row.CounterpartyIBAN = t.Creditor.Name, t.CreditorAccount.IBAN
	case eb.CreditDebitCredit:
		row.Amount = signed(t.Amount.Value, false)
		row.CounterpartyName, row.CounterpartyIBAN = t.Debtor.Name, t.DebtorAccount.IBAN
	default:
		return bank.Transaction{}, errors.New("enablebanking: get transactions: an entry has no direction")
	}

	return row, nil
}
