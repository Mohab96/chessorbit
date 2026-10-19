package narrative

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGenerateOpenAICompat(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"  Para one.\n\nPara two.  "}}],"usage":{"prompt_tokens":120,"completion_tokens":64}}`)
	}))
	defer srv.Close()

	c := NewClient("deepseek", "sk-test", "deepseek-flash", srv.URL)
	if !c.Available() {
		t.Fatal("client with key, model and base should be available")
	}
	text, usage, err := c.Generate(context.Background(), "summary")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if text != "Para one.\n\nPara two." {
		t.Errorf("text = %q, want trimmed content", text)
	}
	if usage != (Usage{InputTokens: 120, OutputTokens: 64}) {
		t.Errorf("usage = %+v", usage)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q, want /chat/completions", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotBody["model"] != "deepseek-flash" {
		t.Errorf("model = %v", gotBody["model"])
	}
	if gotBody["max_tokens"] != float64(1500) {
		t.Errorf("max_tokens = %v, want 1500", gotBody["max_tokens"])
	}
	if _, ok := gotBody["temperature"]; ok {
		t.Error("temperature should not be sent to OpenAI-compatible providers")
	}
	msgs, ok := gotBody["messages"].([]any)
	if !ok || len(msgs) != 2 {
		t.Fatalf("messages = %v", gotBody["messages"])
	}
	if role := msgs[0].(map[string]any)["role"]; role != "system" {
		t.Errorf("first message role = %v, want system", role)
	}
}

func TestGenerateOpenAIUsesMaxCompletionTokens(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer srv.Close()

	c := NewClient("openai", "sk", "gpt-5.4-mini", srv.URL)
	if _, _, err := c.Generate(context.Background(), "summary"); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if _, ok := gotBody["max_tokens"]; ok {
		t.Error("max_tokens must not be sent to OpenAI (reasoning models reject it)")
	}
	if gotBody["max_completion_tokens"] != float64(1500) {
		t.Errorf("max_completion_tokens = %v, want 1500", gotBody["max_completion_tokens"])
	}
}

func TestGenerateAnthropic(t *testing.T) {
	var gotPath, gotKeyHeader string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKeyHeader = r.Header.Get("x-api-key")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"Hello "},{"type":"text","text":"coach."}],"usage":{"input_tokens":10,"output_tokens":5}}`)
	}))
	defer srv.Close()

	c := NewClient("anthropic", "sk-ant", "claude-sonnet-latest", srv.URL)
	text, usage, err := c.Generate(context.Background(), "summary")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if text != "Hello coach." {
		t.Errorf("text = %q", text)
	}
	if usage != (Usage{InputTokens: 10, OutputTokens: 5}) {
		t.Errorf("usage = %+v", usage)
	}
	if gotPath != "/v1/messages" {
		t.Errorf("path = %q, want /v1/messages", gotPath)
	}
	if gotKeyHeader != "sk-ant" {
		t.Errorf("x-api-key = %q", gotKeyHeader)
	}
	if _, ok := gotBody["system"]; !ok {
		t.Error("anthropic payload should carry the system prompt")
	}
}

func TestGenerateGemini(t *testing.T) {
	var gotPath, gotKey string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"hidden thinking","thought":true},{"text":"Real narrative."}]}}],"usageMetadata":{"promptTokenCount":300,"candidatesTokenCount":90}}`)
	}))
	defer srv.Close()

	c := NewClient("gemini", "g-key", "gemini-flash-lite-latest", srv.URL)
	text, usage, err := c.Generate(context.Background(), "summary")
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if text != "Real narrative." {
		t.Errorf("text = %q, thought parts must be excluded", text)
	}
	if usage != (Usage{InputTokens: 300, OutputTokens: 90}) {
		t.Errorf("usage = %+v", usage)
	}
	if gotPath != "/v1beta/models/gemini-flash-lite-latest:generateContent" {
		t.Errorf("path = %q", gotPath)
	}
	if gotKey != "g-key" {
		t.Errorf("x-goog-api-key = %q", gotKey)
	}
	if _, ok := gotBody["model"]; ok {
		t.Error("gemini model belongs in the URL, not the body")
	}
	cfg, ok := gotBody["generationConfig"].(map[string]any)
	if !ok {
		t.Fatal("generationConfig missing")
	}
	if got := cfg["maxOutputTokens"]; got != float64(geminiBudget(700)) {
		t.Errorf("maxOutputTokens = %v, want %d", got, geminiBudget(700))
	}
	if tc, ok := cfg["thinkingConfig"].(map[string]any); !ok || tc["thinkingLevel"] != "low" {
		t.Errorf("thinkingConfig = %v", cfg["thinkingConfig"])
	}
	if si, ok := gotBody["systemInstruction"].(map[string]any); !ok || si["parts"] == nil {
		t.Error("systemInstruction missing")
	}
	if contents, ok := gotBody["contents"].([]any); !ok || len(contents) != 1 {
		t.Fatalf("contents = %v", gotBody["contents"])
	}
}

func TestGenerateGeminiBlocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"promptFeedback":{"blockReason":"SAFETY"},"candidates":[]}`)
	}))
	defer srv.Close()

	c := NewClient("gemini", "g-key", "gemini-flash-lite-latest", srv.URL)
	_, _, err := c.Generate(context.Background(), "summary")
	if err == nil || !strings.Contains(err.Error(), "gemini blocked the request: SAFETY") {
		t.Errorf("err = %v, want block reason surfaced", err)
	}
}

func TestGenerateGeminiTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"cut off mid"}]}}]}`)
	}))
	defer srv.Close()

	c := NewClient("gemini", "g-key", "gemini-flash-lite-latest", srv.URL)
	_, _, err := c.Generate(context.Background(), "summary")
	if err == nil || !strings.Contains(err.Error(), "MAX_TOKENS") {
		t.Errorf("err = %v, truncated narratives must not be stored", err)
	}
}

func TestGenerateOpenAICompatTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"finish_reason":"length","message":{"content":"cut off mid"}}]}`)
	}))
	defer srv.Close()

	c := NewClient("deepseek", "k", "deepseek-flash", srv.URL)
	_, _, err := c.Generate(context.Background(), "summary")
	if err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Errorf("err = %v, truncated narratives must not be stored", err)
	}
}

func TestGenerateErrorsIncludeProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":"rate limited"}`)
	}))
	defer srv.Close()

	c := NewClient("groq", "k", "llama-3.3-70b-versatile", srv.URL)
	_, _, err := c.Generate(context.Background(), "summary")
	if err == nil || !strings.Contains(err.Error(), "groq returned 429") {
		t.Errorf("err = %v, want provider-prefixed 429", err)
	}
}

func TestAvailable(t *testing.T) {
	cases := []struct {
		name string
		c    *Client
		want bool
	}{
		{"nil", nil, false},
		{"anthropic without key", NewClient("anthropic", "", "claude-sonnet-latest", "https://api.anthropic.com"), false},
		{"missing model", NewClient("openai", "k", "", "https://api.openai.com/v1"), false},
		{"missing base URL", NewClient("openai", "k", "gpt-5.4-mini", ""), false},
		{"openai with key", NewClient("openai", "k", "gpt-5.4-mini", "https://api.openai.com/v1"), true},
		{"keyless local gateway", NewClient("openai-compatible", "", "llama3.2", "http://localhost:11434/v1"), true},
	}
	for _, tc := range cases {
		if got := tc.c.Available(); got != tc.want {
			t.Errorf("%s: Available() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestEndpoint(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		base     string
		want     string
	}{
		{"openai appends chat/completions", "openai", "https://api.openai.com/v1", "https://api.openai.com/v1/chat/completions"},
		{"trailing slash trimmed", "deepseek", "https://api.deepseek.com/", "https://api.deepseek.com/chat/completions"},
		{"anthropic appends v1/messages", "anthropic", "https://api.anthropic.com", "https://api.anthropic.com/v1/messages"},
		{"full path passed through", "openai-compatible", "http://host:8080/v1/chat/completions", "http://host:8080/v1/chat/completions"},
	}
	for _, tc := range cases {
		c := NewClient(tc.provider, "k", "m", tc.base)
		if got := c.endpoint(); got != tc.want {
			t.Errorf("%s: endpoint() = %q, want %q", tc.name, got, tc.want)
		}
	}
}
