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

// compared is a counterparty normalized once, to compare it many times.
type compared struct{ name, iban string }

func (p Party) compared() compared { return compared{name: normalizeName(p.Name), iban: p.IBAN} }

// same says that two counterparties are one: by the IBAN when both have one, else by the name.
func (p compared) same(other compared) bool {
	if p.iban != "" && other.iban != "" {
		return p.iban == other.iban
	}
	return p.name != "" && p.name == other.name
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
	// next holds the amounts that extend the series.
	next band
}

func (s *Series) first() *Charge { return s.Charges[0] }

func (s *Series) last() *Charge { return s.Charges[len(s.Charges)-1] }

func days(from, to time.Time) int { return int(to.Sub(from).Hours() / 24) }

func distance(a, b *big.Rat) *big.Rat { return new(big.Rat).Abs(new(big.Rat).Sub(a, b)) }

// band is the range of the amounts that differ by at most some percent from a base. It is computed
// once and compared with many amounts.
type band struct{ low, high *big.Rat }

func around(base *big.Rat, percent int64) band {
	diff := new(big.Rat).Mul(base, big.NewRat(percent, 100))
	return band{low: new(big.Rat).Sub(base, diff), high: new(big.Rat).Add(base, diff)}
}

func (b band) has(amount *big.Rat) bool { return amount.Cmp(b.low) >= 0 && amount.Cmp(b.high) <= 0 }

// within says that amount differs by at most percent from base.
func within(amount, base *big.Rat, percent int64) bool { return around(base, percent).has(amount) }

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
	var all, open []*Series
	for _, c := range group {
		// A series whose latest charge is older than any interval cannot grow any more.
		open = slices.DeleteFunc(open, func(s *Series) bool {
			return days(s.last().Date, c.Date) > intervalRules[Yearly].maxDays
		})
		if s := extend(open, c); s == nil {
			s = &Series{Charges: []*Charge{c}, next: around(c.Amount, 10)}
			all, open = append(all, s), append(open, s)
		}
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
		similar, near := 0, around(s.last().Amount, 10)
		from, _ := slices.BinarySearchFunc(group, s.first().Date, byDate)
		for _, c := range group[from:] {
			if c.Date.After(s.last().Date) {
				break
			}
			if counted[c] == s {
				continue
			}
			// A shop with many different amounts, where two happen to be a year apart.
			if s.Unconfirmed && counted[c] == nil {
				return true
			}
			// Weekly shopping: more charges like these than the series has.
			if near.has(c.Amount) {
				if similar++; similar > len(s.Charges) {
					return true
				}
			}
		}
		return false
	})
}

// byDate finds the first charge of a day in charges sorted by date.
func byDate(c *Charge, day time.Time) int { return c.Date.Compare(day) }

// extend adds a charge to the open series that fits it best and returns it, or nil when none fits.
func extend(open []*Series, c *Charge) *Series {
	var best *Series
	var bestInterval Interval
	for _, s := range open {
		interval, ok := follows(s, c)
		if !ok || !s.next.has(c.Amount) {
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
	if best != nil {
		best.Interval = bestInterval
		best.Charges = append(best.Charges, c)
		best.next = around(c.Amount, 10)
	}
	return best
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
