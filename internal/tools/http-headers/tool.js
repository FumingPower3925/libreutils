// HTTP Header Inspector.
//
// This is the browser twin of the Go package pkg/tools/httpheaders: the same
// reading of pasted headers, the same explanations, word for word, and the
// same security audit and grade. The tests hold the two to each other.

// The tables below are in the same order as in tables.go.

const headerTable = [
  [':authority', 'An HTTP/2 pseudo-header: the host and port the request is for.'],
  [':method', 'An HTTP/2 pseudo-header: the request method.'],
  [':path', 'An HTTP/2 pseudo-header: the path and query of the request.'],
  [':scheme', 'An HTTP/2 pseudo-header: http or https.'],
  [':status', 'An HTTP/2 pseudo-header: the status code of the response.'],
  ['accept', 'The media types the client can handle, in order of preference.'],
  ['accept-encoding', 'The compression formats the client can decode, such as gzip or br.'],
  ['accept-language', 'The languages the user prefers, in order of preference.'],
  ['accept-ranges', 'Says whether the server can send part of a file. bytes means it can.'],
  ['access-control-allow-credentials', 'Lets a page on another origin send cookies and credentials with a request and read the response.'],
  ['access-control-allow-headers', 'The request headers a page on another origin may send. Answers a CORS preflight.'],
  ['access-control-allow-methods', 'The HTTP methods a page on another origin may use. Answers a CORS preflight.'],
  ['access-control-allow-origin', 'The origin that may read this response from a page of its own. Part of CORS.'],
  ['access-control-expose-headers', 'The response headers a page on another origin may read, besides the basic ones.'],
  ['access-control-max-age', 'How long the answer to a CORS preflight may be cached.'],
  ['access-control-request-headers', 'Sent with a CORS preflight: the headers the real request wants to send.'],
  ['access-control-request-method', 'Sent with a CORS preflight: the method the real request wants to use.'],
  ['age', 'How many seconds the response has been in a shared cache.'],
  ['allow', 'The methods the resource supports.'],
  ['authorization', 'Credentials that authenticate the client, such as a bearer token. Treat it as a secret.'],
  ['cache-control', 'Tells browsers and caches whether and for how long they may store the response.'],
  ['clear-site-data', 'Asks the browser to clear stored data for the site, such as cookies and caches.'],
  ['connection', 'Controls whether the network connection stays open after this request.'],
  ['content-disposition', 'Says whether the content is shown in the page or saved as a file, and under what name.'],
  ['content-encoding', 'The compression applied to the body, such as gzip or br.'],
  ['content-language', 'The language of the content.'],
  ['content-length', 'The size of the body in bytes.'],
  ['content-location', 'An address where the content can be found.'],
  ['content-range', 'Which part of a whole file this response holds.'],
  ['content-security-policy', 'Limits where the page may load scripts, styles, images, frames and other resources from, so that injected content cannot run.'],
  ['content-security-policy-report-only', 'Tests a Content-Security-Policy: violations are reported, and nothing is blocked.'],
  ['content-type', 'The media type of the body, and often its character set.'],
  ['cookie', 'The cookies the browser sends back to the server. Treat them as secrets.'],
  ['cross-origin-embedder-policy', 'Decides whether the page may load cross-origin resources that did not opt in. Needed for cross-origin isolation.'],
  ['cross-origin-opener-policy', "Separates the page's window from windows of other origins that open it or that it opens."],
  ['cross-origin-resource-policy', 'Decides which origins may load this resource, which blocks some cross-site leaks.'],
  ['date', 'When the response was generated.'],
  ['dnt', 'The Do Not Track preference. Browsers have dropped it.'],
  ['etag', 'A version tag of the content, so that a client can ask for it only if it changed.'],
  ['expect-ct', 'Certificate Transparency reporting. Browsers have dropped it.'],
  ['expires', 'The time after which the response is stale. Cache-Control max-age takes precedence.'],
  ['feature-policy', 'The older name of Permissions-Policy. Browsers have replaced it.'],
  ['host', 'The host name and port the client is asking for.'],
  ['if-modified-since', 'Asks for the content only if it changed after a date.'],
  ['if-none-match', 'Asks for the content only if its ETag is not one of these.'],
  ['keep-alive', 'Hints for how long an idle connection stays open.'],
  ['last-modified', 'When the content last changed.'],
  ['link', 'Links to related resources, such as stylesheets to preload or the next page.'],
  ['location', 'Where to go next, for a redirect or a newly created resource.'],
  ['origin', 'The origin the request comes from. Browsers send it for cross-origin requests and for POST.'],
  ['permissions-policy', 'Turns browser features such as the camera, microphone and location on or off for the page and its frames.'],
  ['pragma', 'An old cache header. Pragma: no-cache means the same as Cache-Control: no-cache.'],
  ['public-key-pins', 'Pinned certificate keys. Browsers have removed it, and it is dangerous.'],
  ['range', 'Asks for part of a file.'],
  ['referer', 'The address of the page that led to the request. The spelling is a historic mistake.'],
  ['referrer-policy', 'Decides how much of the page address is sent in the Referer header when leaving the page.'],
  ['retry-after', 'How long to wait before trying again, for a 429 or 503 response or a redirect.'],
  ['sec-fetch-dest', 'Sent by browsers: what the response will be used for, such as a document or an image.'],
  ['sec-fetch-mode', 'Sent by browsers: the kind of request, such as cors or navigate.'],
  ['sec-fetch-site', 'Sent by browsers: how the request relates to the page that made it (same-origin, same-site or cross-site).'],
  ['sec-fetch-user', 'Sent by browsers: the request was started by a user action.'],
  ['server', 'The software that answered. Showing its version helps attackers pick exploits.'],
  ['set-cookie', 'Asks the browser to store a cookie and send it back on later requests.'],
  ['strict-transport-security', 'Tells the browser to use HTTPS only for this site for a period, which blocks downgrade attacks.'],
  ['te', 'The transfer encodings the client accepts.'],
  ['timing-allow-origin', 'The origins that may read detailed timing of this resource.'],
  ['trailer', 'Names the headers that follow the body.'],
  ['transfer-encoding', 'How the body is framed for transfer, such as chunked.'],
  ['upgrade', 'Asks to switch protocol, for example to a web socket.'],
  ['upgrade-insecure-requests', 'The client prefers secure versions of resources and asks the server to upgrade.'],
  ['user-agent', 'Names the client software making the request.'],
  ['vary', 'The request headers the response depends on, so that caches keep a copy for each of their values.'],
  ['via', 'The proxies the message passed through.'],
  ['www-authenticate', 'Says how to authenticate when a request was refused with 401.'],
  ['x-content-type-options', "Stops the browser from guessing a file's type from its content, which blocks type confusion."],
  ['x-forwarded-for', 'The addresses a request passed through, added by proxies. It can be forged by the client.'],
  ['x-forwarded-host', 'The host the client first asked for, added by proxies.'],
  ['x-forwarded-proto', 'The protocol the client first used, added by proxies.'],
  ['x-frame-options', 'Decides whether other sites may show this page in a frame, which blocks clickjacking.'],
  ['x-powered-by', 'Names the framework behind the site. It helps attackers and nobody else.'],
  ['x-request-id', 'An identifier of the request, for tracing it through logs.'],
  ['x-xss-protection', 'Controlled a filter of old browsers that has been removed. The modern value is 0.'],
];

const cspTable = [
  ['default-src', 'The fallback for every fetch directive that is not listed.'],
  ['script-src', 'Where scripts may come from.'],
  ['script-src-elem', 'Where script elements may load from.'],
  ['script-src-attr', 'Where inline event handlers may come from.'],
  ['style-src', 'Where stylesheets may come from.'],
  ['style-src-elem', 'Where style and link elements may load from.'],
  ['style-src-attr', 'Where inline style attributes may come from.'],
  ['img-src', 'Where images may come from.'],
  ['font-src', 'Where fonts may come from.'],
  ['connect-src', 'Which addresses scripts may reach with fetch, XHR, web socket and EventSource.'],
  ['media-src', 'Where audio and video may come from.'],
  ['object-src', 'Where plugins such as object and embed may come from.'],
  ['frame-src', 'Which addresses may be shown in frames inside the page.'],
  ['child-src', 'Where frames and workers may come from.'],
  ['worker-src', 'Where workers may come from.'],
  ['manifest-src', 'Where the web app manifest may come from.'],
  ['prefetch-src', 'Where prefetched resources may come from.'],
  ['base-uri', 'Which addresses a base element may set.'],
  ['form-action', 'Where forms may submit to.'],
  ['frame-ancestors', 'Which sites may show this page in a frame, the modern form of X-Frame-Options.'],
  ['sandbox', 'Applies the restrictions of an iframe sandbox to the page.'],
  ['report-uri', 'Where to send violation reports. Deprecated for report-to.'],
  ['report-to', 'The reporting group to send violation reports to.'],
  ['upgrade-insecure-requests', "Turns http:// addresses of the page's resources into https://."],
  ['block-all-mixed-content', 'Blocks http:// resources on an https:// page. Obsolete.'],
  ['require-trusted-types-for', 'Requires Trusted Types for the listed sinks, which blocks DOM XSS.'],
  ['trusted-types', 'Names the Trusted Types policies that may be created.'],
  ['navigate-to', 'Where the page may navigate to. Not supported by browsers.'],
];

const cspSourceTable = [
  ["'self'", 'the same origin'],
  ["'none'", 'nothing'],
  ["'unsafe-inline'", 'inline code'],
  ["'unsafe-eval'", 'the eval function and similar calls'],
  ["'unsafe-hashes'", 'inline handlers that match a hash'],
  ["'strict-dynamic'", 'scripts loaded by a trusted script'],
  ["'wasm-unsafe-eval'", 'WebAssembly compilation'],
  ["'report-sample'", 'a sample of the violating code in reports'],
  ['*', 'any origin'],
  ['data:', 'data: URLs'],
  ['blob:', 'blob: URLs'],
  ['https:', 'any HTTPS address'],
  ['http:', 'any HTTP address'],
  ['wss:', 'any secure web socket'],
  ['ws:', 'any web socket'],
  ['filesystem:', 'filesystem: URLs'],
];

const cacheTable = [
  ['max-age', 'The response is fresh for this long.'],
  ['s-maxage', 'Like max-age, for shared caches such as CDNs.'],
  ['no-cache', 'The response may be stored but must be checked with the server before each reuse.'],
  ['no-store', 'The response must not be stored anywhere.'],
  ['public', 'Any cache may store the response, even one that is normally private.'],
  ['private', "Only the user's own browser may store the response, not shared caches."],
  ['must-revalidate', 'Once stale, the response must be checked with the server before reuse.'],
  ['proxy-revalidate', 'Like must-revalidate, for shared caches.'],
  ['immutable', 'The content never changes while it is fresh, so no revalidation is needed.'],
  ['stale-while-revalidate', 'A stale response may be used for this long while it is refreshed in the background.'],
  ['stale-if-error', 'A stale response may be used for this long if the server fails.'],
  ['no-transform', 'Caches must not change the content, for example by recompressing images.'],
  ['only-if-cached', 'The client wants a stored response only and no request to the server.'],
  ['max-stale', 'The client accepts a response that has been stale for up to this long.'],
  ['min-fresh', 'The client wants a response that stays fresh for at least this long.'],
  ['must-understand', 'A cache must understand the status code to store the response.'],
];

const referrerTable = [
  ['no-referrer', 'Never sends the Referer header.'],
  ['no-referrer-when-downgrade', 'Sends the full address, except from HTTPS to HTTP. It leaks full paths to other sites.'],
  ['origin', 'Sends only the origin, such as https://example.com/.'],
  ['origin-when-cross-origin', 'Sends the full address within the site and only the origin elsewhere.'],
  ['same-origin', 'Sends the full address within the site and nothing elsewhere.'],
  ['strict-origin', 'Sends only the origin, and nothing when going from HTTPS to HTTP.'],
  ['strict-origin-when-cross-origin', 'Sends the full address within the site, only the origin to other sites, and nothing on a downgrade.'],
  ['unsafe-url', 'Always sends the full address, even to insecure sites. It leaks paths and queries.'],
];

const featureTable = [
  ['accelerometer', 'motion sensors'],
  ['autoplay', 'automatic playback of media'],
  ['camera', 'the camera'],
  ['clipboard-read', 'reading the clipboard'],
  ['clipboard-write', 'writing to the clipboard'],
  ['display-capture', 'screen capture'],
  ['fullscreen', 'full screen mode'],
  ['geolocation', "the user's location"],
  ['gyroscope', 'the gyroscope'],
  ['interest-cohort', 'interest-based advertising cohorts'],
  ['magnetometer', 'the magnetometer'],
  ['microphone', 'the microphone'],
  ['payment', 'the Payment Request API'],
  ['picture-in-picture', 'picture-in-picture windows'],
  ['publickey-credentials-get', 'passkeys and WebAuthn'],
  ['usb', 'USB devices'],
  ['web-share', 'the share dialog'],
  ['xr-spatial-tracking', 'virtual and augmented reality'],
];

const varyTable = [
  ['accept', 'the media types the client accepts'],
  ['accept-encoding', 'the compression the client supports'],
  ['accept-language', 'the language the user prefers'],
  ['authorization', 'who is asking'],
  ['cookie', 'the cookies sent, which makes the response hard to share between users'],
  ['origin', 'the page origin, which is needed when Access-Control-Allow-Origin changes with it'],
  ['user-agent', 'the browser, which splits a cache into many copies'],
];

const isolationTable = [
  ['same-origin', 'Only the same origin.'],
  ['same-origin-allow-popups', 'The same origin, and popups that the page opened keep their link to it.'],
  ['same-site', 'Only pages of the same site.'],
  ['cross-origin', 'Any origin.'],
  ['unsafe-none', 'No restriction. This is the default.'],
  ['require-corp', 'Every cross-origin resource must opt in with a Cross-Origin-Resource-Policy or CORS.'],
  ['credentialless', 'Cross-origin resources are loaded without credentials instead of needing to opt in.'],
];

export const SAMPLES = [
  { key: 'hardened', label: 'Hardened Production Site', text: `HTTP/2 200
content-type: text/html; charset=utf-8
cache-control: public, max-age=3600, must-revalidate
etag: "33a64df551425fcc55e4d42a148795d9f25f89d4"
vary: Accept-Encoding
strict-transport-security: max-age=63072000; includeSubDomains; preload
content-security-policy: default-src 'self'; script-src 'self' 'nonce-r4nd0m'; style-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'; upgrade-insecure-requests
x-content-type-options: nosniff
x-frame-options: DENY
referrer-policy: strict-origin-when-cross-origin
permissions-policy: camera=(), microphone=(), geolocation=(), payment=(self)
cross-origin-opener-policy: same-origin
cross-origin-resource-policy: same-origin
set-cookie: session=b7f3a9d2c1e84f60; Path=/; Secure; HttpOnly; SameSite=Strict
server: cloudflare
` },
  { key: 'insecure', label: 'Insecure Default API', text: `HTTP/1.1 200 OK
Server: Apache/2.4.41 (Ubuntu)
X-Powered-By: Express 4.17.1
Content-Type: application/json
Access-Control-Allow-Origin: *
Access-Control-Allow-Credentials: true
Set-Cookie: sessionid=9f8e7d6c5b4a; Path=/
Cache-Control: no-cache
Content-Length: 1843
` },
  { key: 'cors', label: 'CORS Preflight', text: `HTTP/2 204
access-control-allow-origin: https://app.example.com
access-control-allow-methods: GET, POST, PUT, DELETE, OPTIONS
access-control-allow-headers: Authorization, Content-Type, X-Requested-With
access-control-allow-credentials: true
access-control-max-age: 86400
vary: Origin, Access-Control-Request-Headers
` },
];

const lookup = (table, key) => {
  const row = table.find((entry) => entry[0] === key);
  return row ? row[1] : null;
};

export const ERR_EMPTY = 'paste HTTP headers to inspect';

// --- Helpers ------------------------------------------------------------------------------------------

const lowerASCII = (s) => s.replace(/[A-Z]/g, (c) => String.fromCharCode(c.charCodeAt(0) + 32));
const trimASCII = (s) => s.replace(/^[ \t\r\n\f\v]+|[ \t\r\n\f\v]+$/g, '');
const fields = (s) => s.split(/[ \t]+/).filter((part) => part !== '');
const splitTrim = (s, sep) => s.split(sep).map(trimASCII).filter((part) => part !== '');
const clip = (s) => {
  const chars = Array.from(s);
  return chars.length > 60 ? `${chars.slice(0, 60).join('')}...` : s;
};
const isDigit = (c) => c >= '0' && c <= '9';
const hasDigit = (s) => /[0-9]/.test(s);

// parseUint reads a whole number of at most fifteen digits, or gives null.
function parseUint(text) {
  const s = trimASCII(text);
  return /^[0-9]{1,15}$/.test(s) ? Number(s) : null;
}

function humanDuration(n) {
  const plural = (k, unit) => `${k} ${unit}${k === 1 ? '' : 's'}`;
  for (const [size, name] of [[31536000, 'year'], [86400, 'day'], [3600, 'hour'], [60, 'minute']]) {
    if (n >= size && n % size === 0) return plural(n / size, name);
  }
  return plural(n, 'second');
}

function secondsText(n) {
  const human = humanDuration(n);
  const plain = n === 1 ? '1 second' : `${n} seconds`;
  return human === plain ? plain : `${plain} (${human})`;
}

const isToken = (s) => /^[0-9A-Za-z!#$%&'*+\-.^_`|~]+$/.test(s);

function isStatusLine(line) {
  if (!line.startsWith('HTTP/')) return false;
  const rest = line.slice(5);
  let i = 0;
  while (i < rest.length && (isDigit(rest[i]) || rest[i] === '.')) i++;
  if (i === 0 || i >= rest.length || (rest[i] !== ' ' && rest[i] !== '\t')) return false;
  const code = trimASCII(rest.slice(i));
  if (code.length < 3) return false;
  for (let j = 0; j < 3; j++) if (!isDigit(code[j])) return false;
  return code.length === 3 || code[3] === ' ' || code[3] === '\t';
}

function isRequestLine(line) {
  const parts = fields(line);
  if (parts.length !== 3) return false;
  if (!/^[A-Z]+$/.test(parts[0])) return false;
  return /^HTTP\/[0-9.]+$/.test(parts[2]);
}

// --- Parsing -----------------------------------------------------------------------------------------

export function parse(raw) {
  const text = raw.replaceAll('\r\n', '\n').replaceAll('\r', '\n');
  if (trimASCII(text) === '') throw new Error(ERR_EMPTY);
  const lines = text.split('\n');
  const n = lines.length;
  let msg = { kind: 'headers', start: '', responses: 0, headers: [], problems: [] };

  let i = 0;
  while (i < n && trimASCII(lines[i]) === '') i++;
  for (;;) {
    const block = { kind: 'headers', start: '', responses: msg.responses, headers: [], problems: [] };
    if (i < n) {
      const first = trimASCII(lines[i]);
      if (isStatusLine(first)) {
        block.kind = 'response';
        block.start = first;
        block.responses++;
        i++;
      } else if (isRequestLine(first)) {
        block.kind = 'request';
        block.start = first;
        i++;
      }
    }
    while (i < n) {
      const line = lines[i];
      const number = i + 1;
      i++;
      if (trimASCII(line) === '') break;
      if (line[0] === ' ' || line[0] === '\t') {
        if (block.headers.length === 0) {
          block.problems.push({ line: number, message: `line ${number} continues a header, but there is no header before it` });
          continue;
        }
        const last = block.headers[block.headers.length - 1];
        last.value = trimASCII(`${last.value} ${trimASCII(line)}`);
        continue;
      }
      const from = line[0] === ':' ? 1 : 0;
      let colon = line.slice(from).indexOf(':');
      if (colon < 0) {
        if (from === 1 && (line.length === 1 || line[1] === ' ' || line[1] === '\t')) {
          block.problems.push({ line: number, message: `line ${number} has no header name before the colon` });
        } else {
          block.problems.push({ line: number, message: `line ${number} has no colon, so it is not a header: "${clip(trimASCII(line))}"` });
        }
        continue;
      }
      colon += from;
      let name = line.slice(0, colon);
      const value = trimASCII(line.slice(colon + 1));
      const spaced = name.replace(/[ \t]+$/, '');
      if (spaced !== name) {
        block.problems.push({ line: number, message: `line ${number}: there is a space before the colon in "${clip(spaced)}", which HTTP does not allow` });
        name = spaced;
      }
      if (!isToken(name.startsWith(':') ? name.slice(1) : name)) {
        block.problems.push({ line: number, message: `line ${number}: "${clip(name)}" is not a valid header name, because names cannot contain spaces or special characters` });
        continue;
      }
      block.headers.push({ name, value, line: number });
    }
    msg = block;
    // A redirect or an interim response leaves another one after it.
    if (block.kind === 'response' && i < n && isStatusLine(trimASCII(lines[i]))) continue;
    break;
  }
  return msg;
}

const getHeader = (m, name) => m.headers.find((h) => lowerASCII(h.name) === name) ?? null;
const allHeaders = (m, name) => m.headers.filter((h) => lowerASCII(h.name) === name);

// --- Explanations ---------------------------------------------------------------------------------

const part = (label, text, level = '') => ({ label, text, level });

// splitOnce cuts at the first separator and returns the lower-cased name, the
// value without quotes around it, and whether there was a separator.
function splitOnce(s, sep) {
  const at = s.indexOf(sep);
  const before = at < 0 ? s : s.slice(0, at);
  let value = trimASCII(at < 0 ? '' : s.slice(at + sep.length));
  if (value.length >= 2 && value[0] === '"' && value[value.length - 1] === '"') value = value.slice(1, -1);
  return [lowerASCII(trimASCII(before)), value, at >= 0];
}

const hasPrefixFold = (s, prefix) => s.length >= prefix.length && lowerASCII(s.slice(0, prefix.length)) === prefix;

function parseCSP(value) {
  return splitTrim(value, ';').map((d) => {
    const f = fields(d);
    return { name: lowerASCII(f[0]), sources: f.slice(1) };
  });
}

const hasSource = (sources, want) => sources.some((s) => lowerASCII(s) === want);
const hasPrefixSource = (sources, ...prefixes) => sources.some((s) => prefixes.some((p) => hasPrefixFold(s, p)));

function sourceRisks(name, sources) {
  const risks = [];
  const protectedSources = hasPrefixSource(sources, "'nonce-", "'sha256-", "'sha384-", "'sha512-") || hasSource(sources, "'strict-dynamic'");
  switch (name) {
    case 'default-src':
    case 'script-src':
    case 'script-src-elem':
    case 'script-src-attr':
      if (hasSource(sources, "'unsafe-inline'") && !protectedSources) risks.push("'unsafe-inline' lets any inline script run, so a script injected into the page runs too");
      if (hasSource(sources, "'unsafe-eval'")) risks.push("'unsafe-eval' lets the eval function and similar calls turn text into code");
      if (hasSource(sources, '*')) risks.push('* allows scripts from any origin');
      if (hasSource(sources, 'data:')) risks.push('data: lets a script be written straight into a URL');
      if (hasSource(sources, 'http:')) risks.push('http: allows scripts over an unencrypted connection');
      if (hasSource(sources, 'https:')) risks.push('https: allows scripts from any HTTPS site');
      break;
    case 'style-src':
    case 'style-src-elem':
    case 'style-src-attr':
      if (hasSource(sources, "'unsafe-inline'") && !protectedSources) risks.push("'unsafe-inline' allows inline styles, which can be used to change the page or leak data");
      break;
    case 'frame-ancestors':
      if (hasSource(sources, '*')) risks.push('* lets any site show this page in a frame');
      break;
    case 'object-src':
    case 'base-uri':
      if (hasSource(sources, '*')) risks.push('* allows any origin');
      break;
    default:
  }
  return risks;
}

function describeSources(sources) {
  return sources.map((s) => {
    const lower = lowerASCII(s);
    let meaning = lookup(cspSourceTable, lower);
    if (meaning === null) {
      if (lower.startsWith("'nonce-")) meaning = 'code carrying this nonce';
      else if (lower.startsWith("'sha256-") || lower.startsWith("'sha384-") || lower.startsWith("'sha512-")) meaning = 'code with this hash';
      else if (lower.startsWith('*.')) meaning = `every subdomain of ${s.slice(2)}`;
      else meaning = 'that address';
    }
    return `${s} (${meaning})`;
  }).join(', ');
}

function explainCSP(value) {
  const parts = [];
  const seen = new Set();
  for (const d of parseCSP(value)) {
    if (seen.has(d.name)) {
      parts.push(part(d.name, 'Repeated directive: browsers use only the first one.', 'warn'));
      continue;
    }
    seen.add(d.name);
    let text = lookup(cspTable, d.name) ?? 'A directive this tool does not know.';
    if (d.sources.length > 0) text += ` Sources: ${describeSources(d.sources)}.`;
    let level = '';
    for (const risk of sourceRisks(d.name, d.sources)) {
      text += ` Risk: ${risk}.`;
      level = 'warn';
    }
    parts.push(part(d.name, text, level));
  }
  return parts;
}

const HALF_YEAR = 15552000;
const ONE_YEAR = 31536000;

function parseHSTS(value) {
  const p = { maxAge: 0, hasMaxAge: false, validAge: false, subdomains: false, preload: false };
  for (const d of splitTrim(value, ';')) {
    const [name, val] = splitOnce(d, '=');
    if (name === 'max-age') {
      if (!p.hasMaxAge) {
        p.hasMaxAge = true;
        const n = parseUint(val);
        p.validAge = n !== null;
        p.maxAge = n ?? 0;
      }
    } else if (name === 'includesubdomains') p.subdomains = true;
    else if (name === 'preload') p.preload = true;
  }
  return p;
}

function explainHSTS(value) {
  const parts = [];
  const p = parseHSTS(value);
  let seenAge = false;
  for (const d of splitTrim(value, ';')) {
    const [name] = splitOnce(d, '=');
    switch (name) {
      case 'max-age':
        if (seenAge) {
          parts.push(part('max-age', 'Repeated directive: browsers use only the first one.', 'warn'));
          continue;
        }
        seenAge = true;
        if (!p.validAge) parts.push(part('max-age', 'The value must be a whole number of seconds.', 'bad'));
        else if (p.maxAge === 0) parts.push(part('max-age', `Remember HTTPS-only for ${secondsText(p.maxAge)}. A value of 0 switches HSTS off.`, 'bad'));
        else if (p.maxAge < HALF_YEAR) parts.push(part('max-age', `Remember HTTPS-only for ${secondsText(p.maxAge)}. That is short: use at least 180 days, and a year is common.`, 'warn'));
        else parts.push(part('max-age', `Remember HTTPS-only for ${secondsText(p.maxAge)}.`, 'ok'));
        break;
      case 'includesubdomains':
        parts.push(part('includeSubDomains', 'The rule also covers every subdomain.', 'ok'));
        break;
      case 'preload': {
        let text = 'The site agrees to be put on the HSTS preload lists of browsers. That needs a max-age of at least a year and includeSubDomains.';
        let level = '';
        if (!p.subdomains || p.maxAge < ONE_YEAR) {
          text += ' This header does not meet that.';
          level = 'warn';
        }
        parts.push(part('preload', text, level));
        break;
      }
      default:
        parts.push(part(name, 'A directive this tool does not know.', 'warn'));
    }
  }
  if (!p.hasMaxAge) parts.push(part('max-age', 'Missing. Without it the header does nothing.', 'bad'));
  else if (!p.subdomains) parts.push(part('includeSubDomains', 'Not set: subdomains are not covered.'));
  return parts;
}

const TIMED = new Set(['max-age', 's-maxage', 'stale-while-revalidate', 'stale-if-error', 'max-stale', 'min-fresh']);

function explainCacheControl(value) {
  const parts = [];
  for (const d of splitTrim(value, ',')) {
    const [name, val, has] = splitOnce(d, '=');
    let text = lookup(cacheTable, name);
    let level = '';
    if (text === null) {
      text = 'A directive this tool does not know.';
      if (has) text += ` Value: ${val}.`;
    } else if (TIMED.has(name)) {
      const n = parseUint(val);
      if (n !== null) text += ` Here: ${secondsText(n)}.`;
      else if (has || name !== 'max-stale') {
        text += ' The value must be a whole number of seconds.';
        level = 'warn';
      }
    } else if (has) text += ` Value: ${val}.`;
    parts.push(part(name, text, level));
  }
  return parts;
}

function parseCookie(value) {
  const segments = splitTrim(value, ';');
  if (segments.length === 0) return { valid: false, name: '', valueLen: 0, attrs: [] };
  const eq = segments[0].indexOf('=');
  if (eq < 1) return { valid: false, name: '', valueLen: 0, attrs: [] };
  const c = { valid: true, name: trimASCII(segments[0].slice(0, eq)), valueLen: Array.from(segments[0].slice(eq + 1)).length, attrs: [] };
  for (const segment of segments.slice(1)) {
    const [name, val] = splitOnce(segment, '=');
    c.attrs.push({ name, value: val });
  }
  return c;
}

const cookieAttr = (c, name) => c.attrs.find((a) => a.name === name) ?? null;

function cookieProblems(c) {
  const out = [];
  const sameSiteAttr = cookieAttr(c, 'samesite');
  const sameSite = sameSiteAttr ? lowerASCII(sameSiteAttr.value) : '';
  if (!cookieAttr(c, 'secure')) out.push(part('Secure', 'Missing: the cookie is also sent over plain HTTP, where anyone on the network can read it.', 'warn'));
  if (!cookieAttr(c, 'httponly')) out.push(part('HttpOnly', 'Missing: scripts on the page can read the cookie, so an injected script can steal it.', 'warn'));
  if (!sameSiteAttr) out.push(part('SameSite', 'Missing: the browser picks a default, usually Lax. Set it explicitly.', 'warn'));
  if (sameSiteAttr && sameSite === 'none' && !cookieAttr(c, 'secure')) out.push(part('SameSite=None', 'Browsers reject SameSite=None cookies that are not Secure.', 'bad'));
  if (hasPrefixFold(c.name, '__host-')) {
    const path = cookieAttr(c, 'path');
    if (!cookieAttr(c, 'secure') || !path || path.value !== '/' || cookieAttr(c, 'domain')) {
      out.push(part('__Host- prefix', 'A cookie named with __Host- must be Secure, have Path=/ and no Domain, or browsers reject it.', 'bad'));
    }
  } else if (hasPrefixFold(c.name, '__secure-') && !cookieAttr(c, 'secure')) {
    out.push(part('__Secure- prefix', 'A cookie named with __Secure- must be Secure, or browsers reject it.', 'bad'));
  }
  return out;
}

function explainSetCookie(value) {
  const c = parseCookie(value);
  if (!c.valid) return [part('Cookie', 'There is no name=value pair at the start.', 'bad')];
  const parts = [part('Cookie', `Named ${c.name}, with a value of ${c.valueLen} characters.`)];
  for (const a of c.attrs) {
    let text;
    let level = '';
    switch (a.name) {
      case 'domain': text = `Sent to ${a.value} and its subdomains.`; break;
      case 'path': text = `Only sent for addresses under ${a.value}.`; break;
      case 'expires': text = `The cookie is deleted at ${a.value}.`; break;
      case 'max-age': {
        const n = parseUint(a.value);
        if (n !== null) text = `The cookie lives for ${secondsText(n)}.`;
        else [text, level] = ['The value must be a whole number of seconds.', 'bad'];
        break;
      }
      case 'secure': [text, level] = ['Only sent over HTTPS.', 'ok']; break;
      case 'httponly': [text, level] = ['Hidden from JavaScript, which limits what an injected script can steal.', 'ok']; break;
      case 'samesite':
        switch (lowerASCII(a.value)) {
          case 'strict': [text, level] = ['Never sent on cross-site requests.', 'ok']; break;
          case 'lax': [text, level] = ['Sent when a link is followed from another site, not on other cross-site requests.', 'ok']; break;
          case 'none': [text, level] = ['Sent on every cross-site request. Needs Secure.', 'warn']; break;
          default: [text, level] = ['Not a valid value. Use Strict, Lax or None.', 'bad'];
        }
        break;
      case 'partitioned': text = 'Stored separately for each top-level site (CHIPS).'; break;
      case 'priority': text = 'A hint for which cookies to drop first: Low, Medium or High.'; break;
      default: [text, level] = ['An attribute this tool does not know.', 'warn'];
    }
    parts.push(part(a.name, text, level));
  }
  return [...parts, ...cookieProblems(c)];
}

function explainAllowOrigin(value) {
  if (value === '*') return [part('Any origin', 'Every website may read this response with JavaScript, but not together with cookies.')];
  if (value === 'null') return [part('null origin', 'Sandboxed documents and local files send the null origin. Allowing it lets an attacker use one of them to read responses.', 'warn')];
  if (value.includes('://')) return [part('Origin', `Only pages from ${value} may read this response.`, 'ok')];
  return [part('Origin', 'This is not an origin. It should look like https://example.com.', 'bad')];
}

function explainAllowCredentials(value) {
  if (value === 'true') return [part('Credentials', 'Cookies and HTTP authentication are sent, and the page may read the answer. The origin has to be named exactly, because * does not work with credentials.')];
  return [part('Credentials', 'The only valid value is true. Leave the header out otherwise.', 'bad')];
}

function explainList(label, verb, value) {
  if (value === '*') return [part(label, `${verb}: everything. The * is not honoured when credentials are used.`)];
  const items = splitTrim(value, ',');
  if (items.length === 0) return [part(label, 'The list is empty.', 'warn')];
  return [part(label, `${verb}: ${items.join(', ')}.`)];
}

function explainMaxAge(value) {
  const n = parseUint(value);
  if (n === null) return [part('max-age', 'The value must be a whole number of seconds.', 'bad')];
  return [part('max-age', `The answer to the preflight may be cached for ${secondsText(n)}. Browsers cap this: Chrome at 2 hours, Firefox at 24 hours.`)];
}

function describeAllowlist(value) {
  let inner = value;
  if (inner.length >= 2 && inner[0] === '(' && inner[inner.length - 1] === ')') inner = inner.slice(1, -1);
  const items = fields(inner);
  if (items.length === 0) return ['Off for every origin, this page included.', 'ok'];
  let level = '';
  const names = items.map((item) => {
    if (item === '*') {
      level = 'warn';
      return 'every origin';
    }
    if (item === 'self') return 'this origin';
    return item.replace(/^"+|"+$/g, '');
  });
  return [`Allowed for ${names.join(', ')}.`, level];
}

function parsePermissions(value) {
  const out = [];
  for (const item of splitTrim(value, ',')) {
    const [name, val, has] = splitOnce(item, '=');
    if (name === '') continue;
    out.push([name, has ? val : '']);
  }
  return out;
}

function explainPermissions(value) {
  return parsePermissions(value).map(([name, val]) => {
    const [text, level] = describeAllowlist(val);
    const what = lookup(featureTable, name);
    return part(name, `${what === null ? 'A browser feature. ' : `Controls ${what}. `}${text}`, level);
  });
}

function explainFrameOptions(value) {
  const lower = lowerASCII(value);
  if (lower === 'deny') return [part('DENY', 'The page cannot be shown in any frame.', 'ok')];
  if (lower === 'sameorigin') return [part('SAMEORIGIN', 'Only pages of the same origin may show it in a frame.', 'ok')];
  if (lower.startsWith('allow-from')) return [part('ALLOW-FROM', 'Obsolete: browsers ignore it. Use frame-ancestors in a Content-Security-Policy.', 'warn')];
  return [part('Value', 'Not a valid value. Use DENY or SAMEORIGIN.', 'bad')];
}

function explainNoSniff(value) {
  if (lowerASCII(value) === 'nosniff') return [part('nosniff', 'Browsers use the declared type and do not guess from the content.', 'ok')];
  return [part('Value', 'The only valid value is nosniff.', 'warn')];
}

function explainETag(value) {
  const weak = value.startsWith('W/');
  const tag = weak ? value.slice(2) : value;
  const parts = [weak
    ? part('Weak', 'The content is equivalent, though not necessarily identical byte for byte.')
    : part('Strong', 'The content is identical byte for byte.')];
  if (tag.length < 2 || tag[0] !== '"' || tag[tag.length - 1] !== '"') parts.push(part('Format', 'An ETag has to be in double quotes.', 'warn'));
  return parts;
}

function explainVary(value) {
  return splitTrim(value, ',').map((item) => {
    if (item === '*') return part('*', 'The response depends on more than headers, so shared caches cannot reuse it.', 'warn');
    const why = lookup(varyTable, lowerASCII(item));
    return part(item, why === null ? 'Caches keep a separate copy for each value of this header.' : `Caches keep a separate copy for each value of it: ${why}.`);
  });
}

const referrerTokens = (value) => splitTrim(value, ',').map(lowerASCII);

function explainReferrer(value) {
  const tokens = referrerTokens(value);
  const parts = tokens.map((token) => {
    const text = lookup(referrerTable, token);
    if (text === null) return part(token, 'Not a valid policy.', 'bad');
    return part(token, text, token === 'unsafe-url' || token === 'no-referrer-when-downgrade' ? 'warn' : '');
  });
  if (tokens.length > 1) parts.push(part('Fallbacks', 'When several policies are listed, the browser uses the last one it understands.'));
  return parts;
}

function explainContentType(value) {
  const segments = splitTrim(value, ';');
  if (segments.length === 0) return [];
  const parts = [part('Media type', `${lowerASCII(segments[0])}.`)];
  for (const segment of segments.slice(1)) {
    const [name, val] = splitOnce(segment, '=');
    if (name === 'charset') parts.push(part('charset', `The text is decoded as ${val}.`));
    else if (name === 'boundary') parts.push(part('boundary', 'Separates the parts of a multipart body.'));
    else parts.push(part(name, `Parameter ${name} is set to ${val}.`));
  }
  return parts;
}

function explainContentLength(value) {
  const n = parseUint(value);
  return n === null ? [part('Size', 'The value must be a whole number of bytes.', 'bad')] : [part('Size', `${n} bytes.`)];
}

function explainServer(value) {
  if (hasDigit(value)) return [part('Version', 'The header names a version, which tells attackers which known bugs to try.', 'warn')];
  return [part('Software', 'The header names the server software without a version.')];
}

function explainIsolation(value) {
  const token = lowerASCII(value);
  const text = lookup(isolationTable, token);
  if (text === null) return [part('Value', 'Not a value this tool knows.', 'bad')];
  if (token === 'unsafe-none') return [part(token, `${text} The protection is off.`, 'warn')];
  return [part(token, text)];
}

function explainXSS(value) {
  if (value === '0') return [part('0', 'Switches off the filter of old browsers, which is the recommended setting.', 'ok')];
  if (value.startsWith('1')) return [part('1', 'The filter was removed from modern browsers, and in old ones it could create holes. Send 0 and use a Content-Security-Policy.', 'warn')];
  return [part('Value', 'Not a value browsers act on.', 'warn')];
}

function explainCookieHeader(value) {
  const names = splitTrim(value, ';').map((pair) => {
    const at = pair.indexOf('=');
    return trimASCII(at < 0 ? pair : pair.slice(0, at));
  });
  if (names.length === 0) return [];
  return [part('Cookies', `Sends ${names.length} ${names.length === 1 ? 'cookie' : 'cookies'}: ${names.join(', ')}. Their values are not explained here.`)];
}

function explainAuthorization(value) {
  const f = fields(value);
  if (f.length === 0) return [];
  const scheme = f[0];
  if (lowerASCII(scheme) === 'basic') return [part(scheme, 'Basic credentials are a user name and password in base64, which is encoding and not encryption.', 'warn')];
  return [part(scheme, `Credentials of the ${scheme} scheme. Do not share them.`)];
}

function explainDisposition(value) {
  const segments = splitTrim(value, ';');
  if (segments.length === 0) return [];
  const parts = [];
  switch (lowerASCII(segments[0])) {
    case 'attachment': parts.push(part('attachment', 'The browser saves the content as a file.')); break;
    case 'inline': parts.push(part('inline', 'The browser shows the content in the page.')); break;
    default: parts.push(part(segments[0], 'Not a disposition this tool knows.', 'warn'));
  }
  for (const segment of segments.slice(1)) {
    const [name, val] = splitOnce(segment, '=');
    if (name === 'filename' || name === 'filename*') parts.push(part(name, `Suggested file name: ${val}.`));
  }
  return parts;
}

const EXPLAINERS = {
  'content-security-policy': explainCSP,
  'content-security-policy-report-only': explainCSP,
  'strict-transport-security': explainHSTS,
  'cache-control': explainCacheControl,
  'set-cookie': explainSetCookie,
  'access-control-allow-origin': explainAllowOrigin,
  'access-control-allow-credentials': explainAllowCredentials,
  'access-control-allow-methods': (v) => explainList('Methods', 'Allowed', v),
  'access-control-allow-headers': (v) => explainList('Headers', 'Allowed', v),
  'access-control-expose-headers': (v) => explainList('Headers', 'Readable by the page', v),
  'access-control-request-method': (v) => [part('Method', `The real request will use ${v}.`)],
  'access-control-request-headers': (v) => explainList('Headers', 'The real request wants to send', v),
  'access-control-max-age': explainMaxAge,
  'permissions-policy': explainPermissions,
  'x-frame-options': explainFrameOptions,
  'x-content-type-options': explainNoSniff,
  etag: explainETag,
  vary: explainVary,
  'referrer-policy': explainReferrer,
  'content-type': explainContentType,
  'content-length': explainContentLength,
  server: explainServer,
  'x-powered-by': () => [part('Technology', 'The header names the framework behind the site, which tells attackers what to try. Remove it.', 'warn')],
  'cross-origin-opener-policy': explainIsolation,
  'cross-origin-embedder-policy': explainIsolation,
  'cross-origin-resource-policy': explainIsolation,
  'x-xss-protection': explainXSS,
  cookie: explainCookieHeader,
  authorization: explainAuthorization,
  'content-disposition': explainDisposition,
};

export function explain(h) {
  const key = lowerASCII(h.name);
  const e = { name: h.name, value: h.value, line: h.line, known: false, summary: '', parts: [] };
  const summary = lookup(headerTable, key);
  if (summary !== null) {
    e.known = true;
    e.summary = summary;
  } else if (key.startsWith('x-')) e.summary = 'An extension header: names that start with X- are custom, so what it means depends on the site.';
  else e.summary = 'A header this tool has no explanation for. Custom headers mean whatever the site says they mean.';
  if (Object.hasOwn(EXPLAINERS, key)) e.parts = EXPLAINERS[key](h.value);
  return e;
}

export const explainAll = (m) => m.headers.map(explain);

// --- The audit ----------------------------------------------------------------------------------------

export const SECURITY_HEADERS = [
  'Strict-Transport-Security',
  'Content-Security-Policy',
  'X-Content-Type-Options',
  'X-Frame-Options',
  'Referrer-Policy',
  'Permissions-Policy',
  'Cross-Origin-Opener-Policy',
];

const WEIGHTS = [
  ['hsts', 20], ['csp', 24], ['nosniff', 10], ['framing', 10], ['referrer', 10],
  ['permissions', 6], ['coop', 6], ['cookies', 8], ['cors', 4], ['disclosure', 2],
];

const finding = (check, level, title, text) => ({ check, level, title, text });
const RANK = { ok: 0, info: 0, warn: 1, bad: 2 };
const worst = (levels) => levels.reduce((out, l) => (RANK[l] > RANK[out] ? l : out), 'ok');

function auditHSTS(m) {
  const h = getHeader(m, 'strict-transport-security');
  if (!h) {
    return { level: 'bad', findings: [finding('hsts', 'bad', 'Strict-Transport-Security is missing',
      'Browsers may start on plain HTTP, so someone on the network can downgrade or intercept the first request. Send Strict-Transport-Security: max-age=31536000; includeSubDomains.')] };
  }
  const p = parseHSTS(h.value);
  if (!p.hasMaxAge || !p.validAge) return { level: 'bad', findings: [finding('hsts', 'bad', 'HSTS has no valid max-age', 'Without a max-age in whole seconds the header does nothing.')] };
  if (p.maxAge === 0) return { level: 'bad', findings: [finding('hsts', 'bad', 'HSTS is switched off', 'max-age=0 tells browsers to forget the rule.')] };
  if (p.maxAge < HALF_YEAR) return { level: 'warn', findings: [finding('hsts', 'warn', 'HSTS max-age is short', `It is ${secondsText(p.maxAge)}. Use at least 180 days, and a year is common.`)] };
  const v = { level: 'ok', findings: [finding('hsts', 'ok', `HSTS is on for ${humanDuration(p.maxAge)}`, `Browsers will use HTTPS only for this site for ${secondsText(p.maxAge)}.`)] };
  if (!p.subdomains) v.findings.push(finding('hsts', 'info', 'HSTS does not cover subdomains', 'Add includeSubDomains if every subdomain can be served over HTTPS.'));
  return v;
}

const enforcedCSP = (m) => {
  const h = getHeader(m, 'content-security-policy');
  return h ? parseCSP(h.value) : null;
};
const findDirective = (ds, name) => ds.find((d) => d.name === name) ?? null;

function auditCSP(m) {
  const ds = enforcedCSP(m);
  if (!ds) {
    if (getHeader(m, 'content-security-policy-report-only')) {
      return { level: 'warn', findings: [finding('csp', 'warn', 'Content-Security-Policy is report-only',
        'The policy reports violations and blocks nothing. Switch to Content-Security-Policy once the reports are clean.')] };
    }
    return { level: 'bad', findings: [finding('csp', 'bad', 'Content-Security-Policy is missing',
      "Nothing limits what scripts, styles and frames the page may load, so injected script runs unchecked. Start with default-src 'self'.")] };
  }
  const details = [];
  let level = 'ok';
  const script = findDirective(ds, 'script-src');
  const fallback = findDirective(ds, 'default-src');
  if (script) {
    for (const risk of sourceRisks('script-src', script.sources)) {
      details.push(finding('csp', 'warn', 'script-src is risky', `${risk}.`));
      level = 'warn';
    }
  } else if (fallback) {
    for (const risk of sourceRisks('default-src', fallback.sources)) {
      details.push(finding('csp', 'warn', 'default-src is risky for scripts', `${risk}.`));
      level = 'warn';
    }
  } else {
    details.push(finding('csp', 'warn', 'Scripts are not restricted', 'The policy has neither script-src nor default-src, so scripts can load from anywhere.'));
    level = 'warn';
  }
  for (const name of ['style-src', 'style-src-elem']) {
    const d = findDirective(ds, name);
    if (d) for (const risk of sourceRisks(name, d.sources)) details.push(finding('csp', 'info', `${name} is permissive`, `${risk}.`));
  }
  if (!findDirective(ds, 'object-src') && !fallback) {
    details.push(finding('csp', 'info', 'object-src is not set', "Plugins such as object and embed are not restricted. Add object-src 'none'."));
  }
  if (!findDirective(ds, 'base-uri')) {
    details.push(finding('csp', 'info', 'base-uri is not set', "An injected base element could redirect every relative address. Add base-uri 'self' or 'none'."));
  }
  let title = 'Content-Security-Policy is enforced';
  let text = `The policy has ${ds.length} directives and blocks what it does not allow.`;
  if (level === 'warn') {
    title = 'Content-Security-Policy has risky sources';
    text = 'The policy is enforced, but it allows things that weaken it, listed below.';
  }
  return { level, findings: [finding('csp', level, title, text), ...details] };
}

function auditNoSniff(m) {
  const h = getHeader(m, 'x-content-type-options');
  if (!h) {
    return { level: 'bad', findings: [finding('nosniff', 'bad', 'X-Content-Type-Options is missing',
      "Browsers may guess a file's type from its content and run a file as script. Send X-Content-Type-Options: nosniff.")] };
  }
  if (lowerASCII(h.value) !== 'nosniff') return { level: 'warn', findings: [finding('nosniff', 'warn', 'X-Content-Type-Options has an unexpected value', 'The only valid value is nosniff.')] };
  return { level: 'ok', findings: [finding('nosniff', 'ok', 'Content sniffing is off', 'Browsers trust the declared content type.')] };
}

function auditFraming(m) {
  const ds = enforcedCSP(m);
  const ancestors = ds ? findDirective(ds, 'frame-ancestors') : null;
  if (ancestors) {
    if (hasSource(ancestors.sources, '*')) return { level: 'warn', findings: [finding('framing', 'warn', 'frame-ancestors allows every site', 'Any site may show this page in a frame, which allows clickjacking.')] };
    return { level: 'ok', findings: [finding('framing', 'ok', 'Framing is limited by frame-ancestors', 'Only the sites the directive names can show this page in a frame.')] };
  }
  const h = getHeader(m, 'x-frame-options');
  if (h) {
    const lower = lowerASCII(h.value);
    if (lower === 'deny' || lower === 'sameorigin') return { level: 'ok', findings: [finding('framing', 'ok', 'Framing is limited by X-Frame-Options', 'Other sites cannot show this page in a frame.')] };
    return { level: 'warn', findings: [finding('framing', 'warn', 'X-Frame-Options has a value browsers ignore', 'Use DENY or SAMEORIGIN, or better, frame-ancestors in a Content-Security-Policy.')] };
  }
  return { level: 'bad', findings: [finding('framing', 'bad', 'Clickjacking protection is missing',
    "Other sites can show this page in a frame and trick people into clicking it. Send frame-ancestors 'none' in a Content-Security-Policy, or X-Frame-Options: DENY.")] };
}

function auditReferrer(m) {
  const h = getHeader(m, 'referrer-policy');
  if (!h) {
    return { level: 'warn', findings: [finding('referrer', 'warn', 'Referrer-Policy is missing',
      'Browsers apply their own default, usually strict-origin-when-cross-origin. Set it explicitly, for example strict-origin-when-cross-origin or no-referrer.')] };
  }
  const tokens = referrerTokens(h.value);
  const last = tokens.length > 0 ? tokens[tokens.length - 1] : '';
  if (lookup(referrerTable, last) === null) return { level: 'warn', findings: [finding('referrer', 'warn', 'Referrer-Policy is not recognised', 'The value is not one of the policies browsers know.')] };
  if (last === 'unsafe-url' || last === 'no-referrer-when-downgrade') {
    return { level: 'warn', findings: [finding('referrer', 'warn', 'Referrer-Policy leaks full addresses', `${last} sends the whole address, with path and query, to other sites.`)] };
  }
  return { level: 'ok', findings: [finding('referrer', 'ok', 'Referrer-Policy limits what is shared', `${last} keeps full addresses away from other sites.`)] };
}

function auditPermissions(m) {
  const h = getHeader(m, 'permissions-policy');
  if (!h) {
    return { level: 'warn', findings: [finding('permissions', 'warn', 'Permissions-Policy is missing',
      'Features such as the camera, microphone and location are not restricted for the page and its frames. For example: Permissions-Policy: camera=(), microphone=(), geolocation=().')] };
  }
  const features = parsePermissions(h.value);
  const open = features.filter(([, val]) => describeAllowlist(val)[1] === 'warn').map(([name]) => name);
  if (open.length > 0) return { level: 'warn', findings: [finding('permissions', 'warn', 'Permissions-Policy allows features for every origin', `Open to everyone: ${open.join(', ')}.`)] };
  return { level: 'ok', findings: [finding('permissions', 'ok', 'Permissions-Policy restricts browser features', `The policy sets ${features.length} features.`)] };
}

function auditCOOP(m) {
  const h = getHeader(m, 'cross-origin-opener-policy');
  if (!h) {
    return { level: 'warn', findings: [finding('coop', 'warn', 'Cross-Origin-Opener-Policy is missing',
      'Windows that open this page, or that it opens, keep a reference to each other. same-origin cuts that link.')] };
  }
  if (lowerASCII(h.value) === 'unsafe-none') return { level: 'warn', findings: [finding('coop', 'warn', 'Cross-Origin-Opener-Policy is off', 'unsafe-none is the default and isolates nothing.')] };
  return { level: 'ok', findings: [finding('coop', 'ok', 'Cross-Origin-Opener-Policy isolates the window', `${lowerASCII(h.value)} separates this page from windows of other origins.`)] };
}

function auditCookies(m) {
  const headers = allHeaders(m, 'set-cookie');
  if (headers.length === 0) return { level: 'ok', findings: [finding('cookies', 'ok', 'No cookies are set', 'Nothing here can be stolen or misused through a cookie.')] };
  const details = [];
  const levels = [];
  let problems = 0;
  for (const h of headers) {
    const c = parseCookie(h.value);
    if (!c.valid) {
      details.push(finding('cookies', 'bad', 'A Set-Cookie header has no name=value pair', `Line ${h.line} does not start with a cookie.`));
      levels.push('bad');
      problems++;
      continue;
    }
    const found = cookieProblems(c);
    if (found.length > 0) problems++;
    for (const p of found) {
      details.push(finding('cookies', p.level, `Cookie ${c.name}: ${p.label}`, p.text));
      levels.push(p.level);
    }
  }
  const word = headers.length === 1 ? 'cookie' : 'cookies';
  const level = worst(levels);
  let title = headers.length === 1 ? 'The cookie has Secure, HttpOnly and SameSite' : `All ${headers.length} ${word} have Secure, HttpOnly and SameSite`;
  let text = 'Cookies are sent over HTTPS only, hidden from scripts and limited across sites.';
  if (problems > 0) {
    title = `${problems} of ${headers.length} ${word} with problems`;
    text = 'Flags are missing or wrong, as listed below.';
  }
  return { level, findings: [finding('cookies', level, title, text), ...details] };
}

function auditCORS(m) {
  const origin = getHeader(m, 'access-control-allow-origin');
  const credentials = getHeader(m, 'access-control-allow-credentials');
  const withCredentials = credentials !== null && credentials.value === 'true';
  if (!origin) {
    if (!credentials) return { level: 'ok', findings: [finding('cors', 'ok', 'No CORS headers', 'Pages of other sites cannot read this response, which is the safe default.')] };
    return { level: 'info', findings: [finding('cors', 'info', 'CORS credentials without an origin', 'Access-Control-Allow-Credentials does nothing without Access-Control-Allow-Origin.')] };
  }
  if (origin.value === '*' && withCredentials) {
    return { level: 'bad', findings: [finding('cors', 'bad', 'CORS allows every origin with credentials',
      'Browsers refuse * together with credentials, and the combination shows a configuration that is trying to open everything. Name the trusted origins exactly.')] };
  }
  if (origin.value === 'null') {
    return { level: 'warn', findings: [finding('cors', 'warn', 'CORS allows the null origin', 'Sandboxed documents and local files send it, so an attacker can use one to read responses.')] };
  }
  const details = [];
  let level = 'ok';
  let title = 'CORS names an origin';
  let text = `Only ${origin.value} may read this response from a page.`;
  if (origin.value === '*') {
    title = 'CORS allows every origin';
    text = 'Any website may read this response. That is fine for public data and wrong for anything private.';
    details.push(finding('cors', 'info', 'Public by design?', 'Make sure nothing here depends on who is asking.'));
  } else {
    const varies = allHeaders(m, 'vary').some((v) => splitTrim(v.value, ',').some((item) => lowerASCII(item) === 'origin' || item === '*'));
    if (!varies) {
      level = 'warn';
      details.push(finding('cors', 'warn', 'Vary: Origin is missing', 'The answer changes with the Origin header, so a cache can hand one site\'s answer to another. Add Vary: Origin.'));
    }
  }
  if (withCredentials) details.push(finding('cors', 'info', 'Credentials are allowed', 'Cookies and authentication are sent, so only list origins that are fully trusted.'));
  for (const name of ['access-control-allow-headers', 'access-control-allow-methods']) {
    const h = getHeader(m, name);
    if (h && h.value === '*' && withCredentials) {
      level = 'warn';
      details.push(finding('cors', 'warn', `${name} is * with credentials`, 'Browsers do not honour * when credentials are used. List the values.'));
    }
  }
  return { level, findings: [finding('cors', level, title, text), ...details] };
}

function auditDisclosure(m) {
  const found = [];
  const server = getHeader(m, 'server');
  if (server && hasDigit(server.value)) found.push(`Server: ${server.value}`);
  for (const name of ['x-powered-by', 'x-aspnet-version', 'x-aspnetmvc-version']) {
    const h = getHeader(m, name);
    if (h) found.push(`${h.name}: ${h.value}`);
  }
  if (found.length === 0) return { level: 'ok', findings: [finding('disclosure', 'ok', 'No version banners', 'The response does not name the software or its version.')] };
  return { level: 'warn', findings: [finding('disclosure', 'warn', 'Headers name the software', `They tell attackers which known bugs to try: ${found.join(', ')}. Remove or shorten them.`)] };
}

export function runAudit(m) {
  const a = { applicable: false, score: 0, grade: '', headline: '', findings: [], present: [], missing: [] };
  if (m.kind === 'request' || m.headers.length === 0) return a;
  a.applicable = true;
  const checks = {
    hsts: auditHSTS(m), csp: auditCSP(m), nosniff: auditNoSniff(m), framing: auditFraming(m), referrer: auditReferrer(m),
    permissions: auditPermissions(m), coop: auditCOOP(m), cookies: auditCookies(m), cors: auditCORS(m), disclosure: auditDisclosure(m),
  };
  for (const [check, points] of WEIGHTS) {
    const v = checks[check];
    if (v.level === 'ok' || v.level === 'info') a.score += points;
    else if (v.level === 'warn') a.score += Math.floor(points / 2);
    a.findings.push(...v.findings);
  }
  if (a.score === 100) a.grade = 'A+';
  else if (a.score >= 90) a.grade = 'A';
  else if (a.score >= 80) a.grade = 'B';
  else if (a.score >= 65) a.grade = 'C';
  else if (a.score >= 50) a.grade = 'D';
  else a.grade = 'F';
  for (const name of SECURITY_HEADERS) {
    if (getHeader(m, lowerASCII(name))) a.present.push(name);
    else a.missing.push(name);
  }
  a.headline = `Grade ${a.grade}, ${a.score} of 100, with ${a.present.length} of ${SECURITY_HEADERS.length} security headers present`;
  return a;
}

export { humanDuration, secondsText };

// --- The page ------------------------------------------------------------------------------------------

const LEVEL_LABELS = { bad: 'Fix', warn: 'Improve', ok: 'Good', info: 'Note' };
const PART_LABELS = { bad: 'Problem', warn: 'Caution', ok: 'Good' };

const errorText = (text) => text.charAt(0).toUpperCase() + text.slice(1) + '.';

export function init(lu) {
  const { $, $$, el } = lu;

  const input = $('#hh-input');
  const status = $('#hh-status');
  const verdict = $('#hh-verdict');
  const problemList = $('#hh-problems');
  const auditBox = $('#hh-audit');
  const auditNote = $('#hh-audit-note');
  const presentList = $('#hh-present');
  const missingList = $('#hh-missing');
  const findingList = $('#hh-findings');
  const headerBox = $('#hh-headers-box');
  const headerList = $('#hh-headers');
  const headerCount = $('#hh-count');

  const setVerdict = (state, text) => {
    verdict.dataset.state = state;
    verdict.textContent = text;
  };

  const chips = (names) => names.map((name) => el('li', { class: 'hh-chip', text: name }));

  const renderAudit = (audit) => {
    auditBox.hidden = !audit.applicable;
    auditNote.hidden = audit.applicable;
    if (!audit.applicable) {
      presentList.replaceChildren();
      missingList.replaceChildren();
      findingList.replaceChildren();
      return;
    }
    presentList.replaceChildren(...chips(audit.present));
    missingList.replaceChildren(...chips(audit.missing));
    findingList.replaceChildren(...audit.findings.map((f) => el('li', { class: 'hh-finding', data: { level: f.level, check: f.check } },
      el('strong', { class: 'hh-finding-label', text: LEVEL_LABELS[f.level] }),
      el('span', { class: 'hh-finding-body' },
        el('strong', { class: 'hh-finding-title', text: f.title }),
        el('span', { class: 'hh-finding-text', text: f.text }),
      ),
    )));
  };

  const renderHeaders = (explained) => {
    headerBox.hidden = explained.length === 0;
    headerList.replaceChildren(...explained.map((e) => el('li', { class: 'hh-header', data: { known: String(e.known) } },
      el('div', { class: 'hh-header-head' },
        el('strong', { class: 'hh-header-name mono', text: e.name }),
        el('span', { class: 'hh-header-line', text: `line ${e.line}` }),
      ),
      el('code', { class: 'hh-header-value', text: e.value === '' ? '(empty value)' : e.value }),
      el('p', { class: 'hh-header-summary', text: e.summary }),
      e.parts.length === 0 ? null : el('ul', { class: 'hh-parts' }, ...e.parts.map((p) => el('li', { class: 'hh-part', data: { level: p.level } },
        el('strong', { class: 'hh-part-label', text: p.label }),
        p.level === '' ? null : el('span', { class: 'hh-part-flag', text: PART_LABELS[p.level] }),
        el('span', { class: 'hh-part-text', text: p.text }),
      ))),
    )));
  };

  const render = () => {
    let message;
    try {
      message = parse(input.value);
    } catch (err) {
      lu.setStatus(status, errorText(err.message), 'info');
      setVerdict('empty', 'Empty');
      problemList.replaceChildren();
      problemList.hidden = true;
      headerCount.textContent = '';
      renderAudit(runAudit({ kind: 'headers', headers: [] }));
      renderHeaders([]);
      return;
    }
    lu.setStatus(status);
    problemList.replaceChildren(...message.problems.map((p) => el('li', { class: 'hh-problem', data: { line: String(p.line) }, text: errorText(p.message) })));
    problemList.hidden = message.problems.length === 0;
    const count = message.headers.length;
    const kind = { response: 'Response', request: 'Request', headers: 'Headers' }[message.kind];
    const where = message.start === '' ? '' : `: ${message.start}`;
    const many = message.responses > 1 ? `, the last of ${message.responses} responses` : '';
    headerCount.textContent = `${kind}${where}${many}. ${count} ${count === 1 ? 'header' : 'headers'}.`;

    const audit = runAudit(message);
    renderAudit(audit);
    renderHeaders(explainAll(message));
    if (count === 0) setVerdict('bad', 'No headers found');
    else if (!audit.applicable) setVerdict('info', `${kind}: the security audit grades the headers of a response`);
    else setVerdict(audit.score >= 90 ? 'ok' : audit.score >= 65 ? 'warn' : 'bad', audit.headline);
  };

  input.addEventListener('input', render);
  for (const button of $$('[data-sample]')) {
    button.addEventListener('click', () => {
      input.value = SAMPLES.find((s) => s.key === button.dataset.sample).text;
      render();
    });
  }
  $('#hh-clear').addEventListener('click', () => {
    input.value = '';
    render();
    input.focus();
  });
  render();
}

export const mcp = {
  inspect: ({ raw } = {}) => {
    if (typeof raw !== 'string' || !raw.trim()) throw new Error(ERR_EMPTY);
    const message = parse(raw);
    return { message, explained: explainAll(message), audit: runAudit(message) };
  },
};
