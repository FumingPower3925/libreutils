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
	Ops: []registry.Op{
		{
			Name:        "parse",
			Title:       "Parse Cron Expression",
			Description: "Validate and explain a 5-field cron expression or macro and compute upcoming run times.",
			InputSchema: `{"type":"object","properties":{"expression":{"type":"string","description":"5-field cron expression or @macro."},"count":{"type":"integer","description":"Number of upcoming run times to compute (default 10, max 100)."},"zone":{"type":"string","description":"IANA time zone for run times (default UTC)."},"from":{"type":"string","description":"Optional RFC3339 reference start time."}},"required":["expression"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
		{
			Name:        "parse_crontab",
			Title:       "Parse Crontab File",
			Description: "Validate and explain every line of a crontab file.",
			InputSchema: `{"type":"object","properties":{"text":{"type":"string","description":"Crontab text."}},"required":["text"]}`,
			ReadOnly:    true,
			Idempotent:  true,
		},
	},
}
