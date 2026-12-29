package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/adk/model"
	"google.golang.org/adk/session"
	"google.golang.org/genai"

	"github.com/Planckbaka/iroha-code/pkg/llm"
)

type fakeHeadlessRunner struct {
	model   string
	tokens  int
	events  []*session.Event
	err     error
	confirm bool

	gotSession string
	gotPrompt  string
	gotUser    string
	response   string
}

func (f *fakeHeadlessRunner) Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func()) {
	f.gotUser = userID
	f.gotSession = sessionID
	f.gotPrompt = prompt
	if f.confirm {
		select {
		case Bridge.PromptChan <- "\x1b[1;33m[shell_run]\x1b[0m attempting to run command: rm -rf /":
		case <-ctx.Done():
			onError(ctx.Err())
			return
		}
		select {
		case f.response = <-Bridge.ResponseChan:
		case <-ctx.Done():
			onError(ctx.Err())
			return
		}
	}
	for _, ev := range f.events {
		onEvent(ev)
	}
	if f.err != nil {
		onError(f.err)
		return
	}
	onDone()
}

func (f *fakeHeadlessRunner) ModelName() string  { return f.model }
func (f *fakeHeadlessRunner) GetTokenUsage() int { return f.tokens }

func textEvent(text string) *session.Event {
	ev := session.NewEventWithContext(context.Background(), "inv")
	ev.LLMResponse = model.LLMResponse{
		Content: &genai.Content{
			Role:  "model",
			Parts: []*genai.Part{{Text: text}},
		},
		Partial: true,
	}
	return ev
}

func toolEvent(name string) *session.Event {
	ev := session.NewEventWithContext(context.Background(), "inv")
	ev.LLMResponse = model.LLMResponse{
		Content: &genai.Content{
			Role: "model",
			Parts: []*genai.Part{{
				FunctionCall: &genai.FunctionCall{Name: name},
			}},
		},
	}
	return ev
}

func completeTurnEvent(text string) *session.Event {
	ev := session.NewEventWithContext(context.Background(), "inv")
	ev.LLMResponse = model.LLMResponse{
		Content: &genai.Content{
			Role:  "model",
			Parts: []*genai.Part{{Text: text}},
		},
		Partial:      false,
		TurnComplete: true,
	}
	return ev
}

func functionCallEvent(name string) *session.Event {
	ev := session.NewEventWithContext(context.Background(), "inv")
	ev.LLMResponse = model.LLMResponse{
		Content: &genai.Content{
			Role: "model",
			Parts: []*genai.Part{{
				FunctionCall: &genai.FunctionCall{Name: name},
			}},
		},
		Partial:      false,
		TurnComplete: false,
	}
	return ev
}

func emptyTurnCompleteEvent() *session.Event {
	ev := session.NewEventWithContext(context.Background(), "inv")
	ev.LLMResponse = model.LLMResponse{
		Content: &genai.Content{
			Role:  "model",
			Parts: []*genai.Part{{Text: ""}},
		},
		Partial:      false,
		TurnComplete: true,
	}
	return ev
}

func functionResponseEvent(name string) *session.Event {
	ev := session.NewEventWithContext(context.Background(), "inv")
	ev.LLMResponse = model.LLMResponse{
		Content: &genai.Content{
			Role: "model",
			Parts: []*genai.Part{{
				FunctionResponse: &genai.FunctionResponse{Name: name},
			}},
		},
		Partial:      false,
		TurnComplete: false,
	}
	return ev
}

// cancelDoneHeadlessRunner mimics CustomRunner: cancel/timeout calls onDone only.
type cancelDoneHeadlessRunner struct {
	model string
}

func (f *cancelDoneHeadlessRunner) Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func()) {
	<-ctx.Done()
	onDone()
}

func (f *cancelDoneHeadlessRunner) ModelName() string  { return f.model }
func (f *cancelDoneHeadlessRunner) GetTokenUsage() int { return 0 }

// sequenceHeadlessRunner emits a fixed event sequence and stops if ctx ends.
type sequenceHeadlessRunner struct {
	model  string
	events []*session.Event
}

func (f *sequenceHeadlessRunner) Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func()) {
	for _, ev := range f.events {
		if ctx.Err() != nil {
			onDone()
			return
		}
		onEvent(ev)
	}
	onDone()
}

func (f *sequenceHeadlessRunner) ModelName() string  { return f.model }
func (f *sequenceHeadlessRunner) GetTokenUsage() int { return 0 }

func streamingToolTurnEvents() []*session.Event {
	return []*session.Event{
		functionCallEvent("file_read"),
		functionCallEvent("file_write"),
		emptyTurnCompleteEvent(),
		functionResponseEvent("file_read"),
		functionResponseEvent("file_write"),
		textEvent("done"),
		emptyTurnCompleteEvent(),
	}
}

// budgetHeadlessRunner is a deterministic fake used by budget and concurrency tests.
type budgetHeadlessRunner struct {
	model  string
	tokens int
	block  bool
	turns  int

	mu          sync.Mutex
	sawDeadline bool
	gotCancel   bool
}

func (f *budgetHeadlessRunner) Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func()) {
	if _, ok := ctx.Deadline(); ok {
		f.mu.Lock()
		f.sawDeadline = true
		f.mu.Unlock()
	}
	if f.block {
		<-ctx.Done()
		f.mu.Lock()
		f.gotCancel = true
		f.mu.Unlock()
		onError(ctx.Err())
		return
	}
	n := f.turns
	if n <= 0 {
		n = 1
	}
	for i := 0; i < n; i++ {
		if err := ctx.Err(); err != nil {
			f.mu.Lock()
			f.gotCancel = true
			f.mu.Unlock()
			onError(err)
			return
		}
		onEvent(completeTurnEvent(fmt.Sprintf("turn-%d", i+1)))
	}
	onDone()
}

func (f *budgetHeadlessRunner) ModelName() string  { return f.model }
func (f *budgetHeadlessRunner) GetTokenUsage() int { return f.tokens }

func (f *budgetHeadlessRunner) deadlineSeen() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sawDeadline
}

func decodeHeadlessJSON(t *testing.T, res HeadlessResult) map[string]any {
	t.Helper()
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return got
}

func requireJSONKeys(t *testing.T, got map[string]any, keys ...string) {
	t.Helper()
	for _, key := range keys {
		if _, ok := got[key]; !ok {
			t.Errorf("missing json key %q in %#v", key, got)
		}
	}
}

func TestRunHeadlessTextAfterLastTool(t *testing.T) {
	prev := GlobalPermissionManager.GetMode()
	if err := GlobalPermissionManager.SetMode(ModePlan); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = GlobalPermissionManager.SetMode(prev)
	})

	runner := &fakeHeadlessRunner{
		model:  "gpt-4o-mini",
		tokens: 40,
		events: []*session.Event{
			textEvent("I'll look. "),
			toolEvent("file_read"),
			textEvent("The answer is 4."),
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	res, err := RunHeadless(ctx, runner, HeadlessRequest{
		Prompt:    "what is 2+2",
		SessionID: "sess-1",
		Stderr:    io.Discard,
	})
	if err != nil {
		t.Fatalf("RunHeadless: %v", err)
	}
	if res.Type != "result" {
		t.Errorf("type = %q", res.Type)
	}
	if res.Result != "The answer is 4." {
		t.Errorf("result = %q", res.Result)
	}
	if res.SessionID != "sess-1" || runner.gotSession != "sess-1" {
		t.Errorf("session = result %q runner %q", res.SessionID, runner.gotSession)
	}
	if runner.gotUser != DefaultUserID {
		t.Errorf("user = %q, want %q", runner.gotUser, DefaultUserID)
	}
	if runner.gotPrompt != "what is 2+2" {
		t.Errorf("prompt = %q", runner.gotPrompt)
	}
	if res.Model != "gpt-4o-mini" || res.Tokens != 40 {
		t.Errorf("model/tokens = %s/%d", res.Model, res.Tokens)
	}
	if res.PermissionMode != string(ModePlan) {
		t.Errorf("permission mode = %q", res.PermissionMode)
	}
	if res.IsError || res.Error != "" {
		t.Errorf("unexpected error payload: %+v", res)
	}
	if res.CostUSD <= 0 {
		t.Errorf("expected a cost estimate, got %v", res.CostUSD)
	}
}

func TestRunHeadlessConcatenatesStream(t *testing.T) {
	runner := &fakeHeadlessRunner{
		model:  "test",
		events: []*session.Event{textEvent("Hello "), textEvent("world"), textEvent("")},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	res, err := RunHeadless(ctx, runner, HeadlessRequest{Prompt: "hi", SessionID: "s"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Result != "Hello world" {
		t.Errorf("result = %q", res.Result)
	}
}

func TestRunHeadlessDeniesConfirmation(t *testing.T) {
	runner := &fakeHeadlessRunner{
		model:   "test",
		confirm: true,
		events:  []*session.Event{textEvent("stopped")},
	}
	var stderr strings.Builder
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	res, err := RunHeadless(ctx, runner, HeadlessRequest{
		Prompt:    "do it",
		SessionID: "s",
		Stderr:    &stderr,
	})
	if err != nil {
		t.Fatal(err)
	}
	if runner.response != "n" {
		t.Fatalf("confirmation response = %q, want n", runner.response)
	}
	if res.Result != "stopped" {
		t.Errorf("result = %q", res.Result)
	}
	note := stderr.String()
	if !strings.Contains(note, "denied tool confirmation") {
		t.Errorf("stderr = %q", note)
	}
	if strings.Contains(note, "\x1b") {
		t.Errorf("stderr should strip ANSI, got %q", note)
	}
	if !strings.Contains(note, "shell_run") {
		t.Errorf("stderr missing tool summary: %q", note)
	}
}

func TestRunHeadlessAgentError(t *testing.T) {
	runner := &fakeHeadlessRunner{
		model:  "test",
		events: []*session.Event{textEvent("partial")},
		err:    fmt.Errorf("model unavailable"),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	res, err := RunHeadless(ctx, runner, HeadlessRequest{Prompt: "hi", SessionID: "s"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !res.IsError || res.Error != "model unavailable" {
		t.Fatalf("result error = %+v", res)
	}
	if res.Result != "partial" {
		t.Errorf("partial result = %q", res.Result)
	}
}

func TestRunHeadlessRequiresPrompt(t *testing.T) {
	_, err := RunHeadless(context.Background(), &fakeHeadlessRunner{}, HeadlessRequest{Prompt: "  "})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestRunHeadlessMockProviderResume(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	origCount := GlobalMessageCount
	t.Cleanup(func() { GlobalMessageCount = origCount })

	sse := []string{
		`data: {"choices":[{"delta":{"content":"Mocked execution response"}}]}`,
		`data: [DONE]`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range sse {
			fmt.Fprintln(w, event)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	cr, err := NewCustomRunner("openai", "gpt-4o", "sk-mock-key", server.URL, llm.APIFormatOpenAI)
	if err != nil {
		t.Fatalf("NewCustomRunner: %v", err)
	}
	t.Cleanup(func() { GlobalCronScheduler.Stop() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	first, err := RunHeadless(ctx, cr, HeadlessRequest{
		Prompt:    "How are you?",
		SessionID: "sess-headless",
		Stderr:    io.Discard,
	})
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if first.SessionID != "sess-headless" {
		t.Errorf("session = %q", first.SessionID)
	}
	if strings.Count(first.Result, "Mocked execution response") != 1 {
		t.Fatalf("result = %q", first.Result)
	}

	meta, err := GlobalSessionService.ListSavedSessions()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range meta {
		if m.ID == "sess-headless" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected sess-headless to be saved")
	}

	second, err := RunHeadless(ctx, cr, HeadlessRequest{
		Prompt:    "Continue",
		SessionID: "sess-headless",
		Stderr:    io.Discard,
	})
	if err != nil {
		t.Fatalf("resume run: %v", err)
	}
	if second.SessionID != "sess-headless" {
		t.Errorf("resumed session = %q", second.SessionID)
	}
	if !strings.Contains(second.Result, "Mocked execution response") {
		t.Errorf("resume result = %q", second.Result)
	}

	sessionPath := home + "/.iroha/sessions/sess-headless.json"
	data, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatalf("session file: %v", err)
	}
	if !strings.Contains(string(data), `"user_id": "`+DefaultUserID+`"`) {
		t.Fatalf("saved session should use the TUI user id %s", DefaultUserID)
	}
}

func TestHeadlessTimeoutEnforced(t *testing.T) {
	runner := &budgetHeadlessRunner{model: "test", block: true}
	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:    "hang",
		SessionID: "sess-timeout",
		Timeout:   40 * time.Millisecond,
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
	if !runner.deadlineSeen() {
		t.Fatal("Timeout > 0 should wrap the runner context with a deadline")
	}
	if res.Status != "timeout" {
		t.Errorf("status = %q, want timeout", res.Status)
	}
	if !res.IsError || res.Error == "" {
		t.Errorf("timeout result = %+v", res)
	}
	if res.DurationMS < 0 {
		t.Errorf("duration_ms = %d", res.DurationMS)
	}
}

func TestHeadlessZeroTimeoutKeepsCallerContext(t *testing.T) {
	runner := &budgetHeadlessRunner{model: "test", turns: 1}
	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:    "hi",
		SessionID: "sess-zero-timeout",
	})
	if err != nil {
		t.Fatal(err)
	}
	if runner.deadlineSeen() {
		t.Fatal("zero Timeout should not install a deadline")
	}
	if res.Status != "ok" {
		t.Errorf("status = %q, want ok", res.Status)
	}
}

func TestHeadlessMaxTurnsEnforced(t *testing.T) {
	runner := &budgetHeadlessRunner{model: "test", turns: 4}
	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:    "loop",
		SessionID: "sess-turns",
		MaxTurns:  2,
	})
	if err == nil {
		t.Fatal("expected max turns error")
	}
	if !strings.Contains(err.Error(), "max turns exceeded") {
		t.Fatalf("error = %v", err)
	}
	if !errors.Is(err, ErrHeadlessMaxTurns) {
		t.Fatalf("error = %v, want ErrHeadlessMaxTurns", err)
	}
	if res.Status != "error" {
		t.Errorf("status = %q, want error", res.Status)
	}
	if !res.IsError || !strings.Contains(res.Error, "max turns exceeded") {
		t.Errorf("max turns result = %+v", res)
	}
	if !strings.Contains(res.Result, "turn-1") || !strings.Contains(res.Result, "turn-2") {
		t.Errorf("partial result = %q", res.Result)
	}
}

func TestHeadlessMaxTurnsAllowsExactBudget(t *testing.T) {
	runner := &budgetHeadlessRunner{model: "test", turns: 2}
	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:    "ok",
		SessionID: "sess-turns-ok",
		MaxTurns:  2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ok" || res.IsError {
		t.Errorf("result = %+v", res)
	}
	if res.Result != "turn-1turn-2" {
		t.Errorf("result = %q", res.Result)
	}
}

func TestHeadlessJSONEnvelopeSuccess(t *testing.T) {
	runner := &budgetHeadlessRunner{model: "gpt-4o-mini", tokens: 12, turns: 1}
	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:    "hi",
		SessionID: "sess-json-ok",
	})
	if err != nil {
		t.Fatal(err)
	}
	got := decodeHeadlessJSON(t, res)
	requireJSONKeys(t, got, "type", "session_id", "model", "permission_mode", "result", "is_error", "tokens", "cost_usd", "status", "duration_ms")
	if got["status"] != "ok" {
		t.Errorf("status = %#v", got["status"])
	}
	if got["is_error"] != false {
		t.Errorf("is_error = %#v", got["is_error"])
	}
	if _, ok := got["error"]; ok {
		t.Errorf("success json should omit error: %#v", got)
	}
	if _, ok := got["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms = %#v", got["duration_ms"])
	}
	if res.DurationMS < 0 {
		t.Errorf("duration_ms = %d", res.DurationMS)
	}
}

func TestHeadlessJSONEnvelopeError(t *testing.T) {
	runner := &fakeHeadlessRunner{
		model:  "test",
		events: []*session.Event{textEvent("partial")},
		err:    fmt.Errorf("model unavailable"),
	}
	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:    "hi",
		SessionID: "sess-json-err",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	got := decodeHeadlessJSON(t, res)
	requireJSONKeys(t, got, "type", "session_id", "model", "permission_mode", "result", "is_error", "tokens", "cost_usd", "status", "duration_ms", "error")
	if got["status"] != "error" {
		t.Errorf("status = %#v", got["status"])
	}
	if got["is_error"] != true {
		t.Errorf("is_error = %#v", got["is_error"])
	}
	if got["error"] != "model unavailable" {
		t.Errorf("error = %#v", got["error"])
	}
}

func TestHeadlessJSONEnvelopeTimeout(t *testing.T) {
	runner := &budgetHeadlessRunner{model: "test", block: true}
	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:  "hang",
		Timeout: 30 * time.Millisecond,
	})
	if err == nil {
		t.Fatal("expected timeout")
	}
	got := decodeHeadlessJSON(t, res)
	requireJSONKeys(t, got, "status", "duration_ms", "error", "is_error")
	if got["status"] != "timeout" {
		t.Errorf("status = %#v", got["status"])
	}
	if got["is_error"] != true {
		t.Errorf("is_error = %#v", got["is_error"])
	}
}

func TestHeadlessTimeoutOnDoneOnly(t *testing.T) {
	runner := &cancelDoneHeadlessRunner{model: "test"}
	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:    "hang",
		SessionID: "sess-timeout-ondone",
		Timeout:   40 * time.Millisecond,
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
	if res.Status != "timeout" {
		t.Errorf("status = %q, want timeout", res.Status)
	}
	if !res.IsError {
		t.Errorf("is_error = false, want true: %+v", res)
	}
}

func TestHeadlessUpstreamDeadlineIsNotHeadlessTimeout(t *testing.T) {
	runner := &cancelDoneHeadlessRunner{model: "test"}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	res, err := RunHeadless(ctx, runner, HeadlessRequest{
		Prompt:    "hang",
		SessionID: "sess-upstream-deadline",
	})
	if err == nil {
		t.Fatal("expected deadline error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
	if res.Status != "error" {
		t.Errorf("status = %q, want error for upstream deadline", res.Status)
	}
	if !res.IsError {
		t.Errorf("is_error = false, want true: %+v", res)
	}
}

func TestHeadlessMaxTurnsStreamingToolCalls(t *testing.T) {
	events := streamingToolTurnEvents()

	limited := &sequenceHeadlessRunner{model: "test", events: events}
	res, err := RunHeadless(context.Background(), limited, HeadlessRequest{
		Prompt:    "edit",
		SessionID: "sess-stream-turns-1",
		MaxTurns:  1,
	})
	if err == nil {
		t.Fatal("MaxTurns=1 should reject a two-turn tool+answer sequence")
	}
	if !strings.Contains(err.Error(), "max turns exceeded") {
		t.Fatalf("error = %v", err)
	}
	if res.Status != "error" || !res.IsError {
		t.Errorf("result = %+v", res)
	}

	allowed := &sequenceHeadlessRunner{model: "test", events: events}
	res, err = RunHeadless(context.Background(), allowed, HeadlessRequest{
		Prompt:    "edit",
		SessionID: "sess-stream-turns-2",
		MaxTurns:  2,
	})
	if err != nil {
		t.Fatalf("MaxTurns=2 should allow tool turn + final answer: %v", err)
	}
	if res.Status != "ok" || res.IsError {
		t.Errorf("result = %+v", res)
	}
	if res.Result != "done" {
		t.Errorf("result = %q, want done", res.Result)
	}
}

func TestHeadlessConcurrentSafety(t *testing.T) {
	const n = 12
	var wg sync.WaitGroup
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			switch i % 3 {
			case 0:
				runner := &budgetHeadlessRunner{model: "test", turns: 1}
				res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
					Prompt:    fmt.Sprintf("ok-%d", i),
					SessionID: fmt.Sprintf("sess-ok-%d", i),
				})
				if err != nil {
					errCh <- fmt.Errorf("success run %d: %w", i, err)
					return
				}
				if res.Status != "ok" {
					errCh <- fmt.Errorf("success run %d status %q", i, res.Status)
				}
			case 1:
				runner := &budgetHeadlessRunner{model: "test", block: true}
				res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
					Prompt:  fmt.Sprintf("hang-%d", i),
					Timeout: 25 * time.Millisecond,
				})
				if err == nil || res.Status != "timeout" {
					errCh <- fmt.Errorf("timeout run %d: err=%v status=%q", i, err, res.Status)
				}
			default:
				runner := &budgetHeadlessRunner{model: "test", turns: 3}
				res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
					Prompt:   fmt.Sprintf("turns-%d", i),
					MaxTurns: 1,
				})
				if err == nil || res.Status != "error" || !strings.Contains(res.Error, "max turns exceeded") {
					errCh <- fmt.Errorf("max-turns run %d: err=%v result=%+v", i, err, res)
				}
			}
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Error(err)
	}
}

type holdHeadlessRunner struct {
	started chan struct{}
	release chan struct{}
}

func (h *holdHeadlessRunner) Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func()) {
	select {
	case <-h.started:
	default:
		close(h.started)
	}
	select {
	case <-h.release:
		onDone()
	case <-ctx.Done():
		onDone()
	}
}

func (h *holdHeadlessRunner) ModelName() string  { return "test" }
func (h *holdHeadlessRunner) GetTokenUsage() int { return 0 }

type rejectExecuteRunner struct{}

func (rejectExecuteRunner) Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func()) {
	onError(fmt.Errorf("runner should not execute"))
}

func (rejectExecuteRunner) ModelName() string  { return "test" }
func (rejectExecuteRunner) GetTokenUsage() int { return 0 }

func TestHeadlessQueuedLockTimeout(t *testing.T) {
	holder := &holdHeadlessRunner{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	holderDone := make(chan struct{})
	go func() {
		defer close(holderDone)
		_, _ = RunHeadless(context.Background(), holder, HeadlessRequest{
			Prompt:    "hold",
			SessionID: "sess-hold",
			Timeout:   2 * time.Second,
		})
	}()

	select {
	case <-holder.started:
	case <-time.After(2 * time.Second):
		t.Fatal("holder did not acquire the headless run lock")
	}

	start := time.Now()
	res, err := RunHeadless(context.Background(), &budgetHeadlessRunner{model: "test", turns: 1}, HeadlessRequest{
		Prompt:    "queued",
		SessionID: "sess-queued-timeout",
		Timeout:   40 * time.Millisecond,
	})
	elapsed := time.Since(start)

	close(holder.release)
	select {
	case <-holderDone:
	case <-time.After(2 * time.Second):
		t.Fatal("holder did not finish")
	}

	if err == nil {
		t.Fatal("queued call should time out while waiting for the lock")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want deadline exceeded", err)
	}
	if res.Status != "timeout" {
		t.Errorf("status = %q, want timeout", res.Status)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("queued timeout waited %s; Timeout must apply before lock acquisition", elapsed)
	}
}

func TestHeadlessQueuedParentCancel(t *testing.T) {
	holder := &holdHeadlessRunner{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	holderDone := make(chan struct{})
	go func() {
		defer close(holderDone)
		_, _ = RunHeadless(context.Background(), holder, HeadlessRequest{
			Prompt:    "hold",
			SessionID: "sess-hold-cancel",
			Timeout:   2 * time.Second,
		})
	}()

	select {
	case <-holder.started:
	case <-time.After(2 * time.Second):
		t.Fatal("holder did not acquire the headless run lock")
	}

	ctx, cancel := context.WithCancel(context.Background())
	queuedDone := make(chan struct{})
	var res HeadlessResult
	var err error
	go func() {
		defer close(queuedDone)
		res, err = RunHeadless(ctx, &budgetHeadlessRunner{model: "test", turns: 1}, HeadlessRequest{
			Prompt:    "queued",
			SessionID: "sess-queued-cancel",
		})
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case <-queuedDone:
	case <-time.After(500 * time.Millisecond):
		close(holder.release)
		t.Fatal("queued call ignored parent ctx cancellation while waiting for the lock")
	}

	close(holder.release)
	select {
	case <-holderDone:
	case <-time.After(2 * time.Second):
		t.Fatal("holder did not finish")
	}

	if err == nil {
		t.Fatal("queued call should fail when parent ctx is cancelled")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if res.Status != "error" {
		t.Errorf("status = %q, want error for parent cancellation", res.Status)
	}
}

type executeProbeRunner struct {
	mu     sync.Mutex
	called bool
}

func (r *executeProbeRunner) Execute(ctx context.Context, userID, sessionID, prompt string, onEvent func(*session.Event), onError func(error), onDone func()) {
	r.mu.Lock()
	r.called = true
	r.mu.Unlock()
	onError(fmt.Errorf("runner should not execute"))
}

func (r *executeProbeRunner) ModelName() string  { return "test" }
func (r *executeProbeRunner) GetTokenUsage() int { return 0 }

func (r *executeProbeRunner) executed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.called
}

func TestHeadlessCanceledContextDoesNotStartRunner(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	runner := &executeProbeRunner{}
	res, err := RunHeadless(ctx, runner, HeadlessRequest{
		Prompt:    "hi",
		SessionID: "sess-already-canceled",
	})
	if err == nil {
		t.Fatal("already-canceled context should fail without starting the runner")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if runner.executed() {
		t.Fatal("already-canceled context started the headless runner")
	}
	if !res.IsError || res.Status != "error" {
		t.Errorf("result = %+v", res)
	}

	// The capacity-1 gate must still be free for a later run.
	okRunner := &budgetHeadlessRunner{model: "test", turns: 1}
	okRes, okErr := RunHeadless(context.Background(), okRunner, HeadlessRequest{
		Prompt:    "after-cancel",
		SessionID: "sess-after-canceled",
	})
	if okErr != nil {
		t.Fatalf("gate should be released after canceled acquire: %v", okErr)
	}
	if okRes.Status != "ok" {
		t.Errorf("follow-up status = %q, want ok", okRes.Status)
	}
}

func TestHeadlessStaleCancelDoesNotAbortNextRun(t *testing.T) {
	Bridge.Reset()
	staleGen := Bridge.Generation()

	holder := &holdHeadlessRunner{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	done := make(chan struct{})
	var res HeadlessResult
	var err error
	go func() {
		defer close(done)
		res, err = RunHeadless(context.Background(), holder, HeadlessRequest{
			Prompt:    "hold",
			SessionID: "sess-stale-cancel",
			Timeout:   2 * time.Second,
		})
	}()

	select {
	case <-holder.started:
	case <-time.After(2 * time.Second):
		t.Fatal("holder did not start")
	}

	Bridge.CancelFor(staleGen)
	select {
	case <-Bridge.CancelChanRead():
		close(holder.release)
		t.Fatal("stale cancel from the previous generation closed the active headless CancelChan")
	default:
	}

	close(holder.release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("headless run did not finish after stale cancel")
	}
	if err != nil {
		t.Fatalf("headless run aborted by stale cancel: %v", err)
	}
	if res.Status != "ok" {
		t.Errorf("status = %q, want ok", res.Status)
	}
}

func TestHeadlessNegativeTimeoutAndMaxTurns(t *testing.T) {
	runner := rejectExecuteRunner{}

	res, err := RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:  "hi",
		Timeout: -1 * time.Millisecond,
	})
	if err == nil {
		t.Fatal("expected negative Timeout to be rejected")
	}
	if !strings.Contains(err.Error(), "Timeout must be >= 0") {
		t.Fatalf("timeout error = %v", err)
	}
	if !res.IsError || res.Status != "error" {
		t.Errorf("timeout result = %+v", res)
	}

	res, err = RunHeadless(context.Background(), runner, HeadlessRequest{
		Prompt:   "hi",
		MaxTurns: -3,
	})
	if err == nil {
		t.Fatal("expected negative MaxTurns to be rejected")
	}
	if !strings.Contains(err.Error(), "MaxTurns must be >= 0") {
		t.Fatalf("max turns error = %v", err)
	}
	if !res.IsError || res.Status != "error" {
		t.Errorf("max turns result = %+v", res)
	}
}
