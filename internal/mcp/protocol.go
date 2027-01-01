// Package mcp implements a pure-Go standard-library Model Context Protocol
// (MCP) JSON-RPC 2.0 server over newline-delimited stdio, together with a
// root-confined file I/O sandbox.
package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// JSON-RPC 2.0 standard error codes.
const (
	ErrCodeParse          = -32700
	ErrCodeInvalidRequest = -32600
	ErrCodeMethodNotFound = -32601
	ErrCodeInvalidParams  = -32602
	ErrCodeInternal       = -32603
)

// Machine-readable error codes returned inside CallResult.StructuredContent
// when a tool invocation fails with isError: true.
const (
	CodeInvalidInput        = "invalid_input"
	CodeUnsupportedInNative = "unsupported_in_native"
	CodeExists              = "exists"
	CodeTooLarge            = "too_large"
	CodePathDenied          = "path_denied"
	CodeInternal            = "internal"
)

// SupportedProtocolVersions lists MCP protocol versions accepted by the server,
// ordered newest first.
var SupportedProtocolVersions = []string{
	"2025-11-25",
	"2025-06-18",
	"2025-03-26",
	"2024-11-05",
}

// NegotiateProtocolVersion echoes requested if it is supported, otherwise
// returns the newest protocol version the server supports.
func NegotiateProtocolVersion(requested string) string {
	if slices.Contains(SupportedProtocolVersions, requested) {
		return requested
	}
	return SupportedProtocolVersions[0]
}

// Request is an incoming JSON-RPC 2.0 message (request or notification).
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// IsNotification reports whether r has no id member and therefore must not
// receive a response.
func (r Request) IsNotification() bool {
	return len(r.ID) == 0
}

// Response is an outgoing JSON-RPC 2.0 response.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError is a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// ToolAnnotations describes behavioral hints for an MCP tool.
type ToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    bool   `json:"readOnlyHint"`
	DestructiveHint bool   `json:"destructiveHint"`
	IdempotentHint  bool   `json:"idempotentHint"`
	OpenWorldHint   bool   `json:"openWorldHint"`
}

// ToolDef is one tool entry returned by tools/list.
type ToolDef struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	InputSchema json.RawMessage  `json:"inputSchema"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
}

// ContentItem is one element in CallResult.Content.
type ContentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// CallResult is the result payload returned by tools/call.
type CallResult struct {
	Content           []ContentItem `json:"content"`
	StructuredContent any           `json:"structuredContent,omitempty"`
	IsError           bool          `json:"isError,omitempty"`
}

// ToolError is a structured, machine-readable error returned by a tool handler.
type ToolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Path    string `json:"path,omitempty"`
}

// Error implements the error interface.
func (e *ToolError) Error() string {
	if e.Path != "" {
		return fmt.Sprintf("%s (%s): %s", e.Code, e.Path, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// WithPath attaches an offending argument path to the error.
func (e *ToolError) WithPath(path string) *ToolError {
	cp := *e
	cp.Path = path
	return &cp
}

// ErrInvalidInput constructs an invalid_input tool error.
func ErrInvalidInput(msg string) *ToolError {
	return &ToolError{Code: CodeInvalidInput, Message: msg}
}

// ErrUnsupportedInNative constructs an unsupported_in_native tool error.
func ErrUnsupportedInNative(msg string) *ToolError {
	return &ToolError{Code: CodeUnsupportedInNative, Message: msg}
}

// ErrExists constructs an exists tool error.
func ErrExists(msg string) *ToolError {
	return &ToolError{Code: CodeExists, Message: msg}
}

// ErrTooLarge constructs a too_large tool error.
func ErrTooLarge(msg string) *ToolError {
	return &ToolError{Code: CodeTooLarge, Message: msg}
}

// ErrPathDenied constructs a path_denied tool error.
func ErrPathDenied(msg string) *ToolError {
	return &ToolError{Code: CodePathDenied, Message: msg}
}

// ErrInternal constructs an internal tool error.
func ErrInternal(msg string) *ToolError {
	return &ToolError{Code: CodeInternal, Message: msg}
}

// SuccessResult builds a successful CallResult whose text content is compact
// JSON encoding of structured, alongside structuredContent.
func SuccessResult(structured any) (CallResult, error) {
	b, err := json.Marshal(structured)
	if err != nil {
		return CallResult{}, fmt.Errorf("marshaling tool result: %w", err)
	}
	return CallResult{
		Content:           []ContentItem{{Type: "text", Text: string(b)}},
		StructuredContent: structured,
	}, nil
}

// SuccessTextResult builds a successful CallResult with explicit text content
// and optional structured content.
func SuccessTextResult(text string, structured any) CallResult {
	return CallResult{
		Content:           []ContentItem{{Type: "text", Text: text}},
		StructuredContent: structured,
	}
}

// ErrorResult wraps an error as a structured MCP tool error result
// (isError: true) so clients and models can inspect the machine-readable code
// and self-correct.
func ErrorResult(err error) CallResult {
	var te *ToolError
	if !errors.As(err, &te) {
		te = &ToolError{
			Code:    CodeInvalidInput,
			Message: err.Error(),
		}
	}
	payload := map[string]any{
		"error": te,
	}
	b, mErr := json.Marshal(payload)
	text := te.Error()
	if mErr == nil {
		text = string(b)
	}
	return CallResult{
		Content:           []ContentItem{{Type: "text", Text: text}},
		StructuredContent: payload,
		IsError:           true,
	}
}
