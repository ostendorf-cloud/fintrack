// SPDX-License-Identifier: Elastic-2.0

package question

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/ai"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
)

const (
	maxRequests = 5
	maxCalls    = 8
	// maxAnswerTokens leaves room for a model that reasons before it answers.
	maxAnswerTokens = 2048
	// overhead covers what a server adds to the messages, such as its template.
	overhead = 256
	// earlier is how many questions of the conversation the model gets.
	earlier = 5
)

// refusal ends a run with a code a person reads.
type refusal string

func (r refusal) Error() string { return string(r) }

// errGone ends a run whose question was deleted or given up: nothing more is read, sent or stored.
var errGone = errors.New("the question does not run any more")

// stillRuns returns errGone when the question of the run is not running. Deleting a conversation,
// leaving a household and deleting the account all remove it.
func (r *run) stillRuns(ctx context.Context, q *sqlcgen.Queries) error {
	ok, err := q.QuestionRuns(ctx, sqlcgen.QuestionRunsParams{ID: r.question.ID, UserID: r.userID})
	if err != nil {
		return fmt.Errorf("find the question: %w", err)
	}
	if !ok {
		return errGone
	}
	return nil
}

// run is the work on one question.
type run struct {
	s                    *Service
	userID, conversation uuid.UUID
	question             Question
	redactor             *ai.Redactor
	categories           categories
	// spaceID is the personal space, on which the tokens are reserved.
	spaceID uuid.UUID
	values  values
	queries []Query
	// household is the household whose data a query returned, or nil.
	household *uuid.UUID
}

// answer works on a stored question and stores what came of it.
func (s *Service) answer(userID, conversation uuid.UUID, asked Question) {
	ctx, cancel := context.WithTimeout(s.base, runFor)
	defer cancel()
	r := &run{s: s, userID: userID, conversation: conversation, question: asked, values: values{}, queries: []Query{}}
	parts, err := r.loop(ctx)
	code := ""
	var refused refusal
	switch {
	case errors.Is(err, errGone):
		return
	case err == nil && parts == nil && len(r.queries) == 0:
		code = NoAnswer
	case err == nil:
	case s.base.Err() != nil:
		code = Interrupted
	case errors.As(err, &refused):
		code = string(refused)
	case ctx.Err() != nil:
		code = ModelFailed
	default:
		code = Interrupted
		s.o.Logger.ErrorContext(ctx, "ai: answering a question failed", "question_id", asked.ID, "error", err)
	}
	ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	if err := r.store(ctx, parts, code); err != nil {
		s.o.Logger.ErrorContext(ctx, "ai: storing an answer failed", "question_id", asked.ID, "error", err)
	}
}

// loop asks the model until it answers with a text that can be shown. No database transaction is
// open while the model answers.
func (r *run) loop(ctx context.Context) ([]Part, error) {
	messages, tools, err := r.prepare(ctx)
	if err != nil {
		return nil, err
	}
	calls, corrected := 0, false
	for n := range maxRequests {
		request := ai.ChatRequest{
			Model: r.s.o.Model, Messages: messages, Tools: tools, ToolChoice: ai.ToolsAuto, MaxTokens: maxAnswerTokens,
		}
		if n == maxRequests-1 || calls >= maxCalls {
			request.ToolChoice = ai.ToolsNone
		}
		resp, reserved, day, err := r.request(ctx, request)
		if err != nil {
			return nil, err
		}
		if len(resp.response.ToolCalls) > 0 && resp.failure == nil && request.ToolChoice != ai.ToolsNone {
			r.count(ctx, resp, reserved, day, "queried")
			messages = append(messages, ai.Message{Role: ai.RoleAssistant, Content: resp.response.Text, ToolCalls: resp.response.ToolCalls})
			for _, call := range resp.response.ToolCalls {
				result := noMoreCalls
				if calls < maxCalls {
					calls++
					if result, err = r.call(ctx, call); err != nil {
						return nil, err
					}
				}
				messages = append(messages, ai.Message{Role: ai.RoleTool, Content: result, ToolCallID: call.ID})
			}
			continue
		}
		if resp.failure != nil {
			r.count(ctx, resp, reserved, day, "failed")
			return nil, refusal(ModelFailed)
		}
		parts, ok := render(resp.response.Text, r.values)
		if ok {
			r.count(ctx, resp, reserved, day, "answered")
			return parts, nil
		}
		r.count(ctx, resp, reserved, day, "rejected")
		if corrected {
			break
		}
		corrected = true
		messages = append(messages,
			ai.Message{Role: ai.RoleAssistant, Content: r.redactor.Clean(resp.response.Text)},
			ai.Message{Role: ai.RoleUser, Content: correction})
	}
	return nil, nil
}

// prepare reads what the first request holds.
func (r *run) prepare(ctx context.Context) (messages []ai.Message, tools []ai.Tool, err error) {
	var on switches
	var before []sqlcgen.ListQuestionsRow
	err = db.InUserTx(ctx, r.s.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		people, err := q.ListPeopleNames(ctx)
		if err != nil {
			return fmt.Errorf("list the names: %w", err)
		}
		known := make([]ai.Person, len(people))
		for i, p := range people {
			known[i] = ai.Person{Name: p.Name, Email: p.Email}
		}
		r.redactor = ai.NewRedactor(known)
		if on, err = readSwitches(ctx, q, r.userID); err != nil {
			return err
		}
		r.spaceID = on.spaceID
		spaces := []uuid.UUID{on.spaceID}
		if on.household {
			spaces = append(spaces, *on.householdID)
		}
		if r.categories, err = readCategories(ctx, q, spaces, r.redactor); err != nil {
			return err
		}
		before, err = q.ListQuestions(ctx, sqlcgen.ListQuestionsParams{UserID: r.userID, ConversationID: r.conversation})
		if err != nil {
			return fmt.Errorf("list the earlier questions: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	labels, err := ai.Encode(r.categories.labels)
	if err != nil {
		return nil, nil, err
	}
	views := "The only view is person."
	if on.household {
		views = "The view person counts the own part, the view household the accounts of the household."
	}
	system := instruction + "\n\nToday is " + r.s.o.Now().UTC().Format(time.DateOnly) + ". " + views + "\n\nCategories:\n" + string(labels)
	messages = []ai.Message{{Role: ai.RoleSystem, Content: system}}

	// The earlier questions with what they queried, never their answers or results.
	var history []sqlcgen.ListQuestionsRow
	for _, row := range before {
		if row.ID != r.question.ID {
			history = append(history, row)
		}
	}
	for _, row := range history[max(len(history)-earlier, 0):] {
		var queries []Query
		if err := json.Unmarshal(row.Queries, &queries); err != nil {
			return nil, nil, fmt.Errorf("read the queries: %w", err)
		}
		ran := make([]arguments, len(queries))
		for i, q := range queries {
			ran[i] = r.arguments(q)
		}
		encoded, err := ai.Encode(ran)
		if err != nil {
			return nil, nil, err
		}
		messages = append(messages,
			ai.Message{Role: ai.RoleUser, Content: r.redactor.Clean(row.Question)},
			ai.Message{Role: ai.RoleAssistant, Content: "Queries run for this question: " + string(encoded)})
	}
	messages = append(messages, ai.Message{Role: ai.RoleUser, Content: r.redactor.Clean(r.question.Question)})
	return messages, toolList(on.household), nil
}

// arguments are what an earlier query was asked, towards the model.
type arguments struct {
	Tool        string   `json:"tool"`
	View        string   `json:"view,omitempty"`
	From        string   `json:"from,omitempty"`
	To          string   `json:"to,omitempty"`
	CompareFrom string   `json:"compare_from,omitempty"`
	CompareTo   string   `json:"compare_to,omitempty"`
	Categories  []string `json:"categories,omitempty"`
	Text        string   `json:"text,omitempty"`
}

func (r *run) arguments(q Query) arguments {
	out := arguments{
		Tool: q.Tool, View: q.View, From: q.From, To: q.To, CompareFrom: q.CompareFrom, CompareTo: q.CompareTo,
		Text: r.clean(q.Text),
	}
	// Only the labels of categories the model may see now.
	seen := map[string]bool{}
	for _, id := range q.CategoryIDs {
		if label, ok := r.categories.labelOf[id]; ok && !seen[label] {
			seen[label] = true
			out.Categories = append(out.Categories, label)
		}
	}
	return out
}

// response is what a request gave, or why it failed.
type response struct {
	response ai.ChatResponse
	failure  error
}

// request reserves the tokens of a request and sends it. The caller counts what it used.
func (r *run) request(ctx context.Context, req ai.ChatRequest) (out response, reserved int64, day string, err error) {
	body, err := ai.ChatBody(req)
	if err != nil {
		return out, 0, "", err
	}
	// A token has at least one byte, so the reservation is never too low.
	reserved = int64(len(body)) + maxAnswerTokens + overhead
	day = r.s.o.Now().UTC().Format(time.DateOnly)
	err = db.InUserTx(ctx, r.s.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		if err := r.stillRuns(ctx, q); err != nil {
			return err
		}
		ok, err := q.ReserveAITokens(ctx, sqlcgen.ReserveAITokensParams{SpaceID: r.spaceID, Day: day, Tokens: reserved, Budget: r.s.o.DailyTokens})
		if err != nil {
			return fmt.Errorf("reserve the tokens: %w", err)
		}
		if ok {
			return nil
		}
		// The database refuses also when the switch went off.
		on, err := readSwitches(ctx, q, r.userID)
		if err != nil {
			return err
		}
		if !on.personal {
			return refusal(SwitchedOff)
		}
		return refusal(BudgetSpent)
	})
	if err != nil {
		return out, 0, "", err
	}
	out.response, out.failure = r.s.o.Provider.Chat(ctx, req)
	return out, reserved, day, nil
}

// count puts what a request used in place of its reservation and counts its result. It also runs
// while the server stops: the request is paid for.
func (r *run) count(ctx context.Context, resp response, reserved int64, day, result string) {
	used, status, kind := reserved, 0, ai.Kind("")
	var failed *ai.Error
	if errors.As(resp.failure, &failed) {
		status, kind = failed.Status, failed.Kind
	}
	switch {
	case resp.response.Reported:
		used = resp.response.Tokens
	case kind == ai.Refused || kind == ai.Unreachable:
		used = 0
	}
	if resp.failure != nil {
		r.s.o.Logger.WarnContext(ctx, "ai: the request to the model failed",
			"question_id", r.question.ID, "status", status, "kind", string(kind))
	}
	r.s.o.Metrics.AIRequest(ctx, result)
	r.s.o.Metrics.AITokens(ctx, used)

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	err := db.InUserTx(ctx, r.s.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockSpace(ctx, r.spaceID); db.IsNoRows(err) {
			// The person was deleted while the model answered.
			return nil
		} else if err != nil {
			return fmt.Errorf("lock the personal space: %w", err)
		}
		return q.SettleQuestionTokens(ctx, sqlcgen.SettleQuestionTokensParams{SpaceID: r.spaceID, Day: day, Difference: used - reserved})
	})
	if err != nil {
		r.s.o.Logger.ErrorContext(ctx, "ai: counting the tokens failed", "question_id", r.question.ID, "error", err)
	}
}

// store writes the answer. A question of a deleted conversation stores nothing.
func (r *run) store(ctx context.Context, parts []Part, code string) error {
	return db.InUserTx(ctx, r.s.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		spaces, err := q.ListAISpaces(ctx, r.userID)
		if err != nil {
			return fmt.Errorf("find the spaces: %w", err)
		}
		// Without a space the person was deleted.
		if len(spaces) == 0 {
			return nil
		}
		// Marking the conversation locks the row of the household, so the household is locked first,
		// as in every change that takes both.
		if err := account.LockSpaces(ctx, q, r.userID); err != nil {
			return err
		}
		queries := r.queries
		if r.household != nil {
			on, err := readSwitches(ctx, q, r.userID)
			if err != nil {
				return err
			}
			// The person left the household meanwhile: nothing of it stays.
			if on.householdID == nil || *on.householdID != *r.household {
				parts, queries, code = nil, []Query{}, Interrupted
			}
		}
		params := sqlcgen.FinishQuestionParams{ID: r.question.ID, UserID: r.userID, State: Answered}
		if code != "" {
			params.State, params.ErrorCode, parts = Failed, &code, nil
		}
		if parts != nil {
			if params.Answer, err = ai.Encode(parts); err != nil {
				return err
			}
		}
		if params.Queries, err = ai.Encode(queries); err != nil {
			return err
		}
		n, err := q.FinishQuestion(ctx, params)
		if err != nil {
			return fmt.Errorf("finish the question: %w", err)
		}
		if n == 0 {
			return nil
		}
		if r.household != nil && len(queries) > 0 {
			err := q.SetConversationHousehold(ctx, sqlcgen.SetConversationHouseholdParams{
				ID: r.conversation, UserID: r.userID, HouseholdID: *r.household,
			})
			if err != nil {
				return fmt.Errorf("mark the conversation: %w", err)
			}
		}
		if err := q.TouchConversation(ctx, sqlcgen.TouchConversationParams{ID: r.conversation, UserID: r.userID}); err != nil {
			return fmt.Errorf("touch the conversation: %w", err)
		}
		return events.Tell(ctx, q, r.userID)
	})
}

// clean is what a text is towards the model. It is cut only after Clean, so that no cut number slips
// through.
func (r *run) clean(text string) string {
	runes := []rune(r.redactor.Clean(text))
	return strings.TrimSpace(string(runes[:min(len(runes), maxText)]))
}
