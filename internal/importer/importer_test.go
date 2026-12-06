// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package importer_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/importer"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

const (
	csvFile  = "booking_date,amount,currency\n2026-11-03,1.00,EUR\n"
	camtFile = `<?xml version="1.0"?><Document><BkToCstmrStmt><Stmt><Acct><Id><Othr><Id>X1</Id></Othr></Id><Ccy>EUR</Ccy></Acct></Stmt></BkToCstmrStmt></Document>`
)

func TestDetect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
		want  importer.Format
	}{
		{"csv", csvFile, importer.CSV},
		{"xml", camtFile, importer.CAMT053},
		{"xml after white space", "\n  " + camtFile, importer.CAMT053},
		{"xml after byte order mark", "\xef\xbb\xbf" + camtFile, importer.CAMT053},
		{"empty", "", importer.CSV},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := importer.Detect([]byte(tt.input)); got != tt.want {
				t.Errorf("Detect = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		format  importer.Format
		wantTx  int
		wantAcc bool
		wantErr error
	}{
		{name: "detected csv", input: csvFile, wantTx: 0 + 1},
		{name: "detected camt", input: camtFile, wantAcc: true},
		{name: "forced csv on xml", input: camtFile, format: importer.CSV, wantErr: provider.ErrInvalidFile},
		{name: "unknown format", input: csvFile, format: "ofx", wantErr: provider.ErrInvalidFile},
		{name: "too long creditor", input: "booking_date,amount,currency,creditor\n2026-11-03,1,EUR," + strings.Repeat("x", 1001) + "\n", wantErr: provider.ErrInvalidFile},
		{name: "long creditor at the limit", input: "booking_date,amount,currency,creditor\n2026-11-03,1,EUR," + strings.Repeat("x", 1000) + "\n", wantTx: 1},
		{name: "latin 1 file", input: "booking_date,amount,currency,creditor\n2026-11-03,1,EUR,M\xfcller\n", wantErr: provider.ErrInvalidFile},
		{name: "nul in a text", input: "booking_date,amount,currency,creditor\n2026-11-03,1,EUR,a\x00b\n", wantErr: provider.ErrInvalidFile},
		{name: "too large", input: strings.Repeat("a", importer.MaxSize+1), wantErr: provider.ErrInvalidFile},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stmt, err := importer.Parse(strings.NewReader(tt.input), tt.format)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}

			if err != nil {
				return
			}

			if len(stmt.Transactions) != tt.wantTx || (stmt.Account != nil) != tt.wantAcc {
				t.Errorf("statement = %+v", stmt)
			}
		})
	}
}
