// SPDX-License-Identifier: Elastic-2.0

package importer

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

const (
	// headerLines is how far down the header can be: many banks write lines before it.
	headerLines = 30
	// maxColumns bounds the work per row. No bank export comes near it.
	maxColumns = 200
	// maxHeaderBytes bounds the names of a header together, since the record of each row holds them.
	maxHeaderBytes = 4 << 10
	// maxAmount is far above the longest amount that fits, and bounds the work on a cell.
	maxAmount = 64
	// maxRecordBytes bounds the records of a file together, which are all in memory at once.
	maxRecordBytes = 8 * MaxBytes
)

// Mapping says how a CSV file is read. An empty field is not chosen.
type Mapping struct {
	HeaderLine       int    `json:"header_line,omitempty"`
	Delimiter        string `json:"delimiter,omitempty"`
	DateFormat       string `json:"date_format,omitempty"`
	DecimalSeparator string `json:"decimal_separator,omitempty"`
	BookingDate      string `json:"booking_date,omitempty"`
	ValueDate        string `json:"value_date,omitempty"`
	Amount           string `json:"amount,omitempty"`
	Direction        string `json:"direction,omitempty"`
	Debit            string `json:"debit,omitempty"`
	Credit           string `json:"credit,omitempty"`
	Currency         string `json:"currency,omitempty"`
	CounterpartyName string `json:"counterparty_name,omitempty"`
	CounterpartyIBAN string `json:"counterparty_iban,omitempty"`
	Purpose          string `json:"purpose,omitempty"`
}

// columns are the fields that name a column, in the order in which a suggestion takes them.
func (m *Mapping) columns() []*string {
	return []*string{
		&m.BookingDate, &m.ValueDate, &m.Amount, &m.Direction, &m.Debit, &m.Credit, &m.Currency,
		&m.CounterpartyName, &m.CounterpartyIBAN, &m.Purpose,
	}
}

// aliases are the header names of each field of columns, the likeliest first. They are compared
// without case, spaces and signs.
var aliases = [][]string{
	{"buchungstag", "buchungsdatum", "bookingdate", "transactiondate", "postingdate", "buchung", "datum", "date"},
	{"wertstellung", "valutadatum", "wertstellungsdatum", "valuta", "valuedate"},
	{"betrag", "betrageur", "amount", "amounteur", "umsatz", "umsatzeur"},
	{"sollhaben", "sh", "sollhabenkennzeichen", "kennzeichensollhaben", "direction", "creditdebit", "debitcredit", "creditdebitindicator", "cdtdbtind"},
	{"soll", "debit", "debitamount", "ausgabe", "paidout", "moneyout", "withdrawal"},
	{"haben", "credit", "creditamount", "einnahme", "paidin", "moneyin", "deposit"},
	{"währung", "waehrung", "currency", "whrg", "ccy"},
	{"namezahlungsbeteiligter", "beguenstigterzahlungspflichtiger", "begünstigterzahlungspflichtiger", "zahlungsempfänger", "empfänger", "auftraggeberempfänger", "payee", "counterparty", "counterpartyname", "partnername", "recipient", "payer", "name"},
	{"ibanzahlungsbeteiligter", "kontonummeriban", "counterpartyiban", "partneriban", "iban", "kontonummer", "accountnumber"},
	{"verwendungszweck", "purpose", "description", "memo", "reference", "buchungstext"},
}

// dateLayouts are the accepted date formats.
var dateLayouts = []struct{ name, layout string }{
	{"YYYY-MM-DD", "2006-1-2"},
	{"DD.MM.YYYY", "2.1.2006"},
	{"DD.MM.YY", "2.1.06"},
	{"DD/MM/YYYY", "2/1/2006"},
	{"MM/DD/YYYY", "1/2/2006"},
}

var delimiters = []string{";", ",", "\t"}

type record struct {
	line   int
	fields []string
	// stray says that a quote out of place makes the line impossible to split.
	stray bool
}

func normalizeHeader(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// splitLine reads one line as a record, also a line that is no good CSV.
func splitLine(line, delimiter string) []string {
	r := csv.NewReader(strings.NewReader(line))
	r.Comma, _ = utf8.DecodeRuneInString(delimiter)
	r.LazyQuotes = true
	fields, err := r.Read()
	if err != nil {
		return nil
	}
	return fields
}

// firstCells cuts a line after one cell more than a header can have, so that splitting it never
// makes millions of cells.
func firstCells(line, delimiter string) string {
	cells := strings.SplitN(line, delimiter, maxColumns+2)
	if len(cells) <= maxColumns+1 {
		return line
	}
	return strings.Join(cells[:maxColumns+1], delimiter)
}

// tooWide says whether a record has more than maxColumns cells, before the reader builds it. It
// takes quotes as the reader does: a quoted cell can hold delimiters and lines, and a quote out of
// place ends the record with its line.
func tooWide(content string, delimiter byte) bool {
	ends := string([]byte{delimiter, '\n'})
	cells := 1
	for i := 0; i < len(content); {
		quoted := content[i] == '"'
		if quoted {
			i++
			for {
				quote := strings.IndexByte(content[i:], '"')
				if quote < 0 {
					return false
				}
				i += quote + 1
				if i == len(content) || content[i] != '"' {
					break
				}
				i++
			}
		}
		end := strings.IndexAny(content[i:], ends)
		if end < 0 {
			return false
		}
		rest := content[i : i+end]
		i += end + 1
		switch {
		case (quoted && rest != "") || (!quoted && strings.Contains(rest, `"`)):
			if content[i-1] != '\n' {
				line := strings.IndexByte(content[i:], '\n')
				if line < 0 {
					return false
				}
				i += line + 1
			}
			cells = 1
		case content[i-1] == '\n':
			cells = 1
		default:
			if cells++; cells > maxColumns {
				return true
			}
		}
	}
	return false
}

// findHeader picks the line and the delimiter that give the most known names. Without a known name
// the first line with the most fields is the header. A given delimiter or line stays.
func findHeader(lines []string, delimiter string, headerLine int) (string, int) {
	tried := delimiters
	if delimiter != "" {
		tried = []string{delimiter}
	}
	bestDelimiter, bestLine, bestScore := tried[0], max(headerLine, 1), -1
	for _, d := range tried {
		for i := range min(len(lines), headerLines) {
			if headerLine != 0 && i+1 != headerLine {
				continue
			}
			fields := splitLine(firstCells(lines[i], d), d)
			if len(fields) < 2 {
				continue
			}
			known := 0
			for _, f := range fields {
				name := normalizeHeader(f)
				if slices.ContainsFunc(aliases, func(a []string) bool { return slices.Contains(a, name) }) {
					known++
				}
			}
			// Known names count more than any number of fields.
			if score := known*100000 + len(fields); score > bestScore {
				bestDelimiter, bestLine, bestScore = d, i+1, score
			}
		}
	}
	return bestDelimiter, bestLine
}

// uniqueNames gives an empty or repeated header a name of its own.
func uniqueNames(header []string) []string {
	out := make([]string, len(header))
	used := map[string]bool{}
	for i, h := range header {
		name := text(h)
		if name == "" {
			name = "Column " + strconv.Itoa(i+1)
		}
		unique := name
		for n := 2; used[unique]; n++ {
			unique = name + " (" + strconv.Itoa(n) + ")"
		}
		used[unique], out[i] = true, unique
	}
	return out
}

// strayQuote says whether the reader can go on after its error with the next line. A quote that
// never closes would take the rows after it along, so it is not one: it spans lines or has no
// partner on its line.
func strayQuote(e *csv.ParseError, lines []string) bool {
	if errors.Is(e.Err, csv.ErrBareQuote) {
		return e.StartLine == e.Line
	}
	return errors.Is(e.Err, csv.ErrQuote) && e.StartLine == e.Line && strings.Count(lines[e.Line-1], `"`)%2 == 0
}

// records reads the rows below the header.
func records(lines []string, m Mapping) (header []string, rows []record, err error) {
	if m.HeaderLine < 1 || m.HeaderLine > len(lines) {
		return nil, nil, fault.ImportUnreadable
	}
	content := strings.Join(lines[m.HeaderLine-1:], "\n")
	// A delimiter is one of delimiters, so it is one byte.
	if tooWide(content, m.Delimiter[0]) {
		return nil, nil, fault.ImportUnreadable
	}
	r := csv.NewReader(strings.NewReader(content))
	r.Comma, _ = utf8.DecodeRuneInString(m.Delimiter)
	r.FieldsPerRecord = -1
	for {
		fields, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		// The error of the reader can quote the input, so it is not passed on. A stray quote costs
		// its row only, below the header.
		var broken *csv.ParseError
		stray := header != nil && errors.As(err, &broken) && strayQuote(broken, lines[m.HeaderLine-1:])
		if err != nil && !stray {
			return nil, nil, fault.ImportUnreadable
		}
		if header == nil {
			header = uniqueNames(fields)
			size := 0
			for _, name := range header {
				size += len(name)
			}
			if size > maxHeaderBytes {
				return nil, nil, fault.ImportUnreadable
			}
			continue
		}
		if !stray && !slices.ContainsFunc(fields, func(f string) bool { return strings.TrimSpace(f) != "" }) {
			continue
		}
		if len(rows) == MaxRows {
			return nil, nil, fault.ImportTooManyRows
		}
		if stray {
			rows = append(rows, record{line: m.HeaderLine - 1 + broken.StartLine, stray: true})
			continue
		}
		line, _ := r.FieldPos(0)
		rows = append(rows, record{line: m.HeaderLine - 1 + line, fields: fields})
	}
	if header == nil {
		return nil, nil, fault.ImportUnreadable
	}
	return header, rows, nil
}

func cell(r record, header []string, name string) string {
	if name == "" {
		return ""
	}
	if i := slices.Index(header, name); i >= 0 && i < len(r.fields) {
		return strings.TrimSpace(r.fields[i])
	}
	return ""
}

// suggest fills the columns of a mapping from the header names.
func suggest(m *Mapping, header []string) {
	used := map[int]bool{}
	for i, column := range m.columns() {
		for _, alias := range aliases[i] {
			at := slices.IndexFunc(header, func(h string) bool { return normalizeHeader(h) == alias })
			if at >= 0 && !used[at] {
				*column, used[at] = header[at], true
				break
			}
		}
	}
	// With an amount column, a column named debit or credit is not needed.
	if m.Amount != "" {
		m.Debit, m.Credit = "", ""
	}
}

func parseDate(value, format string) (string, bool) {
	for _, l := range dateLayouts {
		if l.name != format {
			continue
		}
		t, err := time.Parse(l.layout, value)
		if err != nil || t.Year() < 1900 {
			return "", false
		}
		return t.Format(time.DateOnly), true
	}
	return "", false
}

// detectDateFormat returns the one format that reads the most values of the column, or nothing when
// none or several do.
func detectDateFormat(rows []record, header []string, columns ...string) string {
	best, bestCount, tie := "", 0, false
	for _, l := range dateLayouts {
		count := 0
		for _, r := range rows {
			for _, column := range columns {
				if _, ok := parseDate(cell(r, header, column), l.name); ok {
					count++
				}
			}
		}
		switch {
		case count > bestCount:
			best, bestCount, tie = l.name, count, false
		case count == bestCount:
			tie = true
		}
	}
	if tie {
		return ""
	}
	return best
}

// bare removes what stands around the digits of an amount: spaces, apostrophes, the currency and a
// sign, which it returns.
func bare(value, currency string) (body string, negative bool) {
	value = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '\'' || r == '’' || r == '€' || r == '$' || r == '£' {
			return -1
		}
		if r == '−' {
			return '-'
		}
		return r
	}, value)
	if currency != "" {
		value = strings.TrimSuffix(strings.TrimPrefix(value, currency), currency)
	}
	switch {
	case strings.HasPrefix(value, "-"):
		return value[1:], true
	case strings.HasSuffix(value, "-"):
		return value[:len(value)-1], true
	case strings.HasPrefix(value, "+"):
		return value[1:], false
	case strings.HasSuffix(value, "+"):
		return value[:len(value)-1], false
	}
	return value, false
}

// separatorOf says which decimal separator a value names. A single separator before three digits,
// as in 1.234, names none and is ambiguous.
func separatorOf(body string) (named string, ambiguous bool) {
	dots, commas := strings.Count(body, "."), strings.Count(body, ",")
	if strings.Trim(body, "0123456789.,") != "" || dots+commas == 0 {
		return "", false
	}
	if dots > 0 && commas > 0 {
		if strings.LastIndex(body, ",") > strings.LastIndex(body, ".") {
			return ",", false
		}
		return ".", false
	}
	sep, other := ".", ","
	if commas > 0 {
		sep, other = ",", "."
	}
	// A repeated separator groups thousands.
	if dots+commas > 1 {
		return other, false
	}
	whole, fraction, _ := strings.Cut(body, sep)
	if len(fraction) == 3 && len(whole) >= 1 && len(whole) <= 3 && whole[0] != '0' {
		return "", true
	}
	return sep, false
}

// detectSeparator returns the decimal separator of the amount columns, or nothing when the values
// name two or only ambiguous ones.
func detectSeparator(rows []record, header []string, currency string, columns ...string) string {
	named := map[string]bool{}
	ambiguous := false
	for _, r := range rows {
		for _, column := range columns {
			body, _ := bare(cell(r, header, column), currency)
			sep, unclear := separatorOf(body)
			if sep != "" {
				named[sep] = true
			}
			ambiguous = ambiguous || unclear
		}
	}
	switch {
	case len(named) == 2 || (len(named) == 0 && ambiguous):
		return ""
	case named[","]:
		return ","
	}
	return "."
}

// parseAmount reads an amount with the given decimal separator. The other one groups thousands.
func parseAmount(value, decimal, currency string) (string, bool) {
	body, negative := bare(value, currency)
	if len(body) > maxAmount {
		return "", false
	}
	group := "."
	if decimal == "." {
		group = ","
	}
	whole, fraction, point := strings.Cut(body, decimal)
	groups := strings.Split(whole, group)
	for i, g := range groups {
		if !digits(g) || (len(groups) > 1 && ((i == 0 && len(g) > 3) || (i > 0 && len(g) != 3))) {
			return "", false
		}
	}
	if point && !digits(fraction) {
		return "", false
	}
	amount := Normalize(strings.Join(groups, "") + "." + fraction)
	if !fits(amount) {
		return "", false
	}
	if negative {
		amount = Normalize("-" + amount)
	}
	return amount, true
}

func negate(amount string) string {
	if rest, ok := strings.CutPrefix(amount, "-"); ok {
		return rest
	}
	return Normalize("-" + amount)
}

func unsigned(amount string) string { return strings.TrimPrefix(amount, "-") }

// amountOf reads the signed amount of a row, or names the field that cannot be read.
func amountOf(r record, header []string, m Mapping, currency string) (amount, field string) {
	if m.Amount == "" {
		debit, credit := cell(r, header, m.Debit), cell(r, header, m.Credit)
		var spent, received string
		ok := false
		if debit != "" {
			if spent, ok = parseAmount(debit, m.DecimalSeparator, currency); !ok {
				return "", "debit"
			}
		}
		if credit != "" {
			if received, ok = parseAmount(credit, m.DecimalSeparator, currency); !ok {
				return "", "credit"
			}
		}
		// One of the two holds the amount, the other is empty or zero.
		switch {
		case spent != "" && spent != "0" && (received == "" || received == "0"):
			return negate(unsigned(spent)), ""
		case received != "" && (spent == "" || spent == "0"):
			return unsigned(received), ""
		case spent == "0" && received == "":
			return "0", ""
		}
		return "", "debit"
	}
	amount, ok := parseAmount(cell(r, header, m.Amount), m.DecimalSeparator, currency)
	if !ok {
		return "", "amount"
	}
	if m.Direction == "" {
		return amount, ""
	}
	switch strings.ToUpper(cell(r, header, m.Direction)) {
	case "S", "SOLL", "D", "DBIT", "DEBIT":
		return negate(unsigned(amount)), ""
	case "H", "HABEN", "C", "CRDT", "CREDIT":
		return unsigned(amount), ""
	}
	return "", "direction"
}

func decode(data []byte) (string, error) {
	data = bytes.TrimPrefix(data, byteOrderMark)
	if !utf8.Valid(data) {
		decoded, err := charmap.Windows1252.NewDecoder().Bytes(data)
		if err != nil {
			return "", fault.ImportUnreadable
		}
		data = decoded
	}
	return strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n"), nil
}

// prepare completes what a chosen mapping leaves open about the header, reads the rows and drops the
// columns that the header does not have.
func prepare(lines []string, chosen Mapping) (m Mapping, header []string, rows []record, err error) {
	m = chosen
	if !slices.Contains(delimiters, m.Delimiter) {
		m.Delimiter = ""
	}
	if m.HeaderLine < 0 || m.HeaderLine > headerLines {
		m.HeaderLine = 0
	}
	m.Delimiter, m.HeaderLine = findHeader(lines, m.Delimiter, m.HeaderLine)
	if header, rows, err = records(lines, m); err != nil {
		return m, nil, nil, err
	}
	for _, column := range m.columns() {
		if !slices.Contains(header, *column) {
			*column = ""
		}
	}
	return m, header, rows, nil
}

// has says whether every column of a mapping is in the header.
func has(header []string, m Mapping) bool {
	return !slices.ContainsFunc(m.columns(), func(c *string) bool { return *c != "" && !slices.Contains(header, *c) })
}

func parseCSV(data []byte, account Account, requested, kept *Mapping) (File, error) {
	content, err := decode(data)
	if err != nil {
		return File{}, err
	}
	lines := strings.Split(content, "\n")

	var m Mapping
	var header []string
	var rows []record
	useKept := false
	if requested == nil && kept != nil {
		k := *kept
		if k.HeaderLine >= 1 && slices.Contains(delimiters, k.Delimiter) && k.HeaderLine <= len(lines) {
			if h, r, err := records(lines, k); err == nil && has(h, k) {
				m, header, rows, useKept = k, h, r, true
			}
		}
	}
	if !useKept {
		chosen := Mapping{}
		if requested != nil {
			chosen = *requested
		}
		// A choice of the header alone leaves the columns to the suggestion.
		empty := !slices.ContainsFunc(chosen.columns(), func(c *string) bool { return *c != "" })
		if m, header, rows, err = prepare(lines, chosen); err != nil {
			return File{}, err
		}
		if empty {
			suggest(&m, header)
		}
	}
	if !slices.ContainsFunc(dateLayouts, func(l struct{ name, layout string }) bool { return l.name == m.DateFormat }) {
		m.DateFormat = detectDateFormat(rows, header, m.BookingDate, m.ValueDate)
	}
	if m.DecimalSeparator != "," && m.DecimalSeparator != "." {
		m.DecimalSeparator = detectSeparator(rows, header, account.Currency, m.Amount, m.Debit, m.Credit)
	}

	file := File{Format: CSV, Columns: header, Mapping: &m, Rows: []Row{}, Unreadable: []Unreadable{}}
	file.Complete = m.BookingDate != "" && m.DateFormat != "" && m.DecimalSeparator != "" &&
		(m.Amount != "" || (m.Debit != "" && m.Credit != ""))
	if !file.Complete {
		return file, nil
	}
	size := 0
	for _, r := range rows {
		if r.stray {
			file.Unreadable = append(file.Unreadable, Unreadable{Line: r.line, Field: "quote"})
			continue
		}
		row, field := csvRow(r, header, m, account.Currency)
		if field != "" {
			file.Unreadable = append(file.Unreadable, Unreadable{Line: r.line, Field: field})
			continue
		}
		if size += len(row.Raw); size > maxRecordBytes {
			return File{}, fault.ImportUnreadable
		}
		file.Rows = append(file.Rows, row)
	}
	return file, nil
}

func csvRow(r record, header []string, m Mapping, currency string) (Row, string) {
	booking, ok := parseDate(cell(r, header, m.BookingDate), m.DateFormat)
	if !ok {
		return Row{}, "booking_date"
	}
	value := ""
	if v := cell(r, header, m.ValueDate); v != "" {
		if value, ok = parseDate(v, m.DateFormat); !ok {
			return Row{}, "value_date"
		}
	}
	if c := strings.ToUpper(cell(r, header, m.Currency)); c != "" && c != currency && (c != "€" || currency != "EUR") {
		return Row{}, "currency"
	}
	amount, field := amountOf(r, header, m, currency)
	if field != "" {
		return Row{}, field
	}
	// Empty cells are left out: their names alone would make a record far larger than its line.
	values := map[string]string{}
	for i, f := range r.fields {
		if i < len(header) && f != "" {
			values[header[i]] = f
		}
	}
	raw := encodeRecord(values)
	return Row{
		Number: r.line, BookingDate: booking, ValueDate: value, Amount: amount, Currency: currency,
		CounterpartyName: text(cell(r, header, m.CounterpartyName)), CounterpartyIBAN: iban(cell(r, header, m.CounterpartyIBAN)),
		Purpose: text(cell(r, header, m.Purpose)), Raw: raw,
	}, ""
}
