package main

import (
	"context"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type syncBuilder struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuilder) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuilder) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// The first signal only cancels, so rollback can run; the third forces exit.
func TestInterruptContextCancelsFirstAndExitsOnThird(t *testing.T) {
	signals := make(chan os.Signal, interruptLimit)
	exited := make(chan int, 1)
	var stderr syncBuilder
	ctx := interruptContext(context.Background(), signals, &stderr, func(code int) { exited <- code })

	signals <- os.Interrupt
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("first signal must cancel the command context")
	}
	signals <- syscall.SIGTERM
	select {
	case code := <-exited:
		t.Fatalf("second signal must not exit, got exit(%d)", code)
	case <-time.After(50 * time.Millisecond):
	}
	signals <- os.Interrupt
	select {
	case code := <-exited:
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("third signal must force exit")
	}
	if !strings.Contains(stderr.String(), "forcefully exiting") {
		t.Fatalf("missing force-exit notice: %q", stderr.String())
	}
}
