// SPDX-License-Identifier: Elastic-2.0

// Package suggestion lets the model of the operator suggest a category for the transactions that no
// rule and no transfer sorted. A suggestion counts nowhere until a person sets it.
//
// No log line and no error of this package holds a text, a name, an amount or an answer: a line
// names ids, the status and the kind of a failure.
package suggestion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/ai"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/metrics"
)

const (
	// interval is how often Run looks for transactions.
	interval = 30 * time.Second
	// announceEvery limits the events of a long run: each makes the open pages read everything again.
	announceEvery = 30 * time.Second
	// lease is longer than a request may take, so two processes never ask for one space at once.
	lease = 4 * time.Minute
	// pause is how long nothing is asked after a failed request.
	pause = 5 * time.Minute
	// skipFor is how long a transaction of a failed request is left out, so that it does not block
	// the others.
	skipFor = time.Hour
	// settleTimeout is what the write after a request may take, also while the server stops.
	settleTimeout = 5 * time.Second
	// dayFormat names a day of the budget, which is one in UTC.
	dayFormat = time.DateOnly
)

// Options are the inputs of a Service.
type Options struct {
	Pool *pgxpool.Pool
	// Provider asks the model. Nil means that no model is set up.
	Provider ai.Provider
	Model    string
	// DailyTokens is the budget of a day for the whole installation.
	DailyTokens int64
	// Allowed reports whether a person with this address may still use the installation. Nil allows
	// everybody.
	Allowed func(email string) bool
	// Metrics counts the requests. Nil counts nothing.
	Metrics *metrics.Metrics
	// Logger is slog.Default() when nil.
	Logger *slog.Logger
	// Now is the clock, time.Now when nil.
	Now func() time.Time
}

// Service keeps the switches of the spaces and asks the model.
type Service struct {
	o Options

	mu          sync.Mutex
	pausedUntil time.Time
	// skipped holds until when a transaction is left out.
	skipped map[uuid.UUID]time.Time
}

// New returns a service.
func New(o Options) *Service {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Service{o: o, skipped: map[uuid.UUID]time.Time{}}
}

func (s *Service) available() bool { return s.o.Provider != nil }

func (s *Service) today() string { return s.o.Now().UTC().Format(dayFormat) }

// Space is the switch of a space.
type Space struct {
	ID      uuid.UUID
	Enabled bool
}

// Status is what the model does for a person.
type Status struct {
	Available bool
	// Model and DailyTokens are empty while no model is set up.
	Model       string
	DailyTokens int64
	// TokensUsed is what the whole installation used today.
	TokensUsed int64
	Spaces     []Space
}

// Status returns the model and the switches of the own spaces.
func (s *Service) Status(ctx context.Context, userID uuid.UUID) (Status, error) {
	out := Status{Available: s.available(), Spaces: []Space{}}
	if out.Available {
		out.Model, out.DailyTokens = s.o.Model, s.o.DailyTokens
	}
	err := db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := q.ListAISpaces(ctx, userID)
		if err != nil {
			return fmt.Errorf("list the switches: %w", err)
		}
		for _, row := range rows {
			out.Spaces = append(out.Spaces, Space{ID: row.SpaceID, Enabled: row.Enabled})
		}
		if out.TokensUsed, err = q.AITokensUsed(ctx, s.today()); err != nil {
			return fmt.Errorf("count the tokens: %w", err)
		}
		return nil
	})
	return out, err
}

func lockSpace(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) error {
	_, err := q.LockSpace(ctx, id)
	if db.IsNoRows(err) {
		return fault.NotFound
	}
	if err != nil {
		return fmt.Errorf("lock the space: %w", err)
	}
	return nil
}

// SetEnabled switches the suggestions of an own space. Switching off removes them.
func (s *Service) SetEnabled(ctx context.Context, userID, spaceID uuid.UUID, enabled bool) (Space, error) {
	err := db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		_, err := q.GetOwnSpace(ctx, sqlcgen.GetOwnSpaceParams{ID: spaceID, UserID: userID})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("find the space: %w", err)
		}
		if err := lockSpace(ctx, q, spaceID); err != nil {
			return err
		}
		if enabled && !s.available() {
			return fault.AIUnavailable
		}
		if err := q.SetAISpace(ctx, sqlcgen.SetAISpaceParams{ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, Enabled: enabled}); err != nil {
			return fmt.Errorf("store the switch: %w", err)
		}
		if !enabled {
			if err := q.ClearSuggestionsOfSpace(ctx, spaceID); err != nil {
				return fmt.Errorf("remove the suggestions: %w", err)
			}
		}
		return events.Announce(ctx, q, userID)
	})
	return Space{ID: spaceID, Enabled: enabled}, err
}

// Dismiss removes a suggestion. The model is not asked for the transaction again.
func (s *Service) Dismiss(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		spaceID, err := q.GetTransactionSpace(ctx, sqlcgen.GetTransactionSpaceParams{ID: id, UserID: userID})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("find the transaction: %w", err)
		}
		if err := lockSpace(ctx, q, spaceID); err != nil {
			return err
		}
		n, err := q.DismissSuggestion(ctx, sqlcgen.DismissSuggestionParams{ID: id, SpaceID: spaceID})
		if err != nil {
			return fmt.Errorf("dismiss the suggestion: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Announce(ctx, q, userID)
	})
}

// Run asks for what is due at once and then every 30 seconds, until ctx ends. It returns at once
// while no model is set up.
func (s *Service) Run(ctx context.Context) {
	if !s.available() {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			s.o.Logger.ErrorContext(ctx, "ai: asking for suggestions failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// member is a space and the person as whom it is worked on.
type member struct{ space, user uuid.UUID }

// switchedOn returns the spaces that are on, each with its first member who is still allowed.
func (s *Service) switchedOn(ctx context.Context) (out []member, err error) {
	err = db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		rows, err := q.ListAIMembers(ctx)
		if err != nil {
			return fmt.Errorf("list the spaces: %w", err)
		}
		for _, row := range rows {
			if len(out) > 0 && out[len(out)-1].space == row.SpaceID {
				continue
			}
			if s.o.Allowed != nil {
				email, err := q.GetUserEmail(ctx, row.UserID)
				if db.IsNoRows(err) {
					continue
				}
				if err != nil {
					return fmt.Errorf("find the person: %w", err)
				}
				if !s.o.Allowed(email) {
					continue
				}
			}
			out = append(out, member{space: row.SpaceID, user: row.UserID})
		}
		return nil
	})
	return out, err
}

// Sweep takes the switched-on spaces in turn, one transaction each, until no space has a candidate,
// the budget is used up or a request fails.
func (s *Service) Sweep(ctx context.Context) error {
	if !s.available() || s.paused() {
		return nil
	}
	spaces, err := s.switchedOn(ctx)
	if err != nil {
		return err
	}
	changed, announced := map[uuid.UUID]uuid.UUID{}, s.o.Now()
	announce := func() {
		announced = s.o.Now()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
		defer cancel()
		for space, user := range changed {
			err := db.InUserTx(ctx, s.o.Pool, user, func(q *sqlcgen.Queries) error { return events.Announce(ctx, q, user) })
			if err != nil {
				s.o.Logger.WarnContext(ctx, "ai: announcing the suggestions failed", "space_id", space, "error", err)
			}
		}
		clear(changed)
	}
	defer announce()
	for len(spaces) > 0 {
		var left []member
		for _, m := range spaces {
			if ctx.Err() != nil {
				return nil
			}
			step, err := s.Once(ctx, m.user, m.space)
			if err != nil {
				return err
			}
			switch step {
			case Asked:
				changed[m.space] = m.user
				left = append(left, m)
			case Idle:
			case Spent, Failed:
				return nil
			}
			if s.o.Now().Sub(announced) >= announceEvery {
				announce()
			}
		}
		spaces = left
	}
	return nil
}

// Step says what Once did.
type Step int

// The steps.
const (
	// Idle means that there is nothing to ask for the space now.
	Idle Step = iota
	// Asked means that the model answered about one transaction.
	Asked
	// Spent means that the budget of the day has no room for the request.
	Spent
	// Failed means that the request failed, or that one failed a short time ago.
	Failed
)

var (
	errIdle  = errors.New("nothing to ask")
	errSpent = errors.New("the budget is used up")
)

// question is one prepared request.
type question struct {
	request ai.Request
	// labels maps what the model may answer to the category.
	labels      map[string]uuid.UUID
	transaction uuid.UUID
	readAt      time.Time
	day         string
	reserved    int64
}

// Once asks the model about one transaction of a space, as a member of it. No database transaction
// is open while the model answers.
func (s *Service) Once(ctx context.Context, userID, spaceID uuid.UUID) (Step, error) {
	if !s.available() {
		return Idle, nil
	}
	if s.paused() {
		return Failed, nil
	}
	q, err := s.prepare(ctx, userID, spaceID)
	switch {
	case errors.Is(err, errIdle):
		return Idle, nil
	case errors.Is(err, errSpent):
		return Spent, nil
	case err != nil:
		return Idle, fmt.Errorf("prepare a request for the space %s: %w", spaceID, err)
	}
	resp, failure := s.o.Provider.Complete(ctx, q.request)
	if err := s.settle(ctx, userID, spaceID, q, resp, failure); err != nil {
		return Idle, fmt.Errorf("store the answer about %s: %w", q.transaction, err)
	}
	if failure != nil {
		return Failed, nil
	}
	return Asked, nil
}

// prepare takes the lease of the space, finds the next candidate, builds the request and reserves
// its tokens. It changes nothing when there is nothing to ask.
func (s *Service) prepare(ctx context.Context, userID, spaceID uuid.UUID) (out question, err error) {
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		if err := lockSpace(ctx, q, spaceID); errors.Is(err, fault.NotFound) {
			return errIdle
		} else if err != nil {
			return err
		}
		now := s.o.Now().UTC()
		n, err := q.LeaseAISpace(ctx, sqlcgen.LeaseAISpaceParams{SpaceID: spaceID, Now: now, LeasedUntil: now.Add(lease)})
		if err != nil {
			return fmt.Errorf("take the lease: %w", err)
		}
		if n == 0 {
			return errIdle
		}
		skipped := s.skippedNow()
		next := func() (sqlcgen.NextUnaskedTransactionRow, error) {
			row, err := q.NextUnaskedTransaction(ctx, sqlcgen.NextUnaskedTransactionParams{SpaceID: spaceID, Skipped: skipped})
			if db.IsNoRows(err) {
				return row, errIdle
			}
			if err != nil {
				return row, fmt.Errorf("find a transaction: %w", err)
			}
			return row, nil
		}
		if _, err := next(); err != nil {
			return err
		}
		// The bank sync stores its rows before it sorts them: the model gets nothing a rule sorts.
		if err := category.Sort(ctx, q, spaceID); err != nil {
			return err
		}
		row, err := next()
		if err != nil {
			return err
		}
		if out, err = s.question(ctx, q, spaceID, row); err != nil {
			return err
		}
		// The database compares with all tokens of the day, so sorting stops once half of the budget is
		// used, by whatever used it. The rest stays for the questions.
		ok, err := q.ReserveAITokens(ctx, sqlcgen.ReserveAITokensParams{SpaceID: spaceID, Day: out.day, Tokens: out.reserved, Budget: s.o.DailyTokens / 2})
		if err != nil {
			return fmt.Errorf("reserve the tokens: %w", err)
		}
		if !ok {
			return errSpent
		}
		return nil
	})
	return out, err
}

// settle counts what the request used, ends the lease and stores the answer.
func (s *Service) settle(ctx context.Context, userID, spaceID uuid.UUID, asked question, resp ai.Response, failure error) error {
	used, status, kind := asked.reserved, 0, ai.Kind("")
	var failed *ai.Error
	if errors.As(failure, &failed) {
		status, kind = failed.Status, failed.Kind
	}
	switch {
	case resp.Reported:
		used = resp.Tokens
	case kind == ai.Refused || kind == ai.Unreachable:
		used = 0
	}
	var suggested *uuid.UUID
	if failure != nil {
		s.fail(asked.transaction)
		s.o.Logger.WarnContext(ctx, "ai: the request to the model failed",
			"space_id", spaceID, "transaction_id", asked.transaction, "status", status, "kind", string(kind))
	} else {
		var answer struct {
			Category string `json:"category"`
		}
		if json.Unmarshal([]byte(resp.Text), &answer) == nil {
			if id, ok := asked.labels[answer.Category]; ok {
				suggested = &id
			}
		}
	}
	switch {
	case failure != nil:
		s.o.Metrics.AIRequest(ctx, "failed")
	case suggested != nil:
		s.o.Metrics.AIRequest(ctx, "suggested")
	default:
		s.o.Metrics.AIRequest(ctx, "none")
	}
	s.o.Metrics.AITokens(ctx, used)

	// The write also runs while the server stops: the request is paid for.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		if err := lockSpace(ctx, q, spaceID); errors.Is(err, fault.NotFound) {
			// The space ended or the person left it while the model answered.
			return nil
		} else if err != nil {
			return err
		}
		if err := q.SettleAITokens(ctx, sqlcgen.SettleAITokensParams{SpaceID: spaceID, Day: asked.day, Difference: used - asked.reserved}); err != nil {
			return fmt.Errorf("count the tokens: %w", err)
		}
		if failure != nil {
			return nil
		}
		_, err := q.SetSuggestion(ctx, sqlcgen.SetSuggestionParams{
			ID: asked.transaction, SpaceID: spaceID, CategoryID: suggested, ReadAt: asked.readAt,
		})
		if err != nil {
			return fmt.Errorf("store the suggestion: %w", err)
		}
		return nil
	})
}

func (s *Service) paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.o.Now().Before(s.pausedUntil)
}

func (s *Service) fail(transaction uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pausedUntil = s.o.Now().Add(pause)
	s.skipped[transaction] = s.o.Now().Add(skipFor)
}

// skippedNow returns the transactions to leave out and forgets those that are due again.
func (s *Service) skippedNow() []uuid.UUID {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.o.Now()
	out := []uuid.UUID{}
	for id, until := range s.skipped {
		if now.Before(until) {
			out = append(out, id)
		} else {
			delete(s.skipped, id)
		}
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return out
}
