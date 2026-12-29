package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Planckbaka/iroha-code/pkg/config"

	"google.golang.org/adk/session"
)

// DefaultUserID is the session user id used by the interactive TUI and by
// headless print mode, so a session saved in one path can be resumed in the other.
const DefaultUserID = "user-dev"

const (
	headlessStatusOK      = "ok"
	headlessStatusError   = "error"
	headlessStatusTimeout = "timeout"
)

// HeadlessRunner is the runner surface print mode needs. *CustomRunner implements it.
type HeadlessRunner interface {
	Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func())
	ModelName() string
	GetTokenUsage() int
}

// HeadlessRequest is one non-interactive agent turn.
// Timeout and MaxTurns are optional execution budget guards. Zero values keep
// the existing unbounded behavior so callers stay compatible.
type HeadlessRequest struct {
	Prompt    string
	SessionID string
	UserID    string
	// Stderr receives denial notices for tool calls that would have prompted
	// the TUI. It is never used for the agent result.
	Stderr io.Writer
	// Timeout, when greater than zero, bounds the run with context.WithTimeout.
	Timeout time.Duration
	// MaxTurns, when greater than zero, stops the run after that many model turns.
	MaxTurns int
}

// HeadlessResult is the JSON object print mode writes for --output-format json.
//
//	{
//	  "type": "result",
//	  "session_id": "<id>",
//	  "model": "<model>",
//	  "permission_mode": "default|plan|auto",
//	  "result": "<final assistant text>",
//	  "is_error": false,
//	  "status": "ok|error|timeout",
//	  "duration_ms": 0,
//	  "error": "<only when is_error is true>",
//	  "tokens": 0,
//	  "cost_usd": 0
//	}
//
// result is the assistant text after the last tool call. Text before a tool
// call is treated as narration and omitted. With no tool calls, result is the
// full assistant text.
type HeadlessResult struct {
	Type           string  `json:"type"`
	SessionID      string  `json:"session_id"`
	Model          string  `json:"model"`
	PermissionMode string  `json:"permission_mode"`
	Result         string  `json:"result"`
	IsError        bool    `json:"is_error"`
	Status         string  `json:"status"`
	DurationMS     int64   `json:"duration_ms"`
	Error          string  `json:"error,omitempty"`
	Tokens         int     `json:"tokens"`
	CostUSD        float64 `json:"cost_usd"`
}

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// headlessRunMu serializes print-mode runs. Confirmation and tool-status
// bridges are process-wide, so overlapping RunHeadless calls would otherwise
// race on those channels.
var headlessRunMu sync.Mutex

// errHeadlessMaxTurns is returned when MaxTurns is exceeded.
type errHeadlessMaxTurns struct {
	limit int
	seen  int
}

func (e errHeadlessMaxTurns) Error() string {
	return fmt.Sprintf("headless: max turns exceeded (%d > %d)", e.seen, e.limit)
}

// RunHeadless runs one prompt without the TUI.
//
// Tool calls that still require a human decision are denied, so print mode
// cannot block on the confirmation bridge. Pass auto mode (--yes) or plan
// mode (-p / --plan) before calling when those policies are wanted.
//
// Timeout and MaxTurns default to zero, which preserves the previous
// unbounded behavior. A positive Timeout wraps ctx with context.WithTimeout.
// A positive MaxTurns cancels the run once that many model turns have been
// observed and returns a structured max-turns error.
//
// On an agent failure the result is still populated (IsError, Error, Status,
// DurationMS, and any partial Result) and the error is returned.
func RunHeadless(ctx context.Context, r HeadlessRunner, req HeadlessRequest) (HeadlessResult, error) {
	start := time.Now()
	if ctx == nil {
		ctx = context.Background()
	}
	if r == nil {
		err := fmt.Errorf("headless: nil runner")
		return finishHeadlessResult(HeadlessResult{Type: "result", SessionID: req.SessionID}, start, err), err
	}
	if strings.TrimSpace(req.Prompt) == "" {
		err := fmt.Errorf("headless: prompt is required")
		return finishHeadlessResult(HeadlessResult{Type: "result", SessionID: req.SessionID}, start, err), err
	}
	if req.UserID == "" {
		req.UserID = DefaultUserID
	}
	stderr := req.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	headlessRunMu.Lock()
	defer headlessRunMu.Unlock()

	runCtx, runCancel := context.WithCancel(ctx)
	defer runCancel()
	if req.Timeout > 0 {
		var timeoutCancel context.CancelFunc
		runCtx, timeoutCancel = context.WithTimeout(runCtx, req.Timeout)
		defer timeoutCancel()
	}

	res := HeadlessResult{
		Type:           "result",
		SessionID:      req.SessionID,
		PermissionMode: string(GlobalPermissionManager.GetMode()),
	}

	resetHeadlessBridges()

	confirmCtx, confirmCancel := context.WithCancel(runCtx)
	defer confirmCancel()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		serveHeadlessConfirmations(confirmCtx, stderr)
	}()
	defer func() {
		confirmCancel()
		wg.Wait()
	}()

	var collector assistantCollector
	var runErr error
	var errMu sync.Mutex
	finished := make(chan struct{})
	var finishOnce sync.Once
	finish := func() { finishOnce.Do(func() { close(finished) }) }

	var turns headlessTurnCounter
	turns.limit = req.MaxTurns

	r.Execute(runCtx, req.UserID, req.SessionID, req.Prompt,
		func(ev *session.Event) {
			collector.add(ev)
			if turns.observe(ev) {
				runCancel()
			}
		},
		func(err error) {
			if err != nil {
				errMu.Lock()
				runErr = err
				errMu.Unlock()
			}
			finish()
		},
		finish,
	)

	select {
	case <-finished:
	case <-runCtx.Done():
		// Prefer a runner that already finished over the cancel error. A
		// select can observe both at once, and cancellation is also what
		// makes a stuck runner return.
		select {
		case <-finished:
		case <-time.After(time.Second):
			errMu.Lock()
			if runErr == nil {
				runErr = runCtx.Err()
			}
			errMu.Unlock()
		}
	}

	errMu.Lock()
	err := runErr
	errMu.Unlock()

	if exceeded, seen := turns.exceeded(); exceeded {
		err = errHeadlessMaxTurns{limit: req.MaxTurns, seen: seen}
	} else if err != nil && runCtx.Err() != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		// Prefer the budget/parent context error over a generic cancel from
		// a runner that only observed the derived context.
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			err = runCtx.Err()
		}
	}

	res.Result = collector.text()
	res.Model = r.ModelName()
	res.Tokens = r.GetTokenUsage()
	res.PermissionMode = string(GlobalPermissionManager.GetMode())
	res.CostUSD = config.EstimateCost(res.Model, res.Tokens)
	res = finishHeadlessResult(res, start, err)
	if err != nil {
		return res, err
	}
	return res, nil
}

func finishHeadlessResult(res HeadlessResult, start time.Time, err error) HeadlessResult {
	if res.Type == "" {
		res.Type = "result"
	}
	res.DurationMS = time.Since(start).Milliseconds()
	if err == nil {
		res.Status = headlessStatusOK
		res.IsError = false
		res.Error = ""
		return res
	}
	res.IsError = true
	res.Error = err.Error()
	if errors.Is(err, context.DeadlineExceeded) {
		res.Status = headlessStatusTimeout
		return res
	}
	res.Status = headlessStatusError
	return res
}

// assistantCollector keeps assistant text that follows the last tool call.
type assistantCollector struct {
	mu      sync.Mutex
	pending strings.Builder
}

func (c *assistantCollector) add(ev *session.Event) {
	if ev == nil || ev.LLMResponse.Content == nil {
		return
	}
	var text strings.Builder
	hasCall := false
	for _, part := range ev.LLMResponse.Content.Parts {
		if part == nil {
			continue
		}
		if part.FunctionCall != nil {
			hasCall = true
		}
		if part.Text != "" {
			text.WriteString(part.Text)
		}
	}
	if text.Len() == 0 && !hasCall {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if text.Len() > 0 {
		c.pending.WriteString(text.String())
	}
	if hasCall {
		c.pending.Reset()
	}
}

func (c *assistantCollector) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pending.String()
}

// headlessTurnCounter counts completed model turns for MaxTurns enforcement.
type headlessTurnCounter struct {
	mu    sync.Mutex
	limit int
	seen  int
	hit   bool
}

func (c *headlessTurnCounter) observe(ev *session.Event) bool {
	if c.limit <= 0 || !isHeadlessTurn(ev) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seen++
	if c.seen > c.limit {
		c.hit = true
		return true
	}
	return false
}

func (c *headlessTurnCounter) exceeded() (bool, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hit, c.seen
}

// isHeadlessTurn reports whether ev completes one model turn. Streaming
// partials and tool-result events are not turns.
func isHeadlessTurn(ev *session.Event) bool {
	if ev == nil || ev.LLMResponse.Partial {
		return false
	}
	content := ev.LLMResponse.Content
	if content == nil {
		return ev.LLMResponse.TurnComplete
	}
	hasCall := false
	hasResp := false
	hasText := false
	for _, part := range content.Parts {
		if part == nil {
			continue
		}
		if part.FunctionCall != nil {
			hasCall = true
		}
		if part.FunctionResponse != nil {
			hasResp = true
		}
		if part.Text != "" {
			hasText = true
		}
	}
	if hasResp && !hasCall {
		return false
	}
	if hasCall || ev.LLMResponse.TurnComplete || hasText {
		return true
	}
	return false
}

func resetHeadlessBridges() {
	Bridge.Reset()
	for {
		select {
		case <-ToolBridge.StatusChan:
		default:
			return
		}
	}
}

// serveHeadlessConfirmations denies TUI confirmation prompts so a print-mode
// run cannot block forever. Status events are drained for the same reason.
func serveHeadlessConfirmations(ctx context.Context, stderr io.Writer) {
	for {
		select {
		case <-ctx.Done():
			return
		case prompt := <-Bridge.PromptChan:
			summary := summarizeConfirmation(prompt)
			fmt.Fprintf(stderr, "headless: denied tool confirmation (pass --yes for auto mode, or -p/--plan for read-only): %s\n", summary)
			select {
			case Bridge.ResponseChan <- "n":
			case <-ctx.Done():
				return
			}
		case <-ToolBridge.StatusChan:
		}
	}
}

func summarizeConfirmation(prompt string) string {
	prompt = ansiPattern.ReplaceAllString(prompt, "")
	if i := strings.IndexByte(prompt, '\n'); i >= 0 {
		prompt = prompt[:i]
	}
	prompt = strings.TrimSpace(prompt)
	if len(prompt) > 180 {
		prompt = prompt[:177] + "..."
	}
	if prompt == "" {
		return "(no details)"
	}
	return prompt
}
