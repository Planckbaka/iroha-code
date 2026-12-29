package config

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func TestProviderDefaultsCompleteness_AllFields(t *testing.T) {
	expected := map[string]ProviderDefaultConfig{
		"glm":         {Model: "glm-4", BaseURL: "https://open.bigmodel.cn/api/paas/v4", AnthropicBaseURL: "https://open.bigmodel.cn/api/anthropic", EnvKey: "ZHIPU_API_KEY"},
		"openai":      {Model: "gpt-4o", BaseURL: "https://api.openai.com/v1", EnvKey: "OPENAI_API_KEY"},
		"claude":      {Model: "claude-sonnet-4-6", BaseURL: "https://api.anthropic.com", EnvKey: "ANTHROPIC_API_KEY"},
		"deepseek":    {Model: "deepseek-chat", BaseURL: "https://api.deepseek.com/v1", AnthropicBaseURL: "https://api.deepseek.com/anthropic", EnvKey: "DEEPSEEK_API_KEY"},
		"kimi":        {Model: "kimi-k2.6", BaseURL: "https://api.moonshot.cn/v1", EnvKey: "MOONSHOT_API_KEY"},
		"siliconflow": {Model: "deepseek-ai/DeepSeek-V3", BaseURL: "https://api.siliconflow.cn/v1", EnvKey: "SILICONFLOW_API_KEY"},
		"gemini":      {Model: "gemini-2.5-flash", BaseURL: "https://generativelanguage.googleapis.com", EnvKey: "GEMINI_API_KEY"},
	}

	if len(ProviderDefaults) != len(expected) {
		t.Fatalf("ProviderDefaults has %d entries, want %d", len(ProviderDefaults), len(expected))
	}

	seenEnv := map[string]string{}
	for name, want := range expected {
		got, ok := ProviderDefaults[name]
		if !ok {
			t.Errorf("missing provider %q", name)
			continue
		}
		if got != want {
			t.Errorf("provider %q defaults = %+v, want %+v", name, got, want)
		}
		if got.Model == "" || got.BaseURL == "" || got.EnvKey == "" {
			t.Errorf("provider %q has empty Model/BaseURL/EnvKey: %+v", name, got)
		}
		if prev, dup := seenEnv[got.EnvKey]; dup {
			t.Errorf("EnvKey %q reused by %q and %q", got.EnvKey, prev, name)
		}
		seenEnv[got.EnvKey] = name

		models := SuggestedModels(name)
		found := false
		for _, m := range models {
			if m == got.Model {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("provider %q default model %q missing from SuggestedModels %v", name, got.Model, models)
		}
	}
}

func TestDefaultProviderConfig_NormalizesName(t *testing.T) {
	cfg := DefaultProviderConfig(" Gemini ")
	if cfg.Model != "gemini-2.5-flash" {
		t.Errorf("normalized gemini model = %q, want gemini-2.5-flash", cfg.Model)
	}
	if cfg.EnvKey != "GEMINI_API_KEY" {
		t.Errorf("normalized gemini EnvKey = %q, want GEMINI_API_KEY", cfg.EnvKey)
	}
}

func TestResolveAPIKey_Precedence(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "env-gemini-key")
	t.Setenv("OPENAI_API_KEY", "env-openai-key")

	if got := ResolveAPIKey("flag-key", "gemini", "file-key"); got != "flag-key" {
		t.Errorf("explicit flag should win, got %q", got)
	}
	if got := ResolveAPIKey("", "gemini", "file-key"); got != "env-gemini-key" {
		t.Errorf("env should override file key, got %q", got)
	}
	if got := ResolveAPIKey("  ", "openai", "file-openai"); got != "env-openai-key" {
		t.Errorf("blank flag should fall through to env, got %q", got)
	}

	t.Setenv("GEMINI_API_KEY", "")
	if got := ResolveAPIKey("", "gemini", "file-key"); got != "file-key" {
		t.Errorf("file key should be used when env is empty, got %q", got)
	}
	if got := LookupEnvAPIKey("gemini"); got != "" {
		t.Errorf("LookupEnvAPIKey with empty env = %q, want empty", got)
	}

	t.Setenv("GEMINI_API_KEY", "  spaced-key  ")
	if got := LookupEnvAPIKey("gemini"); got != "spaced-key" {
		t.Errorf("LookupEnvAPIKey should trim space, got %q", got)
	}
}

func TestResolveAPIKey_WhitespaceOnlyFallsThrough(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "  env-openai-key  ")
	t.Setenv("GEMINI_API_KEY", "\t")

	if got := ResolveAPIKey("  flag-key  ", "openai", "file-openai"); got != "flag-key" {
		t.Errorf("trimmed flag should win, got %q", got)
	}
	if got := ResolveAPIKey(" \t\n ", "openai", "  file-openai  "); got != "env-openai-key" {
		t.Errorf("whitespace-only flag should fall through to trimmed env, got %q", got)
	}

	t.Setenv("OPENAI_API_KEY", "   ")
	if got := ResolveAPIKey("", "openai", "  file-openai  "); got != "file-openai" {
		t.Errorf("whitespace-only env should fall through to trimmed file key, got %q", got)
	}
	if got := ResolveAPIKey("\t", "openai", " \n "); got != "" {
		t.Errorf("whitespace-only flag/env/file should resolve empty, got %q", got)
	}
	if got := LookupEnvAPIKey("gemini"); got != "" {
		t.Errorf("whitespace-only GEMINI_API_KEY should be empty, got %q", got)
	}
	if got := ResolveAPIKey("", "gemini", "file-gemini"); got != "file-gemini" {
		t.Errorf("whitespace-only gemini env should fall through to file, got %q", got)
	}
}

func leftoverConfigTemps(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".iroha-*.tmp"))
	if err != nil {
		t.Fatalf("glob temp files: %v", err)
	}
	return matches
}

func TestSaveConfig_AtomicOverwriteLeavesNoTempFiles(t *testing.T) {
	tmpDir := t.TempDir()
	helperSetHome(t, tmpDir)

	path := filepath.Join(tmpDir, ".iroha.json")
	if err := os.WriteFile(path, []byte(`{"provider":"glm","model":"glm-4","api_key":"old"}`), 0o644); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	if err := SaveConfig(&Config{Provider: "openai", Model: "gpt-4o", APIKey: "new-secret"}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	if leftovers := leftoverConfigTemps(t, tmpDir); len(leftovers) != 0 {
		t.Errorf("atomic overwrite left temp files: %v", leftovers)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("overwrite of looser file should keep 0600, got %04o", perm)
	}

	loaded, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if loaded.APIKey != "new-secret" || loaded.Provider != "openai" {
		t.Errorf("overwritten config = %+v", loaded)
	}
}

func TestWriteConfigFile_AtomicReplacePreservesMode(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, ".iroha.json")
	if err := os.WriteFile(path, []byte(`{"api_key":"old"}`), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if err := writeConfigFile(path, []byte(`{"api_key":"replaced"}`)); err != nil {
		t.Fatalf("writeConfigFile: %v", err)
	}
	if leftovers := leftoverConfigTemps(t, tmpDir); len(leftovers) != 0 {
		t.Errorf("writeConfigFile left temp files: %v", leftovers)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("replaced file mode = %04o, want 0600", perm)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(data) != `{"api_key":"replaced"}` {
		t.Errorf("replaced content = %q", data)
	}
}

func TestWriteConfigFile_RenameLeavesOriginalInodeIntact(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("inode replacement is a Unix rename property")
	}

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, ".iroha.json")
	original := []byte(`{"api_key":"old"}`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}

	held, err := os.Open(path)
	if err != nil {
		t.Fatalf("open original: %v", err)
	}
	defer held.Close()

	if err := writeConfigFile(path, []byte(`{"api_key":"replaced"}`)); err != nil {
		t.Fatalf("writeConfigFile: %v", err)
	}

	if _, err := held.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("seek original inode: %v", err)
	}
	stillOld, err := io.ReadAll(held)
	if err != nil {
		t.Fatalf("read original inode: %v", err)
	}
	if string(stillOld) != string(original) {
		t.Errorf("in-place overwrite mutated the original inode %q; atomic rename should leave it unchanged", stillOld)
	}

	replaced, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read replaced path: %v", err)
	}
	if string(replaced) != `{"api_key":"replaced"}` {
		t.Errorf("path content = %q", replaced)
	}
}

func TestSaveConfig_ConcurrentWritesLeaveNoTempFiles(t *testing.T) {
	tmpDir := t.TempDir()
	helperSetHome(t, tmpDir)

	const goroutines = 8
	var wg sync.WaitGroup
	errCh := make(chan error, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errCh <- SaveConfig(&Config{
				Provider: "gemini",
				Model:    "gemini-2.5-flash",
				APIKey:   "race-key",
			})
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Errorf("concurrent SaveConfig: %v", err)
		}
	}

	if leftovers := leftoverConfigTemps(t, tmpDir); len(leftovers) != 0 {
		t.Errorf("concurrent writes left temp files: %v", leftovers)
	}
	info, err := os.Stat(filepath.Join(tmpDir, ".iroha.json"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("concurrent save mode = %04o, want 0600", perm)
	}
	if _, err := LoadConfig(); err != nil {
		t.Fatalf("LoadConfig after concurrent writes: %v", err)
	}
}

func TestSaveConfig_TightensExistingPermissions(t *testing.T) {
	tmpDir := t.TempDir()
	helperSetHome(t, tmpDir)

	path := filepath.Join(tmpDir, ".iroha.json")
	if err := os.WriteFile(path, []byte(`{"provider":"glm","model":"glm-4","api_key":"old"}`), 0o644); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	if err := SaveConfig(&Config{Provider: "gemini", Model: "gemini-2.5-flash", APIKey: "secret"}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected overwrite to tighten mode to 0600, got %04o", perm)
	}
}

func TestSaveConfig_NilConfig(t *testing.T) {
	tmpDir := t.TempDir()
	helperSetHome(t, tmpDir)

	if err := SaveConfig(nil); err == nil {
		t.Fatal("expected error for nil config")
	}
}

func TestLoadConfig_MalformedInputs(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"empty file", ""},
		{"truncated json", `{"provider":"gemini"`},
		{"json array", `[{"provider":"gemini"}]`},
		{"json string", `"not-an-object"`},
		{"trailing garbage", `{"provider":"openai"} leftover`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			helperSetHome(t, tmpDir)
			if err := os.WriteFile(filepath.Join(tmpDir, ".iroha.json"), []byte(tc.body), 0o600); err != nil {
				t.Fatalf("write: %v", err)
			}
			if _, err := LoadConfig(); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestLoadConfig_GeminiRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	helperSetHome(t, tmpDir)

	original := &Config{
		Provider: "gemini",
		Model:    "gemini-2.5-flash",
		APIKey:   "gemini-secret",
		BaseURL:  "https://generativelanguage.googleapis.com",
	}
	if err := SaveConfig(original); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	loaded, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if loaded.Provider != original.Provider || loaded.Model != original.Model || loaded.APIKey != original.APIKey || loaded.BaseURL != original.BaseURL {
		t.Errorf("round-trip mismatch: %+v", loaded)
	}

	info, err := os.Stat(filepath.Join(tmpDir, ".iroha.json"))
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("saved gemini config mode = %04o, want 0600", perm)
	}
}

func TestLoadConfig_LegacyMigrationPermissions(t *testing.T) {
	tmpDir := t.TempDir()
	helperSetHome(t, tmpDir)

	legacy := Config{Provider: "gemini", Model: "gemini-2.5-flash", APIKey: "legacy-gemini"}
	data, err := json.MarshalIndent(legacy, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, ".go-claude.json"), data, 0o644); err != nil {
		t.Fatalf("write legacy: %v", err)
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Provider != "gemini" || cfg.APIKey != "legacy-gemini" {
		t.Errorf("migrated config = %+v", cfg)
	}

	info, err := os.Stat(filepath.Join(tmpDir, ".iroha.json"))
	if err != nil {
		t.Fatalf("stat migrated file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("migrated config mode = %04o, want 0600", perm)
	}
}

func TestConcurrentConfigAccess(t *testing.T) {
	tmpDir := t.TempDir()
	helperSetHome(t, tmpDir)

	if err := SaveConfig(&Config{Provider: "gemini", Model: "gemini-2.5-flash", APIKey: "race-key"}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	const goroutines = 16
	var wg sync.WaitGroup
	errCh := make(chan error, goroutines*3)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cfg, err := LoadConfig()
			if err != nil {
				errCh <- err
				return
			}
			if cfg.Provider != "gemini" || cfg.APIKey != "race-key" {
				errCh <- errUnexpectedConcurrentConfig{cfg: cfg}
			}
			_ = DefaultProviderConfig("gemini")
			_ = SuggestedModels("gemini")
			_ = EstimateCost("gemini-2.5-flash", 1000)
			_ = LookupEnvAPIKey("gemini")
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("concurrent access: %v", err)
	}
}

type errUnexpectedConcurrentConfig struct {
	cfg *Config
}

func (e errUnexpectedConcurrentConfig) Error() string {
	data, _ := json.Marshal(e.cfg)
	return "unexpected config during concurrent load: " + string(data)
}

func TestConcurrentDefaultProviderConfig(t *testing.T) {
	providers := []string{"glm", "openai", "claude", "deepseek", "kimi", "siliconflow", "gemini", "unknown"}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p := providers[i%len(providers)]
			cfg := DefaultProviderConfig(p)
			if cfg.Model == "" || cfg.EnvKey == "" {
				t.Errorf("empty defaults for %q: %+v", p, cfg)
			}
		}(i)
	}
	wg.Wait()
}
