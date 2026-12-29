package marketplace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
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
	writeHashedFixtureRegistry(t, regDir)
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
	writeHashedFixtureRegistry(t, regDir)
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

func TestInstallRejectsMissingSHA256OnRemote(t *testing.T) {
	regDir := t.TempDir()
	writeUnhashedFixtureRegistry(t, regDir)
	srv := httptest.NewServer(http.FileServer(http.Dir(regDir)))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	_, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: srv.URL + "/registry.json"},
		Layout:   Layout{Home: home, Project: t.TempDir()},
	})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "sha256") {
		t.Fatalf("expected missing sha256 error, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(home, ".iroha", "skills", "hello-skill")); !os.IsNotExist(statErr) {
		t.Fatalf("failed install left a directory: %v", statErr)
	}
}

func TestInstallAllowUnverifiedBypassesMissingSHA256(t *testing.T) {
	regDir := t.TempDir()
	writeUnhashedFixtureRegistry(t, regDir)
	srv := httptest.NewServer(http.FileServer(http.Dir(regDir)))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	installed, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: srv.URL + "/registry.json"},
		Layout:   Layout{Home: home, Project: t.TempDir()},
		Options:  InstallOptions{AllowUnverified: true},
	})
	if err != nil {
		t.Fatalf("AllowUnverified install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(installed.Path, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestInstallStillVerifiesPresentSHA256WhenUnverifiedAllowed(t *testing.T) {
	regDir := t.TempDir()
	writeHashedFixtureRegistry(t, regDir)
	raw, err := os.ReadFile(filepath.Join(regDir, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	good := sha256.Sum256([]byte("Say hello.\n"))
	raw = []byte(strings.Replace(string(raw), hex.EncodeToString(good[:]), strings.Repeat("cd", 32), 1))
	if err := os.WriteFile(filepath.Join(regDir, "registry.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(regDir)))
	t.Cleanup(srv.Close)

	_, err = Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: srv.URL + "/registry.json"},
		Layout:   Layout{Home: t.TempDir(), Project: t.TempDir()},
		Options:  InstallOptions{AllowUnverified: true},
	})
	if err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("expected sha256 mismatch, got %v", err)
	}
}

func TestLocalInstallAllowsMissingSHA256(t *testing.T) {
	regDir := t.TempDir()
	writeUnhashedFixtureRegistry(t, regDir)
	home := t.TempDir()
	if _, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: filepath.Join(regDir, "registry.json")},
		Layout:   Layout{Home: home, Project: t.TempDir()},
	}); err != nil {
		t.Fatalf("local install without sha256: %v", err)
	}
}

func TestOpenRejectsPlaintextHTTPRegistry(t *testing.T) {
	_, err := Open(context.Background(), Source{Location: "http://example.com/registry.json"})
	if err == nil {
		t.Fatal("expected plaintext http registry to be rejected")
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "https") && !strings.Contains(msg, "http") {
		t.Fatalf("expected https/http error, got %v", err)
	}
}

func TestOpenAllowsLoopbackHTTPRegistry(t *testing.T) {
	regDir := t.TempDir()
	writeFixtureRegistry(t, regDir)
	srv := httptest.NewServer(http.FileServer(http.Dir(regDir)))
	t.Cleanup(srv.Close)

	reg, err := Open(context.Background(), Source{Location: srv.URL + "/registry.json"})
	if err != nil {
		t.Fatalf("loopback http registry: %v", err)
	}
	if _, err := reg.Find("hello-skill"); err != nil {
		t.Fatal(err)
	}

	localhostURL := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	if localhostURL == srv.URL {
		t.Skip("httptest URL is not 127.0.0.1")
	}
	if _, err := Open(context.Background(), Source{Location: localhostURL + "/registry.json"}); err != nil {
		t.Fatalf("localhost http registry: %v", err)
	}
}

func TestOpenAllowInsecureHTTPBypassesPlaintextRejection(t *testing.T) {
	regDir := t.TempDir()
	writeFixtureRegistry(t, regDir)
	payload, err := os.ReadFile(filepath.Join(regDir, "registry.json"))
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "example.com" {
			t.Fatalf("unexpected host %s", req.URL.Host)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(string(payload))),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}

	_, err = Open(context.Background(), Source{
		Location: "http://example.com/registry.json",
		Client:   client,
	})
	if err == nil {
		t.Fatal("expected default rejection of http://example.com")
	}

	reg, err := Open(context.Background(), Source{
		Location:          "http://example.com/registry.json",
		Client:            client,
		AllowInsecureHTTP: true,
	})
	if err != nil {
		t.Fatalf("AllowInsecureHTTP open: %v", err)
	}
	if _, err := reg.Find("hello-skill"); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRejectsPlaintextHTTPRegistry(t *testing.T) {
	_, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: "http://plugins.example/registry.json"},
		Layout:   Layout{Home: t.TempDir(), Project: t.TempDir()},
	})
	if err == nil {
		t.Fatal("expected plaintext http install to fail")
	}
}

func TestInstallAllowInsecureHTTPOption(t *testing.T) {
	regDir := t.TempDir()
	writeHashedFixtureRegistry(t, regDir)
	files := map[string][]byte{}
	err := filepath.Walk(regDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, relErr := filepath.Rel(regDir, path)
		if relErr != nil {
			return relErr
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		files["/"+filepath.ToSlash(rel)] = body
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, ok := files[req.URL.Path]
		if !ok {
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("missing")),
				Header:     make(http.Header),
				Request:    req,
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(string(body))),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})}

	_, err = Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: "http://plugins.example/registry.json", Client: client},
		Layout:   Layout{Home: t.TempDir(), Project: t.TempDir()},
	})
	if err == nil {
		t.Fatal("expected default rejection of non-loopback http install")
	}

	home := t.TempDir()
	installed, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: "http://plugins.example/registry.json", Client: client},
		Layout:   Layout{Home: home, Project: t.TempDir()},
		Options:  InstallOptions{AllowInsecureHTTP: true},
	})
	if err != nil {
		t.Fatalf("AllowInsecureHTTP install: %v", err)
	}
	if _, err := os.Stat(filepath.Join(installed.Path, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRejectsSymlinkEscape(t *testing.T) {
	regDir := t.TempDir()
	writeFixtureRegistry(t, regDir)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.md")
	if err := os.WriteFile(secret, []byte("escaped\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skillMD := filepath.Join(regDir, "entries", "hello-skill", "SKILL.md")
	if err := os.Remove(skillMD); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, skillMD); err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	_, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: filepath.Join(regDir, "registry.json")},
		Layout:   Layout{Home: home, Project: t.TempDir()},
	})
	if err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
	if _, statErr := os.Stat(filepath.Join(home, ".iroha", "skills", "hello-skill", "SKILL.md")); !os.IsNotExist(statErr) {
		t.Fatalf("symlink payload was installed: %v", statErr)
	}
}

func TestInstallRejectsSymlinkedEntryDirectory(t *testing.T) {
	regDir := t.TempDir()
	writeFixtureRegistry(t, regDir)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "skill.json"), []byte("{\n  \"id\": \"hello-skill\",\n  \"name\": \"Hello Skill\",\n  \"instructions_file\": \"SKILL.md\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "SKILL.md"), []byte("Say hello.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	entryDir := filepath.Join(regDir, "entries", "hello-skill")
	if err := os.RemoveAll(entryDir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, entryDir); err != nil {
		t.Fatal(err)
	}

	_, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: filepath.Join(regDir, "registry.json")},
		Layout:   Layout{Home: t.TempDir(), Project: t.TempDir()},
	})
	if err == nil {
		t.Fatal("expected symlinked entry directory to be rejected")
	}
}

func TestInstallAllowsInternalSymlink(t *testing.T) {
	regDir := t.TempDir()
	writeFixtureRegistry(t, regDir)
	realMD := filepath.Join(regDir, "entries", "hello-skill", "SKILL.real.md")
	if err := os.Rename(filepath.Join(regDir, "entries", "hello-skill", "SKILL.md"), realMD); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("SKILL.real.md", filepath.Join(regDir, "entries", "hello-skill", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	if _, err := Install(context.Background(), InstallRequest{
		ID:       "hello-skill",
		Scope:    ScopeUser,
		Registry: Source{Location: filepath.Join(regDir, "registry.json")},
		Layout:   Layout{Home: home, Project: t.TempDir()},
	}); err != nil {
		t.Fatalf("internal symlink install: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(home, ".iroha", "skills", "hello-skill", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "Say hello.\n" {
		t.Fatalf("SKILL.md = %q", body)
	}
}

func TestWithinDirRejectsSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link.txt")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), link); err != nil {
		t.Fatal(err)
	}
	if err := withinDir(base, link); err == nil {
		t.Fatal("expected withinDir to reject a symlink that leaves the registry root")
	}
	inside := filepath.Join(base, "ok.txt")
	if err := os.WriteFile(inside, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := withinDir(base, inside); err != nil {
		t.Fatalf("withinDir rejected an in-tree file: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func writeFixtureRegistry(t *testing.T, dir string) {
	t.Helper()
	writeRegistryFixture(t, dir, hashPartial)
}

func writeHashedFixtureRegistry(t *testing.T, dir string) {
	t.Helper()
	writeRegistryFixture(t, dir, hashAll)
}

func writeUnhashedFixtureRegistry(t *testing.T, dir string) {
	t.Helper()
	writeRegistryFixture(t, dir, hashNone)
}

type hashMode int

const (
	hashPartial hashMode = iota
	hashAll
	hashNone
)

func writeRegistryFixture(t *testing.T, dir string, mode hashMode) {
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

	skillJSONFile := map[string]string{"path": "skill.json"}
	skillMDFile := map[string]string{"path": "SKILL.md"}
	pluginJSONFile := map[string]string{"path": "plugin.json"}
	switch mode {
	case hashAll:
		skillJSONFile["sha256"] = sha256Hex(skillJSON)
		skillMDFile["sha256"] = sha256Hex(skillMD)
		pluginJSONFile["sha256"] = sha256Hex(pluginJSON)
	case hashPartial:
		skillMDFile["sha256"] = sha256Hex(skillMD)
	}

	reg := map[string]any{
		"schema_version": 1,
		"name":           "fixture",
		"entries": []map[string]any{
			{
				"id": "hello-skill", "kind": "skill", "name": "Hello Skill", "version": "1.2.3",
				"description": "Greets the workspace",
				"files":       []map[string]string{skillJSONFile, skillMDFile},
			},
			{
				"id": "echo-plugin", "kind": "plugin", "name": "Echo Plugin", "version": "0.1.0",
				"description": "Declares no MCP servers",
				"files":       []map[string]string{pluginJSONFile},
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

func sha256Hex(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}
