// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package camt053_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/importer/camt053"
	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
)

// The account id below is an invented placeholder, not a real IBAN.
const sample = `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
  <BkToCstmrStmt>
    <Stmt>
      <Acct>
        <Id><Othr><Id>TEST-ACCOUNT-0001</Id></Othr></Id>
        <Ccy>EUR</Ccy>
        <Nm>Invented Giro</Nm>
      </Acct>
      <Bal>
        <Tp><CdOrPrtry><Cd>OPBD</Cd></CdOrPrtry></Tp>
        <Amt Ccy="EUR">100.00</Amt>
        <CdtDbtInd>CRDT</CdtDbtInd>
        <Dt><Dt>2026-11-01</Dt></Dt>
      </Bal>
      <Bal>
        <Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp>
        <Amt Ccy="EUR">1387.50</Amt>
        <CdtDbtInd>CRDT</CdtDbtInd>
        <Dt><Dt>2026-11-30</Dt></Dt>
      </Bal>
      <Ntry>
        <Amt Ccy="EUR">1500.00</Amt>
        <CdtDbtInd>CRDT</CdtDbtInd>
        <Sts>BOOK</Sts>
        <BookgDt><Dt>2026-11-02</Dt></BookgDt>
        <ValDt><Dt>2026-11-02</Dt></ValDt>
        <AcctSvcrRef>REF-001</AcctSvcrRef>
        <NtryDtls><TxDtls>
          <RltdPties><Dbtr><Nm>Example Employer Ltd</Nm></Dbtr></RltdPties>
          <RltdAgts><DbtrAgt><FinInstnId><BICFI>TESTDEXXXXX</BICFI></FinInstnId></DbtrAgt></RltdAgts>
          <RmtInf><Ustrd>Salary November</Ustrd></RmtInf>
        </TxDtls></NtryDtls>
      </Ntry>
      <Ntry>
        <Amt Ccy="EUR">112.50</Amt>
        <CdtDbtInd>DBIT</CdtDbtInd>
        <Sts><Cd>BOOK</Cd></Sts>
        <BookgDt><DtTm>2026-11-05T10:00:00Z</DtTm></BookgDt>
        <AcctSvcrRef>REF-002</AcctSvcrRef>
        <NtryDtls><TxDtls>
          <RltdPties><Cdtr><Nm>Example Landlord</Nm></Cdtr></RltdPties>
          <RmtInf><Ustrd>Rent</Ustrd><Ustrd>November</Ustrd></RmtInf>
        </TxDtls></NtryDtls>
      </Ntry>
      <Ntry>
        <Amt Ccy="EUR">0.00</Amt>
        <CdtDbtInd>DBIT</CdtDbtInd>
        <Sts>PDNG</Sts>
        <BookgDt><Dt>2026-11-29</Dt></BookgDt>
        <AddtlNtryInf>Card hold</AddtlNtryInf>
      </Ntry>
    </Stmt>
  </BkToCstmrStmt>
</Document>`

func TestParse(t *testing.T) {
	t.Parallel()

	stmt, err := camt053.Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if a := stmt.Account; a == nil || a.ExternalID != "TEST-ACCOUNT-0001" || a.Currency != "EUR" || a.Name != "Invented Giro" {
		t.Fatalf("account = %+v", a)
	}

	if len(stmt.Balances) != 1 || !stmt.Balances[0].Amount.Equal(money.MustParse("1387.50")) ||
		stmt.Balances[0].AsOf.Format("2006-01-02") != "2026-11-30" {
		t.Errorf("balances = %+v", stmt.Balances)
	}

	if len(stmt.Transactions) != 3 {
		t.Fatalf("got %d entries, want 3", len(stmt.Transactions))
	}

	salary, rent, hold := stmt.Transactions[0], stmt.Transactions[1], stmt.Transactions[2]

	if salary.ExternalID != "REF-001" || !salary.Amount.Equal(money.MustParse("1500")) ||
		salary.Debtor != "Example Employer Ltd" || salary.Remittance != "Salary November" ||
		salary.BankCode != "TESTDEXXXXX" || salary.ValueDate.IsZero() {
		t.Errorf("salary = %+v", salary)
	}

	if !rent.Amount.Equal(money.MustParse("-112.50")) || rent.Creditor != "Example Landlord" ||
		rent.Remittance != "Rent November" || rent.BookingDate.Format("2006-01-02") != "2026-11-05" {
		t.Errorf("rent = %+v", rent)
	}

	if hold.Status != provider.Pending || hold.Remittance != "Card hold" || !strings.HasPrefix(hold.ExternalID, "camt-") {
		t.Errorf("hold = %+v", hold)
	}

	for i, tx := range stmt.Transactions {
		if !json.Valid(tx.Raw) {
			t.Errorf("entry %d payload is no JSON", i)
		}
	}

	again, err := camt053.Parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}

	if again.Transactions[2].ExternalID != hold.ExternalID {
		t.Errorf("derived id is not stable")
	}
}

func TestParse_invalid(t *testing.T) {
	t.Parallel()

	const head = `<Document><BkToCstmrStmt>`

	const tail = `</BkToCstmrStmt></Document>`

	acct := `<Acct><Id><Othr><Id>X1</Id></Othr></Id></Acct>`

	tests := []struct {
		name  string
		input string
	}{
		{"not xml", "booking_date,amount"},
		{"empty", ""},
		{"no statement", head + tail},
		{"no account", head + `<Stmt></Stmt>` + tail},
		{"bad indicator", head + `<Stmt>` + acct + `<Ntry><Amt Ccy="EUR">1</Amt><CdtDbtInd>X</CdtDbtInd><BookgDt><Dt>2026-11-01</Dt></BookgDt></Ntry></Stmt>` + tail},
		{"bad amount", head + `<Stmt>` + acct + `<Ntry><Amt Ccy="EUR">1e3</Amt><CdtDbtInd>CRDT</CdtDbtInd><BookgDt><Dt>2026-11-01</Dt></BookgDt></Ntry></Stmt>` + tail},
		{"missing currency", head + `<Stmt>` + acct + `<Ntry><Amt>1</Amt><CdtDbtInd>CRDT</CdtDbtInd><BookgDt><Dt>2026-11-01</Dt></BookgDt></Ntry></Stmt>` + tail},
		{"bad date", head + `<Stmt>` + acct + `<Ntry><Amt Ccy="EUR">1</Amt><CdtDbtInd>CRDT</CdtDbtInd><BookgDt><Dt>soon</Dt></BookgDt></Ntry></Stmt>` + tail},
		{"unsupported status", head + `<Stmt>` + acct + `<Ntry><Amt Ccy="EUR">1</Amt><CdtDbtInd>CRDT</CdtDbtInd><Sts>INFO</Sts><BookgDt><Dt>2026-11-01</Dt></BookgDt></Ntry></Stmt>` + tail},
		{"signed debit", head + `<Stmt>` + acct + `<Ntry><Amt Ccy="EUR">-50.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><BookgDt><Dt>2026-11-01</Dt></BookgDt></Ntry></Stmt>` + tail},
		{"plus signed credit", head + `<Stmt>` + acct + `<Ntry><Amt Ccy="EUR">+5</Amt><CdtDbtInd>CRDT</CdtDbtInd><BookgDt><Dt>2026-11-01</Dt></BookgDt></Ntry></Stmt>` + tail},
		{"signed balance", head + `<Stmt>` + acct + `<Bal><Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp><Amt Ccy="EUR">-5</Amt><CdtDbtInd>DBIT</CdtDbtInd><Dt><Dt>2026-11-30</Dt></Dt></Bal></Stmt>` + tail},
		{"no currency and no entries", head + `<Stmt>` + acct + `</Stmt>` + tail},
		{"latin 1 text", head + "<Stmt><Acct><Id><Othr><Id>X1</Id></Othr></Id><Nm>M\xfcller</Nm></Acct></Stmt>" + tail},
		{"nul byte", head + "<Stmt><Acct><Id><Othr><Id>X\x001</Id></Othr></Id></Acct></Stmt>" + tail},
		{"two accounts", head + `<Stmt>` + acct + `</Stmt><Stmt><Acct><Id><Othr><Id>X2</Id></Othr></Id></Acct></Stmt>` + tail},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := camt053.Parse(strings.NewReader(tt.input)); !errors.Is(err, provider.ErrInvalidFile) {
				t.Fatalf("error = %v, want ErrInvalidFile", err)
			}
		})
	}
}

// A reversal keeps the direction of its own indicator. CRDT with RvslInd true
// reverses a debit and books a plus.
func TestParse_reversal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		indicator string
		reversal  string
		want      string
	}{
		{"CRDT", "true", "50"},
		{"DBIT", "true", "-50"},
		{"CRDT", "false", "50"},
		{"DBIT", "", "-50"},
	}

	for _, tt := range tests {
		t.Run(tt.indicator+"/"+tt.reversal, func(t *testing.T) {
			t.Parallel()

			rvsl := ""
			if tt.reversal != "" {
				rvsl = "<RvslInd>" + tt.reversal + "</RvslInd>"
			}

			doc := `<Document><BkToCstmrStmt><Stmt><Acct><Id><Othr><Id>X1</Id></Othr></Id></Acct>` +
				`<Ntry><Amt Ccy="EUR">50.00</Amt><CdtDbtInd>` + tt.indicator + `</CdtDbtInd>` + rvsl +
				`<BookgDt><Dt>2026-11-01</Dt></BookgDt><AcctSvcrRef>R1</AcctSvcrRef></Ntry></Stmt></BkToCstmrStmt></Document>`

			stmt, err := camt053.Parse(strings.NewReader(doc))
			if err != nil {
				t.Fatal(err)
			}

			if got := stmt.Transactions[0].Amount; !got.Equal(money.MustParse(tt.want)) {
				t.Errorf("amount = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParse_duplicateReferences(t *testing.T) {
	t.Parallel()

	entry := `<Ntry><Amt Ccy="EUR">1</Amt><CdtDbtInd>CRDT</CdtDbtInd><BookgDt><Dt>2026-11-01</Dt></BookgDt><AcctSvcrRef>SAME</AcctSvcrRef></Ntry>`
	doc := `<Document><BkToCstmrStmt><Stmt><Acct><Id><Othr><Id>X1</Id></Othr></Id></Acct>` + entry + entry + `</Stmt></BkToCstmrStmt></Document>`

	stmt, err := camt053.Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}

	if a, b := stmt.Transactions[0].ExternalID, stmt.Transactions[1].ExternalID; a == b {
		t.Errorf("both entries carry id %s", a)
	}
}
