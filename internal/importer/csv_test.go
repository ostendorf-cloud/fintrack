// SPDX-License-Identifier: Elastic-2.0

package importer_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/fintrack/internal/fault"
	"github.com/ostendorf-cloud/fintrack/internal/importer"
)

func parse(t *testing.T, content string, requested *importer.Mapping) importer.File {
	t.Helper()
	got, err := importer.Parse([]byte(content), euro, requested, nil)
	if err != nil {
		t.Fatalf("%v: %q", err, content)
	}
	return got
}

func amounts(f importer.File) []string {
	out := []string{}
	for _, r := range f.Rows {
		out = append(out, r.Amount)
	}
	return out
}

func TestCSVWithLinesBeforeTheHeader(t *testing.T) {
	t.Parallel()
	got := parse(t, "\xef\xbb\xbf\"Account\";\"DE89\"\n\"Period: \"January\n\nBuchungstag;Wertstellung;Beg\xc3\xbcnstigter/Zahlungspflichtiger;IBAN;Verwendungszweck;Betrag;W\xc3\xa4hrung\r\n"+
		"15.01.2026;16.01.2026;Bakery;de02 1203 0000 0000 2020 51;\"Bread; \"\"rye\"\"\";-1.234,50;EUR\r\n"+
		";;;;;;\r\nEndsaldo;;;;;100,00;EUR\r\n", nil)
	want := &importer.Mapping{
		HeaderLine: 4, Delimiter: ";", DateFormat: "DD.MM.YYYY", DecimalSeparator: ",",
		BookingDate: "Buchungstag", ValueDate: "Wertstellung", Amount: "Betrag", Currency: "Währung",
		CounterpartyName: "Begünstigter/Zahlungspflichtiger", CounterpartyIBAN: "IBAN", Purpose: "Verwendungszweck",
	}
	if diff := cmp.Diff(want, got.Mapping); diff != "" {
		t.Fatal(diff)
	}
	row := importer.Row{
		Number: 5, BookingDate: "2026-01-15", ValueDate: "2026-01-16", Amount: "-1234.5", Currency: "EUR",
		CounterpartyName: "Bakery", CounterpartyIBAN: "DE02120300000000202051", Purpose: `Bread; "rye"`,
	}
	if diff := cmp.Diff([]importer.Row{row}, got.Rows, ignore); diff != "" || !got.Complete {
		t.Error(diff)
	}
	if diff := cmp.Diff([]importer.Unreadable{{Line: 7, Field: "booking_date"}}, got.Unreadable); diff != "" {
		t.Error(diff)
	}
}

func TestCSVHeadersGetNamesOfTheirOwn(t *testing.T) {
	t.Parallel()
	got := parse(t, "Date,Amount,Amount,,Amount (2)\n2026-01-15,1,2,3,4\n", nil)
	want := []string{"Date", "Amount", "Amount (2)", "Column 4", "Amount (2) (2)"}
	if diff := cmp.Diff(want, got.Columns); diff != "" {
		t.Error(diff)
	}
}

func TestCSVDateFormats(t *testing.T) {
	t.Parallel()
	for format, value := range map[string]string{
		"YYYY-MM-DD": "2026-01-31", "DD.MM.YYYY": "31.1.2026", "DD.MM.YY": "31.01.26", "DD/MM/YYYY": "31/01/2026", "MM/DD/YYYY": "01/31/2026",
	} {
		got := parse(t, "Date\tAmount\n"+value+"\t1\n", nil)
		if got.Mapping.DateFormat != format || got.Mapping.Delimiter != "\t" || len(got.Rows) != 1 || got.Rows[0].BookingDate != "2026-01-31" {
			t.Errorf("%s: %+v %+v", format, got.Mapping, got.Rows)
		}
	}
	// Every day of this column can be a month.
	open := parse(t, "Date,Amount\n01/02/2026,1\n", nil)
	if open.Complete || open.Mapping.DateFormat != "" || len(open.Rows) != 0 {
		t.Errorf("%+v", open.Mapping)
	}
	chosen := *open.Mapping
	chosen.DateFormat = "MM/DD/YYYY"
	if got := parse(t, "Date,Amount\n01/02/2026,1\n", &chosen); len(got.Rows) != 1 || got.Rows[0].BookingDate != "2026-01-02" {
		t.Errorf("%+v", got.Rows)
	}
}

func TestCSVDecimalSeparator(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		values    []string
		separator string
		want      []string
	}{
		"comma":               {[]string{"1,5", "1.234", "-2.000,00", "3,00 €", "4,5-", "+1 000,1"}, ",", []string{"1.5", "1234", "-2000", "3", "-4.5", "1000.1"}},
		"point":               {[]string{"1.5", "1,234", "EUR -2,000.00", "1'000.5"}, ".", []string{"1.5", "1234", "-2000", "1000.5"}},
		"grouped twice":       {[]string{"1.234.567"}, ",", []string{"1234567"}},
		"whole numbers":       {[]string{"5", "-6"}, ".", []string{"5", "-6"}},
		"ambiguous":           {[]string{"1.234", "5"}, "", []string{}},
		"two named":           {[]string{"1,5", "1.5"}, "", []string{}},
		"an ambiguous middle": {[]string{"0.125"}, ".", []string{"0.125"}},
	} {
		content := "Date;Amount\n"
		for _, v := range tc.values {
			content += "2026-01-15;" + v + "\n"
		}
		got := parse(t, content, nil)
		if got.Mapping.DecimalSeparator != tc.separator || got.Complete != (tc.separator != "") {
			t.Errorf("%s: separator %q", name, got.Mapping.DecimalSeparator)
		}
		if diff := cmp.Diff(tc.want, amounts(got)); diff != "" {
			t.Errorf("%s:\n%s", name, diff)
		}
	}
	bad := parse(t, "Date;Amount\n2026-01-15;1,5\n2026-01-15;1.5\n2026-01-15;1234567890123456\n2026-01-15;1,00001\n",
		&importer.Mapping{BookingDate: "Date", Amount: "Amount", DecimalSeparator: ","})
	if len(bad.Rows) != 1 || len(bad.Unreadable) != 3 {
		t.Errorf("%+v %+v", bad.Rows, bad.Unreadable)
	}
}

func TestCSVDirectionAndDebitAndCredit(t *testing.T) {
	t.Parallel()
	content := "Date;Amount;S/H\n"
	for _, d := range []string{"S", "Soll", "D", "DBIT", "Debit", "H", "haben", "C", "CRDT", "Credit", "X"} {
		content += "2026-01-15;2,5;" + d + "\n"
	}
	got := parse(t, content, nil)
	want := []string{"-2.5", "-2.5", "-2.5", "-2.5", "-2.5", "2.5", "2.5", "2.5", "2.5", "2.5"}
	if diff := cmp.Diff(want, amounts(got)); diff != "" {
		t.Error(diff)
	}
	if diff := cmp.Diff([]importer.Unreadable{{Line: 12, Field: "direction"}}, got.Unreadable); diff != "" {
		t.Error(diff)
	}
	got = parse(t, "Date;Soll;Haben;Currency\n2026-01-15;2,5;;EUR\n2026-01-15;-3,5;0,00;EUR\n2026-01-15;;4,5;€\n"+
		"2026-01-15;0,00;0,00;\n2026-01-15;1,0;1,0;\n2026-01-15;;;\n2026-01-15;x;;\n2026-01-15;;x;\n2026-01-15;1,0;;USD\n", nil)
	if diff := cmp.Diff([]string{"-2.5", "-3.5", "4.5", "0"}, amounts(got)); diff != "" {
		t.Error(diff)
	}
	var fields []string
	for _, u := range got.Unreadable {
		fields = append(fields, u.Field)
	}
	if diff := cmp.Diff([]string{"debit", "debit", "debit", "credit", "currency"}, fields); diff != "" {
		t.Error(diff)
	}
}

func TestCSVKeys(t *testing.T) {
	t.Parallel()
	first := parse(t, "Date,Amount,Purpose\n2026-01-15,1.50,a\n2026-01-15,1.50,a\n", nil)
	if first.Rows[0].Key == first.Rows[1].Key || !strings.HasPrefix(first.Rows[0].Key, "import:") {
		t.Fatal("two equal rows have one key")
	}
	later := parse(t, "Purpose;Amount;Date\na;1,5;15.01.2026\nb;1,5;15.01.2026\n", nil)
	if later.Rows[0].Key != first.Rows[0].Key || later.Rows[1].Key == first.Rows[1].Key {
		t.Error("the key is not made of the content")
	}
}

func TestCSVMappingThatIsKept(t *testing.T) {
	t.Parallel()
	content := []byte("Date,Amount,Note\n2026-01-15,1,a\n")
	kept := &importer.Mapping{HeaderLine: 1, Delimiter: ",", DateFormat: "YYYY-MM-DD", DecimalSeparator: ".", BookingDate: "Date", Amount: "Amount", CounterpartyName: "Note"}
	got, err := importer.Parse(content, euro, nil, kept)
	if err != nil || got.Rows[0].CounterpartyName != "a" {
		t.Fatal(err, got.Rows)
	}
	kept.CounterpartyName = "Gone"
	if got, err = importer.Parse(content, euro, nil, kept); err != nil || got.Mapping.CounterpartyName != "" || got.Rows[0].CounterpartyName != "" {
		t.Error("a mapping with a column that is gone is used", err, got.Mapping)
	}
	// A choice of the header alone leaves the columns to the suggestion.
	other := parse(t, "a;b\nDate;Amount\n2026-01-15;1\n", &importer.Mapping{HeaderLine: 2})
	if other.Mapping.BookingDate != "Date" || len(other.Rows) != 1 {
		t.Errorf("%+v", other.Mapping)
	}
}

func TestCSVLimits(t *testing.T) {
	t.Parallel()
	content := "Date,Amount,Purpose\n" + strings.Repeat("2026-01-15,1,a\n", importer.MaxRows)
	if got := parse(t, content, nil); len(got.Rows) != importer.MaxRows {
		t.Errorf("%d rows", len(got.Rows))
	}
	if _, err := importer.Parse([]byte(content+"2026-01-15,1,a\n"), euro, nil, nil); !errors.Is(err, fault.ImportTooManyRows) {
		t.Error(err)
	}
	if _, err := importer.Parse([]byte(strings.Repeat("a,", 200)+"a\n"), euro, nil, nil); !errors.Is(err, fault.ImportUnreadable) {
		t.Error("201 columns:", err)
	}
	long := parse(t, "Date,Amount,Purpose\n2026-01-15,1,"+strings.Repeat("ä", 1001)+"\n", nil)
	if long.Rows[0].Purpose != strings.Repeat("ä", 1000) {
		t.Error("a long text is not cut")
	}
}

// The record of each row holds the header names, so they must not make it far larger than its line.
func TestCSVRecordsStaySmall(t *testing.T) {
	t.Parallel()
	names := []string{"Date", "Amount"}
	for i := range 198 {
		names = append(names, fmt.Sprintf("<<<<<<<<<<<<<<%03d", i))
	}
	content := strings.Join(names, ";") + "\n" + strings.Repeat("2026-01-15;1"+strings.Repeat(";", 198)+"\n", importer.MaxRows)
	got := parse(t, content, nil)
	size := 0
	for _, r := range got.Rows {
		size += len(r.Raw)
	}
	if len(got.Rows) != importer.MaxRows || size > 2*len(content) {
		t.Errorf("%d rows, records of %d bytes for a file of %d", len(got.Rows), size, len(content))
	}
}

func TestCSVOversized(t *testing.T) {
	t.Parallel()
	wide := strings.Repeat(";", 200)
	long := strings.Repeat("n", 999)
	// Every row fills four columns whose names take six bytes in a record for each of their own.
	control := strings.Repeat("\x01", 999)
	escaped := "Date;Amount;" + strings.Join([]string{control, control, control, control}, ";") + "\n" +
		strings.Repeat("2026-01-15;1;x;x;x;x\n", importer.MaxRows)
	for name, content := range map[string]string{
		"long header names":       "Date;Amount;" + strings.Join([]string{long, long, long, long, long}, ";") + "\n",
		"records too large":       escaped,
		"a row of many cells":     "Date;Amount\n2026-01-15;1" + wide + "\n",
		"cells over two lines":    "Date;Amount\n\"a\nb\"" + wide + "\n",
		"cells after a bad quote": "Date;Amount\na\"b\n" + wide + "\n",
	} {
		if _, err := importer.Parse([]byte(content), euro, nil, nil); !errors.Is(err, fault.ImportUnreadable) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Delimiters inside a quoted cell and after a quote out of place make no cells.
	got := parse(t, "Date;Amount;Purpose\n2026-01-15;1;\""+wide+"\"\n2026-01-15;2;a\"b"+wide+"\n2026-01-15;3;\"a\"\"\n"+wide+"\"\n", nil)
	if diff := cmp.Diff([]string{"1", "3"}, amounts(got)); diff != "" {
		t.Error(diff)
	}
}

func TestCSVStrayQuoteCostsItsRowOnly(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"in a text":           `2026-01-02;-5,00;Fa. "Foo" GmbH`,
		"one alone":           `2026-01-02;-5,00;12" pipe`,
		"at the start":        `2026-01-02;-5,00;"Foo" GmbH`,
		"after a quoted cell": `"2026-01-02";-5,00;a "b"`,
	} {
		got := parse(t, "Date;Amount;Purpose\n2026-01-01;-1,00;a\n"+line+"\n2026-01-03;-3,00;c\n", nil)
		if diff := cmp.Diff([]string{"-1", "-3"}, amounts(got)); diff != "" {
			t.Errorf("%s:\n%s", name, diff)
		}
		if diff := cmp.Diff([]importer.Unreadable{{Line: 3, Field: "quote"}}, got.Unreadable); diff != "" {
			t.Errorf("%s:\n%s", name, diff)
		}
	}
}

// A quote that never closes would take the rows after it along.
func TestCSVOpenQuoteRefusesTheFile(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"rows follow":           "Date;Amount;Purpose\n2026-01-01;-1,00;\"a\n2026-01-02;-2,00;b\n",
		"last line":             "Date;Amount;Purpose\n2026-01-01;-1,00;\"a\n",
		"a later quote ends it": "Date;Amount;Purpose\n2026-01-01;-1,00;\"a\n2026-01-02;-2,00;b \"c\" d\n",
		"in the header":         "Date;Amount;a \"b\"\n2026-01-01;-1,00;c\n",
	} {
		if _, err := importer.Parse([]byte(content), euro, nil, nil); !errors.Is(err, fault.ImportUnreadable) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// No error holds a value of the file.
func TestErrorsHoldNothingOfTheFile(t *testing.T) {
	t.Parallel()
	for _, content := range []string{
		"Date,Amount\n2026-01-15,\"SECRET\n", "Date,Amount\n\"SECRET\"\"x,1\n", "SECRET", "Date,SECRET\n" + strings.Repeat("a,b\n", importer.MaxRows+1),
		"<Document xmlns=\"SECRET\"></Document>", "<SECRET></OTHER>", "<?xml version=\"1.0\" encoding=\"SECRET\"?><a/>",
	} {
		_, err := importer.Parse([]byte(content), euro, &importer.Mapping{HeaderLine: 1, Delimiter: ","}, nil)
		if content == "SECRET" && err == nil {
			continue
		}
		if err == nil {
			t.Errorf("%.40q is read", content)
			continue
		}
		fixed(t, err)
		var refusal *fault.Error
		if errors.As(err, &refusal) && strings.Contains(err.Error()+refusal.Detail, "SECRET") {
			t.Errorf("%.40q: %v", content, err)
		}
	}
}

func FuzzCSV(f *testing.F) {
	f.Add([]byte("Date;Amount;S/H\n15.01.2026;1.234,5;S\n"), 1, ";")
	f.Add([]byte("a\n\nDate,Debit,Credit\n\"2026"), 0, "")
	f.Fuzz(func(t *testing.T, data []byte, line int, delimiter string) {
		got, err := importer.Parse(data, euro, &importer.Mapping{HeaderLine: line, Delimiter: delimiter}, nil)
		if err != nil {
			fixed(t, err)
			return
		}
		for _, r := range got.Rows {
			if r.Amount != importer.Normalize(r.Amount) {
				t.Errorf("amount %q is not normalized", r.Amount)
			}
		}
	})
}
