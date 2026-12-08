package agent

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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
