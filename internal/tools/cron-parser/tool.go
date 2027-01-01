// Package cronparser is the Cron Expression and Crontab Validator tool: its
// catalog entry, its page and its script.
package cronparser

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. Expressions are read by a browser script;
// pkg/tools/crontool is the Go reference the script is held to by the tests.
var Tool = registry.Tool{
	Slug:        "cron-parser",
	Name:        "Cron Expression and Crontab Validator",
	Description: "Explain a cron expression in plain English, check it field by field, list its next 10 runs in UTC and your time zone, and validate a whole crontab.",
	Category:    registry.CategoryText,
	Engine:      registry.EngineJavaScript,
	Keywords:    []string{"cron", "crontab", "schedule", "scheduler", "expression", "parser", "validator", "explain", "next", "runs", "job", "jobs", "daily", "hourly", "weekly", "monthly", "linux", "unix", "timezone", "utc", "vixie", "minute", "hour"},
	Page:        page,
	Script:      script,
}
