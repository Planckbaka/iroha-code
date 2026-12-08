package agent

import (
	"context"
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

// HeadlessRunner is the runner surface print mode needs. *CustomRunner implements it.
type HeadlessRunner interface {
	Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func())
	ModelName() string
	GetTokenUsage() int
}

// HeadlessRequest is one non-interactive agent turn.
type HeadlessRequest struct {
	Prompt    string
	SessionID string
	UserID    string
	// Stderr receives denial notices for tool calls that would have prompted
	// the TUI. It is never used for the agent result.
	Stderr io.Writer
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
	Error          string  `json:"error,omitempty"`
	Tokens         int     `json:"tokens"`
	CostUSD        float64 `json:"cost_usd"`
}

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// RunHeadless runs one prompt without the TUI.
//
// Tool calls that still require a human decision are denied, so print mode
// cannot block on the confirmation bridge. Pass auto mode (--yes) or plan
// mode (-p / --plan) before calling when those policies are wanted.
//
// On an agent failure the result is still populated (IsError, Error, and any
// partial Result) and the error is returned.
func RunHeadless(ctx context.Context, r HeadlessRunner, req HeadlessRequest) (HeadlessResult, error) {
	if r == nil {
		return HeadlessResult{}, fmt.Errorf("headless: nil runner")
	}
	if strings.TrimSpace(req.Prompt) == "" {
		return HeadlessResult{}, fmt.Errorf("headless: prompt is required")
	}
	if req.UserID == "" {
		req.UserID = DefaultUserID
	}
	stderr := req.Stderr
	if stderr == nil {
		stderr = io.Discard
	}

	res := HeadlessResult{
		Type:           "result",
		SessionID:      req.SessionID,
		PermissionMode: string(GlobalPermissionManager.GetMode()),
	}

	resetHeadlessBridges()

	confirmCtx, confirmCancel := context.WithCancel(ctx)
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

	r.Execute(ctx, req.UserID, req.SessionID, req.Prompt,
		func(ev *session.Event) { collector.add(ev) },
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
	case <-ctx.Done():
		// Prefer a runner that already finished over the cancel error. A
		// select can observe both at once, and cancellation is also what
		// makes a stuck runner return.
		select {
		case <-finished:
		case <-time.After(time.Second):
			errMu.Lock()
			if runErr == nil {
				runErr = ctx.Err()
			}
			errMu.Unlock()
		}
	}

	errMu.Lock()
	err := runErr
	errMu.Unlock()

	res.Result = collector.text()
	res.Model = r.ModelName()
	res.Tokens = r.GetTokenUsage()
	res.PermissionMode = string(GlobalPermissionManager.GetMode())
	res.CostUSD = config.EstimateCost(res.Model, res.Tokens)
	if err != nil {
		res.IsError = true
		res.Error = err.Error()
		return res, err
	}
	return res, nil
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
