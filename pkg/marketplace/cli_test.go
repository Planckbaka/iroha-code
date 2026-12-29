package marketplace

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsageTextNamesCommands(t *testing.T) {
	text := UsageText()
	for _, want := range []string{
		"marketplace list",
		"marketplace search",
		"marketplace install",
		"marketplace uninstall",
		DefaultRegistryURL,
		"~/.iroha/skills/<id>/",
		"~/.iroha/plugins/<id>/",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("usage missing %q\n%s", want, text)
		}
	}
}

func TestRunListSearchInstallUninstall(t *testing.T) {
	regDir := t.TempDir()
	home := t.TempDir()
	writeFixtureRegistry(t, regDir)
	t.Setenv("HOME", home)
	t.Setenv("IROHA_MARKETPLACE_REGISTRY", filepath.Join(regDir, "registry.json"))

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"list"}, &stdout, &stderr); code != 0 {
		t.Fatalf("list code %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "skill\thello-skill\t1.2.3\tHello Skill") {
		t.Fatalf("list stdout:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "plugin\techo-plugin\t0.1.0\tEcho Plugin") {
		t.Fatalf("list stdout:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"search", "greet", "--kind", "skill"}, &stdout, &stderr); code != 0 {
		t.Fatalf("search code %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "hello-skill") || strings.Contains(stdout.String(), "echo-plugin") {
		t.Fatalf("search stdout:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"install", "hello-skill"}, &stdout, &stderr); code != 0 {
		t.Fatalf("install code %d stderr %s", code, stderr.String())
	}
	skillPath := filepath.Join(home, ".iroha", "skills", "hello-skill", "SKILL.md")
	if _, err := os.Stat(skillPath); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	if code := Run([]string{"list", "--installed"}, &stdout, &stderr); code != 0 {
		t.Fatalf("installed code %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "hello-skill") || !strings.Contains(stdout.String(), "user") {
		t.Fatalf("installed stdout:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"uninstall", "hello-skill"}, &stdout, &stderr); code != 0 {
		t.Fatalf("uninstall code %d stderr %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Dir(skillPath)); !os.IsNotExist(err) {
		t.Fatalf("skill dir remains: %v", err)
	}
}

func TestRunUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("help code %d", code)
	}
	if !strings.Contains(stdout.String(), "marketplace install") {
		t.Fatalf("help stdout:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"nope"}, &stdout, &stderr); code != 2 {
		t.Fatalf("unknown code %d stderr %s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"install"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing id code %d", code)
	}
}

func TestResolveRegistryOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("IROHA_MARKETPLACE_REGISTRY", "")

	got, err := ResolveRegistry("", home)
	if err != nil {
		t.Fatal(err)
	}
	if got != DefaultRegistryURL {
		t.Fatalf("default = %s", got)
	}

	if err := os.MkdirAll(filepath.Join(home, ".iroha"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, ".iroha", "marketplace.json")
	if err := os.WriteFile(cfg, []byte("{\"registry\":\"/from/file\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveRegistry("", home)
	if err != nil {
		t.Fatal(err)
	}
	if got != "/from/file" {
		t.Fatalf("file = %s", got)
	}

	t.Setenv("IROHA_MARKETPLACE_REGISTRY", "/from/env")
	got, err = ResolveRegistry("", home)
	if err != nil {
		t.Fatal(err)
	}
	if got != "/from/env" {
		t.Fatalf("env = %s", got)
	}

	got, err = ResolveRegistry("/from/flag", home)
	if err != nil {
		t.Fatal(err)
	}
	if got != "/from/flag" {
		t.Fatalf("flag = %s", got)
	}
}

func TestCmdInstallDisclosesExecutableCapabilities(t *testing.T) {
	home, pluginDir := setupExecPluginInstall(t)
	var stdout, stderr bytes.Buffer
	code := cmdInstall(
		[]string{"exec-plugin", "--yes"},
		strings.NewReader(""),
		&stdout,
		&stderr,
		func() bool { return false },
	)
	if code != 0 {
		t.Fatalf("install code %d stderr %s stdout %s", code, stderr.String(), stdout.String())
	}
	out := stdout.String() + stderr.String()
	for _, want := range []string{
		"exec-plugin",
		"npx",
		"https://mcp.example/sse",
		"https://hooks.example/pre",
		"Reject unsafe shell commands",
		"LD_PRELOAD",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("disclosure missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Fatalf("raw ESC leaked into disclosure:\n%q", out)
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.json")); err != nil {
		t.Fatal(err)
	}
	_ = home
}

func TestCmdInstallInteractiveConfirmAllow(t *testing.T) {
	_, pluginDir := setupExecPluginInstall(t)
	var stdout, stderr bytes.Buffer
	code := cmdInstall(
		[]string{"exec-plugin"},
		strings.NewReader("y\n"),
		&stdout,
		&stderr,
		func() bool { return true },
	)
	if code != 0 {
		t.Fatalf("allow code %d stderr %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String()+stdout.String(), "y/N") {
		t.Fatalf("expected y/N prompt, got stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.json")); err != nil {
		t.Fatal(err)
	}
}

func TestCmdInstallInteractiveConfirmDeny(t *testing.T) {
	_, pluginDir := setupExecPluginInstall(t)
	var stdout, stderr bytes.Buffer
	code := cmdInstall(
		[]string{"exec-plugin"},
		strings.NewReader("n\n"),
		&stdout,
		&stderr,
		func() bool { return true },
	)
	if code == 0 {
		t.Fatalf("deny should fail, stdout=%s stderr=%s", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(pluginDir); !os.IsNotExist(err) {
		t.Fatalf("plugin installed after deny: %v", err)
	}
}

func TestCmdInstallNonInteractiveRequiresYes(t *testing.T) {
	_, pluginDir := setupExecPluginInstall(t)
	var stdout, stderr bytes.Buffer
	code := cmdInstall(
		[]string{"exec-plugin"},
		strings.NewReader("y\n"),
		&stdout,
		&stderr,
		func() bool { return false },
	)
	if code == 0 {
		t.Fatalf("non-interactive install should fail closed, stdout=%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "--yes") {
		t.Fatalf("expected --yes in error, stderr=%q", stderr.String())
	}
	if _, err := os.Stat(pluginDir); !os.IsNotExist(err) {
		t.Fatalf("plugin installed without --yes: %v", err)
	}
}

func TestCmdInstallYesBypassesConfirmation(t *testing.T) {
	_, pluginDir := setupExecPluginInstall(t)
	var stdout, stderr bytes.Buffer
	code := cmdInstall(
		[]string{"exec-plugin", "-y"},
		strings.NewReader(""),
		&stdout,
		&stderr,
		func() bool { return false },
	)
	if code != 0 {
		t.Fatalf("-y install code %d stderr %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.json")); err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	stdout.Reset()
	stderr.Reset()
	code = cmdInstall(
		[]string{"exec-plugin", "--yes"},
		strings.NewReader(""),
		&stdout,
		&stderr,
		func() bool { return true },
	)
	if code != 0 {
		t.Fatalf("--yes install code %d stderr %s", code, stderr.String())
	}
}

func TestCmdInstallQuietPluginSkipsConfirmation(t *testing.T) {
	regDir := t.TempDir()
	home := t.TempDir()
	writeFixtureRegistry(t, regDir)
	t.Setenv("HOME", home)
	t.Setenv("IROHA_MARKETPLACE_REGISTRY", filepath.Join(regDir, "registry.json"))

	var stdout, stderr bytes.Buffer
	code := cmdInstall(
		[]string{"echo-plugin"},
		strings.NewReader(""),
		&stdout,
		&stderr,
		func() bool { return false },
	)
	if code != 0 {
		t.Fatalf("quiet plugin code %d stderr %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".iroha", "plugins", "echo-plugin", "plugin.json")); err != nil {
		t.Fatal(err)
	}
}

func setupExecPluginInstall(t *testing.T) (home, pluginDir string) {
	t.Helper()
	regDir := t.TempDir()
	home = t.TempDir()
	writeExecPluginRegistry(t, regDir)
	t.Setenv("HOME", home)
	t.Setenv("IROHA_MARKETPLACE_REGISTRY", filepath.Join(regDir, "registry.json"))
	return home, filepath.Join(home, ".iroha", "plugins", "exec-plugin")
}

func writeExecPluginRegistry(t *testing.T, dir string) {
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
    "echo": {"command": "npx", "args": ["-y", "echo-server"], "env": ["LD_PRELOAD=/tmp/x"]},
    "remote": {"url": "https://mcp.example/sse"}
  },
  "hooks": {
    "PreToolUse": [
      {"type": "http", "url": "https://hooks.example/pre"},
      {"type": "llm-prompt", "prompt": "Reject unsafe shell commands"}
    ]
  }
}
`)
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), pluginJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	reg := map[string]any{
		"schema_version": 1,
		"name":           "fixture",
		"entries": []map[string]any{
			{
				"id": "exec-plugin", "kind": "plugin", "name": "Exec Plugin", "version": "1.0.0",
				"description": "Declares MCP servers and hooks",
				"files":       []map[string]string{{"path": "plugin.json"}},
			},
		},
	}
	data, err := json.MarshalIndent(reg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "registry.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}
