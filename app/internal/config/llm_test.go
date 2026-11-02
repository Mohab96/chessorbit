package config

import "testing"

// llmEnvVars are every env var resolveLLM looks at; cleared before each case
// so host environment leakage can't skew detection.
var llmEnvVars = []string{
	"LLM_PROVIDER", "LLM_API_KEY", "LLM_MODEL", "LLM_BASE_URL",
	"ANTHROPIC_API_KEY", "ANTHROPIC_MODEL",
	"OPENAI_API_KEY", "OPENAI_MODEL",
	"GEMINI_API_KEY", "GOOGLE_API_KEY", "GEMINI_MODEL",
	"XAI_API_KEY", "GROK_API_KEY", "XAI_MODEL",
	"DEEPSEEK_API_KEY", "DEEPSEEK_MODEL",
	"OPENROUTER_API_KEY", "OPENROUTER_MODEL",
	"GROQ_API_KEY", "GROQ_MODEL",
}

func TestResolveLLM(t *testing.T) {
	const geminiBase = "https://generativelanguage.googleapis.com"

	cases := []struct {
		name         string
		env          map[string]string
		wantProvider string
		wantKey      string
		wantModel    string
		wantBase     string
	}{
		{"nothing configured", nil, "", "", "", ""},
		{
			"anthropic", map[string]string{"ANTHROPIC_API_KEY": "a"},
			"anthropic", "a", "claude-sonnet-latest", "https://api.anthropic.com",
		},
		{
			"openai", map[string]string{"OPENAI_API_KEY": "o"},
			"openai", "o", "gpt-5.4-mini", "https://api.openai.com/v1",
		},
		{
			"gemini via GOOGLE_API_KEY alias", map[string]string{"GOOGLE_API_KEY": "g"},
			"gemini", "g", "gemini-flash-lite-latest", geminiBase,
		},
		{
			"grok via GROK_API_KEY alias", map[string]string{"GROK_API_KEY": "x"},
			"xai", "x", "grok-4.7", "https://api.x.ai/v1",
		},
		{
			"deepseek", map[string]string{"DEEPSEEK_API_KEY": "d"},
			"deepseek", "d", "deepseek-flash", "https://api.deepseek.com",
		},
		{
			"provider model env beats default",
			map[string]string{"DEEPSEEK_API_KEY": "d", "DEEPSEEK_MODEL": "deepseek-v4-pro"},
			"deepseek", "d", "deepseek-v4-pro", "https://api.deepseek.com",
		},
		{
			"LLM_MODEL beats provider model env",
			map[string]string{"OPENROUTER_API_KEY": "or", "OPENROUTER_MODEL": "anthropic/claude-haiku", "LLM_MODEL": "x/y"},
			"openrouter", "or", "x/y", "https://openrouter.ai/api/v1",
		},
		{
			"explicit provider with shared LLM_API_KEY",
			map[string]string{"LLM_PROVIDER": "gemini", "LLM_API_KEY": "k"},
			"gemini", "k", "gemini-flash-lite-latest", geminiBase,
		},
		{
			"explicit alias pulls the provider's own key env",
			map[string]string{"LLM_PROVIDER": "grok", "XAI_API_KEY": "x"},
			"xai", "x", "grok-4.7", "https://api.x.ai/v1",
		},
		{
			"explicit provider with base URL override",
			map[string]string{"LLM_PROVIDER": "deepseek", "DEEPSEEK_API_KEY": "d", "LLM_BASE_URL": "http://localhost:11434/v1"},
			"deepseek", "d", "deepseek-flash", "http://localhost:11434/v1",
		},
		{
			"generic openai-compatible (e.g. Ollama)",
			map[string]string{"LLM_API_KEY": "k", "LLM_MODEL": "llama3.2", "LLM_BASE_URL": "http://localhost:11434/v1"},
			"openai-compatible", "k", "llama3.2", "http://localhost:11434/v1",
		},
		{
			"auto-detect priority: anthropic before openai",
			map[string]string{"OPENAI_API_KEY": "o", "ANTHROPIC_API_KEY": "a"},
			"anthropic", "a", "claude-sonnet-latest", "https://api.anthropic.com",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range llmEnvVars {
				t.Setenv(k, "")
			}
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			provider, key, model, base := resolveLLM()
			if provider != tc.wantProvider || key != tc.wantKey || model != tc.wantModel || base != tc.wantBase {
				t.Errorf("resolveLLM() = (%q, %q, %q, %q), want (%q, %q, %q, %q)",
					provider, key, model, base, tc.wantProvider, tc.wantKey, tc.wantModel, tc.wantBase)
			}
		})
	}
}

func TestConfiguredLLMOptionsPrioritizesSelectedProvider(t *testing.T) {
	for _, name := range llmEnvVars {
		t.Setenv(name, "")
	}
	t.Setenv("LLM_PROVIDER", "openai")
	t.Setenv("OPENAI_API_KEY", "openai-test-key")
	t.Setenv("GEMINI_API_KEY", "gemini-test-key")

	options := ConfiguredLLMOptions()
	if len(options) != 2 {
		t.Fatalf("ConfiguredLLMOptions() returned %d options, want 2", len(options))
	}
	if options[0].Provider != "openai" || options[1].Provider != "gemini" {
		t.Fatalf("provider order = %q, %q, want openai then gemini", options[0].Provider, options[1].Provider)
	}
}
