// SPDX-License-Identifier: Elastic-2.0

package ai_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/cashflut/internal/ai"
)

func chat() ai.ChatRequest {
	return ai.ChatRequest{
		Model: "m", MaxTokens: 7, ToolChoice: ai.ToolsAuto,
		Messages: []ai.Message{
			{Role: ai.RoleSystem, Content: "secret-system"},
			{Role: ai.RoleUser, Content: "secret-question <&>"},
			{Role: ai.RoleAssistant, ToolCalls: []ai.ToolCall{{ID: "c1", Name: "sum", Arguments: `{"a":1}`}}},
			{Role: ai.RoleTool, Content: "result", ToolCallID: "c1"},
		},
		Tools: []ai.Tool{{Name: "sum", Description: "adds", Parameters: json.RawMessage(`{"type":"object"}`)}},
	}
}

func TestChat(t *testing.T) {
	t.Parallel()
	var sent string
	answer := `{"choices":[{"message":{"content":null,"tool_calls":[{"id":"c2","type":"function","function":{"name":"sum","arguments":"{}"}}]},` +
		`"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":3,"completion_tokens":4}}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		sent = string(body)
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(server.Close)
	model := ai.NewOpenAI(server.URL, "")

	got, err := model.Chat(t.Context(), chat())
	if err != nil {
		t.Fatal(err)
	}
	want := ai.ChatResponse{ToolCalls: []ai.ToolCall{{ID: "c2", Name: "sum", Arguments: "{}"}}, Tokens: 7, Reported: true}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
	body := `{"model":"m","max_tokens":7,"messages":[{"role":"system","content":"secret-system"},` +
		`{"role":"user","content":"secret-question <&>"},` +
		`{"role":"assistant","tool_calls":[{"id":"c1","type":"function","function":{"name":"sum","arguments":"{\"a\":1}"}}]},` +
		`{"role":"tool","content":"result","tool_call_id":"c1"}],` +
		`"tools":[{"type":"function","function":{"name":"sum","description":"adds","parameters":{"type":"object"}}}],"tool_choice":"auto"}`
	if diff := cmp.Diff(body, sent); diff != "" {
		t.Error(diff)
	}
	if encoded, err := ai.ChatBody(chat()); err != nil || string(encoded) != sent {
		t.Errorf("ChatBody is not what was sent: %s %v", encoded, err)
	}

	answer = `{"choices":[{"message":{"content":"half a","tool_calls":[{"id":"c","function":{"name":"sum","arguments":"{"}}]},"finish_reason":"length"}]}`
	got, err = model.Chat(t.Context(), chat())
	if err != nil || got.Text != "" || got.ToolCalls != nil || got.Reported {
		t.Errorf("a cut answer: %+v %v", got, err)
	}

	answer = `secret-answer`
	_, err = model.Chat(t.Context(), chat())
	if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("%v", err)
	}
	server.Close()
	if _, err = model.Chat(t.Context(), chat()); err == nil || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("%v", err)
	}
}
