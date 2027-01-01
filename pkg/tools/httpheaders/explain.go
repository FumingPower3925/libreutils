package httpheaders

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Levels say how a part of an explanation should be read.
const (
	LevelNone = ""
	LevelOK   = "ok"
	LevelWarn = "warn"
	LevelBad  = "bad"
)

// Part is one piece of the explanation of a header: a directive, a flag or a
// value.
type Part struct {
	Label string `json:"label"`
	Text  string `json:"text"`
	// Level is "", "ok", "warn" or "bad".
	Level string `json:"level"`
}

// Explained is a header in plain words.
type Explained struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Line  int    `json:"line"`
	// Known is true for a header this tool has an explanation for.
	Known   bool   `json:"known"`
	Summary string `json:"summary"`
	Parts   []Part `json:"parts"`
}

// splitOnce cuts at the first equals sign and returns the lower-cased name, the
// value without quotes around it, and whether there was a separator.
func splitOnce(s string) (name, value string, has bool) {
	before, after, found := strings.Cut(s, "=")
	value = trimASCII(after)
	if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
		value = value[1 : len(value)-1]
	}
	return lowerASCII(trimASCII(before)), value, found
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && lowerASCII(s[:len(prefix)]) == prefix
}

// Explain describes one header.
func Explain(h Header) Explained {
	key := lowerASCII(h.Name)
	e := Explained{Name: h.Name, Value: h.Value, Line: h.Line, Parts: []Part{}}
	if summary, ok := lookup(headerTable, key); ok {
		e.Known, e.Summary = true, summary
	} else if strings.HasPrefix(key, "x-") {
		e.Summary = "An extension header: names that start with X- are custom, so what it means depends on the site."
	} else {
		e.Summary = "A header this tool has no explanation for. Custom headers mean whatever the site says they mean."
	}
	switch key {
	case "content-security-policy", "content-security-policy-report-only":
		e.Parts = explainCSP(h.Value)
	case "strict-transport-security":
		e.Parts = explainHSTS(h.Value)
	case "cache-control":
		e.Parts = explainCacheControl(h.Value)
	case "set-cookie":
		e.Parts = explainSetCookie(h.Value)
	case "access-control-allow-origin":
		e.Parts = explainAllowOrigin(h.Value)
	case "access-control-allow-credentials":
		e.Parts = explainAllowCredentials(h.Value)
	case "access-control-allow-methods":
		e.Parts = explainList("Methods", "Allowed", h.Value)
	case "access-control-allow-headers":
		e.Parts = explainList("Headers", "Allowed", h.Value)
	case "access-control-expose-headers":
		e.Parts = explainList("Headers", "Readable by the page", h.Value)
	case "access-control-request-method":
		e.Parts = []Part{{"Method", "The real request will use " + h.Value + ".", LevelNone}}
	case "access-control-request-headers":
		e.Parts = explainList("Headers", "The real request wants to send", h.Value)
	case "access-control-max-age":
		e.Parts = explainMaxAge(h.Value)
	case "permissions-policy":
		e.Parts = explainPermissions(h.Value)
	case "x-frame-options":
		e.Parts = explainFrameOptions(h.Value)
	case "x-content-type-options":
		e.Parts = explainNoSniff(h.Value)
	case "etag":
		e.Parts = explainETag(h.Value)
	case "vary":
		e.Parts = explainVary(h.Value)
	case "referrer-policy":
		e.Parts = explainReferrer(h.Value)
	case "content-type":
		e.Parts = explainContentType(h.Value)
	case "content-length":
		e.Parts = explainContentLength(h.Value)
	case "server":
		e.Parts = explainServer(h.Value)
	case "x-powered-by":
		e.Parts = []Part{{"Technology", "The header names the framework behind the site, which tells attackers what to try. Remove it.", LevelWarn}}
	case "cross-origin-opener-policy", "cross-origin-embedder-policy", "cross-origin-resource-policy":
		e.Parts = explainIsolation(h.Value)
	case "x-xss-protection":
		e.Parts = explainXSS(h.Value)
	case "cookie":
		e.Parts = explainCookieHeader(h.Value)
	case "authorization":
		e.Parts = explainAuthorization(h.Value)
	case "content-disposition":
		e.Parts = explainDisposition(h.Value)
	}
	return e
}

// ExplainAll explains every header of a message, in the order they came.
func ExplainAll(m Message) []Explained {
	out := make([]Explained, len(m.Headers))
	for i, h := range m.Headers {
		out[i] = Explain(h)
	}
	return out
}

// --- Content-Security-Policy ---------------------------------------------------------

// A directive and its sources, as written in a policy.
type directive struct {
	name    string
	sources []string
}

func parseCSP(value string) []directive {
	var out []directive
	for _, d := range splitTrim(value, ";") {
		f := fields(d)
		out = append(out, directive{lowerASCII(f[0]), f[1:]})
	}
	return out
}

func hasSource(sources []string, want string) bool {
	for _, s := range sources {
		if lowerASCII(s) == want {
			return true
		}
	}
	return false
}

func hasPrefixSource(sources []string, prefixes ...string) bool {
	for _, s := range sources {
		for _, p := range prefixes {
			if hasPrefixFold(s, p) {
				return true
			}
		}
	}
	return false
}

// sourceRisks lists what is risky in the sources of one directive.
func sourceRisks(name string, sources []string) []string {
	var risks []string
	protected := hasPrefixSource(sources, "'nonce-", "'sha256-", "'sha384-", "'sha512-") || hasSource(sources, "'strict-dynamic'")
	switch name {
	case "default-src", "script-src", "script-src-elem", "script-src-attr":
		if hasSource(sources, "'unsafe-inline'") && !protected {
			risks = append(risks, "'unsafe-inline' lets any inline script run, so a script injected into the page runs too")
		}
		if hasSource(sources, "'unsafe-eval'") {
			risks = append(risks, "'unsafe-eval' lets the eval function and similar calls turn text into code")
		}
		if hasSource(sources, "*") {
			risks = append(risks, "* allows scripts from any origin")
		}
		if hasSource(sources, "data:") {
			risks = append(risks, "data: lets a script be written straight into a URL")
		}
		if hasSource(sources, "http:") {
			risks = append(risks, "http: allows scripts over an unencrypted connection")
		}
		if hasSource(sources, "https:") {
			risks = append(risks, "https: allows scripts from any HTTPS site")
		}
	case "style-src", "style-src-elem", "style-src-attr":
		if hasSource(sources, "'unsafe-inline'") && !protected {
			risks = append(risks, "'unsafe-inline' allows inline styles, which can be used to change the page or leak data")
		}
	case "frame-ancestors":
		if hasSource(sources, "*") {
			risks = append(risks, "* lets any site show this page in a frame")
		}
	case "object-src", "base-uri":
		if hasSource(sources, "*") {
			risks = append(risks, "* allows any origin")
		}
	}
	return risks
}

func describeSources(sources []string) string {
	parts := make([]string, len(sources))
	for i, s := range sources {
		lower := lowerASCII(s)
		meaning, ok := lookup(cspSourceTable, lower)
		switch {
		case ok:
		case strings.HasPrefix(lower, "'nonce-"):
			meaning = "code carrying this nonce"
		case strings.HasPrefix(lower, "'sha256-"), strings.HasPrefix(lower, "'sha384-"), strings.HasPrefix(lower, "'sha512-"):
			meaning = "code with this hash"
		case strings.HasPrefix(lower, "*."):
			meaning = "every subdomain of " + s[2:]
		default:
			meaning = "that address"
		}
		parts[i] = s + " (" + meaning + ")"
	}
	return strings.Join(parts, ", ")
}

func explainCSP(value string) []Part {
	parts := []Part{}
	seen := map[string]bool{}
	for _, d := range parseCSP(value) {
		if seen[d.name] {
			parts = append(parts, Part{d.name, "Repeated directive: browsers use only the first one.", LevelWarn})
			continue
		}
		seen[d.name] = true
		text, ok := lookup(cspTable, d.name)
		if !ok {
			text = "A directive this tool does not know."
		}
		if len(d.sources) > 0 {
			text += " Sources: " + describeSources(d.sources) + "."
		}
		level := LevelNone
		for _, risk := range sourceRisks(d.name, d.sources) {
			text += " Risk: " + risk + "."
			level = LevelWarn
		}
		parts = append(parts, Part{d.name, text, level})
	}
	return parts
}

// --- Strict-Transport-Security ------------------------------------------------------------

// hstsPolicy is what Strict-Transport-Security says.
type hstsPolicy struct {
	maxAge     int64
	hasMaxAge  bool
	validAge   bool
	subdomains bool
	preload    bool
}

func parseHSTS(value string) hstsPolicy {
	var p hstsPolicy
	for _, d := range splitTrim(value, ";") {
		name, val, _ := splitOnce(d)
		switch name {
		case "max-age":
			if !p.hasMaxAge {
				p.hasMaxAge = true
				p.maxAge, p.validAge = parseUint(val)
			}
		case "includesubdomains":
			p.subdomains = true
		case "preload":
			p.preload = true
		}
	}
	return p
}

const (
	halfYear = 15552000
	oneYear  = 31536000
)

func explainHSTS(value string) []Part {
	parts := []Part{}
	p := parseHSTS(value)
	seenAge := false
	for _, d := range splitTrim(value, ";") {
		name, _, _ := splitOnce(d)
		switch name {
		case "max-age":
			if seenAge {
				parts = append(parts, Part{"max-age", "Repeated directive: browsers use only the first one.", LevelWarn})
				continue
			}
			seenAge = true
			switch {
			case !p.validAge:
				parts = append(parts, Part{"max-age", "The value must be a whole number of seconds.", LevelBad})
			case p.maxAge == 0:
				parts = append(parts, Part{"max-age", "Remember HTTPS-only for " + secondsText(p.maxAge) + ". A value of 0 switches HSTS off.", LevelBad})
			case p.maxAge < halfYear:
				parts = append(parts, Part{"max-age", "Remember HTTPS-only for " + secondsText(p.maxAge) + ". That is short: use at least 180 days, and a year is common.", LevelWarn})
			default:
				parts = append(parts, Part{"max-age", "Remember HTTPS-only for " + secondsText(p.maxAge) + ".", LevelOK})
			}
		case "includesubdomains":
			parts = append(parts, Part{"includeSubDomains", "The rule also covers every subdomain.", LevelOK})
		case "preload":
			text := "The site agrees to be put on the HSTS preload lists of browsers. That needs a max-age of at least a year and includeSubDomains."
			level := LevelNone
			if !p.subdomains || p.maxAge < oneYear {
				text += " This header does not meet that."
				level = LevelWarn
			}
			parts = append(parts, Part{"preload", text, level})
		default:
			parts = append(parts, Part{name, "A directive this tool does not know.", LevelWarn})
		}
	}
	if !p.hasMaxAge {
		parts = append(parts, Part{"max-age", "Missing. Without it the header does nothing.", LevelBad})
	} else if !p.subdomains {
		parts = append(parts, Part{"includeSubDomains", "Not set: subdomains are not covered.", LevelNone})
	}
	return parts
}

// --- Cache-Control ----------------------------------------------------------------

func explainCacheControl(value string) []Part {
	parts := []Part{}
	for _, d := range splitTrim(value, ",") {
		name, val, has := splitOnce(d)
		text, ok := lookup(cacheTable, name)
		level := LevelNone
		switch {
		case !ok:
			text = "A directive this tool does not know."
			if has {
				text += " Value: " + val + "."
			}
		case name == "max-age", name == "s-maxage", name == "stale-while-revalidate", name == "stale-if-error", name == "max-stale", name == "min-fresh":
			if n, valid := parseUint(val); valid {
				text += " Here: " + secondsText(n) + "."
			} else if has || name != "max-stale" {
				text += " The value must be a whole number of seconds."
				level = LevelWarn
			}
		case has:
			text += " Value: " + val + "."
		}
		parts = append(parts, Part{name, text, level})
	}
	return parts
}

// --- Set-Cookie ----------------------------------------------------------------------

type cookieAttr struct {
	name  string
	value string
}

// cookie is a parsed Set-Cookie header.
type cookie struct {
	valid    bool
	name     string
	valueLen int
	attrs    []cookieAttr
}

func (c cookie) attr(name string) (string, bool) {
	for _, a := range c.attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

func (c cookie) has(name string) bool {
	_, ok := c.attr(name)
	return ok
}

func parseCookie(value string) cookie {
	segments := splitTrim(value, ";")
	if len(segments) == 0 {
		return cookie{}
	}
	eq := strings.IndexByte(segments[0], '=')
	if eq < 1 {
		return cookie{}
	}
	c := cookie{valid: true, name: trimASCII(segments[0][:eq]), valueLen: utf8.RuneCountInString(segments[0][eq+1:])}
	for _, segment := range segments[1:] {
		name, val, _ := splitOnce(segment)
		c.attrs = append(c.attrs, cookieAttr{name, val})
	}
	return c
}

// cookieProblems lists what is wrong with a cookie's flags, each with its
// level.
func cookieProblems(c cookie) []Part {
	var out []Part
	sameSite, hasSameSite := c.attr("samesite")
	sameSite = lowerASCII(sameSite)
	if !c.has("secure") {
		out = append(out, Part{"Secure", "Missing: the cookie is also sent over plain HTTP, where anyone on the network can read it.", LevelWarn})
	}
	if !c.has("httponly") {
		out = append(out, Part{"HttpOnly", "Missing: scripts on the page can read the cookie, so an injected script can steal it.", LevelWarn})
	}
	if !hasSameSite {
		out = append(out, Part{"SameSite", "Missing: the browser picks a default, usually Lax. Set it explicitly.", LevelWarn})
	}
	if hasSameSite && sameSite == "none" && !c.has("secure") {
		out = append(out, Part{"SameSite=None", "Browsers reject SameSite=None cookies that are not Secure.", LevelBad})
	}
	if hasPrefixFold(c.name, "__host-") {
		path, _ := c.attr("path")
		if !c.has("secure") || path != "/" || c.has("domain") {
			out = append(out, Part{"__Host- prefix", "A cookie named with __Host- must be Secure, have Path=/ and no Domain, or browsers reject it.", LevelBad})
		}
	} else if hasPrefixFold(c.name, "__secure-") && !c.has("secure") {
		out = append(out, Part{"__Secure- prefix", "A cookie named with __Secure- must be Secure, or browsers reject it.", LevelBad})
	}
	return out
}

func explainSetCookie(value string) []Part {
	c := parseCookie(value)
	if !c.valid {
		return []Part{{"Cookie", "There is no name=value pair at the start.", LevelBad}}
	}
	parts := []Part{{"Cookie", "Named " + c.name + ", with a value of " + strconv.Itoa(c.valueLen) + " characters.", LevelNone}}
	for _, a := range c.attrs {
		var text, level string
		level = LevelNone
		switch a.name {
		case "domain":
			text = "Sent to " + a.value + " and its subdomains."
		case "path":
			text = "Only sent for addresses under " + a.value + "."
		case "expires":
			text = "The cookie is deleted at " + a.value + "."
		case "max-age":
			if n, ok := parseUint(a.value); ok {
				text = "The cookie lives for " + secondsText(n) + "."
			} else {
				text, level = "The value must be a whole number of seconds.", LevelBad
			}
		case "secure":
			text, level = "Only sent over HTTPS.", LevelOK
		case "httponly":
			text, level = "Hidden from JavaScript, which limits what an injected script can steal.", LevelOK
		case "samesite":
			switch lowerASCII(a.value) {
			case "strict":
				text, level = "Never sent on cross-site requests.", LevelOK
			case "lax":
				text, level = "Sent when a link is followed from another site, not on other cross-site requests.", LevelOK
			case "none":
				text, level = "Sent on every cross-site request. Needs Secure.", LevelWarn
			default:
				text, level = "Not a valid value. Use Strict, Lax or None.", LevelBad
			}
		case "partitioned":
			text = "Stored separately for each top-level site (CHIPS)."
		case "priority":
			text = "A hint for which cookies to drop first: Low, Medium or High."
		default:
			text, level = "An attribute this tool does not know.", LevelWarn
		}
		parts = append(parts, Part{a.name, text, level})
	}
	return append(parts, cookieProblems(c)...)
}

// --- CORS ---------------------------------------------------------------------------

func explainAllowOrigin(value string) []Part {
	switch {
	case value == "*":
		return []Part{{"Any origin", "Every website may read this response with JavaScript, but not together with cookies.", LevelNone}}
	case value == "null":
		return []Part{{"null origin", "Sandboxed documents and local files send the null origin. Allowing it lets an attacker use one of them to read responses.", LevelWarn}}
	case strings.Contains(value, "://"):
		return []Part{{"Origin", "Only pages from " + value + " may read this response.", LevelOK}}
	}
	return []Part{{"Origin", "This is not an origin. It should look like https://example.com.", LevelBad}}
}

func explainAllowCredentials(value string) []Part {
	if value == "true" {
		return []Part{{"Credentials", "Cookies and HTTP authentication are sent, and the page may read the answer. The origin has to be named exactly, because * does not work with credentials.", LevelNone}}
	}
	return []Part{{"Credentials", "The only valid value is true. Leave the header out otherwise.", LevelBad}}
}

func explainList(label, verb, value string) []Part {
	if value == "*" {
		return []Part{{label, verb + ": everything. The * is not honoured when credentials are used.", LevelNone}}
	}
	items := splitTrim(value, ",")
	if len(items) == 0 {
		return []Part{{label, "The list is empty.", LevelWarn}}
	}
	return []Part{{label, verb + ": " + strings.Join(items, ", ") + ".", LevelNone}}
}

func explainMaxAge(value string) []Part {
	n, ok := parseUint(value)
	if !ok {
		return []Part{{"max-age", "The value must be a whole number of seconds.", LevelBad}}
	}
	return []Part{{"max-age", "The answer to the preflight may be cached for " + secondsText(n) + ". Browsers cap this: Chrome at 2 hours, Firefox at 24 hours.", LevelNone}}
}

// --- Permissions-Policy --------------------------------------------------------------

// allowlist is the value of one feature of Permissions-Policy.
func describeAllowlist(value string) (string, string) {
	inner := value
	if len(inner) >= 2 && inner[0] == '(' && inner[len(inner)-1] == ')' {
		inner = inner[1 : len(inner)-1]
	}
	items := fields(inner)
	if len(items) == 0 {
		return "Off for every origin, this page included.", LevelOK
	}
	level := LevelNone
	names := make([]string, len(items))
	for i, item := range items {
		switch item {
		case "*":
			names[i], level = "every origin", LevelWarn
		case "self":
			names[i] = "this origin"
		default:
			names[i] = strings.Trim(item, "\"")
		}
	}
	return "Allowed for " + strings.Join(names, ", ") + ".", level
}

func parsePermissions(value string) [][2]string {
	var out [][2]string
	for _, item := range splitTrim(value, ",") {
		name, val, has := splitOnce(item)
		if name == "" {
			continue
		}
		if !has {
			val = ""
		}
		out = append(out, [2]string{name, val})
	}
	return out
}

func explainPermissions(value string) []Part {
	parts := []Part{}
	for _, f := range parsePermissions(value) {
		text, level := describeAllowlist(f[1])
		intro := "A browser feature. "
		if what, ok := lookup(featureTable, f[0]); ok {
			intro = "Controls " + what + ". "
		}
		parts = append(parts, Part{f[0], intro + text, level})
	}
	return parts
}

// --- The small ones ----------------------------------------------------------------

func explainFrameOptions(value string) []Part {
	switch lower := lowerASCII(value); {
	case lower == "deny":
		return []Part{{"DENY", "The page cannot be shown in any frame.", LevelOK}}
	case lower == "sameorigin":
		return []Part{{"SAMEORIGIN", "Only pages of the same origin may show it in a frame.", LevelOK}}
	case strings.HasPrefix(lower, "allow-from"):
		return []Part{{"ALLOW-FROM", "Obsolete: browsers ignore it. Use frame-ancestors in a Content-Security-Policy.", LevelWarn}}
	}
	return []Part{{"Value", "Not a valid value. Use DENY or SAMEORIGIN.", LevelBad}}
}

func explainNoSniff(value string) []Part {
	if lowerASCII(value) == "nosniff" {
		return []Part{{"nosniff", "Browsers use the declared type and do not guess from the content.", LevelOK}}
	}
	return []Part{{"Value", "The only valid value is nosniff.", LevelWarn}}
}

func explainETag(value string) []Part {
	weak := strings.HasPrefix(value, "W/")
	tag := strings.TrimPrefix(value, "W/")
	parts := []Part{}
	if weak {
		parts = append(parts, Part{"Weak", "The content is equivalent, though not necessarily identical byte for byte.", LevelNone})
	} else {
		parts = append(parts, Part{"Strong", "The content is identical byte for byte.", LevelNone})
	}
	if len(tag) < 2 || tag[0] != '"' || tag[len(tag)-1] != '"' {
		parts = append(parts, Part{"Format", "An ETag has to be in double quotes.", LevelWarn})
	}
	return parts
}

func explainVary(value string) []Part {
	parts := []Part{}
	for _, item := range splitTrim(value, ",") {
		if item == "*" {
			parts = append(parts, Part{"*", "The response depends on more than headers, so shared caches cannot reuse it.", LevelWarn})
			continue
		}
		text := "Caches keep a separate copy for each value of this header."
		if why, ok := lookup(varyTable, lowerASCII(item)); ok {
			text = "Caches keep a separate copy for each value of it: " + why + "."
		}
		parts = append(parts, Part{item, text, LevelNone})
	}
	return parts
}

func referrerTokens(value string) []string {
	var out []string
	for _, t := range splitTrim(value, ",") {
		out = append(out, lowerASCII(t))
	}
	return out
}

func explainReferrer(value string) []Part {
	parts := []Part{}
	tokens := referrerTokens(value)
	for _, token := range tokens {
		text, ok := lookup(referrerTable, token)
		level := LevelNone
		switch {
		case !ok:
			text, level = "Not a valid policy.", LevelBad
		case token == "unsafe-url", token == "no-referrer-when-downgrade":
			level = LevelWarn
		}
		parts = append(parts, Part{token, text, level})
	}
	if len(tokens) > 1 {
		parts = append(parts, Part{"Fallbacks", "When several policies are listed, the browser uses the last one it understands.", LevelNone})
	}
	return parts
}

func explainContentType(value string) []Part {
	segments := splitTrim(value, ";")
	if len(segments) == 0 {
		return []Part{}
	}
	parts := []Part{{"Media type", lowerASCII(segments[0]) + ".", LevelNone}}
	for _, segment := range segments[1:] {
		name, val, _ := splitOnce(segment)
		switch name {
		case "charset":
			parts = append(parts, Part{"charset", "The text is decoded as " + val + ".", LevelNone})
		case "boundary":
			parts = append(parts, Part{"boundary", "Separates the parts of a multipart body.", LevelNone})
		default:
			parts = append(parts, Part{name, "Parameter " + name + " is set to " + val + ".", LevelNone})
		}
	}
	return parts
}

func explainContentLength(value string) []Part {
	if n, ok := parseUint(value); ok {
		return []Part{{"Size", strconv.FormatInt(n, 10) + " bytes.", LevelNone}}
	}
	return []Part{{"Size", "The value must be a whole number of bytes.", LevelBad}}
}

// hasDigit reports whether s holds an ASCII digit.
func hasDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if isDigit(s[i]) {
			return true
		}
	}
	return false
}

func explainServer(value string) []Part {
	if hasDigit(value) {
		return []Part{{"Version", "The header names a version, which tells attackers which known bugs to try.", LevelWarn}}
	}
	return []Part{{"Software", "The header names the server software without a version.", LevelNone}}
}

func explainIsolation(value string) []Part {
	token := lowerASCII(value)
	text, ok := lookup(isolationTable, token)
	switch {
	case !ok:
		return []Part{{"Value", "Not a value this tool knows.", LevelBad}}
	case token == "unsafe-none":
		return []Part{{token, text + " The protection is off.", LevelWarn}}
	}
	return []Part{{token, text, LevelNone}}
}

func explainXSS(value string) []Part {
	switch {
	case value == "0":
		return []Part{{"0", "Switches off the filter of old browsers, which is the recommended setting.", LevelOK}}
	case strings.HasPrefix(value, "1"):
		return []Part{{"1", "The filter was removed from modern browsers, and in old ones it could create holes. Send 0 and use a Content-Security-Policy.", LevelWarn}}
	}
	return []Part{{"Value", "Not a value browsers act on.", LevelWarn}}
}

func explainCookieHeader(value string) []Part {
	var names []string
	for _, pair := range splitTrim(value, ";") {
		name, _, _ := strings.Cut(pair, "=")
		names = append(names, trimASCII(name))
	}
	if len(names) == 0 {
		return []Part{}
	}
	word := "cookies"
	if len(names) == 1 {
		word = "cookie"
	}
	return []Part{{"Cookies", "Sends " + strconv.Itoa(len(names)) + " " + word + ": " + strings.Join(names, ", ") + ". Their values are not explained here.", LevelNone}}
}

func explainAuthorization(value string) []Part {
	f := fields(value)
	if len(f) == 0 {
		return []Part{}
	}
	scheme := f[0]
	if lowerASCII(scheme) == "basic" {
		return []Part{{scheme, "Basic credentials are a user name and password in base64, which is encoding and not encryption.", LevelWarn}}
	}
	return []Part{{scheme, "Credentials of the " + scheme + " scheme. Do not share them.", LevelNone}}
}

func explainDisposition(value string) []Part {
	segments := splitTrim(value, ";")
	if len(segments) == 0 {
		return []Part{}
	}
	parts := []Part{}
	switch lowerASCII(segments[0]) {
	case "attachment":
		parts = append(parts, Part{"attachment", "The browser saves the content as a file.", LevelNone})
	case "inline":
		parts = append(parts, Part{"inline", "The browser shows the content in the page.", LevelNone})
	default:
		parts = append(parts, Part{segments[0], "Not a disposition this tool knows.", LevelWarn})
	}
	for _, segment := range segments[1:] {
		name, val, _ := splitOnce(segment)
		if name == "filename" || name == "filename*" {
			parts = append(parts, Part{name, "Suggested file name: " + val + ".", LevelNone})
		}
	}
	return parts
}
