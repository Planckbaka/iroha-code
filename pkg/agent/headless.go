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
	// Timeout, when greater than zero, bounds the run with context.WithTimeout,
	// including time spent waiting for the process-wide headless run lock.
	// Negative values are rejected.
	Timeout time.Duration
	// MaxTurns, when greater than zero, stops the run after that many model turns.
	// Negative values are rejected.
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

// headlessRunGate serializes print-mode runs. Confirmation and tool-status
// bridges are process-wide, so overlapping RunHeadless calls would otherwise
// race on those channels. A buffered channel of capacity 1 lets waiters
// observe Timeout / parent ctx cancellation instead of blocking on a mutex.
var headlessRunGate = func() chan struct{} {
	ch := make(chan struct{}, 1)
	ch <- struct{}{}
	return ch
}()

// errHeadlessTimeout is the cause attached to a headless Timeout budget.
// Upstream caller deadlines keep context.DeadlineExceeded as their cause.
var errHeadlessTimeout = errors.New("headless: timeout")

// ErrHeadlessMaxTurns is returned when MaxTurns is exceeded.
var ErrHeadlessMaxTurns = errors.New("headless: max turns exceeded")

// headlessMaxTurnsError carries the observed turn count for diagnostics.
type headlessMaxTurnsError struct {
	limit int
	seen  int
}

func (e headlessMaxTurnsError) Error() string {
	return fmt.Sprintf("headless: max turns exceeded (%d > %d)", e.seen, e.limit)
}

func (e headlessMaxTurnsError) Unwrap() error {
	return ErrHeadlessMaxTurns
}

func acquireHeadlessRun(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-headlessRunGate:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func releaseHeadlessRun() {
	headlessRunGate <- struct{}{}
}

// RunHeadless runs one prompt without the TUI.
//
// Tool calls that still require a human decision are denied, so print mode
// cannot block on the confirmation bridge. Pass auto mode (--yes) or plan
// mode (-p / --plan) before calling when those policies are wanted.
//
// Timeout and MaxTurns default to zero, which preserves the previous
// unbounded behavior. A positive Timeout wraps ctx with context.WithTimeout
// before waiting for the process-wide run lock. Negative Timeout or MaxTurns
// values are rejected. A positive MaxTurns cancels the run once that many
// model turns have been observed and returns ErrHeadlessMaxTurns.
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
		return finishHeadlessResult(HeadlessResult{Type: "result", SessionID: req.SessionID}, start, err, false), err
	}
	if strings.TrimSpace(req.Prompt) == "" {
		err := fmt.Errorf("headless: prompt is required")
		return finishHeadlessResult(HeadlessResult{Type: "result", SessionID: req.SessionID}, start, err, false), err
	}
	if req.UserID == "" {
		req.UserID = DefaultUserID
	}
	if req.Timeout < 0 {
		err := fmt.Errorf("headless: Timeout must be >= 0")
		return finishHeadlessResult(HeadlessResult{Type: "result", SessionID: req.SessionID}, start, err, false), err
	}
	if req.MaxTurns < 0 {
		err := fmt.Errorf("headless: MaxTurns must be >= 0")
		return finishHeadlessResult(HeadlessResult{Type: "result", SessionID: req.SessionID}, start, err, false), err
	}
	stderr := req.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	// Apply Timeout / parent deadline before waiting for the run lock so a
	// queued caller cannot block past its budget.
	runCtx, runCancel := context.WithCancel(ctx)
	var timeoutCancel context.CancelFunc
	if req.Timeout > 0 {
		runCtx, timeoutCancel = context.WithTimeoutCause(runCtx, req.Timeout, errHeadlessTimeout)
	}
	cancelRun := func() {
		runCancel()
		if timeoutCancel != nil {
			timeoutCancel()
		}
	}

	if err := acquireHeadlessRun(runCtx); err != nil {
		cancelRun()
		return headlessAcquireFailure(r, req, start, runCtx, err)
	}
	// Go defers are LIFO: register release first so cancelRun runs before the
	// next waiter can acquire the gate and race with this run's cancellation.
	defer releaseHeadlessRun()
	defer cancelRun()

	// select picks pseudo-randomly when the gate and ctx.Done() are both ready.
	// Re-check after acquire so an already-done context never starts the runner.
	if err := runCtx.Err(); err != nil {
		return headlessAcquireFailure(r, req, start, runCtx, err)
	}

	res := HeadlessResult{
		Type:           "result",
		SessionID:      req.SessionID,
		PermissionMode: string(GlobalPermissionManager.GetMode()),
	}

	resetHeadlessBridges()
	bridgeGen := Bridge.Generation()
	defer func() {
		Bridge.CancelFor(bridgeGen)
	}()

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
	// CustomRunner.Execute resets the bridge again; bind cancel to that generation.
	bridgeGen = Bridge.Generation()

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

	turns.finish()
	if exceeded, seen := turns.exceeded(); exceeded {
		err = headlessMaxTurnsError{limit: req.MaxTurns, seen: seen}
	} else if err == nil || isHeadlessContextError(err) {
		// CustomRunner reports cancel/timeout by calling onDone without
		// onError. A finished signal with a dead context is still a failure.
		// Keep a real runner/model error even if the context also ended.
		if ctxErr := runCtx.Err(); ctxErr != nil {
			err = ctxErr
		}
	}

	timedOut := req.Timeout > 0 && errors.Is(context.Cause(runCtx), errHeadlessTimeout)

	res.Result = collector.text()
	res.Model = r.ModelName()
	res.Tokens = r.GetTokenUsage()
	res.PermissionMode = string(GlobalPermissionManager.GetMode())
	res.CostUSD = config.EstimateCost(res.Model, res.Tokens)
	res = finishHeadlessResult(res, start, err, timedOut)
	if err != nil {
		return res, err
	}
	return res, nil
}

func headlessAcquireFailure(r HeadlessRunner, req HeadlessRequest, start time.Time, runCtx context.Context, err error) (HeadlessResult, error) {
	timedOut := req.Timeout > 0 && errors.Is(context.Cause(runCtx), errHeadlessTimeout)
	res := HeadlessResult{
		Type:           "result",
		SessionID:      req.SessionID,
		PermissionMode: string(GlobalPermissionManager.GetMode()),
	}
	if r != nil {
		res.Model = r.ModelName()
		res.Tokens = r.GetTokenUsage()
		res.CostUSD = config.EstimateCost(res.Model, res.Tokens)
	}
	res = finishHeadlessResult(res, start, err, timedOut)
	return res, err
}

func isHeadlessContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errHeadlessTimeout)
}

func finishHeadlessResult(res HeadlessResult, start time.Time, err error, timedOut bool) HeadlessResult {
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
	if timedOut {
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
// A turn completes on TurnComplete. Non-partial FunctionCall/text events are
// held until TurnComplete so OpenAI/Anthropic streams are not double-counted.
// If a provider never sets TurnComplete, a pending non-partial response is
// closed by the next tool result or by finish().
type headlessTurnCounter struct {
	mu      sync.Mutex
	limit   int
	seen    int
	hit     bool
	pending bool
}

func (c *headlessTurnCounter) observe(ev *session.Event) bool {
	if c.limit <= 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.completeTurnLocked(ev) {
		return false
	}
	return c.recordTurnLocked()
}

func (c *headlessTurnCounter) finish() {
	if c.limit <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending {
		c.pending = false
		c.recordTurnLocked()
	}
}

func (c *headlessTurnCounter) completeTurnLocked(ev *session.Event) bool {
	if ev == nil || ev.LLMResponse.Partial {
		return false
	}
	if ev.LLMResponse.TurnComplete {
		c.pending = false
		return true
	}
	if isHeadlessFunctionResponse(ev) {
		if c.pending {
			c.pending = false
			return true
		}
		return false
	}
	if isHeadlessModelOutput(ev) {
		c.pending = true
	}
	return false
}

func (c *headlessTurnCounter) recordTurnLocked() bool {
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

func isHeadlessFunctionResponse(ev *session.Event) bool {
	if ev == nil || ev.LLMResponse.Content == nil {
		return false
	}
	hasResp := false
	hasCall := false
	for _, part := range ev.LLMResponse.Content.Parts {
		if part == nil {
			continue
		}
		if part.FunctionResponse != nil {
			hasResp = true
		}
		if part.FunctionCall != nil {
			hasCall = true
		}
	}
	return hasResp && !hasCall
}

func isHeadlessModelOutput(ev *session.Event) bool {
	if ev == nil || ev.LLMResponse.Content == nil {
		return false
	}
	for _, part := range ev.LLMResponse.Content.Parts {
		if part == nil {
			continue
		}
		if part.FunctionCall != nil || part.Text != "" {
			return true
		}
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
