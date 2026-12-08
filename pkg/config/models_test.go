package config

import "testing"

func TestSuggestedModelsIncludeProviderDefaults(t *testing.T) {
	for provider, def := range ProviderDefaults {
		models := SuggestedModels(provider)
		found := false
		for _, name := range models {
			if name == def.Model {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("provider %s default %q missing from %v", provider, def.Model, models)
		}
	}
}

func TestSuggestedModelsUnknownProvider(t *testing.T) {
	if got := SuggestedModels("not-a-provider"); len(got) != 0 {
		t.Fatalf("unknown provider suggestions = %v", got)
	}
	if got := SuggestedModels("gemini"); len(got) == 0 || got[0] == "" {
		t.Fatalf("gemini suggestions = %v", got)
	}
}
