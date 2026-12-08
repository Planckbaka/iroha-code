package marketplace

import (
	"bytes"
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
