package jwttool

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

// Status kinds of a token's time claims.
const (
	StatusValid       = "valid"
	StatusExpired     = "expired"
	StatusNotYetValid = "not-yet-valid"
	StatusNoExpiry    = "no-expiry"
	StatusInvalid     = "invalid"
)

// Status says whether a token is within its validity period.
type Status struct {
	Kind string
	Text string
}

// Claim is one registered claim of a payload, explained.
type Claim struct {
	// Name is the claim, such as "exp".
	Name string
	// Meaning is what the claim is for.
	Meaning string
	// Value is the claim as text.
	Value string
	// UTC and Relative describe a NumericDate: "2018-01-18 01:30:22 UTC" and
	// "in 2h 14m" or "3d ago". Both are empty for other claims.
	UTC, Relative string
	// Problem is set for a time claim that is not a number in range.
	Problem string
}

// Analysis is what a payload says about itself.
type Analysis struct {
	Claims []Claim
	Status Status
}

// registered lists the registered claims in the order they are shown.
var registered = []struct{ name, meaning string }{
	{"iss", "Issuer: who created and signed the token"},
	{"sub", "Subject: who the token is about"},
	{"aud", "Audience: who the token is meant for"},
	{"exp", "Expiration time: the token is not valid from this moment on"},
	{"nbf", "Not before: the token is not valid until this moment"},
	{"iat", "Issued at: when the token was created"},
	{"jti", "JWT ID: a unique identifier of this token"},
}

// Meaning returns what a registered claim is for, or "" for any other name.
func Meaning(name string) string {
	for _, claim := range registered {
		if claim.name == name {
			return claim.meaning
		}
	}
	return ""
}

// RegisteredClaims lists the names of the registered claims, in display order.
func RegisteredClaims() []string {
	names := make([]string, len(registered))
	for i, claim := range registered {
		names[i] = claim.name
	}
	return names
}

// The range of dates every reader of NumericDate can show: the years 1 to 9999.
const (
	minDate = -62135596800
	maxDate = 253402300799
)

// FormatUTC writes seconds since the epoch as "2018-01-18 01:30:22 UTC".
func FormatUTC(seconds float64) string {
	return time.Unix(int64(math.Floor(seconds)), 0).UTC().Format("2006-01-02 15:04:05") + " UTC"
}

// FormatSpan writes a length of time with its two largest units, leaving out
// a unit that is zero: "3d 4h", "2h 14m", "45s", "3d".
func FormatSpan(seconds float64) string {
	total := int64(math.Floor(math.Abs(seconds)))
	units := []struct {
		name string
		size int64
	}{{"d", 86400}, {"h", 3600}, {"m", 60}, {"s", 1}}
	for i, unit := range units {
		if total < unit.size && i < len(units)-1 {
			continue
		}
		text := strconv.FormatInt(total/unit.size, 10) + unit.name
		if i < len(units)-1 {
			if rest := total % unit.size / units[i+1].size; rest > 0 {
				text += " " + strconv.FormatInt(rest, 10) + units[i+1].name
			}
		}
		return text
	}
	return "0s"
}

// FormatRelative says how far from now a moment is: "in 2h 14m" or "3d ago".
func FormatRelative(delta float64) string {
	if delta >= 0 {
		return "in " + FormatSpan(delta)
	}
	return FormatSpan(delta) + " ago"
}

// valueText shows a claim for reading: strings as they are, arrays of
// strings joined by commas, everything else as compact JSON.
func valueText(raw json.RawMessage) string {
	var text string
	if bytes.HasPrefix(raw, []byte(`"`)) && json.Unmarshal(raw, &text) == nil {
		return text
	}
	var list []json.RawMessage
	if bytes.HasPrefix(raw, []byte("[")) && json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		parts := make([]string, len(list))
		for i, item := range list {
			parts[i] = valueText(item)
		}
		return strings.Join(parts, ", ")
	}
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil {
		return string(raw)
	}
	return compact.String()
}

// numericDate reads raw as a NumericDate.
func numericDate(raw json.RawMessage) (float64, bool) {
	var number json.Number
	if json.Unmarshal(raw, &number) != nil || bytes.HasPrefix(bytes.TrimSpace(raw), []byte(`"`)) {
		return 0, false
	}
	value, err := number.Float64()
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	return value, true
}

// Analyze explains the registered claims of a payload and, from exp and nbf,
// says whether the token is valid at now. A payload that is not a JSON object
// has no claims.
func Analyze(payload []byte, now time.Time) Analysis {
	var object map[string]json.RawMessage
	if json.Unmarshal(payload, &object) != nil {
		return Analysis{Status: Status{Kind: StatusInvalid, Text: "The payload is not a JSON object"}}
	}
	nowSeconds := float64(now.UnixMilli()) / 1000

	var analysis Analysis
	dates := map[string]float64{}
	// invalid is the first of exp and nbf that is not a date; it decides the status.
	invalid := ""
	for _, entry := range registered {
		raw, ok := object[entry.name]
		if !ok {
			continue
		}
		claim := Claim{Name: entry.name, Meaning: entry.meaning, Value: valueText(raw)}
		if entry.name == "exp" || entry.name == "nbf" || entry.name == "iat" {
			date, ok := numericDate(raw)
			if !ok || date < minDate || date > maxDate {
				claim.Problem = "not a valid date: expected seconds since 1970"
				if entry.name != "iat" && invalid == "" {
					invalid = entry.name
				}
			} else {
				dates[entry.name] = date
				claim.UTC = FormatUTC(date)
				claim.Relative = FormatRelative(date - nowSeconds)
			}
		}
		analysis.Claims = append(analysis.Claims, claim)
	}

	exp, hasExp := dates["exp"]
	nbf, hasNbf := dates["nbf"]
	switch {
	case invalid != "":
		analysis.Status = Status{StatusInvalid, "Cannot tell: " + invalid + " is not a valid date"}
	case hasNbf && nbf > nowSeconds:
		analysis.Status = Status{StatusNotYetValid, "Not yet valid · starts " + FormatRelative(nbf-nowSeconds)}
	case hasExp && exp <= nowSeconds:
		analysis.Status = Status{StatusExpired, "Expired " + FormatSpan(nowSeconds-exp) + " ago"}
	case hasExp:
		analysis.Status = Status{StatusValid, "Valid · expires " + FormatRelative(exp-nowSeconds)}
	default:
		analysis.Status = Status{StatusNoExpiry, "No expiry: the token has no exp claim"}
	}
	return analysis
}
