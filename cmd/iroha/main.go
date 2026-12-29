package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/Planckbaka/iroha-code/pkg/agent"
	"github.com/Planckbaka/iroha-code/pkg/config"
	"github.com/Planckbaka/iroha-code/pkg/llm"
	"github.com/Planckbaka/iroha-code/pkg/marketplace"
	"github.com/Planckbaka/iroha-code/pkg/tui"
	"github.com/Planckbaka/iroha-code/pkg/update"
	"github.com/Planckbaka/iroha-code/pkg/version"

	"github.com/google/uuid"
)

func main() {
	args := os.Args[1:]
	if isMarketplaceCommand(args) {
		os.Exit(marketplace.Run(args[1:], os.Stdout, os.Stderr))
	}
	if isVersionCommand(args) {
		if len(args) != 1 {
			fmt.Fprintf(os.Stderr, "usage: iroha version\n")
			os.Exit(2)
		}
		fmt.Println(version.String())
		os.Exit(0)
	}
	if isUpdateCommand(args) {
		os.Exit(runUpdate(args[1:]))
	}

	cfg, err := parseCLI(args, os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "\x1b[31m[Error] %v\x1b[0m\n", err)
		os.Exit(1)
	}
	if cfg.ShowVersion {
		fmt.Println(version.String())
		os.Exit(0)
	}
	os.Exit(run(cfg))
}

func runUpdate(args []string) int {
	checkOnly, err := update.ParseArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\x1b[31m[Error] %v\x1b[0m\n", err)
		return 2
	}
	target, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "\x1b[31m[Error] %v\x1b[0m\n", err)
		return 1
	}
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	err = update.Run(context.Background(), update.Options{
		CurrentVersion: version.Version,
		GOOS:           runtime.GOOS,
		GOARCH:         runtime.GOARCH,
		TargetPath:     target,
		CheckOnly:      checkOnly,
		Stdout:         os.Stdout,
		Stderr:         os.Stderr,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "\x1b[31m[Error] %v\x1b[0m\n", err)
		return 1
	}
	return 0
}

func run(cfg cliConfig) int {
	applyCLIRuntime(cfg)

	// Teammate mode: run as a child process connecting to parent via IPC.
	if cfg.Teammate != "" {
		if cfg.Socket == "" {
			fmt.Fprintf(os.Stderr, "\x1b[31m[Error] --socket is required when --teammate is set\x1b[0m\n")
			return 1
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		fmt.Printf("\x1b[36mStarting in teammate mode: %s (socket: %s)\x1b[0m\n", cfg.Teammate, cfg.Socket)

		if err := agent.RunTeammateMode(ctx, cfg.Teammate, cfg.Socket, nil); err != nil {
			fmt.Fprintf(os.Stderr, "\x1b[31m[Teammate error] %v\x1b[0m\n", err)
			return 1
		}
		return 0
	}

	status := os.Stdout
	if cfg.Print {
		status = os.Stderr
	}

	loaded, err := config.LoadConfig()
	if err != nil {
		if errors.Is(err, config.ErrNoConfigFile) {
			loaded = &config.Config{}
		} else {
			fmt.Fprintf(os.Stderr, "\x1b[31m[Config load failed] %v\x1b[0m\n", err)
			return 1
		}
	}

	finalProvider, finalModel, finalAPIKey, finalBaseURL, finalAPIFormat, needWizard := resolveRuntimeConfig(cfg, loaded)

	if cfg.Print && (needWizard || finalAPIKey == "") {
		fmt.Fprintf(os.Stderr, "\x1b[31m[Error] print mode needs a provider and API key via flags, environment, or ~/.iroha.json. It does not open the setup wizard.\x1b[0m\n")
		return 1
	}

	if needWizard || finalAPIKey == "" {
		if finalAPIKey == "" {
			fmt.Printf("\n\x1b[33mProvider '%s' detected but no API Key provided.\x1b[0m\n", finalProvider)
			fmt.Println("  Launching interactive setup wizard...")
		}
		newCfg, err := config.RunConfigWizard()
		if err != nil {
			fmt.Fprintf(os.Stderr, "\x1b[31m[Configuration failed] %v\x1b[0m\n", err)
			return 1
		}
		finalProvider = newCfg.Provider
		finalModel = newCfg.Model
		finalAPIKey = newCfg.APIKey
		finalBaseURL = newCfg.BaseURL
		finalAPIFormat = newCfg.APIFormat
	}

	apiFormat := llm.APIFormatOpenAI
	if finalAPIFormat == "anthropic" {
		apiFormat = llm.APIFormatAnthropic
	}

	fmt.Fprintf(status, "\x1b[36mInitializing go-claude CLI Agent (Provider: %s, Model: %s, API: %s)...\x1b[0m\n", finalProvider, finalModel, apiFormat)

	runner, err := agent.NewCustomRunner(llm.ProviderType(finalProvider), finalModel, finalAPIKey, finalBaseURL, apiFormat)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\x1b[31m[Initialization failed] %v\x1b[0m\n", err)
		return 1
	}

	choice, err := resolveSession(context.Background(), agent.GlobalSessionService, cfg, status, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\x1b[31m[Session error] %v\x1b[0m\n", err)
		return 1
	}
	sessionID := choice.ID
	if sessionID == "" && !choice.Picker {
		sessionID = uuid.New().String()
	}

	initialMode := permissionMode(cfg)

	if cfg.Print {
		return runPrint(runner, cfg, sessionID, initialMode)
	}

	if err := tui.RunApp(runner, sessionID, choice.Picker, initialMode, cfg.Prompt); err != nil {
		fmt.Fprintf(os.Stderr, "\x1b[31m[TUI runtime error] %v\x1b[0m\n", err)
		return 1
	}
	return 0
}

// resolveRuntimeConfig applies flags > env > config file > provider defaults.
// needWizard is true when the interactive setup wizard must run.
func resolveRuntimeConfig(cfg cliConfig, loaded *config.Config) (provider, model, apiKey, baseURL, apiFormat string, needWizard bool) {
	if loaded == nil {
		loaded = &config.Config{}
	}
	needWizard = cfg.ForceConfig

	if cfg.Set["provider"] {
		provider = cfg.Provider
	} else if loaded.Provider != "" {
		provider = loaded.Provider
	} else {
		needWizard = true
	}

	if cfg.Set["model"] {
		model = cfg.Model
	} else if loaded.Model != "" {
		model = loaded.Model
	} else {
		model = config.DefaultProviderConfig(provider).Model
	}

	if cfg.Set["baseurl"] {
		baseURL = cfg.BaseURL
	} else if loaded.BaseURL != "" {
		baseURL = loaded.BaseURL
	} else {
		baseURL = config.DefaultProviderConfig(provider).BaseURL
	}

	if cfg.Set["apikey"] {
		apiKey = cfg.APIKey
	} else {
		defCfg := config.DefaultProviderConfig(provider)
		envKey := os.Getenv(defCfg.EnvKey)
		if envKey != "" {
			apiKey = envKey
		} else if loaded.APIKey != "" {
			apiKey = loaded.APIKey
		}
	}

	if cfg.Set["api-format"] {
		apiFormat = cfg.APIFormat
	} else if loaded.APIFormat != "" {
		apiFormat = loaded.APIFormat
	}
	return provider, model, apiKey, baseURL, apiFormat, needWizard
}

// applyCLIRuntime applies process-wide CLI options before agent, TUI, or
// headless execution. --strict-sandbox turns on fail-closed OS sandboxing.
func applyCLIRuntime(cfg cliConfig) {
	if cfg.StrictSandbox {
		agent.SetSandboxStrict(true)
	}
}

// headlessRequestFromCLI maps print-mode flags onto a HeadlessRequest.
// Timeout and MaxTurns default to zero, which keeps the unbounded run.
func headlessRequestFromCLI(cfg cliConfig, sessionID string, stderr io.Writer) agent.HeadlessRequest {
	return agent.HeadlessRequest{
		Prompt:    cfg.Prompt,
		SessionID: sessionID,
		UserID:    agent.DefaultUserID,
		Stderr:    stderr,
		Timeout:   cfg.Timeout,
		MaxTurns:  cfg.MaxTurns,
	}
}

func runPrint(runner *agent.CustomRunner, cfg cliConfig, sessionID string, initialMode agent.PermissionMode) int {
	if initialMode != "" {
		if err := agent.GlobalPermissionManager.SetMode(initialMode); err != nil {
			fmt.Fprintf(os.Stderr, "\x1b[31m[Error] %v\x1b[0m\n", err)
			return 1
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	res, runErr := agent.RunHeadless(ctx, runner, headlessRequestFromCLI(cfg, sessionID, os.Stderr))
	if res.SessionID == "" {
		res.SessionID = sessionID
	}
	fmt.Fprintf(os.Stderr, "session: %s\n", res.SessionID)

	if err := writeHeadlessResult(os.Stdout, cfg.OutputFormat, res); err != nil {
		fmt.Fprintf(os.Stderr, "\x1b[31m[Error] %v\x1b[0m\n", err)
		return 1
	}
	if runErr != nil || res.IsError {
		if res.Error != "" {
			fmt.Fprintf(os.Stderr, "\x1b[31m[Error] %s\x1b[0m\n", res.Error)
		}
		return 1
	}
	return 0
}
