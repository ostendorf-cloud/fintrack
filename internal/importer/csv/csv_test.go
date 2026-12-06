// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package csv_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/importer/csv"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  []string // amount and currency of each row
	}{
		{
			name:  "comma delimiter",
			input: "booking_date,amount,currency,creditor,remittance\n2026-11-03,-12.50,EUR,Bakery Example,Bread\n2026-11-04,1200.00,EUR,,Refund\n",
			want:  []string{"-12.50 EUR", "1200.00 EUR"},
		},
		{
			name:  "semicolon delimiter with comma decimals and german dates",
			input: "Date;Amount;Currency;Payee\n03.11.2026;-1.234,56;eur;Muster GmbH\n",
			want:  []string{"-1234.56 EUR"},
		},
		{
			name:  "byte order mark and header spaces",
			input: "\xef\xbb\xbfBooking Date, Amount, Currency\n2026-11-03, 5 ,EUR\n",
			want:  []string{"5.00 EUR"},
		},
		{
			name:  "ambiguous value takes the dot of the file",
			input: "booking_date,amount,currency\n2026-11-03,1.234,EUR\n2026-11-04,-1.500,EUR\n2026-11-05,2.5,EUR\n",
			want:  []string{"1.234 EUR", "-1.50 EUR", "2.50 EUR"},
		},
		{
			name:  "ambiguous value takes the comma of the file",
			input: "booking_date;amount;currency\n2026-11-03;1.234;EUR\n2026-11-04;-1.500;EUR\n2026-11-05;2,5;EUR\n",
			want:  []string{"1234.00 EUR", "-1500.00 EUR", "2.50 EUR"},
		},
		{
			name:  "a repeated separator groups thousands and names the other",
			input: "booking_date;amount;currency\n2026-11-03;1.234;EUR\n2026-11-04;1.234.567;EUR\n",
			want:  []string{"1234.00 EUR", "1234567.00 EUR"},
		},
		{
			name:  "a leading zero is never a group",
			input: "booking_date,amount,currency\n2026-11-03,0.500,EUR\n",
			want:  []string{"0.50 EUR"},
		},
		{name: "header only", input: "booking_date,amount,currency\n", want: nil},
		{name: "quoted field with a comma", input: "booking_date,amount,currency,remittance\n2026-11-03,1,EUR,\"a, b\"\n", want: []string{"1.00 EUR"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stmt, err := csv.Parse(strings.NewReader(tt.input))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}

			if stmt.Account != nil {
				t.Errorf("a CSV file named an account: %+v", stmt.Account)
			}

			if len(stmt.Transactions) != len(tt.want) {
				t.Fatalf("got %d rows, want %d", len(stmt.Transactions), len(tt.want))
			}

			for i, tx := range stmt.Transactions {
				if got := tx.Amount.String() + " " + tx.Currency; got != tt.want[i] {
					t.Errorf("row %d = %s, want %s", i, got, tt.want[i])
				}

				if tx.ExternalID == "" || !json.Valid(tx.Raw) || tx.Status != provider.Booked {
					t.Errorf("row %d incomplete: %+v", i, tx)
				}
			}
		})
	}
}

func TestParse_invalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{"empty file", ""},
		{"blank file", "  \n\n"},
		{"missing amount column", "booking_date,currency\n2026-11-03,EUR\n"},
		{"duplicate column", "date,booking_date,amount,currency\n"},
		{"bad date", "booking_date,amount,currency\n03/11/2026,1,EUR\n"},
		{"bad amount", "booking_date,amount,currency\n2026-11-03,twelve,EUR\n"},
		{"bad currency", "booking_date,amount,currency\n2026-11-03,1,EURO\n"},
		{"bad status", "booking_date,amount,currency,status\n2026-11-03,1,EUR,done\n"},
		{"row with too many fields", "booking_date,amount,currency\n2026-11-03,1,EUR,extra\n"},
		{"float exponent", "booking_date,amount,currency\n2026-11-03,1e3,EUR\n"},
		{"ambiguous alone", "booking_date,amount,currency\n2026-11-03,1.234,EUR\n"},
		{"ambiguous negative alone", "booking_date;amount;currency\n2026-11-03;-1,500;EUR\n"},
		{"ambiguous with only integers", "booking_date,amount,currency\n2026-11-03,1.234,EUR\n2026-11-04,5,EUR\n"},
		{"mixed decimal separators", "booking_date;amount;currency\n2026-11-03;1.5;EUR\n2026-11-04;2,5;EUR\n"},
		{"latin 1 text", "booking_date,amount,currency,creditor\n2026-11-03,1,EUR,M\xfcller\n"},
		{"nul byte", "booking_date,amount,currency,creditor\n2026-11-03,1,EUR,a\x00b\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := csv.Parse(strings.NewReader(tt.input)); !errors.Is(err, provider.ErrInvalidFile) {
				t.Fatalf("error = %v, want ErrInvalidFile", err)
			}
		})
	}
}

func TestParse_externalIDs(t *testing.T) {
	t.Parallel()

	const twice = "booking_date,amount,currency,creditor\n2026-11-03,-2.50,EUR,Cafe Example\n2026-11-03,-2.50,EUR,Cafe Example\n2026-11-03,-2.50,EUR,Other\n"

	first, err := csv.Parse(strings.NewReader(twice))
	if err != nil {
		t.Fatal(err)
	}

	second, err := csv.Parse(strings.NewReader(twice))
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}

	for i, tx := range first.Transactions {
		if seen[tx.ExternalID] {
			t.Errorf("row %d repeats id %s", i, tx.ExternalID)
		}

		seen[tx.ExternalID] = true

		if tx.ExternalID != second.Transactions[i].ExternalID {
			t.Errorf("row %d id is not stable: %s then %s", i, tx.ExternalID, second.Transactions[i].ExternalID)
		}
	}

	t.Run("a given id is kept", func(t *testing.T) {
		t.Parallel()

		stmt, err := csv.Parse(strings.NewReader("booking_date,amount,currency,external_id,status\n2026-11-03,1,EUR,ref-1,pending\n"))
		if err != nil {
			t.Fatal(err)
		}

		if tx := stmt.Transactions[0]; tx.ExternalID != "ref-1" || tx.Status != provider.Pending {
			t.Errorf("row = %+v", tx)
		}
	})
}
