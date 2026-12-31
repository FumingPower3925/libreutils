package password

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
)

const (
	charsetLower   = "abcdefghijklmnopqrstuvwxyz"
	charsetUpper   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	charsetDigits  = "0123456789"
	charsetSymbols = "!@#$%^&*()-_=+[]{}|;:,.<>?"
	ambiguousChars = "Il1O0"
)

// PasswordOptions configures CSPRNG password generation.
type PasswordOptions struct {
	Length           int
	Uppercase        bool
	Lowercase        bool
	Digits           bool
	Symbols          bool
	ExcludeAmbiguous bool
}

// PassphraseOptions configures CSPRNG memorable passphrase generation.
type PassphraseOptions struct {
	Words         int
	Separator     string
	Capitalize    bool
	IncludeNumber bool
}

// EntropyReport summarizes estimated password strength.
type EntropyReport struct {
	Bits     float64 `json:"bits"`
	Strength string  `json:"strength"`
}

// GeneratePassword creates a cryptographically random password using crypto/rand.
func GeneratePassword(opts PasswordOptions) (string, error) {
	if opts.Length < 4 || opts.Length > 256 {
		return "", errors.New("password length must be between 4 and 256")
	}

	var sets []string
	if opts.Lowercase {
		sets = append(sets, filterAmbiguous(charsetLower, opts.ExcludeAmbiguous))
	}
	if opts.Uppercase {
		sets = append(sets, filterAmbiguous(charsetUpper, opts.ExcludeAmbiguous))
	}
	if opts.Digits {
		sets = append(sets, filterAmbiguous(charsetDigits, opts.ExcludeAmbiguous))
	}
	if opts.Symbols {
		sets = append(sets, filterAmbiguous(charsetSymbols, opts.ExcludeAmbiguous))
	}
	if len(sets) == 0 {
		return "", errors.New("at least one character set must be enabled")
	}

	var pool strings.Builder
	for _, s := range sets {
		pool.WriteString(s)
	}
	allChars := pool.String()
	if len(allChars) == 0 {
		return "", errors.New("character pool is empty")
	}

	out := make([]byte, 0, opts.Length)

	// Guarantee at least one character from each enabled set when length permits.
	for _, s := range sets {
		if len(out) >= opts.Length {
			break
		}
		idx, err := randIndex(len(s))
		if err != nil {
			return "", err
		}
		out = append(out, s[idx])
	}

	for len(out) < opts.Length {
		idx, err := randIndex(len(allChars))
		if err != nil {
			return "", err
		}
		out = append(out, allChars[idx])
	}

	// Unbiased Fisher-Yates shuffle using crypto/rand.
	for i := len(out) - 1; i > 0; i-- {
		j, err := randIndex(i + 1)
		if err != nil {
			return "", err
		}
		out[i], out[j] = out[j], out[i]
	}

	return string(out), nil
}

// GeneratePassphrase generates a memorable passphrase from the built-in wordlist.
func GeneratePassphrase(opts PassphraseOptions) (string, error) {
	if opts.Words < 5 || opts.Words > 12 {
		return "", errors.New("word count must be between 5 and 12")
	}
	sep := opts.Separator
	if sep == "" {
		sep = "-"
	}

	chosen := make([]string, opts.Words)
	for i := 0; i < opts.Words; i++ {
		idx, err := randIndex(len(wordlist))
		if err != nil {
			return "", err
		}
		w := wordlist[idx]
		if opts.Capitalize && len(w) > 0 {
			w = strings.ToUpper(w[:1]) + w[1:]
		}
		chosen[i] = w
	}

	if opts.IncludeNumber {
		num, err := randIndex(100)
		if err != nil {
			return "", err
		}
		pos, err := randIndex(len(chosen))
		if err != nil {
			return "", err
		}
		chosen[pos] = fmt.Sprintf("%s%d", chosen[pos], num)
	}

	return strings.Join(chosen, sep), nil
}

// EstimateEntropy calculates Shannon-style pool entropy in bits for a password.
func EstimateEntropy(pw string) EntropyReport {
	if pw == "" {
		return EntropyReport{Bits: 0, Strength: "Weak"}
	}
	var hasLower, hasUpper, hasDigit, hasSymbol bool
	for _, r := range pw {
		switch {
		case r >= 'a' && r <= 'z':
			hasLower = true
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= '0' && r <= '9':
			hasDigit = true
		default:
			hasSymbol = true
		}
	}
	pool := 0
	if hasLower {
		pool += 26
	}
	if hasUpper {
		pool += 26
	}
	if hasDigit {
		pool += 10
	}
	if hasSymbol {
		pool += 32
	}
	if pool == 0 {
		pool = 26
	}
	bits := float64(len([]rune(pw))) * math.Log2(float64(pool))
	strength := "Weak"
	switch {
	case bits >= 100:
		strength = "Very Strong"
	case bits >= 72:
		strength = "Strong"
	case bits >= 50:
		strength = "Good"
	case bits >= 32:
		strength = "Fair"
	}
	return EntropyReport{Bits: math.Round(bits*10) / 10, Strength: strength}
}

func filterAmbiguous(s string, exclude bool) string {
	if !exclude {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if !strings.ContainsRune(ambiguousChars, rune(s[i])) {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func randIndex(n int) (int, error) {
	if n <= 0 {
		return 0, errors.New("rand bound must be positive")
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}

// wordlist contains 256 clean, distinct, easy-to-type English words (8 bits per word).
var wordlist = [256]string{
	"acorn", "agate", "alder", "amber", "anchor", "anise", "anvil", "apple",
	"apron", "arbor", "arrow", "aspen", "atlas", "atoll", "autumn", "badge",
	"bamboo", "banjo", "barley", "basalt", "basin", "beacon", "beech", "berry",
	"birch", "bison", "bloom", "bluff", "boulder", "branch", "breeze", "bridge",
	"brook", "cairn", "canyon", "canvas", "cardamom", "cedar", "chalk", "chime",
	"cider", "cinder", "citron", "cliff", "clover", "cobalt", "comet", "compass",
	"copper", "coral", "crane", "creek", "crest", "cricket", "crocus", "crown",
	"crystal", "current", "cypress", "dagger", "dahlia", "dawn", "delta", "dewdrop",
	"dipper", "dolphin", "drift", "drum", "dune", "eagle", "ember", "emerald",
	"falcon", "fennel", "fern", "fiddle", "finch", "fjord", "flint", "flora",
	"flute", "forest", "fossil", "foxglove", "frost", "gale", "garden", "garnet",
	"geyser", "ginger", "glacier", "glade", "granite", "grove", "harbor", "harvest",
	"hawk", "hazel", "heather", "heron", "hickory", "hollow", "horizon", "ibis",
	"icicle", "indigo", "iris", "island", "ivory", "ivy", "jade", "jasmine",
	"jasper", "juniper", "kayak", "kelp", "kestrel", "kettle", "lagoon", "lantern",
	"larch", "lark", "laurel", "lavender", "ledge", "lemon", "lichen", "lilac",
	"linden", "linnet", "lotus", "lupine", "lynx", "magpie", "maple", "marble",
	"marsh", "meadow", "mesa", "meteor", "mica", "millet", "mint", "mist",
	"monarch", "moon", "moss", "mulberry", "myrtle", "nebula", "nectar", "nettle",
	"nutmeg", "oak", "oasis", "obsidian", "ochre", "olive", "onyx", "opal",
	"orchard", "orchid", "oriole", "osprey", "otter", "owl", "paddle", "palm",
	"panther", "papaya", "pebble", "pelican", "peony", "pepper", "perch", "petal",
	"pewter", "phoenix", "pine", "pipit", "plover", "plum", "poplar", "poppy",
	"prairie", "prism", "puffin", "quartz", "quail", "quince", "quiver", "radish",
	"rain", "raven", "reed", "reef", "ridge", "river", "robin", "rowan",
	"ruby", "saffron", "sage", "salmon", "sandal", "sapphire", "savanna", "sequoia",
	"shale", "shell", "sierra", "silver", "slate", "snowdrop", "sorrel", "sparrow",
	"spruce", "starling", "stone", "stream", "summit", "sundial", "swallow", "sycamore",
	"tamarind", "tanager", "thistle", "thrush", "thyme", "timber", "topaz", "torch",
	"torrent", "trail", "trillium", "trout", "tulip", "tundra", "turnip", "umber",
	"urchin", "valley", "velvet", "verbena", "violet", "walnut", "warbler", "willow",
	"wren", "yarrow", "yew", "zephyr", "zinnia", "zircon", "almond", "banyan",
}
