// Config Format Converter.
//
// This is the browser twin of the Go package pkg/tools/configfmt: the same
// readers for JSON, JSONC, JSON Lines, YAML, TOML and TOON, the same writers,
// the same detection of the format and the same error messages with the same
// positions. The tests feed both the same generated documents and hold every
// output to the other.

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
// --- Config formats ---------------------------------------------------------------
//
// The twin of pkg/tools/configfmt: JSON, JSONC, JSON Lines, YAML, TOML and TOON
// read into the tree above and written from it. The two are held to each other
// by a test that compares every byte of the output and every error message.

export const FORMATS = [
  { id: 'json', label: 'JSON', extension: 'json', mime: 'application/json' },
  { id: 'jsonc', label: 'JSONC (JSON with comments)', extension: 'jsonc', mime: 'application/json' },
  { id: 'jsonl', label: 'JSON Lines', extension: 'jsonl', mime: 'application/x-ndjson' },
  { id: 'yaml', label: 'YAML', extension: 'yaml', mime: 'application/yaml' },
  { id: 'toml', label: 'TOML', extension: 'toml', mime: 'application/toml' },
  { id: 'toon', label: 'TOON', extension: 'toon', mime: 'text/plain' },
];

const fail = (pos, message) => {
  throw new Failure(pos, message);
};

// Unwritable is a value the output format cannot hold.
class Unwritable {
  constructor(message) {
    this.message = message;
  }
}

const cannot = (message) => {
  throw new Unwritable(message);
};

const isSp = (c) => c === ' ' || c === '\t';
const isDig = (c) => c !== undefined && c >= '0' && c <= '9';
const isHexCh = (c) => c !== undefined && ((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F'));
const has = (set, c) => c !== undefined && set.includes(c);
const isBare = (c) => c !== undefined && ((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c === '_' || c === '-');
const isBlank = (s) => /^[ \t\n]*$/.test(s);
const charAt = (s, i) => String.fromCodePoint(s.codePointAt(i));
const trimRight = (s, chars) => {
  let end = s.length;
  while (end > 0 && chars.includes(s[end - 1])) end--;
  return s.slice(0, end);
};
const trimBoth = (s, chars) => {
  let start = 0;
  while (start < s.length && chars.includes(s[start])) start++;
  return trimRight(s.slice(start), chars);
};
const repeat = (s, n) => (n > 0 ? s.repeat(n) : '');
const asciiLower = (s) => s.replace(/[A-Z]/g, (c) => String.fromCharCode(c.charCodeAt(0) + 32));

// showAt names the character at a position for a message.
const showAt = (s, pos) => (pos >= s.length ? 'end of input' : show(s.codePointAt(pos)));

const normalize = (text) => text.replace(/^\uFEFF/, '').replace(/\r\n/g, '\n').replace(/\r/g, '\n');

const emptyError = () => new Error('Nothing to convert: the input is empty');

const describe = (v) => {
  switch (v.kind) {
    case 'Array': return 'an array';
    case 'String': return 'a string';
    case 'Number': return 'a number';
    case 'Boolean': return 'a boolean';
    case 'DateTime': return 'a date';
    case 'Object': return 'an object';
    default: return 'null';
  }
};

// capture runs a parser and turns what it stops with into an error that says
// where.
function capture(text, parse) {
  try {
    return parse();
  } catch (err) {
    if (!(err instanceof Failure)) throw err;
    const { line, column } = locate(text, err.pos);
    throw new JsonSyntaxError(err.message, line, column);
  }
}

// --- YAML ---------------------------------------------------------------------------

const isSeqEntry = (c) => c[0] === '-' && (c.length === 1 || isSp(c[1]));
const isDocStart = (c) => c.startsWith('---') && (c.length === 3 || isSp(c[3]));
const isMarker = (l, c) => l.indent === 0 && (isDocStart(c) || c === '...');

const SIMPLE_ESCAPES = '0abtnvfre "/\\N_LP';
const SIMPLE_VALUES = ['\x00', '\x07', '\b', '\t', '\n', '\v', '\f', '\r', '\x1b', ' ', '"', '/', '\\', '\u0085', '\u00a0', '\u2028', '\u2029'];

class YamlParser {
  constructor(text) {
    this.text = text;
    this.lines = [];
    this.li = 0;
    let start = 0;
    for (const line of text.split('\n')) {
      let indent = 0;
      while (indent < line.length && line[indent] === ' ') indent++;
      this.lines.push({ start, text: line, indent });
      start += line.length + 1;
    }
  }

  content(li) {
    const l = this.lines[li];
    return l.text.slice(l.indent);
  }

  pos(li, col) {
    return this.lines[li].start + col;
  }

  skipBlank() {
    while (this.li < this.lines.length) {
      const c = this.content(this.li);
      if (!isBlank(c) && c[0] !== '#') return;
      this.li++;
    }
  }

  // current passes blank lines and returns the line the next node starts on,
  // or null at the end of the document.
  current() {
    this.skipBlank();
    if (this.li >= this.lines.length) return null;
    const l = this.lines[this.li];
    if (l.text[l.indent] === '\t') fail(this.pos(this.li, l.indent), 'Tabs cannot be used to indent YAML: use spaces');
    return l;
  }

  enter(pos, depth) {
    if (depth > MAX_DEPTH) fail(pos, 'The document is nested too deeply');
  }

  indicator(pos) {
    switch (this.text[pos]) {
      case '&': fail(pos, 'Anchors (&) are not supported: write the value out in full'); break;
      case '*': fail(pos, 'Aliases (*) are not supported: write the value out in full'); break;
      case '!': fail(pos, 'Tags (!) are not supported: remove the tag'); break;
      case '@': case '`':
        fail(pos, `${showAt(this.text, pos)} is reserved by YAML and cannot start a value: put the text in quotes`);
        break;
      case '%':
        if (pos === 0 || this.text[pos - 1] === '\n') fail(pos, 'Directives (%) are not supported');
        break;
      default:
    }
  }

  parse() {
    let l = this.current();
    if (l) {
      const c = this.content(this.li);
      if (l.indent === 0 && c[0] === '%') fail(this.pos(this.li, 0), 'Directives (%) are not supported');
      if (isDocStart(c) && l.indent === 0) {
        let j = 3;
        while (j < c.length && isSp(c[j])) j++;
        if (j === c.length || c[j] === '#') this.li++;
        else this.lines[this.li].indent = j;
      }
    }
    const root = this.block(-1, 0);
    l = this.current();
    if (l) {
      const c = this.content(this.li);
      if (l.indent === 0 && isDocStart(c)) {
        fail(this.pos(this.li, 0), 'Only one document is supported: remove everything after the first "---"');
      } else if (!(l.indent === 0 && c === '...')) {
        fail(this.pos(this.li, l.indent), 'Unexpected content: its indentation does not match the lines above');
      }
    }
    return root;
  }

  // block reads the node that starts on the current line, where parent is the
  // indentation of the node that holds it.
  block(parent, depth) {
    const l = this.current();
    if (!l) return newNull();
    this.enter(this.pos(this.li, l.indent), depth);
    const c = this.content(this.li);
    if (isSeqEntry(c)) return this.sequence(l.indent, depth);
    if (this.mappingKey(this.li, l.indent).ok) return this.mapping(l.indent, depth);
    return this.inline(this.li, l.indent, parent, depth);
  }

  sequence(ind, depth) {
    const list = newArray();
    for (;;) {
      const l = this.current();
      if (!l || l.indent < ind) break;
      if (l.indent > ind) fail(this.pos(this.li, l.indent), 'Unexpected indentation');
      const c = this.content(this.li);
      if (!isSeqEntry(c)) break;
      let j = l.indent + 1;
      while (j < l.text.length && isSp(l.text[j])) j++;
      let item;
      if (j === l.text.length || l.text[j] === '#') {
        this.li++;
        const next = this.current();
        item = next && next.indent > ind ? this.block(ind, depth + 1) : newNull();
      } else {
        this.lines[this.li].indent = j;
        item = this.block(ind, depth + 1);
      }
      list.items.push(item);
    }
    return list;
  }

  mapping(ind, depth) {
    const obj = newObject();
    for (;;) {
      const l = this.current();
      if (!l || l.indent < ind) break;
      if (l.indent > ind) fail(this.pos(this.li, l.indent), 'Unexpected indentation');
      const here = this.content(this.li);
      if (isSeqEntry(here) || isMarker(l, here)) break;
      const keyPos = this.pos(this.li, l.indent);
      const { key, after, ok } = this.mappingKey(this.li, l.indent);
      if (!ok) fail(keyPos, `Expected "key: value" here, but found ${showAt(this.text, keyPos)}`);
      if (getMember(obj, key)) fail(keyPos, `The key ${quote(key)} is used twice`);
      let j = after;
      while (j < l.text.length && isSp(l.text[j])) j++;
      let val;
      if (j === l.text.length || l.text[j] === '#') {
        this.li++;
        const next = this.current();
        if (next && next.indent > ind) val = this.block(ind, depth + 1);
        else if (next && next.indent === ind && isSeqEntry(this.content(this.li))) val = this.sequence(ind, depth + 1);
        else val = newNull();
      } else {
        val = this.inline(this.li, j, ind, depth + 1);
      }
      setMember(obj, key, val);
    }
    return obj;
  }

  // mappingKey reads the key a line starts with at the column.
  mappingKey(li, col) {
    const l = this.lines[li];
    const s = l.text;
    const abs = this.pos(li, col);
    const no = { key: '', after: 0, ok: false };
    const c = s[col];
    if (c === '"' || c === '\'') {
      const [key, end] = c === '"' ? this.doubleQuoted(abs) : this.singleQuoted(abs);
      let j = end - l.start;
      while (j < s.length && isSp(s[j])) j++;
      if (j < s.length && s[j] === ':' && (j + 1 === s.length || isSp(s[j + 1]) || c === '"')) return { key, after: j + 1, ok: true };
      return no;
    }
    if (c === '[' || c === '{' || c === '#') return no;
    if (c === '?') {
      if (s.length === col + 1 || isSp(s[col + 1])) fail(abs, 'Complex keys ("? ") are not supported: write the key as a plain or quoted string');
    } else if (has('&*!@`%', c)) {
      this.indicator(abs);
    }
    for (let j = col; j < s.length; j++) {
      if (s[j] === '#' && j > col && isSp(s[j - 1])) return no;
      if (s[j] === ':' && (j + 1 === s.length || isSp(s[j + 1]))) {
        const key = trimRight(s.slice(col, j), ' \t');
        if (key === '') fail(abs, 'A key cannot be empty: put an empty key in quotes');
        return { key, after: j + 1, ok: true };
      }
    }
    return no;
  }

  // inline reads a value that starts at the column of a line, and moves to the
  // line after it.
  inline(li, col, parent, depth) {
    const l = this.lines[li];
    const abs = this.pos(li, col);
    const s = l.text;
    this.enter(abs, depth);
    const c = s[col];
    if (c === '|' || c === '>') return this.blockScalar(li, col, parent);
    if (c === '[' || c === '{') {
      const f = new YamlFlow(this, abs);
      const v = f.value(depth);
      this.finish(f.pos);
      return v;
    }
    if (c === '"' || c === '\'') {
      const [str, end] = c === '"' ? this.doubleQuoted(abs) : this.singleQuoted(abs);
      this.finish(end);
      return newString(str);
    }
    if (has('&*!@`%', c)) this.indicator(abs);
    let end = s.length;
    for (let j = col; j < s.length; j++) {
      if (s[j] === '#' && j > col && isSp(s[j - 1])) {
        end = j;
        break;
      }
    }
    const word = trimRight(s.slice(col, end), ' \t');
    if (isSeqEntry(word)) fail(abs, 'Block sequence entries are not allowed here: put the list on its own lines');
    for (let j = 0; j < word.length; j++) {
      if (word[j] === ':' && (j + 1 === word.length || isSp(word[j + 1]))) {
        fail(abs + j, 'Mapping values are not allowed here: put a key on its own line or quote the text');
      }
    }
    this.li = li + 1;
    return resolvePlain(word);
  }

  // finish checks that nothing but a comment follows a value that ended at the
  // position, and moves to the line after it.
  finish(pos) {
    let m = this.li;
    while (m + 1 < this.lines.length && this.lines[m + 1].start <= pos) m++;
    const s = this.lines[m].text;
    let j = pos - this.lines[m].start;
    let spaced = false;
    while (j < s.length && isSp(s[j])) {
      j++;
      spaced = true;
    }
    if (j < s.length && (s[j] !== '#' || !spaced)) {
      fail(this.pos(m, j), `Unexpected ${showAt(this.text, this.pos(m, j))} after the end of the value`);
    }
    this.li = m + 1;
  }

  doubleQuoted(pos) {
    const s = this.text;
    let out = '';
    let i = pos + 1;
    for (;;) {
      if (i >= s.length || s[i] === '\n') fail(pos, 'The quoted text is not closed on this line (quoted text cannot span lines)');
      const c = s[i];
      if (c === '"') return [out, i + 1];
      if (c === '\\') {
        if (i + 1 >= s.length || s[i + 1] === '\n') fail(i, 'Unknown escape at the end of the line');
        const e = s[i + 1];
        const simple = SIMPLE_ESCAPES.indexOf(e);
        if (simple >= 0) {
          out += SIMPLE_VALUES[simple];
          i += 2;
          continue;
        }
        const width = e === 'x' ? 2 : e === 'u' ? 4 : e === 'U' ? 8 : 0;
        if (width === 0) fail(i, `Unknown escape ${quote(`\\${charAt(s, i + 1)}`)}`);
        let code = 0;
        for (let k = 0; k < width; k++) {
          if (i + 2 + k >= s.length || !isHexCh(s[i + 2 + k])) fail(i, `An escape \\${e} needs ${width} hexadecimal digits`);
          code = code * 16 + parseInt(s[i + 2 + k], 16);
        }
        if (code > 0x10ffff || (code >= 0xd800 && code <= 0xdfff)) fail(i, `The escape ${s.slice(i, i + 2 + width)} is not a valid character`);
        out += String.fromCodePoint(code);
        i += 2 + width;
      } else {
        const size = charAt(s, i).length;
        out += s.slice(i, i + size);
        i += size;
      }
    }
  }

  singleQuoted(pos) {
    const s = this.text;
    let out = '';
    let i = pos + 1;
    for (;;) {
      if (i >= s.length || s[i] === '\n') fail(pos, 'The quoted text is not closed on this line (quoted text cannot span lines)');
      if (s[i] === '\'') {
        if (i + 1 < s.length && s[i + 1] === '\'') {
          out += '\'';
          i += 2;
          continue;
        }
        return [out, i + 1];
      }
      const size = charAt(s, i).length;
      out += s.slice(i, i + size);
      i += size;
    }
  }

  // blockScalar reads a literal (|) or folded (>) scalar whose header is at the
  // column of the line, and moves past its lines.
  blockScalar(li, col, parent) {
    const s = this.lines[li].text;
    const folded = s[col] === '>';
    let chomp = 'c';
    let i = col + 1;
    while (i < s.length && !isSp(s[i])) {
      const c = s[i];
      if (c === '-' || c === '+') {
        if (chomp !== 'c') fail(this.pos(li, i), 'A block scalar can have only one of "-" and "+"');
        chomp = c;
      } else if (c >= '1' && c <= '9') {
        fail(this.pos(li, i), 'Indentation indicators on block scalars are not supported: remove the digit');
      } else {
        fail(this.pos(li, i), `Unexpected ${showAt(this.text, this.pos(li, i))} in the header of a block scalar`);
      }
      i++;
    }
    while (i < s.length && isSp(s[i])) i++;
    if (i < s.length && s[i] !== '#') fail(this.pos(li, i), `Unexpected ${showAt(this.text, this.pos(li, i))} after the header of a block scalar`);

    let first = -1;
    for (let m = li + 1; m < this.lines.length; m++) {
      if (!/^ *$/.test(this.lines[m].text)) {
        first = this.lines[m].indent;
        break;
      }
    }
    const rows = [];
    let m = li + 1;
    if (first > parent) {
      for (; m < this.lines.length; m++) {
        const line = this.lines[m].text;
        const blank = /^ *$/.test(line);
        if (!blank && this.lines[m].indent < first) break;
        if (blank && line.length <= first) rows.push('');
        else rows.push(line.slice(first));
      }
    } else {
      for (; m < this.lines.length && /^ *$/.test(this.lines[m].text); m++) rows.push('');
    }
    this.li = m;
    let trailing = 0;
    while (rows.length > 0 && rows[rows.length - 1] === '') {
      rows.pop();
      trailing++;
    }
    if (rows.length === 0) return newString(chomp === '+' ? repeat('\n', trailing) : '');
    let body = '';
    if (folded) {
      let prevText = false;
      let prevMore = false;
      let blanks = 0;
      for (const row of rows) {
        if (row === '') {
          blanks++;
          continue;
        }
        const more = isSp(row[0]);
        if (!prevText) body += repeat('\n', blanks);
        else if (!more && !prevMore && blanks === 0) body += ' ';
        else if (!more && !prevMore) body += repeat('\n', blanks);
        else body += repeat('\n', blanks + 1);
        body += row;
        prevText = true;
        prevMore = more;
        blanks = 0;
      }
    } else {
      body = rows.join('\n');
    }
    if (chomp === 'c') body += '\n';
    else if (chomp === '+') body += `\n${repeat('\n', trailing)}`;
    return newString(body);
  }
}

// YamlFlow reads flow collections ([a, b] and {a: b}), which may span lines.
class YamlFlow {
  constructor(parser, pos) {
    this.p = parser;
    this.pos = pos;
  }

  ws() {
    const s = this.p.text;
    while (this.pos < s.length) {
      const c = s[this.pos];
      if (c === ' ' || c === '\t' || c === '\n') {
        this.pos++;
      } else if (c === '#' && (this.pos === 0 || has(' \t\n', s[this.pos - 1]))) {
        while (this.pos < s.length && s[this.pos] !== '\n') this.pos++;
      } else {
        return;
      }
    }
  }

  unexpected(expect) {
    fail(this.pos, `Unexpected ${showAt(this.p.text, this.pos)}, expected ${expect}`);
  }

  value(depth) {
    const s = this.p.text;
    this.ws();
    this.p.enter(this.pos, depth);
    if (this.pos >= s.length) this.unexpected('a value');
    const c = s[this.pos];
    if (c === '[') {
      this.pos++;
      const list = newArray();
      for (;;) {
        this.ws();
        if (this.pos < s.length && s[this.pos] === ']') {
          this.pos++;
          return list;
        }
        list.items.push(this.value(depth + 1));
        this.ws();
        if (this.pos < s.length && s[this.pos] === ',') this.pos++;
        else if (!(this.pos < s.length && s[this.pos] === ']')) this.unexpected('"," or "]"');
      }
    }
    if (c === '{') {
      this.pos++;
      const obj = newObject();
      for (;;) {
        this.ws();
        if (this.pos < s.length && s[this.pos] === '}') {
          this.pos++;
          return obj;
        }
        const keyPos = this.pos;
        let key;
        let quoted = false;
        if (this.pos >= s.length) {
          this.unexpected('a key');
        } else if (s[this.pos] === '"') {
          [key, this.pos] = this.p.doubleQuoted(this.pos);
          quoted = true;
        } else if (s[this.pos] === '\'') {
          [key, this.pos] = this.p.singleQuoted(this.pos);
          quoted = true;
        } else {
          this.p.indicator(this.pos);
          key = this.plain();
        }
        if (getMember(obj, key)) fail(keyPos, `The key ${quote(key)} is used twice`);
        this.ws();
        let val = newNull();
        if (this.pos < s.length && s[this.pos] === ':' && (quoted || this.colonEnds(this.pos))) {
          this.pos++;
          this.ws();
          if (this.pos < s.length && s[this.pos] !== ',' && s[this.pos] !== '}') val = this.value(depth + 1);
        }
        setMember(obj, key, val);
        this.ws();
        if (this.pos < s.length && s[this.pos] === ',') this.pos++;
        else if (!(this.pos < s.length && s[this.pos] === '}')) this.unexpected('"," or "}"');
      }
    }
    if (c === '"') {
      const [str, end] = this.p.doubleQuoted(this.pos);
      this.pos = end;
      return newString(str);
    }
    if (c === '\'') {
      const [str, end] = this.p.singleQuoted(this.pos);
      this.pos = end;
      return newString(str);
    }
    this.p.indicator(this.pos);
    return resolvePlain(this.plain());
  }

  colonEnds(i) {
    const s = this.p.text;
    return i + 1 >= s.length || has(' \t\n,[]{}', s[i + 1]);
  }

  plain() {
    const s = this.p.text;
    let i = this.pos;
    while (i < s.length) {
      const c = s[i];
      if (has(',[]{}\n', c) || (c === ':' && this.colonEnds(i)) || (c === '#' && i > this.pos && isSp(s[i - 1]))) break;
      i++;
    }
    const word = trimRight(s.slice(this.pos, i), ' \t');
    if (word === '') this.unexpected('a value');
    this.pos = i;
    return word;
  }
}

// resolvePlain gives a plain scalar the type the YAML 1.2 core schema gives it:
// null, booleans and decimal numbers; everything else is a string.
function resolvePlain(word) {
  switch (word) {
    case '': case '~': case 'null': case 'Null': case 'NULL': return newNull();
    case 'true': case 'True': case 'TRUE': return newBool(true);
    case 'false': case 'False': case 'FALSE': return newBool(false);
    default:
  }
  const raw = yamlNumber(word);
  return raw === null ? newString(word) : newNumber(raw);
}

// yamlNumber reads a decimal integer or float and returns it as a JSON number,
// or null. Numbers with leading zeros and the other notations of YAML stay
// strings.
function yamlNumber(s) {
  let i = 0;
  let sign = '';
  if (s[0] === '-') {
    sign = '-';
    i++;
  } else if (s[0] === '+') {
    i++;
  }
  const intStart = i;
  while (i < s.length && isDig(s[i])) i++;
  let intPart = s.slice(intStart, i);
  let frac = '';
  let hasDot = false;
  if (i < s.length && s[i] === '.') {
    hasDot = true;
    i++;
    const fracStart = i;
    while (i < s.length && isDig(s[i])) i++;
    frac = s.slice(fracStart, i);
  }
  if (intPart === '' && frac === '') return null;
  let exp = '';
  if (i < s.length && (s[i] === 'e' || s[i] === 'E')) {
    let j = i + 1;
    let expSign = '';
    if (j < s.length && (s[j] === '+' || s[j] === '-')) {
      if (s[j] === '-') expSign = '-';
      j++;
    }
    const digitsStart = j;
    while (j < s.length && isDig(s[j])) j++;
    if (j === digitsStart) return null;
    exp = `e${expSign}${s.slice(digitsStart, j)}`;
    i = j;
  }
  if (i !== s.length) return null;
  if (intPart.length > 1 && intPart[0] === '0') return null;
  if (intPart === '') intPart = '0';
  let raw = sign + intPart;
  if (hasDot) {
    if (frac === '') frac = '0';
    raw += `.${frac}`;
  }
  return raw + exp;
}

// --- Writing YAML -------------------------------------------------------------------

const isContainer = (v) => (v.kind === 'Object' && v.members.length > 0) || (v.kind === 'Array' && v.items.length > 0);

function writeYAML(v, pretty) {
  if (!pretty) return `${yamlFlowText(v)}\n`;
  if (isContainer(v)) {
    const w = { out: '' };
    yamlBlock(w, v, 0, false);
    return w.out;
  }
  return `${yamlScalar(v, false)}\n`;
}

function yamlBlock(w, v, indent, first) {
  if (v.kind === 'Object') {
    v.members.forEach((m, i) => {
      if (!first || i !== 0) w.out += repeat(' ', indent);
      w.out += `${yamlString(m.key, false)}:`;
      yamlAfter(w, m.value, indent);
    });
    return;
  }
  v.items.forEach((item, i) => {
    if (!first || i !== 0) w.out += repeat(' ', indent);
    w.out += '-';
    if (isContainer(item)) {
      w.out += ' ';
      yamlBlock(w, item, indent + 2, true);
    } else {
      yamlAfter(w, item, indent);
    }
  });
}

function yamlAfter(w, v, indent) {
  if (isContainer(v)) {
    w.out += '\n';
    yamlBlock(w, v, indent + 2, false);
  } else if (v.kind === 'String' && literalOK(v.str)) {
    yamlLiteral(w, v.str, indent + 2);
  } else {
    w.out += ` ${yamlScalar(v, false)}\n`;
  }
}

// literalOK says that a string can be written as a literal block scalar.
function literalOK(s) {
  if (!s.includes('\n') || s[0] === ' ' || s[0] === '\t' || s[0] === '\n') return false;
  for (const ch of s) {
    const r = ch.codePointAt(0);
    if ((r < 0x20 && r !== 0x0a && r !== 0x09) || (r >= 0x7f && r <= 0x9f) || r === 0x2028 || r === 0x2029 || r === 0xfeff) return false;
  }
  return true;
}

function yamlLiteral(w, s, indent) {
  let trailing = 0;
  while (trailing < s.length && s[s.length - 1 - trailing] === '\n') trailing++;
  let header = '|';
  if (trailing === 0) header = '|-';
  else if (trailing > 1) header = '|+';
  w.out += ` ${header}\n`;
  for (const line of s.slice(0, s.length - trailing).split('\n')) {
    if (line !== '') w.out += repeat(' ', indent) + line;
    w.out += '\n';
  }
  w.out += repeat('\n', Math.max(trailing - 1, 0));
}

function yamlFlowText(v) {
  if (v.kind === 'Array') return `[${v.items.map(yamlFlowText).join(', ')}]`;
  if (v.kind === 'Object') return `{${v.members.map((m) => `${yamlString(m.key, true)}: ${yamlFlowText(m.value)}`).join(', ')}}`;
  return yamlScalar(v, true);
}

function yamlScalar(v, flow) {
  switch (v.kind) {
    case 'Null': case 'Boolean': case 'Number': case 'DateTime': return v.raw;
    case 'String': return yamlString(v.str, flow);
    case 'Array': return '[]';
    default: return '{}';
  }
}

const yamlString = (s, flow) => (yamlNeedsQuotes(s, flow) ? yamlQuote(s) : s);

function yamlNeedsQuotes(s, flow) {
  if (s === '' || isSp(s[0]) || isSp(s[s.length - 1])) return true;
  for (const ch of s) {
    const r = ch.codePointAt(0);
    if (r < 0x20 || (r >= 0x7f && r <= 0x9f) || r === 0x2028 || r === 0x2029 || r === 0xfeff) return true;
    if (flow && ',[]{}:'.includes(ch)) return true;
  }
  if (resolvePlain(s).kind !== 'String') return true;
  switch (s) {
    case 'y': case 'Y': case 'n': case 'N': case 'yes': case 'Yes': case 'YES': case 'no': case 'No': case 'NO':
    case 'on': case 'On': case 'ON': case 'off': case 'Off': case 'OFF':
      return true;
    default:
  }
  if ('?:,[]{}#&*!|>\'"%@`'.includes(s[0]) || (s[0] === '-' && (s.length === 1 || s[1] === ' ' || s.startsWith('---')))) return true;
  if (s.startsWith('...') || s.includes(': ') || s.includes(' #') || s.endsWith(':')) return true;
  return yamlNumberLike(s);
}

// yamlNumberLike says that another YAML reader could take the string for a
// number, a date or a time.
function yamlNumberLike(s) {
  let i = 0;
  if (s[0] === '-' || s[0] === '+') i++;
  if (i >= s.length) return false;
  if (!isDig(s[i]) && s[i] !== '.') return false;
  for (; i < s.length; i++) {
    if (!'0123456789_.eE+-:xXoObBabcdefABCDEF'.includes(s[i])) {
      const lower = asciiLower(s);
      return lower.startsWith('.inf') || lower.startsWith('.nan');
    }
  }
  return true;
}

function yamlQuote(s) {
  let out = '"';
  for (const ch of s) {
    const r = ch.codePointAt(0);
    if (ch === '"') out += '\\"';
    else if (ch === '\\') out += '\\\\';
    else if (ch === '\n') out += '\\n';
    else if (ch === '\r') out += '\\r';
    else if (ch === '\t') out += '\\t';
    else if (r < 0x20 || (r >= 0x7f && r <= 0x9f) || r === 0x2028 || r === 0x2029 || r === 0xfeff) out += `\\u${r.toString(16).padStart(4, '0')}`;
    else out += ch;
  }
  return `${out}"`;
}

// --- TOML ---------------------------------------------------------------------------

// How a table came to exist. A table can be defined once; some ways of making
// one leave it open to be extended.
const TABLE_HEADER = 1;
const TABLE_PATH = 2;
const TABLE_DOTTED = 3;
const TABLE_INLINE = 4;

class TomlParser {
  constructor(text) {
    this.s = text;
    this.pos = 0;
    this.root = newObject();
    this.cur = this.root;
    this.kinds = new Map();
    this.tables = new Set();
  }

  parse() {
    for (;;) {
      this.skipLines();
      if (this.pos >= this.s.length) return this.root;
      if (this.s[this.pos] === '[') {
        this.header();
      } else {
        const keys = this.keyPath();
        this.equals();
        this.place(this.cur, keys, this.value(0));
      }
      this.endOfLine();
    }
  }

  unexpected(expect) {
    fail(this.pos, `Unexpected ${showAt(this.s, this.pos)}, expected ${expect}`);
  }

  skipSpaces() {
    while (this.pos < this.s.length && isSp(this.s[this.pos])) this.pos++;
  }

  skipLines() {
    while (this.pos < this.s.length) {
      const c = this.s[this.pos];
      if (c === ' ' || c === '\t' || c === '\n') this.pos++;
      else if (c === '#') this.comment();
      else return;
    }
  }

  comment() {
    while (this.pos < this.s.length && this.s[this.pos] !== '\n') {
      const c = this.s.charCodeAt(this.pos);
      if ((c < 0x20 && c !== 0x09) || c === 0x7f) fail(this.pos, `${showAt(this.s, this.pos)} cannot be in a comment`);
      this.pos++;
    }
  }

  endOfLine() {
    this.skipSpaces();
    if (this.pos < this.s.length && this.s[this.pos] === '#') this.comment();
    if (this.pos < this.s.length && this.s[this.pos] !== '\n') this.unexpected('the end of the line');
  }

  equals() {
    this.skipSpaces();
    if (this.pos >= this.s.length || this.s[this.pos] !== '=') this.unexpected('"="');
    this.pos++;
    this.skipSpaces();
  }

  keyPath() {
    const keys = [];
    for (;;) {
      this.skipSpaces();
      const start = this.pos;
      if (this.pos >= this.s.length) {
        this.unexpected('a key');
      } else if (this.s[this.pos] === '"') {
        keys.push({ name: this.basicString(), pos: start });
      } else if (this.s[this.pos] === '\'') {
        keys.push({ name: this.literalString(), pos: start });
      } else if (isBare(this.s[this.pos])) {
        while (this.pos < this.s.length && isBare(this.s[this.pos])) this.pos++;
        keys.push({ name: this.s.slice(start, this.pos), pos: start });
      } else {
        this.unexpected('a key');
      }
      this.skipSpaces();
      if (this.pos < this.s.length && this.s[this.pos] === '.') {
        this.pos++;
        continue;
      }
      return keys;
    }
  }

  header() {
    this.pos++;
    let array = false;
    if (this.pos < this.s.length && this.s[this.pos] === '[') {
      array = true;
      this.pos++;
    }
    const keys = this.keyPath();
    this.skipSpaces();
    for (let n = array ? 2 : 1; n > 0; n--) {
      if (this.pos >= this.s.length || this.s[this.pos] !== ']') this.unexpected('"]"');
      this.pos++;
    }
    let t = this.root;
    for (const k of keys.slice(0, -1)) t = this.step(t, k, true);
    const last = keys[keys.length - 1];
    let child = getMember(t, last.name);
    if (array) {
      let list;
      if (child === null) {
        list = newArray();
        this.tables.add(list);
        setMember(t, last.name, list);
      } else if (child.kind === 'Array' && this.tables.has(child)) {
        list = child;
      } else {
        fail(last.pos, `The key ${quote(last.name)} is already defined, and it is not an array of tables`);
      }
      const item = newObject();
      this.kinds.set(item, TABLE_HEADER);
      list.items.push(item);
      this.cur = item;
      return;
    }
    if (child === null) {
      child = newObject();
      this.kinds.set(child, TABLE_HEADER);
      setMember(t, last.name, child);
    } else if (child.kind === 'Object' && this.kinds.get(child) === TABLE_PATH) {
      this.kinds.set(child, TABLE_HEADER);
    } else if (child.kind === 'Object') {
      fail(last.pos, `The table ${quote(last.name)} is defined twice`);
    } else {
      fail(last.pos, `The key ${quote(last.name)} is already defined, and it is not a table`);
    }
    this.cur = child;
  }

  // step goes into the table a key of a path names, making it if it is not
  // there. The last table of an array of tables is the one that is entered.
  step(t, k, header) {
    let child = getMember(t, k.name);
    if (child === null) {
      child = newObject();
      this.kinds.set(child, header ? TABLE_PATH : TABLE_DOTTED);
      setMember(t, k.name, child);
      return child;
    }
    if (child.kind === 'Array' && this.tables.has(child) && header) return child.items[child.items.length - 1];
    if (child.kind === 'Object') {
      const kind = this.kinds.get(child);
      if (kind === TABLE_INLINE || (!header && kind === TABLE_HEADER)) {
        fail(k.pos, `The table ${quote(k.name)} cannot be extended here: it is already defined`);
      }
      return child;
    }
    return fail(k.pos, `The key ${quote(k.name)} is already defined, and it is not a table`);
  }

  // place sets the value at the path of keys, relative to a table.
  place(table, keys, val) {
    let t = table;
    for (const k of keys.slice(0, -1)) t = this.step(t, k, false);
    const last = keys[keys.length - 1];
    if (getMember(t, last.name) !== null) fail(last.pos, `The key ${quote(last.name)} is defined twice`);
    setMember(t, last.name, val);
  }

  value(depth) {
    if (depth > MAX_DEPTH) fail(this.pos, 'The document is nested too deeply');
    const s = this.s;
    if (this.pos >= s.length || s[this.pos] === '\n') this.unexpected('a value');
    const c = s[this.pos];
    if (c === '"') {
      if (s.startsWith('"""', this.pos)) return newString(this.multilineBasic());
      return newString(this.basicString());
    }
    if (c === '\'') {
      if (s.startsWith('\'\'\'', this.pos)) return newString(this.multilineLiteral());
      return newString(this.literalString());
    }
    if (c === '[') return this.array(depth);
    if (c === '{') return this.inlineTable(depth);
    const start = this.pos;
    const end = this.datetime();
    if (end > start) {
      this.pos = end;
      return newDateTime(s.slice(start, end));
    }
    while (this.pos < s.length && !' \t\n,]}#'.includes(s[this.pos])) this.pos++;
    const token = s.slice(start, this.pos);
    if (token === '') this.unexpected('a value');
    switch (token) {
      case 'true': case 'false':
        return newBool(token === 'true');
      case 'inf': case '+inf': case '-inf': case 'nan': case '+nan': case '-nan':
        fail(start, `${quote(token)} cannot be converted: JSON has no infinity or NaN`);
        break;
      default:
    }
    const raw = tomlNumber(token);
    if (raw === null) {
      const first = token[0];
      const hint = (first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') ? ': text must be in quotes' : '';
      fail(start, `Invalid value ${quote(token)}${hint}`);
    }
    return newNumber(raw);
  }

  // datetime returns the end of the date, time or date and time that starts at
  // the position, or the position itself when there is none.
  datetime() {
    const s = this.s;
    const start = this.pos;
    const digits = (at, n) => {
      for (let k = 0; k < n; k++) if (at + k >= s.length || !isDig(s[at + k])) return false;
      return true;
    };
    const num = (at, n) => {
      let v = 0;
      for (let k = 0; k < n; k++) v = v * 10 + (s.charCodeAt(at + k) - 48);
      return v;
    };
    const bad = () => {
      let end = start;
      while (end < s.length && !',]}#\n'.includes(s[end])) end++;
      fail(start, `Invalid date or time ${quote(trimRight(s.slice(start, end), ' \t'))}`);
    };
    let i = start;
    const hasDate = digits(i, 4) && i + 4 < s.length && s[i + 4] === '-';
    const hasTime = digits(i, 2) && i + 2 < s.length && s[i + 2] === ':';
    if (!hasDate && !hasTime) return start;
    if (hasDate) {
      if (!digits(i, 4) || !digits(i + 5, 2) || !digits(i + 8, 2) || i + 7 >= s.length || s[i + 4] !== '-' || s[i + 7] !== '-') bad();
      const year = num(i, 4);
      const month = num(i + 5, 2);
      const day = num(i + 8, 2);
      const dim = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
      if (year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0)) dim[1] = 29;
      if (month < 1 || month > 12 || day < 1 || day > dim[month - 1]) bad();
      i += 10;
      if (i >= s.length || (s[i] !== 'T' && s[i] !== 't' && (s[i] !== ' ' || !digits(i + 1, 2) || i + 3 >= s.length || s[i + 3] !== ':'))) return i;
      i++;
    }
    if (!digits(i, 2) || !digits(i + 3, 2) || !digits(i + 6, 2) || i + 5 >= s.length || s[i + 2] !== ':' || s[i + 5] !== ':') bad();
    if (num(i, 2) > 23 || num(i + 3, 2) > 59 || num(i + 6, 2) > 60) bad();
    i += 8;
    if (i < s.length && s[i] === '.') {
      let j = i + 1;
      while (j < s.length && isDig(s[j])) j++;
      if (j === i + 1) bad();
      i = j;
    }
    if (hasDate && i < s.length) {
      if (s[i] === 'Z' || s[i] === 'z') {
        i++;
      } else if (s[i] === '+' || s[i] === '-') {
        if (!digits(i + 1, 2) || !digits(i + 4, 2) || i + 3 >= s.length || s[i + 3] !== ':' || num(i + 1, 2) > 23 || num(i + 4, 2) > 59) bad();
        i += 6;
      }
    }
    if (i < s.length && !' \t\n,]}#'.includes(s[i])) bad();
    return i;
  }

  array(depth) {
    this.pos++;
    const list = newArray();
    for (;;) {
      this.skipLines();
      if (this.pos < this.s.length && this.s[this.pos] === ']') {
        this.pos++;
        return list;
      }
      list.items.push(this.value(depth + 1));
      this.skipLines();
      if (this.pos < this.s.length && this.s[this.pos] === ',') this.pos++;
      else if (!(this.pos < this.s.length && this.s[this.pos] === ']')) this.unexpected('"," or "]"');
    }
  }

  inlineTable(depth) {
    this.pos++;
    const obj = newObject();
    this.kinds.set(obj, TABLE_DOTTED);
    this.skipSpaces();
    if (this.pos < this.s.length && this.s[this.pos] === '}') {
      this.pos++;
      this.kinds.set(obj, TABLE_INLINE);
      return obj;
    }
    for (;;) {
      if (this.pos < this.s.length && this.s[this.pos] === '\n') fail(this.pos, 'An inline table must be written on one line');
      const keys = this.keyPath();
      this.equals();
      this.place(obj, keys, this.value(depth + 1));
      this.skipSpaces();
      const c = this.s[this.pos];
      if (this.pos < this.s.length && c === ',') {
        this.pos++;
      } else if (this.pos < this.s.length && c === '}') {
        this.pos++;
        this.kinds.set(obj, TABLE_INLINE);
        return obj;
      } else if (this.pos < this.s.length && c === '\n') {
        fail(this.pos, 'An inline table must be written on one line');
      } else {
        this.unexpected('"," or "}"');
      }
    }
  }

  // escape reads the escape at the position, which is a backslash, and returns
  // what it stands for.
  escape() {
    const s = this.s;
    if (this.pos + 1 >= s.length) fail(this.pos, 'Unknown escape at the end of the input');
    const e = s[this.pos + 1];
    const i = 'btnfr"\\'.indexOf(e);
    if (i >= 0) {
      this.pos += 2;
      return ['\b', '\t', '\n', '\f', '\r', '"', '\\'][i];
    }
    const width = e === 'u' ? 4 : e === 'U' ? 8 : 0;
    if (width === 0) fail(this.pos, `Unknown escape ${quote(`\\${charAt(s, this.pos + 1)}`)}`);
    let code = 0;
    for (let k = 0; k < width; k++) {
      if (this.pos + 2 + k >= s.length || !isHexCh(s[this.pos + 2 + k])) fail(this.pos, `An escape \\${e} needs ${width} hexadecimal digits`);
      code = code * 16 + parseInt(s[this.pos + 2 + k], 16);
    }
    if (code > 0x10ffff || (code >= 0xd800 && code <= 0xdfff)) fail(this.pos, `The escape ${s.slice(this.pos, this.pos + 2 + width)} is not a valid character`);
    this.pos += 2 + width;
    return String.fromCodePoint(code);
  }

  // control refuses a character that a string cannot hold as it is.
  control(newlines) {
    const c = this.s.charCodeAt(this.pos);
    if ((c < 0x20 && c !== 0x09 && (c !== 0x0a || !newlines)) || c === 0x7f) {
      fail(this.pos, `${showAt(this.s, this.pos)} must be written as an escape`);
    }
  }

  basicString() {
    const start = this.pos;
    this.pos++;
    let out = '';
    for (;;) {
      if (this.pos >= this.s.length || this.s[this.pos] === '\n') fail(start, 'The string is not closed on this line (use """ for a string that spans lines)');
      const c = this.s[this.pos];
      if (c === '"') {
        this.pos++;
        return out;
      }
      if (c === '\\') {
        out += this.escape();
      } else {
        this.control(false);
        const size = charAt(this.s, this.pos).length;
        out += this.s.slice(this.pos, this.pos + size);
        this.pos += size;
      }
    }
  }

  literalString() {
    const start = this.pos;
    this.pos++;
    const from = this.pos;
    for (;;) {
      if (this.pos >= this.s.length || this.s[this.pos] === '\n') fail(start, 'The string is not closed on this line (use \'\'\' for a string that spans lines)');
      if (this.s[this.pos] === '\'') {
        this.pos++;
        return this.s.slice(from, this.pos - 1);
      }
      this.control(false);
      this.pos += charAt(this.s, this.pos).length;
    }
  }

  quoteRun(q) {
    let n = 0;
    while (this.pos + n < this.s.length && this.s[this.pos + n] === q) n++;
    return n;
  }

  multilineBasic() {
    const start = this.pos;
    this.pos += 3;
    if (this.pos < this.s.length && this.s[this.pos] === '\n') this.pos++;
    let out = '';
    for (;;) {
      if (this.pos >= this.s.length) fail(start, 'The string is not closed: it needs a closing """');
      const c = this.s[this.pos];
      if (c === '"') {
        const n = this.quoteRun('"');
        if (n > 5) fail(this.pos + 5, 'Too many quotes in a row');
        if (n < 3) {
          out += repeat('"', n);
          this.pos += n;
          continue;
        }
        out += repeat('"', n - 3);
        this.pos += n;
        return out;
      }
      if (c === '\\') {
        let j = this.pos + 1;
        while (j < this.s.length && isSp(this.s[j])) j++;
        if (j < this.s.length && this.s[j] === '\n') {
          while (j < this.s.length && (isSp(this.s[j]) || this.s[j] === '\n')) j++;
          this.pos = j;
          continue;
        }
        out += this.escape();
      } else {
        this.control(true);
        const size = charAt(this.s, this.pos).length;
        out += this.s.slice(this.pos, this.pos + size);
        this.pos += size;
      }
    }
  }

  multilineLiteral() {
    const start = this.pos;
    this.pos += 3;
    if (this.pos < this.s.length && this.s[this.pos] === '\n') this.pos++;
    let out = '';
    for (;;) {
      if (this.pos >= this.s.length) fail(start, 'The string is not closed: it needs a closing \'\'\'');
      if (this.s[this.pos] === '\'') {
        const n = this.quoteRun('\'');
        if (n > 5) fail(this.pos + 5, 'Too many quotes in a row');
        if (n < 3) {
          out += repeat('\'', n);
          this.pos += n;
          continue;
        }
        out += repeat('\'', n - 3);
        this.pos += n;
        return out;
      }
      this.control(true);
      const size = charAt(this.s, this.pos).length;
      out += this.s.slice(this.pos, this.pos + size);
      this.pos += size;
    }
  }
}

// digitsFrom reads digits with single underscores between them, as far as they
// go, and returns the end and the digits without the underscores.
function digitsFrom(s, start, valid) {
  let i = start;
  let out = '';
  while (i < s.length) {
    if (valid(s[i])) {
      out += s[i];
      i++;
    } else if (s[i] === '_' && i > start && valid(s[i - 1]) && i + 1 < s.length && valid(s[i + 1])) {
      i++;
    } else {
      return [i, out];
    }
  }
  return [i, out];
}

// tomlNumber reads an integer in any of TOML's bases, or a float, and returns
// it as a decimal JSON number, or null.
function tomlNumber(token) {
  if (token.length > 2 && token[0] === '0' && (token[1] === 'x' || token[1] === 'o' || token[1] === 'b')) {
    let valid = isHexCh;
    if (token[1] === 'o') valid = (c) => c >= '0' && c <= '7';
    else if (token[1] === 'b') valid = (c) => c === '0' || c === '1';
    const [end, digits] = digitsFrom(token, 2, valid);
    if (end !== token.length || digits === '') return null;
    return BigInt(`0${token[1]}${digits}`).toString();
  }
  let i = 0;
  let sign = '';
  if (token[0] === '-') {
    sign = '-';
    i++;
  } else if (token[0] === '+') {
    i++;
  }
  const [end, intPart] = digitsFrom(token, i, isDig);
  if (intPart === '' || (intPart.length > 1 && intPart[0] === '0')) return null;
  i = end;
  let raw = sign + intPart;
  if (i < token.length && token[i] === '.') {
    const [fracEnd, frac] = digitsFrom(token, i + 1, isDig);
    if (frac === '') return null;
    raw += `.${frac}`;
    i = fracEnd;
  }
  if (i < token.length && (token[i] === 'e' || token[i] === 'E')) {
    let j = i + 1;
    let expSign = '';
    if (j < token.length && (token[j] === '+' || token[j] === '-')) {
      expSign = token[j];
      j++;
    }
    const [expEnd, exp] = digitsFrom(token, j, isDig);
    if (exp === '') return null;
    raw += token[i] + expSign + exp;
    i = expEnd;
  }
  return i === token.length ? raw : null;
}

// --- Writing TOML -------------------------------------------------------------------

function writeTOML(v, pretty) {
  if (v.kind !== 'Object') cannot(`TOML needs an object at the top, but this document is ${describe(v)}`);
  const w = { out: '', started: false };
  if (!pretty) {
    for (const m of v.members) w.out += `${tomlKeyText(m.key)} = ${tomlInline(m.value, tomlPath('', m.key))}\n`;
    return w.out;
  }
  tomlTable(w, [], v, '', false);
  return w.out;
}

const tomlPath = (path, key) => (path === '' ? tomlKeyText(key) : `${path}.${tomlKeyText(key)}`);
const isTable = (v) => v.kind === 'Object' && v.members.length > 0;
const isTableArray = (v) => v.kind === 'Array' && v.items.length > 0 && v.items.every((item) => item.kind === 'Object');

// tomlTable writes a table: its plain members first, then its sub-tables, which
// TOML needs to come after.
function tomlTable(w, names, obj, path, arrayItem) {
  const direct = [];
  const nested = [];
  for (const m of obj.members) (isTable(m.value) || isTableArray(m.value) ? nested : direct).push(m);
  if (names.length > 0 && (direct.length > 0 || arrayItem)) {
    if (w.started) w.out += '\n';
    const name = names.map(tomlKeyText).join('.');
    w.out += arrayItem ? `[[${name}]]\n` : `[${name}]\n`;
  }
  for (const m of direct) {
    w.out += `${tomlKeyText(m.key)} = ${tomlInline(m.value, tomlPath(path, m.key))}\n`;
    w.started = true;
  }
  for (const m of nested) {
    const child = [...names, m.key];
    const childPath = tomlPath(path, m.key);
    if (m.value.kind === 'Object') {
      tomlTable(w, child, m.value, childPath, false);
    } else {
      m.value.items.forEach((item, i) => tomlTable(w, child, item, `${childPath}[${i}]`, true));
    }
  }
  if (names.length > 0) w.started = true;
}

function tomlKeyText(k) {
  if (k === '') return '""';
  for (let i = 0; i < k.length; i++) if (!isBare(k[i])) return tomlQuote(k);
  return k;
}

function tomlQuote(s) {
  let out = '"';
  for (const ch of s) {
    const r = ch.codePointAt(0);
    if (ch === '"') out += '\\"';
    else if (ch === '\\') out += '\\\\';
    else if (ch === '\n') out += '\\n';
    else if (ch === '\r') out += '\\r';
    else if (ch === '\t') out += '\\t';
    else if (ch === '\b') out += '\\b';
    else if (ch === '\f') out += '\\f';
    else if (r < 0x20 || r === 0x7f) out += `\\u${r.toString(16).padStart(4, '0')}`;
    else out += ch;
  }
  return `${out}"`;
}

function tomlInline(v, path) {
  switch (v.kind) {
    case 'Null':
      return cannot(`TOML has no null, and ${quote(path)} is null: remove it or give it a value`);
    case 'Boolean': case 'Number': case 'DateTime':
      return v.raw;
    case 'String':
      return tomlQuote(v.str);
    case 'Array':
      return `[${v.items.map((item, i) => tomlInline(item, `${path}[${i}]`)).join(', ')}]`;
    default:
      return `{${v.members.map((m) => `${tomlKeyText(m.key)} = ${tomlInline(m.value, tomlPath(path, m.key))}`).join(', ')}}`;
  }
}

// --- TOON ---------------------------------------------------------------------------

class ToonParser {
  constructor(text) {
    this.s = text;
    this.rows = [];
    this.i = 0;
    let start = 0;
    for (const line of text.split('\n')) {
      if (!isBlank(line)) {
        let indent = 0;
        while (indent < line.length && line[indent] === ' ') indent++;
        if (line[indent] === '\t') fail(start + indent, 'Tabs cannot be used to indent TOON: use spaces');
        if (indent % 2 !== 0) fail(start + indent, 'The indentation must be a multiple of 2 spaces');
        this.rows.push({ start, col: indent, depth: indent / 2, text: line.slice(indent) });
      }
      start += line.length + 1;
    }
  }

  parse() {
    const first = this.rows[0];
    if (first.depth !== 0) fail(first.start + first.col, 'The first line cannot be indented');
    const { h, ok } = this.keyLine(first);
    let root;
    if (first.text[0] === '[') {
      this.i++;
      root = this.array(h, 0);
    } else if (this.rows.length === 1 && !ok) {
      this.i++;
      root = this.primitive(first.text, first.start + first.col);
    } else {
      root = this.object(0);
    }
    if (this.i < this.rows.length) {
      fail(this.rows[this.i].start + this.rows[this.i].col, 'Unexpected content: its indentation does not match the lines above');
    }
    return root;
  }

  object(depth) {
    if (depth > MAX_DEPTH) fail(this.rows[this.i].start + this.rows[this.i].col, 'The document is nested too deeply');
    const obj = newObject();
    while (this.i < this.rows.length) {
      const row = this.rows[this.i];
      const rowPos = row.start + row.col;
      if (row.depth < depth) break;
      if (row.depth > depth) fail(rowPos, 'Unexpected indentation');
      const { h, ok } = this.keyLine(row);
      if (!ok) fail(rowPos, `Expected "key: value" here, but found ${showAt(this.s, rowPos)}`);
      if (!h.hasKey) fail(rowPos, 'An array needs a key here: write it as "key[N]: ..."');
      if (getMember(obj, h.key)) fail(rowPos, `The key ${quote(h.key)} is used twice`);
      this.i++;
      let val;
      if (h.isArray) val = this.array(h, depth);
      else if (h.rest !== '') val = this.primitive(h.rest, h.restPos);
      else if (this.i < this.rows.length && this.rows[this.i].depth > depth) val = this.object(depth + 1);
      else val = newObject();
      setMember(obj, h.key, val);
    }
    return obj;
  }

  // keyLine reads the start of a line. It is not ok when the line has no colon,
  // so that it is not a field.
  keyLine(row) {
    const s = row.text;
    const base = row.start + row.col;
    const h = { pos: base, key: '', hasKey: false, isArray: false, n: 0, delim: ',', fields: [], table: false, rest: '', restPos: 0 };
    let i = 0;
    if (s[0] === '"') {
      const [key, end] = this.quoted(base);
      h.key = key;
      h.hasKey = true;
      i = end - base;
    } else if (s[0] !== '[') {
      while (i < s.length && s[i] !== ':' && s[i] !== '[') i++;
      if (i >= s.length) return { h, ok: false };
      h.key = trimRight(s.slice(0, i), ' \t');
      h.hasKey = true;
      if (h.key === '' && s[i] === ':') fail(base, 'A key cannot be empty: put an empty key in quotes');
    }
    if (i < s.length && s[i] === '[') {
      let j = i + 1;
      while (j < s.length && isDig(s[j])) j++;
      if (j === i + 1 || j - i - 1 > 9) fail(base + j, 'Expected the number of items after "["');
      h.isArray = true;
      h.n = parseInt(s.slice(i + 1, j), 10);
      if (j < s.length && (s[j] === '|' || s[j] === '\t')) {
        h.delim = s[j];
        j++;
      }
      if (j >= s.length || s[j] !== ']') fail(base + j, 'Expected "]" after the number of items');
      j++;
      if (j < s.length && s[j] === '{') {
        h.table = true;
        let end = j + 1;
        for (;;) {
          while (end < s.length && s[end] === ' ') end++;
          let name;
          if (end < s.length && s[end] === '"') {
            let stop;
            [name, stop] = this.quoted(base + end);
            end = stop - base;
          } else {
            const from = end;
            while (end < s.length && s[end] !== h.delim && s[end] !== '}') end++;
            name = trimRight(s.slice(from, end), ' ');
          }
          if (h.fields.includes(name)) fail(base + j, `The field ${quote(name)} is listed twice`);
          h.fields.push(name);
          if (end < s.length && s[end] === h.delim) {
            end++;
            continue;
          }
          break;
        }
        if (end >= s.length || s[end] !== '}') fail(base + end, 'Expected "}" after the field names');
        j = end + 1;
      }
      i = j;
    }
    if (i >= s.length || s[i] !== ':') {
      if (h.isArray) fail(base + i, 'Expected ":" after the array header');
      return { h, ok: false };
    }
    i++;
    while (i < s.length && s[i] === ' ') i++;
    h.rest = trimRight(s.slice(i), ' \t');
    h.restPos = base + i;
    return { h, ok: true };
  }

  // array reads the items of an array whose header is on the line before the
  // current one, at the depth.
  array(h, depth) {
    const list = newArray();
    if (h.table) {
      if (h.rest !== '') fail(h.restPos, 'A table header cannot have a value after its colon');
      while (this.i < this.rows.length && this.rows[this.i].depth === depth + 1) {
        const row = this.rows[this.i];
        const rowPos = row.start + row.col;
        this.i++;
        const values = this.split(row.text, rowPos, h.delim);
        if (values.length !== h.fields.length) fail(rowPos, `Expected ${h.fields.length} values in this row, but found ${values.length}`);
        const obj = newObject();
        h.fields.forEach((name, k) => obj.members.push({ key: name, value: values[k] }));
        list.items.push(obj);
      }
      this.noDeeper(depth + 1);
      if (list.items.length !== h.n) fail(h.pos, `Expected ${h.n} rows, but found ${list.items.length}`);
    } else if (h.rest !== '') {
      list.items = this.split(h.rest, h.restPos, h.delim);
      if (list.items.length !== h.n) fail(h.restPos, `Expected ${h.n} values, but found ${list.items.length}`);
    } else {
      while (this.i < this.rows.length && this.rows[this.i].depth === depth + 1) list.items.push(this.listItem(depth));
      this.noDeeper(depth + 1);
      if (list.items.length !== h.n) fail(h.pos, `Expected ${h.n} items, but found ${list.items.length}`);
    }
    return list;
  }

  noDeeper(depth) {
    if (this.i < this.rows.length && this.rows[this.i].depth > depth) {
      fail(this.rows[this.i].start + this.rows[this.i].col, 'Unexpected indentation');
    }
  }

  // listItem reads the item of a list whose hyphen is on the current line, one
  // step deeper than the depth.
  listItem(depth) {
    const row = this.rows[this.i];
    const rowPos = row.start + row.col;
    if (row.text !== '-' && !row.text.startsWith('- ')) fail(rowPos, `Expected a list item starting with "-", but found ${showAt(this.s, rowPos)}`);
    let skip = 1;
    while (skip < row.text.length && row.text[skip] === ' ') skip++;
    const content = row.text.slice(skip);
    if (content === '') {
      this.i++;
      return newObject();
    }
    // The rest of the line continues as a line of its own, one step deeper
    // than the hyphen, as the first field of an object does.
    this.rows[this.i] = { start: row.start, col: row.col + skip, depth: depth + 2, text: content };
    const { h, ok } = this.keyLine(this.rows[this.i]);
    if (content[0] === '[') {
      this.i++;
      return this.array(h, depth + 1);
    }
    if (ok) return this.object(depth + 2);
    this.i++;
    return this.primitive(content, this.rows[this.i - 1].start + this.rows[this.i - 1].col);
  }

  // quoted reads a quoted string that starts at the position and returns it and
  // the position after it.
  quoted(pos) {
    const s = this.s;
    let out = '';
    let i = pos + 1;
    for (;;) {
      if (i >= s.length || s[i] === '\n') fail(pos, 'The quoted text is not closed');
      const c = s[i];
      if (c === '"') return [out, i + 1];
      if (c === '\\') {
        const k = i + 1 < s.length ? '\\"nrt'.indexOf(s[i + 1]) : -1;
        if (k >= 0) {
          out += ['\\', '"', '\n', '\r', '\t'][k];
          i += 2;
          continue;
        }
        fail(i, `Unknown escape ${quote(`\\${charAt(s, Math.min(i + 1, s.length - 1))}`)}`);
      }
      const size = charAt(s, i).length;
      out += s.slice(i, i + size);
      i += size;
    }
  }

  // split reads the values of a row or an inline array.
  split(text, pos, delim) {
    const values = [];
    let i = 0;
    for (;;) {
      while (i < text.length && text[i] === ' ') i++;
      if (i < text.length && text[i] === '"') {
        const [str, end] = this.quoted(pos + i);
        i = end - pos;
        while (i < text.length && text[i] === ' ') i++;
        if (i < text.length && text[i] !== delim) fail(pos + i, `Unexpected ${showAt(this.s, pos + i)} after the quoted text`);
        values.push(newString(str));
      } else {
        const from = i;
        while (i < text.length && text[i] !== delim) i++;
        values.push(this.primitive(trimRight(text.slice(from, i), ' '), pos + from));
      }
      if (i >= text.length) return values;
      i++;
    }
  }

  // primitive reads a string, number, boolean or null.
  primitive(input, pos) {
    const text = trimRight(input, ' \t');
    if (text === '') return newString('');
    if (text[0] === '"') {
      const [str, end] = this.quoted(pos);
      if (end - pos !== text.length) fail(end, `Unexpected ${showAt(this.s, end)} after the quoted text`);
      return newString(str);
    }
    if (text === 'true' || text === 'false') return newBool(text === 'true');
    if (text === 'null') return newNull();
    return toonNumber(text) ? newNumber(text) : newString(text);
  }
}

// toonNumber says that the text is a number as TOON writes them: no plus sign,
// no leading zeros and no missing digits.
function toonNumber(s) {
  let i = 0;
  if (s[0] === '-') i++;
  if (i >= s.length || !isDig(s[i])) return false;
  if (s[i] === '0') {
    i++;
  } else {
    while (i < s.length && isDig(s[i])) i++;
  }
  if (i < s.length && s[i] === '.') {
    i++;
    const from = i;
    while (i < s.length && isDig(s[i])) i++;
    if (i === from) return false;
  }
  if (i < s.length && (s[i] === 'e' || s[i] === 'E')) {
    i++;
    if (i < s.length && (s[i] === '+' || s[i] === '-')) i++;
    const from = i;
    while (i < s.length && isDig(s[i])) i++;
    if (i === from) return false;
  }
  return i === s.length;
}

// --- Writing TOON -------------------------------------------------------------------

function writeTOON(v) {
  let lines;
  if (v.kind === 'Object') lines = toonObject(v, 0);
  else if (v.kind === 'Array') lines = toonArray('', false, v, 0);
  else return `${toonPrimitive(v)}\n`;
  return lines.map((l) => `${repeat('  ', l.depth)}${l.text}\n`).join('');
}

const pushAll = (target, source) => {
  for (const item of source) target.push(item);
};

function toonObject(obj, depth) {
  const lines = [];
  for (const m of obj.members) {
    const key = toonKey(m.key);
    if (m.value.kind === 'Object') {
      lines.push({ depth, text: `${key}:` });
      if (m.value.members.length > 0) pushAll(lines, toonObject(m.value, depth + 1));
    } else if (m.value.kind === 'Array') {
      pushAll(lines, toonArray(m.key, true, m.value, depth));
    } else {
      lines.push({ depth, text: `${key}: ${toonPrimitive(m.value)}` });
    }
  }
  return lines;
}

// toonArray writes an array: on one line when it holds only primitives, as a
// table when its items are objects with the same fields, and otherwise as a
// list.
function toonArray(key, hasKey, arr, depth) {
  const header = `${hasKey ? toonKey(key) : ''}[${arr.items.length}]`;
  if (arr.items.length === 0) return [{ depth, text: `${header}:` }];
  if (arr.items.every((item) => item.kind !== 'Object' && item.kind !== 'Array')) {
    return [{ depth, text: `${header}: ${arr.items.map(toonPrimitive).join(',')}` }];
  }
  const fields = toonFields(arr);
  if (fields) {
    const lines = [{ depth, text: `${header}{${fields.map(toonKey).join(',')}}:` }];
    for (const item of arr.items) lines.push({ depth: depth + 1, text: fields.map((f) => toonPrimitive(getMember(item, f))).join(',') });
    return lines;
  }
  const lines = [{ depth, text: `${header}:` }];
  for (const item of arr.items) {
    let inner;
    if (item.kind === 'Object') {
      if (item.members.length === 0) {
        lines.push({ depth: depth + 1, text: '-' });
        continue;
      }
      inner = toonObject(item, depth + 2);
      inner[0].depth = depth + 1;
    } else if (item.kind === 'Array') {
      inner = toonArray('', false, item, depth + 1);
    } else {
      lines.push({ depth: depth + 1, text: `- ${toonPrimitive(item)}` });
      continue;
    }
    inner[0].text = `- ${inner[0].text}`;
    pushAll(lines, inner);
  }
  return lines;
}

// toonFields returns the field names of an array of objects that all have the
// same fields, each holding a primitive, or null.
function toonFields(arr) {
  const first = arr.items[0];
  if (first.kind !== 'Object' || first.members.length === 0) return null;
  const fields = first.members.map((m) => m.key);
  for (const item of arr.items) {
    if (item.kind !== 'Object' || item.members.length !== fields.length) return null;
    for (const f of fields) {
      const v = getMember(item, f);
      if (v === null || v.kind === 'Object' || v.kind === 'Array') return null;
    }
  }
  return fields;
}

function toonPrimitive(v) {
  if (v.kind === 'String') return toonString(v.str);
  if (v.kind === 'DateTime') return toonString(v.raw);
  return v.raw;
}

function toonKey(k) {
  let ok = k !== '' && !isDig(k[0]) && k[0] !== '.';
  for (let i = 0; ok && i < k.length; i++) {
    const c = k[i];
    ok = (isBare(c) && c !== '-') || c === '.';
  }
  return ok ? k : toonQuote(k);
}

const toonString = (s) => (toonNeedsQuotes(s) ? toonQuote(s) : s);

function toonNeedsQuotes(s) {
  if (s === '' || s[0] === ' ' || s[0] === '\t' || s[s.length - 1] === ' ' || s[s.length - 1] === '\t' || s[0] === '-') return true;
  if (s === 'true' || s === 'false' || s === 'null') return true;
  for (const ch of s) {
    if (ch.codePointAt(0) < 0x20 || ':"\\,[]{}'.includes(ch)) return true;
  }
  return toonNumberLike(s);
}

// toonNumberLike says that the string has the form of a number, leading zeros
// included.
function toonNumberLike(s) {
  let i = 0;
  if (s[0] === '-') i++;
  let from = i;
  while (i < s.length && isDig(s[i])) i++;
  if (i === from) return false;
  if (i < s.length && s[i] === '.') {
    i++;
    from = i;
    while (i < s.length && isDig(s[i])) i++;
    if (i === from) return false;
  }
  if (i < s.length && (s[i] === 'e' || s[i] === 'E')) {
    i++;
    if (i < s.length && (s[i] === '+' || s[i] === '-')) i++;
    from = i;
    while (i < s.length && isDig(s[i])) i++;
    if (i === from) return false;
  }
  return i === s.length;
}

function toonQuote(s) {
  let out = '"';
  for (const ch of s) {
    const r = ch.codePointAt(0);
    if (ch === '"') out += '\\"';
    else if (ch === '\\') out += '\\\\';
    else if (ch === '\n') out += '\\n';
    else if (ch === '\r') out += '\\r';
    else if (ch === '\t') out += '\\t';
    else if (r < 0x20) cannot(`TOON cannot hold character U+${r.toString(16).toUpperCase().padStart(4, '0')}: write it out as text or remove it`);
    else out += ch;
  }
  return `${out}"`;
}

// --- Converting ---------------------------------------------------------------------

const TOML_ASSIGNMENT = /^[ \t]*("[^"\n]*"|'[^'\n]*'|[A-Za-z0-9_-]+)([ \t]*\.[ \t]*("[^"\n]*"|'[^'\n]*'|[A-Za-z0-9_-]+))*[ \t]*=/;
const TOON_HEADER = /^[ \t]*(- )?("[^"\n]*"|[^ \t:[\]"\n]*)\[[0-9]+[|\t]?\](\{[^\n]*\})?:/;

function tryParse(text, parse) {
  try {
    return parse(text);
  } catch (err) {
    if (err instanceof Failure || err instanceof JsonSyntaxError) return null;
    throw err;
  }
}

const parseYAMLText = (text) => capture(text, () => new YamlParser(text).parse());
const parseTOMLText = (text) => capture(text, () => new TomlParser(text).parse());
const parseTOONText = (text) => capture(text, () => new ToonParser(text).parse());

// opensEveryLine says that the text is several lines that each start an object
// or an array, as the lines of JSON Lines do.
function opensEveryLine(text) {
  let count = 0;
  for (const line of text.split('\n')) {
    if (isBlank(line)) continue;
    const first = trimBoth(line, ' \t')[0];
    if (first !== '{' && first !== '[') return false;
    count++;
  }
  return count >= 2;
}

// looksJSONL says that the text is several lines, each an object or an array.
function looksJSONL(text) {
  if (!opensEveryLine(text)) return false;
  return text.split('\n').every((line) => isBlank(line) || tryParse(line, (t) => parseJSON(t)) !== null);
}

// detect guesses the format of a document. It is the first of the formats, in
// the order JSON, JSONC, JSON Lines, TOML, TOON and YAML, that reads the whole
// text. When none does, it is the one that the text looks most like, so that
// the error the converter shows is the one that is likely to help.
export function detect(text) {
  const t = normalize(text);
  if (tryParse(t, (x) => parseJSON(x)) !== null) return 'json';
  if (tryParse(t, (x) => parseJSON(x, { comments: true, trailingCommas: true })) !== null) return 'jsonc';
  if (looksJSONL(t)) return 'jsonl';
  let toml = false;
  let toon = false;
  for (const line of t.split('\n')) {
    toml = toml || TOML_ASSIGNMENT.test(line);
    toon = toon || TOON_HEADER.test(line);
  }
  if (toml && !isBlank(t) && tryParse(t, parseTOMLText) !== null) return 'toml';
  if (toon && !isBlank(t) && tryParse(t, parseTOONText) !== null) return 'toon';
  const yaml = isBlank(t) ? null : tryParse(t, parseYAMLText);
  if (yaml !== null && (!toml || yaml.kind !== 'String')) return 'yaml';
  const first = trimBoth(t, ' \t\n').slice(0, 1);
  if (toml) return 'toml';
  if (toon) return 'toon';
  if (opensEveryLine(t)) return 'jsonl';
  if (first === '{' || first === '[') return 'json';
  return 'yaml';
}

// parse reads a document of the format, which must be one of the formats and
// not "auto".
export function parse(input, format) {
  const text = normalize(input);
  if (isBlank(text)) throw emptyError();
  switch (format) {
    case 'json': case 'jsonc':
      return parseJSON(text, format === 'jsonc' ? { comments: true, trailingCommas: true } : {});
    case 'jsonl': {
      const list = newArray();
      text.split('\n').forEach((line, i) => {
        if (isBlank(line)) return;
        try {
          list.items.push(parseJSON(line));
        } catch (err) {
          if (!(err instanceof JsonSyntaxError)) throw err;
          throw new JsonSyntaxError(err.detail, err.line + i, err.column);
        }
      });
      return list;
    }
    case 'yaml': return parseYAMLText(text);
    case 'toml': return parseTOMLText(text);
    case 'toon': return parseTOONText(text);
    default: throw new Error(`The format ${quote(format)} is not known`);
  }
}

// writeTree writes the tree in the format, or throws an Unwritable.
function writeTree(v, format, pretty) {
  switch (format) {
    case 'json': case 'jsonc': return `${writeJSON(v, pretty ? '  ' : '')}\n`;
    case 'jsonl': return v.kind === 'Array' ? v.items.map((item) => `${writeJSON(item)}\n`).join('') : `${writeJSON(v)}\n`;
    case 'yaml': return writeYAML(v, pretty);
    case 'toml': return writeTOML(v, pretty);
    case 'toon': return writeTOON(v);
    default: throw new Error(`The format ${quote(format)} is not known`);
  }
}

// write writes the tree in the format. The output ends with a line break,
// unless it is empty.
export function write(v, format, pretty) {
  try {
    return writeTree(v, format, pretty);
  } catch (err) {
    if (err instanceof Unwritable) throw new Error(err.message);
    throw err;
  }
}

// rootStart is the position at which the top value of a document starts: the
// first thing that is not white space, a comment or a YAML document marker.
function rootStart(text, format) {
  let pos = 0;
  while (pos < text.length) {
    const c = text[pos];
    if (c === ' ' || c === '\t' || c === '\n') {
      pos++;
    } else if ((format === 'jsonc' && text.startsWith('//', pos)) || ((format === 'yaml' || format === 'toml') && c === '#')) {
      const end = text.indexOf('\n', pos);
      pos = end < 0 ? text.length : end;
    } else if (format === 'jsonc' && text.startsWith('/*', pos)) {
      const end = text.indexOf('*/', pos + 2);
      if (end < 0) return pos;
      pos = end + 2;
    } else if (format === 'yaml' && text.startsWith('---', pos) && (pos + 3 === text.length || text[pos + 3] === ' ' || text[pos + 3] === '\n')) {
      pos += 3;
    } else {
      return pos;
    }
  }
  return text.length;
}

// convert reads the text as the format from (or detects it, with "auto") and
// writes it in the format to. It returns the output and the format it read.
export function convert(input, from, to, { pretty = false } = {}) {
  const known = (id) => FORMATS.some((f) => f.id === id);
  if (from !== 'auto' && !known(from)) throw new Error(`The format ${quote(from)} is not known`);
  if (!known(to)) throw new Error(`The format ${quote(to)} is not known`);
  let source = from;
  if (from === 'auto') {
    if (isBlank(normalize(input))) throw emptyError();
    source = detect(input);
  }
  const text = normalize(input);
  const tree = parse(text, source);
  try {
    return { output: writeTree(tree, to, pretty), from: source };
  } catch (err) {
    if (!(err instanceof Unwritable)) throw err;
    const { line, column } = locate(text, rootStart(text, source));
    throw new JsonSyntaxError(err.message, line, column);
  }
}

// --- Samples ------------------------------------------------------------------------

export const PRESETS = [
  { id: "api", label: "API config", format: "json", to: "yaml", text: "{\n  \"name\": \"orders-api\",\n  \"version\": \"2.4.1\",\n  \"server\": {\n    \"host\": \"0.0.0.0\",\n    \"port\": 8080,\n    \"tls\": false\n  },\n  \"database\": {\n    \"url\": \"postgres://db.internal:5432/orders\",\n    \"pool\": { \"min\": 2, \"max\": 20 },\n    \"timeout\": 2.5\n  },\n  \"features\": [\"search\", \"exports\", \"webhooks\"],\n  \"limits\": [\n    { \"route\": \"/orders\", \"perMinute\": 600 },\n    { \"route\": \"/exports\", \"perMinute\": 30 }\n  ],\n  \"owner\": null\n}\n" },
  { id: "kubernetes", label: "Kubernetes YAML", format: "yaml", to: "json", text: "# A deployment, trimmed to the parts that matter\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  labels:\n    app: web\n    tier: frontend\nspec:\n  replicas: 3\n  selector:\n    matchLabels:\n      app: web\n  template:\n    spec:\n      containers:\n        - name: web\n          image: \"registry.example.com/web:1.8.0\"\n          ports:\n            - containerPort: 8080\n          env:\n            - name: LOG_LEVEL\n              value: info\n            - name: FEATURES\n              value: \"search,exports\"\n          command: [\"/bin/web\", \"--port\", \"8080\"]\n          resources:\n            limits: {cpu: 500m, memory: 256Mi}\n      initContainers: []\n  notes: |\n    Rolled out by hand.\n    Keep three replicas.\n" },
  { id: "cargo", label: "Cargo.toml", format: "toml", to: "yaml", text: "# A Rust package\n[package]\nname = \"fastlog\"\nversion = \"0.3.2\"\nedition = \"2021\"\nauthors = [\"Ada Lovelace <ada@example.com>\"]\nlicense = \"MIT OR Apache-2.0\"\npublish = false\n\n[dependencies]\nserde = { version = \"1.0\", features = [\"derive\"] }\ntokio = { version = \"1.38\", default-features = false, features = [\"rt\", \"macros\"] }\n\n[dev-dependencies]\ncriterion = \"0.5\"\n\n[[bin]]\nname = \"fastlog\"\npath = \"src/main.rs\"\n\n[[bin]]\nname = \"fastlog-bench\"\npath = \"src/bench.rs\"\n\n[profile.release]\nopt-level = 3\nlto = true\nreleased = 2024-03-18\n" },
  { id: "logs", label: "JSON Lines logs", format: "jsonl", to: "json", text: "{\"ts\":\"2025-03-01T09:14:02Z\",\"level\":\"info\",\"msg\":\"server started\",\"port\":8080}\n{\"ts\":\"2025-03-01T09:14:07Z\",\"level\":\"warn\",\"msg\":\"slow query\",\"ms\":812,\"table\":\"orders\"}\n{\"ts\":\"2025-03-01T09:14:09Z\",\"level\":\"error\",\"msg\":\"upstream timed out\",\"retry\":true,\"attempt\":2}\n" },
];

// --- The page ---------------------------------------------------------------------

const MAX_FILE = 20 * 1024 * 1024;

const plural = (n, one, many) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;
const nameOf = (id) => FORMATS.find((f) => f.id === id).label.replace(/ \(.*/, '');

// The format a file name points to, or 'auto'.
const formatOfFile = (name) => {
  const extension = name.toLowerCase().replace(/^.*\./, '');
  return { json: 'json', jsonc: 'jsonc', json5: 'jsonc', jsonl: 'jsonl', ndjson: 'jsonl', yaml: 'yaml', yml: 'yaml', toml: 'toml', toon: 'toon' }[extension] ?? 'auto';
};

export function init(lu) {
  const { $ } = lu;

  const from = $('#cc-from');
  const to = $('#cc-to');
  const pretty = $('#cc-pretty');
  const input = $('#cc-input');
  const output = $('#cc-output');
  const inputSize = $('#cc-input-size');
  const outputSize = $('#cc-output-size');
  const status = $('#cc-status');
  const summary = $('#cc-summary');
  const download = $('#cc-download');
  const swap = $('#cc-swap');
  const fileInput = $('#cc-file');
  let fileName = '';

  const size = (text) => `${plural(text === '' ? 0 : text.split('\n').length, 'line', 'lines')} · ${lu.formatBytes(new TextEncoder().encode(text).length)}`;

  const showResult = (text, info) => {
    output.value = text;
    outputSize.textContent = text === '' ? '' : size(text);
    download.disabled = text === '';
    swap.disabled = text === '';
    summary.textContent = info;
    summary.hidden = info === '';
  };

  // The format the text is read as: the one that was chosen, or the one the
  // text looks like.
  const readAs = (text) => (from.value === 'auto' ? detect(text) : from.value);

  const update = () => {
    const text = input.value;
    inputSize.textContent = size(text);
    pretty.disabled = to.value === 'jsonl' || to.value === 'toon';
    if (isBlank(normalize(text))) {
      showResult('', '');
      lu.setStatus(status);
      return;
    }
    const source = readAs(text);
    const info = `Read as ${nameOf(source)}${from.value === 'auto' ? ' (detected)' : ''} · written as ${nameOf(to.value)}`;
    try {
      const result = convert(text, source, to.value, { pretty: pretty.checked });
      showResult(result.output, info);
      lu.setStatus(status);
    } catch (err) {
      showResult('', `Read as ${nameOf(source)}${from.value === 'auto' ? ' (detected)' : ''}`);
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  };

  const load = (preset) => {
    input.value = preset.text;
    from.value = 'auto';
    to.value = preset.to;
    fileName = '';
    update();
  };

  for (const control of [from, to, pretty]) control.addEventListener('change', update);
  input.addEventListener('input', update);
  for (const button of lu.$$('[data-preset]')) button.addEventListener('click', () => load(PRESETS.find((p) => p.id === button.dataset.preset)));
  $('#cc-clear').addEventListener('click', () => {
    input.value = '';
    fileName = '';
    update();
    input.focus();
  });
  swap.addEventListener('click', () => {
    if (output.value === '') return;
    const previous = readAs(input.value);
    input.value = output.value;
    from.value = to.value;
    to.value = previous;
    update();
  });
  $('#cc-upload').addEventListener('click', () => fileInput.click());
  fileInput.addEventListener('change', async () => {
    const file = fileInput.files[0];
    fileInput.value = '';
    if (!file) return;
    try {
      const bytes = await lu.readFile(file, MAX_FILE);
      let text;
      try {
        text = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
      } catch {
        throw new Error(`${file.name} is not UTF-8 text`);
      }
      input.value = text;
      fileName = file.name.replace(/\.[^.]*$/, '');
      from.value = formatOfFile(file.name);
      update();
    } catch (err) {
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  });
  download.addEventListener('click', () => {
    const format = FORMATS.find((f) => f.id === to.value);
    lu.triggerDownload(`${fileName || 'config'}.${format.extension}`, output.value, format.mime);
  });

  update();
}

export const mcp = {
  convert: ({ text, from = 'auto', to, pretty = true } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    if (typeof to !== 'string' || !to.trim()) throw new Error('to is required');
    const res = convert(text, from || 'auto', to, { pretty: Boolean(pretty) });
    return { from: res.from, to, output: res.output };
  },
  detect: ({ text } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    return { format: detect(text) };
  },
};
