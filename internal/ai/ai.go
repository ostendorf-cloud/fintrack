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
	// Chat answers a conversation, with a text or with calls of tools.
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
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

// The roles of a message of a chat.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// Message is one message of a chat.
type Message struct {
	Role    string
	Content string
	// ToolCalls are the calls of a message of the assistant.
	ToolCalls []ToolCall
	// ToolCallID names the call that a message of the role tool answers.
	ToolCallID string
}

// ToolCall is a call of a tool that the model asked for.
type ToolCall struct {
	ID, Name string
	// Arguments is the JSON text as the model wrote it, so it may be broken.
	Arguments string
}

// Tool is a tool that the model may call.
type Tool struct {
	Name, Description string
	// Parameters is the JSON schema of the arguments.
	Parameters json.RawMessage
}

// The values of ToolChoice.
const (
	ToolsAuto = "auto"
	ToolsNone = "none"
)

// ChatRequest is a conversation with the tools the model may call.
type ChatRequest struct {
	Model      string
	Messages   []Message
	Tools      []Tool
	ToolChoice string
	// MaxTokens limits the answer.
	MaxTokens int
}

// ChatResponse is what a model answered to a ChatRequest. A cut answer has neither text nor calls.
type ChatResponse struct {
	Text      string
	ToolCalls []ToolCall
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
