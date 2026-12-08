package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Planckbaka/iroha-code/pkg/agent"
	"github.com/Planckbaka/iroha-code/pkg/llm"
)

func TestSlashModelListsAndSwitchesSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cr, err := agent.NewTestRunner()
	if err != nil {
		t.Fatalf("NewTestRunner: %v", err)
	}
	cr.Provider = llm.ProviderOpenAI
	cr.APIKey = "sk-session"
	cr.BaseURL = "http://api.example.test/v1"
	cr.APIFormat = llm.APIFormatOpenAI

	app := NewApp(cr, "model-session", false, "")
	app.state = statePrompt

	if app.handleRawSlashCommand("/model") {
		t.Fatal("/model list should not exit the TUI")
	}
	listed := historyText(app)
	if strings.Contains(listed, "Unknown command") {
		t.Fatalf("/model is not handled:\n%s", listed)
	}
	if !strings.Contains(listed, "test-model") {
		t.Fatalf("list should show the active session model:\n%s", listed)
	}
	if !strings.Contains(listed, "gpt-4o-mini") {
		t.Fatalf("list should include a suggested model for the current provider:\n%s", listed)
	}
	if !strings.Contains(strings.ToLower(listed), "session") {
		t.Fatalf("list should say the switch is for this session:\n%s", listed)
	}

	if app.handleRawSlashCommand("/model gpt-4o-mini") {
		t.Fatal("/model switch should not exit the TUI")
	}
	if cr.ActiveModelName != "gpt-4o-mini" {
		t.Fatalf("ActiveModelName = %q", cr.ActiveModelName)
	}
	if cr.ModelName() != "gpt-4o-mini" {
		t.Fatalf("ModelName() = %q", cr.ModelName())
	}
	if cr.Provider != llm.ProviderOpenAI || cr.APIKey != "sk-session" || cr.BaseURL != "http://api.example.test/v1" || cr.APIFormat != llm.APIFormatOpenAI {
		t.Fatalf("switch changed session credentials: provider=%s key=%s url=%s format=%s", cr.Provider, cr.APIKey, cr.BaseURL, cr.APIFormat)
	}
	switched := historyText(app)
	if strings.Contains(switched, "Unknown command") {
		t.Fatalf("switch was not handled:\n%s", switched)
	}

	if app.handleRawSlashCommand("/model other-model extra") {
		t.Fatal("bad usage should not exit the TUI")
	}
	if cr.ActiveModelName != "gpt-4o-mini" {
		t.Fatalf("bad usage changed the model to %q", cr.ActiveModelName)
	}

	if _, err := os.Stat(filepath.Join(home, ".iroha.json")); !os.IsNotExist(err) {
		t.Fatalf("/model rewrote ~/.iroha.json: %v", err)
	}
}

func TestSlashModelWithoutRunner(t *testing.T) {
	app := NewApp(nil, "model-session", false, "")
	app.state = statePrompt
	if app.handleRawSlashCommand("/model") {
		t.Fatal("/model without a runner should not exit")
	}
	text := historyText(app)
	if !strings.Contains(strings.ToLower(text), "runner") {
		t.Fatalf("expected an error that names the runner, got:\n%s", text)
	}
}

func TestModelCommandIsInHelp(t *testing.T) {
	found := false
	for _, cmd := range AllSlashCommands {
		if cmd.Command == "/model" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("AllSlashCommands missing /model")
	}
	help := RenderHelpDashboard()
	if !strings.Contains(help, "/model") {
		t.Fatal("/help does not list /model")
	}
}

func historyText(app *App) string {
	return strings.Join(app.history.Render(120, 10000), "\n")
}
