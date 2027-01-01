package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultTimeout bounds each tool invocation.
	DefaultTimeout = 60 * time.Second
	// DefaultMaxLineBytes is the maximum length of a single stdio JSON-RPC line (64 MiB).
	DefaultMaxLineBytes = 64 << 20
)

// HandlerFunc executes an MCP tool call with raw JSON arguments.
type HandlerFunc func(ctx context.Context, args json.RawMessage) (CallResult, error)

// RegisteredTool pairs a tool definition with its handler.
type RegisteredTool struct {
	Def     ToolDef
	Handler HandlerFunc
}

// ServerOptions configures an MCP stdio Server.
type ServerOptions struct {
	Name         string
	Version      string
	Instructions string
	Timeout      time.Duration
	MaxLineBytes int
	Logger       io.Writer
}

type inflightCall struct {
	cancel    context.CancelFunc
	cancelled atomic.Bool
}

// Server serves MCP requests over newline-delimited JSON-RPC 2.0 stdio.
type Server struct {
	opts       ServerOptions
	defs       []ToolDef
	handlers   map[string]HandlerFunc
	sem        chan struct{}
	writeMu    sync.Mutex
	inflightMu sync.Mutex
	inflight   map[string]*inflightCall
}

// NewServer constructs an MCP Server with the provided options and tools.
// Tool order in tools/list preserves the registration order.
func NewServer(opts ServerOptions, tools []RegisteredTool) *Server {
	if opts.Name == "" {
		opts.Name = "libreutils-mcp"
	}
	if opts.Version == "" {
		opts.Version = BuildVersion()
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxLineBytes <= 0 {
		opts.MaxLineBytes = DefaultMaxLineBytes
	}
	if opts.Logger == nil {
		opts.Logger = io.Discard
	}

	defs := make([]ToolDef, 0, len(tools))
	handlers := make(map[string]HandlerFunc, len(tools))
	for _, t := range tools {
		defs = append(defs, t.Def)
		handlers[t.Def.Name] = t.Handler
	}

	concurrency := max(runtime.GOMAXPROCS(0), 4)
	return &Server{
		opts:     opts,
		defs:     defs,
		handlers: handlers,
		sem:      make(chan struct{}, concurrency),
		inflight: make(map[string]*inflightCall),
	}
}

// BuildVersion returns the compiled module version from Go build info.
func BuildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info == nil {
		return "dev"
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 7 {
			return "dev-" + s.Value[:7]
		}
	}
	return "dev"
}

// Tools returns a copy of the registered tool definitions.
func (s *Server) Tools() []ToolDef {
	out := make([]ToolDef, len(s.defs))
	copy(out, s.defs)
	return out
}

type readResult struct {
	line    []byte
	tooLong bool
	err     error
}

// Serve reads newline-delimited JSON-RPC 2.0 messages from in and writes
// responses to out until in reaches EOF or ctx is cancelled.
// out is strictly guarded so only protocol JSON lines are written to it.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	lines := make(chan readResult)
	go func() {
		defer close(lines)
		br := bufio.NewReaderSize(in, 64*1024)
		for {
			line, tooLong, err := readBoundedLine(br, s.opts.MaxLineBytes)
			select {
			case lines <- readResult{line: line, tooLong: tooLong, err: err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()

	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case item, ok := <-lines:
			if !ok {
				return nil
			}
			if item.err != nil && !errors.Is(item.err, io.EOF) {
				return item.err
			}
			if item.tooLong {
				if wErr := s.writeResponse(out, errorResponse(json.RawMessage("null"), ErrCodeInvalidRequest, fmt.Sprintf("request exceeds maximum line length of %d bytes", s.opts.MaxLineBytes))); wErr != nil {
					return wErr
				}
				if errors.Is(item.err, io.EOF) {
					return nil
				}
				continue
			}

			trimmed := bytes.TrimSpace(item.line)
			if len(trimmed) > 0 {
				msg := append([]byte(nil), trimmed...)
				if s.isImmediateControl(msg) {
					resp := s.ProcessMessage(ctx, msg)
					if len(resp) > 0 {
						if wErr := s.writeRawLine(out, resp); wErr != nil {
							return wErr
						}
					}
				} else {
					// Acquire concurrency slot before spawning so concurrent
					// requests cannot queue unbounded payloads in memory.
					select {
					case s.sem <- struct{}{}:
					case <-ctx.Done():
						return ctx.Err()
					}
					wg.Add(1)
					go func(payload []byte) {
						defer wg.Done()
						defer func() { <-s.sem }()
						resp := s.ProcessMessage(ctx, payload)
						if len(resp) > 0 {
							if wErr := s.writeRawLine(out, resp); wErr != nil {
								_, _ = fmt.Fprintf(s.opts.Logger, "libreutils-mcp: write error: %v\n", wErr)
							}
						}
					}(msg)
				}
			}

			if errors.Is(item.err, io.EOF) {
				return nil
			}
		}
	}
}

// isImmediateControl reports whether a message should be processed synchronously
// on the read loop (e.g., initialize, ping, notifications/cancelled) so
// cancellations take effect immediately without waiting on the worker semaphore.
func (s *Server) isImmediateControl(trimmed []byte) bool {
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var head struct {
		Method string `json:"method"`
	}
	if err := json.Unmarshal(trimmed, &head); err != nil {
		return true
	}
	switch head.Method {
	case "initialize", "notifications/initialized", "notifications/cancelled", "ping", "tools/list":
		return true
	default:
		return false
	}
}

// ProcessMessage decodes one JSON-RPC 2.0 message (single object or batch array)
// and returns the serialized JSON response line, or nil if no response should
// be emitted (for notifications).
func (s *Server) ProcessMessage(ctx context.Context, raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}

	// JSON-RPC 2.0 batch request array.
	if trimmed[0] == '[' {
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return mustMarshal(errorResponse(json.RawMessage("null"), ErrCodeParse, "parse error: "+err.Error()))
		}
		if len(items) == 0 {
			return mustMarshal(errorResponse(json.RawMessage("null"), ErrCodeInvalidRequest, "empty batch request"))
		}
		responses := make([]Response, 0, len(items))
		for _, item := range items {
			if resp := s.handleSingleRaw(ctx, item); resp != nil {
				responses = append(responses, *resp)
			}
		}
		if len(responses) == 0 {
			return nil
		}
		return mustMarshal(responses)
	}

	resp := s.handleSingleRaw(ctx, trimmed)
	if resp == nil {
		return nil
	}
	return mustMarshal(resp)
}

func (s *Server) handleSingleRaw(ctx context.Context, raw []byte) *Response {
	trimmed := bytes.TrimSpace(raw)
	if !json.Valid(trimmed) {
		return errorResponse(json.RawMessage("null"), ErrCodeParse, "parse error: invalid JSON")
	}
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errorResponse(json.RawMessage("null"), ErrCodeInvalidRequest, "invalid JSON-RPC 2.0 request: expected JSON object")
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return errorResponse(json.RawMessage("null"), ErrCodeInvalidRequest, "invalid JSON-RPC 2.0 request")
	}
	idRaw, hasID := obj["id"]
	var req Request
	if err := json.Unmarshal(trimmed, &req); err != nil {
		if !hasID {
			return nil
		}
		return errorResponse(idRaw, ErrCodeInvalidRequest, "invalid JSON-RPC 2.0 request")
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		if !hasID {
			return nil
		}
		return errorResponse(req.ID, ErrCodeInvalidRequest, "invalid JSON-RPC 2.0 request")
	}
	return s.dispatch(ctx, req)
}

func (s *Server) dispatch(ctx context.Context, req Request) *Response {
	switch req.Method {
	case "initialize":
		if req.IsNotification() {
			return nil
		}
		return s.handleInitialize(req)

	case "notifications/initialized":
		return nil

	case "notifications/cancelled":
		s.handleCancelled(req.Params)
		return nil

	case "ping":
		if req.IsNotification() {
			return nil
		}
		return &Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{},
		}

	case "tools/list":
		if req.IsNotification() {
			return nil
		}
		return &Response{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": s.defs,
			},
		}

	case "tools/call":
		return s.handleToolsCall(ctx, req)

	default:
		if req.IsNotification() {
			return nil
		}
		return errorResponse(req.ID, ErrCodeMethodNotFound, fmt.Sprintf("method not found: %s", req.Method))
	}
}

type initializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

func (s *Server) handleInitialize(req Request) *Response {
	var p initializeParams
	if len(req.Params) > 0 && string(bytes.TrimSpace(req.Params)) != "null" {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return errorResponse(req.ID, ErrCodeInvalidParams, "invalid initialize params: "+err.Error())
		}
	}

	result := map[string]any{
		"protocolVersion": NegotiateProtocolVersion(p.ProtocolVersion),
		"capabilities": map[string]any{
			"tools": map[string]any{
				"listChanged": false,
			},
		},
		"serverInfo": map[string]any{
			"name":    s.opts.Name,
			"version": s.opts.Version,
		},
	}
	if s.opts.Instructions != "" {
		result["instructions"] = s.opts.Instructions
	}
	return &Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
	}
}

type cancelledParams struct {
	RequestID json.RawMessage `json:"requestId"`
	Reason    string          `json:"reason,omitempty"`
}

func (s *Server) handleCancelled(raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var p cancelledParams
	if err := json.Unmarshal(raw, &p); err != nil || len(p.RequestID) == 0 {
		return
	}
	key := canonicalID(p.RequestID)
	s.inflightMu.Lock()
	call, ok := s.inflight[key]
	s.inflightMu.Unlock()
	if ok {
		call.cancelled.Store(true)
		call.cancel()
	}
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

func (s *Server) handleToolsCall(ctx context.Context, req Request) *Response {
	var p toolCallParams
	if len(req.Params) == 0 {
		if req.IsNotification() {
			return nil
		}
		return errorResponse(req.ID, ErrCodeInvalidParams, "missing tools/call params")
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		if req.IsNotification() {
			return nil
		}
		return errorResponse(req.ID, ErrCodeInvalidParams, "invalid tools/call params: "+err.Error())
	}
	if p.Name == "" {
		if req.IsNotification() {
			return nil
		}
		return errorResponse(req.ID, ErrCodeInvalidParams, "missing tool name")
	}
	handler, ok := s.handlers[p.Name]
	if !ok {
		if req.IsNotification() {
			return nil
		}
		return errorResponse(req.ID, ErrCodeInvalidParams, fmt.Sprintf("unknown tool: %s", p.Name))
	}

	args := bytes.TrimSpace(p.Arguments)
	if len(args) == 0 || bytes.Equal(args, []byte("null")) {
		args = json.RawMessage(`{}`)
	} else if args[0] != '{' {
		if req.IsNotification() {
			return nil
		}
		return errorResponse(req.ID, ErrCodeInvalidParams, "tool arguments must be a JSON object")
	}

	callCtx, cancel := context.WithTimeout(ctx, s.opts.Timeout)
	defer cancel()

	var entry *inflightCall
	if !req.IsNotification() {
		idKey := canonicalID(req.ID)
		entry = &inflightCall{cancel: cancel}
		s.inflightMu.Lock()
		s.inflight[idKey] = entry
		s.inflightMu.Unlock()
		defer func() {
			s.inflightMu.Lock()
			delete(s.inflight, idKey)
			s.inflightMu.Unlock()
		}()
	}

	res := s.invokeSafely(callCtx, p.Name, handler, args)
	if req.IsNotification() {
		return nil
	}
	if entry != nil && entry.cancelled.Load() {
		return nil
	}
	return &Response{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  res,
	}
}

func (s *Server) invokeSafely(ctx context.Context, name string, handler HandlerFunc, args json.RawMessage) (result CallResult) {
	defer func() {
		if r := recover(); r != nil {
			_, _ = fmt.Fprintf(s.opts.Logger, "libreutils-mcp: panic in tool %s: %v\n", name, r)
			result = ErrorResult(ErrInternal(fmt.Sprintf("internal error executing %s", name)))
		}
	}()

	res, err := handler(ctx, args)
	if err != nil {
		return ErrorResult(err)
	}
	if ctx.Err() != nil && !res.IsError {
		return ErrorResult(ErrInternal("request cancelled or timed out"))
	}
	return res
}

func (s *Server) writeResponse(out io.Writer, resp *Response) error {
	return s.writeRawLine(out, mustMarshal(resp))
}

func (s *Server) writeRawLine(out io.Writer, payload []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	buf := make([]byte, len(payload)+1)
	copy(buf, payload)
	buf[len(payload)] = '\n'
	_, err := out.Write(buf)
	return err
}

func errorResponse(id json.RawMessage, code int, msg string) *Response {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return &Response{
		JSONRPC: "2.0",
		ID:      id,
		Error: &RPCError{
			Code:    code,
			Message: msg,
		},
	}
}

func canonicalID(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	var v any
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return string(trimmed)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return string(trimmed)
	}
	return string(b)
}

func mustMarshal(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		fallback, _ := json.Marshal(errorResponse(json.RawMessage("null"), ErrCodeInternal, "response marshal error"))
		return fallback
	}
	return b
}

// readBoundedLine reads one '\n'-delimited line from br without allocating more
// than maxBytes. If the line exceeds maxBytes, it discards the remainder up to
// the next '\n' (or EOF) and returns tooLong=true.
func readBoundedLine(br *bufio.Reader, maxBytes int) (line []byte, tooLong bool, err error) {
	var buf []byte
	for {
		frag, readErr := br.ReadSlice('\n')
		if errors.Is(readErr, bufio.ErrBufferFull) {
			if !tooLong {
				if len(buf)+len(frag) > maxBytes {
					tooLong = true
					buf = nil
				} else {
					buf = append(buf, frag...)
				}
			}
			continue
		}
		if !tooLong {
			if len(buf)+len(frag) > maxBytes {
				tooLong = true
				buf = nil
			} else {
				buf = append(buf, frag...)
			}
		}
		return buf, tooLong, readErr
	}
}
