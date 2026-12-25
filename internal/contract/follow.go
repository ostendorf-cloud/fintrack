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

// index finds the charges of a counterparty without looking at the others. Each list is by date.
type index struct {
	byIBAN, byName map[partyKey][]*Charge
	// bare are the charges without an IBAN, by name: they also match a counterparty with one.
	bare map[partyKey][]*Charge
}

func newIndex(charges []*Charge) index {
	i := index{byIBAN: map[partyKey][]*Charge{}, byName: map[partyKey][]*Charge{}, bare: map[partyKey][]*Charge{}}
	for _, c := range slices.SortedFunc(slices.Values(charges), compareCharges) {
		p := c.Party.compared()
		if p.iban != "" {
			k := partyKey{c.AccountID, c.Currency, p.iban}
			i.byIBAN[k] = append(i.byIBAN[k], c)
		}
		if p.name != "" {
			k := partyKey{c.AccountID, c.Currency, p.name}
			i.byName[k] = append(i.byName[k], c)
			if p.iban == "" {
				i.bare[k] = append(i.bare[k], c)
			}
		}
	}
	return i
}

// lists returns the charges of the counterparties that are the same as p, in one or two lists.
func (i index) lists(account uuid.UUID, currency string, p compared) [2][]*Charge {
	name := partyKey{account, currency, p.name}
	if p.iban == "" {
		return [2][]*Charge{i.byName[name]}
	}
	return [2][]*Charge{i.byIBAN[partyKey{account, currency, p.iban}], i.bare[name]}
}

// follower claims the charges of contracts.
type follower struct {
	charges index
	// later are the charges that a detected series holds after its first one.
	later   map[uuid.UUID]bool
	claimed map[uuid.UUID]bool
}

// Follow follows the contracts in the order of their IDs and returns their states, and the IDs of
// the charges they claimed.
func Follow(contracts []Contract, charges []*Charge, series []*Series, today time.Time) ([]State, map[uuid.UUID]bool) {
	f := follower{charges: newIndex(charges), later: map[uuid.UUID]bool{}, claimed: map[uuid.UUID]bool{}}
	for _, s := range series {
		for _, c := range s.Charges[1:] {
			f.later[c.ID] = true
		}
	}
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
		s.LastCharge = charge.Date
	}
	for due := s.NextDue(); !s.final(due); due = s.NextDue() {
		if charge := f.claim(&s, party, due); charge != nil {
			s.Amount, s.LastCharge = charge.Text, charge.Date
			s.anchor, s.steps = charge.Date, 1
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
func (f *follower) claim(s *State, party compared, due time.Time) *Charge {
	window := intervalRules[s.Interval].window
	from, to := due.AddDate(0, 0, -window), due.AddDate(0, 0, window)
	var candidates []*Charge
	for _, list := range f.charges.lists(s.AccountID, s.Currency, party) {
		i, _ := slices.BinarySearchFunc(list, from, byDate)
		for ; i < len(list) && !list[i].Date.After(to); i++ {
			if !f.claimed[list[i].ID] {
				candidates = append(candidates, list[i])
			}
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	amount := rat(s.Amount)
	small, wide := around(amount, 10), around(amount, 50)
	var near, far []*Charge
	for _, c := range candidates {
		switch {
		case small.has(c.Amount):
			near = append(near, c)
		case !f.later[c.ID] && wide.has(c.Amount):
			far = append(far, c)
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

// covers says that a series is the rejected one, also after a price jump. rejected and party are
// the normalized counterparties of the two.
func (r Rejection) covers(s *Series, rejected, party compared) bool {
	last := s.last()
	if r.AccountID != last.AccountID || r.Currency != last.Currency || r.Interval != s.Interval || !rejected.same(party) {
		return false
	}
	amount := rat(r.Amount)
	if first := s.first(); first.Date.After(r.LastCharge) {
		return within(first.Amount, amount, 50)
	}
	return slices.ContainsFunc(s.Charges, func(c *Charge) bool {
		return c.Date.Equal(r.LastCharge) && within(c.Amount, amount, 10)
	})
}

// Offered returns the series to suggest, by the ID of their latest charge: not paid by a contract,
// not rejected and not older than the grace period.
func Offered(series []*Series, claimed map[uuid.UUID]bool, rejections []Rejection, today time.Time) []*Series {
	parties := make([]compared, len(rejections))
	for i, r := range rejections {
		parties[i] = r.Party.compared()
	}
	var out []*Series
	for _, s := range series {
		if claimed[s.last().ID] || days(s.last().Date, today) > intervalRules[s.Interval].grace {
			continue
		}
		party, rejected := s.last().Party.compared(), false
		for i, r := range rejections {
			if rejected = r.covers(s, parties[i], party); rejected {
				break
			}
		}
		if !rejected {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b *Series) int { return slices.Compare(a.last().ID[:], b.last().ID[:]) })
	return out
}
