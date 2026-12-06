// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package csv reads a transaction list in CSV into the neutral types.
//
// The first row is the header. The delimiter is a comma or a semicolon,
// whichever the header uses. Column names are case insensitive. Required
// columns are booking_date, amount and currency. Optional ones are
// value_date, creditor, debtor, remittance, bank_code, status and
// external_id. Dates are YYYY-MM-DD or DD.MM.YYYY.
//
// The file must be valid UTF-8 without NUL bytes. A file in another encoding
// is rejected, never guessed.
//
// An amount uses a dot or a comma as decimal separator. The other one may
// group thousands. The separator is chosen once per file from the whole
// amount column. A value with both separators names it (the last one is the
// decimal), a value with one separator and one to two or four and more digits
// behind it names it, and a separator that repeats ("1.234.567") groups
// thousands. A value with a single separator followed by exactly three digits
// ("1.234", "-1,500") is ambiguous. It takes the separator of the file. When
// no other value names one, the file is rejected with a row error. Values that
// name different decimal separators reject the file too.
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
	"unicode/utf8"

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

	if !utf8.Valid(data) {
		return provider.Statement{}, fmt.Errorf("%w: the file is not valid UTF-8", provider.ErrInvalidFile)
	}

	if bytes.IndexByte(data, 0) >= 0 {
		return provider.Statement{}, fmt.Errorf("%w: the file contains a NUL byte", provider.ErrInvalidFile)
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
		rows    []row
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
		rows = append(rows, row{line: line, fields: record})
	}

	decimal, err := fileDecimal(rows, columns["amount"])
	if err != nil {
		return provider.Statement{}, fmt.Errorf("%w: %w", provider.ErrInvalidFile, err)
	}

	for _, rw := range rows {
		tx, err := parseRecord(rw.fields, columns, rawKeys, decimal)
		if err != nil {
			return provider.Statement{}, fmt.Errorf("%w: line %d: %w", provider.ErrInvalidFile, rw.line, err)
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

// row is one data record with the line it starts on.
type row struct {
	line   int
	fields []string
}

func parseRecord(record []string, columns map[string]int, rawKeys []string, decimal byte) (provider.Transaction, error) {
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

	amount, err := parseAmount(get("amount"), decimal)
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

// shape is how one amount text uses the separators.
type shape int

const (
	shapePlain     shape = iota // no separator
	shapeDecimal                // one separator with a decimal part: 12.5, 1,2345
	shapeBoth                   // both separators: the last is the decimal one
	shapeGrouped                // a repeated separator groups thousands: 1.234.567
	shapeAmbiguous              // one separator and three digits behind it: 1.234
)

// classify reports the shape of an amount text and the separator that
// decides it. The sign is ignored.
func classify(s string) (shape, byte) {
	body := strings.TrimLeft(s, "+-")
	dots, commas := strings.Count(body, "."), strings.Count(body, ",")

	switch {
	case dots == 0 && commas == 0:
		return shapePlain, 0
	case dots > 0 && commas > 0:
		if strings.LastIndex(body, ",") > strings.LastIndex(body, ".") {
			return shapeBoth, ','
		}

		return shapeBoth, '.'
	}

	sep := byte('.')
	if commas > 0 {
		sep = ','
	}

	if dots+commas > 1 {
		return shapeGrouped, sep
	}

	whole, frac, _ := strings.Cut(body, string(sep))
	if len(frac) == 3 && len(whole) >= 1 && len(whole) <= 3 && whole[0] != '0' {
		return shapeAmbiguous, sep
	}

	return shapeDecimal, sep
}

// other returns the separator that is not sep.
func other(sep byte) byte {
	if sep == '.' {
		return ','
	}

	return '.'
}

// fileDecimal picks the decimal separator of the file from the amounts that
// name one. It returns zero when none does.
func fileDecimal(rows []row, column int) (byte, error) {
	var decimal byte

	for _, rw := range rows {
		if column >= len(rw.fields) {
			continue
		}

		s := strings.ReplaceAll(strings.TrimSpace(rw.fields[column]), " ", "")

		kind, sep := classify(s)

		var named byte

		switch kind {
		case shapeDecimal, shapeBoth:
			named = sep
		case shapeGrouped:
			named = other(sep)
		default:
			continue
		}

		if decimal != 0 && decimal != named {
			return 0, fmt.Errorf("line %d: the amounts mix %q and %q as decimal separator", rw.line, decimal, named)
		}

		decimal = named
	}

	return decimal, nil
}

// parseAmount reads one amount. decimal is the separator of the file, see
// fileDecimal.
func parseAmount(s string, decimal byte) (money.Decimal, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")

	kind, sep := classify(s)

	switch kind {
	case shapePlain:
	case shapeDecimal, shapeBoth:
		s = strings.ReplaceAll(s, string(other(sep)), "")
		s = strings.Replace(s, string(sep), ".", 1)
	case shapeGrouped:
		s = strings.ReplaceAll(s, string(sep), "")
	case shapeAmbiguous:
		switch decimal {
		case 0:
			return money.Decimal{}, fmt.Errorf("%q is ambiguous, no other amount of the file names the decimal separator", s)
		case sep:
			s = strings.Replace(s, string(sep), ".", 1)
		default:
			s = strings.Replace(s, string(sep), "", 1)
		}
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
