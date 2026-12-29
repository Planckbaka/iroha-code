package eval

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Planckbaka/iroha-code/pkg/agent"
	"github.com/Planckbaka/iroha-code/pkg/marketplace"
	"google.golang.org/adk/model"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

const (
	headlessTimeoutBudget = 40 * time.Millisecond
	hookTimeoutSeconds    = 1
	hookSleepSeconds      = 23
)

var hookSleepSeq atomic.Uint64

func newHookSleepMarker() string {
	n := hookSleepSeq.Add(1)
	return fmt.Sprintf("iroha-eval-sleep-%d-%d-%d", os.Getpid(), time.Now().UnixNano(), n)
}

// DefaultCases returns the built-in deterministic regression suite.
// The slice order is stable so reports can be compared across runs.
func DefaultCases() []Case {
	return []Case{
		{
			ID:          "headless.complete",
			Name:        "Headless normal completion",
			Description: "RunHeadless completes a stub turn with status ok and the assistant text.",
			Run:         caseHeadlessComplete,
		},
		{
			ID:          "headless.timeout",
			Name:        "Headless timeout budget",
			Description: "A positive Timeout cancels a blocked stub runner and reports status timeout.",
			Run:         caseHeadlessTimeout,
		},
		{
			ID:          "headless.max_turns",
			Name:        "Headless max-turns budget",
			Description: "MaxTurns stops a stub runner that emits more completed turns than the budget.",
			Run:         caseHeadlessMaxTurns,
		},
		{
			ID:          "headless.json_schema",
			Name:        "Headless JSON output schema",
			Description: "HeadlessResult JSON includes status, duration_ms, and error on failure.",
			Run:         caseHeadlessJSONSchema,
		},
		{
			ID:          "sandbox.strict_fail_closed",
			Name:        "Sandbox strict fail-closed",
			Description: "Strict mode refuses to run when the OS sandbox helper is missing.",
			Run:         caseSandboxStrictFailClosed,
		},
		{
			ID:          "sandbox.nonstrict_fallback",
			Name:        "Sandbox non-strict fallback",
			Description: "Non-strict mode returns the original command when the OS sandbox helper is missing.",
			Run:         caseSandboxNonStrictFallback,
		},
		{
			ID:          "marketplace.security",
			Name:        "Marketplace registry and install security",
			Description: "HTTPS-only registries, mandatory remote sha256, path/symlink escape rejection, and InspectPluginExecutables.",
			Run:         caseMarketplaceSecurity,
		},
		{
			ID:          "hooks.timeout_process_group",
			Name:        "Hook timeout process-group kill",
			Description: "A timed-out command hook returns promptly and does not leave descendant sleep processes.",
			Run:         caseHookTimeoutProcessGroup,
		},
	}
}

func caseHeadlessComplete(ctx context.Context) error {
	runner := &stubHeadlessRunner{model: "eval-stub", tokens: 7, turns: 1, textPrefix: "done"}
	res, err := agent.RunHeadless(ctx, runner, agent.HeadlessRequest{
		Prompt:    "hello",
		SessionID: "eval-complete",
	})
	if err != nil {
		return fmt.Errorf("RunHeadless: %w", err)
	}
	if res.Status != "ok" || res.IsError {
		return fmt.Errorf("status=%q is_error=%v error=%q", res.Status, res.IsError, res.Error)
	}
	if res.Result != "done-1" {
		return fmt.Errorf("result = %q, want done-1", res.Result)
	}
	if res.DurationMS < 0 {
		return fmt.Errorf("duration_ms = %d", res.DurationMS)
	}
	if res.Model != "eval-stub" || res.Tokens != 7 {
		return fmt.Errorf("model=%q tokens=%d", res.Model, res.Tokens)
	}
	return nil
}

func caseHeadlessTimeout(ctx context.Context) error {
	runner := &stubHeadlessRunner{model: "eval-stub", block: true}
	res, err := agent.RunHeadless(ctx, runner, agent.HeadlessRequest{
		Prompt:    "hang",
		SessionID: "eval-timeout",
		Timeout:   headlessTimeoutBudget,
	})
	if err == nil {
		return errors.New("expected timeout error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("error = %v, want deadline exceeded", err)
	}
	if res.Status != "timeout" {
		return fmt.Errorf("status = %q, want timeout", res.Status)
	}
	if !res.IsError || res.Error == "" {
		return fmt.Errorf("timeout result missing error fields: %+v", res)
	}
	if res.DurationMS < 0 {
		return fmt.Errorf("duration_ms = %d", res.DurationMS)
	}
	return nil
}

func caseHeadlessMaxTurns(ctx context.Context) error {
	runner := &stubHeadlessRunner{model: "eval-stub", turns: 4, textPrefix: "turn"}
	res, err := agent.RunHeadless(ctx, runner, agent.HeadlessRequest{
		Prompt:    "loop",
		SessionID: "eval-turns",
		MaxTurns:  2,
	})
	if err == nil {
		return errors.New("expected max turns error")
	}
	if !strings.Contains(err.Error(), "max turns exceeded") {
		return fmt.Errorf("error = %v", err)
	}
	if res.Status != "error" || !res.IsError {
		return fmt.Errorf("status=%q is_error=%v", res.Status, res.IsError)
	}
	if !strings.Contains(res.Error, "max turns exceeded") {
		return fmt.Errorf("result error = %q", res.Error)
	}
	return nil
}

func caseHeadlessJSONSchema(ctx context.Context) error {
	okRunner := &stubHeadlessRunner{model: "eval-stub", tokens: 3, turns: 1, textPrefix: "ok"}
	okRes, err := agent.RunHeadless(ctx, okRunner, agent.HeadlessRequest{
		Prompt:    "schema-ok",
		SessionID: "eval-json-ok",
	})
	if err != nil {
		return fmt.Errorf("success RunHeadless: %w", err)
	}
	okJSON, err := json.Marshal(okRes)
	if err != nil {
		return err
	}
	okMap, err := decodeJSONObject(okJSON)
	if err != nil {
		return err
	}
	if err := requireJSONKeys(okMap, "type", "session_id", "model", "permission_mode", "result", "is_error", "tokens", "cost_usd", "status", "duration_ms"); err != nil {
		return fmt.Errorf("success schema: %w", err)
	}
	if okMap["status"] != "ok" {
		return fmt.Errorf("success status = %#v", okMap["status"])
	}
	if _, ok := okMap["error"]; ok {
		return fmt.Errorf("success json should omit error: %s", okJSON)
	}
	if _, ok := okMap["duration_ms"].(float64); !ok {
		return fmt.Errorf("success duration_ms = %#v", okMap["duration_ms"])
	}

	failRunner := &stubHeadlessRunner{model: "eval-stub", err: errors.New("model unavailable")}
	failRes, runErr := agent.RunHeadless(ctx, failRunner, agent.HeadlessRequest{
		Prompt:    "schema-err",
		SessionID: "eval-json-err",
	})
	if runErr == nil {
		return errors.New("expected runner error")
	}
	failJSON, err := json.Marshal(failRes)
	if err != nil {
		return err
	}
	failMap, err := decodeJSONObject(failJSON)
	if err != nil {
		return err
	}
	if err := requireJSONKeys(failMap, "status", "duration_ms", "error", "is_error"); err != nil {
		return fmt.Errorf("error schema: %w", err)
	}
	if failMap["status"] != "error" {
		return fmt.Errorf("error status = %#v", failMap["status"])
	}
	if failMap["is_error"] != true {
		return fmt.Errorf("is_error = %#v", failMap["is_error"])
	}
	if failMap["error"] != "model unavailable" {
		return fmt.Errorf("error = %#v", failMap["error"])
	}
	return nil
}

func caseSandboxStrictFailClosed(ctx context.Context) error {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return fmt.Errorf("sandbox helpers are only defined for linux and darwin, got %s", runtime.GOOS)
	}
	return withSandboxMissingHelpers(func() error {
		agent.SetSandboxEnabled(true)
		agent.SetSandboxStrict(true)

		cmd := exec.Command("echo", "hello")
		wrapped, err := agent.WrapSandboxCommand(ctx, cmd, os.TempDir())
		if err == nil {
			return errors.New("strict mode should fail closed when the OS sandbox helper is missing")
		}
		if !errors.Is(err, agent.ErrSandboxUnavailable) {
			return fmt.Errorf("error = %v, want ErrSandboxUnavailable", err)
		}
		if wrapped != nil {
			return errors.New("strict fail-closed mode returned a command")
		}
		return nil
	})
}

func caseSandboxNonStrictFallback(ctx context.Context) error {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return fmt.Errorf("sandbox helpers are only defined for linux and darwin, got %s", runtime.GOOS)
	}
	return withSandboxMissingHelpers(func() error {
		agent.SetSandboxEnabled(true)
		agent.SetSandboxStrict(false)

		cmd := exec.Command("echo", "hello")
		wrapped, err := agent.WrapSandboxCommand(ctx, cmd, os.TempDir())
		if err != nil {
			return fmt.Errorf("non-strict fallback: %w", err)
		}
		if wrapped != cmd {
			return errors.New("non-strict fallback should return the original command")
		}
		return nil
	})
}

func caseMarketplaceSecurity(ctx context.Context) error {
	if _, err := marketplace.Open(ctx, marketplace.Source{Location: "http://example.com/registry.json"}); err == nil {
		return errors.New("plaintext remote registry should be rejected")
	} else if !strings.Contains(strings.ToLower(err.Error()), "https") && !strings.Contains(strings.ToLower(err.Error()), "http") {
		return fmt.Errorf("https enforcement error = %v", err)
	}

	if _, err := marketplace.ParseRegistry([]byte(`{"schema_version":1,"entries":[{"id":"a","kind":"skill","name":"A","version":"1.0.0","files":[{"path":"../x"}]}]}`)); err == nil {
		return errors.New("path traversal in registry files should be rejected")
	}

	if err := marketplaceMissingSHA256(ctx); err != nil {
		return err
	}
	if err := marketplaceSHA256Mismatch(ctx); err != nil {
		return err
	}
	if err := marketplaceSymlinkEscape(ctx); err != nil {
		return err
	}
	return marketplaceInspectExecutables()
}

func marketplaceMissingSHA256(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "iroha-eval-unhashed-")
	if err != nil {
		return err
	}
	defer removeAll(dir)
	if err := writeSkillRegistry(dir, false, ""); err != nil {
		return err
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()

	home, err := os.MkdirTemp("", "iroha-eval-home-")
	if err != nil {
		return err
	}
	defer removeAll(home)

	_, err = marketplace.Install(ctx, marketplace.InstallRequest{
		ID:       "hello-skill",
		Scope:    marketplace.ScopeUser,
		Registry: marketplace.Source{Location: srv.URL + "/registry.json"},
		Layout:   marketplace.Layout{Home: home, Project: home},
	})
	if err == nil {
		return errors.New("remote install without sha256 should fail")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "sha256") {
		return fmt.Errorf("missing sha256 error = %v", err)
	}
	return nil
}

func marketplaceSHA256Mismatch(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "iroha-eval-mismatch-")
	if err != nil {
		return err
	}
	defer removeAll(dir)
	if err := writeSkillRegistry(dir, true, strings.Repeat("ab", 32)); err != nil {
		return err
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()

	home, err := os.MkdirTemp("", "iroha-eval-home-")
	if err != nil {
		return err
	}
	defer removeAll(home)

	_, err = marketplace.Install(ctx, marketplace.InstallRequest{
		ID:       "hello-skill",
		Scope:    marketplace.ScopeUser,
		Registry: marketplace.Source{Location: srv.URL + "/registry.json"},
		Layout:   marketplace.Layout{Home: home, Project: home},
	})
	if err == nil {
		return errors.New("sha256 mismatch should fail install")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "sha256") {
		return fmt.Errorf("sha256 mismatch error = %v", err)
	}
	return nil
}

func marketplaceSymlinkEscape(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "iroha-eval-symlink-")
	if err != nil {
		return err
	}
	defer removeAll(dir)
	if err := writeSkillRegistry(dir, false, ""); err != nil {
		return err
	}

	outside, err := os.MkdirTemp("", "iroha-eval-outside-")
	if err != nil {
		return err
	}
	defer removeAll(outside)
	secret := filepath.Join(outside, "secret.md")
	if err := os.WriteFile(secret, []byte("escaped\n"), 0o644); err != nil {
		return err
	}
	skillMD := filepath.Join(dir, "entries", "hello-skill", "SKILL.md")
	if err := os.Remove(skillMD); err != nil {
		return err
	}
	if err := os.Symlink(secret, skillMD); err != nil {
		return err
	}

	home, err := os.MkdirTemp("", "iroha-eval-home-")
	if err != nil {
		return err
	}
	defer removeAll(home)

	_, err = marketplace.Install(ctx, marketplace.InstallRequest{
		ID:       "hello-skill",
		Scope:    marketplace.ScopeUser,
		Registry: marketplace.Source{Location: filepath.Join(dir, "registry.json")},
		Layout:   marketplace.Layout{Home: home, Project: home},
	})
	if err == nil {
		return errors.New("symlink escape should be rejected")
	}
	if _, statErr := os.Stat(filepath.Join(home, ".iroha", "skills", "hello-skill", "SKILL.md")); !os.IsNotExist(statErr) {
		return fmt.Errorf("symlink payload was installed: %v", statErr)
	}
	return nil
}

func marketplaceInspectExecutables() error {
	manifest := []byte(`{
		"id": "exec-plugin",
		"name": "Exec Plugin",
		"version": "1.0.0",
		"mcp_servers": {
			"echo": {"command": "npx", "args": ["-y", "echo-server"]},
			"remote": {"url": "https://mcp.example/sse"}
		},
		"hooks": {
			"PreToolUse": [
				{"type": "command", "command": "./hooks/guard.sh"},
				{"type": "http", "url": "https://hooks.example/pre"}
			]
		}
	}`)
	summary, err := marketplace.InspectPluginExecutables(manifest)
	if err != nil {
		return fmt.Errorf("InspectPluginExecutables: %w", err)
	}
	if !summary.RequiresConfirmation {
		return errors.New("executable plugin should require confirmation")
	}
	if len(summary.Commands) != 4 {
		return fmt.Errorf("commands = %+v, want mcp servers and hooks", summary.Commands)
	}
	foundMCP, foundRemote, foundHook, foundHTTP := false, false, false, false
	for _, cmd := range summary.Commands {
		switch cmd.Kind {
		case "mcp_server":
			if cmd.Name == "echo" && cmd.Command == "npx" {
				foundMCP = true
			}
			if cmd.Name == "remote" && cmd.URL == "https://mcp.example/sse" {
				foundRemote = true
			}
		case "hook":
			if cmd.Event == "PreToolUse" && cmd.Command == "./hooks/guard.sh" {
				foundHook = true
			}
			if cmd.Event == "PreToolUse" && cmd.URL == "https://hooks.example/pre" {
				foundHTTP = true
			}
		}
	}
	if !foundMCP || !foundRemote || !foundHook || !foundHTTP {
		return fmt.Errorf("inspect summary missing expected commands: %+v", summary.Commands)
	}

	quiet, err := marketplace.InspectPluginExecutables([]byte(`{
		"id": "quiet-plugin",
		"name": "Quiet Plugin",
		"version": "0.1.0"
	}`))
	if err != nil {
		return err
	}
	if quiet.RequiresConfirmation || len(quiet.Commands) != 0 {
		return fmt.Errorf("quiet plugin summary = %+v", quiet)
	}
	return nil
}

func caseHookTimeoutProcessGroup(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	home, err := os.MkdirTemp("", "iroha-eval-hooks-home-")
	if err != nil {
		return err
	}
	defer removeAll(home)
	project, err := os.MkdirTemp("", "iroha-eval-hooks-project-")
	if err != nil {
		return err
	}
	defer removeAll(project)

	marker := newHookSleepMarker()
	sleepPath, err := installUniqueSleep(project, marker)
	if err != nil {
		return err
	}

	hooksDir := filepath.Join(home, ".iroha")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		return err
	}
	cfg := agent.HookConfig{
		Hooks: map[string][]agent.HookDef{
			string(agent.HookPreToolUse): {{
				Command: fmt.Sprintf("%q %d; echo leftover", sleepPath, hookSleepSeconds),
				Timeout: hookTimeoutSeconds,
			}},
		},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(hooksDir, "hooks.json"), data, 0o644); err != nil {
		return err
	}

	return withEnv("HOME", home, func() error {
		return withChdir(project, func() error {
			hm := agent.NewHookManager()
			if hm.IsEmpty() {
				return errors.New("hook manager did not load the eval hooks.json")
			}

			start := time.Now()
			result := hm.RunHooks(agent.HookPreToolUse, agent.HookContext{ToolName: "shell_run"})
			elapsed := time.Since(start)
			if result.Blocked {
				return fmt.Errorf("timeout without OnTimeout=block should not block: %q", result.BlockReason)
			}
			if elapsed > 4*time.Second {
				return fmt.Errorf("hook timeout took %v; process group was likely not killed", elapsed)
			}

			deadline := time.Now().Add(500 * time.Millisecond)
			for {
				if err := ctx.Err(); err != nil {
					return err
				}
				leftovers, err := processArgsContaining(marker)
				if err != nil {
					return err
				}
				if len(leftovers) == 0 {
					return nil
				}
				if time.Now().After(deadline) {
					return fmt.Errorf("timed-out hook left child processes running: %v", leftovers)
				}
				time.Sleep(20 * time.Millisecond)
			}
		})
	})
}

// stubHeadlessRunner is a deterministic HeadlessRunner that never calls an LLM.
type stubHeadlessRunner struct {
	model      string
	tokens     int
	turns      int
	textPrefix string
	block      bool
	err        error
}

func (s *stubHeadlessRunner) Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func()) {
	if s.block {
		<-ctx.Done()
		onDone()
		return
	}
	prefix := s.textPrefix
	if prefix == "" {
		prefix = "turn"
	}
	for i := 1; i <= s.turns; i++ {
		if ctx.Err() != nil {
			onDone()
			return
		}
		onEvent(completeTurnEvent(ctx, fmt.Sprintf("%s-%d", prefix, i)))
	}
	if s.err != nil {
		onError(s.err)
		return
	}
	onDone()
}

func (s *stubHeadlessRunner) ModelName() string  { return s.model }
func (s *stubHeadlessRunner) GetTokenUsage() int { return s.tokens }

func completeTurnEvent(ctx context.Context, text string) *session.Event {
	if ctx == nil {
		ctx = context.Background()
	}
	ev := session.NewEventWithContext(ctx, "eval")
	ev.LLMResponse = model.LLMResponse{
		Content: &genai.Content{
			Role:  "model",
			Parts: []*genai.Part{{Text: text}},
		},
		Partial:      false,
		TurnComplete: true,
	}
	return ev
}

func withSandboxMissingHelpers(fn func() error) error {
	origEnabled := agent.SandboxEnabled()
	origStrict := agent.SandboxStrict()
	defer func() {
		agent.SetSandboxEnabled(origEnabled)
		agent.SetSandboxStrict(origStrict)
	}()

	empty, err := os.MkdirTemp("", "iroha-eval-nopath-")
	if err != nil {
		return err
	}
	defer removeAll(empty)
	return withEnv("PATH", empty, fn)
}

func withEnv(key, value string, fn func() error) error {
	old, had := os.LookupEnv(key)
	if err := os.Setenv(key, value); err != nil {
		return err
	}
	defer func() {
		if had {
			_ = os.Setenv(key, old)
			return
		}
		_ = os.Unsetenv(key)
	}()
	return fn()
}

func withChdir(dir string, fn func() error) error {
	old, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	defer func() { _ = os.Chdir(old) }()
	return fn()
}

func writeSkillRegistry(dir string, hashed bool, overrideHash string) error {
	skillDir := filepath.Join(dir, "entries", "hello-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		return err
	}
	skillJSON := []byte("{\n  \"id\": \"hello-skill\",\n  \"name\": \"Hello Skill\",\n  \"instructions_file\": \"SKILL.md\"\n}\n")
	skillMD := []byte("Say hello.\n")
	if err := os.WriteFile(filepath.Join(skillDir, "skill.json"), skillJSON, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), skillMD, 0o644); err != nil {
		return err
	}

	skillJSONFile := map[string]string{"path": "skill.json"}
	skillMDFile := map[string]string{"path": "SKILL.md"}
	if hashed {
		skillJSONFile["sha256"] = sha256Hex(skillJSON)
		if overrideHash != "" {
			skillMDFile["sha256"] = overrideHash
		} else {
			skillMDFile["sha256"] = sha256Hex(skillMD)
		}
	}

	reg := map[string]any{
		"schema_version": 1,
		"name":           "eval-fixture",
		"entries": []map[string]any{{
			"id": "hello-skill", "kind": "skill", "name": "Hello Skill", "version": "1.2.3",
			"files": []map[string]string{skillJSONFile, skillMDFile},
		}},
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "registry.json"), data, 0o644)
}

func removeAll(path string) {
	_ = os.RemoveAll(path)
}

func sha256Hex(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func decodeJSONObject(data []byte) (map[string]any, error) {
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		return nil, err
	}
	return got, nil
}

func requireJSONKeys(got map[string]any, keys ...string) error {
	for _, key := range keys {
		if _, ok := got[key]; !ok {
			return fmt.Errorf("missing key %q", key)
		}
	}
	return nil
}

func processArgsContaining(needle string) ([]string, error) {
	if runtime.GOOS != "linux" {
		return leftoverProcessesPS(needle)
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return leftoverProcessesPS(needle)
	}
	var found []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid := entry.Name()
		if pid[0] < '0' || pid[0] > '9' {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/proc", pid, "cmdline"))
		if err != nil {
			continue
		}
		cmd := strings.ReplaceAll(string(data), "\x00", " ")
		if strings.Contains(cmd, needle) {
			found = append(found, strings.TrimSpace(cmd))
		}
	}
	return found, nil
}

func leftoverProcessesPS(needle string) ([]string, error) {
	out, err := exec.Command("ps", "-ax", "-o", "args=").Output()
	if err != nil {
		return nil, fmt.Errorf("ps: %w", err)
	}
	var found []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, needle) {
			found = append(found, strings.TrimSpace(line))
		}
	}
	return found, nil
}

func installUniqueSleep(dir, marker string) (string, error) {
	src, err := exec.LookPath("sleep")
	if err != nil {
		return "", fmt.Errorf("locate sleep: %w", err)
	}
	body, err := os.ReadFile(src)
	if err != nil {
		return "", fmt.Errorf("read sleep: %w", err)
	}
	dst := filepath.Join(dir, marker)
	if err := os.WriteFile(dst, body, 0o755); err != nil {
		return "", fmt.Errorf("write unique sleep: %w", err)
	}
	return dst, nil
}

// Ensure the stub satisfies the exported headless runner interface.
var _ agent.HeadlessRunner = (*stubHeadlessRunner)(nil)
