// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Interval is how often a contract is paid.
type Interval string

// The intervals.
const (
	Monthly   Interval = "monthly"
	Quarterly Interval = "quarterly"
	Yearly    Interval = "yearly"
)

// historyYears is how far back detection looks.
const historyYears = 3

type intervalRule struct {
	months, minDays, maxDays int
	// grace is how old the latest charge of a suggested series may be, in days.
	grace int
	// window is how far from a due date a charge still pays it, in days.
	window int
}

var intervalRules = map[Interval]intervalRule{
	Monthly:   {months: 1, minDays: 25, maxDays: 35, grace: 45, window: 14},
	Quarterly: {months: 3, minDays: 85, maxDays: 98, grace: 120, window: 30},
	Yearly:    {months: 12, minDays: 355, maxDays: 375, grace: 400, window: 45},
}

// Charge is a booked outgoing payment.
type Charge struct {
	ID, AccountID, SpaceID uuid.UUID
	Date                   time.Time
	// Amount is above zero, and Text is the same as a decimal string.
	Amount   *big.Rat
	Text     string
	Currency string
	Party    Party
	Saving   bool
}

// Party is a counterparty as the bank or file names it.
type Party struct{ Name, IBAN string }

// NewParty is a counterparty of a transaction, in a form a contract and a rejection can store: the
// name and the IBAN are shortened to their limits. A file can hold an account number such as
// 1234567/890 in place of an IBAN, so only letters and digits stay. An IBAN equal to the one of
// the account itself counts as none.
func NewParty(name, iban, accountIBAN string) Party {
	number := accountNumber(iban)
	if number == accountNumber(accountIBAN) {
		number = ""
	}
	return Party{Name: shorten(name, maxCounterparty), IBAN: number[:min(len(number), maxIBAN)]}
}

// accountNumber keeps the letters and digits of a normalized IBAN.
func accountNumber(iban string) string {
	return strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, normalizeIBAN(iban))
}

func normalizeIBAN(iban string) string {
	return strings.ToUpper(strings.Join(strings.Fields(iban), ""))
}

// shorten joins repeated spaces and cuts a text to limit characters.
func shorten(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	n := 0
	for i := range text {
		if n == limit {
			return strings.TrimSpace(text[:i])
		}
		n++
	}
	return text
}

// normalizeName is the form names are compared in. It cuts like NewParty does, so that a stored
// name still matches the longer one of its transactions.
func normalizeName(name string) string {
	return strings.ToLower(shorten(name, maxCounterparty))
}

// same says that two counterparties are one: by the IBAN when both have one, else by the name.
func (p Party) same(other Party) bool {
	if p.IBAN != "" && other.IBAN != "" {
		return p.IBAN == other.IBAN
	}
	name := normalizeName(p.Name)
	return name != "" && name == normalizeName(other.Name)
}

// group is the key detection collects the charges of a counterparty by, empty without name and IBAN.
func (p Party) group() string {
	if p.IBAN != "" {
		return "iban:" + p.IBAN
	}
	if name := normalizeName(p.Name); name != "" {
		return "name:" + name
	}
	return ""
}

// Series is a row of charges that come back at an interval.
type Series struct {
	// Charges are by date and ID.
	Charges  []*Charge
	Interval Interval
	// Unconfirmed marks a yearly series that rests on two charges only.
	Unconfirmed bool
}

func (s *Series) first() *Charge { return s.Charges[0] }

func (s *Series) last() *Charge { return s.Charges[len(s.Charges)-1] }

func days(from, to time.Time) int { return int(to.Sub(from).Hours() / 24) }

func distance(a, b *big.Rat) *big.Rat { return new(big.Rat).Abs(new(big.Rat).Sub(a, b)) }

// within says that amount differs by at most percent from base.
func within(amount, base *big.Rat, percent int64) bool {
	return distance(amount, base).Cmp(new(big.Rat).Mul(base, big.NewRat(percent, 100))) <= 0
}

func compareCharges(a, b *Charge) int {
	return cmp.Or(a.Date.Compare(b.Date), slices.Compare(a.ID[:], b.ID[:]))
}

// Detect finds the series in the charges of the last three years, per account, currency and
// counterparty. A series that ended is among them.
func Detect(charges []*Charge, today time.Time) []*Series {
	type key struct {
		account         uuid.UUID
		currency, party string
	}
	from := addMonths(today, -12*historyYears)
	sorted := slices.Clone(charges)
	slices.SortFunc(sorted, compareCharges)
	groups := map[key][]*Charge{}
	var keys []key
	for _, c := range sorted {
		party := c.Party.group()
		if party == "" || c.Date.Before(from) {
			continue
		}
		k := key{c.AccountID, c.Currency, party}
		if groups[k] == nil {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], c)
	}
	var out []*Series
	for _, k := range keys {
		out = append(out, detectGroup(groups[k])...)
	}
	return out
}

// detectGroup finds the series among the sorted charges of one counterparty.
func detectGroup(group []*Charge) []*Series {
	var all []*Series
	for _, c := range group {
		extend(&all, c)
	}
	counted := map[*Charge]*Series{}
	var series []*Series
	for _, s := range all {
		if len(s.Charges) >= 3 || (s.Interval == Yearly && len(s.Charges) == 2) {
			series = append(series, s)
			for _, c := range s.Charges {
				counted[c] = s
			}
		}
	}
	return slices.DeleteFunc(series, func(s *Series) bool {
		s.Unconfirmed = s.Interval == Yearly && len(s.Charges) == 2
		similar := 0
		for _, c := range group {
			if slices.Contains(s.Charges, c) || c.Date.Before(s.first().Date) || c.Date.After(s.last().Date) {
				continue
			}
			// A shop with many different amounts, where two happen to be a year apart.
			if s.Unconfirmed && counted[c] == nil {
				return true
			}
			if within(c.Amount, s.last().Amount, 10) {
				similar++
			}
		}
		// Weekly shopping: more charges like these than the series has.
		return similar > len(s.Charges)
	})
}

// extend adds a charge to the open series that fits it best, or starts a new one.
func extend(all *[]*Series, c *Charge) {
	var best *Series
	var bestInterval Interval
	for _, s := range *all {
		interval, ok := follows(s, c)
		if !ok || !within(c.Amount, s.last().Amount, 10) {
			continue
		}
		// The series are in the order they started, so an equal one does not replace an older one.
		if best != nil {
			order := distance(c.Amount, s.last().Amount).Cmp(distance(c.Amount, best.last().Amount))
			if order > 0 || (order == 0 && len(s.Charges) <= len(best.Charges)) {
				continue
			}
		}
		best, bestInterval = s, interval
	}
	if best == nil {
		*all = append(*all, &Series{Charges: []*Charge{c}})
		return
	}
	best.Interval = bestInterval
	best.Charges = append(best.Charges, c)
}

// follows says which interval lies between the latest charge of a series and c. The second charge
// of a series fixes its interval.
func follows(s *Series, c *Charge) (Interval, bool) {
	n := days(s.last().Date, c.Date)
	for _, interval := range []Interval{Monthly, Quarterly, Yearly} {
		if s.Interval != "" && s.Interval != interval {
			continue
		}
		if r := intervalRules[interval]; n >= r.minDays && n <= r.maxDays {
			return interval, true
		}
	}
	return "", false
}
