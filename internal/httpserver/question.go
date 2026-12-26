// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// convert turns a value of the question package into its type of the contract. Both have the same
// JSON form, which is also how answers and queries are stored.
func convert[T any](value any) (out T, err error) {
	data, err := json.Marshal(value)
	if err != nil {
		return out, fmt.Errorf("encode a conversation: %w", err)
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, fmt.Errorf("read a conversation: %w", err)
	}
	return out, nil
}

func (a *api) ListConversations(ctx context.Context, r gen.ListConversationsRequestObject) (gen.ListConversationsResponseObject, error) {
	conversations, next, err := a.Questions.List(ctx, userFrom(ctx).ID, r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	out := gen.ListConversations200JSONResponse{Items: []gen.Conversation{}, NextCursor: next}
	for _, c := range conversations {
		item, err := convert[gen.Conversation](c)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (a *api) CreateConversation(ctx context.Context, r gen.CreateConversationRequestObject) (gen.CreateConversationResponseObject, error) {
	id := userFrom(ctx).ID
	if r.Body == nil {
		return nil, fault.Invalid
	}
	if err := a.limited(a.limits.question, id); err != nil {
		return nil, err
	}
	c, err := a.Questions.Create(ctx, id, r.Body.Question)
	if err != nil {
		return nil, err
	}
	out, err := convert[gen.ConversationDetail](c)
	if err != nil {
		return nil, err
	}
	return gen.CreateConversation201JSONResponse(out), nil
}

func (a *api) GetConversation(ctx context.Context, r gen.GetConversationRequestObject) (gen.GetConversationResponseObject, error) {
	c, err := a.Questions.Get(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	out, err := convert[gen.ConversationDetail](c)
	if err != nil {
		return nil, err
	}
	return gen.GetConversation200JSONResponse(out), nil
}

func (a *api) DeleteConversation(ctx context.Context, r gen.DeleteConversationRequestObject) (gen.DeleteConversationResponseObject, error) {
	if err := a.Questions.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteConversation204Response{}, nil
}

func (a *api) AskQuestion(ctx context.Context, r gen.AskQuestionRequestObject) (gen.AskQuestionResponseObject, error) {
	id := userFrom(ctx).ID
	if r.Body == nil {
		return nil, fault.Invalid
	}
	if err := a.limited(a.limits.question, id); err != nil {
		return nil, err
	}
	asked, err := a.Questions.Ask(ctx, id, r.Id, r.Body.Question)
	if err != nil {
		return nil, err
	}
	out, err := convert[gen.ConversationQuestion](asked)
	if err != nil {
		return nil, err
	}
	return gen.AskQuestion201JSONResponse(out), nil
}
