package httpheaders

import (
	"strconv"
	"strings"
)

// Levels of a finding, besides the levels of a part: "info" is for notes
// that do not count against the score.
const LevelInfo = "info"

// Finding is one result of the security audit.
type Finding struct {
	// Check names the check it belongs to, such as "hsts".
	Check string `json:"check"`
	// Level is "ok", "warn", "bad" or "info".
	Level string `json:"level"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Audit is the security posture of a response.
type Audit struct {
	// Applicable is false when there is nothing to grade: a request, or no
	// headers at all.
	Applicable bool `json:"applicable"`
	// Score is out of 100.
	Score int `json:"score"`
	// Grade is A+, A, B, C, D or F.
	Grade    string `json:"grade"`
	Headline string `json:"headline"`
	// Findings lists every check's verdict first and its details after it.
	Findings []Finding `json:"findings"`
	// Present and Missing split the security headers by whether the
	// response sent them.
	Present []string `json:"present"`
	Missing []string `json:"missing"`
}

// SecurityHeaders are the headers the audit looks for, in the order it lists
// them.
var SecurityHeaders = []string{
	"Strict-Transport-Security",
	"Content-Security-Policy",
	"X-Content-Type-Options",
	"X-Frame-Options",
	"Referrer-Policy",
	"Permissions-Policy",
	"Cross-Origin-Opener-Policy",
}

// weights is how many points each check is worth. A check that passes earns
// them all, one with a warning half, and a failed one none.
var weights = []struct {
	check  string
	points int
}{
	{"hsts", 20}, {"csp", 24}, {"nosniff", 10}, {"framing", 10}, {"referrer", 10},
	{"permissions", 6}, {"coop", 6}, {"cookies", 8}, {"cors", 4}, {"disclosure", 2},
}

func finding(check, level, title, text string) Finding {
	return Finding{Check: check, Level: level, Title: title, Text: text}
}

// verdict is a check's finding first, then its details, and the level that
// counts for the score.
type verdict struct {
	level    string
	findings []Finding
}

func worst(levels ...string) string {
	rank := map[string]int{LevelOK: 0, LevelInfo: 0, LevelWarn: 1, LevelBad: 2}
	out := LevelOK
	for _, l := range levels {
		if rank[l] > rank[out] {
			out = l
		}
	}
	return out
}

func auditHSTS(m Message) verdict {
	h, ok := m.Get("strict-transport-security")
	if !ok {
		return verdict{LevelBad, []Finding{finding("hsts", LevelBad, "Strict-Transport-Security is missing",
			"Browsers may start on plain HTTP, so someone on the network can downgrade or intercept the first request. Send Strict-Transport-Security: max-age=31536000; includeSubDomains.")}}
	}
	p := parseHSTS(h.Value)
	switch {
	case !p.hasMaxAge || !p.validAge:
		return verdict{LevelBad, []Finding{finding("hsts", LevelBad, "HSTS has no valid max-age", "Without a max-age in whole seconds the header does nothing.")}}
	case p.maxAge == 0:
		return verdict{LevelBad, []Finding{finding("hsts", LevelBad, "HSTS is switched off", "max-age=0 tells browsers to forget the rule.")}}
	case p.maxAge < halfYear:
		return verdict{LevelWarn, []Finding{finding("hsts", LevelWarn, "HSTS max-age is short", "It is "+secondsText(p.maxAge)+". Use at least 180 days, and a year is common.")}}
	}
	v := verdict{LevelOK, []Finding{finding("hsts", LevelOK, "HSTS is on for "+humanDuration(p.maxAge), "Browsers will use HTTPS only for this site for "+secondsText(p.maxAge)+".")}}
	if !p.subdomains {
		v.findings = append(v.findings, finding("hsts", LevelInfo, "HSTS does not cover subdomains", "Add includeSubDomains if every subdomain can be served over HTTPS."))
	}
	return v
}

// enforcedCSP is the first enforcing policy, if there is one.
func enforcedCSP(m Message) ([]directive, bool) {
	h, ok := m.Get("content-security-policy")
	if !ok {
		return nil, false
	}
	return parseCSP(h.Value), true
}

func findDirective(ds []directive, name string) (directive, bool) {
	for _, d := range ds {
		if d.name == name {
			return d, true
		}
	}
	return directive{}, false
}

func auditCSP(m Message) verdict {
	ds, ok := enforcedCSP(m)
	if !ok {
		if _, report := m.Get("content-security-policy-report-only"); report {
			return verdict{LevelWarn, []Finding{finding("csp", LevelWarn, "Content-Security-Policy is report-only",
				"The policy reports violations and blocks nothing. Switch to Content-Security-Policy once the reports are clean.")}}
		}
		return verdict{LevelBad, []Finding{finding("csp", LevelBad, "Content-Security-Policy is missing",
			"Nothing limits what scripts, styles and frames the page may load, so injected script runs unchecked. Start with default-src 'self'.")}}
	}
	var details []Finding
	level := LevelOK
	script, hasScript := findDirective(ds, "script-src")
	fallback, hasDefault := findDirective(ds, "default-src")
	switch {
	case hasScript:
		for _, risk := range sourceRisks("script-src", script.sources) {
			details = append(details, finding("csp", LevelWarn, "script-src is risky", risk+"."))
			level = LevelWarn
		}
	case hasDefault:
		for _, risk := range sourceRisks("default-src", fallback.sources) {
			details = append(details, finding("csp", LevelWarn, "default-src is risky for scripts", risk+"."))
			level = LevelWarn
		}
	default:
		details = append(details, finding("csp", LevelWarn, "Scripts are not restricted", "The policy has neither script-src nor default-src, so scripts can load from anywhere."))
		level = LevelWarn
	}
	for _, name := range []string{"style-src", "style-src-elem"} {
		if d, ok := findDirective(ds, name); ok {
			for _, risk := range sourceRisks(name, d.sources) {
				details = append(details, finding("csp", LevelInfo, name+" is permissive", risk+"."))
			}
		}
	}
	if _, ok := findDirective(ds, "object-src"); !ok && !hasDefault {
		details = append(details, finding("csp", LevelInfo, "object-src is not set", "Plugins such as object and embed are not restricted. Add object-src 'none'."))
	}
	if _, ok := findDirective(ds, "base-uri"); !ok {
		details = append(details, finding("csp", LevelInfo, "base-uri is not set", "An injected base element could redirect every relative address. Add base-uri 'self' or 'none'."))
	}
	title, text := "Content-Security-Policy is enforced", "The policy has "+strconv.Itoa(len(ds))+" directives and blocks what it does not allow."
	if level == LevelWarn {
		title, text = "Content-Security-Policy has risky sources", "The policy is enforced, but it allows things that weaken it, listed below."
	}
	return verdict{level, append([]Finding{finding("csp", level, title, text)}, details...)}
}

func auditNoSniff(m Message) verdict {
	h, ok := m.Get("x-content-type-options")
	switch {
	case !ok:
		return verdict{LevelBad, []Finding{finding("nosniff", LevelBad, "X-Content-Type-Options is missing",
			"Browsers may guess a file's type from its content and run a file as script. Send X-Content-Type-Options: nosniff.")}}
	case lowerASCII(h.Value) != "nosniff":
		return verdict{LevelWarn, []Finding{finding("nosniff", LevelWarn, "X-Content-Type-Options has an unexpected value", "The only valid value is nosniff.")}}
	}
	return verdict{LevelOK, []Finding{finding("nosniff", LevelOK, "Content sniffing is off", "Browsers trust the declared content type.")}}
}

func auditFraming(m Message) verdict {
	if ds, ok := enforcedCSP(m); ok {
		if d, has := findDirective(ds, "frame-ancestors"); has {
			if hasSource(d.sources, "*") {
				return verdict{LevelWarn, []Finding{finding("framing", LevelWarn, "frame-ancestors allows every site", "Any site may show this page in a frame, which allows clickjacking.")}}
			}
			return verdict{LevelOK, []Finding{finding("framing", LevelOK, "Framing is limited by frame-ancestors", "Only the sites the directive names can show this page in a frame.")}}
		}
	}
	if h, ok := m.Get("x-frame-options"); ok {
		switch lower := lowerASCII(h.Value); lower {
		case "deny", "sameorigin":
			return verdict{LevelOK, []Finding{finding("framing", LevelOK, "Framing is limited by X-Frame-Options", "Other sites cannot show this page in a frame.")}}
		}
		return verdict{LevelWarn, []Finding{finding("framing", LevelWarn, "X-Frame-Options has a value browsers ignore", "Use DENY or SAMEORIGIN, or better, frame-ancestors in a Content-Security-Policy.")}}
	}
	return verdict{LevelBad, []Finding{finding("framing", LevelBad, "Clickjacking protection is missing",
		"Other sites can show this page in a frame and trick people into clicking it. Send frame-ancestors 'none' in a Content-Security-Policy, or X-Frame-Options: DENY.")}}
}

func auditReferrer(m Message) verdict {
	h, ok := m.Get("referrer-policy")
	if !ok {
		return verdict{LevelWarn, []Finding{finding("referrer", LevelWarn, "Referrer-Policy is missing",
			"Browsers apply their own default, usually strict-origin-when-cross-origin. Set it explicitly, for example strict-origin-when-cross-origin or no-referrer.")}}
	}
	tokens := referrerTokens(h.Value)
	last := ""
	if len(tokens) > 0 {
		last = tokens[len(tokens)-1]
	}
	if _, known := lookup(referrerTable, last); !known {
		return verdict{LevelWarn, []Finding{finding("referrer", LevelWarn, "Referrer-Policy is not recognised", "The value is not one of the policies browsers know.")}}
	}
	if last == "unsafe-url" || last == "no-referrer-when-downgrade" {
		return verdict{LevelWarn, []Finding{finding("referrer", LevelWarn, "Referrer-Policy leaks full addresses", last+" sends the whole address, with path and query, to other sites.")}}
	}
	return verdict{LevelOK, []Finding{finding("referrer", LevelOK, "Referrer-Policy limits what is shared", last+" keeps full addresses away from other sites.")}}
}

func auditPermissions(m Message) verdict {
	h, ok := m.Get("permissions-policy")
	if !ok {
		return verdict{LevelWarn, []Finding{finding("permissions", LevelWarn, "Permissions-Policy is missing",
			"Features such as the camera, microphone and location are not restricted for the page and its frames. For example: Permissions-Policy: camera=(), microphone=(), geolocation=().")}}
	}
	var open []string
	for _, f := range parsePermissions(h.Value) {
		if _, level := describeAllowlist(f[1]); level == LevelWarn {
			open = append(open, f[0])
		}
	}
	if len(open) > 0 {
		return verdict{LevelWarn, []Finding{finding("permissions", LevelWarn, "Permissions-Policy allows features for every origin", "Open to everyone: "+joinComma(open)+".")}}
	}
	return verdict{LevelOK, []Finding{finding("permissions", LevelOK, "Permissions-Policy restricts browser features", "The policy sets "+strconv.Itoa(len(parsePermissions(h.Value)))+" features.")}}
}

func joinComma(items []string) string {
	return strings.Join(items, ", ")
}

func auditCOOP(m Message) verdict {
	h, ok := m.Get("cross-origin-opener-policy")
	switch {
	case !ok:
		return verdict{LevelWarn, []Finding{finding("coop", LevelWarn, "Cross-Origin-Opener-Policy is missing",
			"Windows that open this page, or that it opens, keep a reference to each other. same-origin cuts that link.")}}
	case lowerASCII(h.Value) == "unsafe-none":
		return verdict{LevelWarn, []Finding{finding("coop", LevelWarn, "Cross-Origin-Opener-Policy is off", "unsafe-none is the default and isolates nothing.")}}
	}
	return verdict{LevelOK, []Finding{finding("coop", LevelOK, "Cross-Origin-Opener-Policy isolates the window", lowerASCII(h.Value)+" separates this page from windows of other origins.")}}
}

func auditCookies(m Message) verdict {
	headers := m.All("set-cookie")
	if len(headers) == 0 {
		return verdict{LevelOK, []Finding{finding("cookies", LevelOK, "No cookies are set", "Nothing here can be stolen or misused through a cookie.")}}
	}
	var details []Finding
	levels := []string{}
	problems := 0
	for _, h := range headers {
		c := parseCookie(h.Value)
		if !c.valid {
			details = append(details, finding("cookies", LevelBad, "A Set-Cookie header has no name=value pair", "Line "+strconv.Itoa(h.Line)+" does not start with a cookie."))
			levels = append(levels, LevelBad)
			problems++
			continue
		}
		found := cookieProblems(c)
		if len(found) > 0 {
			problems++
		}
		for _, p := range found {
			details = append(details, finding("cookies", p.Level, "Cookie "+c.name+": "+p.Label, p.Text))
			levels = append(levels, p.Level)
		}
	}
	word := "cookies"
	if len(headers) == 1 {
		word = "cookie"
	}
	level := worst(levels...)
	title := "All " + strconv.Itoa(len(headers)) + " " + word + " have Secure, HttpOnly and SameSite"
	text := "Cookies are sent over HTTPS only, hidden from scripts and limited across sites."
	if len(headers) == 1 {
		title = "The cookie has Secure, HttpOnly and SameSite"
	}
	if problems > 0 {
		title = strconv.Itoa(problems) + " of " + strconv.Itoa(len(headers)) + " " + word + " with problems"
		text = "Flags are missing or wrong, as listed below."
	}
	return verdict{level, append([]Finding{finding("cookies", level, title, text)}, details...)}
}

func auditCORS(m Message) verdict {
	origin, hasOrigin := m.Get("access-control-allow-origin")
	credentials, _ := m.Get("access-control-allow-credentials")
	withCredentials := credentials.Value == "true"
	if !hasOrigin {
		if _, ok := m.Get("access-control-allow-credentials"); !ok {
			return verdict{LevelOK, []Finding{finding("cors", LevelOK, "No CORS headers", "Pages of other sites cannot read this response, which is the safe default.")}}
		}
		return verdict{LevelInfo, []Finding{finding("cors", LevelInfo, "CORS credentials without an origin", "Access-Control-Allow-Credentials does nothing without Access-Control-Allow-Origin.")}}
	}
	switch {
	case origin.Value == "*" && withCredentials:
		return verdict{LevelBad, []Finding{finding("cors", LevelBad, "CORS allows every origin with credentials",
			"Browsers refuse * together with credentials, and the combination shows a configuration that is trying to open everything. Name the trusted origins exactly.")}}
	case origin.Value == "null":
		return verdict{LevelWarn, []Finding{finding("cors", LevelWarn, "CORS allows the null origin", "Sandboxed documents and local files send it, so an attacker can use one to read responses.")}}
	}
	var details []Finding
	level := LevelOK
	title, text := "CORS names an origin", "Only "+origin.Value+" may read this response from a page."
	if origin.Value == "*" {
		title, text = "CORS allows every origin", "Any website may read this response. That is fine for public data and wrong for anything private."
		details = append(details, finding("cors", LevelInfo, "Public by design?", "Make sure nothing here depends on who is asking."))
	} else {
		vary := false
		for _, v := range m.All("vary") {
			for _, item := range splitTrim(v.Value, ",") {
				if lowerASCII(item) == "origin" || item == "*" {
					vary = true
				}
			}
		}
		if !vary {
			level = LevelWarn
			details = append(details, finding("cors", LevelWarn, "Vary: Origin is missing", "The answer changes with the Origin header, so a cache can hand one site's answer to another. Add Vary: Origin."))
		}
	}
	if withCredentials {
		details = append(details, finding("cors", LevelInfo, "Credentials are allowed", "Cookies and authentication are sent, so only list origins that are fully trusted."))
	}
	for _, name := range []string{"access-control-allow-headers", "access-control-allow-methods"} {
		if h, ok := m.Get(name); ok && h.Value == "*" && withCredentials {
			level = LevelWarn
			details = append(details, finding("cors", LevelWarn, name+" is * with credentials", "Browsers do not honour * when credentials are used. List the values."))
		}
	}
	return verdict{level, append([]Finding{finding("cors", level, title, text)}, details...)}
}

func auditDisclosure(m Message) verdict {
	var found []string
	if h, ok := m.Get("server"); ok && hasDigit(h.Value) {
		found = append(found, "Server: "+h.Value)
	}
	for _, name := range []string{"x-powered-by", "x-aspnet-version", "x-aspnetmvc-version"} {
		if h, ok := m.Get(name); ok {
			found = append(found, h.Name+": "+h.Value)
		}
	}
	if len(found) == 0 {
		return verdict{LevelOK, []Finding{finding("disclosure", LevelOK, "No version banners", "The response does not name the software or its version.")}}
	}
	return verdict{LevelWarn, []Finding{finding("disclosure", LevelWarn, "Headers name the software", "They tell attackers which known bugs to try: "+joinComma(found)+". Remove or shorten them.")}}
}

// RunAudit grades the security headers of a response. A request, or a
// message without headers, is not applicable.
func RunAudit(m Message) Audit {
	a := Audit{Findings: []Finding{}, Present: []string{}, Missing: []string{}}
	if m.Kind == "request" || len(m.Headers) == 0 {
		return a
	}
	a.Applicable = true
	checks := map[string]verdict{
		"hsts": auditHSTS(m), "csp": auditCSP(m), "nosniff": auditNoSniff(m), "framing": auditFraming(m), "referrer": auditReferrer(m),
		"permissions": auditPermissions(m), "coop": auditCOOP(m), "cookies": auditCookies(m), "cors": auditCORS(m), "disclosure": auditDisclosure(m),
	}
	for _, w := range weights {
		v := checks[w.check]
		switch v.level {
		case LevelOK, LevelInfo:
			a.Score += w.points
		case LevelWarn:
			a.Score += w.points / 2
		}
		a.Findings = append(a.Findings, v.findings...)
	}
	switch {
	case a.Score == 100:
		a.Grade = "A+"
	case a.Score >= 90:
		a.Grade = "A"
	case a.Score >= 80:
		a.Grade = "B"
	case a.Score >= 65:
		a.Grade = "C"
	case a.Score >= 50:
		a.Grade = "D"
	default:
		a.Grade = "F"
	}
	for _, name := range SecurityHeaders {
		if _, ok := m.Get(lowerASCII(name)); ok {
			a.Present = append(a.Present, name)
		} else {
			a.Missing = append(a.Missing, name)
		}
	}
	a.Headline = "Grade " + a.Grade + ", " + strconv.Itoa(a.Score) + " of 100, with " + strconv.Itoa(len(a.Present)) + " of " + strconv.Itoa(len(SecurityHeaders)) + " security headers present"
	return a
}
