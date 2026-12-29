package agent

import (
	"sync"
	"time"
)

// ConfirmationBridge synchronizes the background agent runner and the foreground TUI
type ConfirmationBridge struct {
	PromptChan   chan string // Agent sends confirmation prompts here
	ResponseChan chan string // TUI sends user responses (y/n/always) here
	CancelChan   chan struct{}
	cancelMu     sync.Mutex
	canceled     bool
	gen          uint64
}

var Bridge = &ConfirmationBridge{
	PromptChan:   make(chan string, 1),
	ResponseChan: make(chan string, 1),
	CancelChan:   make(chan struct{}),
}

func (b *ConfirmationBridge) Reset() {
	b.resetAndGeneration()
}

// resetAndGeneration re-arms the bridge and returns the generation CancelFor
// must use so a late cancel from a previous run cannot close this run's channel.
func (b *ConfirmationBridge) resetAndGeneration() uint64 {
	b.cancelMu.Lock()
	defer b.cancelMu.Unlock()

	// Drain stale prompts
	for len(b.PromptChan) > 0 {
		<-b.PromptChan
	}
	// Drain stale responses
	for len(b.ResponseChan) > 0 {
		<-b.ResponseChan
	}
	// Reset CancelChan and re-arm Cancel for the next run.
	b.gen++
	b.CancelChan = make(chan struct{})
	b.canceled = false
	return b.gen
}

// Generation returns the cancel generation installed by the latest Reset.
func (b *ConfirmationBridge) Generation() uint64 {
	b.cancelMu.Lock()
	defer b.cancelMu.Unlock()
	return b.gen
}

func (b *ConfirmationBridge) CancelChanRead() <-chan struct{} {
	b.cancelMu.Lock()
	ch := b.CancelChan
	b.cancelMu.Unlock()
	return ch
}

func (b *ConfirmationBridge) Cancel() {
	b.cancelMu.Lock()
	defer b.cancelMu.Unlock()
	b.cancelLocked(b.gen)
}

// CancelFor closes CancelChan only when gen is still the active generation.
// A stale cancel from run N is a no-op after Reset has armed run N+1.
func (b *ConfirmationBridge) CancelFor(gen uint64) {
	b.cancelMu.Lock()
	defer b.cancelMu.Unlock()
	b.cancelLocked(gen)
}

func (b *ConfirmationBridge) cancelLocked(gen uint64) {
	if gen != b.gen || b.canceled || b.CancelChan == nil {
		return
	}
	close(b.CancelChan)
	b.canceled = true
}

// ToolStatus represents the real-time execution state of a tool
type ToolStatus struct {
	Name        string
	Args        any
	Running     bool
	Success     bool
	Error       error
	Duration    time.Duration
	StreamLines []string // incremental output lines (only for shell_run line-by-line streaming)
}

// ToolStatusBridge pipes tool status changes from the background runner to the foreground TUI
type ToolStatusBridge struct {
	StatusChan chan ToolStatus
	mu         sync.Mutex
	queue      []ToolStatus
	active     bool
}

var ToolBridge = &ToolStatusBridge{
	StatusChan: make(chan ToolStatus, 100),
}

func (tb *ToolStatusBridge) Send(status ToolStatus) {
	tb.mu.Lock()
	tb.queue = append(tb.queue, status)
	if !tb.active {
		tb.active = true
		go tb.drain()
	}
	tb.mu.Unlock()
}

func (tb *ToolStatusBridge) drain() {
	for {
		tb.mu.Lock()
		if len(tb.queue) == 0 {
			tb.active = false
			tb.mu.Unlock()
			return
		}
		status := tb.queue[0]
		tb.queue = tb.queue[1:]
		tb.mu.Unlock()

		// Blocking send in background worker ensures 100% delivery and order preservation
		tb.StatusChan <- status
	}
}
