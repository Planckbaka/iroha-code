package tui

import (
	"fmt"
	"strings"

	"github.com/Planckbaka/iroha-code/pkg/config"
)

// handleModelCommand lists or switches the runner model for this process.
// The switch keeps the current provider, key, base URL, and API format.
// It does not write ~/.iroha.json.
func (a *App) handleModelCommand(args []string) string {
	if a.runner == nil {
		return StyleToolError.Render("[error] No model runner is available in this session")
	}
	snap := a.runner.SessionModel()
	if len(args) == 0 {
		return formatModelStatus(string(snap.Provider), snap.Name, string(snap.APIFormat))
	}
	if len(args) != 1 {
		return StyleToolError.Render("[error] Usage: /model   or   /model <model-name>")
	}
	if snap.Provider == "" {
		return StyleToolError.Render("[error] No provider is configured for this session")
	}
	next := args[0]
	if err := a.runner.SwitchModel(snap.Provider, next, snap.APIKey, snap.BaseURL, snap.APIFormat); err != nil {
		return StyleToolError.Render(fmt.Sprintf("[error] %v", err))
	}
	return StyleToolSuccess.Render(fmt.Sprintf("Session model switched to %s (%s). ~/.iroha.json was not changed.", next, snap.Provider))
}

func formatModelStatus(provider, modelName, apiFormat string) string {
	var sb strings.Builder
	sb.WriteString(StyleKeyActive.Render("Session model") + "\n")
	if provider == "" {
		provider = "(none)"
	}
	if modelName == "" {
		modelName = "(none)"
	}
	fmt.Fprintf(&sb, "  provider  %s\n", provider)
	fmt.Fprintf(&sb, "  model     %s\n", modelName)
	if apiFormat != "" {
		fmt.Fprintf(&sb, "  api       %s\n", apiFormat)
	}
	sb.WriteString("\nExamples for this provider. /model also accepts any other name that provider supports:\n")
	suggestions := config.SuggestedModels(provider)
	if len(suggestions) == 0 {
		sb.WriteString("  (none listed)\n")
	}
	for _, name := range suggestions {
		fmt.Fprintf(&sb, "  /model %s\n", name)
	}
	sb.WriteString("\nThe switch applies to this session only and does not rewrite ~/.iroha.json.\n")
	return sb.String()
}
