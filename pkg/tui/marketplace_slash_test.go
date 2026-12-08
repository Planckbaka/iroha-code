package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMarketplaceSlashInstallAndList(t *testing.T) {
	regDir := t.TempDir()
	home := t.TempDir()
	writeSlashRegistry(t, regDir)
	t.Setenv("HOME", home)
	t.Setenv("IROHA_MARKETPLACE_REGISTRY", filepath.Join(regDir, "registry.json"))

	app := NewApp(nil, "marketplace-session", false, "")
	app.state = statePrompt

	if app.handleRawSlashCommand("/marketplace install hello-skill") {
		t.Fatal("install should not exit")
	}
	if _, err := os.Stat(filepath.Join(home, ".iroha", "skills", "hello-skill", "SKILL.md")); err != nil {
		t.Fatalf("slash install did not write SKILL.md: %v", err)
	}

	if app.handleRawSlashCommand("/marketplace list --installed") {
		t.Fatal("list should not exit")
	}
	rendered := strings.Join(app.history.Render(120, 10000), "\n")
	if !strings.Contains(rendered, "hello-skill") {
		t.Fatalf("history missing installed id:\n%s", rendered)
	}

	if app.handleRawSlashCommand("/marketplace uninstall hello-skill") {
		t.Fatal("uninstall should not exit")
	}
	if _, err := os.Stat(filepath.Join(home, ".iroha", "skills", "hello-skill")); !os.IsNotExist(err) {
		t.Fatalf("slash uninstall left the skill dir: %v", err)
	}
}

func writeSlashRegistry(t *testing.T, dir string) {
	t.Helper()
	skillDir := filepath.Join(dir, "entries", "hello-skill")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillJSON := []byte("{\n  \"id\": \"hello-skill\",\n  \"name\": \"Hello Skill\",\n  \"instructions_file\": \"SKILL.md\",\n  \"type\": \"user_invoked\"\n}\n")
	skillMD := []byte("Say hello.\n")
	if err := os.WriteFile(filepath.Join(skillDir, "skill.json"), skillJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), skillMD, 0o644); err != nil {
		t.Fatal(err)
	}
	reg := []byte(`{
		"schema_version": 1,
		"entries": [{
			"id": "hello-skill",
			"kind": "skill",
			"name": "Hello Skill",
			"version": "1.2.3",
			"description": "Greets the workspace",
			"files": [{"path": "skill.json"}, {"path": "SKILL.md"}]
		}]
	}`)
	if err := os.WriteFile(filepath.Join(dir, "registry.json"), reg, 0o644); err != nil {
		t.Fatal(err)
	}
}
