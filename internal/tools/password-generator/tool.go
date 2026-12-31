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
}
