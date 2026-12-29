package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Planckbaka/iroha-code/pkg/agent"
	"github.com/Planckbaka/iroha-code/pkg/marketplace"

	"github.com/google/uuid"
)

// cliConfig is the parsed iroha command line.
// Print is headless mode (--print / -P). Plan is permission plan mode
// (--plan / -p) and is unrelated to print.
type cliConfig struct {
	Provider      string
	Model         string
	APIKey        string
	BaseURL       string
	APIFormat     string
	Teammate      string
	Socket        string
	ForceConfig   bool
	Resume        bool
	Last          bool
	Session       string
	Fork          string
	Yes           bool
	Plan          bool
	DefaultMode   bool
	Print         bool
	OutputFormat  string
	ShowVersion   bool
	StrictSandbox bool
	Timeout       time.Duration
	MaxTurns      int
	Prompt        string
	Set           map[string]bool
}

type sessionChoice struct {
	ID     string
	Picker bool
}

// sessionCatalog is the slice of the session store the CLI needs to resume.
type sessionCatalog interface {
	ListSavedSessions() ([]agent.SessionMetadata, error)
	ForkSession(ctx context.Context, originalID, newID string) error
}

// isMarketplaceCommand reports the registry subcommand. It is handled before
// flag parsing so `iroha marketplace ...` is not a prompt, and so -P/--print
// and -p/--plan keep their own meanings.
func isMarketplaceCommand(args []string) bool {
	return len(args) > 0 && args[0] == "marketplace"
}

// isVersionCommand reports `iroha version`. A prompt that happens to be the
// word version, including `iroha --print version`, is not this command.
func isVersionCommand(args []string) bool {
	return len(args) > 0 && args[0] == "version"
}

// isUpdateCommand reports `iroha update`. A prompt that happens to be the
// word update, including `iroha --print update`, is not this command.
func isUpdateCommand(args []string) bool {
	return len(args) > 0 && args[0] == "update"
}

func parseCLI(args []string, usageOut io.Writer) (cliConfig, error) {
	if usageOut == nil {
		usageOut = io.Discard
	}
	fs := flag.NewFlagSet("iroha", flag.ContinueOnError)
	fs.SetOutput(usageOut)
	fs.Usage = func() { writeUsage(fs) }

	provider := fs.String("provider", "", "LLM provider: gemini, claude, openai, glm, deepseek, kimi, siliconflow")
	model := fs.String("model", "", "Model name (e.g. gemini-2.5-flash, glm-4, gpt-4o)")
	apiKey := fs.String("apikey", "", "LLM API Key")
	baseURL := fs.String("baseurl", "", "Custom API Base URL (e.g. https://api.openai.com/v1)")
	apiFormat := fs.String("api-format", "", "API format: openai (default) or anthropic")
	teammate := fs.String("teammate", "", "Run as a teammate agent (internal mode)")
	socket := fs.String("socket", "", "Unix socket path for IPC")
	forceConfig := fs.Bool("config", false, "Force launch interactive setup wizard")
	resume := fs.Bool("resume", false, "Open TUI interactive session history picker")
	last := fs.Bool("last", false, "Resume the most recent saved session")
	sessionID := fs.String("session", "", "Resume a specific session ID")
	forkID := fs.String("fork", "", "Fork a historical session as a new branch")
	yes := fs.Bool("yes", false, "Skip interactive permission confirmation, run in auto mode")
	yShort := fs.Bool("y", false, "Skip interactive permission confirmation, run in auto mode (shorthand)")
	plan := fs.Bool("plan", false, "Run in plan (read-only) permission mode")
	pShort := fs.Bool("p", false, "Run in plan (read-only) permission mode (shorthand). Not print mode")
	defaultMode := fs.Bool("default", false, "Run in default (ask) permission mode")
	dShort := fs.Bool("d", false, "Run in default (ask) permission mode (shorthand)")
	printMode := fs.Bool("print", false, "Run one prompt without the TUI and write the result to stdout")
	printShort := fs.Bool("P", false, "Same as --print (headless). Not -p plan mode")
	outputFormat := fs.String("output-format", "text", "Headless stdout format with --print: text or json")
	showVersion := fs.Bool("version", false, "Print the build version and exit")
	strictSandbox := fs.Bool("strict-sandbox", false, "Fail closed for shell tool execution when the OS sandbox helper is missing; does not yet sandbox MCP servers, LSP servers, or external hooks")
	timeout := fs.Duration("timeout", 0, "Headless run timeout with --print (0 means no timeout)")
	maxTurns := fs.Int("max-turns", 0, "Headless max model turns with --print (0 means unlimited)")

	if err := fs.Parse(args); err != nil {
		return cliConfig{}, err
	}

	set := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		set[f.Name] = true
	})

	format, err := normalizeOutputFormat(*outputFormat)
	if err != nil {
		return cliConfig{}, err
	}

	cfg := cliConfig{
		Provider:      *provider,
		Model:         *model,
		APIKey:        *apiKey,
		BaseURL:       *baseURL,
		APIFormat:     *apiFormat,
		Teammate:      *teammate,
		Socket:        *socket,
		ForceConfig:   *forceConfig,
		Resume:        *resume,
		Last:          *last,
		Session:       *sessionID,
		Fork:          *forkID,
		Yes:           *yes || *yShort,
		Plan:          *plan || *pShort,
		DefaultMode:   *defaultMode || *dShort,
		Print:         *printMode || *printShort,
		OutputFormat:  format,
		ShowVersion:   *showVersion,
		StrictSandbox: *strictSandbox,
		Timeout:       *timeout,
		MaxTurns:      *maxTurns,
		Prompt:        strings.Join(fs.Args(), " "),
		Set:           set,
	}
	if err := validateBudgetFlags(cfg); err != nil {
		return cliConfig{}, err
	}
	if cfg.ShowVersion {
		return cfg, nil
	}
	if err := validateCLI(cfg); err != nil {
		return cliConfig{}, err
	}
	return cfg, nil
}

func normalizeOutputFormat(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "text":
		return "text", nil
	case "json":
		return "json", nil
	default:
		return "", fmt.Errorf("invalid --output-format %q (want text or json)", value)
	}
}

func validateBudgetFlags(cfg cliConfig) error {
	if cfg.Timeout < 0 {
		return fmt.Errorf("invalid --timeout %s: duration must be >= 0", cfg.Timeout)
	}
	if cfg.MaxTurns < 0 {
		return fmt.Errorf("invalid --max-turns %d: value must be >= 0", cfg.MaxTurns)
	}
	return nil
}

func validateCLI(cfg cliConfig) error {
	if cfg.Set["output-format"] && !cfg.Print {
		return fmt.Errorf("--output-format requires --print or -P")
	}
	if cfg.Set["timeout"] && !cfg.Print {
		return fmt.Errorf("--timeout requires --print or -P")
	}
	if cfg.Set["max-turns"] && !cfg.Print {
		return fmt.Errorf("--max-turns requires --print or -P")
	}
	if !cfg.Print {
		return nil
	}
	if cfg.Teammate != "" {
		return fmt.Errorf("--print cannot be combined with --teammate")
	}
	if cfg.ForceConfig {
		return fmt.Errorf("--print cannot launch the setup wizard; pass --provider and an API key instead of --config")
	}
	if cfg.Resume {
		return fmt.Errorf("--resume opens the TUI session picker; with --print use --last or --session")
	}
	if strings.TrimSpace(cfg.Prompt) == "" {
		return fmt.Errorf("--print requires a prompt (iroha --print <prompt>)")
	}
	return nil
}

// permissionMode applies the same precedence as the interactive CLI:
// --yes/-y, then --plan/-p, then --default/-d. A bare prompt (including
// headless) uses default mode when no mode flag is set.
func permissionMode(cfg cliConfig) agent.PermissionMode {
	switch {
	case cfg.Yes:
		return agent.ModeAuto
	case cfg.Plan:
		return agent.ModePlan
	case cfg.DefaultMode:
		return agent.ModeDefault
	}
	if strings.TrimSpace(cfg.Prompt) != "" {
		return agent.ModeDefault
	}
	return ""
}

// resolveSession maps resume flags onto a session id.
// --resume stays a TUI picker. In print mode, --last and --session fail when
// the session cannot be found instead of silently starting a new one.
func resolveSession(ctx context.Context, cat sessionCatalog, cfg cliConfig, status io.Writer, newID func() string) (sessionChoice, error) {
	if status == nil {
		status = io.Discard
	}
	if newID == nil {
		newID = func() string { return uuid.New().String() }
	}

	if cfg.Resume {
		return sessionChoice{Picker: true}, nil
	}
	if cfg.Last {
		if cat == nil {
			return sessionChoice{}, fmt.Errorf("session store is not available")
		}
		list, err := cat.ListSavedSessions()
		if err != nil || len(list) == 0 {
			if cfg.Print {
				if err != nil {
					return sessionChoice{}, fmt.Errorf("list sessions: %w", err)
				}
				return sessionChoice{}, fmt.Errorf("no saved sessions to resume with --last")
			}
			fmt.Fprintln(status, "No active sessions found, starting a new session.")
			return sessionChoice{}, nil
		}
		fmt.Fprintf(status, "Auto-resuming most recent session: %s (title: %s)\n", list[0].ID, list[0].FirstPrompt)
		return sessionChoice{ID: list[0].ID}, nil
	}
	if cfg.Session != "" {
		if cfg.Print {
			if cat == nil {
				return sessionChoice{}, fmt.Errorf("session store is not available")
			}
			list, err := cat.ListSavedSessions()
			if err != nil {
				return sessionChoice{}, fmt.Errorf("list sessions: %w", err)
			}
			found := false
			for _, meta := range list {
				if meta.ID == cfg.Session {
					found = true
					break
				}
			}
			if !found {
				return sessionChoice{}, fmt.Errorf("session %q not found", cfg.Session)
			}
		}
		return sessionChoice{ID: cfg.Session}, nil
	}
	if cfg.Fork != "" {
		if cat == nil {
			return sessionChoice{}, fmt.Errorf("session store is not available")
		}
		id := newID()
		if err := cat.ForkSession(ctx, cfg.Fork, id); err != nil {
			return sessionChoice{}, fmt.Errorf("session fork failed: %w", err)
		}
		fmt.Fprintf(status, "Forked session %s into new branch: %s\n", cfg.Fork, id)
		return sessionChoice{ID: id}, nil
	}
	return sessionChoice{}, nil
}

func writeUsage(fs *flag.FlagSet) {
	out := fs.Output()
	fmt.Fprintf(out, `iroha — terminal coding agent

Usage:
  iroha [flags] [prompt]
  iroha --print [flags] <prompt>
  iroha -P --output-format json (--last | --session <id>) <prompt>
  iroha version
  iroha --version
  iroha update [--check]

--print / -P runs one prompt without the TUI and writes the agent result to stdout.
Status and errors go to stderr. -p / --plan is plan (read-only) permission mode;
it is not print mode.

iroha version and --version print the build version. Release builds embed the
git tag. A local go build or go install prints dev.

iroha update downloads the latest GitHub Release archive for this OS and CPU
(iroha_<version>_<os>_<arch>.tar.gz), checks checksums.txt, and replaces this
binary. iroha update --check prints the latest tag and does not download.
A source install can instead use:
  go install github.com/Planckbaka/iroha-code/cmd/iroha@latest

In the TUI, /model lists the session model and /model <name> switches it for
this session only. That does not rewrite ~/.iroha.json.

Headless resume (saved sessions, no picker):
  --last           most recent saved session
  --session <id>   session id
  --fork <id>      fork a session, then run the prompt on the copy
  --resume         TUI session picker only; not valid with --print

--output-format (requires --print):
  text    final assistant text (default)
  json    one JSON object on stdout

JSON fields: type ("result"), session_id, model, permission_mode
(default|plan|auto), result (assistant text after the last tool call),
is_error, error (omitted on success), tokens, cost_usd.

Headless execution budgets (require --print / -P):
  --timeout <duration>   stop the run after this duration (0 = no timeout)
  --max-turns <n>        stop after n model turns (0 = unlimited)
Negative --timeout or --max-turns values are rejected.

--strict-sandbox currently governs shell tool execution. It fails closed when
the OS sandbox helper (bwrap on Linux, sandbox-exec on macOS) is missing.
It does not yet sandbox MCP servers, LSP servers, or external hooks.
The default is false, which keeps the historical unsandboxed fallback.

In print mode, tool calls that still need approval are denied.
Use --yes / -y for auto mode, or --plan / -p for read-only mode.
A prompt that starts with '-' must follow -- : iroha --print -- -weird

Flags:
`)
	fs.PrintDefaults()
	fmt.Fprintln(out)
	fmt.Fprint(out, marketplace.UsageText())
}
