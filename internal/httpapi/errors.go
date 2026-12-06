// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"net/http"
	"time"

	"github.com/ostendorf-cloud/govue/api"
)

// The contract in docs/api.md names these two codes. govue words them
// differently, so every error leaves through handle or rateLimitRespond,
// which translate them.
const (
	codeRateLimited     = "rate_limited"
	codePayloadTooLarge = "payload_too_large"
)

// rateLimited is a 429 with the contract code and a Retry-After wait.
func rateLimited(wait time.Duration) *api.Error {
	e := api.New(http.StatusTooManyRequests, codeRateLimited, "too many requests, please wait a moment")
	e.RetryAfter = wait

	return e
}

// contractError renames the govue codes the contract words differently.
// Any other error passes through unchanged.
func contractError(err error) error {
	if err == nil {
		return nil
	}

	apiErr := api.AsError(err)

	switch apiErr.Code {
	case api.CodeTooManyRequests:
		return rateLimited(apiErr.RetryAfter)
	case api.CodeRequestTooLarge:
		e := api.New(apiErr.Status, codePayloadTooLarge, apiErr.Message)
		e.Details = apiErr.Details

		return e
	default:
		return err
	}
}

// handle is api.Handle with the contract codes.
func handle(h api.HandlerFunc) http.HandlerFunc {
	return api.Handle(func(w http.ResponseWriter, r *http.Request) error {
		return contractError(h(w, r))
	})
}

// rateLimitRespond answers a request the shared limiter denied.
func rateLimitRespond(w http.ResponseWriter, r *http.Request, wait time.Duration) {
	api.WriteError(w, r, rateLimited(wait))
}
