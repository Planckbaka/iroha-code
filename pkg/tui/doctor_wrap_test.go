package tui

import (
	"strings"
	"testing"

	xansi "github.com/charmbracelet/x/ansi"
)

func TestWrapDoctorReportRespectsNarrowWidths(t *testing.T) {
	longPath := "/home/wayne/projects/iroha-code/.iroha/plugins/very-long-plugin-name/nested/deeply/config.json"
	cjkPath := "/tmp/日本語のとても長いディレクトリ名/設定ファイル/plugin.json"
	report := strings.Join([]string{
		"    Working dir:    " + longPath,
		"    Config path:    " + cjkPath,
		"    Base URL:       https://example.invalid/api/v1/very/long/endpoint/that/overflows",
	}, "\n")

	for _, width := range []int{40, 60} {
		wrapped := wrapDoctorReport(report, width)
		lines := strings.Split(wrapped, "\n")
		if len(lines) < 4 {
			t.Fatalf("width %d: expected wrapped lines, got %d:\n%s", width, len(lines), wrapped)
		}
		for i, line := range lines {
			if got := xansi.StringWidth(line); got > width {
				t.Fatalf("width %d line %d display width %d > %d: %q", width, i, got, width, line)
			}
		}
		if !strings.Contains(wrapped, "Working dir:") {
			t.Fatalf("width %d lost working dir label:\n%s", width, wrapped)
		}
		if !strings.Contains(xansi.Strip(wrapped), "日本語") {
			t.Fatalf("width %d lost CJK path content:\n%s", width, wrapped)
		}
		for i, line := range lines {
			if i == 0 {
				continue
			}
			plain := xansi.Strip(line)
			if strings.HasPrefix(plain, "Working dir:") || strings.HasPrefix(plain, "Config path:") || strings.HasPrefix(plain, "Base URL:") {
				continue
			}
			if strings.TrimSpace(plain) == "" {
				continue
			}
			if !strings.HasPrefix(plain, "    ") {
				t.Fatalf("width %d continuation line %d lost indent: %q", width, i, line)
			}
		}
	}
}

func TestWrapDoctorReportFallbackWidth(t *testing.T) {
	line := strings.Repeat("a", 100)
	wrapped := wrapDoctorReport(line, 0)
	for i, got := range strings.Split(wrapped, "\n") {
		if w := xansi.StringWidth(got); w > defaultDoctorWrapWidth {
			t.Fatalf("fallback line %d width %d > %d: %q", i, w, defaultDoctorWrapWidth, got)
		}
	}
	if doctorOutputWidth(-3) != defaultDoctorWrapWidth {
		t.Fatalf("negative width fallback = %d", doctorOutputWidth(-3))
	}
}

func TestDoctorSlashWrapsReportToAppWidth(t *testing.T) {
	isolateDoctorHome(t)

	app := NewApp(nil, "doctor-session", false, "")
	app.state = statePrompt
	app.width = 40
	events := make(chan any, 4)
	app.eventChan = events
	longPath := "/var/tmp/iroha-doctor-output/this/is/a/very/long/working/directory/path/for/wrapping"
	app.doctorRun = func() string {
		return "Diagnostic Report\n    Working dir:    " + longPath + "\n    作業ディレクトリ: /tmp/日本語のとても長いディレクトリ名/iroha"
	}

	if app.handleRawSlashCommand("/doctor") {
		t.Fatal("/doctor should not request exit")
	}
	msg := waitDoctorResult(t, events)
	app.HandleEvent(msg)

	if app.history.Len() < 3 {
		t.Fatalf("expected doctor report in history, got %d entries", app.history.Len())
	}
	report := app.history.entries[app.history.Len()-1].Content
	for i, line := range strings.Split(report, "\n") {
		if w := xansi.StringWidth(line); w > 40 {
			t.Fatalf("stored /doctor line %d width %d > 40: %q", i, w, line)
		}
	}
	rendered := strings.Join(app.history.Render(40, 10000), "\n")
	for i, line := range strings.Split(rendered, "\n") {
		if w := xansi.StringWidth(line); w > 40 {
			t.Fatalf("rendered /doctor line %d width %d > 40: %q", i, w, line)
		}
	}
	if !strings.Contains(report, "Diagnostic Report") {
		t.Fatalf("wrapped report lost title:\n%s", report)
	}
}

func TestWrapIndentedOmitsIndentWhenCJKWouldOverflow(t *testing.T) {
	wrapped := WrapIndented("    日本語日本語日本語", 5)
	lines := strings.Split(wrapped, "\n")
	if len(lines) < 2 {
		t.Fatalf("expected wrap at width 5, got %q", wrapped)
	}
	for i, line := range lines {
		if w := xansi.StringWidth(line); w > 5 {
			t.Fatalf("line %d width %d > 5: %q", i, w, line)
		}
	}
}

func TestWrapIndentedPreservesANSIAndWideRunes(t *testing.T) {
	styled := "\x1b[32m    path: /tmp/日本語ファイル名/very/long/segment/for/wrapping\x1b[0m"
	wrapped := WrapIndented(styled, 24)
	lines := strings.Split(wrapped, "\n")
	if len(lines) < 2 {
		t.Fatalf("expected wrap, got %q", wrapped)
	}
	for i, line := range lines {
		if w := xansi.StringWidth(line); w > 24 {
			t.Fatalf("line %d width %d > 24: %q", i, w, line)
		}
	}
	if !strings.Contains(wrapped, "\x1b[32m") {
		t.Fatalf("lost ANSI style: %q", wrapped)
	}
}
