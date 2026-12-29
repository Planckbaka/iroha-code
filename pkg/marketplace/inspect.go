package marketplace

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// PluginCommand is one executable declared by a plugin manifest.
type PluginCommand struct {
	Kind    string   `json:"kind"`
	Name    string   `json:"name"`
	Event   string   `json:"event,omitempty"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
}

// PluginCapabilitySummary lists commands a plugin would run after activation.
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
		Command string   `json:"command"`
		Args    []string `json:"args"`
		URL     string   `json:"url"`
	} `json:"mcp_servers"`
	Hooks map[string][]struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	} `json:"hooks"`
}

// InspectPluginExecutables extracts MCP server commands and hook commands from
// a plugin.json document so callers can display them and require confirmation
// before installing a plugin that executes external commands.
func InspectPluginExecutables(manifest []byte) (PluginCapabilitySummary, error) {
	var view pluginManifestView
	if err := json.Unmarshal(manifest, &view); err != nil {
		return PluginCapabilitySummary{}, fmt.Errorf("parse plugin.json: %w", err)
	}

	summary := PluginCapabilitySummary{
		ID:      view.ID,
		Name:    view.Name,
		Version: view.Version,
	}

	for name, server := range view.MCPServers {
		cmd := strings.TrimSpace(server.Command)
		if cmd == "" {
			continue
		}
		summary.Commands = append(summary.Commands, PluginCommand{
			Kind:    "mcp_server",
			Name:    name,
			Command: cmd,
			Args:    append([]string(nil), server.Args...),
		})
	}

	for event, defs := range view.Hooks {
		for _, def := range defs {
			cmd := strings.TrimSpace(def.Command)
			if cmd == "" {
				continue
			}
			hookType := strings.TrimSpace(def.Type)
			if hookType != "" && hookType != "command" {
				continue
			}
			summary.Commands = append(summary.Commands, PluginCommand{
				Kind:    "hook",
				Name:    event,
				Event:   event,
				Command: cmd,
			})
		}
	}

	sort.Slice(summary.Commands, func(i, j int) bool {
		if summary.Commands[i].Kind != summary.Commands[j].Kind {
			return summary.Commands[i].Kind < summary.Commands[j].Kind
		}
		if summary.Commands[i].Event != summary.Commands[j].Event {
			return summary.Commands[i].Event < summary.Commands[j].Event
		}
		return summary.Commands[i].Name < summary.Commands[j].Name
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
