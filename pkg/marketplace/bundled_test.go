package marketplace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBundledRegistryInstalls(t *testing.T) {
	reg := repoRegistryPath(t)
	home := t.TempDir()
	project := t.TempDir()
	layout := Layout{Home: home, Project: project}
	src := Source{Location: reg}

	regDoc, err := Open(t.Context(), src)
	if err != nil {
		t.Fatalf("open bundled registry: %v", err)
	}
	if len(regDoc.Search("", "")) != 2 {
		t.Fatalf("bundled entries = %+v", regDoc.Entries)
	}

	if _, err := Install(t.Context(), InstallRequest{
		ID: "example-skill", Scope: ScopeUser, Registry: src, Layout: layout,
	}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(home, ".iroha", "skills", "example-skill", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 {
		t.Fatal("installed SKILL.md is empty")
	}
	if _, err := Install(t.Context(), InstallRequest{
		ID: "example-plugin", Scope: ScopeProject, Registry: src, Layout: layout,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(project, ".iroha", "plugins", "example-plugin", "plugin.json")); err != nil {
		t.Fatal(err)
	}
}

func repoRegistryPath(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		candidate := filepath.Join(dir, "marketplace", "registry.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("marketplace/registry.json not found")
		}
		dir = parent
	}
}
