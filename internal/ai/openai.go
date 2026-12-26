// SPDX-License-Identifier: Elastic-2.0

package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

const (
	// timeout is how long a request may take. A model on small hardware is slow.
	timeout = 2 * time.Minute
	// maxAnswerBytes limits what a server of a model can make this server read.
	maxAnswerBytes = 1 << 20
)

// OpenAI calls the chat completions API of an OpenAI-compatible server.
type OpenAI struct {
	url    string
	token  secret.String
	client *http.Client
}

// NewOpenAI builds the client. baseURL is the address before /chat/completions. The token may be
// empty.
func NewOpenAI(baseURL string, token secret.String) *OpenAI {
	return &OpenAI{
		url:   strings.TrimRight(baseURL, "/") + "/chat/completions",
		token: token,
		client: &http.Client{
			Timeout: timeout,
			// A redirect would send the transaction to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type jsonSchema struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

type responseFormat struct {
	Type       string     `json:"type"`
	JSONSchema jsonSchema `json:"json_schema"`
}

type chatRequest struct {
	Model          string         `json:"model"`
	MaxTokens      int            `json:"max_tokens"`
	Messages       []message      `json:"messages"`
	ResponseFormat responseFormat `json:"response_format"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content   string     `json:"content"`
			ToolCalls []toolCall `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
}

// Encode writes a value as JSON without escaping <, > and &.
func Encode(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encode the request: %w", err)
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// Body is the body of the request, as it is sent.
func Body(req Request) ([]byte, error) {
	return Encode(chatRequest{
		Model:     req.Model,
		MaxTokens: req.MaxTokens,
		Messages:  []message{{Role: "system", Content: req.System}, {Role: "user", Content: req.User}},
		ResponseFormat: responseFormat{
			Type:       "json_schema",
			JSONSchema: jsonSchema{Name: req.SchemaName, Strict: true, Schema: req.Schema},
		},
	})
}

// post sends a body and reads the answer. The status is set once the server answered.
func (o *OpenAI) post(ctx context.Context, body []byte) (answer chatResponse, status int, err error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(body))
	if err != nil {
		// The error of net/http quotes the address, so it is left out here and below.
		return answer, 0, &Error{Kind: Unreachable}
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json")
	if o.token != "" {
		r.Header.Set("Authorization", "Bearer "+o.token.Reveal())
	}
	resp, err := o.client.Do(r)
	if err != nil {
		return answer, 0, &Error{Kind: failure(err, Unreachable)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return answer, resp.StatusCode, &Error{Status: resp.StatusCode, Kind: Refused}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswerBytes+1))
	if err != nil {
		return answer, resp.StatusCode, &Error{Status: resp.StatusCode, Kind: failure(err, Unreadable)}
	}
	if len(data) > maxAnswerBytes || json.Unmarshal(data, &answer) != nil {
		return chatResponse{}, resp.StatusCode, &Error{Status: resp.StatusCode, Kind: Unreadable}
	}
	return answer, resp.StatusCode, nil
}

func (r chatResponse) used() int64 { return r.Usage.PromptTokens + r.Usage.CompletionTokens }

// Complete implements Provider.
func (o *OpenAI) Complete(ctx context.Context, req Request) (Response, error) {
	body, err := Body(req)
	if err != nil {
		return Response{}, err
	}
	answer, status, err := o.post(ctx, body)
	if err != nil {
		return Response{}, err
	}
	out := Response{Tokens: answer.used(), Reported: answer.used() > 0}
	if len(answer.Choices) == 0 {
		return out, &Error{Status: status, Kind: Unreadable}
	}
	// A cut answer is no answer.
	if answer.Choices[0].FinishReason != "length" {
		out.Text = answer.Choices[0].Message.Content
	}
	return out, nil
}

type function struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
	Arguments   *string         `json:"arguments,omitempty"`
}

type toolCall struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Function function `json:"function"`
}

type tool struct {
	Type     string   `json:"type"`
	Function function `json:"function"`
}

type chatMessage struct {
	Role string `json:"role"`
	// Content is left out of a message that only calls tools.
	Content    *string    `json:"content,omitempty"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolRequest struct {
	Model      string        `json:"model"`
	MaxTokens  int           `json:"max_tokens"`
	Messages   []chatMessage `json:"messages"`
	Tools      []tool        `json:"tools,omitempty"`
	ToolChoice string        `json:"tool_choice,omitempty"`
}

// ChatBody is the body of the request of a chat, as it is sent.
func ChatBody(req ChatRequest) ([]byte, error) {
	out := toolRequest{Model: req.Model, MaxTokens: req.MaxTokens, ToolChoice: req.ToolChoice}
	for _, m := range req.Messages {
		message := chatMessage{Role: m.Role, ToolCallID: m.ToolCallID}
		if m.Content != "" || len(m.ToolCalls) == 0 {
			message.Content = &m.Content
		}
		for _, c := range m.ToolCalls {
			message.ToolCalls = append(message.ToolCalls, toolCall{ID: c.ID, Type: "function", Function: function{Name: c.Name, Arguments: &c.Arguments}})
		}
		out.Messages = append(out.Messages, message)
	}
	for _, t := range req.Tools {
		out.Tools = append(out.Tools, tool{Type: "function", Function: function{Name: t.Name, Description: t.Description, Parameters: t.Parameters}})
	}
	return Encode(out)
}

// Chat implements Provider.
func (o *OpenAI) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	body, err := ChatBody(req)
	if err != nil {
		return ChatResponse{}, err
	}
	answer, status, err := o.post(ctx, body)
	if err != nil {
		return ChatResponse{}, err
	}
	out := ChatResponse{Tokens: answer.used(), Reported: answer.used() > 0}
	if len(answer.Choices) == 0 {
		return out, &Error{Status: status, Kind: Unreadable}
	}
	choice := answer.Choices[0]
	if choice.FinishReason == "length" {
		return out, nil
	}
	out.Text = choice.Message.Content
	for _, c := range choice.Message.ToolCalls {
		var arguments string
		if c.Function.Arguments != nil {
			arguments = *c.Function.Arguments
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: c.ID, Name: c.Function.Name, Arguments: arguments})
	}
	return out, nil
}

// failure tells a timeout from another failure.
func failure(err error, otherwise Kind) Kind {
	var netErr net.Error
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return Timeout
	}
	return otherwise
}
