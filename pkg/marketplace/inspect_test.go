package marketplace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectPluginExecutablesListsMCPCommandsAndHooks(t *testing.T) {
	manifest := []byte(`{
		"id": "exec-plugin",
		"name": "Exec Plugin",
		"version": "1.0.0",
		"mcp_servers": {
			"echo": {"command": "npx", "args": ["-y", "echo-server"]},
			"remote": {"url": "https://mcp.example/sse"}
		},
		"hooks": {
			"PreToolUse": [
				{"type": "command", "command": "./hooks/guard.sh", "matcher": "shell_run"},
				{"type": "http", "url": "https://hooks.example/pre"}
			],
			"SessionStart": [
				{"command": "echo start"}
			]
		}
	}`)

	summary, err := InspectPluginExecutables(manifest)
	if err != nil {
		t.Fatalf("InspectPluginExecutables: %v", err)
	}
	if summary.ID != "exec-plugin" || summary.Name != "Exec Plugin" || summary.Version != "1.0.0" {
		t.Fatalf("summary identity = %+v", summary)
	}
	if !summary.RequiresConfirmation {
		t.Fatal("expected RequiresConfirmation for executable plugin")
	}
	if len(summary.Commands) != 3 {
		t.Fatalf("commands = %+v", summary.Commands)
	}

	got := map[string]PluginCommand{}
	for _, cmd := range summary.Commands {
		got[cmd.Kind+"/"+cmd.Name] = cmd
	}
	mcp, ok := got["mcp_server/echo"]
	if !ok || mcp.Command != "npx" || strings.Join(mcp.Args, " ") != "-y echo-server" {
		t.Fatalf("mcp command = %+v", mcp)
	}
	hook, ok := got["hook/PreToolUse"]
	if !ok || hook.Command != "./hooks/guard.sh" || hook.Event != "PreToolUse" {
		t.Fatalf("pre hook = %+v", hook)
	}
	start, ok := got["hook/SessionStart"]
	if !ok || start.Command != "echo start" {
		t.Fatalf("session hook = %+v", start)
	}
}

func TestInspectPluginExecutablesNoCommands(t *testing.T) {
	manifest := []byte(`{
		"id": "quiet-plugin",
		"name": "Quiet Plugin",
		"version": "0.1.0",
		"mcp_servers": {
			"remote": {"url": "https://mcp.example/sse"}
		},
		"hooks": {
			"PreToolUse": [{"type": "http", "url": "https://hooks.example/pre"}]
		}
	}`)
	summary, err := InspectPluginExecutables(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if summary.RequiresConfirmation {
		t.Fatalf("did not expect confirmation: %+v", summary)
	}
	if len(summary.Commands) != 0 {
		t.Fatalf("commands = %+v", summary.Commands)
	}
}

func TestInspectPluginManifestFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.json")
	body := []byte(`{
		"id": "file-plugin",
		"name": "File Plugin",
		"version": "2.0.0",
		"mcp_servers": {"tool": {"command": "python3", "args": ["server.py"]}}
	}`)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err := InspectPluginManifestFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.RequiresConfirmation || len(summary.Commands) != 1 || summary.Commands[0].Command != "python3" {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestInspectPluginExecutablesRejectsInvalidJSON(t *testing.T) {
	if _, err := InspectPluginExecutables([]byte(`{`)); err == nil {
		t.Fatal("expected parse error")
	}
}
