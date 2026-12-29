package marketplace

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"
)

// UsageText is the marketplace section printed by `iroha -h` and `iroha marketplace`.
func UsageText() string {
	return `Marketplace

  iroha marketplace list [--installed] [--kind skill|plugin] [--scope user|project] [--registry URL]
  iroha marketplace search <query> [--kind skill|plugin] [--registry URL]
  iroha marketplace install <id> [--scope user|project] [--registry URL] [-y|--yes]
  iroha marketplace uninstall <id> [--scope user|project]

These commands do not start the TUI and do not need an API key.

Registry resolution, first match wins:
  --registry, then $IROHA_MARKETPLACE_REGISTRY, then the "registry" field in
  ~/.iroha/marketplace.json, then
  ` + DefaultRegistryURL + `
That URL is marketplace/registry.json on the main branch of this repository.
The file lists entries. It does not count downloads or rank packages.

Install paths (created on install, removed on uninstall):
  user skill:     ~/.iroha/skills/<id>/
  user plugin:    ~/.iroha/plugins/<id>/
  project skill:  <project>/.iroha/skills/<id>/
  project plugin: <project>/.iroha/plugins/<id>/

The agent copies SKILL.md from those skill directories into the system prompt
on each turn. plugin.json manifests are loaded when the process starts.
/mcp reload does not rescan newly installed plugins. Uninstall deletes only
directories recorded in <root>/.iroha/marketplace/installed.json.
`
}

// ResolveRegistry picks a registry URL or path.
// explicit is the --registry flag. home is the directory that contains .iroha.
func ResolveRegistry(explicit, home string) (string, error) {
	if v := strings.TrimSpace(explicit); v != "" {
		return v, nil
	}
	if v := strings.TrimSpace(os.Getenv("IROHA_MARKETPLACE_REGISTRY")); v != "" {
		return v, nil
	}
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cannot determine home directory: %w", err)
		}
	}
	data, err := os.ReadFile(filepath.Join(home, ".iroha", "marketplace.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultRegistryURL, nil
		}
		return "", err
	}
	var cfg struct {
		Registry string `json:"registry"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", fmt.Errorf("parse marketplace.json: %w", err)
	}
	if strings.TrimSpace(cfg.Registry) == "" {
		return DefaultRegistryURL, nil
	}
	return cfg.Registry, nil
}

// Run executes a marketplace subcommand. args are the tokens after "marketplace".
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, UsageText())
		return 0
	}
	switch args[0] {
	case "list":
		return cmdList(args[1:], stdout, stderr)
	case "search":
		return cmdSearch(args[1:], stdout, stderr)
	case "install":
		return cmdInstall(args[1:], os.Stdin, stdout, stderr, stdinIsInteractive)
	case "uninstall":
		return cmdUninstall(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown marketplace command %q\n\n%s", args[0], UsageText())
		return 2
	}
}

func cmdList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	kind := fs.String("kind", "", "Filter to skill or plugin")
	installed := fs.Bool("installed", false, "List entries installed locally")
	registry := fs.String("registry", "", "Registry URL or registry.json path")
	scope := fs.String("scope", "", "user, project, or empty for both (with --installed)")
	if err := fs.Parse(normalizeArgs(args)); err != nil {
		return flagErr(err, stdout)
	}
	if err := checkKind(*kind); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	layout, err := currentLayout()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *installed {
		rows, err := ListInstalled(layout, *scope)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		for _, row := range rows {
			if *kind != "" && row.Kind != *kind {
				continue
			}
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\n", row.Kind, row.ID, row.Version, row.Scope, row.Path)
		}
		return 0
	}
	reg, err := openResolved(context.Background(), *registry, layout.Home)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, e := range reg.Search("", *kind) {
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", e.Kind, e.ID, e.Version, e.Name)
	}
	return 0
}

func cmdSearch(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(stderr)
	kind := fs.String("kind", "", "Filter to skill or plugin")
	registry := fs.String("registry", "", "Registry URL or registry.json path")
	if err := fs.Parse(normalizeArgs(args)); err != nil {
		return flagErr(err, stdout)
	}
	if err := checkKind(*kind); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "search requires one query")
		return 2
	}
	layout, err := currentLayout()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	reg, err := openResolved(context.Background(), *registry, layout.Home)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	for _, e := range reg.Search(fs.Arg(0), *kind) {
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", e.Kind, e.ID, e.Version, e.Name)
	}
	return 0
}

func cmdInstall(args []string, stdin io.Reader, stdout, stderr io.Writer, interactive func() bool) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(stderr)
	scope := fs.String("scope", ScopeUser, "user or project")
	registry := fs.String("registry", "", "Registry URL or registry.json path")
	yesShort := fs.Bool("y", false, "Confirm executable plugin capabilities without prompting")
	yesLong := fs.Bool("yes", false, "Confirm executable plugin capabilities without prompting")
	if err := fs.Parse(normalizeArgs(args)); err != nil {
		return flagErr(err, stdout)
	}
	if *scope != ScopeUser && *scope != ScopeProject {
		fmt.Fprintf(stderr, "unknown scope %q\n", *scope)
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "install requires an entry id")
		return 2
	}
	layout, err := currentLayout()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	loc, err := ResolveRegistry(*registry, layout.Home)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	src := Source{Location: loc}
	id := fs.Arg(0)
	if err := confirmPluginInstall(context.Background(), src, id, *yesShort || *yesLong, stdin, stderr, interactive); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	rec, err := Install(context.Background(), InstallRequest{
		ID:       id,
		Scope:    *scope,
		Registry: src,
		Layout:   layout,
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "installed %s %s %s to %s\n", rec.Kind, rec.ID, rec.Version, rec.Path)
	return 0
}

func confirmPluginInstall(ctx context.Context, src Source, id string, yes bool, stdin io.Reader, stderr io.Writer, interactive func() bool) error {
	reg, err := Open(ctx, src)
	if err != nil {
		return err
	}
	entry, err := reg.Find(id)
	if err != nil {
		return err
	}
	if entry.Kind != KindPlugin {
		return nil
	}
	manifest, err := readPluginManifestFromRegistry(ctx, src, entry)
	if err != nil {
		return err
	}
	summary, err := InspectPluginExecutables(manifest)
	if err != nil {
		return err
	}
	if !summary.RequiresConfirmation {
		return nil
	}
	fmt.Fprint(stderr, FormatCapabilitySummary(summary))
	if yes {
		return nil
	}
	if interactive == nil || !interactive() {
		return fmt.Errorf("plugin %s declares executable capabilities; re-run with --yes to confirm non-interactively", sanitizeDisplay(entry.ID))
	}
	fmt.Fprint(stderr, "Install this plugin? [y/N] ")
	answer, err := readConfirmAnswer(stdin)
	if err != nil {
		return fmt.Errorf("read confirmation: %w", err)
	}
	if !isYesAnswer(answer) {
		return fmt.Errorf("installation cancelled")
	}
	return nil
}

func readConfirmAnswer(stdin io.Reader) (string, error) {
	if stdin == nil {
		return "", io.EOF
	}
	scanner := bufio.NewScanner(stdin)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", err
		}
		return "", io.EOF
	}
	return scanner.Text(), nil
}

func isYesAnswer(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	default:
		return false
	}
}

func stdinIsInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

func cmdUninstall(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	fs.SetOutput(stderr)
	scope := fs.String("scope", ScopeUser, "user or project")
	if err := fs.Parse(normalizeArgs(args)); err != nil {
		return flagErr(err, stdout)
	}
	if *scope != ScopeUser && *scope != ScopeProject {
		fmt.Fprintf(stderr, "unknown scope %q\n", *scope)
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(stderr, "uninstall requires an entry id")
		return 2
	}
	layout, err := currentLayout()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := Uninstall(context.Background(), fs.Arg(0), *scope, layout); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "uninstalled %s\n", fs.Arg(0))
	return 0
}

func currentLayout() (Layout, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Layout{}, fmt.Errorf("cannot determine home directory: %w", err)
	}
	return Layout{Home: home}, nil
}

func openResolved(ctx context.Context, explicit, home string) (*Registry, error) {
	loc, err := ResolveRegistry(explicit, home)
	if err != nil {
		return nil, err
	}
	return Open(ctx, Source{Location: loc})
}

func checkKind(kind string) error {
	if kind == "" || kind == KindSkill || kind == KindPlugin {
		return nil
	}
	return fmt.Errorf("unknown kind %q", kind)
}

// normalizeArgs lets flags follow positionals. The standard flag parser stops
// at the first non-flag, which rejects `search greet --kind skill`.
func normalizeArgs(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		name, isFlag := flagName(a)
		if !isFlag {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		if strings.Contains(a, "=") || !flagTakesValue(name) {
			continue
		}
		if i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	return append(flags, pos...)
}

func flagName(a string) (string, bool) {
	if a == "-" || !strings.HasPrefix(a, "-") {
		return "", false
	}
	name := strings.TrimLeft(a, "-")
	if i := strings.IndexByte(name, '='); i >= 0 {
		name = name[:i]
	}
	return name, name != ""
}

func flagTakesValue(name string) bool {
	switch name {
	case "kind", "registry", "scope":
		return true
	default:
		return false
	}
}

func flagErr(err error, stdout io.Writer) int {
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, UsageText())
		return 0
	}
	return 2
}
