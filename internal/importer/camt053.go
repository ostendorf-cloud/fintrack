// SPDX-License-Identifier: Elastic-2.0

package importer

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"time"

	"golang.org/x/text/encoding/charmap"

	"github.com/ostendorf-cloud/fintrack/internal/fault"
)

// namespace is the start of the namespace of every version of camt.053.
const namespace = "urn:iso:std:iso:20022:tech:xsd:camt.053."

// The limits of a CAMT file, besides MaxRows entries. Each decoded element takes many times its
// bytes in memory, so they are counted before the file is decoded.
const (
	// maxRepeats bounds each other element that is kept as often as it comes.
	maxRepeats = 10 * MaxRows
	// maxDepth is far above the about ten levels of the format.
	maxDepth = 100
	// maxAttributes bounds the attributes of a file, counted by their equals signs.
	maxAttributes = 200000
)

type camtDocument struct {
	XMLName    xml.Name
	Statements []camtStatement `xml:"BkToCstmrStmt>Stmt"`
}

type camtStatement struct {
	IBAN     string        `xml:"Acct>Id>IBAN"`
	Other    string        `xml:"Acct>Id>Othr>Id"`
	Currency string        `xml:"Acct>Ccy"`
	Balances []camtBalance `xml:"Bal"`
	Entries  []camtEntry   `xml:"Ntry"`
}

type camtAmount struct {
	Value    string `xml:",chardata"`
	Currency string `xml:"Ccy,attr"`
}

type camtDate struct {
	Date     string `xml:"Dt"`
	DateTime string `xml:"DtTm"`
}

type camtBalance struct {
	Code      string     `xml:"Tp>CdOrPrtry>Cd"`
	Amount    camtAmount `xml:"Amt"`
	Indicator string     `xml:"CdtDbtInd"`
	Date      camtDate   `xml:"Dt"`
}

// camtStatus is a plain code in the older versions and a Cd child in the newer.
type camtStatus struct {
	Text string `xml:",chardata"`
	Code string `xml:"Cd"`
}

type camtParty struct {
	Name  string `xml:"Nm"`
	Party string `xml:"Pty>Nm"`
}

type camtDetails struct {
	Creditor     camtParty `xml:"RltdPties>Cdtr"`
	CreditorIBAN string    `xml:"RltdPties>CdtrAcct>Id>IBAN"`
	Debtor       camtParty `xml:"RltdPties>Dbtr"`
	DebtorIBAN   string    `xml:"RltdPties>DbtrAcct>Id>IBAN"`
	Remittance   []string  `xml:"RmtInf>Ustrd"`
}

type camtEntry struct {
	Amount      camtAmount    `xml:"Amt"`
	Indicator   string        `xml:"CdtDbtInd"`
	Status      camtStatus    `xml:"Sts"`
	Booking     camtDate      `xml:"BookgDt"`
	Value       camtDate      `xml:"ValDt"`
	Domain      string        `xml:"BkTxCd>Domn>Cd"`
	Family      string        `xml:"BkTxCd>Domn>Fmly>Cd"`
	SubFamily   string        `xml:"BkTxCd>Domn>Fmly>SubFmlyCd"`
	Proprietary string        `xml:"BkTxCd>Prtry>Cd"`
	Details     []camtDetails `xml:"NtryDtls>TxDtls"`
	Info        string        `xml:"AddtlNtryInf"`
	Inner       string        `xml:",innerxml"`
}

// parseCAMT reads any version of camt.053. A broken file is refused as a whole.
func parseCAMT(data []byte, account Account) (File, error) {
	// A document type can declare entities, so a file with one is refused before it is decoded.
	if bytes.Contains(bytes.ToUpper(data), []byte("<!DOCTYPE")) {
		return File{}, fault.ImportUnreadable
	}
	if err := checkCAMTSize(data); err != nil {
		return File{}, err
	}
	var doc camtDocument
	// The error of the decoder can quote the input, so it is not passed on.
	if err := camtDecoder(data).Decode(&doc); err != nil {
		return File{}, fault.ImportUnreadable
	}
	if doc.XMLName.Local != "Document" || !strings.HasPrefix(doc.XMLName.Space, namespace) || len(doc.Statements) == 0 {
		return File{}, fault.ImportUnreadable
	}

	file := File{Format: CAMT053, Complete: true, Columns: []string{}, Rows: []Row{}, Unreadable: []Unreadable{}}
	first, entries := "", 0
	for i, statement := range doc.Statements {
		number := iban(statement.IBAN)
		id := number
		if id == "" {
			id = strings.TrimSpace(statement.Other)
		}
		if id == "" {
			return File{}, fault.ImportUnreadable
		}
		if i > 0 && id != first {
			return File{}, fault.ImportWrongAccount
		}
		first = id
		if number != "" && account.IBAN != "" && number != iban(account.IBAN) {
			return File{}, fault.ImportWrongAccount
		}
		if c := strings.TrimSpace(statement.Currency); c != "" && !strings.EqualFold(c, account.Currency) {
			return File{}, fault.ImportWrongAccount
		}
		for _, balance := range statement.Balances {
			if strings.TrimSpace(balance.Code) != "CLBD" {
				continue
			}
			amount, err := camtSigned(balance.Amount, balance.Indicator, account.Currency)
			if err != nil {
				return File{}, err
			}
			date, ok := camtDay(balance.Date)
			if !ok {
				return File{}, fault.ImportUnreadable
			}
			if file.Closing == nil || date > file.Closing.Date {
				file.Closing = &Balance{Amount: amount, Date: date}
			}
		}
		for _, entry := range statement.Entries {
			entries++
			status := strings.TrimSpace(entry.Status.Code)
			if status == "" {
				status = strings.TrimSpace(entry.Status.Text)
			}
			// Only booked entries are kept.
			if status != "" && status != "BOOK" {
				continue
			}
			row, err := camtRow(entry, account.Currency)
			if err != nil {
				return File{}, err
			}
			row.Number = entries
			file.Rows = append(file.Rows, row)
		}
	}
	return file, nil
}

func camtDecoder(data []byte) *xml.Decoder {
	decoder := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, byteOrderMark)))
	decoder.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		switch strings.ToLower(label) {
		case "iso-8859-1":
			return charmap.ISO8859_1.NewDecoder().Reader(input), nil
		case "windows-1252":
			return charmap.Windows1252.NewDecoder().Reader(input), nil
		}
		return nil, errors.New("unsupported charset")
	}
	return decoder
}

// checkCAMTSize reads the file token by token and stops at the first element over a limit, so that
// an oversized file is never decoded.
func checkCAMTSize(data []byte) error {
	if bytes.Count(data, []byte("=")) > maxAttributes {
		return fault.ImportUnreadable
	}
	// The elements the decoder keeps every one of.
	limits := map[string]int{"Ntry": MaxRows, "Stmt": maxRepeats, "Bal": maxRepeats, "TxDtls": maxRepeats, "Ustrd": maxRepeats}
	counts := map[string]int{}
	depth := 0
	decoder := camtDecoder(data)
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fault.ImportUnreadable
		}
		switch t := token.(type) {
		case xml.StartElement:
			if depth++; depth > maxDepth {
				return fault.ImportUnreadable
			}
			name := t.Name.Local
			limit, kept := limits[name]
			if !kept {
				continue
			}
			if counts[name]++; counts[name] > limit {
				if name == "Ntry" {
					return fault.ImportTooManyRows
				}
				return fault.ImportUnreadable
			}
		case xml.EndElement:
			depth--
		}
	}
}

// camtSigned applies the credit or debit indicator to the unsigned amount. A reversal has the
// indicator of the money that moves, so it needs no rule of its own.
func camtSigned(amount camtAmount, indicator, currency string) (string, error) {
	whole, fraction, point := strings.Cut(strings.TrimSpace(amount.Value), ".")
	if !digits(whole) || (point && fraction != "" && !digits(fraction)) {
		return "", fault.ImportUnreadable
	}
	value := Normalize(whole + "." + fraction)
	if !fits(value) {
		return "", fault.ImportUnreadable
	}
	if c := strings.TrimSpace(amount.Currency); !strings.EqualFold(c, currency) {
		if c == "" {
			return "", fault.ImportUnreadable
		}
		return "", fault.ImportWrongAccount
	}
	switch strings.TrimSpace(indicator) {
	case "CRDT":
		return value, nil
	case "DBIT":
		return Normalize("-" + value), nil
	}
	return "", fault.ImportUnreadable
}

// camtDay takes a date or the date part of a date and time.
func camtDay(d camtDate) (string, bool) {
	value := strings.TrimSpace(d.Date)
	if value == "" {
		value = strings.TrimSpace(d.DateTime)
	}
	if len(value) < len(time.DateOnly) {
		return "", false
	}
	value = value[:len(time.DateOnly)]
	// An earlier year is refused, as in CSV: the database refuses some and quotes them.
	t, err := time.Parse(time.DateOnly, value)
	return value, err == nil && t.Year() >= 1900
}

func camtRow(entry camtEntry, currency string) (Row, error) {
	amount, err := camtSigned(entry.Amount, entry.Indicator, currency)
	if err != nil {
		return Row{}, err
	}
	booking, ok := camtDay(entry.Booking)
	if !ok {
		return Row{}, fault.ImportUnreadable
	}
	value := ""
	if entry.Value != (camtDate{}) {
		if value, ok = camtDay(entry.Value); !ok {
			return Row{}, fault.ImportUnreadable
		}
	}
	// The other side is who was paid for a debit, and who paid for a credit.
	debit := strings.TrimSpace(entry.Indicator) == "DBIT"
	var name, number string
	var remittance []string
	for _, d := range entry.Details {
		party, account := d.Debtor, d.DebtorIBAN
		if debit {
			party, account = d.Creditor, d.CreditorIBAN
		}
		if name == "" {
			name = text(party.Name)
		}
		if name == "" {
			name = text(party.Party)
		}
		if number == "" {
			number = iban(account)
		}
		for _, line := range d.Remittance {
			if line = strings.TrimSpace(line); line != "" {
				remittance = append(remittance, line)
			}
		}
	}
	purpose := strings.Join(remittance, " ")
	if purpose == "" {
		purpose = entry.Info
	}
	code := strings.TrimSpace(entry.Proprietary)
	if domain := strings.TrimSpace(entry.Domain); domain != "" {
		code = strings.Trim(domain+"-"+strings.TrimSpace(entry.Family)+"-"+strings.TrimSpace(entry.SubFamily), "-")
	}
	raw := encodeRecord(map[string]string{"format": "camt.053", "entry": entry.Inner})
	return Row{
		BookingDate: booking, ValueDate: value, Amount: amount, Currency: currency,
		CounterpartyName: name, CounterpartyIBAN: number, Purpose: text(purpose), BankCode: text(code), Raw: raw,
	}, nil
}
