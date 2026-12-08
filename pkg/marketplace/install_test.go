package marketplace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAndUninstallLocalRegistry(t *testing.T) {
	regDir := t.TempDir()
	home := t.TempDir()
	project := t.TempDir()
	writeFixtureRegistry(t, regDir)

	ctx := context.Background()
	layout := Layout{Home: home, Project: project}
	src := Source{Location: filepath.Join(regDir, "registry.json")}

	skill, err := Install(ctx, InstallRequest{ID: "hello-skill", Scope: ScopeUser, Registry: src, Layout: layout})
	if err != nil {
		t.Fatalf("install skill: %v", err)
	}
	skillDir := filepath.Join(home, ".iroha", "skills", "hello-skill")
	if skill.Path != skillDir {
		t.Fatalf("skill path = %s", skill.Path)
	}
	body, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "Say hello.\n" {
		t.Fatalf("SKILL.md = %q", body)
	}
	manifest, err := os.ReadFile(filepath.Join(skillDir, "skill.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(manifest), `"id": "hello-skill"`) {
		t.Fatalf("skill.json = %s", manifest)
	}

	plug, err := Install(ctx, InstallRequest{ID: "echo-plugin", Scope: ScopeProject, Registry: src, Layout: layout})
	if err != nil {
		t.Fatalf("install plugin: %v", err)
	}
	pluginDir := filepath.Join(project, ".iroha", "plugins", "echo-plugin")
	if plug.Path != pluginDir {
		t.Fatalf("plugin path = %s", plug.Path)
	}
	if _, err := os.Stat(filepath.Join(pluginDir, "plugin.json")); err != nil {
		t.Fatal(err)
	}

	installed, err := ListInstalled(layout, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 2 {
		t.Fatalf("installed = %+v", installed)
	}

	// Reinstall replaces file contents and keeps a single lock row.
	updated := []byte("Say hello again.\n")
	if err := os.WriteFile(filepath.Join(regDir, "entries", "hello-skill", "SKILL.md"), updated, 0o644); err != nil {
		t.Fatal(err)
	}
	regRaw, err := os.ReadFile(filepath.Join(regDir, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	oldSum := sha256.Sum256([]byte("Say hello.\n"))
	newSum := sha256.Sum256(updated)
	regRaw = []byte(strings.Replace(string(regRaw), hex.EncodeToString(oldSum[:]), hex.EncodeToString(newSum[:]), 1))
	if err := os.WriteFile(filepath.Join(regDir, "registry.json"), regRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(ctx, InstallRequest{ID: "hello-skill", Scope: ScopeUser, Registry: src, Layout: layout}); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	body, err = os.ReadFile(filepath.Join(skillDir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "Say hello again.\n" {
		t.Fatalf("reinstalled SKILL.md = %q", body)
	}
	userOnly, err := ListInstalled(layout, ScopeUser)
	if err != nil {
		t.Fatal(err)
	}
	if len(userOnly) != 1 || userOnly[0].ID != "hello-skill" {
		t.Fatalf("user installed = %+v", userOnly)
	}

	if err := Uninstall(ctx, "hello-skill", ScopeUser, layout); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := os.Stat(skillDir); !os.IsNotExist(err) {
		t.Fatalf("skill dir still present: %v", err)
	}
	if err := Uninstall(ctx, "hello-skill", ScopeUser, layout); err == nil {
		t.Fatal("expected uninstall of missing id to fail")
	}
}

func TestInstallRefusesUnmanagedDirectory(t *testing.T) {
	regDir := t.TempDir()
	home := t.TempDir()
	writeFixtureRegistry(t, regDir)
	dest := filepath.Join(home, ".iroha", "skills", "hello-skill")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "SKILL.md"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: filepath.Join(regDir, "registry.json")},
		Layout:   Layout{Home: home, Project: t.TempDir()},
	})
	if err == nil {
		t.Fatal("expected install to refuse an existing directory")
	}
	body, err := os.ReadFile(filepath.Join(dest, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "mine\n" {
		t.Fatalf("existing skill was overwritten: %q", body)
	}
}

func TestInstallRejectsBadPayload(t *testing.T) {
	home := t.TempDir()
	layout := Layout{Home: home, Project: t.TempDir()}

	t.Run("sha mismatch", func(t *testing.T) {
		regDir := t.TempDir()
		writeFixtureRegistry(t, regDir)
		raw, err := os.ReadFile(filepath.Join(regDir, "registry.json"))
		if err != nil {
			t.Fatal(err)
		}
		good := sha256.Sum256([]byte("Say hello.\n"))
		raw = []byte(strings.Replace(string(raw), hex.EncodeToString(good[:]), strings.Repeat("ab", 32), 1))
		if err := os.WriteFile(filepath.Join(regDir, "registry.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = Install(context.Background(), InstallRequest{
			ID: "hello-skill", Scope: ScopeUser,
			Registry: Source{Location: filepath.Join(regDir, "registry.json")},
			Layout:   layout,
		})
		if err == nil || !strings.Contains(err.Error(), "sha256") {
			t.Fatalf("expected sha256 error, got %v", err)
		}
		if _, statErr := os.Stat(filepath.Join(home, ".iroha", "skills", "hello-skill")); !os.IsNotExist(statErr) {
			t.Fatalf("failed install left a directory: %v", statErr)
		}
	})

	t.Run("id mismatch", func(t *testing.T) {
		regDir := t.TempDir()
		writeFixtureRegistry(t, regDir)
		path := filepath.Join(regDir, "entries", "hello-skill", "skill.json")
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		body = []byte(strings.Replace(string(body), "hello-skill", "other-skill", 1))
		if err := os.WriteFile(path, body, 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = Install(context.Background(), InstallRequest{
			ID: "hello-skill", Scope: ScopeUser,
			Registry: Source{Location: filepath.Join(regDir, "registry.json")},
			Layout:   layout,
		})
		if err == nil || !strings.Contains(err.Error(), "id") {
			t.Fatalf("expected id mismatch, got %v", err)
		}
	})
}

func TestInstallFromHTTPRegistry(t *testing.T) {
	regDir := t.TempDir()
	writeFixtureRegistry(t, regDir)
	srv := httptest.NewServer(http.FileServer(http.Dir(regDir)))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	installed, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: srv.URL + "/registry.json"},
		Layout:   Layout{Home: home, Project: t.TempDir()},
	})
	if err != nil {
		t.Fatalf("http install: %v", err)
	}
	if _, err := os.Stat(installed.Path + "/SKILL.md"); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRejectsCrossOriginFileURL(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("nope"))
	}))
	t.Cleanup(other.Close)

	reg := map[string]any{
		"schema_version": 1,
		"entries": []map[string]any{{
			"id": "hello-skill", "kind": "skill", "name": "Hello", "version": "1.0.0",
			"files": []map[string]string{
				{"path": "skill.json", "url": other.URL + "/skill.json"},
				{"path": "SKILL.md", "url": other.URL + "/SKILL.md"},
			},
		}},
	}
	payload, err := json.Marshal(reg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	}))
	t.Cleanup(srv.Close)

	_, err = Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: srv.URL + "/registry.json"},
		Layout:   Layout{Home: t.TempDir(), Project: t.TempDir()},
	})
	if err == nil || !strings.Contains(err.Error(), "origin") {
		t.Fatalf("expected origin error, got %v", err)
	}
}

func TestInstallRejectsRedirectOffOrigin(t *testing.T) {
	regDir := t.TempDir()
	writeFixtureRegistry(t, regDir)
	files := http.FileServer(http.Dir(regDir))
	other := httptest.NewServer(files)
	t.Cleanup(other.Close)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/registry.json" {
			files.ServeHTTP(w, r)
			return
		}
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(srv.Close)

	_, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: srv.URL + "/registry.json"},
		Layout:   Layout{Home: t.TempDir(), Project: t.TempDir()},
	})
	if err == nil || !strings.Contains(err.Error(), "origin") {
		t.Fatalf("expected redirect origin error, got %v", err)
	}
}

func writeFixtureRegistry(t *testing.T, dir string) {
	t.Helper()
	skillDir := filepath.Join(dir, "entries", "hello-skill")
	pluginDir := filepath.Join(dir, "entries", "echo-plugin")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillJSON := []byte("{\n  \"id\": \"hello-skill\",\n  \"name\": \"Hello Skill\",\n  \"description\": \"Greets\",\n  \"instructions_file\": \"SKILL.md\",\n  \"type\": \"user_invoked\"\n}\n")
	skillMD := []byte("Say hello.\n")
	pluginJSON := []byte("{\n  \"id\": \"echo-plugin\",\n  \"name\": \"Echo Plugin\",\n  \"version\": \"0.1.0\",\n  \"description\": \"No servers\"\n}\n")
	if err := os.WriteFile(filepath.Join(skillDir, "skill.json"), skillJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), skillMD, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), pluginJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(skillMD)
	reg := map[string]any{
		"schema_version": 1,
		"name":           "fixture",
		"entries": []map[string]any{
			{
				"id": "hello-skill", "kind": "skill", "name": "Hello Skill", "version": "1.2.3",
				"description": "Greets the workspace",
				"files": []map[string]string{
					{"path": "skill.json"},
					{"path": "SKILL.md", "sha256": hex.EncodeToString(sum[:])},
				},
			},
			{
				"id": "echo-plugin", "kind": "plugin", "name": "Echo Plugin", "version": "0.1.0",
				"description": "Declares no MCP servers",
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
