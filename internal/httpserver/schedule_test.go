// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/api/gen"
	"github.com/ostendorf-cloud/fintrack/internal/bankstub"
	"github.com/ostendorf-cloud/fintrack/internal/connection"
)

// hoursPass moves every run back, as if this many hours had passed since.
func (f *fixture) hoursPass(t *testing.T, hours int) {
	t.Helper()
	f.exec(t, "UPDATE sync_runs SET created_at = created_at - make_interval(hours => $1), finished_at = finished_at - make_interval(hours => $1)", hours)
}

// queueDue runs the schedule and returns how many scheduled runs wait.
func queueDue(t *testing.T, f *fixture, service *connection.Service) int {
	t.Helper()
	if err := service.QueueDue(context.WithoutCancel(t.Context())); err != nil {
		t.Fatal(err)
	}
	return f.count(t, "SELECT count(*) FROM sync_runs WHERE scheduled AND state = 'queued'")
}

// near reports whether at is within a minute of now plus in.
func near(at *time.Time, in time.Duration) bool {
	return at != nil && at.Sub(time.Now().Add(in)).Abs() < time.Minute
}

func TestTheScheduleQueuesADueConnectionOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	if !near(c.NextScheduledSyncAt, 8*time.Hour) {
		t.Errorf("next run %v after a sync", c.NextScheduledSyncAt)
	}
	f.hoursPass(t, 7)
	if n := queueDue(t, f, f.connections); n != 0 {
		t.Fatalf("%d runs before the connection is due", n)
	}
	f.hoursPass(t, 2)
	// Due, and its time has passed.
	if at := p.connection().NextScheduledSyncAt; at == nil || at.After(time.Now()) {
		t.Errorf("next run %v of a due connection", at)
	}
	removed := connection.New(connection.Options{Pool: f.pool, Now: f.clock.Now, Allowed: func(email string) bool { return email != ada }})
	if n := queueDue(t, f, removed); n != 0 {
		t.Fatalf("%d runs for a person who is no longer allowed", n)
	}
	for range 2 {
		if n := queueDue(t, f, f.connections); n != 1 {
			t.Fatalf("%d runs, want one, log: %s", n, f.log)
		}
	}
	if at := p.connection().NextScheduledSyncAt; at != nil {
		t.Errorf("next run %v while one waits", at)
	}
	f.run(t)
	if run := p.connection().LastRun; run.State != "succeeded" {
		t.Errorf("run %+v, log: %s", run, f.log)
	}
}

func TestTheScheduleSkipsAConnectionThatIsNotActive(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*fixture, *person, string){
		"expired": func(f *fixture, p *person, id string) {
			f.bank.ExpireSessions()
			syncNow(p, id)
		},
		"removed": func(_ *fixture, p *person, id string) {
			p.do(http.MethodDelete, "/v1/bank-connections/"+id, nil, http.StatusNoContent, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			end(f, p, p.connect().Id.String())
			f.hoursPass(t, 9)
			if n := queueDue(t, f, f.connections); n != 0 {
				t.Errorf("%d runs", n)
			}
			var list gen.BankConnectionList
			p.get("/v1/bank-connections", &list)
			for _, c := range list.Items {
				if c.NextScheduledSyncAt != nil {
					t.Errorf("next run %v", c.NextScheduledSyncAt)
				}
			}
		})
	}
}

func TestSyncsWaitAfterARateLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	f.bank.SetRateLimited(true)
	syncNow(p, id)
	f.bank.SetRateLimited(false)

	problem := p.refused(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusTooManyRequests, "sync_limit_reached")
	if !near(problem.RetryAt, 6*time.Hour) {
		t.Errorf("retry at %v", problem.RetryAt)
	}
	if c := p.connection(); !near(c.NextSyncPossibleAt, 6*time.Hour) || !near(c.NextScheduledSyncAt, 6*time.Hour) {
		t.Errorf("possible %v, scheduled %v", c.NextSyncPossibleAt, c.NextScheduledSyncAt)
	}
	f.hoursPass(t, 5)
	if n := queueDue(t, f, f.connections); n != 0 {
		t.Fatalf("%d runs during the wait", n)
	}
	// The sync after a consent does not wait.
	if got := p.callback(p.authorize(id)); got != "connected" {
		t.Fatal(got)
	}
	if n := f.count(t, "SELECT count(*) FROM sync_runs WHERE state = 'queued'"); n != 1 {
		t.Fatalf("%d runs after a consent", n)
	}
	f.exec(t, "DELETE FROM sync_runs WHERE state = 'queued'")
	f.hoursPass(t, 2)
	if n := queueDue(t, f, f.connections); n != 1 {
		t.Errorf("%d runs after the wait, log: %s", n, f.log)
	}
}

func TestPendingEntriesAreReplacedByEveryCompleteRead(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()

	first := p.pending()
	if len(first) != 1 || first[0].Amount != bankstub.PendingAmount+"00" || first[0].Purpose != bankstub.ShopPurpose {
		t.Fatalf("pending %+v", first)
	}
	amounts := func() (n int) {
		for _, x := range booked(t, p) {
			if x.Amount == first[0].Amount {
				n++
			}
		}
		return n
	}
	if amounts() != 0 {
		t.Error("a pending entry is among the booked ones")
	}

	// A failed second page keeps the old rows.
	f.bank.FailPage(2)
	syncNow(p, id)
	if got := p.pending(); !slices.ContainsFunc(got, func(x gen.PendingTransaction) bool { return x.Id == first[0].Id }) || len(got) != 1 {
		t.Errorf("after a failed read: %+v", got)
	}
	f.bank.FailPage(0)

	if err := f.bank.BookPending(bankstub.CurrentAccount, "booked-later"); err != nil {
		t.Fatal(err)
	}
	syncNow(p, id)
	if got := p.pending(); len(got) != 0 || amounts() != 1 {
		t.Errorf("after the booking: pending %+v, booked %d times", got, amounts())
	}
}

func TestPendingEntriesGoWithTheConsent(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*fixture, *person, string){
		"removed": func(_ *fixture, p *person, id string) {
			p.do(http.MethodDelete, "/v1/bank-connections/"+id, nil, http.StatusNoContent, nil)
		},
		"expired": func(f *fixture, p *person, id string) {
			f.bank.ExpireSessions()
			syncNow(p, id)
		},
		"revoked": func(f *fixture, p *person, id string) {
			f.bank.RevokeSessions()
			syncNow(p, id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			id := p.connect().Id.String()
			if len(p.pending()) != 1 {
				t.Fatal("no pending entry")
			}
			end(f, p, id)
			if got := p.pending(); len(got) != 0 {
				t.Errorf("pending %+v, log: %s", got, f.log)
			}
		})
	}
}

// The last write of a running sync is open while the connection loses the account. It must not leave
// rows that no sync replaces.
func TestPendingEntriesOfAnOpenWriteGoWithTheAccount(t *testing.T) {
	t.Parallel()
	type ending func(t *testing.T, f *fixture, p *person, id string) (method, target string)
	for name, tc := range map[string]struct {
		end  ending
		want int
	}{
		"the connection is removed": {want: http.StatusNoContent, end: func(_ *testing.T, _ *fixture, _ *person, id string) (string, string) {
			return http.MethodDelete, "/v1/bank-connections/" + id
		}},
		"a renewal drops the account": {want: http.StatusFound, end: func(t *testing.T, f *fixture, p *person, id string) (string, string) {
			if err := f.bank.Withhold(bankstub.CurrentAccount); err != nil {
				t.Fatal(err)
			}
			return http.MethodGet, p.authorize(id).RequestURI()
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			id := p.connect().Id.String()
			p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)
			method, target := tc.end(t, f, p, id)

			// The sync stops at the insert of the pending entry, before it commits.
			open := f.holdInserts(t, "pending_transactions")
			ctx := context.WithoutCancel(t.Context())
			synced := make(chan error, 1)
			go func() {
				_, err := f.worker.Once(ctx)
				synced <- err
			}()
			until(t, f.waitingForLocks(t, 1))
			ended := make(chan int, 1)
			go func() { ended <- p.send(method, target, nil).Code }()
			until(t, f.waitingForLocks(t, 2))
			open()

			if err := <-synced; err != nil {
				t.Fatal(err)
			}
			if got := <-ended; got != tc.want {
				t.Fatalf("status %d, log: %s", got, f.log)
			}
			if n := f.count(t, "SELECT count(*) FROM pending_transactions"); n != 0 {
				t.Errorf("%d pending rows stay, log: %s", n, f.log)
			}
		})
	}
}

func TestAMemberSeesThePendingEntriesOfHouseholdAccountsOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	p.connect()
	h := makeHousehold(t, p, other)
	if got := other.pending(); len(got) != 0 {
		t.Fatalf("a private account: %+v", got)
	}
	account := p.account(bankstub.CurrentIBAN)
	p.do(http.MethodPut, "/v1/accounts/"+account.Id.String()+"/assignment", map[string]any{"household_id": h.Id}, http.StatusOK, nil)
	if got := other.pending(); len(got) != 1 || got[0].SpaceId != h.Id {
		t.Errorf("a household account: %+v", got)
	}
}

func TestTheWorkerRunsTheSchedule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	f.hoursPass(t, 9)

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.worker.Run(ctx)
	}()
	defer func() {
		stop()
		<-done
	}()
	until(t, func() bool {
		return f.count(t, "SELECT count(*) FROM sync_runs WHERE scheduled AND state = 'succeeded'") == 1
	})
}
