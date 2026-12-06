// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package importer

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

// Limits of the imported texts, in characters. They match the manual entry
// routes of the API.
const (
	maxName = 200
	maxID   = 200
	maxCode = 64
	maxText = 1000
)

// validate checks the texts of a parsed statement before they reach the
// ledger. A text must be valid UTF-8 without NUL and within its limit, and a
// currency is three capital letters.
func validate(st provider.Statement) error {
	if a := st.Account; a != nil {
		for _, f := range []field{
			{"account id", a.ExternalID, maxID}, {"account name", a.Name, maxName}, {"account currency", a.Currency, 3},
		} {
			if err := f.check(); err != nil {
				return invalid("%w", err)
			}
		}

		if !isCurrency(a.Currency) {
			return invalid("account currency %q is not a three letter code", a.Currency)
		}
	}

	for i, b := range st.Balances {
		if !isCurrency(b.Currency) {
			return invalid("balance %d: currency %q is not a three letter code", i+1, b.Currency)
		}
	}

	for i, t := range st.Transactions {
		for _, f := range []field{
			{"external id", t.ExternalID, maxID},
			{"currency", t.Currency, 3},
			{"creditor", t.Creditor, maxText},
			{"debtor", t.Debtor, maxText},
			{"remittance", t.Remittance, maxText},
			{"bank code", t.BankCode, maxCode},
		} {
			if err := f.check(); err != nil {
				return invalid("transaction %d: %w", i+1, err)
			}
		}

		if !isCurrency(t.Currency) {
			return invalid("transaction %d: currency %q is not a three letter code", i+1, t.Currency)
		}
	}

	return nil
}

// field is one text with its name and limit.
type field struct {
	name  string
	value string
	limit int
}

func (f field) check() error {
	switch {
	case !utf8.ValidString(f.value):
		return fmt.Errorf("%s is not valid UTF-8", f.name)
	case strings.ContainsRune(f.value, 0):
		return fmt.Errorf("%s contains a NUL character", f.name)
	case utf8.RuneCountInString(f.value) > f.limit:
		return fmt.Errorf("%s is longer than %d characters", f.name, f.limit)
	}

	return nil
}

func isCurrency(s string) bool {
	if len(s) != 3 {
		return false
	}

	return strings.Trim(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") == ""
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %w", provider.ErrInvalidFile, fmt.Errorf(format, args...))
}
