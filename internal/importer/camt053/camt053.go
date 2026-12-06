// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package camt053 reads an ISO 20022 bank to customer statement
// (camt.053, any version) into the neutral types.
//
// Element names are matched without their namespace, so every version of the
// message parses. A file with several statements yields the first account and
// the entries of all statements for that account. A file that mixes accounts
// is rejected.
package camt053

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

type document struct {
	Statements []statement `xml:"BkToCstmrStmt>Stmt"`
}

type statement struct {
	Account  account   `xml:"Acct"`
	Balances []balance `xml:"Bal"`
	Entries  []entry   `xml:"Ntry"`
}

type account struct {
	IBAN     string `xml:"Id>IBAN"`
	Other    string `xml:"Id>Othr>Id"`
	Currency string `xml:"Ccy"`
	Name     string `xml:"Nm"`
}

type amount struct {
	Value    string `xml:",chardata"`
	Currency string `xml:"Ccy,attr"`
}

type balance struct {
	Code      string `xml:"Tp>CdOrPrtry>Cd"`
	Amount    amount `xml:"Amt"`
	Indicator string `xml:"CdtDbtInd"`
	Date      string `xml:"Dt>Dt"`
	DateTime  string `xml:"Dt>DtTm"`
}

type entry struct {
	Amount     amount `xml:"Amt"`
	Indicator  string `xml:"CdtDbtInd"`
	Reversal   string `xml:"RvslInd"`
	Status     status `xml:"Sts"`
	Booking    string `xml:"BookgDt>Dt"`
	BookingDT  string `xml:"BookgDt>DtTm"`
	Value      string `xml:"ValDt>Dt"`
	ValueDT    string `xml:"ValDt>DtTm"`
	ServicerID string `xml:"AcctSvcrRef"`
	EntryRef   string `xml:"NtryRef"`
	Details    []tx   `xml:"NtryDtls>TxDtls"`
	Info       string `xml:"AddtlNtryInf"`
	Inner      string `xml:",innerxml"`
}

// status is a plain code in the older versions and a Cd child in the newer.
type status struct {
	Text string `xml:",chardata"`
	Code string `xml:"Cd"`
}

func (s status) value() string {
	if c := strings.TrimSpace(s.Code); c != "" {
		return strings.ToUpper(c)
	}

	return strings.ToUpper(strings.TrimSpace(s.Text))
}

type tx struct {
	EndToEnd   string   `xml:"Refs>EndToEndId"`
	Creditor   string   `xml:"RltdPties>Cdtr>Nm"`
	CreditorP  string   `xml:"RltdPties>Cdtr>Pty>Nm"`
	Debtor     string   `xml:"RltdPties>Dbtr>Nm"`
	DebtorP    string   `xml:"RltdPties>Dbtr>Pty>Nm"`
	Remittance []string `xml:"RmtInf>Ustrd"`
	BIC        string   `xml:"RltdAgts>CdtrAgt>FinInstnId>BICFI"`
	BICDebtor  string   `xml:"RltdAgts>DbtrAgt>FinInstnId>BICFI"`
}

// Parse reads one camt.053 file.
func Parse(r io.Reader) (provider.Statement, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return provider.Statement{}, fmt.Errorf("read camt.053: %w", err)
	}

	if !utf8.Valid(data) {
		return provider.Statement{}, fmt.Errorf("%w: the file is not valid UTF-8", provider.ErrInvalidFile)
	}

	if bytes.IndexByte(data, 0) >= 0 {
		return provider.Statement{}, fmt.Errorf("%w: the file contains a NUL byte", provider.ErrInvalidFile)
	}

	var doc document

	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true

	if err := dec.Decode(&doc); err != nil {
		return provider.Statement{}, fmt.Errorf("%w: %w", provider.ErrInvalidFile, err)
	}

	if len(doc.Statements) == 0 {
		return provider.Statement{}, fmt.Errorf("%w: the file has no statement", provider.ErrInvalidFile)
	}

	var (
		out  provider.Statement
		seen = map[string]int{}
	)

	for i, st := range doc.Statements {
		id := firstNonEmpty(strings.TrimSpace(st.Account.IBAN), strings.TrimSpace(st.Account.Other))
		if id == "" {
			return provider.Statement{}, fmt.Errorf("%w: statement %d names no account", provider.ErrInvalidFile, i+1)
		}

		if out.Account == nil {
			out.Account = &provider.Account{
				ExternalID: id,
				Name:       firstNonEmpty(strings.TrimSpace(st.Account.Name), id),
				Currency:   strings.ToUpper(strings.TrimSpace(st.Account.Currency)),
				Kind:       provider.Checking,
			}
		} else if out.Account.ExternalID != id {
			return provider.Statement{}, fmt.Errorf("%w: the file mixes several accounts", provider.ErrInvalidFile)
		}

		for _, b := range st.Balances {
			if strings.ToUpper(strings.TrimSpace(b.Code)) != "CLBD" {
				continue
			}

			bal, err := convertBalance(b)
			if err != nil {
				return provider.Statement{}, fmt.Errorf("%w: closing balance: %w", provider.ErrInvalidFile, err)
			}

			out.Balances = append(out.Balances, bal)
		}

		for j, e := range st.Entries {
			t, err := convertEntry(e)
			if err != nil {
				return provider.Statement{}, fmt.Errorf("%w: statement %d entry %d: %w", provider.ErrInvalidFile, i+1, j+1, err)
			}

			base := t.ExternalID
			seen[base]++

			if seen[base] > 1 {
				t.ExternalID = fmt.Sprintf("%s-%d", base, seen[base])
			}

			out.Transactions = append(out.Transactions, t)
		}
	}

	if out.Account.Currency == "" && len(out.Transactions) > 0 {
		out.Account.Currency = out.Transactions[0].Currency
	}

	if out.Account.Currency == "" {
		return provider.Statement{}, fmt.Errorf("%w: the statement names no currency and has no entries", provider.ErrInvalidFile)
	}

	return out, nil
}

func convertBalance(b balance) (provider.Balance, error) {
	value, err := parseAmount(b.Amount, b.Indicator)
	if err != nil {
		return provider.Balance{}, err
	}

	day, err := parseDate(firstNonEmpty(b.Date, b.DateTime))
	if err != nil {
		return provider.Balance{}, err
	}

	return provider.Balance{Amount: value, Currency: strings.ToUpper(b.Amount.Currency), AsOf: day}, nil
}

func convertEntry(e entry) (provider.Transaction, error) {
	value, err := parseAmount(e.Amount, e.Indicator)
	if err != nil {
		return provider.Transaction{}, err
	}

	// A reversal keeps the sign of its own credit debit indicator. The
	// indicator already tells the direction of the money that moves, so a
	// reversal of a debit arrives as CRDT with RvslInd true and books a plus.
	// Sources: ISO 20022 change request CR0023 (CRDT with RvslInd true means
	// the original operation was a debit, DBIT with RvslInd true a credit), as
	// quoted in a web search result since iso20022.org answered 403, and the
	// ex_iso20022 camt.053 entry documentation on hex.pm ("the credit_debit
	// indicator already reflects the net effect of the reversal"). The raw
	// entry keeps RvslInd.
	booking, err := parseDate(firstNonEmpty(e.Booking, e.BookingDT))
	if err != nil {
		return provider.Transaction{}, fmt.Errorf("booking date: %w", err)
	}

	var valueDate time.Time

	if v := firstNonEmpty(e.Value, e.ValueDT); v != "" {
		if valueDate, err = parseDate(v); err != nil {
			return provider.Transaction{}, fmt.Errorf("value date: %w", err)
		}
	}

	st := provider.Booked

	switch e.Status.value() {
	case "", "BOOK", "BOOKED":
	case "PDNG", "PENDING":
		st = provider.Pending
	default:
		// INFO and further codes are no booking.
		return provider.Transaction{}, fmt.Errorf("unsupported status %q", e.Status.value())
	}

	var creditor, debtor, bic string

	var remittance []string

	for _, d := range e.Details {
		creditor = firstNonEmpty(creditor, strings.TrimSpace(d.Creditor), strings.TrimSpace(d.CreditorP))
		debtor = firstNonEmpty(debtor, strings.TrimSpace(d.Debtor), strings.TrimSpace(d.DebtorP))

		if value.Sign() < 0 {
			bic = firstNonEmpty(bic, strings.TrimSpace(d.BIC))
		} else {
			bic = firstNonEmpty(bic, strings.TrimSpace(d.BICDebtor))
		}

		for _, line := range d.Remittance {
			if line = strings.TrimSpace(line); line != "" {
				remittance = append(remittance, line)
			}
		}
	}

	text := strings.Join(remittance, " ")
	if text == "" {
		text = strings.TrimSpace(e.Info)
	}

	id := firstNonEmpty(strings.TrimSpace(e.ServicerID), strings.TrimSpace(e.EntryRef))
	if id == "" {
		sum := sha256.Sum256([]byte(strings.Join([]string{
			booking.Format("2006-01-02"), value.String(), strings.ToUpper(e.Amount.Currency), creditor, debtor, text,
		}, "\x00")))
		id = "camt-" + hex.EncodeToString(sum[:12])
	}

	raw, err := json.Marshal(map[string]string{"format": "camt.053", "entry": e.Inner})
	if err != nil {
		return provider.Transaction{}, fmt.Errorf("keep payload: %w", err)
	}

	return provider.Transaction{
		ExternalID:  id,
		Status:      st,
		Amount:      value,
		Currency:    strings.ToUpper(strings.TrimSpace(e.Amount.Currency)),
		Creditor:    creditor,
		Debtor:      debtor,
		Remittance:  text,
		BankCode:    bic,
		BookingDate: booking,
		ValueDate:   valueDate,
		Raw:         raw,
	}, nil
}

// parseAmount applies the credit or debit indicator to the unsigned amount.
func parseAmount(a amount, indicator string) (money.Decimal, error) {
	text := strings.TrimSpace(a.Value)

	// ISO 20022 amounts are unsigned, the indicator carries the direction.
	// A sign would silently turn a debit into a credit.
	if strings.HasPrefix(text, "-") || strings.HasPrefix(text, "+") {
		return money.Decimal{}, fmt.Errorf("amount %q is signed, want an unsigned amount", text)
	}

	d, err := money.Parse(text)
	if err != nil {
		return money.Decimal{}, fmt.Errorf("amount %q: %w", text, err)
	}

	if len(strings.TrimSpace(a.Currency)) != 3 {
		return money.Decimal{}, errors.New("amount without a currency")
	}

	switch strings.ToUpper(strings.TrimSpace(indicator)) {
	case "CRDT":
		return d, nil
	case "DBIT":
		return d.Neg(), nil
	default:
		return money.Decimal{}, fmt.Errorf("credit debit indicator %q", indicator)
	}
}

// parseDate takes a date or the date part of a date time.
func parseDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		s = s[:10]
	}

	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("date %q: %w", s, err)
	}

	return t, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}
