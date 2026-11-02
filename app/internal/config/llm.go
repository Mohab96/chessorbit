package config

import (
	"os"
	"strings"
)

// llmPreset is a known narrative provider: API base and default model.
type llmPreset struct {
	base  string
	model string
}

type LLMOption struct {
	Provider string
	APIKey   string
	Model    string
	BaseURL  string
}

// llmPresets are the providers with built-in defaults. Anthropic uses its
// Messages API and Gemini its native generateContent API; every other
// provider is reached through its OpenAI chat-completions compatible
// endpoint. Anything else that speaks the same protocol works through the
// generic "openai-compatible" provider (set LLM_BASE_URL + LLM_MODEL).
var llmPresets = map[string]llmPreset{
	"anthropic":  {base: "https://api.anthropic.com", model: "claude-sonnet-latest"},
	"openai":     {base: "https://api.openai.com/v1", model: "gpt-5.4-mini"},
	"gemini":     {base: "https://generativelanguage.googleapis.com", model: "gemini-flash-lite-latest"},
	"xai":        {base: "https://api.x.ai/v1", model: "grok-4.7"},
	"deepseek":   {base: "https://api.deepseek.com", model: "deepseek-flash"},
	"openrouter": {base: "https://openrouter.ai/api/v1", model: "openrouter/auto"},
	"groq":       {base: "https://api.groq.com/openai/v1", model: "llama-3.3-70b-versatile"},
}

// llmProviderAliases normalizes user spellings of LLM_PROVIDER.
var llmProviderAliases = map[string]string{
	"claude": "anthropic", "anthropic": "anthropic",
	"chatgpt": "openai", "openai": "openai",
	"google": "gemini", "gemini": "gemini",
	"grok": "xai", "xai": "xai",
	"deepseek":   "deepseek",
	"openrouter": "openrouter",
	"groq":       "groq",
	"compatible": "openai-compatible", "custom": "openai-compatible",
	"openai-compatible": "openai-compatible", "ollama": "openai-compatible",
}

// llmCandidates is the auto-detection order: the first env var with a value
// picks the provider. Provider-specific model env vars still work.
var llmCandidates = []struct {
	provider string
	keyEnvs  []string
	modelEnv string
}{
	{"anthropic", []string{"ANTHROPIC_API_KEY"}, "ANTHROPIC_MODEL"},
	{"openai", []string{"OPENAI_API_KEY"}, "OPENAI_MODEL"},
	{"gemini", []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"}, "GEMINI_MODEL"},
	{"xai", []string{"XAI_API_KEY", "GROK_API_KEY"}, "XAI_MODEL"},
	{"deepseek", []string{"DEEPSEEK_API_KEY"}, "DEEPSEEK_MODEL"},
	{"openrouter", []string{"OPENROUTER_API_KEY"}, "OPENROUTER_MODEL"},
	{"groq", []string{"GROQ_API_KEY"}, "GROQ_MODEL"},
}

// resolveLLM picks the narrative provider, API key, model and base URL from
// the environment. Precedence:
//   - LLM_PROVIDER (explicit) > the first provider key env var found
//   - LLM_API_KEY > the selected provider's own key env var
//   - LLM_MODEL > the provider's model env var > the provider default
//   - LLM_BASE_URL > the provider default
//
// Returns empty strings when nothing is configured (narratives are skipped).
func resolveLLM() (provider, apiKey, model, baseURL string) {
	provider = strings.ToLower(strings.TrimSpace(os.Getenv("LLM_PROVIDER")))
	if canonical, ok := llmProviderAliases[provider]; ok {
		provider = canonical
	}
	apiKey = strings.TrimSpace(os.Getenv("LLM_API_KEY"))
	model = strings.TrimSpace(os.Getenv("LLM_MODEL"))
	baseURL = strings.TrimSpace(os.Getenv("LLM_BASE_URL"))

	if provider == "" {
		if apiKey != "" {
			provider = "openai-compatible"
		} else {
			for _, c := range llmCandidates {
				for _, env := range c.keyEnvs {
					if v := strings.TrimSpace(os.Getenv(env)); v != "" {
						provider, apiKey = c.provider, v
						if model == "" {
							model = strings.TrimSpace(os.Getenv(c.modelEnv))
						}
						break
					}
				}
				if provider != "" {
					break
				}
			}
		}
	}
	if provider == "" {
		return "", "", "", ""
	}

	// Explicit provider without LLM_API_KEY: pull its canonical key/model env.
	if apiKey == "" {
		for _, c := range llmCandidates {
			if c.provider != provider {
				continue
			}
			for _, env := range c.keyEnvs {
				if v := strings.TrimSpace(os.Getenv(env)); v != "" {
					apiKey = v
					break
				}
			}
			if model == "" {
				model = strings.TrimSpace(os.Getenv(c.modelEnv))
			}
			break
		}
	}

	preset := llmPresets[provider]
	if model == "" {
		model = preset.model
	}
	if baseURL == "" {
		baseURL = preset.base
	}
	return provider, apiKey, model, baseURL
}

func ConfiguredLLMOptions() []LLMOption {
	provider, apiKey, model, baseURL := resolveLLM()
	options := make([]LLMOption, 0, len(llmCandidates))
	seen := map[string]bool{}
	add := func(option LLMOption) {
		if option.Provider == "" || option.APIKey == "" || seen[option.Provider] {
			return
		}
		seen[option.Provider] = true
		options = append(options, option)
	}
	add(LLMOption{Provider: provider, APIKey: apiKey, Model: model, BaseURL: baseURL})
	for _, candidate := range llmCandidates {
		key := ""
		for _, envName := range candidate.keyEnvs {
			if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
				key = value
				break
			}
		}
		preset := llmPresets[candidate.provider]
		candidateModel := strings.TrimSpace(os.Getenv(candidate.modelEnv))
		if candidateModel == "" {
			candidateModel = preset.model
		}
		add(LLMOption{
			Provider: candidate.provider,
			APIKey:   key,
			Model:    candidateModel,
			BaseURL:  preset.base,
		})
	}
	return options
}
