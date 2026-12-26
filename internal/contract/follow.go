// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
)

// NoticeUnit is the unit of a notice period.
type NoticeUnit string

// The units of a notice period.
const (
	Day   NoticeUnit = "day"
	Week  NoticeUnit = "week"
	Month NoticeUnit = "month"
)

// Terms are the values of a contract that a person enters.
type Terms struct {
	AccountID uuid.UUID
	Name      string
	// Amount is a decimal string above zero.
	Amount   string
	Currency string
	Interval Interval
	Due      time.Time
	// NoticeCount and NoticeUnit are both set or both zero.
	NoticeCount int
	NoticeUnit  NoticeUnit
	// Ends is the zero time without an end date.
	Ends time.Time
	// RenewalMonths is how long the contract renews itself by after Ends, or zero when the end is
	// final.
	RenewalMonths int
	PriceNote     string
	Saving        bool
	Party         Party
}

// Contract is a stored contract.
type Contract struct {
	ID, SpaceID uuid.UUID
	// Household says that the account belongs to the household.
	Household bool
	// Share is the own part of the account, from 0 to 1.
	Share *big.Rat
	Terms
}

// State is a contract as the charges have left it. Its Amount is the current one.
type State struct {
	Contract
	// LastCharge is the zero time when no charge was recognized.
	LastCharge time.Time
	// CancelBy is the zero time without an end date or a notice period.
	CancelBy time.Time
	Ended    bool

	// The next due date is anchor plus steps intervals, so that a short month does not move the day
	// for good.
	anchor time.Time
	steps  int
	// earliest is the amount of the first charge that was claimed, or nil.
	earliest *big.Rat
}

// NextDue is the next due date.
func (s *State) NextDue() time.Time { return s.due(0) }

// due is the due date n intervals after the next one.
func (s *State) due(n int) time.Time {
	return addMonths(s.anchor, (s.steps+n)*intervalRules[s.Interval].months)
}

// final says that nothing is expected after day.
func (s *State) final(day time.Time) bool {
	return !s.Ends.IsZero() && s.RenewalMonths == 0 && day.After(s.Ends)
}

// MyAmount is the own part of one payment, with two decimals.
func (s *State) MyAmount() string {
	return new(big.Rat).Mul(rat(s.Amount), s.Share).FloatString(2)
}

// rat reads a decimal string that was checked before or comes from the database.
func rat(text string) *big.Rat {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return new(big.Rat)
	}
	return r
}

// addMonths keeps the day, or takes the last day of a shorter month.
func addMonths(day time.Time, months int) time.Time {
	y, m, d := day.Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 0, min(d, first.AddDate(0, 1, -1).Day())-1)
}

// partyKey is an account, a currency and the name or IBAN of a counterparty.
type partyKey struct {
	account         uuid.UUID
	currency, value string
}

// onDay are the charges of one counterparty on one day. later are those that a detected series
// holds after its first one.
type onDay struct {
	date         time.Time
	first, later *ladder[*Charge, *big.Rat]
}

// index finds the charges of a counterparty without looking at the others. Each list is by date.
type index struct {
	byIBAN, byName map[partyKey][]onDay
	// bare are the charges without an IBAN, by name: they also match a counterparty with one.
	bare map[partyKey][]onDay
}

func newIndex(charges []*Charge, series []*Series) index {
	later := map[uuid.UUID]bool{}
	for _, s := range series {
		for _, c := range s.Charges[1:] {
			later[c.ID] = true
		}
	}
	byIBAN, byName, bare := map[partyKey][]*Charge{}, map[partyKey][]*Charge{}, map[partyKey][]*Charge{}
	for _, c := range slices.SortedFunc(slices.Values(charges), compareCharges) {
		p := c.Party.compared()
		if p.iban != "" {
			k := partyKey{c.AccountID, c.Currency, p.iban}
			byIBAN[k] = append(byIBAN[k], c)
		}
		if p.name != "" {
			k := partyKey{c.AccountID, c.Currency, p.name}
			byName[k] = append(byName[k], c)
			if p.iban == "" {
				bare[k] = append(bare[k], c)
			}
		}
	}
	days := func(lists map[partyKey][]*Charge) map[partyKey][]onDay {
		out := make(map[partyKey][]onDay, len(lists))
		for k, list := range lists {
			out[k] = byDay(list, later)
		}
		return out
	}
	return index{byIBAN: days(byIBAN), byName: days(byName), bare: days(bare)}
}

// byDay splits charges sorted by date into their days.
func byDay(list []*Charge, later map[uuid.UUID]bool) []onDay {
	amount := func(c *Charge) *big.Rat { return c.Amount }
	var out []onDay
	for len(list) > 0 {
		date := list[0].Date
		var first, rest []*Charge
		for len(list) > 0 && list[0].Date.Equal(date) {
			if later[list[0].ID] {
				rest = append(rest, list[0])
			} else {
				first = append(first, list[0])
			}
			list = list[1:]
		}
		out = append(out, onDay{
			date,
			newLadder(first, amount, (*big.Rat).Cmp, compareCharges),
			newLadder(rest, amount, (*big.Rat).Cmp, compareCharges),
		})
	}
	return out
}

// lists returns the charges of the counterparties that are the same as p, in one or two lists.
func (i index) lists(account uuid.UUID, currency string, p compared) [2][]onDay {
	name := partyKey{account, currency, p.name}
	if p.iban == "" {
		return [2][]onDay{i.byName[name]}
	}
	return [2][]onDay{i.byIBAN[partyKey{account, currency, p.iban}], i.bare[name]}
}

// follower claims the charges of contracts.
type follower struct {
	charges index
	claimed map[uuid.UUID]bool
}

// Follow follows the contracts in the order of their IDs and returns their states, and the IDs of
// the charges they claimed.
func Follow(contracts []Contract, charges []*Charge, series []*Series, today time.Time) ([]State, map[uuid.UUID]bool) {
	f := follower{charges: newIndex(charges, series), claimed: map[uuid.UUID]bool{}}
	sorted := slices.Clone(contracts)
	slices.SortFunc(sorted, func(a, b Contract) int { return slices.Compare(a.ID[:], b.ID[:]) })
	out := make([]State, 0, len(sorted))
	for _, c := range sorted {
		out = append(out, f.follow(c, today))
	}
	return out, f.claimed
}

func (f *follower) follow(c Contract, today time.Time) State {
	s := State{Contract: c, anchor: c.Due}
	rule := intervalRules[c.Interval]
	party := c.Party.compared()
	if charge := f.claim(&s, party, addMonths(c.Due, -rule.months)); charge != nil {
		s.LastCharge, s.earliest = charge.Date, charge.Amount
	}
	for due := s.NextDue(); !s.final(due); due = s.NextDue() {
		if charge := f.claim(&s, party, due); charge != nil {
			s.Amount, s.LastCharge = charge.Text, charge.Date
			s.anchor, s.steps = charge.Date, 1
			s.earliest = cmp.Or(s.earliest, charge.Amount)
		} else if days(due, today) > rule.window {
			s.steps++
		} else {
			break
		}
	}
	s.Ended = s.final(today)
	s.CancelBy = cancelBy(c.Terms, today)
	return s
}

// claim takes the charge that pays the due date best, or returns nil. A charge within 10 % of the
// current amount wins. Without one, a charge within 50 % counts when it is no later charge of a
// series: a price jump starts a new series, and a second contract has an older one.
//
// Only the charges nearest to the amount are looked at, on each day of the window.
func (f *follower) claim(s *State, party compared, due time.Time) *Charge {
	window := intervalRules[s.Interval].window
	from, to := due.AddDate(0, 0, -window), due.AddDate(0, 0, window)
	amount := rat(s.Amount)
	small, wide := around(amount, 10), around(amount, 50)
	gone := func(c *Charge) bool { return f.claimed[c.ID] }
	var near, far []*Charge
	for _, list := range f.charges.lists(s.AccountID, s.Currency, party) {
		i, _ := slices.BinarySearchFunc(list, from, func(d onDay, day time.Time) int { return d.date.Compare(day) })
		for ; i < len(list) && !list[i].date.After(to); i++ {
			for _, l := range []*ladder[*Charge, *big.Rat]{list[i].first, list[i].later} {
				above, below := l.nearest(amount, gone)
				for _, n := range []int{above, below} {
					if n < 0 {
						continue
					}
					switch c := l.items[n]; {
					case small.has(c.Amount):
						near = append(near, c)
					case l == list[i].first && wide.has(c.Amount):
						far = append(far, c)
					}
				}
			}
		}
	}
	if len(near) == 0 {
		near = far
	}
	if len(near) == 0 {
		return nil
	}
	best := slices.MinFunc(near, func(a, b *Charge) int {
		return cmp.Or(
			distance(a.Amount, amount).Cmp(distance(b.Amount, amount)),
			cmp.Compare(abs(days(due, a.Date)), abs(days(due, b.Date))),
			compareCharges(a, b),
		)
	})
	f.claimed[best.ID] = true
	return best
}

func abs(n int) int { return max(n, -n) }

// cancelBy is the latest day to give notice. For a contract that renews itself it is the one of the
// first term for which notice can still be given.
func cancelBy(t Terms, today time.Time) time.Time {
	if t.Ends.IsZero() || t.NoticeCount == 0 {
		return time.Time{}
	}
	for term := 0; ; term++ {
		end := addMonths(t.Ends, term*t.RenewalMonths)
		var day time.Time
		switch t.NoticeUnit {
		case Day:
			day = end.AddDate(0, 0, -t.NoticeCount)
		case Week:
			day = end.AddDate(0, 0, -7*t.NoticeCount)
		case Month:
			day = addMonths(end, -t.NoticeCount)
		}
		if t.RenewalMonths == 0 || !day.Before(today) {
			return day
		}
	}
}

// Rejection is a suggestion a person turned down.
type Rejection struct {
	ID, SpaceID, AccountID uuid.UUID
	Party                  Party
	Amount                 string
	Currency               string
	Interval               Interval
	LastCharge             time.Time
}

// rejectionKey is what a rejection and a series must share, apart from the dates and amounts.
type rejectionKey struct {
	partyKey
	interval Interval
}

type dayOfKey struct {
	rejectionKey
	day time.Time
}

// turnedDown finds the rejections of a series without looking at the others. A rejected series is
// covered when it has a charge on the last day of the rejection within 10 % of its amount, or, to
// keep it away after a price jump, when it starts after that day within 50 % of the amount.
type turnedDown struct {
	// waiting are the rejections by last charge. earlier holds the amounts of those that lie before
	// the series asked about, sorted.
	waiting map[rejectionKey][]Rejection
	earlier map[rejectionKey][]*big.Rat
	// on are the sorted amounts by the day of the last charge.
	on map[dayOfKey][]*big.Rat
}

// The keys of keyName hold every name, those of keyBare only the names of rejections without an IBAN.
const keyIBAN, keyName, keyBare = "iban:", "name:", "bare:"

func newTurnedDown(rejections []Rejection) turnedDown {
	t := turnedDown{waiting: map[rejectionKey][]Rejection{}, earlier: map[rejectionKey][]*big.Rat{}, on: map[dayOfKey][]*big.Rat{}}
	sorted := slices.Clone(rejections)
	slices.SortFunc(sorted, func(a, b Rejection) int { return a.LastCharge.Compare(b.LastCharge) })
	for _, r := range sorted {
		p := r.Party.compared()
		var values []string
		if p.iban != "" {
			values = append(values, keyIBAN+p.iban)
		}
		if p.name != "" {
			values = append(values, keyName+p.name)
			if p.iban == "" {
				values = append(values, keyBare+p.name)
			}
		}
		for _, value := range values {
			k := rejectionKey{partyKey{r.AccountID, r.Currency, value}, r.Interval}
			t.waiting[k] = append(t.waiting[k], r)
			d := dayOfKey{k, r.LastCharge}
			t.on[d] = insert(t.on[d], rat(r.Amount))
		}
	}
	return t
}

// insert adds an amount to sorted ones.
func insert(amounts []*big.Rat, amount *big.Rat) []*big.Rat {
	i, _ := slices.BinarySearchFunc(amounts, amount, (*big.Rat).Cmp)
	return slices.Insert(amounts, i, amount)
}

// anyWithin says that one of the sorted amounts lies from low to high.
func anyWithin(amounts []*big.Rat, low, high *big.Rat) bool {
	i, _ := slices.BinarySearchFunc(amounts, low, (*big.Rat).Cmp)
	return i < len(amounts) && amounts[i].Cmp(high) <= 0
}

// covers says that a series is a rejected one. The series are asked about in the order they start.
func (t turnedDown) covers(s *Series) bool {
	last, first := s.last(), s.first()
	p := last.Party.compared()
	values := []string{keyName + p.name}
	if p.iban != "" {
		values = []string{keyIBAN + p.iban, keyBare + p.name}
	}
	times := func(amount *big.Rat, num, den int64) *big.Rat { return new(big.Rat).Mul(amount, big.NewRat(num, den)) }
	for _, value := range values {
		k := rejectionKey{partyKey{last.AccountID, last.Currency, value}, s.Interval}
		waiting := t.waiting[k]
		if waiting == nil {
			continue
		}
		for len(waiting) > 0 && waiting[0].LastCharge.Before(first.Date) {
			t.earlier[k] = insert(t.earlier[k], rat(waiting[0].Amount))
			waiting = waiting[1:]
		}
		// Empty but not nil when all are earlier, so the key is still looked at.
		t.waiting[k] = waiting
		// |first - r| <= r / 2
		if anyWithin(t.earlier[k], times(first.Amount, 2, 3), times(first.Amount, 2, 1)) {
			return true
		}
		// |charge - r| <= r / 10
		if slices.ContainsFunc(s.Charges, func(c *Charge) bool {
			amounts := t.on[dayOfKey{k, c.Date}]
			return amounts != nil && anyWithin(amounts, times(c.Amount, 10, 11), times(c.Amount, 10, 9))
		}) {
			return true
		}
	}
	return false
}

// Offered returns the series to suggest, by the ID of their latest charge: not paid by a contract,
// not rejected and not older than the grace period.
func Offered(series []*Series, claimed map[uuid.UUID]bool, rejections []Rejection, today time.Time) []*Series {
	turned := newTurnedDown(rejections)
	var out []*Series
	for _, s := range slices.SortedFunc(slices.Values(series), func(a, b *Series) int { return a.first().Date.Compare(b.first().Date) }) {
		if claimed[s.last().ID] || days(s.last().Date, today) > intervalRules[s.Interval].grace {
			continue
		}
		if !turned.covers(s) {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b *Series) int { return slices.Compare(a.last().ID[:], b.last().ID[:]) })
	return out
}
