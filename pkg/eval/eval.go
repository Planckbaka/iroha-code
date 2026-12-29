// Package eval is a zero-cost, deterministic regression harness for iroha-code.
//
// Cases call exported APIs in pkg/agent and pkg/marketplace with stub runners
// and local fixtures. The suite never contacts an LLM provider or the public
// network, so it can run in CI without API keys.
package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Case is one deterministic regression check.
type Case struct {
	// ID is a stable identifier such as "headless.timeout".
	ID string
	// Name is a short human-readable title.
	Name string
	// Description explains the behavior the case asserts.
	Description string
	// Run executes the check. A nil error is a pass.
	Run func(ctx context.Context) error
}

// Result is the outcome of one case.
type Result struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Passed     bool   `json:"passed"`
	DurationMS int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

// SuiteReport is the JSON-serializable outcome of a runner invocation.
type SuiteReport struct {
	Passed     bool     `json:"passed"`
	Total      int      `json:"total"`
	Failures   int      `json:"failures"`
	DurationMS int64    `json:"duration_ms"`
	Results    []Result `json:"results"`
}

// Report is the suite outcome used by formatting helpers.
type Report = SuiteReport

// JSON serializes the report with json.MarshalIndent.
func (r SuiteReport) JSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// FormatJSON serializes the report. A nil receiver returns a zero-value report
// instead of panicking.
func (r *Report) FormatJSON() ([]byte, error) {
	if r == nil {
		return SuiteReport{Results: []Result{}}.JSON()
	}
	return r.JSON()
}

// FormatMarkdown renders a compact Markdown summary of the report. A nil
// receiver returns an empty string instead of panicking.
func (r *Report) FormatMarkdown() string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	status := "PASS"
	if !r.Passed {
		status = "FAIL"
	}
	fmt.Fprintf(&b, "# Eval report\n\n")
	fmt.Fprintf(&b, "- Status: %s\n", status)
	fmt.Fprintf(&b, "- Total: %d\n", r.Total)
	fmt.Fprintf(&b, "- Failures: %d\n", r.Failures)
	fmt.Fprintf(&b, "- Duration: %dms\n\n", r.DurationMS)
	if len(r.Results) == 0 {
		return b.String()
	}
	b.WriteString("| ID | Name | Result | Duration | Error |\n")
	b.WriteString("| --- | --- | --- | --- | --- |\n")
	for _, res := range r.Results {
		row := "PASS"
		if !res.Passed {
			row = "FAIL"
		}
		errText := strings.ReplaceAll(res.Error, "|", "\\|")
		fmt.Fprintf(&b, "| %s | %s | %s | %dms | %s |\n", res.ID, res.Name, row, res.DurationMS, errText)
	}
	return b.String()
}

// Runner executes cases sequentially so process-wide state stays deterministic.
type Runner struct {
	Cases []Case
}

// NewRunner returns a runner for the given cases. A nil or empty slice uses
// DefaultCases.
func NewRunner(cases []Case) *Runner {
	if len(cases) == 0 {
		cases = DefaultCases()
	}
	out := make([]Case, len(cases))
	copy(out, cases)
	return &Runner{Cases: out}
}

// DefaultRunner returns a runner over the built-in regression suite.
func DefaultRunner() *Runner {
	return NewRunner(DefaultCases())
}

// Run executes every case in order and returns a suite report.
// Cases always run to completion even after a failure so the report is complete.
// A canceled context fails remaining cases without starting them.
func (r *Runner) Run(ctx context.Context) SuiteReport {
	if ctx == nil {
		ctx = context.Background()
	}
	var cases []Case
	if r != nil {
		cases = r.Cases
	}
	if len(cases) == 0 {
		cases = DefaultCases()
	}

	start := time.Now()
	report := SuiteReport{
		Total:   len(cases),
		Results: make([]Result, 0, len(cases)),
	}

	for _, c := range cases {
		result := runCase(ctx, c)
		if !result.Passed {
			report.Failures++
		}
		report.Results = append(report.Results, result)
	}

	report.DurationMS = time.Since(start).Milliseconds()
	report.Passed = report.Failures == 0
	return report
}

func runCase(ctx context.Context, c Case) (result Result) {
	result = Result{ID: c.ID, Name: c.Name}
	start := time.Now()
	defer func() {
		result.DurationMS = time.Since(start).Milliseconds()
		if rec := recover(); rec != nil {
			result.Passed = false
			result.Error = fmt.Sprintf("panic: %v", rec)
		}
	}()

	if err := ctx.Err(); err != nil {
		result.Error = err.Error()
		return result
	}
	if c.Run == nil {
		result.Error = "case has no Run function"
		return result
	}
	if err := c.Run(ctx); err != nil {
		result.Error = err.Error()
		return result
	}
	result.Passed = true
	return result
}
