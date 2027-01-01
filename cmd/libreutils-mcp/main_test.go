package main

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCLIValidationAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"--version"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("--version exit %d, stderr=%q", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "libreutils-mcp ") {
		t.Errorf("unexpected --version output: %q", stdout.String())
	}

	for _, args := range [][]string{
		{"--mode=invalid"},
		{"--categories=unknown"},
		{"--mode=compact", "--pin=does-not-exist"},
		{"--max-input-mb=0"},
		{"--inline-max-kb=0"},
		{"--timeout=0s"},
		{"stray-arg"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := run(t.Context(), args, strings.NewReader(""), &stdout, &stderr); code == 0 {
			t.Errorf("args %v succeeded, want non-zero exit", args)
		}
		if stdout.Len() != 0 {
			t.Errorf("args %v wrote to stdout: %q", args, stdout.String())
		}
	}
}

func TestCompiledBinaryStdioCleanJSONRPC(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "libreutils-mcp")
	buildCmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	rootDir := t.TempDir()
	stdin := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"json_formatter","arguments":{"operation":"format","text":"{\"b\":1,\"a\":2}","sort_keys":true}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"video_converter","arguments":{"operation":"transcode","target_format":"mp4"}}}`,
		``,
	}, "\n")

	cmd := exec.CommandContext(t.Context(), binPath, "--root", rootDir)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("binary run failed: %v\nstderr=%s", err, stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d stdout lines, want 5 (notification must emit nothing):\n%s", len(lines), stdout.String())
	}

	byID := make(map[int]map[string]any, len(lines))
	for i, line := range lines {
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("stdout line %d is not valid JSON: %v\nline=%q", i+1, err, line)
		}
		if msg["jsonrpc"] != "2.0" {
			t.Errorf("stdout line %d jsonrpc = %v, want 2.0", i+1, msg["jsonrpc"])
		}
		idFloat, _ := msg["id"].(float64)
		byID[int(idFloat)] = msg
	}

	// Verify tools/list returns all 57 tools by default.
	listResult, _ := byID[3]["result"].(map[string]any)
	toolList, _ := listResult["tools"].([]any)
	if len(toolList) != 57 {
		t.Fatalf("default tools/list returned %d tools, want 57", len(toolList))
	}

	// Verify json_formatter call succeeded.
	call4, _ := byID[4]["result"].(map[string]any)
	if call4["isError"] == true {
		t.Fatalf("json_formatter failed: %v", call4)
	}

	// Verify video_converter transcode returned structured unsupported_in_native.
	call5, _ := byID[5]["result"].(map[string]any)
	if call5["isError"] != true {
		t.Fatalf("video_converter transcode expected isError:true: %v", call5)
	}
	sc5, _ := call5["structuredContent"].(map[string]any)
	err5, _ := sc5["error"].(map[string]any)
	if err5["code"] != "unsupported_in_native" {
		t.Errorf("video_converter transcode error code = %v, want unsupported_in_native", err5["code"])
	}
}

func TestCompiledBinaryExitsCleanlyOnSIGTERM(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SIGTERM is Unix-specific")
	}
	binPath := filepath.Join(t.TempDir(), "libreutils-mcp")
	buildCmd := exec.CommandContext(t.Context(), "go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}

	cmd := exec.CommandContext(t.Context(), binPath, "--root", t.TempDir())
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdinPipe.Close() }()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	// Send one ping to confirm the server is live while keeping stdin open.
	if _, err := stdinPipe.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("binary exited with error on SIGTERM: %v (stderr=%q)", err, stderr.String())
		}
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("binary did not exit within 2s after SIGTERM while stdin remained open")
	}
}
