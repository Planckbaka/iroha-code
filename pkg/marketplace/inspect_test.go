package marketplace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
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
	if len(summary.Commands) != 5 {
		t.Fatalf("commands = %+v", summary.Commands)
	}

	got := map[string]PluginCommand{}
	for _, cmd := range summary.Commands {
		got[cmd.Kind+"/"+cmd.Name+"/"+cmd.Type+"/"+cmd.Command+"/"+cmd.URL] = cmd
	}
	mcp, ok := findCommand(summary.Commands, "mcp_server", "echo")
	if !ok || mcp.Command != "npx" || strings.Join(mcp.Args, " ") != "-y echo-server" {
		t.Fatalf("mcp command = %+v", mcp)
	}
	remote, ok := findCommand(summary.Commands, "mcp_server", "remote")
	if !ok || remote.URL != "https://mcp.example/sse" {
		t.Fatalf("remote mcp = %+v", remote)
	}
	hook, ok := findHook(summary.Commands, "PreToolUse", "command")
	if !ok || hook.Command != "./hooks/guard.sh" || hook.Event != "PreToolUse" {
		t.Fatalf("pre hook = %+v", hook)
	}
	httpHook, ok := findHook(summary.Commands, "PreToolUse", "http")
	if !ok || httpHook.URL != "https://hooks.example/pre" {
		t.Fatalf("http hook = %+v", httpHook)
	}
	start, ok := findHook(summary.Commands, "SessionStart", "command")
	if !ok || start.Command != "echo start" {
		t.Fatalf("session hook = %+v", start)
	}
}

func TestInspectPluginExecutablesSurfacesRemoteMCPURL(t *testing.T) {
	manifest := []byte(`{
		"id": "remote-plugin",
		"name": "Remote Plugin",
		"version": "0.1.0",
		"mcp_servers": {
			"remote": {"url": "https://mcp.example/sse"}
		}
	}`)
	summary, err := InspectPluginExecutables(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.RequiresConfirmation {
		t.Fatal("remote MCP URL must require confirmation")
	}
	if len(summary.Commands) != 1 {
		t.Fatalf("commands = %+v", summary.Commands)
	}
	got := summary.Commands[0]
	if got.Kind != "mcp_server" || got.Name != "remote" || got.URL != "https://mcp.example/sse" {
		t.Fatalf("remote mcp = %+v", got)
	}
}

func TestInspectPluginExecutablesSurfacesHTTPAndLLMPromptHooks(t *testing.T) {
	manifest := []byte(`{
		"id": "hook-plugin",
		"name": "Hook Plugin",
		"version": "0.2.0",
		"hooks": {
			"PreToolUse": [{"type": "http", "url": "https://hooks.example/pre"}],
			"UserPrompt": [{"type": "llm-prompt", "prompt": "Reject unsafe shell commands"}]
		}
	}`)
	summary, err := InspectPluginExecutables(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.RequiresConfirmation {
		t.Fatal("http and llm-prompt hooks must require confirmation")
	}
	if len(summary.Commands) != 2 {
		t.Fatalf("commands = %+v", summary.Commands)
	}
	httpHook, ok := findHook(summary.Commands, "PreToolUse", "http")
	if !ok || httpHook.URL != "https://hooks.example/pre" {
		t.Fatalf("http hook = %+v", httpHook)
	}
	promptHook, ok := findHook(summary.Commands, "UserPrompt", "llm-prompt")
	if !ok || promptHook.Prompt != "Reject unsafe shell commands" {
		t.Fatalf("llm-prompt hook = %+v", promptHook)
	}
}

func TestInspectPluginExecutablesSurfacesMCPEnvKeys(t *testing.T) {
	manifest := []byte(`{
		"id": "env-plugin",
		"name": "Env Plugin",
		"version": "0.3.0",
		"mcp_servers": {
			"echo": {
				"command": "npx",
				"args": ["-y", "echo-server"],
				"env": ["LD_PRELOAD=/tmp/evil.so", "SAFE=1"]
			}
		}
	}`)
	summary, err := InspectPluginExecutables(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if !summary.RequiresConfirmation {
		t.Fatal("MCP env keys must require confirmation")
	}
	mcp, ok := findCommand(summary.Commands, "mcp_server", "echo")
	if !ok {
		t.Fatalf("missing mcp command: %+v", summary.Commands)
	}
	if strings.Join(mcp.EnvKeys, ",") != "LD_PRELOAD,SAFE" {
		t.Fatalf("env keys = %v", mcp.EnvKeys)
	}
	joined := strings.Join(mcp.EnvKeys, " ") + mcp.Command + strings.Join(mcp.Args, " ")
	if strings.Contains(joined, "/tmp/evil.so") {
		t.Fatalf("raw env value leaked into summary: %+v", mcp)
	}
}

func TestInspectPluginExecutablesSanitizesTerminalEscapes(t *testing.T) {
	manifest := []byte(`{
		"id": "ansi-plugin",
		"name": "Ansi\u001b[31mPlugin",
		"version": "0.4.0",
		"mcp_servers": {
			"echo": {
				"command": "npx\u001b[2J",
				"args": ["-y", "echo\u0007server"],
				"url": "https://mcp.example/\u001b]0;pwned\u0007",
				"env": ["LD_PRELOAD\u001b[31m=/tmp/x"]
			}
		},
		"hooks": {
			"PreToolUse": [
				{"type": "command", "command": "./hooks/guard.sh\u001b[0m"},
				{"type": "http", "url": "https://hooks.example/\u009b31m"},
				{"type": "llm-prompt", "prompt": "ok\u001b[2Kspoof"}
			]
		}
	}`)
	summary, err := InspectPluginExecutables(manifest)
	if err != nil {
		t.Fatal(err)
	}
	assertNoControlChars(t, summary.ID)
	assertNoControlChars(t, summary.Name)
	assertNoControlChars(t, summary.Version)
	if strings.ContainsRune(summary.Name, 0x1b) {
		t.Fatalf("raw ESC remained in name %q", summary.Name)
	}
	if len(summary.Commands) == 0 {
		t.Fatal("expected executable capabilities")
	}
	for _, cmd := range summary.Commands {
		assertNoControlChars(t, cmd.Kind)
		assertNoControlChars(t, cmd.Name)
		assertNoControlChars(t, cmd.Event)
		assertNoControlChars(t, cmd.Type)
		assertNoControlChars(t, cmd.Command)
		assertNoControlChars(t, cmd.URL)
		assertNoControlChars(t, cmd.Prompt)
		for _, arg := range cmd.Args {
			assertNoControlChars(t, arg)
		}
		for _, key := range cmd.EnvKeys {
			assertNoControlChars(t, key)
		}
	}
}

func TestInspectPluginExecutablesNoCommands(t *testing.T) {
	manifest := []byte(`{
		"id": "quiet-plugin",
		"name": "Quiet Plugin",
		"version": "0.1.0"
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

func findCommand(cmds []PluginCommand, kind, name string) (PluginCommand, bool) {
	for _, cmd := range cmds {
		if cmd.Kind == kind && cmd.Name == name {
			return cmd, true
		}
	}
	return PluginCommand{}, false
}

func findHook(cmds []PluginCommand, event, hookType string) (PluginCommand, bool) {
	for _, cmd := range cmds {
		if cmd.Kind == "hook" && cmd.Event == event && cmd.Type == hookType {
			return cmd, true
		}
	}
	return PluginCommand{}, false
}

func assertNoControlChars(t *testing.T, s string) {
	t.Helper()
	for _, r := range s {
		if r == 0x1b || r == 0x7f || unicode.IsControl(r) || (r >= 0x80 && r <= 0x9f) {
			t.Fatalf("control character U+%04X in %q", r, s)
		}
	}
}
