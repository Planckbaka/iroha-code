package tui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Planckbaka/iroha-code/pkg/marketplace"

	xansi "github.com/charmbracelet/x/ansi"
)

const marketplaceInspectTimeout = 20 * time.Second
const marketplaceMaxFileBytes = 1 << 20

// runMarketplaceSlash executes a /marketplace command inside the raw TUI.
// Install never delegates confirmation to marketplace.Run: that path reads
// os.Stdin when stdin is a TTY, which would steal raw terminal input.
func (a *App) runMarketplaceSlash(sub []string) string {
	if len(sub) == 0 {
		sub = []string{"list", "--installed"}
	}
	if sub[0] == "install" {
		return runTUIMarketplaceInstall(sub[1:])
	}
	return runMarketplaceCaptured(sub)
}

func runMarketplaceCaptured(sub []string) string {
	var buf bytes.Buffer
	if code := marketplace.Run(sub, &buf, &buf); code != 0 {
		return StyleToolError.Render(sanitizeTUIMarketplaceText(strings.TrimRight(buf.String(), "\n")))
	}
	replyLog := sanitizeTUIMarketplaceText(strings.TrimRight(buf.String(), "\n"))
	if replyLog == "" {
		return "(no marketplace entries)"
	}
	return replyLog
}

func runTUIMarketplaceInstall(args []string) string {
	parsed := parseTUIMarketplaceInstall(args)
	if parsed.passthrough {
		// Usage errors and unknown non-yes flags fail in marketplace.Run
		// before confirmation, so they cannot block on os.Stdin.
		return runMarketplaceCaptured(append([]string{"install"}, args...))
	}

	if !parsed.yes {
		disclosure, blocked, errText := inspectTUIPluginInstall(parsed)
		if errText != "" {
			return StyleToolError.Render(sanitizeTUIMarketplaceText(errText))
		}
		if blocked {
			return StyleToolError.Render(sanitizeTUIMarketplaceText(strings.TrimRight(disclosure, "\n")))
		}
	}

	return runMarketplaceCaptured(append([]string{"install"}, args...))
}

type tuiInstallArgs struct {
	id          string
	scope       string
	registry    string
	yes         bool
	passthrough bool
}

func parseTUIMarketplaceInstall(args []string) tuiInstallArgs {
	out := tuiInstallArgs{scope: marketplace.ScopeUser}
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			positional = append(positional, args[i+1:]...)
			i = len(args)
		case isTUIYesFlag(a):
			out.yes = parseTUIYesFlag(a)
		case a == "--scope" || a == "-scope":
			if i+1 >= len(args) {
				out.passthrough = true
				return out
			}
			i++
			out.scope = args[i]
		case strings.HasPrefix(a, "--scope="):
			out.scope = strings.TrimPrefix(a, "--scope=")
		case strings.HasPrefix(a, "-scope="):
			out.scope = strings.TrimPrefix(a, "-scope=")
		case a == "--registry" || a == "-registry":
			if i+1 >= len(args) {
				out.passthrough = true
				return out
			}
			i++
			out.registry = args[i]
		case strings.HasPrefix(a, "--registry="):
			out.registry = strings.TrimPrefix(a, "--registry=")
		case strings.HasPrefix(a, "-registry="):
			out.registry = strings.TrimPrefix(a, "-registry=")
		case strings.HasPrefix(a, "-"):
			out.passthrough = true
			return out
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) != 1 {
		out.passthrough = true
		return out
	}
	out.id = positional[0]
	return out
}

func isTUIYesFlag(arg string) bool {
	name, ok := tuiFlagName(arg)
	return ok && (name == "y" || name == "yes")
}

func parseTUIYesFlag(arg string) bool {
	_, value, hasValue, ok := tuiFlagValue(arg)
	if !ok || !hasValue {
		return ok
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false
	}
	return parsed
}

func tuiFlagName(arg string) (string, bool) {
	name, _, _, ok := tuiFlagValue(arg)
	return name, ok
}

func tuiFlagValue(arg string) (name, value string, hasValue, ok bool) {
	if arg == "-" || arg == "--" || !strings.HasPrefix(arg, "-") {
		return "", "", false, false
	}
	trimmed := strings.TrimLeft(arg, "-")
	if trimmed == "" {
		return "", "", false, false
	}
	if i := strings.IndexByte(trimmed, '='); i >= 0 {
		name = trimmed[:i]
		return name, trimmed[i+1:], true, name != ""
	}
	return trimmed, "", false, true
}

// inspectTUIPluginInstall reports whether a TUI install must stop for
// confirmation. Skills and plugins without executable capabilities are not
// blocked. Lookup failures fail closed so the TUI never falls through to
// marketplace.Run, which can prompt on os.Stdin.
func inspectTUIPluginInstall(parsed tuiInstallArgs) (disclosure string, blocked bool, errText string) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", true, tuiMarketplacePrecheckError(parsed, err)
	}
	loc, err := marketplace.ResolveRegistry(parsed.registry, home)
	if err != nil {
		return "", true, tuiMarketplacePrecheckError(parsed, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), marketplaceInspectTimeout)
	defer cancel()

	reg, err := marketplace.Open(ctx, marketplace.Source{Location: loc})
	if err != nil {
		return "", true, tuiMarketplacePrecheckError(parsed, err)
	}
	entry, err := reg.Find(parsed.id)
	if err != nil {
		return "", true, tuiMarketplacePrecheckError(parsed, err)
	}
	if entry.Kind != marketplace.KindPlugin {
		return "", false, ""
	}

	manifest, err := readTUIPluginManifest(ctx, loc, entry)
	if err != nil {
		return "", true, tuiMarketplaceConfirmMessage(parsed, "", fmt.Sprintf("could not inspect plugin %s capabilities in the TUI: %v", parsed.id, err))
	}
	summary, err := marketplace.InspectPluginExecutables(manifest)
	if err != nil {
		return "", true, tuiMarketplaceConfirmMessage(parsed, "", fmt.Sprintf("could not inspect plugin %s capabilities in the TUI: %v", parsed.id, err))
	}
	if !summary.RequiresConfirmation {
		return "", false, ""
	}
	return tuiMarketplaceConfirmMessage(parsed, marketplace.FormatCapabilitySummary(summary), ""), true, ""
}

func tuiMarketplacePrecheckError(parsed tuiInstallArgs, err error) string {
	return fmt.Sprintf("marketplace install precheck failed for %s: %v\nInstall was not started, so the TUI did not prompt on stdin.\nRe-run /marketplace install %s --yes after reviewing the plugin, or use iroha marketplace install %s from the CLI.",
		parsed.id, err, parsed.id, parsed.id)
}

func tuiMarketplaceConfirmMessage(parsed tuiInstallArgs, disclosure, problem string) string {
	var b strings.Builder
	if disclosure != "" {
		b.WriteString(strings.TrimRight(disclosure, "\n"))
		b.WriteString("\n\n")
	}
	if problem != "" {
		b.WriteString(problem)
		b.WriteString("\n\n")
	} else {
		b.WriteString("This plugin requires confirmation before install.\n")
		b.WriteString("Review the disclosed capabilities, then re-run:\n")
	}
	fmt.Fprintf(&b, "  /marketplace install %s\n", tuiInstallRetrySpec(parsed, true))
	b.WriteString("Or install from the CLI:\n")
	fmt.Fprintf(&b, "  iroha marketplace install %s\n", tuiInstallRetrySpec(parsed, false))
	if problem != "" {
		b.WriteString("Pass --yes only after reviewing the plugin capabilities.")
	} else {
		b.WriteString("Pass --yes only after you have reviewed the capabilities above.")
	}
	return b.String()
}

func tuiInstallRetrySpec(parsed tuiInstallArgs, withYes bool) string {
	parts := []string{parsed.id}
	if parsed.scope != "" && parsed.scope != marketplace.ScopeUser {
		parts = append(parts, "--scope", parsed.scope)
	}
	if parsed.registry != "" {
		parts = append(parts, "--registry", parsed.registry)
	}
	if withYes {
		parts = append(parts, "--yes")
	}
	return strings.Join(parts, " ")
}

func readTUIPluginManifest(ctx context.Context, registryLocation string, entry *marketplace.Entry) ([]byte, error) {
	if entry == nil {
		return nil, fmt.Errorf("plugin entry is missing")
	}
	var file *marketplace.RegistryFile
	for i := range entry.Files {
		rel, err := safeTUIRelPath(entry.Files[i].Path)
		if err != nil {
			return nil, err
		}
		if rel == "plugin.json" {
			file = &entry.Files[i]
			break
		}
	}
	if file == nil {
		return nil, fmt.Errorf("plugin %s is missing plugin.json", entry.ID)
	}

	body, err := readTUIRegistryFile(ctx, registryLocation, entry.ID, *file)
	if err != nil {
		return nil, err
	}
	if err := verifyTUISHA256(file.SHA256, body, marketplaceLocationIsHTTP(registryLocation)); err != nil {
		return nil, fmt.Errorf("plugin.json: %w", err)
	}
	return body, nil
}

func readTUIRegistryFile(ctx context.Context, registryLocation, id string, file marketplace.RegistryFile) ([]byte, error) {
	rel, err := safeTUIRelPath(file.Path)
	if err != nil {
		return nil, err
	}
	if marketplaceLocationIsHTTP(registryLocation) {
		fileURL, err := tuiEntryFileURL(registryLocation, id, rel, file.URL)
		if err != nil {
			return nil, err
		}
		return httpGetTUI(ctx, fileURL)
	}

	base, err := filepath.Abs(filepath.Dir(registryLocation))
	if err != nil {
		return nil, err
	}
	target := filepath.Join(base, "entries", id, rel)
	if file.URL != "" {
		u, err := url.Parse(file.URL)
		if err != nil {
			return nil, err
		}
		if u.IsAbs() || u.Scheme != "" || u.Host != "" {
			return nil, fmt.Errorf("file url %q is outside the registry origin", file.URL)
		}
		target = filepath.Join(base, filepath.FromSlash(file.URL))
	}
	if err := withinTUIDir(base, target); err != nil {
		return nil, err
	}
	return readLimitedTUIFile(target, marketplaceMaxFileBytes)
}

func tuiEntryFileURL(registryLocation, id, rel, explicit string) (string, error) {
	base, err := url.Parse(registryLocation)
	if err != nil {
		return "", err
	}
	var ref *url.URL
	if explicit == "" {
		ref = &url.URL{Path: path.Join("entries", id, filepath.ToSlash(rel))}
	} else {
		ref, err = url.Parse(explicit)
		if err != nil {
			return "", err
		}
	}
	resolved := base.ResolveReference(ref)
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return "", fmt.Errorf("file url %q is outside the registry origin", resolved.String())
	}
	if !strings.EqualFold(base.Scheme, resolved.Scheme) || !strings.EqualFold(base.Host, resolved.Host) {
		return "", fmt.Errorf("file url %q is outside the registry origin", resolved.String())
	}
	return resolved.String(), nil
}

func marketplaceLocationIsHTTP(location string) bool {
	u, err := url.Parse(location)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func httpGetTUI(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("fetch %s: HTTP %d", rawURL, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, marketplaceMaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > marketplaceMaxFileBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", rawURL, marketplaceMaxFileBytes)
	}
	return data, nil
}

func readLimitedTUIFile(name string, limit int64) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s exceeds %d bytes", name, limit)
	}
	return data, nil
}

func verifyTUISHA256(want string, body []byte, require bool) error {
	if strings.TrimSpace(want) == "" {
		if require {
			return fmt.Errorf("missing sha256 checksum")
		}
		return nil
	}
	sum := sha256.Sum256(body)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), want) {
		return fmt.Errorf("sha256 mismatch")
	}
	return nil
}

func safeTUIRelPath(p string) (string, error) {
	if p == "" || strings.Contains(p, "\\") || filepath.IsAbs(p) {
		return "", fmt.Errorf("unsafe path %q", p)
	}
	clean := filepath.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe path %q", p)
	}
	return clean, nil
}

func withinTUIDir(base, target string) error {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return err
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("file %s is outside the registry origin", target)
	}
	return nil
}

// sanitizeTUIMarketplaceText strips ANSI escapes and C0/C1 control characters
// from marketplace output before it is styled or stored in the TUI buffer.
func sanitizeTUIMarketplaceText(s string) string {
	if s == "" {
		return s
	}
	plain := xansi.Strip(s)
	var b strings.Builder
	b.Grow(len(plain))
	for i := 0; i < len(plain); {
		r, size := utf8.DecodeRuneInString(plain[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, `\x%02x`, plain[i])
			i++
			continue
		}
		i += size
		if r == '\n' || r == '\t' {
			b.WriteRune(r)
			continue
		}
		if r == 0x1b || r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
