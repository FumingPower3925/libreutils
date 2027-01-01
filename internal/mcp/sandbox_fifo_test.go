//go:build unix

package mcp

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestSandboxRejectsFIFOWithoutBlocking(t *testing.T) {
	rootDir := t.TempDir()
	fifoPath := filepath.Join(rootDir, "pipe.fifo")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}

	sb, err := OpenSandbox(rootDir, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sb.Close() }()

	done := make(chan error, 1)
	go func() {
		_, err := sb.ReadFile("pipe.fifo", 0)
		done <- err
	}()

	select {
	case err := <-done:
		var te *ToolError
		if !errors.As(err, &te) || te.Code != CodeInvalidInput {
			t.Fatalf("ReadFile(pipe.fifo) = %v, want invalid_input", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("ReadFile blocked on FIFO instead of rejecting non-regular file")
	}
}
