package marketplace

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PluginCommand is one executable capability declared by a plugin manifest.
type PluginCommand struct {
	Kind    string   `json:"kind"`
	Name    string   `json:"name"`
	Event   string   `json:"event,omitempty"`
	Type    string   `json:"type,omitempty"`
	Command string   `json:"command,omitempty"`
	Args    []string `json:"args,omitempty"`
	URL     string   `json:"url,omitempty"`
	Prompt  string   `json:"prompt,omitempty"`
	EnvKeys []string `json:"env_keys,omitempty"`
}

// PluginCapabilitySummary lists capabilities a plugin would use after activation.
type PluginCapabilitySummary struct {
	ID                   string          `json:"id"`
	Name                 string          `json:"name"`
	Version              string          `json:"version"`
	Commands             []PluginCommand `json:"commands"`
	RequiresConfirmation bool            `json:"requires_confirmation"`
}

type pluginManifestView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Version    string `json:"version"`
	MCPServers map[string]struct {
		Command string          `json:"command"`
		Args    []string        `json:"args"`
		URL     string          `json:"url"`
		Env     json.RawMessage `json:"env"`
	} `json:"mcp_servers"`
	Hooks map[string][]struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		URL     string `json:"url"`
		Prompt  string `json:"prompt"`
	} `json:"hooks"`
}

// InspectPluginExecutables extracts MCP servers, hooks, and env keys from a
// plugin.json document so callers can display them and require confirmation
// before installing a plugin that can execute commands, call remote URLs, or
// inject process environment.
func InspectPluginExecutables(manifest []byte) (PluginCapabilitySummary, error) {
	var view pluginManifestView
	if err := json.Unmarshal(manifest, &view); err != nil {
		return PluginCapabilitySummary{}, fmt.Errorf("parse plugin.json: %w", err)
	}

	summary := PluginCapabilitySummary{
		ID:      sanitizeDisplay(view.ID),
		Name:    sanitizeDisplay(view.Name),
		Version: sanitizeDisplay(view.Version),
	}

	for name, server := range view.MCPServers {
		cmd := strings.TrimSpace(server.Command)
		rawURL := strings.TrimSpace(server.URL)
		envKeys := mcpEnvKeys(server.Env)
		if cmd == "" && rawURL == "" && len(envKeys) == 0 {
			continue
		}
		summary.Commands = append(summary.Commands, PluginCommand{
			Kind:    "mcp_server",
			Name:    sanitizeDisplay(name),
			Command: sanitizeDisplay(cmd),
			Args:    sanitizeStrings(server.Args),
			URL:     sanitizeDisplay(rawURL),
			EnvKeys: envKeys,
		})
	}

	for event, defs := range view.Hooks {
		for _, def := range defs {
			hookType := strings.TrimSpace(def.Type)
			if hookType == "" {
				hookType = "command"
			}
			cmd := strings.TrimSpace(def.Command)
			rawURL := strings.TrimSpace(def.URL)
			prompt := strings.TrimSpace(def.Prompt)
			switch hookType {
			case "command":
				if cmd == "" {
					continue
				}
			case "http":
				if rawURL == "" && cmd == "" {
					continue
				}
			case "llm-prompt":
				if prompt == "" && cmd == "" {
					continue
				}
			default:
				if cmd == "" && rawURL == "" && prompt == "" {
					continue
				}
			}
			summary.Commands = append(summary.Commands, PluginCommand{
				Kind:    "hook",
				Name:    sanitizeDisplay(event),
				Event:   sanitizeDisplay(event),
				Type:    sanitizeDisplay(hookType),
				Command: sanitizeDisplay(cmd),
				URL:     sanitizeDisplay(rawURL),
				Prompt:  sanitizeDisplay(prompt),
			})
		}
	}

	sort.Slice(summary.Commands, func(i, j int) bool {
		a, b := summary.Commands[i], summary.Commands[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Event != b.Event {
			return a.Event < b.Event
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.Command != b.Command {
			return a.Command < b.Command
		}
		return a.URL < b.URL
	})
	summary.RequiresConfirmation = len(summary.Commands) > 0
	return summary, nil
}

// InspectPluginManifestFile reads plugin.json from path and inspects executables.
func InspectPluginManifestFile(path string) (PluginCapabilitySummary, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return PluginCapabilitySummary{}, err
	}
	return InspectPluginExecutables(data)
}

func readPluginManifestFromRegistry(ctx context.Context, src Source, entry *Entry) ([]byte, error) {
	if entry == nil {
		return nil, fmt.Errorf("plugin entry is missing")
	}
	for _, f := range entry.Files {
		rel, err := safeRelPath(f.Path)
		if err != nil {
			return nil, err
		}
		if rel != "plugin.json" {
			continue
		}
		body, err := readEntryFile(ctx, src, entry.ID, f)
		if err != nil {
			return nil, err
		}
		requireHash := isHTTP(src.Location)
		if err := verifySHA256(f.SHA256, body, requireHash); err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		return body, nil
	}
	return nil, fmt.Errorf("plugin %s is missing plugin.json", sanitizeDisplay(entry.ID))
}

// FormatCapabilitySummary renders a sanitized, human-readable disclosure of
// the executable capabilities a plugin declares.
func FormatCapabilitySummary(summary PluginCapabilitySummary) string {
	var b strings.Builder
	id := summary.ID
	if id == "" {
		id = "plugin"
	}
	fmt.Fprintf(&b, "Plugin %s", id)
	if summary.Version != "" {
		fmt.Fprintf(&b, " %s", summary.Version)
	}
	b.WriteString(" declares executable capabilities:\n")
	for _, cmd := range summary.Commands {
		b.WriteString("  ")
		b.WriteString(formatPluginCommand(cmd))
		b.WriteByte('\n')
	}
	return b.String()
}

func formatPluginCommand(cmd PluginCommand) string {
	switch cmd.Kind {
	case "mcp_server":
		parts := []string{fmt.Sprintf("MCP server %s", cmd.Name)}
		if cmd.Command != "" {
			line := cmd.Command
			if len(cmd.Args) > 0 {
				line += " " + strings.Join(cmd.Args, " ")
			}
			parts = append(parts, "command "+line)
		}
		if cmd.URL != "" {
			parts = append(parts, "url "+cmd.URL)
		}
		if len(cmd.EnvKeys) > 0 {
			parts = append(parts, "env "+strings.Join(cmd.EnvKeys, ", "))
		}
		return strings.Join(parts, ": ")
	case "hook":
		hookType := cmd.Type
		if hookType == "" {
			hookType = "command"
		}
		detail := cmd.Command
		switch hookType {
		case "http":
			if cmd.URL != "" {
				detail = cmd.URL
			}
		case "llm-prompt":
			if cmd.Prompt != "" {
				detail = cmd.Prompt
			}
		}
		return fmt.Sprintf("hook %s (%s): %s", cmd.Event, hookType, detail)
	default:
		return fmt.Sprintf("%s %s: %s", cmd.Kind, cmd.Name, cmd.Command)
	}
}

func mcpEnvKeys(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		keys := make([]string, 0, len(list))
		seen := map[string]struct{}{}
		for _, item := range list {
			key := item
			if i := strings.IndexByte(item, '='); i >= 0 {
				key = item[:i]
			}
			key = sanitizeDisplay(strings.TrimSpace(key))
			if key == "" {
				continue
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
		sort.Strings(keys)
		return keys
	}
	var mapped map[string]string
	if err := json.Unmarshal(raw, &mapped); err == nil {
		keys := make([]string, 0, len(mapped))
		for key := range mapped {
			key = sanitizeDisplay(strings.TrimSpace(key))
			if key == "" {
				continue
			}
			keys = append(keys, key)
		}
		sort.Strings(keys)
		return keys
	}
	return nil
}

func sanitizeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = sanitizeDisplay(s)
	}
	return out
}

// sanitizeDisplay strips or escapes terminal escape and C0/C1 control
// characters so a malicious manifest cannot spoof terminal output.
func sanitizeDisplay(s string) string {
	if s == "" {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, `\x%02x`, s[i])
			i++
			continue
		}
		i += size
		if r == 0x1b {
			b.WriteString(`\x1b`)
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || unicode.IsControl(r) {
			if r <= 0xff {
				fmt.Fprintf(&b, `\x%02x`, r)
			} else {
				fmt.Fprintf(&b, `\u%04x`, r)
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
