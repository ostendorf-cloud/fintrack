// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

func (a *api) GetAiStatus(ctx context.Context, _ gen.GetAiStatusRequestObject) (gen.GetAiStatusResponseObject, error) {
	status, err := a.Suggestions.Status(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	out := gen.GetAiStatus200JSONResponse{
		Available: status.Available, Model: optional(status.Model), TokensUsed: int(status.TokensUsed), Spaces: []gen.AiSpace{},
	}
	if status.Available {
		budget := int(status.DailyTokens)
		out.DailyTokens = &budget
	}
	for _, s := range status.Spaces {
		out.Spaces = append(out.Spaces, gen.AiSpace{SpaceId: s.ID, Enabled: s.Enabled})
	}
	return out, nil
}

func (a *api) SetAiEnabled(ctx context.Context, r gen.SetAiEnabledRequestObject) (gen.SetAiEnabledResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	s, err := a.Suggestions.SetEnabled(ctx, userFrom(ctx).ID, r.Id, r.Body.Enabled)
	if err != nil {
		return nil, err
	}
	return gen.SetAiEnabled200JSONResponse{SpaceId: s.ID, Enabled: s.Enabled}, nil
}

func (a *api) DismissCategorySuggestion(ctx context.Context, r gen.DismissCategorySuggestionRequestObject) (gen.DismissCategorySuggestionResponseObject, error) {
	if err := a.Suggestions.Dismiss(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DismissCategorySuggestion204Response{}, nil
}
