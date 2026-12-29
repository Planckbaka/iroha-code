package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Planckbaka/iroha-code/pkg/agent"
	"github.com/Planckbaka/iroha-code/pkg/config"
)

func TestParsePlanFlagIsNotPrint(t *testing.T) {
	cfg, err := parseCLI([]string{"-p", "plan this work"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Plan || cfg.Print {
		t.Fatalf("plan=%v print=%v; -p must be plan mode only", cfg.Plan, cfg.Print)
	}
	if cfg.Prompt != "plan this work" {
		t.Fatalf("prompt = %q", cfg.Prompt)
	}
	if permissionMode(cfg) != agent.ModePlan {
		t.Fatalf("mode = %q", permissionMode(cfg))
	}

	long, err := parseCLI([]string{"--plan", "only plan"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !long.Plan || long.Print {
		t.Fatalf("--plan parsed as plan=%v print=%v", long.Plan, long.Print)
	}
}

func TestParsePrintFlags(t *testing.T) {
	cfg, err := parseCLI([]string{"-P", "--output-format", "JSON", "--session", "abc", "say hi"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Print || cfg.Plan {
		t.Fatalf("print=%v plan=%v", cfg.Print, cfg.Plan)
	}
	if cfg.OutputFormat != "json" {
		t.Fatalf("format = %q", cfg.OutputFormat)
	}
	if cfg.Session != "abc" || cfg.Prompt != "say hi" {
		t.Fatalf("session=%q prompt=%q", cfg.Session, cfg.Prompt)
	}

	last, err := parseCLI([]string{"--print", "--last", "continue", "please"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !last.Print || !last.Last || last.Prompt != "continue please" {
		t.Fatalf("parsed %+v", last)
	}
	if last.OutputFormat != "text" {
		t.Fatalf("default format = %q", last.OutputFormat)
	}

	dashed, err := parseCLI([]string{"--print", "--", "-weird prompt"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if dashed.Prompt != "-weird prompt" {
		t.Fatalf("prompt = %q", dashed.Prompt)
	}

	both, err := parseCLI([]string{"--print", "-p", "-y", "go"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !both.Print || !both.Plan || !both.Yes {
		t.Fatalf("parsed %+v", both)
	}
	if permissionMode(both) != agent.ModeAuto {
		t.Fatalf("yes must win over plan, got %q", permissionMode(both))
	}
}

func TestParsePrintRejectsInteractiveAndBadFormat(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no prompt", []string{"--print"}, "requires a prompt"},
		{"resume picker", []string{"--print", "--resume", "hi"}, "--resume"},
		{"format without print", []string{"--output-format", "json", "hi"}, "requires --print"},
		{"bad format", []string{"--print", "--output-format", "yaml", "hi"}, "invalid --output-format"},
		{"wizard", []string{"--print", "--config", "hi"}, "setup wizard"},
		{"teammate", []string{"--print", "--teammate", "worker", "hi"}, "--teammate"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseCLI(tt.args, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestHelpDocumentsPrintNotOutOfScope(t *testing.T) {
	var buf bytes.Buffer
	_, err := parseCLI([]string{"-h"}, &buf)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("err = %v", err)
	}
	usage := buf.String()
	for _, want := range []string{"--print", "-P", "--output-format", "--last", "--session", "-p", "text", "json", "session_id", "is_error"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage missing %q", want)
		}
	}
	if !strings.Contains(strings.ToLower(usage), "not print mode") {
		t.Error("usage should state that -p is not print mode")
	}
	for _, want := range []string{"marketplace list", "marketplace install", "marketplace uninstall"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage missing %q", want)
		}
	}
	for _, want := range []string{"--version", "iroha version", "iroha update", "--check", "/model"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage missing %q", want)
		}
	}
	for _, want := range []string{"--strict-sandbox", "--timeout", "--max-turns"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage missing %q", want)
		}
	}
	lower := strings.ToLower(usage)
	for _, want := range []string{"shell", "mcp", "lsp", "hook"} {
		if !strings.Contains(lower, want) {
			t.Errorf("strict-sandbox help should mention %q so the current scope is explicit", want)
		}
	}
	if !strings.Contains(lower, "shell tool") && !strings.Contains(lower, "shell tools") {
		t.Error("strict-sandbox help should state that it currently governs shell tool execution")
	}
}

func TestVersionAndUpdateAreNotPrompts(t *testing.T) {
	if !isVersionCommand([]string{"version"}) {
		t.Fatal("expected version subcommand")
	}
	if isVersionCommand([]string{"--print", "version"}) || isVersionCommand([]string{"-P", "version"}) {
		t.Fatal("a print prompt must not be treated as version")
	}
	if !isUpdateCommand([]string{"update", "--check"}) {
		t.Fatal("expected update subcommand")
	}
	if isUpdateCommand([]string{"--print", "update"}) || isUpdateCommand([]string{"-p", "update"}) {
		t.Fatal("a prompt must not be treated as update")
	}

	cfg, err := parseCLI([]string{"--version"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ShowVersion {
		t.Fatal("--version was not recorded")
	}
	printCfg, err := parseCLI([]string{"--print", "--version"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !printCfg.ShowVersion {
		t.Fatal("--print --version should still request version and skip the prompt check")
	}
	planCfg, err := parseCLI([]string{"-p"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if planCfg.ShowVersion || planCfg.Print || !planCfg.Plan {
		t.Fatalf("-p parsed as version=%v print=%v plan=%v", planCfg.ShowVersion, planCfg.Print, planCfg.Plan)
	}
}

func TestMarketplaceSubcommandIsSeparateFromPrint(t *testing.T) {
	if !isMarketplaceCommand([]string{"marketplace", "list"}) {
		t.Fatal("expected marketplace subcommand")
	}
	if isMarketplaceCommand([]string{"-P", "marketplace"}) || isMarketplaceCommand([]string{"--print", "marketplace"}) {
		t.Fatal("a print prompt must not be treated as the marketplace subcommand")
	}
	printCfg, err := parseCLI([]string{"-P", "hello"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !printCfg.Print || printCfg.Plan {
		t.Fatalf("-P parsed as print=%v plan=%v", printCfg.Print, printCfg.Plan)
	}
	planCfg, err := parseCLI([]string{"-p", "hello"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if planCfg.Print || !planCfg.Plan {
		t.Fatalf("-p parsed as print=%v plan=%v", planCfg.Print, planCfg.Plan)
	}
}

func TestPermissionModePromptDefaultsToAsk(t *testing.T) {
	cfg := cliConfig{Print: true, Prompt: "hello"}
	if permissionMode(cfg) != agent.ModeDefault {
		t.Fatalf("mode = %q", permissionMode(cfg))
	}
	if permissionMode(cliConfig{}) != "" {
		t.Fatal("interactive launch without a prompt should leave mode unset")
	}
	if permissionMode(cliConfig{DefaultMode: true}) != agent.ModeDefault {
		t.Fatal("expected default mode")
	}
}

type stubSessions struct {
	list       []agent.SessionMetadata
	err        error
	forkErr    error
	forkedFrom string
	forkedTo   string
}

func (s *stubSessions) ListSavedSessions() ([]agent.SessionMetadata, error) {
	return s.list, s.err
}

func (s *stubSessions) ForkSession(_ context.Context, originalID, newID string) error {
	s.forkedFrom = originalID
	s.forkedTo = newID
	return s.forkErr
}

func TestResolveSessionHeadlessAndInteractive(t *testing.T) {
	cat := &stubSessions{list: []agent.SessionMetadata{
		{ID: "new", FirstPrompt: "latest"},
		{ID: "old", FirstPrompt: "older"},
	}}
	var status bytes.Buffer

	got, err := resolveSession(context.Background(), cat, cliConfig{Print: true, Last: true}, &status, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "new" || got.Picker {
		t.Fatalf("last choice = %+v", got)
	}
	if !strings.Contains(status.String(), "new") {
		t.Fatalf("status = %q", status.String())
	}

	_, err = resolveSession(context.Background(), &stubSessions{}, cliConfig{Print: true, Last: true}, io.Discard, nil)
	if err == nil || !strings.Contains(err.Error(), "no saved sessions") {
		t.Fatalf("empty --last error = %v", err)
	}

	status.Reset()
	got, err = resolveSession(context.Background(), &stubSessions{}, cliConfig{Last: true}, &status, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "" || got.Picker {
		t.Fatalf("interactive empty last = %+v", got)
	}
	if !strings.Contains(status.String(), "No active sessions") {
		t.Fatalf("status = %q", status.String())
	}

	got, err = resolveSession(context.Background(), cat, cliConfig{Print: true, Session: "old"}, io.Discard, nil)
	if err != nil || got.ID != "old" {
		t.Fatalf("session resume = %+v err=%v", got, err)
	}
	_, err = resolveSession(context.Background(), cat, cliConfig{Print: true, Session: "missing"}, io.Discard, nil)
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing session error = %v", err)
	}

	got, err = resolveSession(context.Background(), cat, cliConfig{Session: "missing"}, io.Discard, nil)
	if err != nil || got.ID != "missing" {
		t.Fatalf("interactive missing session = %+v err=%v", got, err)
	}

	got, err = resolveSession(context.Background(), cat, cliConfig{Resume: true}, io.Discard, nil)
	if err != nil || !got.Picker || got.ID != "" {
		t.Fatalf("picker = %+v err=%v", got, err)
	}

	got, err = resolveSession(context.Background(), cat, cliConfig{Fork: "old"}, io.Discard, func() string { return "forked-id" })
	if err != nil || got.ID != "forked-id" {
		t.Fatalf("fork = %+v err=%v", got, err)
	}
	if cat.forkedFrom != "old" || cat.forkedTo != "forked-id" {
		t.Fatalf("fork call = %s -> %s", cat.forkedFrom, cat.forkedTo)
	}
}

func TestWriteHeadlessResultTextAndJSON(t *testing.T) {
	res := agent.HeadlessResult{
		Type:           "result",
		SessionID:      "sess-1",
		Model:          "gpt-4o",
		PermissionMode: "plan",
		Result:         "hello",
		Tokens:         10,
		CostUSD:        0.01,
	}
	var text bytes.Buffer
	if err := writeHeadlessResult(&text, "text", res); err != nil {
		t.Fatal(err)
	}
	if text.String() != "hello\n" {
		t.Fatalf("text = %q", text.String())
	}

	res.Result = "hello\n"
	text.Reset()
	if err := writeHeadlessResult(&text, "text", res); err != nil {
		t.Fatal(err)
	}
	if text.String() != "hello\n" {
		t.Fatalf("text with newline = %q", text.String())
	}

	res.Result = "   "
	text.Reset()
	if err := writeHeadlessResult(&text, "text", res); err != nil {
		t.Fatal(err)
	}
	if text.Len() != 0 {
		t.Fatalf("blank text = %q", text.String())
	}

	res.Result = "hello"
	var js bytes.Buffer
	if err := writeHeadlessResult(&js, "json", res); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(js.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["type"] != "result" || got["session_id"] != "sess-1" || got["result"] != "hello" {
		t.Fatalf("json = %s", js.String())
	}
	if got["permission_mode"] != "plan" || got["is_error"] != false {
		t.Fatalf("json flags = %s", js.String())
	}
	if _, ok := got["error"]; ok {
		t.Fatalf("success json should omit error: %s", js.String())
	}
	if !strings.Contains(js.String(), "\n  ") {
		t.Fatalf("expected indented json: %s", js.String())
	}

	res.IsError = true
	res.Error = "boom"
	js.Reset()
	if err := writeHeadlessResult(&js, "json", res); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(js.String(), `"error": "boom"`) {
		t.Fatalf("error json = %s", js.String())
	}
}

func TestRunPrintEndToEndTextJSONAndLast(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, key := range []string{
		"ZHIPU_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY",
		"DEEPSEEK_API_KEY", "MOONSHOT_API_KEY", "SILICONFLOW_API_KEY",
	} {
		t.Setenv(key, "")
	}
	stopCron := func() {
		defer func() { _ = recover() }()
		agent.GlobalCronScheduler.Stop()
	}
	t.Cleanup(func() {
		stopCron()
		_ = agent.GlobalPermissionManager.SetMode(agent.ModeDefault)
	})

	sse := []string{
		`data: {"choices":[{"delta":{"content":"Mocked execution response"}}]}`,
		`data: [DONE]`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range sse {
			fmt.Fprintln(w, event)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	base := cliConfig{
		Print:        true,
		Plan:         true,
		Prompt:       "hello from print",
		OutputFormat: "json",
		Provider:     "openai",
		Model:        "gpt-4o",
		APIKey:       "sk-test",
		BaseURL:      server.URL,
		Set: map[string]bool{
			"provider": true,
			"model":    true,
			"apikey":   true,
			"baseurl":  true,
		},
	}

	code, stdout, stderr := captureStd(t, func() int { return run(base) })
	if code != 0 {
		t.Fatalf("json run exit %d\nstderr:\n%s", code, stderr)
	}
	if strings.Contains(stdout, "Initializing") || strings.Contains(stdout, "session:") {
		t.Fatalf("stdout mixed with status: %q", stdout)
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(stdout), &first); err != nil {
		t.Fatalf("json stdout %q: %v", stdout, err)
	}
	if first["type"] != "result" || first["result"] != "Mocked execution response" {
		t.Fatalf("json = %s", stdout)
	}
	if first["permission_mode"] != "plan" {
		t.Fatalf("plan flag should set permission_mode plan, got %#v", first["permission_mode"])
	}
	if !strings.Contains(stderr, "Initializing") {
		t.Fatalf("stderr missing status: %q", stderr)
	}
	match := regexp.MustCompile(`session: ([0-9a-fA-F-]+)`).FindStringSubmatch(stderr)
	if match == nil {
		t.Fatalf("stderr missing session id: %q", stderr)
	}
	sessionID := match[1]
	if first["session_id"] != sessionID {
		t.Fatalf("session_id = %#v, stderr %s", first["session_id"], sessionID)
	}
	stopCron()

	resumed := base
	resumed.Plan = false
	resumed.Last = true
	resumed.OutputFormat = "text"
	resumed.Prompt = "continue"
	code, stdout, stderr = captureStd(t, func() int { return run(resumed) })
	if code != 0 {
		t.Fatalf("text --last exit %d\nstderr:\n%s", code, stderr)
	}
	if stdout != "Mocked execution response\n" {
		t.Fatalf("stdout = %q", stdout)
	}
	if strings.Contains(stdout, "Initializing") {
		t.Fatalf("text stdout not clean: %q", stdout)
	}
	if !strings.Contains(stderr, "Auto-resuming most recent session: "+sessionID) {
		t.Fatalf("stderr = %q", stderr)
	}
}

func captureStd(t *testing.T, fn func() int) (int, string, string) {
	t.Helper()
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW
	defer func() {
		os.Stdout, os.Stderr = oldOut, oldErr
	}()

	code := fn()
	_ = outW.Close()
	_ = errW.Close()
	os.Stdout, os.Stderr = oldOut, oldErr

	outBytes, err := io.ReadAll(outR)
	if err != nil {
		t.Fatal(err)
	}
	errBytes, err := io.ReadAll(errR)
	if err != nil {
		t.Fatal(err)
	}
	return code, string(outBytes), string(errBytes)
}

func TestResolveRuntimeConfigAPIKeyPrecedence(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "env-gemini-key")
	t.Setenv("OPENAI_API_KEY", "env-openai-key")
	t.Setenv("ZHIPU_API_KEY", "env-glm-key")

	loaded := &config.Config{Provider: "gemini", APIKey: "file-gemini-key"}

	_, model, key, baseURL, _, _ := resolveRuntimeConfig(cliConfig{
		Provider: "gemini",
		APIKey:   "flag-gemini-key",
		Set:      map[string]bool{"provider": true, "apikey": true},
	}, loaded)
	if key != "flag-gemini-key" {
		t.Errorf("flag should win, got %q", key)
	}
	if model != "gemini-2.5-flash" {
		t.Errorf("gemini default model = %q, want gemini-2.5-flash", model)
	}
	if baseURL != "https://generativelanguage.googleapis.com" {
		t.Errorf("gemini default base URL = %q", baseURL)
	}

	_, _, key, _, _, _ = resolveRuntimeConfig(cliConfig{
		Provider: "gemini",
		Set:      map[string]bool{"provider": true},
	}, loaded)
	if key != "env-gemini-key" {
		t.Errorf("env should override file key, got %q", key)
	}

	t.Setenv("GEMINI_API_KEY", "")
	_, _, key, _, _, _ = resolveRuntimeConfig(cliConfig{
		Provider: "gemini",
		Set:      map[string]bool{"provider": true},
	}, loaded)
	if key != "file-gemini-key" {
		t.Errorf("file key should be used when env is empty, got %q", key)
	}

	_, _, key, _, _, _ = resolveRuntimeConfig(cliConfig{
		Provider: "gemini",
		APIKey:   "  \t ",
		Set:      map[string]bool{"provider": true, "apikey": true},
	}, loaded)
	if key != "file-gemini-key" {
		t.Errorf("whitespace-only flag should fall through, got %q", key)
	}

	t.Setenv("GEMINI_API_KEY", "   ")
	loaded.APIKey = "  file-gemini-key  "
	_, _, key, _, _, _ = resolveRuntimeConfig(cliConfig{
		Provider: "gemini",
		Set:      map[string]bool{"provider": true},
	}, loaded)
	if key != "file-gemini-key" {
		t.Errorf("whitespace-only env should fall through to trimmed file key, got %q", key)
	}

	loaded.APIKey = " \n "
	_, _, key, _, _, _ = resolveRuntimeConfig(cliConfig{
		Provider: "gemini",
		Set:      map[string]bool{"provider": true},
	}, loaded)
	if key != "" {
		t.Errorf("whitespace-only file key should resolve empty, got %q", key)
	}

	_, _, key, _, _, _ = resolveRuntimeConfig(cliConfig{
		Provider: "openai",
		Set:      map[string]bool{"provider": true},
	}, &config.Config{APIKey: "file-openai"})
	if key != "env-openai-key" {
		t.Errorf("openai env key = %q, want env-openai-key", key)
	}
}

func TestHelpDocumentsStrictSandboxShellScope(t *testing.T) {
	var buf bytes.Buffer
	_, err := parseCLI([]string{"-h"}, &buf)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("err = %v", err)
	}
	usage := buf.String()
	lower := strings.ToLower(usage)
	if !strings.Contains(usage, "--strict-sandbox") {
		t.Fatal("usage missing --strict-sandbox")
	}
	for _, want := range []string{"shell tool", "mcp", "lsp", "hook"} {
		if !strings.Contains(lower, want) {
			t.Errorf("strict-sandbox help missing %q", want)
		}
	}
	if !strings.Contains(lower, "does not") && !strings.Contains(lower, "not yet") {
		t.Error("strict-sandbox help should say MCP/LSP/hooks are not yet sandboxed")
	}
}

func TestParseBudgetAndStrictSandboxFlags(t *testing.T) {
	cfg, err := parseCLI([]string{"hello"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.StrictSandbox || cfg.Timeout != 0 || cfg.MaxTurns != 0 {
		t.Fatalf("defaults = strict=%v timeout=%s max-turns=%d", cfg.StrictSandbox, cfg.Timeout, cfg.MaxTurns)
	}

	cfg, err = parseCLI([]string{
		"--print", "--strict-sandbox", "--timeout", "45s", "--max-turns", "8", "run eval",
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Print || !cfg.StrictSandbox {
		t.Fatalf("print=%v strict=%v", cfg.Print, cfg.StrictSandbox)
	}
	if cfg.Timeout != 45*time.Second {
		t.Fatalf("timeout = %s", cfg.Timeout)
	}
	if cfg.MaxTurns != 8 {
		t.Fatalf("max-turns = %d", cfg.MaxTurns)
	}
	if cfg.Prompt != "run eval" {
		t.Fatalf("prompt = %q", cfg.Prompt)
	}

	zero, err := parseCLI([]string{"-P", "--timeout", "0", "--max-turns", "0", "ok"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if zero.Timeout != 0 || zero.MaxTurns != 0 {
		t.Fatalf("explicit zeros = timeout=%s max-turns=%d", zero.Timeout, zero.MaxTurns)
	}

	interactive, err := parseCLI([]string{"--strict-sandbox", "edit this"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !interactive.StrictSandbox || interactive.Print {
		t.Fatalf("interactive strict = %+v", interactive)
	}
}

func TestParseRejectsNegativeTimeoutAndMaxTurns(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"negative timeout", []string{"--print", "--timeout", "-1s", "hi"}, "invalid --timeout"},
		{"negative timeout equals", []string{"--print", "--timeout=-2m", "hi"}, "invalid --timeout"},
		{"negative max-turns", []string{"--print", "--max-turns", "-1", "hi"}, "invalid --max-turns"},
		{"negative max-turns without print", []string{"--max-turns", "-3", "hi"}, "invalid --max-turns"},
		{"negative timeout with version", []string{"--timeout", "-1s", "--version"}, "invalid --timeout"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseCLI(tt.args, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
			if !strings.Contains(err.Error(), ">=") && !strings.Contains(err.Error(), "must be") {
				t.Fatalf("error should explain the non-negative bound: %v", err)
			}
		})
	}
}

func TestParseBudgetFlagsRequirePrint(t *testing.T) {
	_, err := parseCLI([]string{"--timeout", "5s", "hi"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "--timeout requires --print") {
		t.Fatalf("timeout without print error = %v", err)
	}
	_, err = parseCLI([]string{"--max-turns", "3", "hi"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "--max-turns requires --print") {
		t.Fatalf("max-turns without print error = %v", err)
	}
}

func TestStrictSandboxWiring(t *testing.T) {
	orig := agent.SandboxStrict()
	t.Cleanup(func() { agent.SetSandboxStrict(orig) })

	agent.SetSandboxStrict(false)
	applyCLIRuntime(cliConfig{})
	if agent.SandboxStrict() {
		t.Fatal("default CLI config must leave sandbox strict off")
	}

	cfg, err := parseCLI([]string{"--strict-sandbox", "do work"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.StrictSandbox {
		t.Fatal("--strict-sandbox was not recorded")
	}
	applyCLIRuntime(cfg)
	if !agent.SandboxStrict() {
		t.Fatal("--strict-sandbox should call SetSandboxStrict(true) before agent/TUI/headless modes")
	}
}

func TestHeadlessRequestFromCLIPassesBudgets(t *testing.T) {
	cfg, err := parseCLI([]string{"--print", "--timeout", "2m", "--max-turns", "4", "budgeted"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	req := headlessRequestFromCLI(cfg, "sess-budget", io.Discard)
	if req.Prompt != "budgeted" || req.SessionID != "sess-budget" {
		t.Fatalf("request identity = %+v", req)
	}
	if req.Timeout != 2*time.Minute {
		t.Fatalf("Timeout = %s, want 2m", req.Timeout)
	}
	if req.MaxTurns != 4 {
		t.Fatalf("MaxTurns = %d, want 4", req.MaxTurns)
	}
	if req.UserID != agent.DefaultUserID {
		t.Fatalf("UserID = %q", req.UserID)
	}

	plain, err := parseCLI([]string{"--print", "plain"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	plainReq := headlessRequestFromCLI(plain, "sess-plain", io.Discard)
	if plainReq.Timeout != 0 || plainReq.MaxTurns != 0 {
		t.Fatalf("unbounded defaults = timeout=%s max-turns=%d", plainReq.Timeout, plainReq.MaxTurns)
	}
}

func TestRunAppliesStrictSandboxBeforePrint(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, key := range []string{
		"ZHIPU_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY",
		"DEEPSEEK_API_KEY", "MOONSHOT_API_KEY", "SILICONFLOW_API_KEY",
	} {
		t.Setenv(key, "")
	}
	orig := agent.SandboxStrict()
	t.Cleanup(func() {
		agent.SetSandboxStrict(orig)
		defer func() { _ = recover() }()
		agent.GlobalCronScheduler.Stop()
		_ = agent.GlobalPermissionManager.SetMode(agent.ModeDefault)
	})
	agent.SetSandboxStrict(false)

	sse := []string{
		`data: {"choices":[{"delta":{"content":"Mocked execution response"}}]}`,
		`data: [DONE]`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range sse {
			fmt.Fprintln(w, event)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	code, stdout, stderr := captureStd(t, func() int {
		return run(cliConfig{
			Print:         true,
			Plan:          true,
			StrictSandbox: true,
			Prompt:        "hello from print",
			OutputFormat:  "text",
			Timeout:       5 * time.Second,
			MaxTurns:      4,
			Provider:      "openai",
			Model:         "gpt-4o",
			APIKey:        "sk-test",
			BaseURL:       server.URL,
			Set: map[string]bool{
				"provider": true,
				"model":    true,
				"apikey":   true,
				"baseurl":  true,
			},
		})
	})
	if code != 0 {
		t.Fatalf("print run exit %d\nstderr:\n%s", code, stderr)
	}
	if stdout != "Mocked execution response\n" {
		t.Fatalf("stdout = %q", stdout)
	}
	if !agent.SandboxStrict() {
		t.Fatal("run() with --strict-sandbox should enable fail-closed sandboxing")
	}
}

func TestRunPrintRefusesWizard(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, key := range []string{
		"ZHIPU_API_KEY", "OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY",
		"DEEPSEEK_API_KEY", "MOONSHOT_API_KEY", "SILICONFLOW_API_KEY",
	} {
		t.Setenv(key, "")
	}

	code := run(cliConfig{Print: true, Prompt: "hello", OutputFormat: "text", Set: map[string]bool{}})
	if code == 0 {
		t.Fatal("print mode without config should fail instead of opening the wizard")
	}

	code = run(cliConfig{
		Print:        true,
		Prompt:       "hello",
		OutputFormat: "text",
		Provider:     "openai",
		Set:          map[string]bool{"provider": true},
	})
	if code == 0 {
		t.Fatal("print mode with a provider but no API key should fail")
	}
}
