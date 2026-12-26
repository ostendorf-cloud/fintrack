// SPDX-License-Identifier: Elastic-2.0

package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/ai"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

var request = ai.Request{
	Model: "example-model", System: "sort <this> & that", User: `{"purpose":"Invoice"}`, MaxTokens: 2048,
	SchemaName: "category", Schema: json.RawMessage(`{"type":"object"}`),
}

const body = `{"model":"example-model","max_tokens":2048,"messages":[{"role":"system","content":"sort <this> & that"},` +
	`{"role":"user","content":"{\"purpose\":\"Invoice\"}"}],"response_format":{"type":"json_schema",` +
	`"json_schema":{"name":"category","strict":true,"schema":{"type":"object"}}}}`

func server(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s
}

func TestCompleteSendsTheRequest(t *testing.T) {
	t.Parallel()
	for name, token := range map[string]string{"with a token": "example-token", "without one": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := server(t, func(w http.ResponseWriter, r *http.Request) {
				got, _ := io.ReadAll(r.Body)
				if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || string(got) != body {
					t.Errorf("%s %s %s", r.Method, r.URL.Path, got)
				}
				want := ""
				if token != "" {
					want = "Bearer " + token
				}
				if r.Header.Get("Authorization") != want || r.Header.Get("Content-Type") != "application/json" {
					t.Errorf("headers %v", r.Header)
				}
				_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
			})
			got, err := ai.NewOpenAI(s.URL+"/v1/", secret.String(token)).Complete(t.Context(), request)
			if err != nil || got != (ai.Response{Text: "answer", Tokens: 15, Reported: true}) {
				t.Errorf("%+v, %v", got, err)
			}
		})
	}
}

func TestCompleteReadsAnswers(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer string
		want   ai.Response
		kind   ai.Kind
	}{
		"without a usage": {answer: `{"choices":[{"message":{"content":"a"}}]}`, want: ai.Response{Text: "a"}},
		"cut":             {answer: `{"choices":[{"message":{"content":"a"},"finish_reason":"length"}],"usage":{"completion_tokens":7}}`, want: ai.Response{Tokens: 7, Reported: true}},
		"no choice":       {answer: `{"choices":[],"usage":{"prompt_tokens":3}}`, want: ai.Response{Tokens: 3, Reported: true}, kind: ai.Unreadable},
		"no JSON":         {answer: `<html>`, kind: ai.Unreadable},
		"too large":       {answer: `{"choices":"` + strings.Repeat("a", 1<<20) + `"}`, kind: ai.Unreadable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := server(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, c.answer) })
			got, err := ai.NewOpenAI(s.URL, "").Complete(t.Context(), request)
			var failed *ai.Error
			if got != c.want || (c.kind == "") != (err == nil) || (err != nil && (!errors.As(err, &failed) || failed.Kind != c.kind)) {
				t.Errorf("%+v, %v", got, err)
			}
		})
	}
}

func TestCompleteFails(t *testing.T) {
	t.Parallel()
	var redirected atomic.Bool
	other := server(t, func(http.ResponseWriter, *http.Request) { redirected.Store(true) })
	echo := server(t, func(w http.ResponseWriter, r *http.Request) {
		got, _ := io.ReadAll(r.Body)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write(got)
	})
	redirect := server(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	release := make(chan struct{})
	slow := server(t, func(http.ResponseWriter, *http.Request) { <-release })
	// Registered after the server, so it runs before the server waits for its handler.
	t.Cleanup(func() { close(release) })
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	for name, c := range map[string]struct {
		url    string
		kind   ai.Kind
		status int
	}{
		"refused":     {echo.URL, ai.Refused, http.StatusBadRequest},
		"redirect":    {redirect.URL, ai.Refused, http.StatusTemporaryRedirect},
		"unreachable": {gone.URL, ai.Unreachable, 0},
		"timeout":     {slow.URL, ai.Timeout, 0},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			_, err := ai.NewOpenAI(c.url, "example-token").Complete(ctx, request)
			var failed *ai.Error
			if !errors.As(err, &failed) || failed.Kind != c.kind || failed.Status != c.status {
				t.Fatalf("%v", err)
			}
			for _, hidden := range []string{"Invoice", "sort", "example-token", c.url} {
				if strings.Contains(err.Error(), hidden) {
					t.Errorf("the error holds %q: %v", hidden, err)
				}
			}
		})
	}
	t.Cleanup(func() {
		if redirected.Load() {
			t.Error("the redirect was followed")
		}
	})
}
