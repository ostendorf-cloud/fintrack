// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/push"
)

func (a *api) GetPushConfig(context.Context, gen.GetPushConfigRequestObject) (gen.GetPushConfigResponseObject, error) {
	return gen.GetPushConfig200JSONResponse{PublicKey: optional(a.Push.PublicKey())}, nil
}

func (a *api) CreatePushSubscription(ctx context.Context, r gen.CreatePushSubscriptionRequestObject) (gen.CreatePushSubscriptionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	id, err := a.Push.Subscribe(ctx, userFrom(ctx).ID, push.Subscription{
		Endpoint: r.Body.Endpoint, P256dh: r.Body.Keys.P256dh, Auth: r.Body.Keys.Auth, Locale: string(r.Body.Locale),
	})
	if err != nil {
		return nil, err
	}
	return gen.CreatePushSubscription201JSONResponse{Id: id}, nil
}

func (a *api) DeletePushSubscription(ctx context.Context, r gen.DeletePushSubscriptionRequestObject) (gen.DeletePushSubscriptionResponseObject, error) {
	if err := a.Push.Unsubscribe(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeletePushSubscription204Response{}, nil
}
