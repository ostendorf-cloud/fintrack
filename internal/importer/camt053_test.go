// SPDX-License-Identifier: Elastic-2.0

package importer_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/importer"
)

const iban = "DE89370400440532013000"

var euro = importer.Account{IBAN: iban, Currency: "EUR"}

func camt(version, statements string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.` + version + `"><BkToCstmrStmt>` + statements + `</BkToCstmrStmt></Document>`)
}

func statement(number, entries string) string {
	return `<Stmt><Acct><Id><IBAN>` + number + `</IBAN></Id><Ccy>EUR</Ccy></Acct>
<Bal><Tp><CdOrPrtry><Cd>OPBD</Cd></CdOrPrtry></Tp><Amt Ccy="EUR">1.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>2026-01-01</Dt></Dt></Bal>
<Bal><Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp><Amt Ccy="EUR">100.50</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>2026-01-31</Dt></Dt></Bal>` + entries + `</Stmt>`
}

func entry(amount, indicator, status, extra string) string {
	return fmt.Sprintf(`<Ntry><Amt Ccy="EUR">%s</Amt><CdtDbtInd>%s</CdtDbtInd>%s<BookgDt><Dt>2026-01-15</Dt></BookgDt><ValDt><DtTm>2026-01-16T10:00:00+01:00</DtTm></ValDt>%s</Ntry>`,
		amount, indicator, status, extra)
}

const parties = `<BkTxCd><Domn><Cd>PMNT</Cd><Fmly><Cd>ICDT</Cd><SubFmlyCd>ESCT</SubFmlyCd></Fmly></Domn></BkTxCd><NtryDtls><TxDtls><RltdPties>
<Dbtr><Nm>Me</Nm></Dbtr><DbtrAcct><Id><IBAN>DE00</IBAN></Id></DbtrAcct>
<Cdtr><Pty><Nm>Bakery</Nm></Pty></Cdtr><CdtrAcct><Id><IBAN>DE02 1203 0000 0000 2020 51</IBAN></Id></CdtrAcct></RltdPties>
<RmtInf><Ustrd>Invoice</Ustrd><Ustrd>42</Ustrd></RmtInf></TxDtls></NtryDtls>`

var ignore = cmpopts.IgnoreFields(importer.Row{}, "Key", "Raw")

func TestCAMT(t *testing.T) {
	t.Parallel()
	// The status is plain text in version 2 and a code from version 8 on.
	for version, status := range map[string]string{"02": "<Sts>BOOK</Sts>", "08": "<Sts><Cd>BOOK</Cd></Sts>", "13": "<Sts><Cd>BOOK</Cd></Sts>"} {
		data := camt(version, statement(iban, entry("12.50", "DBIT", status, parties))+
			// A reversal of a debit arrives as a credit and books a plus.
			statement(iban, entry("0003.00", "CRDT", status, "<RvslInd>true</RvslInd><AddtlNtryInf>Returned</AddtlNtryInf>")+
				entry("9.99", "DBIT", "<Sts><Cd>PDNG</Cd></Sts>", "")))
		got, err := importer.Parse(data, euro, nil, nil)
		if err != nil {
			t.Fatalf("version %s: %v", version, err)
		}
		want := []importer.Row{
			{
				Number: 1, BookingDate: "2026-01-15", ValueDate: "2026-01-16", Amount: "-12.5", Currency: "EUR", CounterpartyName: "Bakery",
				CounterpartyIBAN: "DE02120300000000202051", Purpose: "Invoice 42", BankCode: "PMNT-ICDT-ESCT",
			},
			{Number: 2, BookingDate: "2026-01-15", ValueDate: "2026-01-16", Amount: "3", Currency: "EUR", Purpose: "Returned"},
		}
		if diff := cmp.Diff(want, got.Rows, ignore); diff != "" {
			t.Errorf("version %s:\n%s", version, diff)
		}
		if got.Closing == nil || *got.Closing != (importer.Balance{Amount: "100.5", Date: "2026-01-31"}) || got.Mapping != nil || !got.Complete {
			t.Errorf("version %s: closing %+v, mapping %+v", version, got.Closing, got.Mapping)
		}
		if len(got.Rows) == 2 && !strings.Contains(string(got.Rows[0].Raw), "Invoice") {
			t.Errorf("version %s: the entry is not kept", version)
		}
	}
}

func TestCAMTInWindows1252(t *testing.T) {
	t.Parallel()
	for _, charset := range []string{"Windows-1252", "ISO-8859-1"} {
		data := camt("02", statement(iban, entry("1", "DBIT", "", "<AddtlNtryInf>Br\xf6tchen</AddtlNtryInf>")))
		data = []byte(strings.Replace(string(data), "UTF-8", charset, 1))
		got, err := importer.Parse(data, euro, nil, nil)
		if err != nil || got.Rows[0].Purpose != "Brötchen" {
			t.Errorf("%s: %v %+v", charset, err, got.Rows)
		}
	}
}

func TestCAMTRefused(t *testing.T) {
	t.Parallel()
	good := statement(iban, entry("1", "DBIT", "", ""))
	whole := string(camt("02", good))
	// dated is a file with one of its three dates replaced.
	dated := func(old, replacement string) []byte {
		return []byte(strings.Replace(string(camt("02", statement(iban, entry("1", "DBIT", "", "")))), old, replacement, 1))
	}
	for name, tc := range map[string]struct {
		data    []byte
		account importer.Account
		want    error
	}{
		"early booking day":  {dated("<BookgDt><Dt>2026-01-15", "<BookgDt><Dt>0001-01-01"), euro, fault.ImportUnreadable},
		"early value day":    {dated("2026-01-16T", "0000-01-16T"), euro, fault.ImportUnreadable},
		"early balance day":  {dated("2026-01-31", "1899-12-31"), euro, fault.ImportUnreadable},
		"doctype":            {[]byte(strings.Replace(whole, "<Document", `<!DOCTYPE d [<!ENTITY x "y">]><Document`, 1)), euro, fault.ImportUnreadable},
		"entity":             {camt("02", statement(iban, entry("1", "DBIT", "", "<AddtlNtryInf>&x;</AddtlNtryInf>"))), euro, fault.ImportUnreadable},
		"other message":      {[]byte(strings.Replace(whole, "camt.053", "camt.052", 1)), euro, fault.ImportUnreadable},
		"cut off":            {[]byte(whole[:len(whole)-20]), euro, fault.ImportUnreadable},
		"no statement":       {camt("02", ""), euro, fault.ImportUnreadable},
		"no account":         {camt("02", statement("", "")), euro, fault.ImportUnreadable},
		"broken amount":      {camt("02", statement(iban, entry("-1", "DBIT", "", ""))), euro, fault.ImportUnreadable},
		"broken indicator":   {camt("02", statement(iban, entry("1", "X", "", ""))), euro, fault.ImportUnreadable},
		"too many digits":    {camt("02", statement(iban, entry("1.00001", "DBIT", "", ""))), euro, fault.ImportUnreadable},
		"two accounts":       {camt("02", good+statement("DE02120300000000202051", "")), importer.Account{Currency: "EUR"}, fault.ImportWrongAccount},
		"another account":    {camt("02", good), importer.Account{IBAN: "DE02120300000000202051", Currency: "EUR"}, fault.ImportWrongAccount},
		"another currency":   {camt("02", good), importer.Account{IBAN: iban, Currency: "CHF"}, fault.ImportWrongAccount},
		"another in entries": {camt("02", statement(iban, strings.Replace(entry("1", "DBIT", "", ""), "EUR", "USD", 1))), euro, fault.ImportWrongAccount},
		"a zero byte":        {[]byte("<a>\x00</a>"), euro, fault.ImportUnreadable},
		"too large":          {make([]byte, importer.MaxBytes+1), euro, fault.TooLarge},
		"too many entries":   {camt("02", statement(iban, strings.Repeat(entry("1", "DBIT", "", ""), importer.MaxRows+1))), euro, fault.ImportTooManyRows},
	} {
		if _, err := importer.Parse(tc.data, tc.account, nil, nil); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

// Only the limit refuses these files: without it each is read.
func TestCAMTOversized(t *testing.T) {
	t.Parallel()
	const over = 10*importer.MaxRows + 1
	// inStatement is a whole file with more content in its one statement.
	inStatement := func(content string) []byte {
		return camt("02", statement(iban, content))
	}
	details := func(content string) []byte {
		return inStatement(entry("1", "DBIT", "", "<NtryDtls>"+content+"</NtryDtls>"))
	}
	for name, data := range map[string][]byte{
		"statements": camt("02", strings.Repeat("<Stmt><Acct><Id><IBAN>"+iban+"</IBAN></Id></Acct></Stmt>", over)),
		"balances":   inStatement(strings.Repeat("<Bal/>", over)),
		"details":    details(strings.Repeat("<TxDtls/>", over)),
		"remittance": details("<TxDtls><RmtInf>" + strings.Repeat("<Ustrd/>", over) + "</RmtInf></TxDtls>"),
		"depth":      inStatement(strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)),
		"attributes": inStatement("<a" + strings.Repeat(` b=""`, 200001) + "/>"),
	} {
		if _, err := importer.Parse(data, euro, nil, nil); !errors.Is(err, fault.ImportUnreadable) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The file is cut off behind the entry over the limit, so the rest of it is never read.
	cut := camt("02", "<Stmt>"+strings.Repeat("<Ntry/>", importer.MaxRows+1))
	cut = cut[:strings.LastIndex(string(cut), "</BkToCstmrStmt>")]
	if _, err := importer.Parse(cut, euro, nil, nil); !errors.Is(err, fault.ImportTooManyRows) {
		t.Error("entries:", err)
	}
}

func FuzzCAMT(f *testing.F) {
	f.Add(camt("02", statement(iban, entry("12.50", "DBIT", "<Sts>BOOK</Sts>", parties))))
	f.Add([]byte("<Document"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if _, err := importer.Parse(append([]byte("<"), data...), euro, nil, nil); err != nil {
			fixed(t, err)
		}
		if _, err := importer.Parse(data, euro, nil, nil); err != nil {
			fixed(t, err)
		}
	})
}

// fixed fails for an error that is not one of the refusals with their fixed texts.
func fixed(t *testing.T, err error) {
	t.Helper()
	for _, want := range []*fault.Error{fault.ImportUnreadable, fault.ImportWrongAccount, fault.ImportTooManyRows, fault.TooLarge} {
		if err.Error() == want.Code && errors.Is(err, want) {
			return
		}
	}
	t.Errorf("an error of its own: %v", err)
}
