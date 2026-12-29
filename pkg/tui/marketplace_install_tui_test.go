package tui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/term"
)

func TestMarketplaceSlashInstallExecutableRequiresYes(t *testing.T) {
	home, pluginDir := setupTUIExecPlugin(t)
	app := NewApp(nil, "marketplace-session", false, "")
	app.state = statePrompt

	done := make(chan bool, 1)
	go func() {
		done <- app.handleRawSlashCommand("/marketplace install exec-plugin")
	}()
	select {
	case exit := <-done:
		if exit {
			t.Fatal("install should not exit")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("/marketplace install blocked on stdin")
	}

	if _, err := os.Stat(pluginDir); !os.IsNotExist(err) {
		t.Fatalf("plugin installed without confirmation: %v", err)
	}

	rendered := strings.Join(app.history.Render(120, 10000), "\n")
	for _, want := range []string{
		"exec-plugin",
		"npx",
		"/marketplace install exec-plugin --yes",
		"iroha marketplace install exec-plugin",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("history missing %q:\n%s", want, rendered)
		}
	}
	_ = home
}

func TestMarketplaceSlashInstallDoesNotReadStdin(t *testing.T) {
	_, pluginDir := setupTUIExecPlugin(t)

	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldStdin := os.Stdin
	os.Stdin = pr
	t.Cleanup(func() {
		os.Stdin = oldStdin
		_ = pr.Close()
		_ = pw.Close()
	})

	app := NewApp(nil, "marketplace-session", false, "")
	app.state = statePrompt

	done := make(chan struct{})
	go func() {
		defer close(done)
		app.handleRawSlashCommand("/marketplace install exec-plugin")
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("/marketplace install read blocking stdin")
	}
	if _, err := os.Stat(pluginDir); !os.IsNotExist(err) {
		t.Fatalf("plugin installed without --yes: %v", err)
	}
}

func TestMarketplaceSlashInstallYesInstallsExecutablePlugin(t *testing.T) {
	_, pluginDir := setupTUIExecPlugin(t)
	app := NewApp(nil, "marketplace-session", false, "")
	app.state = statePrompt

	if app.handleRawSlashCommand("/marketplace install exec-plugin --yes") {
		t.Fatal("install --yes should not exit")
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.json")); err != nil {
		t.Fatalf("--yes install did not write plugin.json: %v", err)
	}
	rendered := strings.Join(app.history.Render(120, 10000), "\n")
	if !strings.Contains(rendered, "installed plugin exec-plugin") {
		t.Fatalf("history missing install success:\n%s", rendered)
	}
}

func TestMarketplaceSlashInstallQuietPluginWithoutYes(t *testing.T) {
	regDir := t.TempDir()
	home := t.TempDir()
	writeTUIQuietPluginRegistry(t, regDir)
	t.Setenv("HOME", home)
	t.Setenv("IROHA_MARKETPLACE_REGISTRY", filepath.Join(regDir, "registry.json"))

	app := NewApp(nil, "marketplace-session", false, "")
	app.state = statePrompt
	if app.handleRawSlashCommand("/marketplace install quiet-plugin") {
		t.Fatal("quiet plugin install should not exit")
	}
	if _, err := os.Stat(filepath.Join(home, ".iroha", "plugins", "quiet-plugin", "plugin.json")); err != nil {
		t.Fatalf("quiet plugin was not installed: %v", err)
	}
}

func TestMarketplaceSlashInstallExecutableUnderPTY(t *testing.T) {
	if os.Getenv("IROHA_MARKETPLACE_TUI_PTY") == "1" {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			t.Fatal("expected stdin to be a TTY in the pty child")
		}
		_, pluginDir := setupTUIExecPlugin(t)
		app := NewApp(nil, "marketplace-session", false, "")
		app.state = statePrompt

		done := make(chan struct{})
		go func() {
			defer close(done)
			app.handleRawSlashCommand("/marketplace install exec-plugin")
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("/marketplace install blocked on TTY stdin")
		}
		if _, err := os.Stat(pluginDir); !os.IsNotExist(err) {
			t.Fatalf("plugin installed without --yes on a TTY: %v", err)
		}
		rendered := strings.Join(app.history.Render(120, 10000), "\n")
		if !strings.Contains(rendered, "/marketplace install exec-plugin --yes") {
			t.Fatalf("pty child missing --yes guidance:\n%s", rendered)
		}
		return
	}

	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("script is required to allocate a pty")
	}
	cmd := exec.Command("script", "-qefc",
		fmt.Sprintf("%s -test.run=^TestMarketplaceSlashInstallExecutableUnderPTY$ -test.count=1 -test.timeout=20s", os.Args[0]),
		"/dev/null")
	cmd.Env = append(os.Environ(), "IROHA_MARKETPLACE_TUI_PTY=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pty install test failed: %v\n%s", err, out)
	}
}

func setupTUIExecPlugin(t *testing.T) (home, pluginDir string) {
	t.Helper()
	regDir := t.TempDir()
	home = t.TempDir()
	writeTUIExecPluginRegistry(t, regDir)
	t.Setenv("HOME", home)
	t.Setenv("IROHA_MARKETPLACE_REGISTRY", filepath.Join(regDir, "registry.json"))
	return home, filepath.Join(home, ".iroha", "plugins", "exec-plugin")
}

func writeTUIExecPluginRegistry(t *testing.T, dir string) {
	t.Helper()
	pluginDir := filepath.Join(dir, "entries", "exec-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pluginJSON := []byte(`{
  "id": "exec-plugin",
  "name": "Exec Plugin",
  "version": "1.0.0",
  "mcp_servers": {
    "echo": {"command": "npx", "args": ["-y", "echo-server"]}
  }
}
`)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), pluginJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	reg := []byte(`{
		"schema_version": 1,
		"entries": [{
			"id": "exec-plugin",
			"kind": "plugin",
			"name": "Exec Plugin",
			"version": "1.0.0",
			"description": "Declares an MCP command",
			"files": [{"path": "plugin.json"}]
		}]
	}`)
	if err := os.WriteFile(filepath.Join(dir, "registry.json"), reg, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeTUIQuietPluginRegistry(t *testing.T, dir string) {
	t.Helper()
	pluginDir := filepath.Join(dir, "entries", "quiet-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pluginJSON := []byte(`{
  "id": "quiet-plugin",
  "name": "Quiet Plugin",
  "version": "0.1.0"
}
`)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), pluginJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	reg := []byte(`{
		"schema_version": 1,
		"entries": [{
			"id": "quiet-plugin",
			"kind": "plugin",
			"name": "Quiet Plugin",
			"version": "0.1.0",
			"description": "No executable capabilities",
			"files": [{"path": "plugin.json"}]
		}]
	}`)
	if err := os.WriteFile(filepath.Join(dir, "registry.json"), reg, 0o644); err != nil {
		t.Fatal(err)
	}
}
