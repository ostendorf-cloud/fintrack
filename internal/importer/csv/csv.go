// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package csv reads a transaction list in CSV into the neutral types.
//
// The first row is the header. The delimiter is a comma or a semicolon,
// whichever the header uses. Column names are case insensitive. Required
// columns are booking_date, amount and currency. Optional ones are
// value_date, creditor, debtor, remittance, bank_code, status and
// external_id. Dates are YYYY-MM-DD or DD.MM.YYYY. An amount uses a dot or a
// comma as decimal separator.
//
// A row without external_id gets a stable id derived from its content and
// from how often the same content occurred before it in the file, so a second
// import of the same file books nothing twice.
package csv

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

// aliases maps a header name to its canonical column.
var aliases = map[string]string{
	"booking_date": "booking_date", "date": "booking_date", "booking": "booking_date",
	"value_date": "value_date", "valuta": "value_date",
	"amount":   "amount",
	"currency": "currency",
	"creditor": "creditor", "payee": "creditor", "recipient": "creditor",
	"debtor": "debtor", "payer": "debtor",
	"remittance": "remittance", "purpose": "remittance", "description": "remittance", "memo": "remittance",
	"bank_code": "bank_code", "bic": "bank_code",
	"status":      "status",
	"external_id": "external_id", "id": "external_id", "reference": "external_id",
}

var required = []string{"booking_date", "amount", "currency"}

// Parse reads one CSV file. The statement names no account.
func Parse(r io.Reader) (provider.Statement, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return provider.Statement{}, fmt.Errorf("read csv: %w", err)
	}

	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(bytes.TrimSpace(data)) == 0 {
		return provider.Statement{}, fmt.Errorf("%w: the file is empty", provider.ErrInvalidFile)
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = delimiter(data)
	reader.TrimLeadingSpace = true

	header, err := reader.Read()
	if err != nil {
		return provider.Statement{}, fmt.Errorf("%w: read header: %w", provider.ErrInvalidFile, err)
	}

	columns, err := mapHeader(header)
	if err != nil {
		return provider.Statement{}, err
	}

	var (
		stmt    provider.Statement
		seen    = map[string]int{}
		rawKeys = make([]string, len(header))
	)

	for i, h := range header {
		rawKeys[i] = strings.TrimSpace(h)
	}

	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return provider.Statement{}, fmt.Errorf("%w: %w", provider.ErrInvalidFile, err)
		}

		line, _ := reader.FieldPos(0)

		tx, err := parseRecord(record, columns, rawKeys)
		if err != nil {
			return provider.Statement{}, fmt.Errorf("%w: line %d: %w", provider.ErrInvalidFile, line, err)
		}

		if tx.ExternalID == "" {
			base := contentHash(tx)
			seen[base]++
			tx.ExternalID = fmt.Sprintf("csv-%s-%d", base[:24], seen[base])
		}

		stmt.Transactions = append(stmt.Transactions, tx)
	}

	return stmt, nil
}

// delimiter picks the separator that the header line uses more often.
func delimiter(data []byte) rune {
	line, _, _ := bytes.Cut(data, []byte("\n"))
	if bytes.Count(line, []byte(";")) > bytes.Count(line, []byte(",")) {
		return ';'
	}

	return ','
}

// mapHeader returns the index of each canonical column.
func mapHeader(header []string) (map[string]int, error) {
	columns := map[string]int{}

	for i, h := range header {
		key := strings.ToLower(strings.TrimSpace(h))
		key = strings.NewReplacer(" ", "_", "-", "_").Replace(key)

		canonical, ok := aliases[key]
		if !ok {
			continue
		}

		if _, dup := columns[canonical]; dup {
			return nil, fmt.Errorf("%w: column %q appears twice", provider.ErrInvalidFile, canonical)
		}

		columns[canonical] = i
	}

	for _, name := range required {
		if _, ok := columns[name]; !ok {
			return nil, fmt.Errorf("%w: the header has no %s column", provider.ErrInvalidFile, name)
		}
	}

	return columns, nil
}

func parseRecord(record []string, columns map[string]int, rawKeys []string) (provider.Transaction, error) {
	get := func(name string) string {
		i, ok := columns[name]
		if !ok || i >= len(record) {
			return ""
		}

		return strings.TrimSpace(record[i])
	}

	booking, err := parseDate(get("booking_date"))
	if err != nil {
		return provider.Transaction{}, fmt.Errorf("booking_date: %w", err)
	}

	var value time.Time

	if v := get("value_date"); v != "" {
		if value, err = parseDate(v); err != nil {
			return provider.Transaction{}, fmt.Errorf("value_date: %w", err)
		}
	}

	amount, err := parseAmount(get("amount"))
	if err != nil {
		return provider.Transaction{}, fmt.Errorf("amount: %w", err)
	}

	currency := strings.ToUpper(get("currency"))
	if len(currency) != 3 || strings.Trim(currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return provider.Transaction{}, errors.New("currency: want a three letter ISO code")
	}

	status := provider.Booked

	switch strings.ToLower(get("status")) {
	case "", "booked":
	case "pending":
		status = provider.Pending
	default:
		return provider.Transaction{}, errors.New("status: want booked or pending")
	}

	raw := make(map[string]string, len(record))

	for i, v := range record {
		if i < len(rawKeys) && rawKeys[i] != "" {
			raw[rawKeys[i]] = v
		}
	}

	payload, err := json.Marshal(raw)
	if err != nil {
		return provider.Transaction{}, fmt.Errorf("keep payload: %w", err)
	}

	return provider.Transaction{
		ExternalID:  get("external_id"),
		Status:      status,
		Amount:      amount,
		Currency:    currency,
		Creditor:    get("creditor"),
		Debtor:      get("debtor"),
		Remittance:  get("remittance"),
		BankCode:    get("bank_code"),
		BookingDate: booking,
		ValueDate:   value,
		Raw:         payload,
	}, nil
}

func parseDate(s string) (time.Time, error) {
	for _, layout := range []string{"2006-01-02", "02.01.2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}

	return time.Time{}, fmt.Errorf("%q is not YYYY-MM-DD or DD.MM.YYYY", s)
}

// parseAmount accepts "1234.56", "1234,56", "1.234,56" and "1,234.56". The
// separator that comes last is the decimal one.
func parseAmount(s string) (money.Decimal, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")

	if strings.LastIndex(s, ",") > strings.LastIndex(s, ".") {
		s = strings.ReplaceAll(s, ".", "")
		s = strings.Replace(s, ",", ".", 1)
	} else {
		s = strings.ReplaceAll(s, ",", "")
	}

	d, err := money.Parse(s)
	if err != nil {
		return money.Decimal{}, errors.New("not a decimal number")
	}

	return d, nil
}

func contentHash(tx provider.Transaction) string {
	h := sha256.New()

	for _, part := range []string{
		tx.BookingDate.Format("2006-01-02"), tx.ValueDate.Format("2006-01-02"), tx.Amount.String(), tx.Currency,
		tx.Creditor, tx.Debtor, tx.Remittance,
	} {
		_, _ = h.Write([]byte(part)) // a hash write never fails
		_, _ = h.Write([]byte{0})
	}

	return hex.EncodeToString(h.Sum(nil))
}
