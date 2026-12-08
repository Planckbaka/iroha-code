package marketplace

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	KindSkill  = "skill"
	KindPlugin = "plugin"

	ScopeUser    = "user"
	ScopeProject = "project"

	// DefaultRegistryURL is the registry index committed at marketplace/registry.json
	// on the main branch. It is a file list, not a popularity ranking.
	DefaultRegistryURL = "https://raw.githubusercontent.com/Planckbaka/iroha-code/main/marketplace/registry.json"
)

// semverRe matches the same basic versions plugin manifests accept.
var semverRe = regexp.MustCompile(`^v?\d+\.\d+\.\d+(-[a-zA-Z0-9.]+)?(\+[a-zA-Z0-9.]+)?$`)

// entryIDRe matches plugin and skill ids used as directory names.
var entryIDRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// Registry is a marketplace index.
type Registry struct {
	SchemaVersion int     `json:"schema_version"`
	Name          string  `json:"name,omitempty"`
	Entries       []Entry `json:"entries"`
}

// Entry is one installable plugin or skill.
type Entry struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Description string         `json:"description,omitempty"`
	Files       []RegistryFile `json:"files"`
}

// RegistryFile is one file inside an entry.
// Path is relative to entries/<id>/ beside the registry document.
// URL, when set, is resolved against the registry location and must stay
// on the same origin when the registry is fetched over HTTP.
type RegistryFile struct {
	Path   string `json:"path"`
	URL    string `json:"url,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// ParseRegistry validates a registry document.
func ParseRegistry(data []byte) (*Registry, error) {
	var reg Registry
	if err := json.Unmarshal(data, &reg); err != nil {
		return nil, fmt.Errorf("parse registry: %w", err)
	}
	if reg.SchemaVersion != 1 {
		return nil, fmt.Errorf("registry schema_version must be 1")
	}
	seen := make(map[string]struct{}, len(reg.Entries))
	for i := range reg.Entries {
		e := &reg.Entries[i]
		if err := validateEntry(e); err != nil {
			return nil, err
		}
		if _, ok := seen[e.ID]; ok {
			return nil, fmt.Errorf("duplicate entry id %q", e.ID)
		}
		seen[e.ID] = struct{}{}
	}
	return &reg, nil
}

func validateEntry(e *Entry) error {
	if !entryIDRe.MatchString(e.ID) || strings.Contains(e.ID, "__") {
		return fmt.Errorf("entry id %q is not a safe marketplace id", e.ID)
	}
	if e.Kind != KindSkill && e.Kind != KindPlugin {
		return fmt.Errorf("entry %q has unknown kind %q", e.ID, e.Kind)
	}
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("entry %q is missing name", e.ID)
	}
	if !semverRe.MatchString(e.Version) {
		return fmt.Errorf("entry %q version %q is not valid semver", e.ID, e.Version)
	}
	if len(e.Files) == 0 {
		return fmt.Errorf("entry %q lists no files", e.ID)
	}
	if len(e.Files) > 32 {
		return fmt.Errorf("entry %q lists too many files", e.ID)
	}
	seen := make(map[string]struct{}, len(e.Files))
	for _, f := range e.Files {
		rel, err := safeRelPath(f.Path)
		if err != nil {
			return fmt.Errorf("entry %q file path: %w", e.ID, err)
		}
		if _, ok := seen[rel]; ok {
			return fmt.Errorf("entry %q repeats file %q", e.ID, rel)
		}
		seen[rel] = struct{}{}
		if f.SHA256 != "" && !sha256Re.MatchString(f.SHA256) {
			return fmt.Errorf("entry %q file %q has invalid sha256", e.ID, rel)
		}
	}
	return nil
}

var sha256Re = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)

func safeRelPath(p string) (string, error) {
	if p == "" || strings.Contains(p, "\\") || filepath.IsAbs(p) {
		return "", fmt.Errorf("unsafe path %q", p)
	}
	clean := filepath.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe path %q", p)
	}
	return clean, nil
}

// Search returns entries whose id, name, or description contains query.
// An empty query matches every entry. kind is empty or KindSkill or KindPlugin.
func (r *Registry) Search(query, kind string) []Entry {
	if r == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var out []Entry
	for _, e := range r.Entries {
		if kind != "" && e.Kind != kind {
			continue
		}
		if q == "" {
			out = append(out, e)
			continue
		}
		blob := strings.ToLower(e.ID + "\n" + e.Name + "\n" + e.Description)
		if strings.Contains(blob, q) {
			out = append(out, e)
		}
	}
	return out
}

// Find returns the entry with the given id.
func (r *Registry) Find(id string) (*Entry, error) {
	if r == nil {
		return nil, fmt.Errorf("entry not found: %s", id)
	}
	for i := range r.Entries {
		if r.Entries[i].ID == id {
			return &r.Entries[i], nil
		}
	}
	return nil, fmt.Errorf("entry not found: %s", id)
}
