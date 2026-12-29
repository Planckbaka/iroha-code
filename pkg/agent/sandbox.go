package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// ErrSandboxUnavailable is returned when OS sandbox enforcement is required but
// the platform helper (bwrap on Linux, sandbox-exec on macOS) is not available.
var ErrSandboxUnavailable = errors.New("os sandbox helper is unavailable")

// GlobalSandboxEnabled controls whether physical OS-level sandboxing is applied to executed shell commands.
var GlobalSandboxEnabled = true

// GlobalSandboxStrict, when true, requires OS sandbox enforcement.
// WrapSandboxCommand then fails closed with ErrSandboxUnavailable if the
// platform helper is missing, instead of falling back to unsandboxed execution.
// The default is false so existing callers keep the historical fallback.
var GlobalSandboxStrict = false

var (
	sandboxStateMu        sync.RWMutex
	sandboxFallbackWarned bool
	sandboxLookPath       = exec.LookPath
)

// SetSandboxEnabled turns physical OS-level sandbox wrapping on or off.
func SetSandboxEnabled(enabled bool) {
	sandboxStateMu.Lock()
	GlobalSandboxEnabled = enabled
	sandboxStateMu.Unlock()
}

// SandboxEnabled reports whether physical OS-level sandbox wrapping is on.
func SandboxEnabled() bool {
	sandboxStateMu.RLock()
	defer sandboxStateMu.RUnlock()
	return GlobalSandboxEnabled
}

// SetSandboxStrict turns fail-closed OS sandbox enforcement on or off.
func SetSandboxStrict(strict bool) {
	sandboxStateMu.Lock()
	GlobalSandboxStrict = strict
	sandboxStateMu.Unlock()
}

// SandboxStrict reports whether missing OS sandbox helpers fail closed.
func SandboxStrict() bool {
	sandboxStateMu.RLock()
	defer sandboxStateMu.RUnlock()
	return GlobalSandboxStrict
}

func sandboxFlags() (enabled, strict bool) {
	sandboxStateMu.RLock()
	defer sandboxStateMu.RUnlock()
	return GlobalSandboxEnabled, GlobalSandboxStrict
}

func resetSandboxFallbackWarning() {
	sandboxStateMu.Lock()
	sandboxFallbackWarned = false
	sandboxStateMu.Unlock()
}

func warnSandboxFallback(osName, helper string) {
	sandboxStateMu.Lock()
	if sandboxFallbackWarned {
		sandboxStateMu.Unlock()
		return
	}
	sandboxFallbackWarned = true
	sandboxStateMu.Unlock()

	LogWarn(CatSecurity, "sandbox_unavailable", helper+" not found; commands will run unsandboxed", map[string]any{
		"os":       osName,
		"helper":   helper,
		"strict":   false,
		"fallback": "unsandboxed",
	})
}

func sandboxUnavailable(cmd *exec.Cmd, osName, helper string, strict bool) (*exec.Cmd, error) {
	if strict {
		LogWarn(CatSecurity, "sandbox_unavailable", helper+" not found; refusing to run unsandboxed", map[string]any{
			"os":     osName,
			"helper": helper,
			"strict": true,
		})
		return nil, fmt.Errorf("%w: %s not found", ErrSandboxUnavailable, helper)
	}
	warnSandboxFallback(osName, helper)
	return cmd, nil
}

// WrapSandboxCommand inspects the host OS and wraps an exec.Cmd in a physical sandbox jail.
func WrapSandboxCommand(ctx context.Context, cmd *exec.Cmd, workdir string) (*exec.Cmd, error) {
	enabled, strict := sandboxFlags()
	if !enabled {
		return cmd, nil
	}

	absWorkdir, err := filepath.Abs(workdir)
	if err != nil {
		absWorkdir = workdir
	}

	switch runtime.GOOS {
	case "darwin":
		return wrapMacSandbox(ctx, cmd, absWorkdir, strict)
	case "linux":
		return wrapLinuxSandbox(ctx, cmd, absWorkdir, strict)
	default:
		return sandboxUnavailable(cmd, runtime.GOOS, "os-sandbox", strict)
	}
}

func wrapMacSandbox(ctx context.Context, cmd *exec.Cmd, workdir string, strict bool) (*exec.Cmd, error) {
	sandboxExecPath, err := sandboxLookPath("sandbox-exec")
	if err != nil {
		return sandboxUnavailable(cmd, "darwin", "sandbox-exec", strict)
	}

	profile := getMacSandboxProfile(workdir)

	// sandbox-exec takes -p <profile> and then command + args
	originalPath := cmd.Path
	originalArgs := cmd.Args

	// The wrapped command will run sandbox-exec -p <profile> <original_command> <original_args...>
	// Note: cmd.Args[0] is the command itself in exec.Cmd
	newArgs := []string{"sandbox-exec", "-p", profile}
	if len(originalArgs) > 0 {
		newArgs = append(newArgs, originalArgs...)
	} else {
		newArgs = append(newArgs, originalPath)
	}

	wrappedCmd := exec.CommandContext(ctx, sandboxExecPath, newArgs[1:]...)
	wrappedCmd.Dir = cmd.Dir
	wrappedCmd.Env = cmd.Env
	wrappedCmd.Stdout = cmd.Stdout
	wrappedCmd.Stderr = cmd.Stderr
	wrappedCmd.Stdin = cmd.Stdin

	return wrappedCmd, nil
}

func getMacSandboxProfile(workdir string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}

	var sb strings.Builder
	sb.WriteString("(version 1)\n(allow default)\n")

	// 1. Deny file writes to sensitive OS directories
	sb.WriteString("(deny file-write*\n")
	sb.WriteString("  (subpath \"/System\")\n")
	sb.WriteString("  (subpath \"/Library\")\n")
	sb.WriteString("  (subpath \"/usr\")\n")
	sb.WriteString("  (subpath \"/bin\")\n")
	sb.WriteString("  (subpath \"/sbin\")\n")
	sb.WriteString("  (subpath \"/private/etc\")\n")

	// Protect high-value credentials and SSH directories
	if home != "" {
		sb.WriteString(fmt.Sprintf("  (subpath \"%s/.ssh\")\n", home))
		sb.WriteString(fmt.Sprintf("  (subpath \"%s/.aws\")\n", home))
		sb.WriteString(fmt.Sprintf("  (subpath \"%s/.kube\")\n", home))
		sb.WriteString(fmt.Sprintf("  (subpath \"%s/.gemini\")\n", home))
	}
	sb.WriteString(")\n")

	// 2. Explicitly permit file writes to target workspace, caches, and tmp directories
	sb.WriteString("(allow file-write*\n")
	sb.WriteString(fmt.Sprintf("  (subpath \"%s\")\n", workdir))
	sb.WriteString("  (subpath \"/private/tmp\")\n")
	sb.WriteString("  (subpath \"/tmp\")\n")
	sb.WriteString("  (subpath \"/private/var/folders\")\n")
	sb.WriteString("  (subpath \"/var/folders\")\n")

	if home != "" {
		sb.WriteString(fmt.Sprintf("  (subpath \"%s/Library/Caches\")\n", home))
		sb.WriteString(fmt.Sprintf("  (subpath \"%s/.cache\")\n", home))
		// Allow go-build cache writes
		sb.WriteString(fmt.Sprintf("  (subpath \"%s/Library/Application Support\")\n", home))
	}
	sb.WriteString(")\n")

	return sb.String()
}

func wrapLinuxSandbox(ctx context.Context, cmd *exec.Cmd, workdir string, strict bool) (*exec.Cmd, error) {
	bwrapPath, err := sandboxLookPath("bwrap")
	if err != nil {
		return sandboxUnavailable(cmd, "linux", "bwrap", strict)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}

	// Build Bubblewrap container arguments
	// --ro-bind / /  -> read-only mount root filesystem
	// --dev /dev     -> mount /dev
	// --proc /proc   -> mount /proc
	// --tmpfs /tmp   -> sandboxed /tmp
	// --bind <workdir> <workdir> -> allow write access to workspace
	bwrapArgs := []string{
		"--ro-bind", "/", "/",
		"--dev", "/dev",
		"--proc", "/proc",
		"--tmpfs", "/tmp",
		"--bind", workdir, workdir,
	}

	// Bind compilation cache and user temp dirs to prevent compiler failure
	if home != "" {
		cacheDir := filepath.Join(home, ".cache")
		_ = os.MkdirAll(cacheDir, 0755)
		bwrapArgs = append(bwrapArgs, "--bind", cacheDir, cacheDir)
	}

	originalPath := cmd.Path
	originalArgs := cmd.Args

	// Append command
	bwrapArgs = append(bwrapArgs, originalPath)
	if len(originalArgs) > 1 {
		bwrapArgs = append(bwrapArgs, originalArgs[1:]...)
	}

	wrappedCmd := exec.CommandContext(ctx, bwrapPath, bwrapArgs...)
	wrappedCmd.Dir = cmd.Dir
	wrappedCmd.Env = cmd.Env
	wrappedCmd.Stdout = cmd.Stdout
	wrappedCmd.Stderr = cmd.Stderr
	wrappedCmd.Stdin = cmd.Stdin

	return wrappedCmd, nil
}
