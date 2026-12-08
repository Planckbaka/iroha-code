package config

import "strings"

// suggestedModels lists example model names this repo already uses.
// /model accepts any name the provider accepts. This list is not a catalog.
var suggestedModels = map[string][]string{
	"glm":         {"glm-4", "glm-4-flash"},
	"openai":      {"gpt-4o", "gpt-4o-mini"},
	"claude":      {"claude-sonnet-4-6"},
	"deepseek":    {"deepseek-chat"},
	"kimi":        {"kimi-k2.6"},
	"siliconflow": {"deepseek-ai/DeepSeek-V3"},
	"gemini":      {"gemini-2.5-flash"},
}

// SuggestedModels returns example model names for a provider.
// The caller can pass any of them to the session model switch.
// An unknown provider returns nil.
func SuggestedModels(provider string) []string {
	src, ok := suggestedModels[strings.ToLower(strings.TrimSpace(provider))]
	if !ok || len(src) == 0 {
		return nil
	}
	out := make([]string, len(src))
	copy(out, src)
	return out
}
