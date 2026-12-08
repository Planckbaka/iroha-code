package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Planckbaka/iroha-code/pkg/marketplace"
)

// Installing the bundled index must land on the directories DiscoverPlugins
// and SystemPromptBuilder.readSkills already scan.
func TestBundledMarketplaceEntriesLoad(t *testing.T) {
	reg := findRepoRegistry(t)
	project := t.TempDir()
	layout := marketplace.Layout{Home: t.TempDir(), Project: project}
	src := marketplace.Source{Location: reg}
	ctx := context.Background()

	if _, err := marketplace.Install(ctx, marketplace.InstallRequest{
		ID: "example-skill", Scope: marketplace.ScopeProject, Registry: src, Layout: layout,
	}); err != nil {
		t.Fatalf("install skill: %v", err)
	}
	if _, err := marketplace.Install(ctx, marketplace.InstallRequest{
		ID: "example-plugin", Scope: marketplace.ScopeProject, Registry: src, Layout: layout,
	}); err != nil {
		t.Fatalf("install plugin: %v", err)
	}

	plugins, err := DiscoverPlugins(filepath.Join(project, ".iroha", "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	if len(plugins) != 1 || plugins[0].ID != "example-plugin" || plugins[0].Version != "0.1.0" {
		t.Fatalf("discovered plugins = %+v", plugins)
	}

	prompt := (&SystemPromptBuilder{workdir: project}).readSkills()
	if !strings.Contains(prompt, "Skill Folder: example-skill") || !strings.Contains(prompt, "bundled with the iroha marketplace index") {
		t.Fatalf("skill prompt = %q", prompt)
	}
}

func findRepoRegistry(t *testing.T) string {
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
