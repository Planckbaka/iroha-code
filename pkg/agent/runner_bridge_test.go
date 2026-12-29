package agent

import (
	"sync"
	"testing"
	"time"
)

func newTestBridge() *ConfirmationBridge {
	return &ConfirmationBridge{
		PromptChan:   make(chan string, 1),
		ResponseChan: make(chan string, 1),
		CancelChan:   make(chan struct{}),
	}
}

func TestBridgeCancelIdempotent(t *testing.T) {
	b := newTestBridge()

	b.Cancel()
	b.Cancel()
	b.Cancel()

	select {
	case <-b.CancelChanRead():
	default:
		t.Fatal("CancelChan should be closed after Cancel")
	}

	b.Reset()
	select {
	case <-b.CancelChanRead():
		t.Fatal("CancelChan should be open after Reset")
	default:
	}

	b.Cancel()
	b.Cancel()
	select {
	case <-b.CancelChanRead():
	default:
		t.Fatal("CancelChan should be closed after Cancel following Reset")
	}
}

func TestRunnerBridgeCancelConcurrent(t *testing.T) {
	b := newTestBridge()
	const n = 64
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			b.Cancel()
		}()
	}
	wg.Wait()

	select {
	case <-b.CancelChanRead():
	case <-time.After(time.Second):
		t.Fatal("concurrent Cancel should close CancelChan")
	}

	// A lingering caller after Reset must not panic, even if it races Cancel.
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.Cancel()
		b.Reset()
		b.Cancel()
		b.Cancel()
	}()
	b.Reset()
	b.Cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for lingering Cancel/Reset")
	}
}

func TestRunnerBridgeCancelAfterResetAndCancel(t *testing.T) {
	b := newTestBridge()
	for i := 0; i < 50; i++ {
		b.Cancel()
		b.Reset()
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			b.Cancel()
		}()
		go func() {
			defer wg.Done()
			b.Cancel()
		}()
		wg.Wait()
		select {
		case <-b.CancelChanRead():
		default:
			t.Fatalf("iteration %d: CancelChan should be closed", i)
		}
	}
}

func TestBridgeStaleCancelDoesNotCloseNextGeneration(t *testing.T) {
	b := newTestBridge()

	b.Reset()
	staleGen := b.Generation()
	b.CancelFor(staleGen)
	select {
	case <-b.CancelChanRead():
	default:
		t.Fatal("CancelFor should close the generation it was bound to")
	}

	b.Reset()
	nextCh := b.CancelChanRead()
	if b.Generation() == staleGen {
		t.Fatal("Reset should advance the cancel generation")
	}

	b.CancelFor(staleGen)
	select {
	case <-nextCh:
		t.Fatal("stale CancelFor from generation N closed generation N+1 CancelChan")
	default:
	}

	b.Cancel()
	select {
	case <-nextCh:
	case <-time.After(time.Second):
		t.Fatal("Cancel should still close the current generation")
	}
}

func TestBridgeCancelAndResetConcurrent(t *testing.T) {
	b := newTestBridge()
	const n = 128
	var wg sync.WaitGroup
	wg.Add(n * 2)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			b.Cancel()
		}()
		go func() {
			defer wg.Done()
			b.Reset()
		}()
	}
	wg.Wait()

	// The bridge must remain usable after overlapping Cancel and Reset.
	b.Reset()
	select {
	case <-b.CancelChanRead():
		t.Fatal("CancelChan should be open after a final Reset")
	default:
	}
	b.Cancel()
	select {
	case <-b.CancelChanRead():
	case <-time.After(time.Second):
		t.Fatal("CancelChan should close after Cancel following concurrent Reset")
	}
}
