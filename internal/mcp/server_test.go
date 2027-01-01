package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func testTools() []RegisteredTool {
	return []RegisteredTool{
		{
			Def: ToolDef{
				Name:        "echo",
				Description: "Echoes text back.",
				InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
				Annotations: &ToolAnnotations{
					Title:          "Echo",
					ReadOnlyHint:   true,
					IdempotentHint: true,
				},
			},
			Handler: func(_ context.Context, args json.RawMessage) (CallResult, error) {
				var in struct {
					Text string `json:"text"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return CallResult{}, ErrInvalidInput(err.Error())
				}
				if in.Text == "" {
					return CallResult{}, ErrInvalidInput("text is required").WithPath("text")
				}
				return SuccessResult(map[string]any{"echo": in.Text})
			},
		},
		{
			Def: ToolDef{
				Name:        "panic_tool",
				Description: "Triggers a panic to test recovery.",
				InputSchema: json.RawMessage(`{"type":"object"}`),
			},
			Handler: func(_ context.Context, _ json.RawMessage) (CallResult, error) {
				panic("boom")
			},
		},
		{
			Def: ToolDef{
				Name:        "slow_tool",
				Description: "Waits until context is cancelled.",
				InputSchema: json.RawMessage(`{"type":"object"}`),
			},
			Handler: func(ctx context.Context, _ json.RawMessage) (CallResult, error) {
				<-ctx.Done()
				return CallResult{}, ErrInternal("cancelled")
			},
		},
	}
}

func decodeResp(t *testing.T, raw []byte) Response {
	t.Helper()
	var resp Response
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("invalid JSON response %q: %v", string(raw), err)
	}
	return resp
}

func TestInitializeVersionNegotiation(t *testing.T) {
	srv := NewServer(ServerOptions{
		Name:         "libreutils-mcp",
		Version:      "0.4.0",
		Instructions: "Offline tools.",
	}, testTools())

	for _, tc := range []struct {
		name      string
		requested string
		want      string
	}{
		{"newest", "2025-11-25", "2025-11-25"},
		{"june 2025", "2025-06-18", "2025-06-18"},
		{"march 2025", "2025-03-26", "2025-03-26"},
		{"nov 2024", "2024-11-05", "2024-11-05"},
		{"unsupported future", "2099-01-01", "2025-11-25"},
		{"empty", "", "2025-11-25"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + tc.requested + `"}}`
			raw := srv.ProcessMessage(t.Context(), []byte(req))
			resp := decodeResp(t, raw)
			if resp.Error != nil {
				t.Fatalf("unexpected error: %+v", resp.Error)
			}
			m, ok := resp.Result.(map[string]any)
			if !ok {
				t.Fatalf("result is not an object: %T", resp.Result)
			}
			if got := m["protocolVersion"]; got != tc.want {
				t.Errorf("protocolVersion = %v, want %q", got, tc.want)
			}
			caps, _ := m["capabilities"].(map[string]any)
			toolsCap, _ := caps["tools"].(map[string]any)
			if toolsCap["listChanged"] != false {
				t.Errorf("capabilities.tools.listChanged = %v, want false", toolsCap["listChanged"])
			}
			info, _ := m["serverInfo"].(map[string]any)
			if info["name"] != "libreutils-mcp" || info["version"] != "0.4.0" {
				t.Errorf("serverInfo = %v", info)
			}
			if m["instructions"] != "Offline tools." {
				t.Errorf("instructions = %v", m["instructions"])
			}
		})
	}
}

func TestProtocolMethodsAndErrors(t *testing.T) {
	srv := NewServer(ServerOptions{Version: "test"}, testTools())

	t.Run("ping", func(t *testing.T) {
		raw := srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":"p1","method":"ping"}`))
		resp := decodeResp(t, raw)
		if resp.Error != nil || string(resp.ID) != `"p1"` {
			t.Fatalf("ping failed: %+v", resp)
		}
	})

	t.Run("tools/list", func(t *testing.T) {
		raw := srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
		resp := decodeResp(t, raw)
		if resp.Error != nil {
			t.Fatalf("tools/list error: %+v", resp.Error)
		}
		res, _ := resp.Result.(map[string]any)
		list, _ := res["tools"].([]any)
		if len(list) != 3 {
			t.Fatalf("got %d tools, want 3", len(list))
		}
	})

	t.Run("tools/call success", func(t *testing.T) {
		raw := srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hello"}}}`))
		resp := decodeResp(t, raw)
		if resp.Error != nil {
			t.Fatalf("tools/call error: %+v", resp.Error)
		}
		res, _ := resp.Result.(map[string]any)
		if res["isError"] == true {
			t.Fatalf("unexpected isError result: %v", res)
		}
		sc, _ := res["structuredContent"].(map[string]any)
		if sc["echo"] != "hello" {
			t.Errorf("structuredContent = %v", sc)
		}
	})

	t.Run("tools/call structured tool error", func(t *testing.T) {
		raw := srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"echo","arguments":{}}}`))
		resp := decodeResp(t, raw)
		if resp.Error != nil {
			t.Fatalf("tool validation error should return isError result, not RPC error: %+v", resp.Error)
		}
		res, _ := resp.Result.(map[string]any)
		if res["isError"] != true {
			t.Fatalf("expected isError:true, got %v", res)
		}
		sc, _ := res["structuredContent"].(map[string]any)
		errObj, _ := sc["error"].(map[string]any)
		if errObj["code"] != CodeInvalidInput || errObj["path"] != "text" {
			t.Errorf("error payload = %v", errObj)
		}
	})

	t.Run("unknown tool returns -32602", func(t *testing.T) {
		raw := srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"missing","arguments":{}}}`))
		resp := decodeResp(t, raw)
		if resp.Error == nil || resp.Error.Code != ErrCodeInvalidParams {
			t.Fatalf("got %+v, want -32602", resp.Error)
		}
	})

	t.Run("unknown method returns -32601", func(t *testing.T) {
		raw := srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":6,"method":"resources/list"}`))
		resp := decodeResp(t, raw)
		if resp.Error == nil || resp.Error.Code != ErrCodeMethodNotFound {
			t.Fatalf("got %+v, want -32601", resp.Error)
		}
	})

	t.Run("malformed JSON returns -32700", func(t *testing.T) {
		raw := srv.ProcessMessage(t.Context(), []byte(`{not valid json`))
		resp := decodeResp(t, raw)
		if resp.Error == nil || resp.Error.Code != ErrCodeParse || string(resp.ID) != "null" {
			t.Fatalf("got %+v, want -32700 with id null", resp)
		}
	})

	t.Run("valid JSON non-object scalars return -32600", func(t *testing.T) {
		for _, scalar := range []string{`123`, `"hello"`, `true`, `null`} {
			raw := srv.ProcessMessage(t.Context(), []byte(scalar))
			resp := decodeResp(t, raw)
			if resp.Error == nil || resp.Error.Code != ErrCodeInvalidRequest || string(resp.ID) != "null" {
				t.Errorf("scalar %s: got %+v, want -32600 with id null", scalar, resp)
			}
		}
	})

	t.Run("notifications and malformed notifications receive no reply", func(t *testing.T) {
		for _, msg := range []string{
			`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
			`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":99}}`,
			`{"jsonrpc":"2.0","method":"unknown/notification"}`,
			`{"jsonrpc":"2.0","method":""}`,
			`{"jsonrpc":"1.0","method":"ping"}`,
			`{"jsonrpc":"2.0","method":123}`,
		} {
			if raw := srv.ProcessMessage(t.Context(), []byte(msg)); raw != nil {
				t.Errorf("notification %s returned reply %q", msg, string(raw))
			}
		}
	})

	t.Run("panic recovery returns internal error result", func(t *testing.T) {
		raw := srv.ProcessMessage(t.Context(), []byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"panic_tool","arguments":{}}}`))
		resp := decodeResp(t, raw)
		if resp.Error != nil {
			t.Fatalf("panic returned RPC error %+v, want isError result", resp.Error)
		}
		res, _ := resp.Result.(map[string]any)
		if res["isError"] != true {
			t.Fatalf("expected isError:true, got %v", res)
		}
		sc, _ := res["structuredContent"].(map[string]any)
		errObj, _ := sc["error"].(map[string]any)
		if errObj["code"] != CodeInternal {
			t.Errorf("error code = %v, want %q", errObj["code"], CodeInternal)
		}
	})

	t.Run("batch request", func(t *testing.T) {
		batch := `[{"jsonrpc":"2.0","id":10,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":11,"method":"ping"}]`
		raw := srv.ProcessMessage(t.Context(), []byte(batch))
		var resps []Response
		if err := json.Unmarshal(raw, &resps); err != nil {
			t.Fatalf("batch response parse error: %v", err)
		}
		if len(resps) != 2 {
			t.Fatalf("got %d batch responses, want 2", len(resps))
		}
	})
}

func TestServeCancellationAndOversizedLine(t *testing.T) {
	srv := NewServer(ServerOptions{
		Version:      "test",
		Timeout:      5 * time.Second,
		MaxLineBytes: 512,
	}, testTools())

	t.Run("cancellation via notifications/cancelled suppresses stale response", func(t *testing.T) {
		pr, pw := io.Pipe()
		var out bytes.Buffer
		done := make(chan error, 1)
		go func() {
			done <- srv.Serve(t.Context(), pr, &out)
		}()

		_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","id":42,"method":"tools/call","params":{"name":"slow_tool","arguments":{}}}`+"\n")
		// Give slow_tool a brief moment to register in inflight.
		time.Sleep(30 * time.Millisecond)
		_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":42,"reason":"user cancelled"}}`+"\n")
		_ = pw.Close()

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("Serve error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("Serve did not finish after cancellation")
		}

		if got := strings.TrimSpace(out.String()); got != "" {
			t.Errorf("expected no stale response for cancelled request, got %q", got)
		}
	})

	t.Run("Serve exits promptly on context cancellation with open stdin", func(t *testing.T) {
		pr, pw := io.Pipe()
		defer func() { _ = pw.Close() }()
		ctx, cancel := context.WithCancel(t.Context())
		var out bytes.Buffer
		done := make(chan error, 1)
		go func() {
			done <- srv.Serve(ctx, pr, &out)
		}()

		time.Sleep(20 * time.Millisecond)
		cancel()

		select {
		case err := <-done:
			if err == nil {
				t.Fatal("expected context.Canceled error, got nil")
			}
		case <-time.After(time.Second):
			t.Fatal("Serve remained blocked on stdin after context cancellation")
		}
	})

	t.Run("oversized line rejected without crashing subsequent requests", func(t *testing.T) {
		huge := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"pad":"` + strings.Repeat("x", 1024) + `"}}` + "\n"
		normal := `{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n"

		var out bytes.Buffer
		if err := srv.Serve(t.Context(), strings.NewReader(huge+normal), &out); err != nil {
			t.Fatalf("Serve error: %v", err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 2 {
			t.Fatalf("got %d lines, want 2: %q", len(lines), out.String())
		}
		first := decodeResp(t, []byte(lines[0]))
		if first.Error == nil || first.Error.Code != ErrCodeInvalidRequest {
			t.Errorf("first line = %+v, want -32600", first)
		}
		second := decodeResp(t, []byte(lines[1]))
		if second.Error != nil || string(second.ID) != "2" {
			t.Errorf("second line = %+v, want clean ping response id 2", second)
		}
	})
}

func FuzzRequest(f *testing.F) {
	seeds := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`,
		`{bad json`,
		`[]`,
		`null`,
		``,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	srv := NewServer(ServerOptions{Version: "fuzz", Timeout: time.Second}, testTools())
	f.Fuzz(func(t *testing.T, data []byte) {
		out := srv.ProcessMessage(t.Context(), data)
		if len(out) > 0 && !json.Valid(out) {
			t.Fatalf("ProcessMessage produced invalid JSON: %q", string(out))
		}
	})
}
