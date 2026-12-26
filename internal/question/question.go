// SPDX-License-Identifier: Elastic-2.0

// Package question answers the questions of a person to their own data. A model of the operator
// calls fixed queries that only read, the server runs them as that person and writes every figure
// into the answer itself.
//
// No tool has a parameter for a person, a space, an account or an ID, and the model writes no SQL.
// No log line, metric or error of this package holds a question, an answer, an argument, a result, a
// name or an amount.
package question

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/ai"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/metrics"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

// The states of a question.
const (
	Running  = "running"
	Answered = "answered"
	Failed   = "failed"
)

// Why a question failed.
const (
	BudgetSpent = "budget_spent"
	ModelFailed = "model_failed"
	NoAnswer    = "no_answer"
	SwitchedOff = "switched_off"
	Interrupted = "interrupted"
)

// The limits against endless loops and growth.
const (
	maxQuestion      = 1000
	maxConversations = 200
	maxQuestions     = 50
	// runFor is how long a question may take in all. runningFor is after when a question that is
	// still running is given up, so it is longer.
	runFor     = 5 * time.Minute
	runningFor = 6 * time.Minute
	// writeTimeout is what a write may take, also while the server stops.
	writeTimeout = 5 * time.Second
)

// Options are the inputs of a Service.
type Options struct {
	Pool *pgxpool.Pool
	// Provider asks the model. Nil means that no model is set up.
	Provider ai.Provider
	Model    string
	// DailyTokens is the budget of a day for the whole installation.
	DailyTokens int64
	Statistics  *statistics.Service
	Contracts   *contract.Service
	// Metrics counts the requests. Nil counts nothing.
	Metrics *metrics.Metrics
	// Logger is slog.Default() when nil.
	Logger *slog.Logger
	// Now is the clock, time.Now when nil.
	Now func() time.Time
}

// Service keeps the conversations and answers their questions.
type Service struct {
	o Options

	// base ends when the service stops, and with it every running question.
	base context.Context
	stop context.CancelFunc

	mu      sync.Mutex
	stopped bool
	running sync.WaitGroup
}

// New returns a service.
func New(o Options) *Service {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	base, stop := context.WithCancel(context.Background())
	return &Service{o: o, base: base, stop: stop}
}

// Run waits until ctx ends, then stops the running questions and waits for them. After that Ask
// refuses.
func (s *Service) Run(ctx context.Context) {
	<-ctx.Done()
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
	s.stop()
	s.running.Wait()
}

// Conversation is a conversation without its questions.
type Conversation struct {
	ID uuid.UUID `json:"id"`
	// Title is the first question.
	Title            string     `json:"title"`
	HasHouseholdData bool       `json:"has_household_data"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	Questions        []Question `json:"questions"`
}

// Question is a question with its answer.
type Question struct {
	ID       uuid.UUID `json:"id"`
	Question string    `json:"question"`
	State    string    `json:"state"`
	// ErrorCode is set for a failed question.
	ErrorCode *string `json:"error_code"`
	// Answer is nil when there is no text to show.
	Answer    []Part    `json:"answer"`
	Queries   []Query   `json:"queries"`
	CreatedAt time.Time `json:"created_at"`
}

func toQuestion(row sqlcgen.ListQuestionsRow, now time.Time) (Question, error) {
	out := Question{ID: row.ID, Question: row.Question, State: row.State, Queries: []Query{}, CreatedAt: row.CreatedAt}
	code := row.ErrorCode
	// A run that nobody finishes any more reads as failed.
	if row.State == Running && row.RunningUntil != nil && !row.RunningUntil.After(now) {
		out.State, code = Failed, Interrupted
	}
	if code != "" {
		out.ErrorCode = &code
	}
	if row.Answer != nil {
		if err := json.Unmarshal(row.Answer, &out.Answer); err != nil {
			return out, fmt.Errorf("read an answer: %w", err)
		}
	}
	if err := json.Unmarshal(row.Queries, &out.Queries); err != nil {
		return out, fmt.Errorf("read the queries: %w", err)
	}
	return out, nil
}

func personalSpace(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (uuid.UUID, error) {
	row, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
	if err != nil {
		return uuid.Nil, fmt.Errorf("find the personal space: %w", err)
	}
	return row.ID, nil
}

// lockPersonal locks the personal space, which orders asking, storing an answer and leaving a
// household.
func lockPersonal(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	id, err := personalSpace(ctx, q, userID)
	if err != nil {
		return err
	}
	if _, err := q.LockSpace(ctx, id); err != nil {
		return fmt.Errorf("lock the personal space: %w", err)
	}
	return nil
}

// switches are what the model may read for a person.
type switches struct {
	personal, household bool
	// spaceID is the personal space, householdID the household or nil.
	spaceID     uuid.UUID
	householdID *uuid.UUID
}

func readSwitches(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (out switches, err error) {
	if out.spaceID, err = personalSpace(ctx, q, userID); err != nil {
		return out, err
	}
	rows, err := q.ListAISpaces(ctx, userID)
	if err != nil {
		return out, fmt.Errorf("list the switches: %w", err)
	}
	for _, row := range rows {
		if row.SpaceID == out.spaceID {
			out.personal = row.Enabled
			continue
		}
		id := row.SpaceID
		out.householdID, out.household = &id, row.Enabled
	}
	return out, nil
}

func checkQuestion(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxQuestion || strings.ContainsRune(text, 0) {
		return "", fault.Invalid
	}
	return text, nil
}

// Create asks a question in a new conversation.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, text string) (Conversation, error) {
	id, asked, err := s.ask(ctx, userID, nil, text)
	if err != nil {
		return Conversation{}, err
	}
	return Conversation{
		ID: id, Title: asked.Question, CreatedAt: asked.CreatedAt, UpdatedAt: asked.CreatedAt, Questions: []Question{asked},
	}, nil
}

// Ask asks a further question in a conversation.
func (s *Service) Ask(ctx context.Context, userID, conversationID uuid.UUID, text string) (Question, error) {
	_, asked, err := s.ask(ctx, userID, &conversationID, text)
	return asked, err
}

// ask stores a question and starts to answer it. The request does not wait for the model.
func (s *Service) ask(ctx context.Context, userID uuid.UUID, conversation *uuid.UUID, text string) (uuid.UUID, Question, error) {
	text, err := checkQuestion(text)
	if err != nil {
		return uuid.Nil, Question{}, err
	}
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return uuid.Nil, Question{}, fault.Unavailable
	}
	// Counted before the question is stored, so that Run waits for it too.
	s.running.Add(1)
	s.mu.Unlock()
	started := false
	defer func() {
		if !started {
			s.running.Done()
		}
	}()

	now := s.o.Now().UTC().Truncate(time.Microsecond)
	asked := Question{ID: uuid.Must(uuid.NewV7()), Question: text, State: Running, Queries: []Query{}, CreatedAt: now}
	var id uuid.UUID
	if conversation != nil {
		id = *conversation
	} else {
		id = uuid.Must(uuid.NewV7())
	}
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		if err := lockPersonal(ctx, q, userID); err != nil {
			return err
		}
		if conversation != nil {
			if _, err := q.GetConversation(ctx, sqlcgen.GetConversationParams{ID: id, UserID: userID}); db.IsNoRows(err) {
				return fault.NotFound
			} else if err != nil {
				return fmt.Errorf("find the conversation: %w", err)
			}
		}
		if s.o.Provider == nil {
			return fault.AIUnavailable
		}
		on, err := readSwitches(ctx, q, userID)
		if err != nil {
			return err
		}
		if !on.personal {
			return fault.AISwitchedOff
		}
		if err := q.ExpireQuestions(ctx, sqlcgen.ExpireQuestionsParams{UserID: userID, Now: now}); err != nil {
			return fmt.Errorf("give up old questions: %w", err)
		}
		if err := room(ctx, q, userID, id, conversation == nil); err != nil {
			return err
		}
		if conversation == nil {
			if err := q.InsertConversation(ctx, sqlcgen.InsertConversationParams{ID: id, UserID: userID}); err != nil {
				return fmt.Errorf("store the conversation: %w", err)
			}
		} else if err := q.TouchConversation(ctx, sqlcgen.TouchConversationParams{ID: id, UserID: userID}); err != nil {
			return fmt.Errorf("touch the conversation: %w", err)
		}
		err = q.InsertQuestion(ctx, sqlcgen.InsertQuestionParams{
			ID: asked.ID, UserID: userID, ConversationID: id, Question: text, RunningUntil: now.Add(runningFor), CreatedAt: now,
		})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "conversation_questions_running_idx" {
			return fault.QuestionRunning
		}
		if err != nil {
			return fmt.Errorf("store the question: %w", err)
		}
		return events.Tell(ctx, q, userID)
	})
	if err != nil {
		return uuid.Nil, Question{}, err
	}
	started = true
	// The answer outlives the request: it ends with the service.
	go func() { //nolint:contextcheck // See above.
		defer s.running.Done()
		s.answer(userID, id, asked)
	}()
	return id, asked, nil
}

// room refuses a question above the limits.
func room(ctx context.Context, q *sqlcgen.Queries, userID, conversationID uuid.UUID, isNew bool) error {
	if isNew {
		n, err := q.CountConversations(ctx, userID)
		if err != nil {
			return fmt.Errorf("count the conversations: %w", err)
		}
		if n >= maxConversations {
			return fault.LimitReached
		}
		return nil
	}
	rows, err := q.ListQuestions(ctx, sqlcgen.ListQuestionsParams{UserID: userID, ConversationID: conversationID})
	if err != nil {
		return fmt.Errorf("count the questions: %w", err)
	}
	if len(rows) >= maxQuestions {
		return fault.LimitReached
	}
	return nil
}

// List returns one page of the conversations without their questions, newest first, and the cursor
// of the next page or nil.
func (s *Service) List(ctx context.Context, userID uuid.UUID, limit *int, cursor *string) (out []Conversation, next *string, err error) {
	n, err := page.Limit(limit)
	if err != nil {
		return nil, nil, fault.Invalid
	}
	params := sqlcgen.ListConversationsParams{UserID: userID, MaxRows: int32(n + 1)} //nolint:gosec // At most 201.
	if cursor != nil && *cursor != "" {
		id, err := uuid.Parse(*cursor)
		if err != nil {
			return nil, nil, fault.Invalid
		}
		params.Before = &id
	}
	var rows []sqlcgen.ListConversationsRow
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListConversations(ctx, params)
		return err
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list the conversations: %w", err)
	}
	if len(rows) > n {
		rows = rows[:n]
		c := rows[n-1].ID.String()
		next = &c
	}
	out = make([]Conversation, len(rows))
	for i, row := range rows {
		out[i] = Conversation{ID: row.ID, Title: row.Title, HasHouseholdData: row.HasHouseholdData, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	}
	return out, next, nil
}

// Get returns a conversation with its questions, oldest first.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (out Conversation, err error) {
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		c, err := q.GetConversation(ctx, sqlcgen.GetConversationParams{ID: id, UserID: userID})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("find the conversation: %w", err)
		}
		rows, err := q.ListQuestions(ctx, sqlcgen.ListQuestionsParams{UserID: userID, ConversationID: id})
		if err != nil {
			return fmt.Errorf("list the questions: %w", err)
		}
		out = Conversation{
			ID: c.ID, HasHouseholdData: c.HouseholdID != nil, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt, Questions: []Question{},
		}
		for _, row := range rows {
			question, err := toQuestion(row, s.o.Now())
			if err != nil {
				return err
			}
			out.Questions = append(out.Questions, question)
		}
		if len(out.Questions) > 0 {
			out.Title = out.Questions[0].Question
		}
		return nil
	})
	return out, err
}

// Delete removes a conversation for good.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		n, err := q.DeleteConversation(ctx, sqlcgen.DeleteConversationParams{ID: id, UserID: userID})
		if err != nil {
			return fmt.Errorf("delete the conversation: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Tell(ctx, q, userID)
	})
}

// All returns every conversation of a person with its questions, oldest first, for the export. q must
// be a transaction of that person.
func All(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, now time.Time) ([]Conversation, error) {
	rows, err := q.ListConversations(ctx, sqlcgen.ListConversationsParams{UserID: userID, MaxRows: maxConversations})
	if err != nil {
		return nil, fmt.Errorf("list the conversations: %w", err)
	}
	questions, err := q.ListQuestionsOfPerson(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the questions: %w", err)
	}
	byID := map[uuid.UUID][]Question{}
	for _, row := range questions {
		question, err := toQuestion(sqlcgen.ListQuestionsRow(row), now)
		if err != nil {
			return nil, err
		}
		byID[row.ConversationID] = append(byID[row.ConversationID], question)
	}
	out := make([]Conversation, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		out = append(out, Conversation{
			ID: row.ID, Title: row.Title, HasHouseholdData: row.HasHouseholdData, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
			Questions: append([]Question{}, byID[row.ID]...),
		})
	}
	return out, nil
}
