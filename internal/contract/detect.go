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
	// rank is the one of the latest amount among the amounts of the counterparty. A charge extends
	// the series when its rank is at least low and below high.
	rank, low, high int
	// order counts the series of a counterparty in the order they started.
	order int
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

// detectGroup finds the series among the sorted charges of one counterparty. Its work per charge
// does not grow with the number of series, so many payments to one counterparty stay cheap.
func detectGroup(group []*Charge) []*Series {
	var all []*Series
	amounts := rankAmounts(group)
	open := openSeries{waiting: map[seriesDay][]*Series{}, ladders: map[seriesDay]*ladder[*Series, int]{}}
	for _, c := range group {
		rank := amounts.from(c.Amount)
		s := open.extend(c, rank)
		if s == nil {
			s = &Series{Charges: []*Charge{c}, order: len(all)}
			all = append(all, s)
		}
		near := around(c.Amount, 10)
		s.rank, s.low, s.high = rank, amounts.from(near.low), amounts.after(near.high)
		open.add(s)
	}
	counted := map[*Charge]*Series{}
	var series []*Series
	for _, s := range all {
		if len(s.Charges) >= 3 || (s.Interval == Yearly && len(s.Charges) == 2) {
			s.Unconfirmed = s.Interval == Yearly && len(s.Charges) == 2
			series = append(series, s)
			for _, c := range s.Charges {
				counted[c] = s
			}
		}
	}
	return withoutShopping(group, amounts, series, counted)
}

// ranked are the amounts of a group, sorted. Ranks compare much faster than the amounts.
type ranked []*big.Rat

func rankAmounts(group []*Charge) ranked {
	out := make(ranked, len(group))
	for i, c := range group {
		out[i] = c.Amount
	}
	slices.SortFunc(out, (*big.Rat).Cmp)
	return out
}

// from is the number of amounts below amount, which is the rank of the amount.
func (r ranked) from(amount *big.Rat) int {
	i, _ := slices.BinarySearchFunc(r, amount, (*big.Rat).Cmp)
	return i
}

// after is the number of amounts up to amount.
func (r ranked) after(amount *big.Rat) int {
	i, _ := slices.BinarySearchFunc(r, amount, func(a, b *big.Rat) int { return cmp.Or(a.Cmp(b), -1) })
	return i
}

// seriesDay is where an open series waits for its next charge: the day of its latest one, and its
// interval once the second charge fixed it.
type seriesDay struct {
	day      int64
	interval Interval
}

func dayNumber(t time.Time) int64 { return t.Unix() / (24 * 60 * 60) }

// openSeries finds the series a charge can extend by day and amount.
type openSeries struct {
	// waiting are the series of a day until the first later charge looks at them. By then the day
	// is over, as the shortest interval is longer than a day, so none is added after.
	waiting map[seriesDay][]*Series
	ladders map[seriesDay]*ladder[*Series, int]
}

func (o openSeries) add(s *Series) {
	k := seriesDay{dayNumber(s.last().Date), s.Interval}
	o.waiting[k] = append(o.waiting[k], s)
}

func (o openSeries) on(k seriesDay) *ladder[*Series, int] {
	if l := o.ladders[k]; l != nil || o.waiting[k] == nil {
		return l
	}
	l := newLadder(o.waiting[k], func(s *Series) int { return s.rank }, cmp.Compare[int], preferred)
	o.ladders[k] = l
	return l
}

// preferred puts the longer series first, then the older one.
func preferred(a, b *Series) int {
	return cmp.Or(cmp.Compare(len(b.Charges), len(a.Charges)), cmp.Compare(a.order, b.order))
}

// waitingSeries is an open series found for a charge.
type waitingSeries struct {
	series   *Series
	interval Interval
	ladder   *ladder[*Series, int]
	at       int
}

// extend adds a charge to the open series that fits it best and returns it, or nil when none fits:
// the smallest difference in amount, then the longer series, then the older one.
func (o openSeries) extend(c *Charge, rank int) *Series {
	// The best one with the amount of c or more, and the best one below it.
	var above, below waitingSeries
	today := dayNumber(c.Date)
	for _, interval := range []Interval{Monthly, Quarterly, Yearly} {
		rule := intervalRules[interval]
		for n := rule.minDays; n <= rule.maxDays; n++ {
			// The second charge of a series fixes its interval.
			for _, fixed := range []Interval{"", interval} {
				l := o.on(seriesDay{today - int64(n), fixed})
				if l == nil {
					continue
				}
				// The amounts that fit lie around c, so the nearest one on each side is enough.
				up, down := l.nearest(rank, nil)
				if s := fitting(l, up, rank); s != nil && (above.series == nil ||
					cmp.Or(cmp.Compare(s.rank, above.series.rank), preferred(s, above.series)) < 0) {
					above = waitingSeries{s, interval, l, up}
				}
				if s := fitting(l, down, rank); s != nil && (below.series == nil ||
					cmp.Or(cmp.Compare(below.series.rank, s.rank), preferred(s, below.series)) < 0) {
					below = waitingSeries{s, interval, l, down}
				}
			}
		}
	}
	best := above
	if below.series != nil && (above.series == nil || cmp.Or(
		distance(c.Amount, below.series.last().Amount).Cmp(distance(c.Amount, above.series.last().Amount)),
		preferred(below.series, above.series),
	) < 0) {
		best = below
	}
	if best.series == nil {
		return nil
	}
	best.ladder.take(best.at)
	best.series.Interval = best.interval
	best.series.Charges = append(best.series.Charges, c)
	return best.series
}

// fitting is the series at i when a charge of this rank extends it.
func fitting(l *ladder[*Series, int], i, rank int) *Series {
	if i < 0 || rank < l.items[i].low || rank >= l.items[i].high {
		return nil
	}
	return l.items[i]
}

// counter counts the values added so far that lie below a rank (a Fenwick tree).
type counter []int

func (n counter) add(rank int) {
	for i := rank + 1; i < len(n); i += i & -i {
		n[i]++
	}
}

func (n counter) below(rank int) int {
	sum := 0
	for i := rank; i > 0; i -= i & -i {
		sum += n[i]
	}
	return sum
}

// withoutShopping drops the series that are no contract. It looks at every charge of the group once,
// not once per series.
//
//   - Weekly shopping: between the first and the last charge of a series lie more other charges of
//     about its amount than it has itself.
//   - A shop with many different amounts, where two happen to be a year apart: a charge in that time
//     belongs to no series.
func withoutShopping(group []*Charge, amounts ranked, series []*Series, counted map[*Charge]*Series) []*Series {
	// uncounted[i] is how many of the first i charges belong to no series.
	uncounted := make([]int, len(group)+1)
	for i, c := range group {
		uncounted[i+1] = uncounted[i]
		if counted[c] == nil {
			uncounted[i+1]++
		}
	}
	// A question counts the charges before a position whose amount is near the one of a series.
	type question struct{ series, low, high, sign int }
	questions := make([][]question, len(group)+1)
	drop := make([]bool, len(series))
	similar := make([]int, len(series))
	for n, s := range series {
		from, _ := slices.BinarySearchFunc(group, s.first().Date, byDate)
		to, _ := slices.BinarySearchFunc(group, s.last().Date.AddDate(0, 0, 1), byDate)
		drop[n] = s.Unconfirmed && uncounted[to] > uncounted[from]
		near := around(s.last().Amount, 10)
		low, high := amounts.from(near.low), amounts.after(near.high)
		questions[from] = append(questions[from], question{n, low, high, -1})
		questions[to] = append(questions[to], question{n, low, high, 1})
		for _, c := range s.Charges {
			if near.has(c.Amount) {
				similar[n]--
			}
		}
	}
	seen := make(counter, len(group)+1)
	for i := range questions {
		for _, q := range questions[i] {
			similar[q.series] += q.sign * (seen.below(q.high) - seen.below(q.low))
		}
		if i < len(group) {
			seen.add(amounts.from(group[i].Amount))
		}
	}
	var out []*Series
	for n, s := range series {
		if !drop[n] && similar[n] <= len(s.Charges) {
			out = append(out, s)
		}
	}
	return out
}

// byDate finds the first charge of a day in charges sorted by date.
func byDate(c *Charge, day time.Time) int { return c.Date.Compare(day) }
