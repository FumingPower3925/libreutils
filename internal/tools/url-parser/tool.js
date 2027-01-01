// URL Parser and Builder.
//
// This is the browser twin of the Go package pkg/tools/urltool: the same
// split of a URL at the delimiters of RFC 3986, the same errors for the same
// malformed URLs, the same percent-encoding and decoding, the same reading
// and writing of query strings and the same warnings. It is hand-written
// rather than built on the URL class of the browser, which rewrites what it
// reads; the tests hold the two engines to each other.

const HEX = '0123456789ABCDEF';
const encoder = new TextEncoder();

const isAlpha = (c) => (c >= 97 && c <= 122) || (c >= 65 && c <= 90);
const isDigit = (c) => c >= 48 && c <= 57;
const isHex = (c) => isDigit(c) || (c >= 97 && c <= 102) || (c >= 65 && c <= 70);
const code = (s, i) => s.charCodeAt(i);

function unhex(c) {
  if (isDigit(c)) return c - 48;
  return (c >= 97 ? c - 97 : c - 65) + 10;
}

// lower lowers ASCII letters only, as the Go engine does.
const lower = (s) => s.replace(/[A-Z]/g, (letter) => String.fromCharCode(letter.charCodeAt(0) + 32));
const trim = (s) => s.replace(/^[ \t\n\r\f\v]+|[ \t\n\r\f\v]+$/g, '');

// --- Splitting and putting together --------------------------------------------

const SPECIAL = { http: '80', https: '443', ws: '80', wss: '443', ftp: '21' };

function fail(message) {
  throw new Error(message);
}

function validHostChar(c) {
  return c >= 0x80 || isAlpha(c) || isDigit(c) || '-._~%!$&\'()*+,;='.includes(String.fromCharCode(c));
}

function validIPv6(s) {
  if (s.split(':').length - 1 < 2) return false;
  for (let i = 0; i < s.length; i++) {
    const c = code(s, i);
    if (!isHex(c) && c !== 58 && c !== 46) return false;
  }
  return true;
}

export function emptyURL() {
  return {
    scheme: '', hasAuthority: false, username: '', password: '', host: '', port: '', path: '',
    hasQuery: false, query: '', hasFragment: false, fragment: '',
  };
}

function parseAuthority(u, authority) {
  let hostPort = authority;
  const at = authority.lastIndexOf('@');
  if (at >= 0) {
    const userinfo = authority.slice(0, at);
    hostPort = authority.slice(at + 1);
    const colon = userinfo.indexOf(':');
    if (colon >= 0) {
      u.username = userinfo.slice(0, colon);
      u.password = userinfo.slice(colon + 1);
    } else {
      u.username = userinfo;
    }
  }

  let port = '';
  if (hostPort.startsWith('[')) {
    const end = hostPort.indexOf(']');
    if (end < 0 || !validIPv6(hostPort.slice(1, end))) fail('the IPv6 address is not valid');
    u.host = hostPort.slice(0, end + 1);
    const after = hostPort.slice(end + 1);
    if (after !== '') {
      if (after[0] !== ':') fail('only a port can follow an IPv6 address');
      port = after.slice(1);
    }
  } else {
    let host = hostPort;
    const colon = hostPort.lastIndexOf(':');
    if (colon >= 0) {
      host = hostPort.slice(0, colon);
      port = hostPort.slice(colon + 1);
    }
    for (let i = 0; i < host.length; i++) {
      if (!validHostChar(code(host, i))) fail('the host has a character a host cannot have');
    }
    u.host = host;
  }

  if (port !== '') {
    if (port.length > 5 || !/^[0-9]+$/.test(port) || Number(port) > 65535) fail('the port must be a number from 0 to 65535');
    u.port = port;
  }
}

// parse splits text into the parts of a URL, each as it was written, and
// throws an Error that says what is wrong with it.
export function parse(input) {
  const u = emptyURL();
  let rest = trim(input);
  if (rest === '') fail('there is no URL to read');
  for (let i = 0; i < rest.length; i++) {
    if (code(rest, i) < 0x20 || code(rest, i) === 0x7f) fail('the URL contains control characters or line breaks');
  }

  const colon = rest.indexOf(':');
  if (colon < 0) fail('the URL has no scheme: start it with something like https://');
  const scheme = rest.slice(0, colon);
  if (scheme === '' || !isAlpha(code(scheme, 0))) fail('the scheme must start with a letter');
  for (let i = 1; i < scheme.length; i++) {
    const c = code(scheme, i);
    if (!isAlpha(c) && !isDigit(c) && c !== 43 && c !== 45 && c !== 46) fail('the scheme has a character a scheme cannot have');
  }
  u.scheme = scheme;
  rest = rest.slice(colon + 1);

  const hash = rest.indexOf('#');
  if (hash >= 0) {
    u.hasFragment = true;
    u.fragment = rest.slice(hash + 1);
    rest = rest.slice(0, hash);
  }
  const question = rest.indexOf('?');
  if (question >= 0) {
    u.hasQuery = true;
    u.query = rest.slice(question + 1);
    rest = rest.slice(0, question);
  }

  const isSpecial = Object.hasOwn(SPECIAL, lower(scheme));
  if (rest.startsWith('//')) {
    u.hasAuthority = true;
    rest = rest.slice(2);
    let authority = rest;
    const slash = rest.indexOf('/');
    if (slash >= 0) {
      authority = rest.slice(0, slash);
      rest = rest.slice(slash);
    } else {
      rest = '';
    }
    parseAuthority(u, authority);
  } else if (isSpecial) {
    fail(`a ${lower(scheme)} URL needs // after the scheme`);
  }
  u.path = rest;

  if (u.host === '' && u.hasAuthority && lower(u.scheme) !== 'file') fail('the host is empty');
  return u;
}

// toString puts a URL back together. A path that does not start with a slash
// gets one when an authority precedes it, and a password only shows if there
// is a user name or a password to show.
export function toString(u) {
  let out = '';
  if (u.scheme !== '') out += `${u.scheme}:`;
  if (u.hasAuthority) {
    out += '//';
    if (u.username !== '' || u.password !== '') {
      out += u.username;
      if (u.password !== '') out += `:${u.password}`;
      out += '@';
    }
    out += u.host;
    if (u.port !== '') out += `:${u.port}`;
    if (u.path !== '' && u.path[0] !== '/') out += '/';
  }
  out += u.path;
  if (u.hasQuery) out += `?${u.query}`;
  if (u.hasFragment) out += `#${u.fragment}`;
  return out;
}

// origin is the scheme, host and port of a web URL, with the port left out
// when it is the scheme's own; every other URL has the origin "null".
export function origin(u) {
  const scheme = lower(u.scheme);
  if (!Object.hasOwn(SPECIAL, scheme) || u.host === '') return 'null';
  let out = `${scheme}://${lower(u.host)}`;
  if (u.port !== '') {
    const port = u.port.replace(/^0+/, '') || '0';
    if (port !== SPECIAL[scheme]) out += `:${port}`;
  }
  return out;
}

// pathSegments lists the decoded segments of the path, without empty ones.
export function pathSegments(u) {
  return u.path.split('/').filter((segment) => segment !== '').map((segment) => decode(segment).value);
}

// --- Percent-encoding ----------------------------------------------------------

const COMPONENT_SAFE = "-_.!~*'()";
const URI_SAFE = `${COMPONENT_SAFE};/?:@&=+$,#`;
const FORM_SAFE = '*-._';

function encodeText(s, safe, plus) {
  let out = '';
  for (const byte of encoder.encode(s)) {
    if (isAlpha(byte) || isDigit(byte) || safe.includes(String.fromCharCode(byte))) out += String.fromCharCode(byte);
    else if (byte === 32 && plus) out += '+';
    else out += `%${HEX[byte >> 4]}${HEX[byte & 15]}`;
  }
  return out;
}

// encodeComponent is encodeURIComponent, done on the UTF-8 bytes.
export const encodeComponent = (s) => encodeText(s, COMPONENT_SAFE, false);
// encodeURI keeps the delimiters of a URL.
export const encodeURL = (s) => encodeText(s, URI_SAFE, false);
// encodeForm is application/x-www-form-urlencoded.
export const encodeForm = (s) => encodeText(s, FORM_SAFE, true);

// escapeAt returns the byte of the percent-escape at i, or -1.
function escapeAt(s, i) {
  if (i + 2 < s.length && s[i] === '%' && isHex(code(s, i + 1)) && isHex(code(s, i + 2))) {
    return (unhex(code(s, i + 1)) << 4) | unhex(code(s, i + 2));
  }
  return -1;
}

// utf8Rune reads one UTF-8 sequence of bytes at the start of run[at...]: its
// code point and length, or length 0 when the bytes are not valid. It accepts
// exactly what the Go standard library accepts.
function utf8Rune(run, at) {
  const b0 = run[at];
  const cont = (k, lo = 0x80, hi = 0xbf) => at + k < run.length && run[at + k] >= lo && run[at + k] <= hi;
  if (b0 < 0x80) return { cp: b0, size: 1 };
  if (b0 >= 0xc2 && b0 <= 0xdf && cont(1)) return { cp: ((b0 & 0x1f) << 6) | (run[at + 1] & 0x3f), size: 2 };
  if (b0 >= 0xe0 && b0 <= 0xef) {
    const lo = b0 === 0xe0 ? 0xa0 : 0x80;
    const hi = b0 === 0xed ? 0x9f : 0xbf;
    if (cont(1, lo, hi) && cont(2)) return { cp: ((b0 & 0x0f) << 12) | ((run[at + 1] & 0x3f) << 6) | (run[at + 2] & 0x3f), size: 3 };
  }
  if (b0 >= 0xf0 && b0 <= 0xf4) {
    const lo = b0 === 0xf0 ? 0x90 : 0x80;
    const hi = b0 === 0xf4 ? 0x8f : 0xbf;
    if (cont(1, lo, hi) && cont(2) && cont(3)) {
      return { cp: ((b0 & 0x07) << 18) | ((run[at + 1] & 0x3f) << 12) | ((run[at + 2] & 0x3f) << 6) | (run[at + 3] & 0x3f), size: 4 };
    }
  }
  return { cp: 0xfffd, size: 0 };
}

// decodeText turns percent-escapes into the characters they stand for, and
// with plus a + into a space. It never fails: a % that starts no escape stays
// as it is, and so does every escape whose bytes are not valid UTF-8.
function decodeText(s, plus) {
  let value = '';
  let badEscape = false;
  let badUTF8 = false;
  for (let i = 0; i < s.length;) {
    if (s[i] === '%') {
      const start = i;
      const run = [];
      for (;;) {
        const byte = escapeAt(s, i);
        if (byte < 0) break;
        run.push(byte);
        i += 3;
      }
      if (run.length === 0) {
        badEscape = true;
        value += '%';
        i++;
        continue;
      }
      for (let at = 0; at < run.length;) {
        const { cp, size } = utf8Rune(run, at);
        if (size === 0) {
          badUTF8 = true;
          value += s.slice(start + 3 * at, start + 3 * at + 3);
          at++;
        } else {
          value += String.fromCodePoint(cp);
          at += size;
        }
      }
      continue;
    }
    value += plus && s[i] === '+' ? ' ' : s[i];
    i++;
  }
  return { value, badEscape, badUTF8 };
}

// decode is decodeURIComponent made forgiving: clean says whether anything
// had to be left as written.
export function decode(s) {
  const { value, badEscape, badUTF8 } = decodeText(s, false);
  return { value, clean: !badEscape && !badUTF8 };
}

// decodeForm is decode with plus signs read as spaces.
export function decodeForm(s) {
  const { value, badEscape, badUTF8 } = decodeText(s, true);
  return { value, clean: !badEscape && !badUTF8 };
}

// --- Query strings -------------------------------------------------------------

// parseQuery splits a query string at the ampersands and each part at its
// first equals sign. Empty parts are skipped; repeated names stay separate.
export function parseQuery(query) {
  const params = [];
  if (query === '') return params;
  for (const part of query.split('&')) {
    if (part === '') continue;
    const equals = part.indexOf('=');
    const rawKey = equals >= 0 ? part.slice(0, equals) : part;
    const rawValue = equals >= 0 ? part.slice(equals + 1) : '';
    params.push({
      key: decodeForm(rawKey).value,
      value: decodeForm(rawValue).value,
      rawKey,
      rawValue,
      hasValue: equals >= 0,
    });
  }
  return params;
}

function encodeQueryPart(s, plus) {
  const out = encodeComponent(s);
  return plus ? out.replaceAll('%20', '+') : out;
}

function rawOr(raw = '', decoded, options) {
  if (!options.reencode && decodeForm(raw).value === decoded) return raw;
  return encodeQueryPart(decoded, options.plusForSpace);
}

// buildQuery writes parameters as a query string. A parameter whose raw text
// still decodes to its key and value keeps that text, unless reencode is set.
export function buildQuery(params, options = {}) {
  const parts = [];
  for (const p of params) {
    if (p.key === '' && p.value === '' && !p.hasValue) continue;
    let part = rawOr(p.rawKey, p.key, options);
    if (p.hasValue) part += `=${rawOr(p.rawValue, p.value, options)}`;
    parts.push(part);
  }
  return parts.join('&');
}

function compareCodePoints(a, b) {
  const left = Array.from(a, (char) => char.codePointAt(0));
  const right = Array.from(b, (char) => char.codePointAt(0));
  for (let i = 0; i < left.length && i < right.length; i++) {
    if (left[i] !== right[i]) return left[i] < right[i] ? -1 : 1;
  }
  return Math.sign(left.length - right.length);
}

// sortParams orders parameters by name, by code point; equal names keep their order.
export function sortParams(params) {
  return params.map((p, i) => [p, i]).sort((x, y) => compareCodePoints(x[0].key, y[0].key) || x[1] - y[1]).map(([p]) => p);
}

function quote(s) {
  let out = '"';
  for (const char of s) {
    const c = char.codePointAt(0);
    if (char === '"') out += '\\"';
    else if (char === '\\') out += '\\\\';
    else if (c === 8) out += '\\b';
    else if (c === 12) out += '\\f';
    else if (c === 10) out += '\\n';
    else if (c === 13) out += '\\r';
    else if (c === 9) out += '\\t';
    else if (c < 0x20) out += `\\u${c.toString(16).padStart(4, '0')}`;
    else out += char;
  }
  return `${out}"`;
}

// paramsJSON writes parameters as a JSON object indented by two spaces. A
// name that repeats becomes a list, and a parameter without an equals sign is null.
export function paramsJSON(params) {
  const groups = new Map();
  for (const p of params) {
    if (p.key === '' && p.value === '' && !p.hasValue) continue;
    if (!groups.has(p.key)) groups.set(p.key, []);
    groups.get(p.key).push(p);
  }
  if (groups.size === 0) return '{}';
  const scalar = (p) => (p.hasValue ? quote(p.value) : 'null');
  const members = [];
  for (const [name, list] of groups) {
    const value = list.length === 1 ? scalar(list[0]) : `[\n${list.map((p) => `    ${scalar(p)}`).join(',\n')}\n  ]`;
    members.push(`  ${quote(name)}: ${value}`);
  }
  return `{\n${members.join(',\n')}\n}`;
}

// A reader for the small part of JSON that parameters use: one object whose
// values are text, numbers, true, false, null or lists of those.
class Reader {
  constructor(text) {
    this.s = text;
    this.i = 0;
  }

  space() {
    while (this.i < this.s.length && ' \t\n\r'.includes(this.s[this.i])) this.i++;
  }

  unexpected() {
    if (this.i >= this.s.length) return new Error('the JSON ends too early');
    const c = this.s.codePointAt(this.i);
    if (c >= 0x20 && c <= 0x7e) {
      const char = String.fromCodePoint(c);
      return new Error(`the JSON has an unexpected "${char === '"' || char === '\\' ? '\\' : ''}${char}"`);
    }
    return new Error(`the JSON has an unexpected character U+${c.toString(16).toUpperCase().padStart(4, '0')}`);
  }

  take(char) {
    this.space();
    if (this.s[this.i] === char) {
      this.i++;
      return true;
    }
    return false;
  }

  hex4() {
    const digits = this.s.slice(this.i, this.i + 4);
    if (digits.length < 4 || !/^[0-9A-Fa-f]{4}$/.test(digits)) return -1;
    this.i += 4;
    return parseInt(digits, 16);
  }

  string() {
    this.space();
    if (this.s[this.i] !== '"') throw this.unexpected();
    this.i++;
    let out = '';
    for (;;) {
      if (this.i >= this.s.length) throw new Error('the JSON ends too early');
      const char = this.s[this.i];
      if (char === '"') {
        this.i++;
        return out;
      }
      if (code(this.s, this.i) < 0x20) throw this.unexpected();
      if (char !== '\\') {
        out += char;
        this.i++;
        continue;
      }
      this.i++;
      if (this.i >= this.s.length) throw new Error('the JSON ends too early');
      const escape = this.s[this.i];
      this.i++;
      const simple = { '"': '"', '\\': '\\', '/': '/', b: '\b', f: '\f', n: '\n', r: '\r', t: '\t' };
      if (Object.hasOwn(simple, escape)) {
        out += simple[escape];
      } else if (escape === 'u') {
        let n = this.hex4();
        if (n < 0) {
          this.i--;
          throw this.unexpected();
        }
        if (n >= 0xd800 && n < 0xdc00 && this.s.startsWith('\\u', this.i)) {
          const save = this.i;
          this.i += 2;
          const low = this.hex4();
          if (low >= 0xdc00 && low < 0xe000) n = 0x10000 + ((n - 0xd800) << 10) + (low - 0xdc00);
          else this.i = save;
        }
        if (n >= 0xd800 && n < 0xe000) n = 0xfffd;
        out += String.fromCodePoint(n);
      } else {
        this.i--;
        throw this.unexpected();
      }
    }
  }

  // scalar reads one value: its text and whether it has one.
  scalar() {
    this.space();
    if (this.i >= this.s.length) throw this.unexpected();
    const c = this.s[this.i];
    if (c === '"') return { value: this.string(), has: true };
    if (c === '-' || (c >= '0' && c <= '9')) {
      const start = this.i;
      const digits = () => {
        let n = 0;
        while (this.i < this.s.length && this.s[this.i] >= '0' && this.s[this.i] <= '9') {
          this.i++;
          n++;
        }
        return n;
      };
      if (this.s[this.i] === '-') this.i++;
      if (this.s[this.i] === '0') this.i++;
      else if (digits() === 0) throw this.unexpected();
      if (this.s[this.i] === '.') {
        this.i++;
        if (digits() === 0) throw this.unexpected();
      }
      if (this.s[this.i] === 'e' || this.s[this.i] === 'E') {
        this.i++;
        if (this.s[this.i] === '+' || this.s[this.i] === '-') this.i++;
        if (digits() === 0) throw this.unexpected();
      }
      return { value: this.s.slice(start, this.i), has: true };
    }
    for (const word of ['true', 'false', 'null']) {
      if (this.s.startsWith(word, this.i)) {
        this.i += word.length;
        return word === 'null' ? { value: '', has: false } : { value: word, has: true };
      }
    }
    if (c === '{' || c === '[') throw new Error('a value must be text, a number, true, false, null or a list of those');
    throw this.unexpected();
  }
}

// parseParamsJSON reads parameters from a JSON object such as
// {"page": 2, "tag": ["a", "b"], "flag": null}: a list repeats the name and
// null leaves the value out. Numbers keep the digits as written.
export function parseParamsJSON(text) {
  const r = new Reader(text);
  if (!r.take('{')) {
    r.space();
    if (r.i < r.s.length) fail('expected a JSON object such as {"page": "2"}');
    fail('there is no JSON to read');
  }
  const params = [];
  const add = (key, { value, has }) => params.push({ key, value, rawKey: '', rawValue: '', hasValue: has });
  if (!r.take('}')) {
    for (;;) {
      const key = r.string();
      if (!r.take(':')) throw r.unexpected();
      if (r.take('[')) {
        if (!r.take(']')) {
          for (;;) {
            add(key, r.scalar());
            if (r.take(']')) break;
            if (!r.take(',')) throw r.unexpected();
          }
        }
      } else {
        add(key, r.scalar());
      }
      if (r.take('}')) break;
      if (!r.take(',')) throw r.unexpected();
    }
  }
  r.space();
  if (r.i < r.s.length) throw r.unexpected();
  return params;
}

// --- Warnings ------------------------------------------------------------------

export const WARNINGS = {
  credentials: 'The URL carries a user name or password. Anyone who sees the link can read them, and they end up in logs and history.',
  'bad-escape': 'A % is not followed by two hex digits, so it is not a valid percent-escape.',
  'invalid-utf8': 'A percent-escape stands for bytes that are not valid UTF-8 text.',
  'unsafe-chars': 'Some characters (spaces, quotes, angle brackets or letters beyond ASCII) are written as they are and should be percent-encoded.',
  'mixed-encoding': 'The encoding is mixed: the URL has both percent-escapes and raw characters beyond ASCII, or escapes in capitals and in lower case.',
};

const UNSAFE = '"<>\\^`{|}';

// warnings inspects a URL for credentials and for encoding that is broken,
// unsafe or inconsistent, and lists what it finds in a fixed order.
export function warnings(u) {
  const has = new Set();
  if (u.username !== '' || u.password !== '') has.add('credentials');

  let rawHigh = false;
  let escHigh = false;
  let upper = false;
  let lowerCase = false;
  for (const part of [u.username, u.password, u.path, u.query, u.fragment]) {
    const d = decodeText(part, false);
    if (d.badEscape) has.add('bad-escape');
    if (d.badUTF8) has.add('invalid-utf8');
    for (let i = 0; i < part.length; i++) {
      const c = code(part, i);
      const byte = escapeAt(part, i);
      if (byte >= 0) {
        if (byte >= 0x80) escHigh = true;
        for (const digit of [code(part, i + 1), code(part, i + 2)]) {
          if (digit >= 97 && digit <= 102) lowerCase = true;
          else if (digit >= 65 && digit <= 70) upper = true;
        }
        i += 2;
        continue;
      }
      if (c >= 0x80 || c <= 0x20 || c === 0x7f || UNSAFE.includes(part[i])) has.add('unsafe-chars');
      if (c >= 0x80) rawHigh = true;
    }
  }
  if ((rawHigh && escHigh) || (upper && lowerCase)) has.add('mixed-encoding');

  return Object.keys(WARNINGS).filter((name) => has.has(name)).map((name) => ({ code: name, message: WARNINGS[name] }));
}

// --- The page ------------------------------------------------------------------

const SAMPLES = {
  rest: 'https://api.example.com/v2/users?page=2&per_page=50&sort=-created_at&filter%5Bstatus%5D=active&tag=news&tag=tech&q=hello+world#results',
  oauth: 'https://auth.example.com/oauth2/authorize?response_type=code&client_id=s6BhdRkqt3&redirect_uri=https%3A%2F%2Fapp.example.org%2Fcallback&scope=openid%20profile%20email&state=xyz%20123&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256',
  deeplink: 'myapp://open/item/42?ref=email&utm_source=newsletter#section-2',
  ipv6: 'http://admin:s3cret@[2001:db8::1]:8080/status?verbose=1#top',
};

const CODEC_SAMPLE = 'name=Zoë & Co/100% (new) ~ €5';

const WARNING_LABELS = {
  credentials: 'Embedded credentials',
  'bad-escape': 'Broken escape',
  'invalid-utf8': 'Invalid UTF-8',
  'unsafe-chars': 'Unencoded characters',
  'mixed-encoding': 'Mixed encoding',
};

// Each editable component of the page: its field, and how it reads from and
// writes to the URL.
const COMPONENTS = [
  ['#up-scheme', 'scheme'],
  ['#up-username', 'username'],
  ['#up-password', 'password'],
  ['#up-host', 'host'],
  ['#up-port', 'port'],
  ['#up-path', 'path'],
  ['#up-hash', 'fragment'],
];

export function init(lu) {
  const { $, el } = lu;

  const bar = $('#up-url');
  const verdict = $('#up-verdict');
  const warningList = $('#up-warnings');
  const status = $('#up-status');
  const fields = COMPONENTS.map(([selector, name]) => ({ input: $(selector), name }));
  const originField = $('#up-origin');
  const queryField = $('#up-query');
  const segmentList = $('#up-segments');
  const segmentsEmpty = $('#up-segments-empty');
  const tableBody = $('#up-params-body');
  const tableWrap = tableBody.closest('.table-wrap');
  const paramsEmpty = $('#up-params-empty');
  const plusBox = $('#up-plus');
  const importBox = $('#up-import-box');
  const importText = $('#up-import');
  const importStatus = $('#up-import-status');
  const paramButtons = ['#up-add', '#up-sort', '#up-copy-json', '#up-import-toggle', '#up-clear-params'].map((selector) => $(selector));

  // model is the URL being worked on, or null while the bar holds none.
  let model = null;
  let params = [];

  const queryOptions = (reencode = false) => ({ plusForSpace: plusBox.checked, reencode });

  const setVerdict = (state, text) => {
    verdict.dataset.state = state;
    verdict.textContent = text;
  };

  const renderWarnings = () => {
    const found = model ? warnings(model) : [];
    warningList.replaceChildren(...found.map((warning) => el('li', { class: 'up-warning', data: { code: warning.code } },
      el('strong', { class: 'up-warning-label', text: WARNING_LABELS[warning.code] }),
      el('span', { text: warning.message }),
    )));
    warningList.hidden = found.length === 0;
    return found.length;
  };

  const renderSegments = () => {
    const segments = model ? pathSegments(model) : [];
    segmentList.replaceChildren(...segments.map((segment) => el('li', { class: 'mono', text: segment })));
    segmentList.hidden = segments.length === 0;
    segmentsEmpty.hidden = segments.length > 0;
  };

  // renderComponents writes every field except the one being typed in.
  const renderComponents = (except = null) => {
    for (const { input, name } of fields) {
      if (input === except) continue;
      input.value = model ? model[name] : '';
    }
    originField.value = model ? origin(model) : '';
    queryField.value = model ? model.query : '';
    renderSegments();
  };

  const renderState = () => {
    if (!model) return;
    const count = renderWarnings();
    setVerdict(count ? 'warn' : 'ok', count ? `Valid URL, ${count} ${count === 1 ? 'warning' : 'warnings'}` : 'Valid URL');
  };

  // encodedText is how a parameter is written in the query string.
  const encodedText = (param) => buildQuery([param], queryOptions());

  const decodedText = (param) => (param.hasValue ? `${param.key}=${param.value}` : param.key);

  const encodedCell = (cell, param) => {
    const encoded = encodedText(param);
    const same = encoded === decodedText(param);
    cell.textContent = same ? '–' : encoded;
    cell.classList.toggle('up-muted', same);
  };

  const renderTable = () => {
    const rows = params.map((param, index) => {
      const number = index + 1;
      const keyInput = el('input', { type: 'text', class: 'mono', value: param.key, autocomplete: 'off', spellcheck: 'false', 'aria-label': `Name of parameter ${number}` });
      const valueInput = el('input', { type: 'text', class: 'mono', value: param.value, autocomplete: 'off', spellcheck: 'false', 'aria-label': `Value of parameter ${number}` });
      const cell = el('td', { class: 'mono up-encoded' });
      encodedCell(cell, param);
      const remove = el('button', { type: 'button', class: 'btn btn-quiet btn-small', text: 'Delete', 'aria-label': `Delete parameter ${number}` });
      keyInput.addEventListener('input', () => {
        param.key = keyInput.value;
        changed(() => encodedCell(cell, param));
      });
      valueInput.addEventListener('input', () => {
        param.value = valueInput.value;
        if (param.value !== '') param.hasValue = true;
        changed(() => encodedCell(cell, param));
      });
      remove.addEventListener('click', () => {
        params.splice(params.indexOf(param), 1);
        renderTable();
        changed();
      });
      return el('tr', {}, el('td', {}, keyInput), el('td', {}, valueInput), cell, el('td', { class: 'up-actions' }, remove));
    });
    tableBody.replaceChildren(...rows);
    tableWrap.hidden = rows.length === 0;
    paramsEmpty.hidden = rows.length > 0;
  };

  // changed writes the parameters into the URL, and the URL into the bar.
  const changed = (after) => {
    if (!model) return;
    model.query = buildQuery(params, queryOptions());
    model.hasQuery = model.query !== '';
    bar.value = toString(model);
    queryField.value = model.query;
    renderState();
    after?.();
  };

  const enableParams = () => {
    for (const button of paramButtons) button.disabled = !model;
  };

  const setModel = (url, except = null) => {
    model = url;
    renderComponents(except);
    renderState();
    enableParams();
  };

  // readBar takes the URL from the text in the bar.
  const readBar = () => {
    if (bar.value.trim() === '') {
      model = null;
      params = [];
      renderComponents();
      renderWarnings();
      renderTable();
      enableParams();
      setVerdict('empty', 'Empty');
      lu.setStatus(status);
      return;
    }
    try {
      const url = parse(bar.value);
      params = parseQuery(url.query);
      setModel(url);
      renderTable();
      lu.setStatus(status);
    } catch (err) {
      model = null;
      params = [];
      renderComponents();
      renderWarnings();
      renderTable();
      enableParams();
      setVerdict('error', 'Invalid URL');
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  };

  // editComponent puts the fields together into a URL. A URL that does not
  // hold is not written into the bar; the reason is shown instead.
  const editComponent = (input) => {
    const url = emptyURL();
    for (const field of fields) url[field.name] = field.input.value;
    if (url.fragment.startsWith('#')) url.fragment = url.fragment.slice(1);
    url.hasFragment = url.fragment !== '';
    url.query = model ? model.query : '';
    url.hasQuery = url.query !== '';
    url.hasAuthority = Boolean(model?.hasAuthority) || url.host !== '' || url.username !== '' || url.port !== '';
    const text = toString(url);
    let parsed;
    try {
      parsed = parse(text);
    } catch (err) {
      lu.setStatus(status, `Not applied: ${lu.errorText(err)}`, 'error');
      return;
    }
    lu.setStatus(status);
    bar.value = text;
    params = parseQuery(parsed.query);
    setModel(parsed, input);
    renderTable();
  };

  bar.addEventListener('input', readBar);
  for (const { input } of fields) input.addEventListener('input', () => editComponent(input));
  $('#up-clear').addEventListener('click', () => {
    bar.value = '';
    readBar();
    bar.focus();
  });
  for (const button of lu.$$('[data-sample]')) {
    button.addEventListener('click', () => {
      bar.value = SAMPLES[button.dataset.sample];
      readBar();
    });
  }

  // --- Query parameters ---
  $('#up-add').addEventListener('click', () => {
    params.push({ key: '', value: '', rawKey: '', rawValue: '', hasValue: false });
    renderTable();
    tableBody.lastElementChild.querySelector('input').focus();
  });
  $('#up-sort').addEventListener('click', () => {
    params = sortParams(params);
    renderTable();
    changed();
  });
  $('#up-clear-params').addEventListener('click', () => {
    params = [];
    renderTable();
    changed();
  });
  $('#up-copy-json').addEventListener('click', (event) => {
    lu.copyText(paramsJSON(params), event.currentTarget);
  });
  // Writing the query again with the other way of spelling a space changes
  // every parameter, so they are all written afresh.
  plusBox.addEventListener('change', () => {
    if (!model) return;
    model.query = buildQuery(params, queryOptions(true));
    params = parseQuery(model.query);
    model.hasQuery = model.query !== '';
    bar.value = toString(model);
    queryField.value = model.query;
    renderTable();
    renderState();
  });
  $('#up-import-toggle').addEventListener('click', () => {
    importBox.hidden = !importBox.hidden;
    if (!importBox.hidden) {
      importText.value = paramsJSON(params);
      importText.focus();
    }
    lu.setStatus(importStatus);
  });
  $('#up-import-apply').addEventListener('click', () => {
    try {
      params = parseParamsJSON(importText.value);
    } catch (err) {
      lu.setStatus(importStatus, lu.errorText(err), 'error');
      return;
    }
    renderTable();
    changed();
    importBox.hidden = true;
    lu.setStatus(status, `Replaced the query with ${params.length} ${params.length === 1 ? 'parameter' : 'parameters'}.`, 'info');
  });

  // --- Encode and decode ---
  const codecInput = $('#up-codec-input');
  const codecStatus = $('#up-codec-status');
  const outputs = {
    component: $('#up-enc-component'),
    uri: $('#up-enc-uri'),
    form: $('#up-enc-form'),
    decodedComponent: $('#up-dec-component'),
    decodedForm: $('#up-dec-form'),
  };
  const codec = () => {
    const text = codecInput.value;
    outputs.component.value = encodeComponent(text);
    outputs.uri.value = encodeURL(text);
    outputs.form.value = encodeForm(text);
    const plain = decode(text);
    const form = decodeForm(text);
    outputs.decodedComponent.value = plain.value;
    outputs.decodedForm.value = form.value;
    if (plain.clean) lu.setStatus(codecStatus);
    else lu.setStatus(codecStatus, 'Some % signs are not valid escapes, or stand for bytes that are not UTF-8 text. They are left as they are in the decoded text.', 'warn');
  };
  codecInput.addEventListener('input', codec);
  $('#up-codec-sample').addEventListener('click', () => {
    codecInput.value = CODEC_SAMPLE;
    codec();
  });
  $('#up-codec-clear').addEventListener('click', () => {
    codecInput.value = '';
    codec();
    codecInput.focus();
  });

  lu.bindTabs($('.tab-group'));
  readBar();
  codec();
}

export const mcp = {
  parse: ({ url } = {}) => {
    if (typeof url !== 'string' || !url.trim()) throw new Error('url is required');
    const u = parse(url);
    return { url: u, normalized: toString(u), origin: origin(u), path_segments: pathSegments(u), warnings: warnings(u) };
  },
  build_query: ({ params = [], plus_for_space = false, reencode = false, sort = false } = {}) => {
    const list = sort ? sortParams(params) : params;
    return { query: buildQuery(list, { plusForSpace: Boolean(plus_for_space), reencode: Boolean(reencode) }), params_json: paramsJSON(list) };
  },
  encode_decode: ({ action, text = '' } = {}) => {
    if (action === 'encode_uri') return { output: encodeURL(text) };
    if (action === 'encode_component') return { output: encodeComponent(text) };
    if (action === 'encode_form') return { output: encodeForm(text) };
    if (action === 'decode') { const r = decode(text); return { output: r.value, clean: r.clean }; }
    if (action === 'decode_form') { const r = decodeForm(text); return { output: r.value, clean: r.clean }; }
    throw new Error(`unknown action "${action}"`);
  },
};
