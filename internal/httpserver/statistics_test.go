// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

const (
	giroIBAN  = "DE89370400440532013000"
	jointIBAN = "DE02120300000000202051"
	chosen    = "2025-06"
)

func (p *person) newAccount(name, currency, iban string) gen.Account {
	p.t.Helper()
	body := map[string]any{"name": name, "kind": "current", "currency": currency, "balance": "0", "date": today()}
	if iban != "" {
		body["iban"] = iban
	}
	var a gen.Account
	p.do(http.MethodPost, "/v1/accounts", body, http.StatusCreated, &a)
	return a
}

// share puts an account into the household with these shares in percent, or even ones without any.
func (p *person) share(account, household uuid.UUID, shares map[uuid.UUID]string) {
	p.t.Helper()
	body := map[string]any{"household_id": household}
	if shares != nil {
		list := []map[string]any{}
		for user, percent := range shares {
			list = append(list, map[string]any{"user_id": user, "percent": percent})
		}
		body["shares"] = list
	}
	p.do(http.MethodPut, "/v1/accounts/"+account.String()+"/assignment", body, http.StatusOK, nil)
}

// book enters a transaction and sorts it into a category, when one is given.
func (p *person) book(account uuid.UUID, date, amount, counterparty string, category ...uuid.UUID) gen.Transaction {
	p.t.Helper()
	var t gen.Transaction
	p.do(http.MethodPost, "/v1/transactions", map[string]any{
		"account_id": account, "booking_date": date, "amount": amount, "counterparty_name": counterparty, "purpose": "x",
	}, http.StatusCreated, &t)
	if len(category) > 0 {
		p.setCategory(t, &category[0])
	}
	return t
}

func (p *person) statistics(view, month string) []gen.StatisticsCurrency {
	p.t.Helper()
	var out gen.Statistics
	p.get("/v1/statistics?view="+view+"&month="+month, &out)
	return out.Currencies
}

func (p *person) currency(view, month, currency string) gen.StatisticsCurrency {
	p.t.Helper()
	for _, c := range p.statistics(view, month) {
		if c.Currency == currency {
			return c
		}
	}
	p.t.Fatalf("no %s in the view %s", currency, view)
	return gen.StatisticsCurrency{}
}

// counted adds up what the transactions behind a figure count, over pages of one.
func (p *person) counted(view, query string) (sum string, n int) {
	p.t.Helper()
	total := new(big.Rat)
	cursor := ""
	for {
		var list gen.StatisticsTransactionList
		p.get("/v1/statistics/transactions?limit=1&view="+view+"&"+query+cursor, &list)
		for _, item := range list.Items {
			amount, ok := new(big.Rat).SetString(item.CountedAmount)
			if !ok {
				p.t.Fatalf("amount %q", item.CountedAmount)
			}
			total.Add(total, amount)
			n++
		}
		if list.NextCursor == nil {
			return total.FloatString(2), n
		}
		cursor = "&cursor=" + *list.NextCursor
	}
}

// negated is what a figure of spending or saving adds up to in the list behind it.
func negated(t *testing.T, amount string) string {
	t.Helper()
	r, ok := new(big.Rat).SetString(amount)
	if !ok {
		t.Fatalf("amount %q", amount)
	}
	return r.Neg(r).FloatString(2)
}

func span(currency, figure string) string {
	return "currency=" + currency + "&figure=" + figure + "&from=" + chosen + "&to=" + chosen
}

func ofCategories(ids []uuid.UUID) string {
	if len(ids) == 0 {
		return "&unsorted=true"
	}
	out := ""
	for _, id := range ids {
		out += "&category_id=" + id.String()
	}
	return out
}

func categoryWith(t *testing.T, c gen.StatisticsCurrency, id uuid.UUID) gen.StatisticsCategory {
	t.Helper()
	for _, x := range c.Categories {
		if slices.Contains(x.CategoryIds, id) {
			return x
		}
	}
	t.Fatalf("no category %s in %+v", id, c.Categories)
	return gen.StatisticsCategory{}
}

func unsortedOf(t *testing.T, c gen.StatisticsCurrency) gen.StatisticsCategory {
	t.Helper()
	for _, x := range c.Categories {
		if len(x.CategoryIds) == 0 {
			return x
		}
	}
	t.Fatalf("nothing unsorted in %+v", c.Categories)
	return gen.StatisticsCategory{}
}

func last(months []gen.StatisticsMonth) gen.StatisticsMonth { return months[len(months)-1] }

func text(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}

func TestStatisticsOfAPersonAndAHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	giro := anna.newAccount("Giro", "EUR", giroIBAN)
	joint := anna.newAccount("Joint", "EUR", jointIBAN)
	anna.share(joint.Id, h.Id, nil)

	own, shared := anna.me.PersonalSpaceId, h.Id
	groceries, commonGroceries := anna.category(own, "living.groceries").Id, anna.category(shared, "living.groceries").Id
	living, commonLiving := anna.category(own, "living").Id, anna.category(shared, "living").Id
	savings := anna.category(shared, "savings").Id
	market := anna.addCategory(map[string]any{"space_id": own, "name": "Market", "parent_id": living}).Id
	garden := anna.addCategory(map[string]any{"space_id": own, "kind": "spending", "name": "Garden"}).Id
	commonGarden := anna.addCategory(map[string]any{"space_id": shared, "kind": "spending", "name": "Garden"}).Id

	anna.book(giro.Id, "2025-06-01", "3000", "Employer", anna.category(own, "income.salary").Id)
	transfer := anna.book(giro.Id, "2025-06-02", "-1000", "Joint")
	anna.book(giro.Id, "2025-06-03", "-10.01", "Corner Shop", groceries)
	anna.book(giro.Id, "2025-06-04", "-2", "Stall", market)
	anna.book(giro.Id, "2025-06-04", "-5", "", garden)
	contribution := anna.book(joint.Id, "2025-06-02", "1000", "Anna")
	anna.book(joint.Id, "2025-06-05", "-10.01", "corner shop", commonGroceries)
	anna.book(joint.Id, "2025-06-06", "-10.01", "CORNER SHOP", commonGroceries)
	anna.book(joint.Id, "2025-06-07", "4", "Corner Shop", commonGroceries)
	anna.book(joint.Id, "2025-06-08", "-6", "Nursery", commonGarden)
	anna.book(joint.Id, "2025-06-09", "-200", "Broker", savings)
	anna.book(joint.Id, "2025-06-10", "50", "Broker", savings)
	anna.book(joint.Id, "2025-06-11", "7", "Someone")
	anna.book(joint.Id, "2025-06-12", "-3", "Kiosk")
	// The entry form takes no IBAN, so the two sides of the payment get theirs here.
	f.exec(t, `UPDATE transactions SET counterparty_iban = $1 WHERE id = $2`, jointIBAN, transfer.Id)
	f.exec(t, `UPDATE transactions SET counterparty_iban = $1 WHERE id = $2`, giroIBAN, contribution.Id)
	anna.resort(own)
	anna.resort(shared)
	anna.sorted(transfer.Id, &[]uuid.UUID{anna.category(own, "transfers").Id}[0], "transfer")
	anna.sorted(contribution.Id, &[]uuid.UUID{anna.category(shared, "contributions").Id}[0], "transfer")

	for _, tc := range []struct {
		view string
		want gen.StatisticsMonth
	}{
		// The payment to the joint account is nothing for the person. Twice -10.01 at 50 % is 10.02.
		{"person", gen.StatisticsMonth{Month: chosen, Income: "3003.50", Spending: "29.53", Remaining: "2973.97", Saved: "75.00", SavingsRate: optionalText("99.0")}},
		{"household", gen.StatisticsMonth{Month: chosen, Income: "1007.0000", Spending: "25.0200", Remaining: "981.9800", Saved: "150.0000", SavingsRate: optionalText("97.5")}},
	} {
		c := anna.currency(tc.view, chosen, "EUR")
		if diff := cmp.Diff(tc.want, last(c.Months), cmpAmounts()); diff != "" {
			t.Errorf("%s: %s", tc.view, diff)
		}
		month := last(c.Months)
		// Every figure equals the sum of the list behind it.
		for figure, want := range map[string]string{
			"income": month.Income, "spending": negated(t, month.Spending), "remaining": month.Remaining, "saved": negated(t, month.Saved),
		} {
			if got, _ := anna.counted(tc.view, span("EUR", figure)); got != fixed(t, want) {
				t.Errorf("%s %s: list %s, figure %s", tc.view, figure, got, want)
			}
		}
		for _, category := range c.Categories {
			if got, _ := anna.counted(tc.view, span("EUR", "spending")+ofCategories(category.CategoryIds)); got != negated(t, category.Spent) {
				t.Errorf("%s category %v: list %s, figure %s", tc.view, category.CategoryIds, got, category.Spent)
			}
			for _, sub := range category.Subcategories {
				if got, _ := anna.counted(tc.view, span("EUR", "spending")+ofCategories(sub.CategoryIds)); got != negated(t, sub.Spent) {
					t.Errorf("%s subcategory %v: list %s, figure %s", tc.view, sub.CategoryIds, got, sub.Spent)
				}
			}
		}
		for _, x := range c.Counterparties {
			if got, _ := anna.counted(tc.view, span("EUR", "spending")+"&counterparty="+url.QueryEscape(x.Name)); got != negated(t, x.Spent) {
				t.Errorf("%s counterparty %s: list %s, figure %s", tc.view, x.Name, got, x.Spent)
			}
		}
	}

	person := anna.currency("person", chosen, "EUR")
	// The category of both spaces is one entry, with the refund, and the own subcategory counts in it.
	main := categoryWith(t, person, living)
	if !slices.Contains(main.CategoryIds, commonLiving) || len(main.CategoryIds) != 2 || fixed(t, main.Spent) != "20.03" || len(main.Subcategories) != 2 {
		t.Errorf("living: %+v", main)
	}
	if fixed(t, main.Subcategories[0].Spent) != "18.03" || len(main.Subcategories[0].CategoryIds) != 2 {
		t.Errorf("groceries: %+v", main.Subcategories[0])
	}
	// Own categories of the same name stay apart.
	if x, y := categoryWith(t, person, garden), categoryWith(t, person, commonGarden); fixed(t, x.Spent) != "5.00" || fixed(t, y.Spent) != "3.00" {
		t.Errorf("garden: %+v %+v", x, y)
	}
	if u := unsortedOf(t, person); fixed(t, u.Spent) != "1.50" {
		t.Errorf("unsorted: %+v", u)
	}
	// The case of a name does not count and the newest spelling is shown. A booking without a name is
	// not in the list.
	if first := person.Counterparties[0]; first.Name != "Corner Shop" || fixed(t, first.Spent) != "18.03" {
		t.Errorf("counterparties: %+v", person.Counterparties)
	}
	if slices.ContainsFunc(person.Counterparties, func(x gen.StatisticsCounterparty) bool { return x.Name == "" }) {
		t.Error("a counterparty without a name")
	}

	// A list row holds what was booked beside what counts.
	var list gen.StatisticsTransactionList
	anna.get("/v1/statistics/transactions?view=person&"+span("EUR", "income"), &list)
	if len(list.Items) != 2 || list.Items[0].Transaction.Amount != "7.0000" || fixed(t, list.Items[0].CountedAmount) != "3.50" {
		t.Errorf("income: %+v", list.Items)
	}

	// Ben has only the share of what the household spends.
	if m := last(ben.currency("person", chosen, "EUR").Months); fixed(t, m.Spending) != "12.52" || fixed(t, m.Income) != "3.50" {
		t.Errorf("ben: %+v", m)
	}
	// A share of 0 % shows nothing.
	anna.share(joint.Id, h.Id, map[uuid.UUID]string{anna.me.Id: "100", ben.me.Id: "0"})
	if got := ben.statistics("person", chosen); len(got) != 0 {
		t.Errorf("ben with 0 %%: %+v", got)
	}
	if n := len(ben.statistics("household", chosen)); n != 1 {
		t.Errorf("household of ben: %d currencies", n)
	}
	// The log holds no query, so no counterparty.
	if strings.Contains(strings.ToLower(f.log.String()), "corner") {
		t.Error("a counterparty in the log")
	}
}

func TestStatisticsComparePeriodsPerCurrency(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	health := p.category(space, "health").Id
	// The oldest transaction of each currency decides what can be compared.
	eur, usd, chf := p.newAccount("e", "EUR", ""), p.newAccount("u", "USD", ""), p.newAccount("c", "CHF", "")
	p.book(eur.Id, "2024-05-10", "-1000", "a", health)
	p.book(eur.Id, "2024-06-10", "-120", "a", health)
	p.book(eur.Id, "2025-05-10", "-60", "a", health)
	p.book(eur.Id, "2025-06-10", "-30", "a", health)
	p.book(usd.Id, "2025-03-10", "-900", "a", health)
	p.book(usd.Id, "2025-04-10", "-10", "a", health)
	p.book(usd.Id, "2025-06-10", "-1", "a", health)
	p.book(chf.Id, "2025-06-10", "-1", "a", health)

	all := p.statistics("person", chosen)
	if len(all) != 3 || all[0].Currency != "CHF" || all[1].Currency != "EUR" || all[2].Currency != "USD" {
		t.Fatalf("%+v", all)
	}
	for i, tc := range []struct {
		months                                  int
		first                                   string
		averageMonths                           int
		previous, lastYear, average, savingRate string
	}{
		{1, "2025-06", 0, "null", "null", "null", "null"},
		{13, "2024-06", 12, "60.00", "120.00", "15.00", "null"},
		{4, "2025-03", 2, "0.00", "null", "5.00", "null"},
	} {
		c := all[i]
		x := categoryWith(t, c, health)
		if len(c.Months) != tc.months || c.Months[0].Month != tc.first || c.AverageMonths != tc.averageMonths {
			t.Errorf("%s: %d months from %s, average over %d", c.Currency, len(c.Months), c.Months[0].Month, c.AverageMonths)
		}
		got := []string{rounded(t, x.PreviousMonth), rounded(t, x.SameMonthLastYear), rounded(t, x.Average), text(last(c.Months).SavingsRate)}
		if diff := cmp.Diff([]string{tc.previous, tc.lastYear, tc.average, tc.savingRate}, got); diff != "" {
			t.Errorf("%s: %s", c.Currency, diff)
		}
	}

	// More spent than came in.
	p.book(chf.Id, "2025-06-11", "10", "b", p.category(space, "income").Id)
	p.book(chf.Id, "2025-06-12", "-24", "b", health)
	if rate := last(p.currency("person", chosen, "CHF").Months).SavingsRate; text(rate) != "-150.0" {
		t.Errorf("savings rate %s", text(rate))
	}
	// The average opens the list over the months it covers.
	if got, n := p.counted("person", "currency=EUR&figure=spending&from=2024-06&to=2025-05"); got != "-180.00" || n != 2 {
		t.Errorf("list of the average: %s of %d", got, n)
	}
}

func TestStatisticsCourseOfBalances(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	first, second := p.newAccount("a", "EUR", ""), p.newAccount("b", "EUR", "")
	f.exec(t, `DELETE FROM balances`)
	stored := func(account uuid.UUID, day, amount string) {
		f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency)
			SELECT uuidv7(), space_id, id, $2, $3, 'EUR' FROM accounts WHERE id = $1`, account, day, amount)
	}
	stored(first.Id, "2025-03-31", "500")
	stored(first.Id, "2025-05-10", "700")
	stored(second.Id, "2025-05-31", "40")
	for day, amount := range map[string]string{"2025-02-15": "100", "2025-04-10": "-50", "2025-05-20": "-30", "2025-06-05": "10"} {
		p.book(first.Id, day, amount, "x")
	}

	point := func(month, amount string, computed bool, missing int) gen.StatisticsBalance {
		return gen.StatisticsBalance{Month: month, Amount: amount, Computed: computed, AccountsMissing: missing}
	}
	want := []gen.StatisticsBalance{
		// Before the first stored balance: computed back, and nothing before the oldest transaction.
		point("2025-02", "500.00", true, 1),
		// A stored day.
		point("2025-03", "500.00", false, 1),
		// Between two stored balances.
		point("2025-04", "700.00", false, 1),
		// Entries by hand after the last stored balance.
		point("2025-05", "710.00", false, 0),
		point("2025-06", "720.00", false, 0),
	}
	if diff := cmp.Diff(want, p.currency("person", chosen, "EUR").Balances, cmpAmounts()); diff != "" {
		t.Error(diff)
	}

	// Of the rows from a bank or a file after the last stored balance, only an imported one without a
	// bank entry counts: the others are in a bank balance already.
	batch := uuid.New()
	f.exec(t, `INSERT INTO imports (id, space_id, account_id, format, inserted)
		SELECT $2, space_id, id, 'csv', 2 FROM accounts WHERE id = $1`, first.Id, batch)
	for _, row := range []struct {
		source, amount  string
		importID, match any
	}{
		{"import", "3", batch, nil},
		{"import", "100", batch, "matched"},
		{"bank", "200", nil, nil},
	} {
		f.exec(t, `INSERT INTO transactions (id, space_id, account_id, source, source_key, import_id, matched_key,
				booking_date, amount, currency, raw_payload, key_id)
			SELECT uuidv7(), space_id, id, $2, uuidv7()::text, $3, $4, '2025-06-20', $5, 'EUR', '', ''
			FROM accounts WHERE id = $1`, first.Id, row.source, row.importID, row.match, row.amount)
	}
	want[len(want)-1] = point("2025-06", "723.00", false, 0)
	if diff := cmp.Diff(want, p.currency("person", chosen, "EUR").Balances, cmpAmounts()); diff != "" {
		t.Error(diff)
	}

	// The newest point is what the accounts say, with the share of a household account.
	other := f.signIn(t, grace)
	h := makeHousehold(t, p, other)
	p.share(second.Id, h.Id, nil)
	p.book(second.Id, today(), "-0.01", "x")
	sum := new(big.Rat)
	for _, a := range p.accounts() {
		r, ok := new(big.Rat).SetString(*a.MyBalance)
		if !ok {
			t.Fatal(*a.MyBalance)
		}
		sum.Add(sum, r)
	}
	points := p.currency("person", time.Now().UTC().Format("2006-01"), "EUR").Balances
	if got := fixed(t, points[len(points)-1].Amount); got != sum.FloatString(2) {
		t.Errorf("newest point %s, accounts %s", got, sum.FloatString(2))
	}
}

func TestStatisticsRefusals(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	if got := p.statistics("person", chosen); len(got) != 0 {
		t.Errorf("without accounts: %+v", got)
	}
	list := "/v1/statistics/transactions?view=person&" + span("EUR", "spending")
	p.refused(http.MethodGet, "/v1/statistics?view=household&month="+chosen, nil, 404, "not_found")
	p.refused(http.MethodGet, strings.Replace(list, "person", "household", 1), nil, 404, "not_found")
	eleven := strings.Repeat("&category_id="+uuid.NewString(), 11)
	for _, path := range []string{
		"/v1/statistics?view=person", "/v1/statistics?month=" + chosen, "/v1/statistics?view=all&month=" + chosen,
		"/v1/statistics?view=person&month=2025-13", "/v1/statistics?view=person&month=2025-6",
		"/v1/statistics?view=person&month=0000-01",
		"/v1/statistics/transactions?view=person&currency=EUR&figure=spending&from=2025-06",
		"/v1/statistics/transactions?view=person&currency=EUR&figure=spending&from=2025-06&to=2025-05",
		"/v1/statistics/transactions?view=person&" + span("eur", "spending"),
		"/v1/statistics/transactions?view=person&" + span("EUR", "transfers"),
		list + "&unsorted=true&category_id=" + uuid.NewString(), list + eleven, list + "&category_id=x",
		list + "&counterparty=%00", list + "&cursor=nonsense", list + "&limit=0", list + "&limit=201",
	} {
		p.refused(http.MethodGet, path, nil, 400, "invalid_request")
	}
}

func optionalText(s string) *string { return &s }

// fixed writes an amount with two decimals.
func fixed(t *testing.T, amount string) string {
	t.Helper()
	r, ok := new(big.Rat).SetString(amount)
	if !ok {
		t.Fatalf("amount %q", amount)
	}
	return r.FloatString(2)
}

func rounded(t *testing.T, amount *string) string {
	t.Helper()
	if amount == nil {
		return "null"
	}
	return fixed(t, *amount)
}

// cmpAmounts compares amounts by their value: the database keeps the scale of what it added.
func cmpAmounts() cmp.Option {
	return cmp.Comparer(func(a, b string) bool {
		x, isNumber := new(big.Rat).SetString(a)
		y, other := new(big.Rat).SetString(b)
		if isNumber && other && !strings.Contains(a, "-0") {
			return x.Cmp(y) == 0
		}
		return a == b
	})
}

func TestStatisticsRequestsOfAPersonDoNotAllRunAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)

	// A lock on the categories holds every request that reads the counted transactions.
	ctx := context.WithoutCancel(t.Context())
	lock, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Rollback(ctx) })
	if _, err := lock.Exec(ctx, "LOCK TABLE categories IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}

	const sent = 20
	paths := []string{"/v1/statistics?view=person&month=" + chosen, "/v1/statistics/transactions?view=person&" + span("EUR", "spending")}
	answers := make(chan int, sent)
	for i := range sent {
		go func() { answers <- p.send(http.MethodGet, paths[i%len(paths)], nil).Code }()
	}
	next := func() int {
		t.Helper()
		select {
		case code := <-answers:
			return code
		case <-time.After(20 * time.Second):
			t.Fatal("no answer")
			return 0
		}
	}
	// One runs and ten wait, so the others are answered while the lock is still held.
	for range sent - 11 {
		if code := next(); code != http.StatusTooManyRequests {
			t.Errorf("answered %d while one runs", code)
		}
	}
	until(t, f.waitingForLocks(t, 1))
	if n := f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'"); n != 1 {
		t.Errorf("%d requests hold a connection, want 1", n)
	}
	other.accounts()
	// The contracts have turns of their own.
	contracts := make(chan int, 1)
	go func() { contracts <- p.send(http.MethodGet, "/v1/contract-summary?scope=person", nil).Code }()
	until(t, f.waitingForLocks(t, 2))

	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for range 11 {
		if code := next(); code != http.StatusOK {
			t.Errorf("a waiting request: %d", code)
		}
	}
	if code := <-contracts; code != http.StatusOK {
		t.Errorf("the contracts: %d", code)
	}
}
