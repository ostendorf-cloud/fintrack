// SPDX-License-Identifier: Elastic-2.0

// Package importer reads a CAMT.053 or CSV file of one account. It has no database: bytes and a
// mapping go in, rows come out. No error of this package holds content of a file.
package importer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/ostendorf-cloud/fintrack/internal/fault"
)

// The limits of a file.
const (
	MaxBytes = 10 << 20
	MaxRows  = 10000
	// maxText is the most characters of a text of a row.
	maxText = 1000
)

// Format names the kind of a file.
type Format string

// The formats.
const (
	CSV     Format = "csv"
	CAMT053 Format = "camt053"
)

// Account is the account a file is read for.
type Account struct {
	IBAN, Currency string
}

// Row is one booking of a file.
type Row struct {
	// Number is the line of a CSV file or the number of a CAMT entry.
	Number int
	// Key is what makes the row the same as one of an earlier import.
	Key string
	// The dates are YYYY-MM-DD. ValueDate may be empty.
	BookingDate, ValueDate string
	// Amount is normalized, see Normalize.
	Amount, Currency                            string
	CounterpartyName, CounterpartyIBAN, Purpose string
	BankCode                                    string
	// Raw is the CSV record or the CAMT entry as JSON.
	Raw []byte
}

// Unreadable is a row of a CSV file that cannot be read.
type Unreadable struct {
	Line  int
	Field string
}

// Balance is the closing balance of a CAMT file.
type Balance struct {
	Amount, Date string
}

// File is what a file holds.
type File struct {
	Format Format
	// Columns are the header names of a CSV file.
	Columns []string
	// Mapping is the one a CSV file was read with, nil for CAMT.
	Mapping *Mapping
	// Complete says whether the mapping is enough to read the rows.
	Complete   bool
	Rows       []Row
	Unreadable []Unreadable
	Closing    *Balance
}

// Parse reads a file. A file that starts with < is CAMT.053, anything else CSV. For CSV, requested
// is the mapping the person chose; without one, kept is used when all its columns exist, else one is
// suggested.
func Parse(data []byte, account Account, requested, kept *Mapping) (File, error) {
	if len(data) > MaxBytes {
		return File{}, fault.TooLarge
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return File{}, fault.ImportUnreadable
	}
	var file File
	var err error
	if head := bytes.TrimLeft(bytes.TrimPrefix(data, byteOrderMark), " \t\r\n"); bytes.HasPrefix(head, []byte("<")) {
		file, err = parseCAMT(data, account)
	} else {
		file, err = parseCSV(data, account, requested, kept)
	}
	if err != nil {
		return File{}, err
	}
	setKeys(file.Rows)
	return file, nil
}

var byteOrderMark = []byte("\xef\xbb\xbf")

// setKeys gives each row the hash of its content and of how often the same content came before it,
// so the same file adds nothing and two equal bookings both stay.
func setKeys(rows []Row) {
	seen := map[string]int{}
	for i := range rows {
		r := &rows[i]
		// Strings always encode.
		content, _ := json.Marshal([]string{r.BookingDate, r.Amount, r.Currency, r.CounterpartyName, r.CounterpartyIBAN, r.Purpose})
		seen[string(content)]++
		sum := sha256.Sum256([]byte(string(content) + "#" + strconv.Itoa(seen[string(content)])))
		r.Key = "import:" + hex.EncodeToString(sum[:])
	}
}

// encodeRecord writes a record as JSON. It leaves <, > and & as they are: escaped, each would take
// six bytes.
func encodeRecord(values map[string]string) []byte {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	// A map of strings always encodes.
	_ = encoder.Encode(values)
	return bytes.Clone(bytes.TrimSuffix(out.Bytes(), []byte("\n")))
}

// Normalize writes a decimal string with a point in one form: no leading zeros, no zeros at the end
// of the fraction and no negative zero.
func Normalize(amount string) string {
	sign := ""
	if rest, ok := strings.CutPrefix(amount, "-"); ok {
		sign, amount = "-", rest
	}
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(amount, "+"), ".")
	whole = strings.TrimLeft(whole, "0")
	fraction = strings.TrimRight(fraction, "0")
	if whole == "" {
		whole = "0"
	}
	if fraction != "" {
		whole += "." + fraction
	}
	if whole == "0" {
		return whole
	}
	return sign + whole
}

// fits says whether a normalized amount has at most 15 digits before and 4 after the point.
func fits(amount string) bool {
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(amount, "-"), ".")
	return len(whole) <= 15 && len(fraction) <= 4
}

func digits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// text prepares a text of a file for storing.
func text(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, "�"), "\x00", ""))
	n := 0
	for i := range s {
		if n == maxText {
			return s[:i]
		}
		n++
	}
	return s
}

func iban(s string) string {
	return text(strings.ToUpper(strings.ReplaceAll(s, " ", "")))
}
