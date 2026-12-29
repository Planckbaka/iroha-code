package tui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// TestDoctorRunDiagnostics — verifies RunDiagnostics output structure
// ---------------------------------------------------------------------------

func isolateDoctorHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	cfgPath := filepath.Join(home, ".iroha.json")
	cfg := []byte(`{"provider":"openai","model":"gpt-4o","base_url":"` + srv.URL + `"}`)
	if err := os.WriteFile(cfgPath, cfg, 0o600); err != nil {
		t.Fatalf("write isolated config: %v", err)
	}
}

func waitDoctorResult(t *testing.T, ch <-chan any) DoctorResultMsg {
	t.Helper()
	select {
	case ev := <-ch:
		msg, ok := ev.(DoctorResultMsg)
		if !ok {
			t.Fatalf("expected DoctorResultMsg, got %T", ev)
		}
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for diagnostics result")
	}
	return DoctorResultMsg{}
}

func TestDoctorRunDiagnostics(t *testing.T) {
	isolateDoctorHome(t)
	result := RunDiagnostics()

	if result == "" {
		t.Fatal("RunDiagnostics should return non-empty output")
	}

	wantSections := []string{
		"Diagnostic Report",
		"Build Version",
		"Core Configuration",
		"Config File Permissions",
		"OS Sandbox",
		"Network Connectivity",
		"Git Version Control",
		"Developer Toolchains",
		"Host System Metrics",
		"Diagnostics complete",
	}

	for _, section := range wantSections {
		if !strings.Contains(result, section) {
			t.Errorf("RunDiagnostics output missing section %q", section)
		}
	}
}

func TestDoctorVersionDisplay(t *testing.T) {
	tests := []struct {
		name    string
		version string
		commit  string
		date    string
		want    []string
		reject  []string
	}{
		{
			name:    "release build shows version commit and date",
			version: "v1.2.3",
			commit:  "abc1234def",
			date:    "2026-12-01T15:04:05Z",
			want:    []string{"v1.2.3", "abc1234def", "2026-12-01T15:04:05Z"},
		},
		{
			name:    "dev build still labels empty commit and date",
			version: "dev",
			commit:  "",
			date:    "",
			want:    []string{"dev", "Version", "Commit", "Date"},
		},
		{
			name:    "blank version falls back to dev",
			version: "  ",
			commit:  "c0ffee",
			date:    "2026-01-02",
			want:    []string{"dev", "c0ffee", "2026-01-02"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatBuildVersion(tt.version, tt.commit, tt.date)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("formatBuildVersion(%q, %q, %q) = %q, missing %q",
						tt.version, tt.commit, tt.date, got, want)
				}
			}
			for _, reject := range tt.reject {
				if strings.Contains(got, reject) {
					t.Errorf("formatBuildVersion(%q, %q, %q) = %q, unexpectedly contains %q",
						tt.version, tt.commit, tt.date, got, reject)
				}
			}
		})
	}
}

func TestDoctorSandboxReadiness(t *testing.T) {
	found := func(file string) (string, error) {
		return "/mock/bin/" + file, nil
	}
	missing := func(file string) (string, error) {
		return "", exec.ErrNotFound
	}

	tests := []struct {
		name          string
		goos          string
		lookPath      func(string) (string, error)
		wantHelper    string
		wantAvailable bool
		wantContains  []string
	}{
		{
			name:          "linux bwrap present",
			goos:          "linux",
			lookPath:      found,
			wantHelper:    "bwrap",
			wantAvailable: true,
			wantContains:  []string{"bwrap found on path"},
		},
		{
			name:          "linux bwrap missing falls back",
			goos:          "linux",
			lookPath:      missing,
			wantHelper:    "bwrap",
			wantAvailable: false,
			wantContains:  []string{"fall back", "bwrap"},
		},
		{
			name:          "darwin sandbox-exec present",
			goos:          "darwin",
			lookPath:      found,
			wantHelper:    "sandbox-exec",
			wantAvailable: true,
			wantContains:  []string{"sandbox-exec found on path"},
		},
		{
			name:          "darwin sandbox-exec missing falls back",
			goos:          "darwin",
			lookPath:      missing,
			wantHelper:    "sandbox-exec",
			wantAvailable: false,
			wantContains:  []string{"fall back", "sandbox-exec"},
		},
		{
			name:          "unsupported os falls back",
			goos:          "windows",
			lookPath:      found,
			wantHelper:    "",
			wantAvailable: false,
			wantContains:  []string{"fall back"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inspectSandbox(tt.goos, tt.lookPath)
			if got.Helper != tt.wantHelper {
				t.Errorf("helper = %q, want %q", got.Helper, tt.wantHelper)
			}
			if got.Available != tt.wantAvailable {
				t.Errorf("available = %v, want %v", got.Available, tt.wantAvailable)
			}
			msg := strings.ToLower(got.Message)
			for _, want := range tt.wantContains {
				if !strings.Contains(msg, strings.ToLower(want)) {
					t.Errorf("message %q missing %q", got.Message, want)
				}
			}
		})
	}
}

func TestDoctorConfigPermissions(t *testing.T) {
	dir := t.TempDir()

	writeMode := func(t *testing.T, name string, mode os.FileMode) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(`{"provider":"openai"}`), mode); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatalf("chmod %s: %v", path, err)
		}
		return path
	}

	tests := []struct {
		name        string
		path        string
		wantPresent bool
		wantTooOpen bool
		wantContain string
	}{
		{
			name:        "mode 0600 is acceptable",
			path:        writeMode(t, "secure.json", 0600),
			wantPresent: true,
			wantTooOpen: false,
			wantContain: "0600",
		},
		{
			name:        "mode 0644 warns as too open",
			path:        writeMode(t, "open.json", 0644),
			wantPresent: true,
			wantTooOpen: true,
			wantContain: "0644",
		},
		{
			name:        "missing config is not a permission warning",
			path:        filepath.Join(dir, "missing.json"),
			wantPresent: false,
			wantTooOpen: false,
			wantContain: "not present",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := inspectConfigPermissions(tt.path, os.Stat)
			if got.Present != tt.wantPresent {
				t.Errorf("present = %v, want %v", got.Present, tt.wantPresent)
			}
			if got.TooOpen != tt.wantTooOpen {
				t.Errorf("tooOpen = %v, want %v", got.TooOpen, tt.wantTooOpen)
			}
			if !strings.Contains(strings.ToLower(got.Message), strings.ToLower(tt.wantContain)) {
				t.Errorf("message %q missing %q", got.Message, tt.wantContain)
			}
			if tt.wantTooOpen && !strings.Contains(strings.ToLower(got.Message), "chmod") {
				t.Errorf("loose permissions should recommend chmod, got %q", got.Message)
			}
			if tt.wantTooOpen && !strings.Contains(got.Message, strconv.Quote(tt.path)) {
				t.Errorf("chmod suggestion should quote the config path, got %q", got.Message)
			}
		})
	}

	t.Run("directory is not treated as a regular config file", func(t *testing.T) {
		dirPath := filepath.Join(dir, "config-dir")
		if err := os.Mkdir(dirPath, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		got := inspectConfigPermissions(dirPath, os.Stat)
		if got.TooOpen {
			t.Errorf("directory should not be reported as too-open config permissions: %+v", got)
		}
		if strings.Contains(strings.ToLower(got.Message), "chmod") {
			t.Errorf("directory check must not suggest chmod 600, got %q", got.Message)
		}
		if !strings.Contains(strings.ToLower(got.Message), "regular file") {
			t.Errorf("directory check should say the path is not a regular file, got %q", got.Message)
		}
	})
}

func TestDoctorProviderEnvKey(t *testing.T) {
	tests := []struct {
		provider string
		want     string
	}{
		{provider: "openai", want: "OPENAI_API_KEY"},
		{provider: "OpenAI", want: "OPENAI_API_KEY"},
		{provider: "claude", want: "ANTHROPIC_API_KEY"},
		{provider: "glm", want: "ZHIPU_API_KEY"},
		{provider: "gemini", want: "GEMINI_API_KEY"},
		{provider: "Gemini", want: "GEMINI_API_KEY"},
		{provider: "unknown-provider", want: ""},
		{provider: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.provider+"_"+tt.want, func(t *testing.T) {
			got := providerEnvKey(tt.provider)
			if got != tt.want {
				t.Errorf("providerEnvKey(%q) = %q, want %q", tt.provider, got, tt.want)
			}
			if tt.provider != "glm" && tt.provider != "GLM" && got == "ZHIPU_API_KEY" {
				t.Errorf("providerEnvKey(%q) fell back to GLM env key %q", tt.provider, got)
			}
		})
	}
}

func TestDoctorSlashCommandDispatch(t *testing.T) {
	isolateDoctorHome(t)

	app := NewApp(nil, "doctor-session", false, "")
	app.state = statePrompt
	events := make(chan any, 4)
	app.eventChan = events
	app.doctorRun = func() string {
		return "Diagnostic Report\nOS Sandbox"
	}

	if app.handleRawSlashCommand("/doctor") {
		t.Fatal("/doctor should not request exit")
	}
	if app.history.Len() < 2 {
		t.Fatalf("expected user and system history entries after /doctor, got %d", app.history.Len())
	}

	rendered := strings.Join(app.history.Render(120, 10000), "\n")
	if strings.Contains(rendered, "Unknown command") {
		t.Fatalf("/doctor was not dispatched; history:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Running diagnostics...") {
		t.Fatalf("/doctor should acknowledge immediately, got:\n%s", rendered)
	}
	if strings.Contains(rendered, "Diagnostic Report") {
		t.Fatalf("/doctor should not block the event loop with the full report, got:\n%s", rendered)
	}

	msg := waitDoctorResult(t, events)
	app.HandleEvent(msg)

	rendered = strings.Join(app.history.Render(120, 10000), "\n")
	if !strings.Contains(rendered, "Diagnostic Report") {
		t.Fatalf("/doctor should render the diagnostic report after the result event, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "OS Sandbox") {
		t.Fatalf("/doctor report missing sandbox section, got:\n%s", rendered)
	}
}

func TestDoctorSlashCommandDuplicateGuard(t *testing.T) {
	isolateDoctorHome(t)

	app := NewApp(nil, "doctor-session", false, "")
	app.state = statePrompt
	events := make(chan any, 4)
	app.eventChan = events

	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	app.doctorRun = func() string {
		close(started)
		<-release
		return "Diagnostic Report\nOS Sandbox"
	}

	if app.handleRawSlashCommand("/doctor") {
		t.Fatal("first /doctor should not request exit")
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("diagnostics did not start")
	}

	if app.handleRawSlashCommand("/doctor") {
		t.Fatal("second /doctor should not request exit")
	}
	rendered := strings.Join(app.history.Render(120, 10000), "\n")
	if !strings.Contains(rendered, "Diagnostics already running...") {
		t.Fatalf("overlapping /doctor should be rejected, got:\n%s", rendered)
	}

	close(release)
	msg := waitDoctorResult(t, events)
	app.HandleEvent(msg)

	rendered = strings.Join(app.history.Render(120, 10000), "\n")
	if !strings.Contains(rendered, "Diagnostic Report") {
		t.Fatalf("first diagnostics run should still deliver its report, got:\n%s", rendered)
	}
}

func TestDoctorSlashCommandStaleResultDiscarded(t *testing.T) {
	isolateDoctorHome(t)

	app := NewApp(nil, "doctor-session", false, "")
	app.state = statePrompt
	events := make(chan any, 4)
	app.eventChan = events

	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	app.doctorRun = func() string {
		close(started)
		<-release
		return "STALE Diagnostic Report"
	}

	if app.handleRawSlashCommand("/doctor") {
		t.Fatal("/doctor should not request exit")
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("diagnostics did not start")
	}

	app.handleNewSession()
	close(release)
	msg := waitDoctorResult(t, events)
	app.HandleEvent(msg)

	rendered := strings.Join(app.history.Render(120, 10000), "\n")
	if strings.Contains(rendered, "STALE Diagnostic Report") {
		t.Fatalf("stale diagnostics from the previous session should be discarded, got:\n%s", rendered)
	}

	app.doctorRun = func() string { return "fresh Diagnostic Report" }
	if app.handleRawSlashCommand("/doctor") {
		t.Fatal("follow-up /doctor should not request exit")
	}
	fresh := waitDoctorResult(t, events)
	app.HandleEvent(fresh)
	rendered = strings.Join(app.history.Render(120, 10000), "\n")
	if !strings.Contains(rendered, "fresh Diagnostic Report") {
		t.Fatalf("diagnostics should run again after a session switch, got:\n%s", rendered)
	}
}

func TestDoctorSlashCommandSurvivesTurnCancel(t *testing.T) {
	isolateDoctorHome(t)

	app := NewApp(nil, "doctor-session", false, "")
	app.state = statePrompt
	events := make(chan any)
	app.eventChan = events

	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	app.doctorRun = func() string {
		close(started)
		<-release
		return "Diagnostic Report after cancel"
	}

	if app.handleRawSlashCommand("/doctor") {
		t.Fatal("/doctor should not request exit")
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("diagnostics did not start")
	}

	app.cancel()
	app.resetExecutionContext()
	close(release)

	// Leave the unbuffered result channel unread so a goroutine that still
	// watches the cancelled turn context takes ctx.Done() and drops the report.
	time.Sleep(50 * time.Millisecond)

	msg := waitDoctorResult(t, events)
	app.HandleEvent(msg)
	if app.doctorRunning {
		t.Fatal("doctorRunning should clear after the cancelled turn still delivers its result")
	}

	rendered := strings.Join(app.history.Render(120, 10000), "\n")
	if !strings.Contains(rendered, "Diagnostic Report after cancel") {
		t.Fatalf("cancelling a turn should not drop an in-flight /doctor report, got:\n%s", rendered)
	}

	app.doctorRun = func() string { return "second Diagnostic Report" }
	if app.handleRawSlashCommand("/doctor") {
		t.Fatal("follow-up /doctor should not request exit")
	}
	rendered = strings.Join(app.history.Render(120, 10000), "\n")
	if strings.Contains(rendered, "Diagnostics already running...") {
		t.Fatalf("subsequent /doctor should succeed after turn cancel, got:\n%s", rendered)
	}
	second := waitDoctorResult(t, events)
	app.HandleEvent(second)
	rendered = strings.Join(app.history.Render(120, 10000), "\n")
	if !strings.Contains(rendered, "second Diagnostic Report") {
		t.Fatalf("subsequent /doctor should deliver a new report, got:\n%s", rendered)
	}
}

func TestDoctorSecretRedaction(t *testing.T) {
	const (
		fileSecret = "uniq-doctor-file-secret-MIDDLETOKEN-9f3a"
		envSecret  = "uniq-doctor-env-secret-ENVTOKEN-7c1b"
	)

	tests := []struct {
		name       string
		label      string
		value      string
		wantStatus string
	}{
		{
			name:       "configured secret reports status only",
			label:      "API Key",
			value:      fileSecret,
			wantStatus: "configured",
		},
		{
			name:       "missing secret reports missing",
			label:      "API Key",
			value:      "",
			wantStatus: "missing",
		},
		{
			name:       "whitespace-only secret is missing",
			label:      "OPENAI_API_KEY",
			value:      "   ",
			wantStatus: "missing",
		},
		{
			name:       "configured env var reports status only",
			label:      "OPENAI_API_KEY",
			value:      envSecret,
			wantStatus: "configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatSecretStatus(tt.label, tt.value)
			if strings.Contains(got, fileSecret) || strings.Contains(got, envSecret) {
				t.Fatalf("formatSecretStatus leaked a secret value: %q", got)
			}
			if trimmed := strings.TrimSpace(tt.value); trimmed != "" && strings.Contains(got, trimmed) {
				t.Fatalf("formatSecretStatus leaked the provided value: %q", got)
			}
			if !strings.Contains(strings.ToLower(got), tt.wantStatus) {
				t.Errorf("formatSecretStatus(%q, ...) = %q, want status %q", tt.label, got, tt.wantStatus)
			}
			if !strings.Contains(got, tt.label) {
				t.Errorf("formatSecretStatus(%q, ...) = %q, missing label", tt.label, got)
			}
		})
	}

	t.Run("diagnostics report never prints secret values", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("OPENAI_API_KEY", envSecret)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(srv.Close)

		cfgPath := filepath.Join(home, ".iroha.json")
		cfg := []byte(`{"provider":"openai","model":"gpt-4o","api_key":"` + fileSecret + `","base_url":"` + srv.URL + `"}`)
		if err := os.WriteFile(cfgPath, cfg, 0600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		out := RunDiagnostics()
		for _, secret := range []string{fileSecret, envSecret, "MIDDLETOKEN", "ENVTOKEN"} {
			if strings.Contains(out, secret) {
				t.Errorf("RunDiagnostics leaked secret fragment %q", secret)
			}
		}
		if strings.Contains(strings.ToLower(out), "preview:") {
			t.Errorf("RunDiagnostics still prints an API key preview")
		}
		if !strings.Contains(strings.ToLower(out), "configured") {
			t.Errorf("RunDiagnostics should report that a secret is configured")
		}
	})
}
