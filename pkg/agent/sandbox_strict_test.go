package agent

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestSandbox_StrictDefaultsOff(t *testing.T) {
	if SandboxStrict() {
		t.Fatal("expected GlobalSandboxStrict to default to false")
	}
}

func TestSandbox_ErrSandboxUnavailableSentinel(t *testing.T) {
	if ErrSandboxUnavailable == nil {
		t.Fatal("expected ErrSandboxUnavailable sentinel to be defined")
	}
	wrapped := errors.Join(ErrSandboxUnavailable, errors.New("detail"))
	if !errors.Is(wrapped, ErrSandboxUnavailable) {
		t.Fatal("expected errors.Is to match ErrSandboxUnavailable")
	}
}

func TestSandbox_StrictFailClosedWhenHelperMissing(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("OS sandbox helpers are only defined for linux and darwin")
	}

	restore := saveSandboxGlobals(t)
	defer restore()

	hideSandboxHelpers(t)
	SetSandboxEnabled(true)
	SetSandboxStrict(true)

	cmd := exec.Command("echo", "hello")
	wrapped, err := WrapSandboxCommand(context.Background(), cmd, t.TempDir())
	if err == nil {
		t.Fatal("expected strict mode to fail closed when the OS sandbox helper is missing")
	}
	if !errors.Is(err, ErrSandboxUnavailable) {
		t.Fatalf("expected ErrSandboxUnavailable, got %v", err)
	}
	if wrapped != nil {
		t.Fatalf("expected no command to be returned in strict fail-closed mode, got %#v", wrapped)
	}

	helper := expectedSandboxHelper()
	if !strings.Contains(err.Error(), helper) {
		t.Fatalf("expected error to mention missing helper %q, got %v", helper, err)
	}
}

func TestSandbox_NonStrictFallbackReturnsOriginal(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("OS sandbox helpers are only defined for linux and darwin")
	}

	restore := saveSandboxGlobals(t)
	defer restore()

	hideSandboxHelpers(t)
	SetSandboxEnabled(true)
	SetSandboxStrict(false)
	resetSandboxFallbackWarning()

	cmd := exec.Command("echo", "hello")
	wrapped, err := WrapSandboxCommand(context.Background(), cmd, t.TempDir())
	if err != nil {
		t.Fatalf("expected non-strict fallback to succeed, got %v", err)
	}
	if wrapped != cmd {
		t.Fatal("expected original command to be returned when helper is missing in non-strict mode")
	}
}

func TestSandbox_NonStrictFallbackWarning(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("OS sandbox helpers are only defined for linux and darwin")
	}

	restore := saveSandboxGlobals(t)
	defer restore()

	hideSandboxHelpers(t)
	SetSandboxEnabled(true)
	SetSandboxStrict(false)
	resetSandboxFallbackWarning()

	logs := captureSandboxLogs(t)

	cmd := exec.Command("echo", "hello")
	if _, err := WrapSandboxCommand(context.Background(), cmd, t.TempDir()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// A second wrap should not be required for visibility, and once-logging must
	// still leave a structured warning from the first fallback.
	if _, err := WrapSandboxCommand(context.Background(), exec.Command("echo", "again"), t.TempDir()); err != nil {
		t.Fatalf("unexpected error on second wrap: %v", err)
	}

	events := logs.events(t)
	var found *AuditEvent
	warnCount := 0
	for i := range events {
		ev := events[i]
		if ev.Event == "sandbox_unavailable" {
			warnCount++
			found = &events[i]
		}
	}
	if found == nil {
		t.Fatalf("expected structured sandbox_unavailable warning, got events: %+v", events)
	}
	if found.Level != string(LevelWarn) {
		t.Fatalf("expected WARN level, got %q", found.Level)
	}
	if found.Category != string(CatSecurity) {
		t.Fatalf("expected security category, got %q", found.Category)
	}
	if !strings.Contains(found.Message, "unsandboxed") {
		t.Fatalf("expected warning message to mention unsandboxed fallback, got %q", found.Message)
	}
	helper := expectedSandboxHelper()
	if !strings.Contains(found.Message, helper) {
		t.Fatalf("expected warning message to mention %q, got %q", helper, found.Message)
	}
	if found.Metadata == nil {
		t.Fatal("expected structured warning metadata")
	}
	if got, _ := found.Metadata["os"].(string); got != runtime.GOOS {
		t.Fatalf("expected metadata os=%q, got %#v", runtime.GOOS, found.Metadata["os"])
	}
	if got, _ := found.Metadata["helper"].(string); got != helper {
		t.Fatalf("expected metadata helper=%q, got %#v", helper, found.Metadata["helper"])
	}
	if warnCount != 1 {
		t.Fatalf("expected fallback warning to be emitted once, got %d", warnCount)
	}
}

func TestSandbox_DisabledIgnoresStrict(t *testing.T) {
	restore := saveSandboxGlobals(t)
	defer restore()

	hideSandboxHelpers(t)
	SetSandboxEnabled(false)
	SetSandboxStrict(true)

	cmd := exec.Command("echo", "hello")
	wrapped, err := WrapSandboxCommand(context.Background(), cmd, t.TempDir())
	if err != nil {
		t.Fatalf("expected disabled sandbox to skip wrapping even in strict mode, got %v", err)
	}
	if wrapped != cmd {
		t.Fatal("expected original command when sandbox is disabled")
	}
}

func TestSandbox_CommandArgConstruction(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("OS sandbox helpers are only defined for linux and darwin")
	}

	restore := saveSandboxGlobals(t)
	defer restore()

	helperPath := installFakeSandboxHelper(t)
	SetSandboxEnabled(true)
	SetSandboxStrict(true)

	workdir := t.TempDir()
	absWorkdir, err := filepath.Abs(workdir)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("echo", "hello")
	cmd.Dir = workdir
	cmd.Env = []string{"IROHA_SANDBOX_TEST=1"}

	wrapped, err := WrapSandboxCommand(context.Background(), cmd, workdir)
	if err != nil {
		t.Fatalf("expected wrapping to succeed when helper is present, got %v", err)
	}
	if wrapped == cmd {
		t.Fatal("expected a new wrapped command when helper is present")
	}
	if wrapped.Path != helperPath {
		t.Fatalf("expected wrapped path %q, got %q", helperPath, wrapped.Path)
	}
	if wrapped.Dir != workdir {
		t.Fatalf("expected wrapped Dir %q, got %q", workdir, wrapped.Dir)
	}
	if len(wrapped.Env) != 1 || wrapped.Env[0] != "IROHA_SANDBOX_TEST=1" {
		t.Fatalf("expected wrapped Env to be preserved, got %#v", wrapped.Env)
	}

	joined := strings.Join(wrapped.Args, " ")
	switch runtime.GOOS {
	case "linux":
		for _, want := range []string{"--ro-bind", "--dev", "--proc", "--tmpfs", "--bind", absWorkdir, "echo", "hello"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("expected linux sandbox args to contain %q, got %#v", want, wrapped.Args)
			}
		}
	case "darwin":
		if len(wrapped.Args) < 4 {
			t.Fatalf("expected sandbox-exec args, got %#v", wrapped.Args)
		}
		if wrapped.Args[1] != "-p" {
			t.Fatalf("expected sandbox-exec -p profile, got %#v", wrapped.Args)
		}
		if !strings.Contains(wrapped.Args[2], absWorkdir) {
			t.Fatalf("expected mac profile to include workdir %q, got %q", absWorkdir, wrapped.Args[2])
		}
		if wrapped.Args[len(wrapped.Args)-2] != "echo" || wrapped.Args[len(wrapped.Args)-1] != "hello" {
			t.Fatalf("expected original command args to be preserved, got %#v", wrapped.Args)
		}
	}
}

func TestSandbox_ConcurrentWrapRaceSafe(t *testing.T) {
	restore := saveSandboxGlobals(t)
	defer restore()

	SetSandboxEnabled(true)
	SetSandboxStrict(false)

	workdir := t.TempDir()
	const goroutines = 32
	var wg sync.WaitGroup
	errCh := make(chan error, goroutines)

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			cmd := exec.Command("echo", "concurrent")
			wrapped, err := WrapSandboxCommand(context.Background(), cmd, workdir)
			if err != nil {
				errCh <- err
				return
			}
			if wrapped == nil {
				errCh <- errors.New("wrapped command was nil")
			}
		}()
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("concurrent wrap failed: %v", err)
	}
}

func TestSandbox_ConcurrentStrictToggleRaceSafe(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("OS sandbox helpers are only defined for linux and darwin")
	}

	restore := saveSandboxGlobals(t)
	defer restore()

	hideSandboxHelpers(t)
	SetSandboxEnabled(true)
	SetSandboxStrict(false)
	resetSandboxFallbackWarning()

	workdir := t.TempDir()
	const goroutines = 32
	var wg sync.WaitGroup
	errCh := make(chan error, goroutines)

	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		i := i
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				SetSandboxStrict(i%4 == 0)
				_ = SandboxStrict()
				_ = SandboxEnabled()
				return
			}
			cmd := exec.Command("echo", "toggle")
			wrapped, err := WrapSandboxCommand(context.Background(), cmd, workdir)
			if err != nil && !errors.Is(err, ErrSandboxUnavailable) {
				errCh <- err
				return
			}
			if err == nil && wrapped == nil {
				errCh <- errors.New("non-error wrap returned nil command")
			}
		}()
	}
	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("concurrent strict toggle failed: %v", err)
	}
}

func saveSandboxGlobals(t *testing.T) func() {
	t.Helper()
	origEnabled := SandboxEnabled()
	origStrict := SandboxStrict()
	return func() {
		SetSandboxEnabled(origEnabled)
		SetSandboxStrict(origStrict)
		resetSandboxFallbackWarning()
	}
}

func hideSandboxHelpers(t *testing.T) {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
}

func installFakeSandboxHelper(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	name := expectedSandboxHelper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	return path
}

func expectedSandboxHelper() string {
	if runtime.GOOS == "darwin" {
		return "sandbox-exec"
	}
	return "bwrap"
}

type sandboxLogCapture struct {
	dir       string
	sessionID string
}

func captureSandboxLogs(t *testing.T) *sandboxLogCapture {
	t.Helper()
	dir := t.TempDir()
	orig := GlobalLogger
	sessionID := "sandbox-fallback-test"
	GlobalLogger = &LoggerManager{logsDir: dir}
	GlobalLogger.SetSessionID(sessionID)
	t.Cleanup(func() {
		GlobalLogger.SetSessionID("")
		GlobalLogger = orig
	})
	return &sandboxLogCapture{dir: dir, sessionID: sessionID}
}

func (c *sandboxLogCapture) events(t *testing.T) []AuditEvent {
	t.Helper()
	GlobalLogger.SetSessionID("")
	path := filepath.Join(c.dir, "session_"+c.sessionID+"_audit.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read sandbox warning log: %v", err)
	}
	var events []AuditEvent
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var ev AuditEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("failed to parse log line %q: %v", line, err)
		}
		events = append(events, ev)
	}
	return events
}
