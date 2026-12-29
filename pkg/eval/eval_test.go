package eval

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestRunnerRecordsPassFailAndDuration(t *testing.T) {
	runner := NewRunner([]Case{
		{
			ID:   "ok",
			Name: "passes",
			Run: func(context.Context) error {
				return nil
			},
		},
		{
			ID:   "bad",
			Name: "fails",
			Run: func(context.Context) error {
				return errors.New("boom")
			},
		},
	})

	report := runner.Run(context.Background())
	if report.Passed {
		t.Fatal("expected suite to fail when a case fails")
	}
	if report.Total != 2 || report.Failures != 1 {
		t.Fatalf("total=%d failures=%d", report.Total, report.Failures)
	}
	if len(report.Results) != 2 {
		t.Fatalf("results = %d", len(report.Results))
	}
	if !report.Results[0].Passed || report.Results[0].Error != "" {
		t.Fatalf("first result = %+v", report.Results[0])
	}
	if report.Results[1].Passed || report.Results[1].Error != "boom" {
		t.Fatalf("second result = %+v", report.Results[1])
	}
	if report.Results[0].DurationMS < 0 || report.Results[1].DurationMS < 0 {
		t.Fatalf("negative duration: %+v", report.Results)
	}
	if report.DurationMS < 0 {
		t.Fatalf("suite duration_ms = %d", report.DurationMS)
	}
}

func TestRunnerRecoversPanicAsFailure(t *testing.T) {
	runner := NewRunner([]Case{{
		ID:   "panic",
		Name: "panics",
		Run: func(context.Context) error {
			panic("eval boom")
		},
	}})
	report := runner.Run(context.Background())
	if report.Passed || report.Failures != 1 {
		t.Fatalf("report = %+v", report)
	}
	if !strings.Contains(report.Results[0].Error, "eval boom") {
		t.Fatalf("panic error = %q", report.Results[0].Error)
	}
}

func TestSuiteReportJSONIndent(t *testing.T) {
	report := SuiteReport{
		Passed:     true,
		Total:      1,
		DurationMS: 3,
		Results: []Result{{
			ID:         "headless.complete",
			Name:       "Headless completion",
			Passed:     true,
			DurationMS: 3,
		}},
	}
	data, err := report.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\n  \"passed\": true") {
		t.Fatalf("expected indented JSON, got %s", data)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"passed", "total", "failures", "duration_ms", "results"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("missing key %q in %s", key, data)
		}
	}
}

func TestDefaultCasesCoverRequiredBehaviors(t *testing.T) {
	cases := DefaultCases()
	if n := len(cases); n < 6 || n > 8 {
		t.Fatalf("DefaultCases() has %d cases, want 6-8", n)
	}
	want := []string{
		"headless.complete",
		"headless.timeout",
		"headless.max_turns",
		"headless.json_schema",
		"sandbox.strict_fail_closed",
		"sandbox.nonstrict_fallback",
		"marketplace.security",
		"hooks.timeout_process_group",
	}
	got := make(map[string]Case, len(cases))
	for _, c := range cases {
		if c.ID == "" || c.Name == "" || c.Run == nil {
			t.Fatalf("incomplete case: %+v", c)
		}
		if _, dup := got[c.ID]; dup {
			t.Fatalf("duplicate case id %q", c.ID)
		}
		got[c.ID] = c
	}
	for _, id := range want {
		if _, ok := got[id]; !ok {
			t.Errorf("missing case %q", id)
		}
	}
}

func TestNilReceiversDoNotPanic(t *testing.T) {
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("nil receiver panicked: %v", rec)
		}
	}()

	var runner *Runner
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	report := runner.Run(canceled)
	if report.Total == 0 {
		t.Fatal("nil runner should fall back to DefaultCases")
	}

	var formatted *Report
	if md := formatted.FormatMarkdown(); md != "" {
		t.Fatalf("nil Report.FormatMarkdown() = %q, want empty", md)
	}
	data, err := formatted.FormatJSON()
	if err != nil {
		t.Fatalf("nil Report.FormatJSON(): %v", err)
	}
	if !json.Valid(data) {
		t.Fatalf("nil Report.FormatJSON() produced invalid JSON: %s", data)
	}

	var suite *SuiteReport
	if _, err := suite.FormatJSON(); err != nil {
		t.Fatalf("nil SuiteReport.FormatJSON(): %v", err)
	}
	if md := suite.FormatMarkdown(); md != "" {
		t.Fatalf("nil SuiteReport.FormatMarkdown() = %q, want empty", md)
	}
}

func TestSuiteReportFormatters(t *testing.T) {
	report := SuiteReport{
		Passed:     false,
		Total:      1,
		Failures:   1,
		DurationMS: 4,
		Results: []Result{{
			ID:         "headless.timeout",
			Name:       "Headless timeout budget",
			Passed:     false,
			DurationMS: 4,
			Error:      "deadline exceeded",
		}},
	}
	data, err := report.FormatJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Fatalf("FormatJSON invalid: %s", data)
	}
	md := report.FormatMarkdown()
	for _, want := range []string{"headless.timeout", "deadline exceeded", "FAIL"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestLeftoverProcessesPSSurfacesExecError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	found, err := leftoverProcessesPS("iroha-eval-missing-ps")
	if err == nil {
		t.Fatalf("expected ps execution error, got leftovers %v", found)
	}
}

func TestMarketplaceSymlinkEscapeHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := marketplaceSymlinkEscape(ctx)
	if err == nil {
		t.Fatal("canceled context should fail marketplaceSymlinkEscape")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}

func TestHookSleepMarkerIsUniquePerRun(t *testing.T) {
	a := newHookSleepMarker()
	b := newHookSleepMarker()
	if a == "" || b == "" {
		t.Fatal("hook sleep marker must be non-empty")
	}
	if a == b {
		t.Fatalf("markers collided: %q", a)
	}
	if a == "sleep 23" || b == "sleep 23" {
		t.Fatal("marker must not be the generic sleep pattern")
	}
}

func TestDefaultSuitePassesAndIsDeterministic(t *testing.T) {
	firstCtx, firstCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer firstCancel()

	first := DefaultRunner().Run(firstCtx)
	if !first.Passed {
		t.Fatalf("first suite run failed: %s", mustJSON(t, first))
	}
	if first.Total != len(DefaultCases()) {
		t.Fatalf("total = %d, want %d", first.Total, len(DefaultCases()))
	}
	if first.DurationMS > 10000 {
		t.Fatalf("suite took %dms, want < 10000ms", first.DurationMS)
	}

	secondCtx, secondCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer secondCancel()
	second := DefaultRunner().Run(secondCtx)
	if !second.Passed {
		t.Fatalf("second suite run failed: %s", mustJSON(t, second))
	}
	if first.Total != second.Total || first.Failures != second.Failures {
		t.Fatalf("non-deterministic totals: first=%+v second=%+v", first, second)
	}
	for i := range first.Results {
		if first.Results[i].ID != second.Results[i].ID {
			t.Fatalf("case order changed at %d: %q vs %q", i, first.Results[i].ID, second.Results[i].ID)
		}
		if first.Results[i].Passed != second.Results[i].Passed {
			t.Fatalf("case %s pass flipped", first.Results[i].ID)
		}
	}

	data, err := first.JSON()
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Fatalf("suite JSON is invalid: %s", data)
	}
}

func mustJSON(t *testing.T, report SuiteReport) string {
	t.Helper()
	data, err := report.JSON()
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
