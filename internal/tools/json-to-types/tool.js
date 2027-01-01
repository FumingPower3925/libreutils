// JSON to Go, TypeScript and JSON Schema.
//
// This is the browser twin of the Go package pkg/tools/jsontypes: the same
// inference from every value of a sample, the same names, the same three
// outputs byte for byte, and the same error messages with the same positions.
// The tests feed both the same generated samples and hold every output to the
// other.

// --- JSON tree --------------------------------------------------------------------
//
// The twin of pkg/tools/jsontree: JSON, and JSON with comments and trailing
// commas, read into a tree that keeps the order of the keys and the digits of
// every number as they were written, and written back as JSON.

const MAX_DEPTH = 1000;

const newNull = () => ({ kind: 'Null', raw: 'null' });
const newBool = (b) => ({ kind: 'Boolean', raw: b ? 'true' : 'false' });
const newNumber = (raw) => ({ kind: 'Number', raw });
const newString = (str) => ({ kind: 'String', str });
const newDateTime = (raw) => ({ kind: 'DateTime', raw });
const newArray = (items = []) => ({ kind: 'Array', items });
const newObject = () => ({ kind: 'Object', members: [] });

// find returns the position of a key in an object, or -1.
function find(object, key) {
  const { members } = object;
  if (members.length <= 16) {
    for (let i = 0; i < members.length; i++) if (members[i].key === key) return i;
    return -1;
  }
  if (!object.index || object.index.size !== members.length) {
    object.index = new Map();
    for (let i = 0; i < members.length; i++) object.index.set(members[i].key, i);
  }
  return object.index.size === members.length ? (object.index.get(key) ?? -1) : members.findIndex((m) => m.key === key);
}

const getMember = (object, key) => {
  const at = find(object, key);
  return at < 0 ? null : object.members[at].value;
};

// setMember gives the key a value. A key that is already there keeps its place.
function setMember(object, key, value) {
  const at = find(object, key);
  if (at >= 0) {
    object.members[at].value = value;
    return;
  }
  object.members.push({ key, value });
  if (object.index) object.index.set(key, object.members.length - 1);
}

export class JsonSyntaxError extends Error {
  constructor(message, line, column) {
    super(`line ${line}, column ${column}: ${message}`);
    this.name = 'JsonSyntaxError';
    this.detail = message;
    this.line = line;
    this.column = column;
  }
}

class Failure {
  constructor(pos, message) {
    this.pos = pos;
    this.message = message;
  }
}

const hex = (code, width = 4) => code.toString(16).toUpperCase().padStart(width, '0');

// show names a character for a message: itself in quotes, or its code point
// when it cannot be seen.
function show(c) {
  const invisible = c < 0x20 || (c >= 0x7f && c <= 0xa0) || c === 0xad || (c >= 0x2000 && c <= 0x200f)
    || (c >= 0x2028 && c <= 0x202f) || (c >= 0x205f && c <= 0x206f) || c === 0x3000 || c === 0xfeff || (c >= 0xfff0 && c <= 0xffff);
  if (invisible) return `character U+${hex(c)}`;
  if (c === 0x22) return `'"'`;
  return `"${String.fromCodePoint(c)}"`;
}

const isDigit = (c) => c >= 0x30 && c <= 0x39;
const isHex = (c) => isDigit(c) || (c >= 0x61 && c <= 0x66) || (c >= 0x41 && c <= 0x46);
const isLetter = (c) => (c >= 0x61 && c <= 0x7a) || (c >= 0x41 && c <= 0x5a);

// locate turns a position in text (a UTF-16 index) into a line and a column,
// both from 1. The column counts characters, not UTF-16 units.
function locate(text, pos) {
  const before = text.slice(0, pos);
  const start = before.lastIndexOf('\n') + 1;
  let line = 1;
  for (let at = before.indexOf('\n'); at >= 0; at = before.indexOf('\n', at + 1)) line++;
  let column = 1;
  for (let i = start; i < before.length; i++) {
    const c = before.charCodeAt(i);
    if (c >= 0xdc00 && c <= 0xdfff && i > start && before.charCodeAt(i - 1) >= 0xd800 && before.charCodeAt(i - 1) <= 0xdbff) continue;
    column++;
  }
  return { line, column };
}

function hex4(text, at) {
  return parseInt(text.substr(at, 4), 16);
}

// unescape decodes the inside of a string whose escapes are well formed. A
// half of a surrogate pair that has no partner becomes U+FFFD.
function unescape(raw) {
  let out = '';
  for (let i = 0; i < raw.length; i++) {
    const c = raw[i];
    if (c !== '\\') {
      out += c;
      continue;
    }
    i++;
    switch (raw[i]) {
      case 'b': out += '\b'; break;
      case 'f': out += '\f'; break;
      case 'n': out += '\n'; break;
      case 'r': out += '\r'; break;
      case 't': out += '\t'; break;
      case 'u': {
        const code = hex4(raw, i + 1);
        i += 4;
        if (code >= 0xd800 && code < 0xdc00) {
          if (i + 7 <= raw.length && raw[i + 1] === '\\' && raw[i + 2] === 'u') {
            const low = hex4(raw, i + 3);
            if (low >= 0xdc00 && low < 0xe000) {
              out += String.fromCharCode(code, low);
              i += 6;
              break;
            }
          }
          out += '\ufffd';
        } else if (code >= 0xdc00 && code < 0xe000) {
          out += '\ufffd';
        } else {
          out += String.fromCharCode(code);
        }
        break;
      }
      default: out += raw[i];
    }
  }
  return out;
}

class JsonParser {
  constructor(s, opt) {
    this.s = s;
    this.pos = 0;
    this.opt = opt;
  }

  fail(pos, message) {
    throw new Failure(pos, message);
  }

  peek() {
    return this.pos < this.s.length ? this.s.charCodeAt(this.pos) : -1;
  }

  describe() {
    return this.pos >= this.s.length ? 'Unexpected end of input' : `Unexpected ${show(this.s.codePointAt(this.pos))}`;
  }

  unexpected(expect, key = false) {
    let hint = '';
    if (this.pos < this.s.length) {
      const c = this.s.charCodeAt(this.pos);
      if (c === 0x2f && !this.opt.comments) hint = ' (comments are not allowed in JSON)';
      else if (c === 0x27) hint = ' (use double quotes for strings and keys)';
      else if (key && (isLetter(c) || c === 0x5f || c === 0x24 || isDigit(c))) hint = ' (keys must be in double quotes)';
    }
    this.fail(this.pos, `${this.describe()}, expected ${expect}${hint}`);
  }

  // skip passes white space, and comments where they are allowed.
  skip() {
    for (;;) {
      const c = this.peek();
      if (c === 0x20 || c === 0x09 || c === 0x0a || c === 0x0d) {
        this.pos++;
      } else if (c === 0x2f && this.opt.comments && this.pos + 1 < this.s.length) {
        const next = this.s.charCodeAt(this.pos + 1);
        if (next === 0x2f) {
          const end = this.s.indexOf('\n', this.pos);
          this.pos = end < 0 ? this.s.length : end;
        } else if (next === 0x2a) {
          const end = this.s.indexOf('*/', this.pos + 2);
          if (end < 0) this.fail(this.pos, 'Unterminated comment');
          this.pos = end + 2;
        } else {
          return;
        }
      } else {
        return;
      }
    }
  }

  value(depth, expect) {
    const c = this.peek();
    if (c === 0x7b) return this.object(depth + 1);
    if (c === 0x5b) return this.array(depth + 1);
    if (c === 0x22) return newString(this.str());
    if (c === 0x2d || isDigit(c)) return this.number();
    if (c === 0x74) return this.literal('true', 'Boolean');
    if (c === 0x66) return this.literal('false', 'Boolean');
    if (c === 0x6e) return this.literal('null', 'Null');
    return this.unexpected(expect);
  }

  enter(depth) {
    if (depth > MAX_DEPTH) this.fail(this.pos, `Nesting is deeper than ${MAX_DEPTH} levels`);
  }

  // closing reads what follows an element of a container: a comma and the
  // next element (false), or the closing bracket (true).
  closing(end) {
    const c = this.peek();
    if (c === 0x2c) {
      const comma = this.pos;
      this.pos++;
      this.skip();
      if (this.peek() === end) {
        if (!this.opt.trailingCommas) this.fail(comma, 'Trailing comma is not allowed');
        this.pos++;
        return true;
      }
      return false;
    }
    if (c === end) {
      this.pos++;
      return true;
    }
    this.unexpected(`"," or "${String.fromCharCode(end)}"`);
    return true;
  }

  object(depth) {
    this.enter(depth);
    const node = newObject();
    this.pos++;
    this.skip();
    if (this.peek() === 0x7d) {
      this.pos++;
      return node;
    }
    for (let first = true; ; first = false) {
      if (this.peek() !== 0x22) this.unexpected(first ? 'a string key or "}"' : 'a string key', true);
      const key = this.str();
      this.skip();
      if (this.peek() !== 0x3a) this.unexpected('":"');
      this.pos++;
      this.skip();
      setMember(node, key, this.value(depth, 'a value'));
      this.skip();
      if (this.closing(0x7d)) return node;
    }
  }

  array(depth) {
    this.enter(depth);
    const node = newArray();
    this.pos++;
    this.skip();
    if (this.peek() === 0x5d) {
      this.pos++;
      return node;
    }
    let expect = 'a value or "]"';
    for (;;) {
      node.items.push(this.value(depth, expect));
      expect = 'a value';
      this.skip();
      if (this.closing(0x5d)) return node;
    }
  }

  // str reads a string and returns its decoded text.
  str() {
    const start = this.pos;
    this.pos++;
    let escaped = false;
    for (;;) {
      if (this.pos >= this.s.length) this.fail(start, 'Unterminated string');
      const c = this.s.charCodeAt(this.pos);
      if (c === 0x22) {
        this.pos++;
        const raw = this.s.slice(start + 1, this.pos - 1);
        return escaped ? unescape(raw) : raw;
      }
      if (c < 0x20) this.fail(this.pos, `Unescaped control character U+${hex(c)} in a string`);
      if (c !== 0x5c) {
        this.pos++;
        continue;
      }
      escaped = true;
      this.pos++;
      if (this.pos >= this.s.length) this.fail(start, 'Unterminated string');
      const e = this.s[this.pos];
      if ('"\\/bfnrt'.includes(e)) {
        this.pos++;
      } else if (e === 'u') {
        for (let i = 1; i <= 4; i++) {
          if (this.pos + i >= this.s.length) this.fail(start, 'Unterminated string');
          if (!isHex(this.s.charCodeAt(this.pos + i))) this.fail(this.pos + i, 'Invalid \\u escape, expected 4 hexadecimal digits');
        }
        this.pos += 5;
      } else {
        this.fail(this.pos - 1, `Invalid escape: a backslash followed by ${show(this.s.codePointAt(this.pos))}`);
      }
    }
  }

  number() {
    const start = this.pos;
    if (this.peek() === 0x2d) {
      this.pos++;
      if (!isDigit(this.peek())) this.unexpected('a digit after "-"');
    }
    if (this.peek() === 0x30) {
      this.pos++;
      if (isDigit(this.peek())) this.fail(this.pos, 'Leading zeros are not allowed in numbers');
    }
    while (isDigit(this.peek())) this.pos++;
    if (this.peek() === 0x2e) {
      this.pos++;
      if (!isDigit(this.peek())) this.unexpected('a digit after "."');
      while (isDigit(this.peek())) this.pos++;
    }
    if (this.peek() === 0x65 || this.peek() === 0x45) {
      this.pos++;
      if (this.peek() === 0x2b || this.peek() === 0x2d) this.pos++;
      if (!isDigit(this.peek())) this.unexpected('a digit in the exponent');
      while (isDigit(this.peek())) this.pos++;
    }
    return newNumber(this.s.slice(start, this.pos));
  }

  literal(word, kind) {
    for (let i = 0; i < word.length; i++) {
      if (this.pos + i >= this.s.length || this.s[this.pos + i] !== word[i]) {
        this.pos += i;
        this.unexpected(`"${word}"`);
      }
    }
    this.pos += word.length;
    return kind === 'Null' ? newNull() : { kind, raw: word };
  }
}

// parseJSON reads one JSON document and throws a JsonSyntaxError that says
// what is wrong and where. Nothing but white space (and comments, with
// opt.comments) may follow the value.
export function parseJSON(text, opt = {}) {
  const p = new JsonParser(text, opt);
  try {
    p.skip();
    const root = p.value(0, 'a value');
    p.skip();
    if (p.pos < p.s.length) p.fail(p.pos, `${p.describe()} after the end of the value`);
    return root;
  } catch (err) {
    if (!(err instanceof Failure)) throw err;
    const { line, column } = locate(text, err.pos);
    throw new JsonSyntaxError(err.message, line, column);
  }
}

// quote writes s as a JSON string.
export function quote(s) {
  let out = '"';
  for (const c of s) {
    const code = c.codePointAt(0);
    if (c === '"') out += '\\"';
    else if (c === '\\') out += '\\\\';
    else if (c === '\n') out += '\\n';
    else if (c === '\r') out += '\\r';
    else if (c === '\t') out += '\\t';
    else if (c === '\b') out += '\\b';
    else if (c === '\f') out += '\\f';
    else if (code < 0x20) out += `\\u${code.toString(16).padStart(4, '0')}`;
    else out += c;
  }
  return `${out}"`;
}

// writeJSON writes the value as JSON. An empty indent gives the compact form;
// any other gives one element per line, indented by it.
export function writeJSON(value, indent = '') {
  const out = [];
  const nl = (level) => {
    if (indent !== '') out.push(`\n${indent.repeat(level)}`);
  };
  const walk = (v, level) => {
    switch (v.kind) {
      case 'Null': case 'Boolean': case 'Number': out.push(v.raw); break;
      case 'String': out.push(quote(v.str)); break;
      case 'DateTime': out.push(quote(v.raw)); break;
      case 'Array':
        if (v.items.length === 0) {
          out.push('[]');
          break;
        }
        out.push('[');
        v.items.forEach((item, i) => {
          if (i > 0) out.push(',');
          nl(level + 1);
          walk(item, level + 1);
        });
        nl(level);
        out.push(']');
        break;
      default:
        if (v.members.length === 0) {
          out.push('{}');
          break;
        }
        out.push('{');
        v.members.forEach((m, i) => {
          if (i > 0) out.push(',');
          nl(level + 1);
          out.push(quote(m.key), indent === '' ? ':' : ': ');
          walk(m.value, level + 1);
        });
        nl(level);
        out.push('}');
    }
  };
  walk(value, 0);
  return out.join('');
}

// --- Formats of strings -----------------------------------------------------------

const isUpper = (c) => c >= 0x41 && c <= 0x5a;
const isLower = (c) => c >= 0x61 && c <= 0x7a;

function allDigits(s) {
  if (s === '') return false;
  for (let i = 0; i < s.length; i++) if (!isDigit(s.charCodeAt(i))) return false;
  return true;
}

const leap = (year) => year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);

// isDate reports whether s is a calendar date, such as 2024-02-29.
function isDate(s) {
  if (s.length !== 10 || s[4] !== '-' || s[7] !== '-' || !allDigits(s.slice(0, 4)) || !allDigits(s.slice(5, 7)) || !allDigits(s.slice(8))) return false;
  const year = Number(s.slice(0, 4));
  const month = Number(s.slice(5, 7));
  const day = Number(s.slice(8));
  if (month < 1 || month > 12 || day < 1) return false;
  let days = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][month - 1];
  if (month === 2 && leap(year)) days = 29;
  return day <= days;
}

// isTime reports whether s is a time of day with an offset, such as
// 13:45:30.5+02:00 or 08:00:00Z.
function isTime(s) {
  if (s.length < 9 || s[2] !== ':' || s[5] !== ':' || !allDigits(s.slice(0, 2)) || !allDigits(s.slice(3, 5)) || !allDigits(s.slice(6, 8))) return false;
  if (Number(s.slice(0, 2)) > 23 || Number(s.slice(3, 5)) > 59 || Number(s.slice(6, 8)) > 60) return false;
  let rest = s.slice(8);
  if (rest !== '' && rest[0] === '.') {
    let i = 1;
    while (i < rest.length && isDigit(rest.charCodeAt(i))) i++;
    if (i === 1) return false;
    rest = rest.slice(i);
  }
  if (rest === 'Z' || rest === 'z') return true;
  if (rest.length === 6 && (rest[0] === '+' || rest[0] === '-') && rest[3] === ':' && allDigits(rest.slice(1, 3)) && allDigits(rest.slice(4))) {
    return Number(rest.slice(1, 3)) <= 23 && Number(rest.slice(4)) <= 59;
  }
  return false;
}

// isDateTime reports whether s is an RFC 3339 timestamp.
const isDateTime = (s) => s.length > 11 && (s[10] === 'T' || s[10] === 't') && isDate(s.slice(0, 10)) && isTime(s.slice(11));

function isUUID(s) {
  if (s.length !== 36) return false;
  for (let i = 0; i < s.length; i++) {
    if (i === 8 || i === 13 || i === 18 || i === 23) {
      if (s[i] !== '-') return false;
    } else if (!isHex(s.charCodeAt(i))) {
      return false;
    }
  }
  return true;
}

// isEmail reports whether s is a plain e-mail address: a local part of ASCII
// letters, digits and the usual punctuation, an @, and a domain of at least
// two labels.
function isEmail(s) {
  const at = s.indexOf('@');
  if (at < 1 || s.indexOf('@', at + 1) >= 0) return false;
  const local = s.slice(0, at);
  const domain = s.slice(at + 1);
  if (local[0] === '.' || local[local.length - 1] === '.') return false;
  for (let i = 0; i < local.length; i++) {
    const c = local.charCodeAt(i);
    const ok = isLetter(c) || isDigit(c) || (c === 0x2e && local[i - 1] !== '.') || "!#$%&'*+/=?^_`{|}~-".includes(local[i]);
    if (!ok) return false;
  }
  const labels = domain.split('.');
  if (labels.length < 2) return false;
  for (const label of labels) {
    if (label === '' || label[0] === '-' || label[label.length - 1] === '-') return false;
    for (let i = 0; i < label.length; i++) {
      const c = label.charCodeAt(i);
      if (!isLetter(c) && !isDigit(c) && c !== 0x2d) return false;
    }
  }
  const tld = labels[labels.length - 1];
  if (tld.length < 2) return false;
  for (let i = 0; i < tld.length; i++) if (!isLetter(tld.charCodeAt(i))) return false;
  return true;
}

// isURI reports whether s is an absolute URI with an authority, such as
// https://example.com/path.
function isURI(s) {
  if (s.length === 0 || !isLetter(s.charCodeAt(0))) return false;
  let i = 1;
  while (i < s.length) {
    const c = s.charCodeAt(i);
    if (!(isLetter(c) || isDigit(c) || c === 0x2b || c === 0x2d || c === 0x2e)) break;
    i++;
  }
  if (i + 3 >= s.length || s.slice(i, i + 3) !== '://') return false;
  for (let j = i + 3; j < s.length; j++) {
    const c = s.charCodeAt(j);
    if (c <= 0x20 || c === 0x7f) return false;
  }
  return true;
}

// stringFormat names the JSON Schema format a string has, or returns ''.
function stringFormat(s) {
  if (isDateTime(s)) return 'date-time';
  if (isDate(s)) return 'date';
  if (isUUID(s)) return 'uuid';
  if (isEmail(s)) return 'email';
  if (isURI(s)) return 'uri';
  return '';
}

// --- Inference --------------------------------------------------------------------

export const SCHEMA_URI = 'https://json-schema.org/draft/2020-12/schema';

export class EmptyError extends Error {
  constructor() {
    super('there is no JSON to read: paste a sample');
    this.name = 'EmptyError';
  }
}

const newShape = () => ({ nulls: 0, bools: 0, ints: 0, floats: 0, strings: 0, arrays: 0, objects: 0, format: '', elem: null, fields: [], index: new Map() });

// isInteger reports whether a JSON number is written as an integer that fits
// 64 bits.
function isInteger(raw) {
  if (/[.eE]/.test(raw)) return false;
  return (raw.startsWith('-') ? raw.slice(1) : raw).length <= 18;
}

function observe(s, v) {
  switch (v.kind) {
    case 'Null': s.nulls++; break;
    case 'Boolean': s.bools++; break;
    case 'Number':
      if (isInteger(v.raw)) s.ints++;
      else s.floats++;
      break;
    case 'String': {
      s.strings++;
      const f = stringFormat(v.str);
      if (s.strings === 1) s.format = f;
      else if (s.format !== f) s.format = '';
      break;
    }
    case 'Array':
      s.arrays++;
      for (const item of v.items) {
        if (s.elem === null) s.elem = newShape();
        observe(s.elem, item);
      }
      break;
    case 'Object':
      s.objects++;
      for (const m of v.members) {
        let f = s.index.get(m.key);
        if (!f) {
          f = { key: m.key, shape: newShape(), seen: 0 };
          s.index.set(m.key, f);
          s.fields.push(f);
        }
        f.seen++;
        observe(f.shape, m.value);
      }
      break;
    default:
  }
}

// inferTypes reads a JSON sample and works out its types. It throws a
// JsonSyntaxError that says what is wrong and where, or an EmptyError.
export function inferTypes(text) {
  if (text.trim() === '') throw new EmptyError();
  const root = parseJSON(text);
  const shape = newShape();
  observe(shape, root);
  return shape;
}

// kindsOf lists the kinds of value other than null that the place holds.
// Integers and other numbers are one kind, "number", when both are there.
function kindsOf(s) {
  const out = [];
  if (s.strings > 0) out.push('string');
  if (s.floats > 0) out.push('number');
  else if (s.ints > 0) out.push('integer');
  if (s.bools > 0) out.push('boolean');
  if (s.arrays > 0) out.push('array');
  if (s.objects > 0) out.push('object');
  return out;
}

const isOptional = (field, parent) => field.seen < parent.objects;

// --- Names ------------------------------------------------------------------------

const INITIALISMS = new Set(['acl', 'api', 'ascii', 'cpu', 'css', 'dns', 'eof', 'guid', 'html', 'http', 'https', 'id', 'ip', 'json', 'lhs', 'qps', 'ram', 'rhs', 'rpc', 'sla',
  'smtp', 'sql', 'ssh', 'tcp', 'tls', 'ttl', 'udp', 'ui', 'uid', 'uri', 'url', 'utf8', 'uuid', 'vm', 'xml', 'xmpp', 'xsrf', 'xss']);

// words splits a key into words at everything that is not a letter or a digit,
// at a lower case letter followed by an upper case one, and before the last
// capital of a run of capitals that is followed by a lower case letter.
function words(key) {
  const out = [];
  let start = -1;
  const flush = (end) => {
    if (start >= 0) {
      out.push(key.slice(start, end));
      start = -1;
    }
  };
  for (let i = 0; i < key.length; i++) {
    const c = key.charCodeAt(i);
    if (!isUpper(c) && !isLower(c) && !isDigit(c)) {
      flush(i);
      continue;
    }
    if (start < 0) {
      start = i;
      continue;
    }
    const prev = key.charCodeAt(i - 1);
    if ((isUpper(c) && (isLower(prev) || isDigit(prev))) || (isUpper(c) && isUpper(prev) && i + 1 < key.length && isLower(key.charCodeAt(i + 1)))) {
      flush(i);
      start = i;
    }
  }
  flush(key.length);
  return out;
}

const asciiLower = (s) => s.replace(/[A-Z]/g, (c) => String.fromCharCode(c.charCodeAt(0) + 32));

// pascal turns a key into an exported name: user_name and userName both give
// UserName. With acronyms, known initialisms are written in capitals: userId
// gives UserID.
function pascal(key, acronyms) {
  let out = '';
  for (const w of words(key)) {
    if (acronyms && INITIALISMS.has(asciiLower(w))) {
      out += w.replace(/[a-z]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 32));
    } else if (isLower(w.charCodeAt(0))) {
      out += String.fromCharCode(w.charCodeAt(0) - 32) + w.slice(1);
    } else {
      out += w;
    }
  }
  return out;
}

// singular guesses the name of one element of a collection called hint, as a
// name made of letters and digits only.
function singular(hint) {
  const name = pascal(hint, false);
  const lower = asciiLower(name);
  if (name.length > 3 && lower.endsWith('ies')) return `${name.slice(0, -3)}y`;
  if (name.length > 4 && (lower.endsWith('ses') || lower.endsWith('xes') || lower.endsWith('zes') || lower.endsWith('ches') || lower.endsWith('shes'))) return name.slice(0, -2);
  if (name.length > 1 && lower.endsWith('s') && !lower.endsWith('ss') && !lower.endsWith('us') && !lower.endsWith('is')) return name.slice(0, -1);
  return name;
}

// rootName makes the name of the top-level type.
function rootName(name, acronyms) {
  const n = pascal(name, acronyms);
  if (n === '') return 'Root';
  if (isDigit(n.charCodeAt(0))) return `T${n}`;
  return n;
}

// Namer hands out type names that are not taken.
class Namer {
  constructor(acronyms) {
    this.taken = new Set();
    this.acronyms = acronyms;
  }

  name(hint) {
    let base = pascal(hint, this.acronyms);
    if (base === '') base = 'Item';
    else if (isDigit(base.charCodeAt(0))) base = `T${base}`;
    let name = base;
    for (let i = 2; this.taken.has(name); i++) name = base + i;
    this.taken.add(name);
    return name;
  }
}

// fieldName makes the name of a struct field: a name made of the key, and
// unique among its siblings.
function fieldName(key, taken) {
  let base = pascal(key, true);
  if (base === '') base = 'Field';
  else if (isDigit(base.charCodeAt(0))) base = `F${base}`;
  let name = base;
  for (let i = 2; taken.has(name); i++) name = base + i;
  taken.add(name);
  return name;
}

// --- Go ---------------------------------------------------------------------------

const tabs = (n) => '\t'.repeat(n);
const spaces = (n) => '  '.repeat(n);

// tagKey writes a key for a struct tag: as a JSON string, without the
// quotes, and with no backtick in it, which a tag in backticks cannot hold.
function tagKey(key) {
  return quote(key).slice(1, -1).replaceAll('`', '\\u0060');
}

class GoGen {
  constructor(o) {
    this.o = o;
    this.names = new Namer(true);
    this.decls = [];
    this.usesTime = false;
  }

  reserve() {
    this.decls.push('');
    return this.decls.length - 1;
  }

  // structBody writes the fields of an object, one to a line, each indented
  // one tab deeper than depth.
  structBody(s, depth) {
    const taken = new Set();
    const lines = [];
    for (const f of s.fields) {
      const name = fieldName(f.key, taken);
      const typ = this.expr(f.shape, f.key, depth + 1, isOptional(f, s));
      const opts = this.o.omitEmpty && (isOptional(f, s) || f.shape.nulls > 0) ? ',omitempty' : '';
      lines.push({ name, typ, tag: `\`json:"${tagKey(f.key)}${opts}"\`` });
    }
    let out = '';
    for (let start = 0; start < lines.length;) {
      // A run of fields that take one line each, and the field that takes
      // several and ends it, is lined up in columns.
      let end = start;
      let nameWidth = 0;
      let typeWidth = 0;
      while (end < lines.length) {
        nameWidth = Math.max(nameWidth, lines[end].name.length);
        if (lines[end].typ.includes('\n')) {
          end++;
          break;
        }
        typeWidth = Math.max(typeWidth, lines[end].typ.length);
        end++;
      }
      for (const l of lines.slice(start, end)) {
        let row = `${tabs(depth + 1)}${l.name}${' '.repeat(nameWidth - l.name.length + 1)}${l.typ} `;
        if (!l.typ.includes('\n')) row += ' '.repeat(typeWidth - l.typ.length);
        out += `${row}${l.tag}\n`;
      }
      start = end;
    }
    return out;
  }

  // expr writes the Go type of a place in the document. depth is how deeply
  // the line that holds it is indented. An optional object is a pointer when
  // ,omitempty is on, because omitempty leaves out a nil pointer and never a
  // struct.
  expr(s, hint, depth, optional = false) {
    const kinds = kindsOf(s);
    if (kinds.length !== 1) return 'any';
    let typ;
    let pointer = s.nulls > 0;
    switch (kinds[0]) {
      case 'string':
        typ = 'string';
        if (s.format === 'date-time') {
          typ = 'time.Time';
          this.usesTime = true;
        }
        break;
      case 'integer': typ = 'int'; break;
      case 'number': typ = 'float64'; break;
      case 'boolean': typ = 'bool'; break;
      case 'array':
        pointer = false;
        typ = '[]any';
        if (s.elem !== null) typ = `[]${this.expr(s.elem, singular(hint), depth, false)}`;
        break;
      default:
        if (s.fields.length === 0) {
          typ = 'map[string]any';
          pointer = false;
        } else if (this.o.inline) {
          typ = `struct {\n${this.structBody(s, depth)}${tabs(depth)}}`;
          pointer = pointer || (optional && Boolean(this.o.omitEmpty));
        } else {
          typ = this.declare(hint, s);
          pointer = pointer || (optional && Boolean(this.o.omitEmpty));
        }
    }
    return pointer ? `*${typ}` : typ;
  }

  declare(hint, s) {
    const name = this.names.name(hint);
    this.declareAs(name, s);
    return name;
  }

  declareAs(name, s) {
    const slot = this.reserve();
    this.decls[slot] = `type ${name} struct {\n${this.structBody(s, 0)}}`;
  }
}

// generateGo writes the inferred types as Go source: a package clause, the
// imports that are needed and one declaration for the root type, followed by
// the nested ones.
export function generateGo(s, o = {}) {
  const g = new GoGen(o);
  const root = g.names.name(rootName(o.rootName ?? '', true));
  const kinds = kindsOf(s);
  if (kinds.length === 1 && kinds[0] === 'object' && s.fields.length > 0) {
    g.declareAs(root, s);
  } else {
    const slot = g.reserve();
    g.decls[slot] = `type ${root} ${g.expr(s, `${root}Items`, 0)}`;
  }
  return `package main\n\n${g.usesTime ? 'import "time"\n\n' : ''}${g.decls.join('\n\n')}\n`;
}

// --- TypeScript -------------------------------------------------------------------

const isIdentifier = (key) => /^[A-Za-z_$][A-Za-z0-9_$]*$/.test(key);

// isUnion reports whether the type of the place is a union of several types.
const isUnion = (s) => kindsOf(s).length + (s.nulls > 0 ? 1 : 0) > 1;

class TsGen {
  constructor(o) {
    this.o = o;
    this.names = new Namer(false);
    this.decls = [];
  }

  // body writes the properties of an object, one to a line, each indented one
  // level deeper than depth.
  body(s, depth) {
    let out = '';
    for (const f of s.fields) {
      const key = isIdentifier(f.key) ? f.key : quote(f.key);
      out += `${spaces(depth + 1)}${key}${isOptional(f, s) ? '?' : ''}: ${this.expr(f.shape, f.key, depth + 1)};\n`;
    }
    return out;
  }

  // expr writes the TypeScript type of a place in the document.
  expr(s, hint, depth) {
    const parts = [];
    for (const kind of kindsOf(s)) {
      switch (kind) {
        case 'string': parts.push('string'); break;
        case 'integer': case 'number': parts.push('number'); break;
        case 'boolean': parts.push('boolean'); break;
        case 'array': {
          let elem = 'unknown';
          if (s.elem !== null) elem = this.expr(s.elem, singular(hint), depth);
          if (s.elem !== null && isUnion(s.elem)) elem = `(${elem})`;
          parts.push(`${elem}[]`);
          break;
        }
        default:
          if (s.fields.length === 0) parts.push('Record<string, unknown>');
          else if (this.o.inline) parts.push(`{\n${this.body(s, depth)}${spaces(depth)}}`);
          else parts.push(this.declare(hint, s));
      }
    }
    if (s.nulls > 0) parts.push('null');
    return parts.length === 0 ? 'unknown' : parts.join(' | ');
  }

  declare(hint, s) {
    const name = this.names.name(hint);
    this.declareAs(name, s);
    return name;
  }

  declareAs(name, s) {
    this.decls.push('');
    const slot = this.decls.length - 1;
    const body = this.body(s, 0);
    this.decls[slot] = this.o.alias ? `export type ${name} = {\n${body}};` : `export interface ${name} {\n${body}}`;
  }
}

// generateTypeScript writes the inferred types as TypeScript declarations:
// interfaces or type aliases, with ? on what is not always there and | null
// on what can be null.
export function generateTypeScript(s, o = {}) {
  const g = new TsGen(o);
  const root = g.names.name(rootName(o.rootName ?? '', false));
  const kinds = kindsOf(s);
  if (kinds.length === 1 && kinds[0] === 'object' && s.fields.length > 0) {
    g.declareAs(root, s);
  } else {
    g.decls.push('');
    const slot = g.decls.length - 1;
    // The elements of a root that is an array are named after it.
    g.decls[slot] = `export type ${root} = ${g.expr(s, `${root}Items`, 0)};`;
  }
  return `${g.decls.join('\n\n')}\n`;
}

// --- JSON Schema ------------------------------------------------------------------

function typed(kind) {
  const v = newObject();
  setMember(v, 'type', newString(kind));
  return v;
}

function schemaKind(s, kind) {
  const v = typed(kind);
  switch (kind) {
    case 'string':
      if (s.format !== '') setMember(v, 'format', newString(s.format));
      break;
    case 'array':
      setMember(v, 'items', s.elem !== null ? schemaOf(s.elem) : newObject());
      break;
    case 'object': {
      if (s.fields.length === 0) break;
      const props = newObject();
      const required = newArray();
      for (const f of s.fields) {
        setMember(props, f.key, schemaOf(f.shape));
        if (!isOptional(f, s)) required.items.push(newString(f.key));
      }
      setMember(v, 'properties', props);
      if (required.items.length > 0) setMember(v, 'required', required);
      break;
    }
    default:
  }
  return v;
}

// schemaOf describes a place in the document.
function schemaOf(s) {
  const kinds = kindsOf(s);
  if (kinds.length === 0) return s.nulls > 0 ? typed('null') : newObject();
  if (kinds.length === 1) {
    const v = schemaKind(s, kinds[0]);
    if (s.nulls > 0) setMember(v, 'type', newArray([newString(kinds[0]), newString('null')]));
    return v;
  }
  const choices = newArray(kinds.map((kind) => schemaKind(s, kind)));
  if (s.nulls > 0) choices.items.push(typed('null'));
  const v = newObject();
  setMember(v, 'anyOf', choices);
  return v;
}

// writeSchema writes a schema indented by two spaces, with a list of strings
// on one line.
function writeSchema(v, level) {
  const indent = (n) => `\n${'  '.repeat(n)}`;
  if (v.kind === 'Object' && v.members.length > 0) {
    return `{${v.members.map((m, i) => `${i > 0 ? ',' : ''}${indent(level + 1)}${quote(m.key)}: ${writeSchema(m.value, level + 1)}`).join('')}${indent(level)}}`;
  }
  if (v.kind === 'Array' && v.items.length > 0 && v.items[0].kind !== 'String') {
    return `[${v.items.map((item, i) => `${i > 0 ? ',' : ''}${indent(level + 1)}${writeSchema(item, level + 1)}`).join('')}${indent(level)}]`;
  }
  if (v.kind === 'Array') return `[${v.items.map((item) => writeJSON(item)).join(', ')}]`;
  return writeJSON(v);
}

// generateSchema writes the inferred types as a JSON Schema document, draft
// 2020-12, indented by two spaces.
export function generateSchema(s, o = {}) {
  const body = schemaOf(s);
  const root = newObject();
  setMember(root, '$schema', newString(SCHEMA_URI));
  setMember(root, 'title', newString(rootName(o.rootName ?? '', false)));
  for (const m of body.members) setMember(root, m.key, m.value);
  return `${writeSchema(root, 0)}\n`;
}

// --- The page ---------------------------------------------------------------------

const SAMPLES = {
  api: {
    root: 'Response',
    text: '{\n  "page": 1,\n  "total": 2,\n  "next": null,\n  "users": [\n    {\n      "id": 101,\n      "uuid": "018f3f1e-7b1c-7c3a-9d52-2f6b5c1e4a90",\n      "name": "Ada Lovelace",\n      "email": "ada@example.com",\n      "website": "https://ada.example.com",\n      "created_at": "2024-03-01T09:30:00Z",\n      "birthday": "1815-12-10",\n      "score": 9.5,\n      "tags": ["math", "code"],\n      "address": { "city": "London", "zip": null }\n    },\n    {\n      "id": 102,\n      "uuid": "018f3f1e-7b1c-7c3a-9d52-2f6b5c1e4a91",\n      "name": "Alan Turing",\n      "email": "alan@example.org",\n      "website": "https://turing.example.org",\n      "created_at": "2024-03-02T11:00:00+01:00",\n      "birthday": "1912-06-23",\n      "score": 8,\n      "tags": [],\n      "address": { "city": "Manchester", "zip": "M1 1AA" },\n      "admin": true\n    }\n  ]\n}\n',
  },
  events: {
    root: 'Events',
    text: '[\n  { "type": "click", "x": 10, "y": 20, "at": "2024-05-01T10:00:00Z" },\n  { "type": "key", "key": "Enter", "at": "2024-05-01T10:00:02Z" },\n  { "type": "scroll", "delta": -120.5, "target": null, "at": "2024-05-01T10:00:03Z" }\n]\n',
  },
  order: {
    root: 'Order',
    text: '{\n  "id": "ord_1042",\n  "customer": { "id": 7, "name": "Grace", "vip": true },\n  "items": [\n    { "sku": "A-100", "qty": 2, "price": 9.99, "options": { "color": "red" } },\n    { "sku": "B-200", "qty": 1, "price": 24 }\n  ],\n  "shipping": { "method": "express", "address": { "street": "1 Main St", "city": "Austin" } },\n  "notes": ["gift", 3]\n}\n',
  },
  config: {
    root: 'Config',
    text: '{\n  "name": "web",\n  "port": 8080,\n  "debug": false,\n  "database": { "host": "localhost", "port": 5432, "ssl": true },\n  "allowed_origins": ["https://example.com", "https://app.example.com"],\n  "limits": { "rate": 0.5, "burst": 20 }\n}\n',
  },
};

const plural = (n, one, many) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;

export function init(lu) {
  const { $ } = lu;

  const input = $('#jt-input');
  const inputSize = $('#jt-input-size');
  const root = $('#jt-root');
  const nested = $('#jt-nested');
  const omitEmpty = $('#jt-omitempty');
  const alias = $('#jt-alias');
  const status = $('#jt-status');
  const outputs = [
    { box: $('#jt-out-go'), size: $('#jt-out-go-size'), generate: generateGo },
    { box: $('#jt-out-ts'), size: $('#jt-out-ts-size'), generate: generateTypeScript },
    { box: $('#jt-out-schema'), size: $('#jt-out-schema-size'), generate: generateSchema },
  ];

  const size = (text) => `${plural(text === '' ? 0 : text.split('\n').length, 'line', 'lines')}`;

  const update = () => {
    const text = input.value;
    inputSize.textContent = `${size(text)} · ${lu.formatBytes(new TextEncoder().encode(text).length)}`;
    let shape = null;
    try {
      shape = inferTypes(text);
      lu.setStatus(status);
    } catch (err) {
      if (!(err instanceof EmptyError)) lu.setStatus(status, lu.errorText(err), 'error');
      else lu.setStatus(status);
    }
    const options = { rootName: root.value, inline: nested.value === 'inline', omitEmpty: omitEmpty.checked, alias: alias.checked };
    for (const { box, size: label, generate } of outputs) {
      box.value = shape ? generate(shape, options) : '';
      label.textContent = shape ? size(box.value) : '';
    }
  };

  const load = (key) => {
    input.value = SAMPLES[key].text;
    root.value = SAMPLES[key].root;
    update();
  };

  input.addEventListener('input', update);
  for (const control of [root, nested, omitEmpty, alias]) control.addEventListener('input', update);
  for (const button of lu.$$('[data-sample]')) button.addEventListener('click', () => load(button.dataset.sample));
  $('#jt-clear').addEventListener('click', () => {
    input.value = '';
    update();
    input.focus();
  });
  lu.bindTabs($('.tab-group'));
  update();
}

export const mcp = {
  infer: ({ text, target = 'all', root_name = 'Root', inline = false, omit_empty = false, alias = false } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    const shape = inferTypes(text);
    const opts = { rootName: root_name || 'Root', inline: Boolean(inline), omitEmpty: Boolean(omit_empty), alias: Boolean(alias) };
    const t = String(target || 'all').toLowerCase();
    if (t === 'go') return { go: generateGo(shape, opts) };
    if (t === 'typescript') return { typescript: generateTypeScript(shape, opts) };
    if (t === 'json_schema') return { json_schema: generateSchema(shape, opts) };
    if (t === 'all') return { go: generateGo(shape, opts), typescript: generateTypeScript(shape, opts), json_schema: generateSchema(shape, opts) };
    throw new Error(`unknown target "${target}"`);
  },
};
