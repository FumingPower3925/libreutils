// Package passwordgenerator is the Password Generator tool: its catalog
// entry, its page and its script.
package passwordgenerator

import (
	_ "embed"

	"github.com/FumingPower3925/libreutils/internal/registry"
	"github.com/FumingPower3925/libreutils/pkg/tools/password"
)

//go:embed tool.js
var script []byte

// Tool is the catalog entry. The word list is published exactly as the Go
// package embeds it, so the page draws passphrases from the same words.
var Tool = registry.Tool{
	Slug:        "password-generator",
	Name:        "Password Generator",
	Description: "Generate random passwords and memorable passphrases with your browser's secure random source, and see exactly how strong they are.",
	Category:    registry.CategoryEncryption,
	Engine:      registry.EngineWebCrypto,
	Keywords:    []string{"password", "passphrase", "generator", "random", "csprng", "entropy", "diceware", "secure", "strong"},
	Page:        page,
	Script:      script,
	Data:        []registry.DataAsset{{Name: "wordlist.txt", Data: []byte(password.WordlistText())}},
	Ops: []registry.Op{
		{
			Name:        "password",
			Title:       "Generate Password",
			Description: "Generate a cryptographically random password and its exact policy entropy.",
			InputSchema: `{"type":"object","properties":{"length":{"type":"integer","description":"Password length (default 20)."},"uppercase":{"type":"boolean","description":"Include A-Z (default true)."},"lowercase":{"type":"boolean","description":"Include a-z (default true)."},"digits":{"type":"boolean","description":"Include 0-9 (default true)."},"symbols":{"type":"boolean","description":"Include symbols (default true)."},"exclude_ambiguous":{"type":"boolean","description":"Exclude visually ambiguous characters."}}}`,
			ReadOnly:    true,
		},
		{
			Name:        "passphrase",
			Title:       "Generate Passphrase",
			Description: "Generate a Diceware-style random passphrase and its exact entropy.",
			InputSchema: `{"type":"object","properties":{"words":{"type":"integer","description":"Word count (default 6)."},"separator":{"type":"string","description":"Word separator (default '-')."},"capitalize":{"type":"boolean","description":"Capitalize each word."},"include_number":{"type":"boolean","description":"Append a random number to one word."}}}`,
			ReadOnly:    true,
		},
	},
}
