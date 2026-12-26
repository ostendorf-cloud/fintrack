// SPDX-License-Identifier: Elastic-2.0

// Package ai talks to the model that the operator set and removes from a text what the model must
// not get.
//
// No error of this package holds the address of the model, its answer or a text of a request: a
// server can echo the prompt in its error message.
package ai

import (
	"context"
	"encoding/json"
	"strconv"
)

// Provider asks a model.
type Provider interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

// Request is one question with an answer in a fixed form.
type Request struct {
	Model  string
	System string
	User   string
	// MaxTokens limits the answer.
	MaxTokens int
	// SchemaName and Schema are the JSON schema of the answer.
	SchemaName string
	Schema     json.RawMessage
}

// Response is what a model answered.
type Response struct {
	// Text is empty when the model gave no answer, for example when it ran out of tokens.
	Text string
	// Tokens is what the request used, only when Reported.
	Tokens   int64
	Reported bool
}

// Kind says why a request failed.
type Kind string

// The kinds of a failed request.
const (
	// Refused is an answer with a status that is no success, a redirect included.
	Refused Kind = "refused"
	// Unreachable is a request that got no answer.
	Unreachable Kind = "unreachable"
	// Timeout is a request that took too long or was canceled.
	Timeout Kind = "timeout"
	// Unreadable is an answer that cannot be read.
	Unreadable Kind = "unreadable"
)

// Error is a failed request.
type Error struct {
	// Status is the HTTP status, or 0 without an answer.
	Status int
	Kind   Kind
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return "the request to the model failed: " + string(e.Kind)
	}
	return "the request to the model failed: " + string(e.Kind) + " (HTTP " + strconv.Itoa(e.Status) + ")"
}
