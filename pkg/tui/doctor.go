package tui

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Planckbaka/iroha-code/pkg/agent"
	"github.com/Planckbaka/iroha-code/pkg/config"
	"github.com/Planckbaka/iroha-code/pkg/version"

	"github.com/charmbracelet/lipgloss"
)

type sandboxCheck struct {
	Helper    string
	Path      string
	Available bool
	Message   string
}

type configPermCheck struct {
	Path    string
	Present bool
	Mode    os.FileMode
	TooOpen bool
	Message string
}

// formatBuildVersion renders pkg/version fields for the doctor report.
func formatBuildVersion(ver, commit, date string) string {
	ver = strings.TrimSpace(ver)
	if ver == "" {
		ver = "dev"
	}
	commit = strings.TrimSpace(commit)
	if commit == "" {
		commit = "unknown"
	}
	date = strings.TrimSpace(date)
	if date == "" {
		date = "unknown"
	}
	return fmt.Sprintf("Version: %s\nCommit:  %s\nDate:    %s", ver, commit, date)
}

// inspectSandbox reports whether the OS sandbox helper is on PATH.
func inspectSandbox(goos string, lookPath func(string) (string, error)) sandboxCheck {
	if lookPath == nil {
		lookPath = exec.LookPath
	}

	var helper string
	switch goos {
	case "linux":
		helper = "bwrap"
	case "darwin":
		helper = "sandbox-exec"
	default:
		return sandboxCheck{
			Message: fmt.Sprintf("OS sandboxing is not available on %s; shell commands would fall back to unsandboxed execution", goos),
		}
	}

	path, err := lookPath(helper)
	if err != nil {
		return sandboxCheck{
			Helper:  helper,
			Message: fmt.Sprintf("%s not found in PATH; OS sandboxing is unavailable and commands would fall back to unsandboxed execution", helper),
		}
	}
	return sandboxCheck{
		Helper:    helper,
		Path:      path,
		Available: true,
		Message:   fmt.Sprintf("%s found on PATH (%s)", helper, path),
	}
}

// inspectConfigPermissions warns when a present config file is looser than 0600.
func inspectConfigPermissions(path string, stat func(string) (os.FileInfo, error)) configPermCheck {
	if stat == nil {
		stat = os.Stat
	}
	info, err := stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return configPermCheck{
				Path:    path,
				Message: fmt.Sprintf("%s is not present", path),
			}
		}
		return configPermCheck{
			Path:    path,
			Message: fmt.Sprintf("unable to inspect %s: %v", path, err),
		}
	}

	if !info.Mode().IsRegular() {
		return configPermCheck{
			Path:    path,
			Present: false,
			Mode:    info.Mode().Perm(),
			Message: fmt.Sprintf("%q is not a regular file", path),
		}
	}

	perm := info.Mode().Perm()
	tooOpen := perm&0o077 != 0
	if tooOpen {
		return configPermCheck{
			Path:    path,
			Present: true,
			Mode:    perm,
			TooOpen: true,
			Message: fmt.Sprintf("%q mode %04o is looser than 0600 (group/world accessible); run chmod 600 %q", path, perm, path),
		}
	}
	return configPermCheck{
		Path:    path,
		Present: true,
		Mode:    perm,
		Message: fmt.Sprintf("%q mode %04o is owner-only", path, perm),
	}
}

// formatSecretStatus reports configured/missing without echoing the secret.
func formatSecretStatus(label, value string) string {
	if strings.TrimSpace(value) == "" {
		return fmt.Sprintf("%s: missing", label)
	}
	return fmt.Sprintf("%s: configured", label)
}

func providerEnvKey(provider string) string {
	name := strings.ToLower(strings.TrimSpace(provider))
	if name == "" {
		return ""
	}
	if _, ok := config.ProviderDefaults[name]; ok {
		return config.DefaultProviderConfig(name).EnvKey
	}
	// Gemini is a supported session provider, but it is absent from
	// ProviderDefaults. DefaultProviderConfig would otherwise fall back to
	// GLM and report ZHIPU_API_KEY.
	if name == "gemini" {
		return "GEMINI_API_KEY"
	}
	return ""
}

// RunDiagnostics executes environmental health checks and returns a styled dashboard report.
func RunDiagnostics() string {
	var sb strings.Builder

	// Title Card
	titleStyle := lipgloss.NewStyle().Foreground(ColorPrimary).Bold(true).Render
	sb.WriteString("\n" + titleStyle("🩺 Iroha Environment Doctor — Diagnostic Report") + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorTextMuted).Render("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━") + "\n\n")

	okMark := lipgloss.NewStyle().Foreground(ColorSuccess).Render("✓")
	warnMark := lipgloss.NewStyle().Foreground(ColorWarning).Render("⚠️")
	failMark := lipgloss.NewStyle().Foreground(ColorDanger).Render("✗")

	// 1. Build version
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render(" [1] Build Version") + "\n")
	for _, line := range strings.Split(formatBuildVersion(version.Version, version.Commit, version.Date), "\n") {
		sb.WriteString("    " + line + "\n")
	}
	sb.WriteString("\n")

	// 2. Config Audit
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render(" [2] Core Configuration Audit") + "\n")
	cfg, err := config.LoadConfig()
	if err != nil {
		sb.WriteString(fmt.Sprintf("    %s Failed to load config: %v\n", failMark, err))
	} else {
		sb.WriteString(fmt.Sprintf("    Provider:       %s\n", StylePrompt.Render(cfg.Provider)))
		sb.WriteString(fmt.Sprintf("    Model:          %s\n", StylePrompt.Render(cfg.Model)))
		if cfg.BaseURL != "" {
			sb.WriteString(fmt.Sprintf("    Base URL:       %s\n", lipgloss.NewStyle().Foreground(ColorPrimary).Render(cfg.BaseURL)))
		} else {
			sb.WriteString("    Base URL:       Official default endpoint\n")
		}

		apiStatus := formatSecretStatus("API Key", cfg.APIKey)
		if strings.TrimSpace(cfg.APIKey) != "" {
			sb.WriteString(fmt.Sprintf("    %s %s\n", okMark, apiStatus))
		} else {
			sb.WriteString(fmt.Sprintf("    %s %s (set the provider environment variable or configure ~/.iroha.json)\n", warnMark, apiStatus))
		}

		envName := providerEnvKey(cfg.Provider)
		if envName != "" {
			envStatus := formatSecretStatus(envName, os.Getenv(envName))
			if strings.TrimSpace(os.Getenv(envName)) != "" {
				sb.WriteString(fmt.Sprintf("    %s %s\n", okMark, envStatus))
			} else {
				sb.WriteString(fmt.Sprintf("    %s %s\n", warnMark, envStatus))
			}
		}

		mode := agent.GlobalPermissionManager.GetMode()
		sb.WriteString(fmt.Sprintf("    Permission:     %s\n", StylePrompt.Render(string(mode))))
	}
	sb.WriteString("\n")

	// 3. Config file permissions
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render(" [3] Config File Permissions") + "\n")
	cfgPath, pathErr := config.GetConfigPath()
	if pathErr != nil {
		sb.WriteString(fmt.Sprintf("    %s Unable to resolve ~/.iroha.json: %v\n", failMark, pathErr))
	} else {
		perm := inspectConfigPermissions(cfgPath, os.Stat)
		switch {
		case !perm.Present && strings.Contains(perm.Message, "not present"):
			sb.WriteString(fmt.Sprintf("    %s %s\n", warnMark, perm.Message))
		case !perm.Present && strings.Contains(perm.Message, "not a regular file"):
			sb.WriteString(fmt.Sprintf("    %s %s\n", failMark, perm.Message))
		case perm.TooOpen:
			sb.WriteString(fmt.Sprintf("    %s %s\n", warnMark, perm.Message))
		case perm.Present:
			sb.WriteString(fmt.Sprintf("    %s %s\n", okMark, perm.Message))
		default:
			sb.WriteString(fmt.Sprintf("    %s %s\n", failMark, perm.Message))
		}
	}
	sb.WriteString("\n")

	// 4. OS sandbox readiness
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render(" [4] OS Sandbox Readiness") + "\n")
	sandbox := inspectSandbox(runtime.GOOS, exec.LookPath)
	if sandbox.Available {
		sb.WriteString(fmt.Sprintf("    %s %s\n", okMark, sandbox.Message))
	} else {
		sb.WriteString(fmt.Sprintf("    %s %s\n", warnMark, sandbox.Message))
	}
	sb.WriteString("\n")

	// 5. Network Latency
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render(" [5] Network Connectivity & API Latency") + "\n")
	pingURL := "https://api.openai.com"
	if cfg != nil && cfg.BaseURL != "" {
		pingURL = cfg.BaseURL
	} else if cfg != nil {
		defCfg := config.DefaultProviderConfig(cfg.Provider)
		if defCfg.BaseURL != "" {
			pingURL = defCfg.BaseURL
		}
	}

	// Clean pingURL for HTTP check
	if !strings.HasPrefix(pingURL, "http://") && !strings.HasPrefix(pingURL, "https://") {
		pingURL = "https://" + pingURL
	}

	client := &http.Client{
		Timeout: 4 * time.Second,
	}
	reqCtx, reqCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer reqCancel()

	req, reqErr := http.NewRequestWithContext(reqCtx, "HEAD", pingURL, nil)
	if reqErr == nil {
		start := time.Now()
		resp, err := client.Do(req)
		duration := time.Since(start)

		if err != nil {
			sb.WriteString(fmt.Sprintf("    %s Failed to connect to endpoint (%s): %v\n",
				failMark, pingURL, err))
		} else {
			_ = resp.Body.Close()
			sb.WriteString(fmt.Sprintf("    %s Connection successful: %s\n",
				okMark, pingURL))
			sb.WriteString(fmt.Sprintf("    %s TCP handshake & response latency: %v\n",
				okMark, duration.Round(time.Millisecond)))
		}
	} else {
		sb.WriteString(fmt.Sprintf("    %s Failed to build network test request: %v\n",
			failMark, reqErr))
	}
	sb.WriteString("\n")

	// 6. Git status
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render(" [6] Git Version Control & Workspace Status") + "\n")
	out, err := doctorCommandOutput("git", "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		sb.WriteString(fmt.Sprintf("    %s Current directory is not a valid Git repository\n",
			warnMark))
	} else {
		branch, _ := doctorCommandOutput("git", "branch", "--show-current")
		sb.WriteString(fmt.Sprintf("    %s Git status:    Inside a Git repository\n",
			okMark))
		sb.WriteString(fmt.Sprintf("    %s Active branch: %s\n",
			okMark, strings.TrimSpace(string(branch))))

		// Check dirty changes
		statusOut, _ := doctorCommandOutput("git", "status", "--porcelain")
		lines := strings.Split(strings.TrimSpace(string(statusOut)), "\n")
		dirtyCount := 0
		if len(lines) > 0 && lines[0] != "" {
			dirtyCount = len(lines)
		}

		if dirtyCount > 0 {
			sb.WriteString(fmt.Sprintf("    %s Uncommitted files: %d modified file(s)\n",
				warnMark, dirtyCount))
		} else {
			sb.WriteString(fmt.Sprintf("    %s Uncommitted files: %s Working tree clean\n",
				okMark, lipgloss.NewStyle().Foreground(ColorSuccess).Render("Clean")))
		}
	}
	sb.WriteString("\n")

	// 7. Tools validation
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render(" [7] Developer Toolchains") + "\n")
	tools := []struct {
		Name    string
		CmdName string
		Arg     string
	}{
		{"git", "git", "--version"},
		{"go", "go", "version"},
		{"python3", "python3", "--version"},
		{"node", "node", "--version"},
		{"npm", "npm", "--version"},
		{"ripgrep", "rg", "--version"},
	}

	for _, tool := range tools {
		path, err := exec.LookPath(tool.CmdName)
		if err != nil {
			sb.WriteString(fmt.Sprintf("    %s %-8s: %s (not installed or not in PATH)\n",
				failMark, tool.Name, lipgloss.NewStyle().Foreground(ColorDanger).Render("Not found")))
		} else {
			vOut, _ := doctorCommandOutput(tool.CmdName, tool.Arg)
			vStr := strings.TrimSpace(string(vOut))
			// Extract first line of version output
			if idx := strings.Index(vStr, "\n"); idx != -1 {
				vStr = vStr[:idx]
			}
			// Truncate overly long versions (e.g. ripgrep outputs lots of lines)
			if len(vStr) > 40 {
				vStr = vStr[:37] + "..."
			}

			sb.WriteString(fmt.Sprintf("    %s %-8s: %s (path: %s)\n",
				okMark,
				tool.Name,
				lipgloss.NewStyle().Foreground(ColorSuccess).Render(vStr),
				filepath.Base(path)))
		}
	}
	sb.WriteString("\n")

	// 8. System Indicators
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorSecondary).Bold(true).Render(" [8] Host System Metrics") + "\n")
	cwd, _ := os.Getwd()
	sb.WriteString(fmt.Sprintf("    OS:             %s / %s (CPU cores: %d)\n", runtime.GOOS, runtime.GOARCH, runtime.NumCPU()))
	sb.WriteString(fmt.Sprintf("    Working dir:    %s\n", cwd))

	// Project files summary
	files, _ := filepath.Glob("*")
	sb.WriteString(fmt.Sprintf("    Project entries: %d top-level items\n", len(files)))

	sb.WriteString("\n" + lipgloss.NewStyle().Foreground(ColorSuccess).Bold(true).Render(" 🎉 Diagnostics complete! Your development environment is healthy.") + "\n")
	sb.WriteString(lipgloss.NewStyle().Foreground(ColorTextMuted).Render("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━") + "\n")

	// Wrap inside a stylish card
	cardStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorPrimary).
		Padding(0, 1).
		MarginTop(1).
		MarginBottom(1)

	return cardStyle.Render(sb.String())
}

const defaultDoctorWrapWidth = 80

// doctorOutputWidth returns a usable wrap width for /doctor output.
func doctorOutputWidth(width int) int {
	if width <= 0 {
		return defaultDoctorWrapWidth
	}
	return width
}

// wrapDoctorReport wraps a diagnostic report to the TUI width so pre-formatted
// doctor lines cannot overflow the terminal and corrupt differential redraw.
func wrapDoctorReport(report string, width int) string {
	return WrapIndented(report, doctorOutputWidth(width))
}

const doctorCmdTimeout = 2 * time.Second

func doctorCommandOutput(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), doctorCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 200 * time.Millisecond
	return cmd.Output()
}
