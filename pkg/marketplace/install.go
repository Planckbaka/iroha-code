package marketplace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxRegistryBytes = 2 << 20
	maxFileBytes     = 1 << 20
)

// Source locates a registry.json file on disk or over HTTP.
type Source struct {
	Location string
	Client   *http.Client
}

// Layout selects the user home and project root used for install paths.
// Empty fields fall back to the current user and the project root of the
// working directory.
type Layout struct {
	Home    string
	Project string
}

// InstallRequest installs one registry entry.
type InstallRequest struct {
	ID       string
	Scope    string
	Registry Source
	Layout   Layout
}

// Installed is one marketplace-managed directory.
type Installed struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Version  string   `json:"version"`
	Name     string   `json:"name"`
	Scope    string   `json:"scope"`
	Path     string   `json:"path"`
	Files    []string `json:"files"`
	Registry string   `json:"registry"`
}

type lockFile struct {
	Installed []Installed `json:"installed"`
}

// Open reads and parses a registry from a filesystem path or http(s) URL.
func Open(ctx context.Context, src Source) (*Registry, error) {
	data, err := readRegistry(ctx, src)
	if err != nil {
		return nil, err
	}
	return ParseRegistry(data)
}

// Install copies an entry into the user or project plugin/skill directory
// the agent already scans.
func Install(ctx context.Context, req InstallRequest) (Installed, error) {
	if strings.TrimSpace(req.ID) == "" {
		return Installed{}, fmt.Errorf("install requires an entry id")
	}
	scope := req.Scope
	if scope == "" {
		scope = ScopeUser
	}
	root, err := req.Layout.root(scope)
	if err != nil {
		return Installed{}, err
	}
	reg, err := Open(ctx, req.Registry)
	if err != nil {
		return Installed{}, err
	}
	entry, err := reg.Find(req.ID)
	if err != nil {
		return Installed{}, err
	}

	dest, err := installDir(root, entry.Kind, entry.ID)
	if err != nil {
		return Installed{}, err
	}
	lock, err := readLock(root)
	if err != nil {
		return Installed{}, err
	}
	managed := lock.index(entry.ID, scope)
	if info, statErr := os.Lstat(dest); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return Installed{}, fmt.Errorf("refusing to replace symlink %s", dest)
		}
		if managed < 0 {
			return Installed{}, fmt.Errorf("refusing to replace %s; it was not installed by the marketplace", dest)
		}
	}

	stageParent := filepath.Join(root, ".iroha", "marketplace")
	if err := os.MkdirAll(stageParent, 0o755); err != nil {
		return Installed{}, err
	}
	stage, err := os.MkdirTemp(stageParent, "stage-")
	if err != nil {
		return Installed{}, err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			_ = os.RemoveAll(stage)
		}
	}()

	files := make([]string, 0, len(entry.Files))
	for _, f := range entry.Files {
		rel, err := safeRelPath(f.Path)
		if err != nil {
			return Installed{}, err
		}
		body, err := readEntryFile(ctx, req.Registry, entry.ID, f)
		if err != nil {
			return Installed{}, err
		}
		if err := verifySHA256(f.SHA256, body); err != nil {
			return Installed{}, fmt.Errorf("%s: %w", rel, err)
		}
		target := filepath.Join(stage, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return Installed{}, err
		}
		if err := os.WriteFile(target, body, 0o644); err != nil {
			return Installed{}, err
		}
		files = append(files, rel)
	}
	if err := validateStaged(stage, entry); err != nil {
		return Installed{}, err
	}

	if err := swapDir(stage, dest); err != nil {
		return Installed{}, err
	}
	keepStage = true

	rec := Installed{
		ID:       entry.ID,
		Kind:     entry.Kind,
		Version:  entry.Version,
		Name:     entry.Name,
		Scope:    scope,
		Path:     dest,
		Files:    files,
		Registry: req.Registry.Location,
	}
	if managed >= 0 {
		lock.Installed[managed] = rec
	} else {
		lock.Installed = append(lock.Installed, rec)
	}
	if err := writeLock(root, lock); err != nil {
		return Installed{}, err
	}
	return rec, nil
}

// Uninstall removes a marketplace-managed entry from one scope.
func Uninstall(_ context.Context, id, scope string, layout Layout) error {
	if scope == "" {
		scope = ScopeUser
	}
	root, err := layout.root(scope)
	if err != nil {
		return err
	}
	lock, err := readLock(root)
	if err != nil {
		return err
	}
	idx := lock.index(id, scope)
	if idx < 0 {
		return fmt.Errorf("not installed: %s", id)
	}
	rec := lock.Installed[idx]
	dest, err := installDir(root, rec.Kind, rec.ID)
	if err != nil {
		return err
	}
	if rec.Path != "" && rec.Path != dest {
		return fmt.Errorf("installed record path %s is outside %s", rec.Path, dest)
	}
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
	lock.Installed = append(lock.Installed[:idx], lock.Installed[idx+1:]...)
	return writeLock(root, lock)
}

// ListInstalled reads marketplace lock files. An empty scope returns both.
func ListInstalled(layout Layout, scope string) ([]Installed, error) {
	scopes := []string{scope}
	if scope == "" {
		scopes = []string{ScopeUser, ScopeProject}
	}
	var out []Installed
	for _, s := range scopes {
		root, err := layout.root(s)
		if err != nil {
			return nil, err
		}
		lock, err := readLock(root)
		if err != nil {
			return nil, err
		}
		for _, rec := range lock.Installed {
			if rec.Scope == "" {
				rec.Scope = s
			}
			out = append(out, rec)
		}
	}
	return out, nil
}

func (l Layout) root(scope string) (string, error) {
	switch scope {
	case ScopeUser:
		if l.Home != "" {
			return l.Home, nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cannot determine home directory: %w", err)
		}
		return home, nil
	case ScopeProject:
		if l.Project != "" {
			return l.Project, nil
		}
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		return projectRoot(wd), nil
	default:
		return "", fmt.Errorf("unknown scope %q", scope)
	}
}

func projectRoot(startDir string) string {
	curr := startDir
	for {
		if _, err := os.Stat(filepath.Join(curr, ".git")); err == nil {
			return curr
		}
		if _, err := os.Stat(filepath.Join(curr, "go.mod")); err == nil {
			return curr
		}
		if _, err := os.Stat(filepath.Join(curr, ".iroha")); err == nil {
			return curr
		}
		parent := filepath.Dir(curr)
		if parent == curr {
			break
		}
		curr = parent
	}
	return startDir
}

func installDir(root, kind, id string) (string, error) {
	var sub string
	switch kind {
	case KindSkill:
		sub = "skills"
	case KindPlugin:
		sub = "plugins"
	default:
		return "", fmt.Errorf("unknown kind %q", kind)
	}
	if !entryIDRe.MatchString(id) || strings.Contains(id, "__") {
		return "", fmt.Errorf("entry id %q is not a safe marketplace id", id)
	}
	return filepath.Join(root, ".iroha", sub, id), nil
}

func (l lockFile) index(id, scope string) int {
	for i, rec := range l.Installed {
		if rec.ID == id && (rec.Scope == scope || rec.Scope == "") {
			return i
		}
	}
	return -1
}

func lockPath(root string) string {
	return filepath.Join(root, ".iroha", "marketplace", "installed.json")
}

func readLock(root string) (lockFile, error) {
	data, err := os.ReadFile(lockPath(root))
	if err != nil {
		if os.IsNotExist(err) {
			return lockFile{}, nil
		}
		return lockFile{}, err
	}
	var lock lockFile
	if err := json.Unmarshal(data, &lock); err != nil {
		return lockFile{}, fmt.Errorf("parse %s: %w", lockPath(root), err)
	}
	return lock, nil
}

func writeLock(root string, lock lockFile) error {
	if lock.Installed == nil {
		lock.Installed = []Installed{}
	}
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dest := lockPath(root)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dest, data, 0o644)
}

func swapDir(stage, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	bak := dest + ".bak"
	_ = os.RemoveAll(bak)
	had := false
	if _, err := os.Lstat(dest); err == nil {
		had = true
		if err := os.Rename(dest, bak); err != nil {
			return err
		}
	}
	if err := os.Rename(stage, dest); err != nil {
		if had {
			_ = os.Rename(bak, dest)
		}
		return err
	}
	_ = os.RemoveAll(bak)
	return nil
}

func validateStaged(stage string, entry *Entry) error {
	switch entry.Kind {
	case KindSkill:
		return validateSkillDir(stage, entry)
	case KindPlugin:
		return validatePluginDir(stage, entry)
	default:
		return fmt.Errorf("unknown kind %q", entry.Kind)
	}
}

func validateSkillDir(stage string, entry *Entry) error {
	data, err := os.ReadFile(filepath.Join(stage, "skill.json"))
	if err != nil {
		return fmt.Errorf("skill %s is missing skill.json: %w", entry.ID, err)
	}
	var manifest struct {
		ID               string `json:"id"`
		Name             string `json:"name"`
		InstructionsFile string `json:"instructions_file"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("parse skill.json: %w", err)
	}
	if manifest.ID != entry.ID {
		return fmt.Errorf("skill.json id %q does not match entry id %q", manifest.ID, entry.ID)
	}
	if strings.TrimSpace(manifest.Name) == "" {
		return fmt.Errorf("skill.json missing name")
	}
	instructions := manifest.InstructionsFile
	if instructions == "" {
		instructions = "SKILL.md"
	}
	rel, err := safeRelPath(instructions)
	if err != nil {
		return fmt.Errorf("skill instructions path: %w", err)
	}
	if _, err := os.Stat(filepath.Join(stage, rel)); err != nil {
		return fmt.Errorf("skill instructions %s: %w", rel, err)
	}
	return nil
}

func validatePluginDir(stage string, entry *Entry) error {
	data, err := os.ReadFile(filepath.Join(stage, "plugin.json"))
	if err != nil {
		return fmt.Errorf("plugin %s is missing plugin.json: %w", entry.ID, err)
	}
	var manifest struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("parse plugin.json: %w", err)
	}
	if manifest.ID != entry.ID {
		return fmt.Errorf("plugin.json id %q does not match entry id %q", manifest.ID, entry.ID)
	}
	if strings.TrimSpace(manifest.Name) == "" {
		return fmt.Errorf("plugin.json missing name")
	}
	if manifest.Version != entry.Version {
		return fmt.Errorf("plugin.json version %q does not match entry version %q", manifest.Version, entry.Version)
	}
	if !semverRe.MatchString(manifest.Version) {
		return fmt.Errorf("plugin.json version %q is not valid semver", manifest.Version)
	}
	return nil
}

func verifySHA256(want string, body []byte) error {
	if want == "" {
		return nil
	}
	sum := sha256.Sum256(body)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), want) {
		return fmt.Errorf("sha256 mismatch")
	}
	return nil
}

func readRegistry(ctx context.Context, src Source) ([]byte, error) {
	if strings.TrimSpace(src.Location) == "" {
		return nil, fmt.Errorf("registry location is empty")
	}
	if isHTTP(src.Location) {
		return httpGet(ctx, src.client(), src.Location, maxRegistryBytes)
	}
	if u, err := url.Parse(src.Location); err == nil && u.Scheme != "" && u.Scheme != "file" {
		return nil, fmt.Errorf("unsupported registry scheme %q", u.Scheme)
	}
	return readLimitedFile(src.Location, maxRegistryBytes)
}

func readEntryFile(ctx context.Context, src Source, id string, file RegistryFile) ([]byte, error) {
	rel, err := safeRelPath(file.Path)
	if err != nil {
		return nil, err
	}
	if isHTTP(src.Location) {
		fileURL, err := entryFileURL(src.Location, id, rel, file.URL)
		if err != nil {
			return nil, err
		}
		return httpGet(ctx, src.client(), fileURL, maxFileBytes)
	}
	base, err := filepath.Abs(filepath.Dir(src.Location))
	if err != nil {
		return nil, err
	}
	target := filepath.Join(base, "entries", id, rel)
	if file.URL != "" {
		u, err := url.Parse(file.URL)
		if err != nil {
			return nil, err
		}
		if u.IsAbs() || u.Scheme != "" || u.Host != "" {
			return nil, fmt.Errorf("file url %q is outside the registry origin", file.URL)
		}
		target = filepath.Join(base, filepath.FromSlash(file.URL))
	}
	if err := withinDir(base, target); err != nil {
		return nil, err
	}
	return readLimitedFile(target, maxFileBytes)
}

func entryFileURL(registryLocation, id, rel, explicit string) (string, error) {
	base, err := url.Parse(registryLocation)
	if err != nil {
		return "", err
	}
	var ref *url.URL
	if explicit == "" {
		ref = &url.URL{Path: path.Join("entries", id, filepath.ToSlash(rel))}
	} else {
		ref, err = url.Parse(explicit)
		if err != nil {
			return "", err
		}
	}
	resolved := base.ResolveReference(ref)
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return "", fmt.Errorf("file url %q is outside the registry origin", resolved.String())
	}
	if !sameOrigin(base, resolved) {
		return "", fmt.Errorf("file url %q is outside the registry origin", resolved.String())
	}
	return resolved.String(), nil
}

func sameOrigin(a, b *url.URL) bool {
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Host, b.Host)
}

func withinDir(base, target string) error {
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(base, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("file %s is outside the registry origin", target)
	}
	return nil
}

func isHTTP(location string) bool {
	u, err := url.Parse(location)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (s Source) client() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func httpGet(ctx context.Context, client *http.Client, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.Request != nil && resp.Request.URL != nil && !sameOrigin(req.URL, resp.Request.URL) {
		return nil, fmt.Errorf("GET %s redirected outside the registry origin", rawURL)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", rawURL, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("GET %s exceeded %d bytes", rawURL, limit)
	}
	return body, nil
}

func readLimitedFile(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	body, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%s exceeded %d bytes", name, limit)
	}
	return body, nil
}
