package mcptools

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/FumingPower3925/libreutils/internal/mcp"
)

func decodeArgs(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		trimmed = []byte(`{}`)
	}
	if err := json.Unmarshal(trimmed, dst); err != nil {
		return mcp.ErrInvalidInput("invalid arguments: " + err.Error())
	}
	return nil
}

func requireString(val, field string) error {
	if val == "" {
		return mcp.ErrInvalidInput(fmt.Sprintf("%s is required", field)).WithPath(field)
	}
	return nil
}

func requireNonEmptyTrimmed(val, field string) error {
	if strings.TrimSpace(val) == "" {
		return mcp.ErrInvalidInput(fmt.Sprintf("%s is required", field)).WithPath(field)
	}
	return nil
}

func boolOrDefaultTrue(ptr *bool) bool {
	if ptr == nil {
		return true
	}
	return *ptr
}

func intOrDefault(ptr *int, def int) int {
	if ptr == nil {
		return def
	}
	return *ptr
}

func stringOrDefault(val, def string) string {
	if val == "" {
		return def
	}
	return val
}

func parseSingleRune(s string) (rune, error) {
	if s == "" {
		return 0, nil
	}
	if s == `\t` {
		return '\t', nil
	}
	runes := []rune(s)
	if len(runes) != 1 {
		return 0, mcp.ErrInvalidInput(fmt.Sprintf("delimiter %q must be a single character", s)).WithPath("delimiter")
	}
	return runes[0], nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
