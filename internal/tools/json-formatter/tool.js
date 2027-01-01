// JSON Formatter, Validator & Path Query.
//
// This is the browser twin of the Go package pkg/tools/jsonfmt. Both are held
// to the same cases in pkg/tools/jsonfmt/testdata/vectors.json, and to each
// other on generated documents and paths, so every rule here has a
// counterpart there: the same strict RFC 8259 grammar, the same error
// messages and positions, the same output byte for byte.
//
// A document is kept as it was written: numbers and strings are copied, never
// converted, and the order of keys (and any repeated key) survives unless the
// keys are asked to be sorted.

export const MAX_DEPTH = 1000;
const CONTEXT_WIDTH = 100;

// The layouts of the output, shared with the Go engine.
export const INDENTS = [
  { id: '2', label: 'Format: 2 spaces', unit: '  ' },
  { id: '4', label: 'Format: 4 spaces', unit: '    ' },
  { id: 'tab', label: 'Format: tab', unit: '\t' },
  { id: 'min', label: 'Minify', unit: '' },
];

export class JsonSyntaxError extends Error {
  constructor(message, offset, line, column, context, caret, index) {
    super(`line ${line}, column ${column}: ${message}`);
    this.name = 'JsonSyntaxError';
    this.detail = message;
    this.offset = offset;
    this.line = line;
    this.column = column;
    this.context = context;
    this.caret = caret;
    this.index = index;
  }
}

export class PathError extends Error {
  constructor(message, offset) {
    super(`position ${offset + 1}: ${message}`);
    this.name = 'PathError';
    this.detail = message;
    this.offset = offset;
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

// Code point order, which is also the byte order of UTF-8 text. UTF-16 order
// differs from it for characters above U+FFFF, which are all surrogates.
function compareText(a, b) {
  if (a === b) return 0;
  const shared = Math.min(a.length, b.length);
  for (let i = 0; i < shared; i++) {
    const x = a.charCodeAt(i);
    const y = b.charCodeAt(i);
    if (x === y) continue;
    const xs = x >= 0xd800 && x <= 0xdfff;
    const ys = y >= 0xd800 && y <= 0xdfff;
    if (xs !== ys) return xs ? 1 : -1;
    return x < y ? -1 : 1;
  }
  return a.length < b.length ? -1 : 1;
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

// --- Parsing --------------------------------------------------------------------

class Parser {
  constructor(s) {
    this.s = s;
    this.pos = 0;
    this.keys = 0;
    this.maxDepth = 0;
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
      if (c === 0x2f) hint = ' (comments are not allowed in JSON)';
      else if (c === 0x27) hint = ' (use double quotes for strings and keys)';
      else if (key && (isLetter(c) || c === 0x5f || c === 0x24 || isDigit(c))) hint = ' (keys must be in double quotes)';
    }
    this.fail(this.pos, `${this.describe()}, expected ${expect}${hint}`);
  }

  skip() {
    for (;;) {
      const c = this.peek();
      if (c === 0x20 || c === 0x09 || c === 0x0a || c === 0x0d) this.pos++;
      else return;
    }
  }

  value(depth, expect) {
    const c = this.peek();
    if (c === 0x7b) return this.object(depth + 1);
    if (c === 0x5b) return this.array(depth + 1);
    if (c === 0x22) {
      const start = this.pos;
      const str = this.str();
      return { kind: 'String', raw: this.s.slice(start, this.pos), str };
    }
    if (c === 0x2d || isDigit(c)) return this.number();
    if (c === 0x74) return this.literal('true', 'Boolean');
    if (c === 0x66) return this.literal('false', 'Boolean');
    if (c === 0x6e) return this.literal('null', 'Null');
    return this.unexpected(expect);
  }

  enter(depth) {
    if (depth > MAX_DEPTH) this.fail(this.pos, `Nesting is deeper than ${MAX_DEPTH} levels`);
    this.maxDepth = Math.max(this.maxDepth, depth);
  }

  object(depth) {
    this.enter(depth);
    const node = { kind: 'Object', members: [] };
    this.pos++;
    this.skip();
    if (this.peek() === 0x7d) {
      this.pos++;
      return node;
    }
    for (let first = true; ; first = false) {
      if (this.peek() !== 0x22) this.unexpected(first ? 'a string key or "}"' : 'a string key', true);
      const start = this.pos;
      const key = this.str();
      const rawKey = this.s.slice(start, this.pos);
      this.skip();
      if (this.peek() !== 0x3a) this.unexpected('":"');
      this.pos++;
      this.skip();
      const value = this.value(depth, 'a value');
      this.keys++;
      node.members.push({ key, rawKey, value });
      this.skip();
      const c = this.peek();
      if (c === 0x2c) {
        const comma = this.pos;
        this.pos++;
        this.skip();
        if (this.peek() === 0x7d) this.fail(comma, 'Trailing comma is not allowed');
      } else if (c === 0x7d) {
        this.pos++;
        return node;
      } else {
        this.unexpected('"," or "}"');
      }
    }
  }

  array(depth) {
    this.enter(depth);
    const node = { kind: 'Array', items: [] };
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
      const c = this.peek();
      if (c === 0x2c) {
        const comma = this.pos;
        this.pos++;
        this.skip();
        if (this.peek() === 0x5d) this.fail(comma, 'Trailing comma is not allowed');
      } else if (c === 0x5d) {
        this.pos++;
        return node;
      } else {
        this.unexpected('"," or "]"');
      }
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
    return { kind: 'Number', raw: this.s.slice(start, this.pos) };
  }

  literal(word, kind) {
    for (let i = 0; i < word.length; i++) {
      if (this.pos + i >= this.s.length || this.s[this.pos + i] !== word[i]) {
        this.pos += i;
        this.unexpected(`"${word}"`);
      }
    }
    this.pos += word.length;
    return { kind, raw: word };
  }
}

// locate turns a position in s (a UTF-16 index) into a JsonSyntaxError.
function locate(s, pos, message) {
  const before = s.slice(0, pos);
  const lineStart = before.lastIndexOf('\n') + 1;
  let lineEnd = s.indexOf('\n', lineStart);
  if (lineEnd < 0) lineEnd = s.length;
  const line = Array.from(s.slice(lineStart, lineEnd).replace(/\r$/, '').replaceAll('\t', ' '));
  const column = Array.from(before.slice(lineStart)).length;
  const offset = Array.from(before).length;
  const lineNumber = before.split('\n').length;
  let context = line.join('');
  let caret = column;
  if (line.length > CONTEXT_WIDTH) {
    const start = Math.min(Math.max(column - Math.floor(CONTEXT_WIDTH * 2 / 5), 0), line.length - CONTEXT_WIDTH);
    const end = start + CONTEXT_WIDTH;
    context = line.slice(start, end).join('');
    caret = column - start;
    if (start > 0) {
      context = `…${context}`;
      caret++;
    }
    if (end < line.length) context += '…';
  }
  return new JsonSyntaxError(message, offset, lineNumber, column + 1, context, caret, pos);
}

function requireText(text) {
  const ok = typeof text.isWellFormed === 'function'
    ? text.isWellFormed()
    : (() => { try { encodeURIComponent(text); return true; } catch { return false; } })();
  if (!ok) throw new Error('The input is not valid Unicode text.');
}

// parse reads a document. It throws a JsonSyntaxError for anything that is
// not valid JSON.
export function parse(input) {
  requireText(input);
  const p = new Parser(input);
  try {
    p.skip();
    const root = p.value(0, 'a value');
    p.skip();
    if (p.pos < input.length) p.fail(p.pos, `${p.describe()} after the end of the value`);
    return { root, keys: p.keys, depth: p.maxDepth };
  } catch (err) {
    if (err instanceof Failure) throw locate(input, err.pos, err.message);
    throw err;
  }
}

// --- Writing --------------------------------------------------------------------

function indentOf(options) {
  const unit = options?.indent ?? '';
  if (unit.length > 8 || unit.replace(/[ \t]/g, '') !== '') throw new Error('The indent must be up to eight spaces or tabs.');
  return unit;
}

// write returns a value as text. options.indent is written once per level of
// nesting (empty means minified); options.sortKeys orders every object's
// keys by code point.
export function write(node, options = {}) {
  const unit = indentOf(options);
  const sorted = Boolean(options.sortKeys);
  const margins = [];
  const newline = (level) => {
    if (unit === '') return '';
    return margins[level] ??= `\n${unit.repeat(level)}`;
  };
  const parts = [];
  const emit = (n, level) => {
    if (n.kind === 'Array') {
      if (n.items.length === 0) {
        parts.push('[]');
        return;
      }
      parts.push('[');
      n.items.forEach((item, i) => {
        if (i > 0) parts.push(',');
        parts.push(newline(level + 1));
        emit(item, level + 1);
      });
      parts.push(newline(level), ']');
    } else if (n.kind === 'Object') {
      if (n.members.length === 0) {
        parts.push('{}');
        return;
      }
      const members = sorted ? n.members.slice().sort((a, b) => compareText(a.key, b.key)) : n.members;
      parts.push('{');
      members.forEach((m, i) => {
        if (i > 0) parts.push(',');
        parts.push(newline(level + 1), m.rawKey, unit === '' ? ':' : ': ');
        emit(m.value, level + 1);
      });
      parts.push(newline(level), '}');
    } else {
      parts.push(n.raw);
    }
  };
  emit(node, 0);
  return parts.join('');
}

// utf8Length is the size of well-formed text in UTF-8.
export function utf8Length(text) {
  let bytes = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text.charCodeAt(i);
    if (c < 0x80) bytes += 1;
    else if (c < 0x800) bytes += 2;
    else if (c >= 0xd800 && c <= 0xdbff) {
      bytes += 4;
      i++;
    } else bytes += 3;
  }
  return bytes;
}

// process validates the input and writes it out as the options ask. It
// throws a JsonSyntaxError for a document that is not valid JSON.
export function process(input, options = {}) {
  indentOf(options);
  const doc = parse(input);
  const output = write(doc.root, options);
  return {
    output,
    stats: {
      inputBytes: utf8Length(input),
      outputBytes: utf8Length(output),
      keys: doc.keys,
      depth: doc.depth,
      root: doc.root.kind,
    },
  };
}

// --- Paths ----------------------------------------------------------------------

const PLAIN_KEY = /^[A-Za-z_][A-Za-z0-9_]*$/;
const KEY_ESCAPES = { '\\': '\\\\', "'": "\\'", '\b': '\\b', '\f': '\\f', '\n': '\\n', '\r': '\\r', '\t': '\\t' };

// keyPath appends a key to a path: .key when it is a plain name, ['key']
// when it is not.
export function keyPath(path, key) {
  if (PLAIN_KEY.test(key)) return `${path}.${key}`;
  let out = `${path}['`;
  for (const char of key) {
    const code = char.codePointAt(0);
    if (KEY_ESCAPES[char]) out += KEY_ESCAPES[char];
    else if (code < 0x20) out += `\\u${code.toString(16).padStart(4, '0')}`;
    else out += char;
  }
  return `${out}']`;
}

export const indexPath = (path, index) => `${path}[${index}]`;

// --- Queries --------------------------------------------------------------------

class PathParser {
  constructor(path) {
    this.s = Array.from(path, (char) => char.codePointAt(0));
    this.pos = 0;
  }

  fail(pos, message) {
    throw new PathError(message, pos);
  }

  peek() {
    return this.pos < this.s.length ? this.s[this.pos] : -1;
  }

  unexpected(expect) {
    if (this.pos >= this.s.length) this.fail(this.pos, `Unexpected end of the path, expected ${expect}`);
    return this.fail(this.pos, `Unexpected ${show(this.s[this.pos])}, expected ${expect}`);
  }

  space() {
    while ([0x20, 0x09, 0x0a, 0x0d].includes(this.peek())) this.pos++;
  }

  accept(text) {
    const codes = Array.from(text, (char) => char.codePointAt(0));
    if (this.pos + codes.length > this.s.length || codes.some((code, i) => this.s[this.pos + i] !== code)) return false;
    this.pos += codes.length;
    return true;
  }

  text(from, to) {
    return String.fromCodePoint(...this.s.slice(from, to));
  }

  name() {
    const start = this.pos;
    while (this.pos < this.s.length && isNameCode(this.s[this.pos])) this.pos++;
    if (this.pos === start) this.unexpected('a name');
    return this.text(start, this.pos);
  }

  quoted() {
    const quote = this.s[this.pos];
    const start = this.pos;
    this.pos++;
    let out = '';
    for (;;) {
      if (this.pos >= this.s.length) this.fail(start, 'Unterminated string');
      const c = this.s[this.pos++];
      if (c === quote) return out;
      if (c < 0x20) this.fail(this.pos - 1, `Unescaped control character U+${hex(c)} in a string`);
      if (c !== 0x5c) {
        out += String.fromCodePoint(c);
        continue;
      }
      if (this.pos >= this.s.length) this.fail(start, 'Unterminated string');
      const e = this.s[this.pos++];
      const simple = { 0x62: '\b', 0x66: '\f', 0x6e: '\n', 0x72: '\r', 0x74: '\t', 0x2f: '/', 0x5c: '\\', 0x27: "'", 0x22: '"' }[e];
      if (simple !== undefined) {
        out += simple;
      } else if (e === 0x75) {
        if (this.pos + 4 > this.s.length) this.fail(start, 'Unterminated string');
        for (let i = 0; i < 4; i++) {
          if (!isHex(this.s[this.pos + i])) this.fail(this.pos + i, 'Invalid \\u escape, expected 4 hexadecimal digits');
        }
        let code = parseInt(this.text(this.pos, this.pos + 4), 16);
        this.pos += 4;
        if (code >= 0xd800 && code < 0xdc00 && this.pos + 6 <= this.s.length && this.s[this.pos] === 0x5c && this.s[this.pos + 1] === 0x75
          && [2, 3, 4, 5].every((i) => isHex(this.s[this.pos + i]))) {
          const low = parseInt(this.text(this.pos + 2, this.pos + 6), 16);
          if (low >= 0xdc00 && low < 0xe000) {
            code = 0x10000 + ((code - 0xd800) << 10) + (low - 0xdc00);
            this.pos += 6;
          }
        }
        out += String.fromCodePoint(code >= 0xd800 && code < 0xe000 ? 0xfffd : code);
      } else {
        this.fail(this.pos - 2, `Invalid escape: a backslash followed by ${show(e)}`);
      }
    }
  }

  // integer reads an optional minus sign and digits.
  integer() {
    const start = this.pos;
    if (this.peek() === 0x2d) this.pos++;
    const digits = this.pos;
    while (isDigit(this.peek())) this.pos++;
    if (this.pos === digits) this.unexpected('a number');
    if (this.pos - digits > 15) this.fail(start, 'The number is too large');
    return Number(this.text(start, this.pos)) + 0;
  }

  selectorInBrackets() {
    this.space();
    const c = this.peek();
    if (c === 0x2a) {
      this.pos++;
      return { kind: 'wildcard' };
    }
    if (c === 0x27 || c === 0x22) return { kind: 'name', name: this.quoted() };
    if (c === 0x3f) {
      this.pos++;
      this.space();
      return { kind: 'filter', filter: this.or() };
    }
    if (c === 0x2d || c === 0x3a || isDigit(c)) {
      let first = null;
      if (c !== 0x3a) {
        first = this.integer();
        this.space();
        if (this.peek() !== 0x3a) return { kind: 'index', index: first };
      }
      const slice = { kind: 'slice', start: first, end: null, step: 1 };
      this.pos++;
      this.space();
      if (this.peek() === 0x2d || isDigit(this.peek())) {
        slice.end = this.integer();
        this.space();
      }
      if (this.peek() === 0x3a) {
        this.pos++;
        this.space();
        if (this.peek() === 0x2d || isDigit(this.peek())) {
          slice.step = this.integer();
          this.space();
        }
      }
      return slice;
    }
    return this.unexpected('a key in quotes, a number, a slice, "*" or "?"');
  }

  bracket() {
    this.pos++;
    const list = [];
    for (;;) {
      list.push(this.selectorInBrackets());
      this.space();
      const c = this.peek();
      if (c === 0x2c) this.pos++;
      else if (c === 0x5d) {
        this.pos++;
        return list;
      } else this.unexpected('"," or "]"');
    }
  }

  segments() {
    const list = [];
    while (this.pos < this.s.length) {
      const descendant = this.accept('..');
      const c = this.peek();
      let selectors;
      if (c === 0x5b) {
        selectors = this.bracket();
      } else if (descendant && c === 0x2a) {
        this.pos++;
        selectors = [{ kind: 'wildcard' }];
      } else if (descendant && isNameCode(c)) {
        selectors = [{ kind: 'name', name: this.name() }];
      } else if (descendant) {
        this.unexpected('a name, "*" or "["');
      } else if (c === 0x2e) {
        this.pos++;
        if (this.peek() === 0x2a) {
          this.pos++;
          selectors = [{ kind: 'wildcard' }];
        } else {
          selectors = [{ kind: 'name', name: this.name() }];
        }
      } else {
        return list;
      }
      list.push({ descendant, selectors });
    }
    return list;
  }

  or() {
    let left = this.and();
    for (;;) {
      this.space();
      if (!this.accept('||')) return left;
      this.space();
      left = { kind: 'or', left, right: this.and() };
    }
  }

  and() {
    let left = this.unary();
    for (;;) {
      this.space();
      if (!this.accept('&&')) return left;
      this.space();
      left = { kind: 'and', left, right: this.unary() };
    }
  }

  unary() {
    const c = this.peek();
    if (c === 0x21) {
      this.pos++;
      this.space();
      return { kind: 'not', left: this.unary() };
    }
    if (c === 0x28) {
      this.pos++;
      this.space();
      const inner = this.or();
      this.space();
      if (this.peek() !== 0x29) this.unexpected('")"');
      this.pos++;
      return inner;
    }
    return this.comparison();
  }

  comparison() {
    const a = this.operand();
    this.space();
    for (const op of ['==', '!=', '<=', '>=', '<', '>']) {
      if (this.accept(op)) {
        this.space();
        return { kind: 'compare', op, a, b: this.operand() };
      }
    }
    if (a.literal) this.unexpected('a comparison such as ==, !=, <, <=, > or >=');
    return { kind: 'exists', a };
  }

  digits(message) {
    if (!isDigit(this.peek())) this.unexpected(message);
    while (isDigit(this.peek())) this.pos++;
  }

  operand() {
    const c = this.peek();
    if (c === 0x40) {
      this.pos++;
      const start = this.pos;
      const path = [];
      for (const segment of this.segments()) {
        const only = segment.selectors[0];
        if (segment.descendant || segment.selectors.length !== 1 || (only.kind !== 'name' && only.kind !== 'index')) {
          this.fail(start, 'Only simple paths such as @.name or @[\'name\'][0] work inside a test');
        }
        path.push(only);
      }
      return { path };
    }
    if (c === 0x27 || c === 0x22) return { literal: { kind: 'String', str: this.quoted() } };
    if (c === 0x2d || isDigit(c)) {
      const start = this.pos;
      if (c === 0x2d) this.pos++;
      this.digits('a digit');
      if (this.peek() === 0x2e) {
        this.pos++;
        this.digits('a digit');
      }
      if (this.peek() === 0x65 || this.peek() === 0x45) {
        this.pos++;
        if (this.peek() === 0x2b || this.peek() === 0x2d) this.pos++;
        this.digits('a digit');
      }
      return { literal: { kind: 'Number', raw: this.text(start, this.pos) } };
    }
    for (const [word, kind] of [['true', 'Boolean'], ['false', 'Boolean'], ['null', 'Null']]) {
      if (this.accept(word)) return { literal: { kind, raw: word } };
    }
    return this.unexpected('"@", a number, a string, true, false or null');
  }
}

const isNameCode = (c) => isLetter(c) || isDigit(c) || c === 0x5f || c === 0x24 || c === 0x2d || c >= 0x80;

function parsePath(path) {
  const p = new PathParser(path);
  if (p.peek() !== 0x24) p.fail(0, 'A path starts with "$"');
  p.pos++;
  const segments = p.segments();
  if (p.pos < p.s.length) p.unexpected('".", "[" or the end of the path');
  return segments;
}

const numberOf = (node) => Number(node.raw);

function equal(a, b) {
  if (a.kind !== b.kind) return false;
  switch (a.kind) {
    case 'Null': return true;
    case 'Boolean': return a.raw === b.raw;
    case 'Number': return numberOf(a) === numberOf(b);
    case 'String': return a.str === b.str;
    case 'Array': return a.items.length === b.items.length && a.items.every((item, i) => equal(item, b.items[i]));
    default:
      return a.members.length === b.members.length
        && a.members.every((m) => b.members.some((o) => o.key === m.key && equal(m.value, o.value)));
  }
}

function less(a, b) {
  if (a.kind === 'Number' && b.kind === 'Number') return numberOf(a) < numberOf(b);
  if (a.kind === 'String' && b.kind === 'String') return compareText(a.str, b.str) < 0;
  return false;
}

// walk follows a simple path from a node. It returns null when nothing is there.
function walk(node, path) {
  let current = node;
  for (const s of path) {
    if (!current) return null;
    if (s.kind === 'name' && current.kind === 'Object') {
      current = current.members.find((m) => m.key === s.name)?.value ?? null;
    } else if (s.kind === 'index' && current.kind === 'Array') {
      const i = s.index < 0 ? s.index + current.items.length : s.index;
      current = i >= 0 && i < current.items.length ? current.items[i] : null;
    } else {
      return null;
    }
  }
  return current;
}

const operandValue = (operand, current) => operand.literal ?? walk(current, operand.path);

function test(e, current) {
  switch (e.kind) {
    case 'or': return test(e.left, current) || test(e.right, current);
    case 'and': return test(e.left, current) && test(e.right, current);
    case 'not': return !test(e.left, current);
    case 'exists': return operandValue(e.a, current) !== null;
    default:
  }
  const a = operandValue(e.a, current);
  const b = operandValue(e.b, current);
  const same = (a === null && b === null) || (a !== null && b !== null && equal(a, b));
  if (e.op === '==') return same;
  if (e.op === '!=') return !same;
  if (a === null || b === null) return false;
  if (e.op === '<') return less(a, b);
  if (e.op === '<=') return less(a, b) || same;
  if (e.op === '>') return less(b, a);
  return less(b, a) || same;
}

function children(found) {
  if (found.node.kind === 'Array') return found.node.items.map((node, i) => ({ path: indexPath(found.path, i), node }));
  if (found.node.kind === 'Object') return found.node.members.map((m) => ({ path: keyPath(found.path, m.key), node: m.value }));
  return [];
}

function apply(s, found, out) {
  const { node } = found;
  switch (s.kind) {
    case 'name':
      if (node.kind === 'Object') {
        for (const m of node.members) if (m.key === s.name) out.push({ path: keyPath(found.path, m.key), node: m.value });
      }
      break;
    case 'index':
      if (node.kind === 'Array') {
        const i = s.index < 0 ? s.index + node.items.length : s.index;
        if (i >= 0 && i < node.items.length) out.push({ path: indexPath(found.path, i), node: node.items[i] });
      }
      break;
    case 'wildcard':
      out.push(...children(found));
      break;
    case 'slice': {
      if (node.kind !== 'Array' || s.step === 0) break;
      const length = node.items.length;
      const norm = (i) => (i >= 0 ? i : length + i);
      const clamp = (value, low, high) => Math.min(Math.max(value, low), high);
      if (s.step > 0) {
        const lower = s.start === null ? 0 : clamp(norm(s.start), 0, length);
        const upper = s.end === null ? length : clamp(norm(s.end), 0, length);
        for (let i = lower; i < upper; i += s.step) out.push({ path: indexPath(found.path, i), node: node.items[i] });
      } else {
        const upper = s.start === null ? length - 1 : clamp(norm(s.start), -1, length - 1);
        const lower = s.end === null ? -1 : clamp(norm(s.end), -1, length - 1);
        for (let i = upper; lower < i; i += s.step) out.push({ path: indexPath(found.path, i), node: node.items[i] });
      }
      break;
    }
    default:
      for (const child of children(found)) if (test(s.filter, child.node)) out.push(child);
  }
}

// descend lists a value and everything inside it, parents before children.
function descend(found, out) {
  out.push(found);
  for (const child of children(found)) descend(child, out);
  return out;
}

function evaluate(root, segments) {
  let current = [{ path: '$', node: root }];
  for (const segment of segments) {
    const next = [];
    for (const found of current) {
      const targets = segment.descendant ? descend(found, []) : [found];
      for (const target of targets) for (const s of segment.selectors) apply(s, target, next);
    }
    current = next;
  }
  return current;
}

// queryDocument finds the values a path selects in a parsed document. It
// throws a PathError for a path that is not valid.
export function queryDocument(doc, path, options = {}) {
  indentOf(options);
  const found = evaluate(doc.root, parsePath(path));
  return {
    matches: found.map((f) => ({ path: f.path, value: write(f.node, options) })),
    output: write({ kind: 'Array', items: found.map((f) => f.node) }, options),
    nodes: found,
  };
}

// query finds the values a path selects in a document. It throws a
// JsonSyntaxError for a document and a PathError for a path that is not valid.
export function query(input, path, options = {}) {
  indentOf(options);
  const doc = parse(input);
  const { matches, output } = queryDocument(doc, path, options);
  return { matches, output };
}

// --- The page -------------------------------------------------------------------

const SAMPLE = JSON.stringify({
  shop: {
    name: 'Corner Store',
    open: true,
    owner: null,
    items: [
      { id: 1, name: 'Notebook', price: 4.5, tags: ['paper', 'office'], inStock: true },
      { id: 2, name: 'Desk lamp', price: 24, tags: ['light'], inStock: false },
      { id: 3, name: 'Backpack', price: 39.9, tags: ['bags', 'travel'], inStock: true },
    ],
    location: { city: 'Lisbon', coordinates: [38.7223, -9.1393] },
  },
});

// The largest file the page reads, and how much of a tree it draws at once.
const MAX_FILE = 32 * 1024 * 1024;
const CHUNK = 200;
const EXPAND_BUDGET = 5000;
const MAX_SHOWN = 300;

const plural = (n, word, many = `${word}s`) => `${n.toLocaleString('en-US')} ${n === 1 ? word : many}`;

// valueSpan shows a value of a tree, coloured by its type.
function valueSpan(kind, text) {
  switch (kind) {
    case 'String': return el('span', { class: 'jf-string', text });
    case 'Number': return el('span', { class: 'jf-number', text });
    case 'Boolean': return el('span', { class: 'jf-boolean', text });
    default: return el('span', { class: 'jf-null', text });
  }
}

function summary(node) {
  if (node.kind === 'Array') return `[ ${plural(node.items.length, 'item')} ]`;
  return `{ ${plural(node.members.length, 'key')} }`;
}

let el;

export function init(lu) {
  const { $ } = lu;
  ({ el } = lu);
  const input = $('#jf-input');
  const output = $('#jf-output');
  const indent = $('#jf-indent');
  const sortKeys = $('#jf-sort');
  const fileInput = $('#jf-file');
  const status = $('#jf-status');
  const snippet = $('#jf-snippet');
  const inputSize = $('#jf-input-size');
  const outputSize = $('#jf-output-size');
  const validity = $('#jf-validity');
  const download = $('#jf-download');
  const treeBox = $('#jf-tree');
  const treeTools = [$('#jf-expand'), $('#jf-collapse')];
  const queryInput = $('#jf-query');
  const queryOutput = $('#jf-query-output');
  const queryCount = $('#jf-query-count');
  const queryStatus = $('#jf-query-status');
  const queryCopy = $('[data-copy-target="jf-query-output"]');

  let doc = null;
  let fileName = '';
  let timer = 0;
  let treeStale = true;
  let queryStale = true;
  const treeData = new WeakMap();

  const options = () => ({ indent: INDENTS.find((entry) => entry.id === indent.value)?.unit ?? '  ', sortKeys: sortKeys.checked });
  const activePanel = () => document.querySelector('.tab-panel:not([hidden])')?.id;

  const stat = (name, value) => { $(`#jf-stat-${name}`).textContent = value; };
  const setValidity = (state, label) => {
    validity.dataset.state = state;
    validity.textContent = label;
  };

  // --- Statistics and errors ---

  function showStats(stats) {
    stat('type', stats ? stats.root : '–');
    stat('keys', stats ? stats.keys.toLocaleString('en-US') : '–');
    stat('depth', stats ? String(stats.depth) : '–');
    if (!stats) {
      stat('size', lu.formatBytes(utf8Length(input.value)));
      return;
    }
    let text = `${lu.formatBytes(stats.inputBytes)} → ${lu.formatBytes(stats.outputBytes)}`;
    if (stats.inputBytes > 0 && stats.inputBytes !== stats.outputBytes) {
      const change = Math.round(((stats.outputBytes - stats.inputBytes) / stats.inputBytes) * 100);
      text += change === 0 ? '' : ` (${change > 0 ? '+' : '−'}${Math.abs(change)}%)`;
    }
    stat('size', text);
  }

  function showError(err) {
    setValidity('invalid', 'Invalid');
    showStats(null);
    lu.setStatus(status, `Line ${err.line}, column ${err.column}: ${err.detail}`, 'error');
    const gutter = `${err.line} | `;
    snippet.replaceChildren(
      el('span', { class: 'jf-snippet-line', text: gutter + err.context }),
      el('span', { class: 'jf-snippet-caret', text: `${' '.repeat(gutter.length + err.caret)}^` }),
    );
    snippet.hidden = false;
  }

  function clearError() {
    snippet.hidden = true;
    snippet.replaceChildren();
    lu.setStatus(status, '');
  }

  // --- The tree ---

  function caretFor(node, path) {
    if (node.kind !== 'Object' && node.kind !== 'Array') return el('span', { class: 'jf-gap' });
    return el('button', { type: 'button', class: 'jf-toggle', 'aria-expanded': 'false', 'aria-label': `Expand ${path}` },
      el('span', { class: 'jf-caret', 'aria-hidden': 'true' }));
  }

  function rowFor(label, node, path) {
    const container = node.kind === 'Object' || node.kind === 'Array';
    const parts = [caretFor(node, path)];
    if (label !== null) parts.push(el('span', { class: 'jf-key', text: label }), el('span', { class: 'jf-punct', text: ':' }));
    if (container) {
      parts.push(el('span', { class: 'jf-summary', text: summary(node) }));
    } else {
      const shown = node.raw.length > MAX_SHOWN ? `${node.raw.slice(0, MAX_SHOWN)}…` : node.raw;
      parts.push(valueSpan(node.kind, shown));
    }
    parts.push(el('button', { type: 'button', class: 'btn btn-quiet jf-path', 'data-path': path, 'aria-label': `Copy path ${path}`, text: 'Copy path' }));
    const li = el('li', { class: 'jf-node' }, el('div', { class: 'jf-row' }, ...parts));
    treeData.set(li, { node, path, shown: 0 });
    return li;
  }

  function childrenOf(entry) {
    const { node, path } = entry;
    if (node.kind === 'Array') return node.items.map((item, i) => [String(i), item, indexPath(path, i)]);
    return node.members.map((m) => [m.rawKey.length > MAX_SHOWN ? `${m.rawKey.slice(0, MAX_SHOWN)}…"` : m.rawKey, m.value, keyPath(path, m.key)]);
  }

  // fill adds the next chunk of children to a container's list.
  function fill(li) {
    const entry = treeData.get(li);
    let list = li.querySelector(':scope > .jf-children');
    if (!list) {
      list = el('ul', { class: 'jf-children' });
      li.append(list);
    }
    list.querySelector(':scope > .jf-more')?.remove();
    const all = childrenOf(entry);
    for (const [label, node, path] of all.slice(entry.shown, entry.shown + CHUNK)) list.append(rowFor(label, node, path));
    entry.shown = Math.min(all.length, entry.shown + CHUNK);
    if (entry.shown < all.length) {
      list.append(el('li', { class: 'jf-more' },
        el('button', { type: 'button', class: 'btn btn-quiet', text: `Show ${Math.min(CHUNK, all.length - entry.shown)} more of ${(all.length - entry.shown).toLocaleString('en-US')}` })));
    }
  }

  function setOpen(li, open) {
    const toggle = li.querySelector(':scope > .jf-row > .jf-toggle');
    if (!toggle) return;
    if (open && !li.querySelector(':scope > .jf-children')) fill(li);
    const list = li.querySelector(':scope > .jf-children');
    if (list) list.hidden = !open;
    toggle.setAttribute('aria-expanded', String(open));
    toggle.setAttribute('aria-label', `${open ? 'Collapse' : 'Expand'} ${treeData.get(li).path}`);
  }

  function openLevels(li, depth) {
    const { node } = treeData.get(li);
    if (node.kind !== 'Object' && node.kind !== 'Array') return;
    setOpen(li, true);
    if (depth > 1) for (const child of li.querySelectorAll(':scope > .jf-children > .jf-node')) openLevels(child, depth - 1);
  }

  function renderTree() {
    treeStale = false;
    treeBox.replaceChildren();
    for (const button of treeTools) button.disabled = !doc;
    if (!doc) {
      treeBox.append(el('p', { class: 'jf-empty', text: input.value.trim() === '' ? 'Paste or load some JSON to browse it as a tree.' : 'Fix the error to browse the tree.' }));
      return;
    }
    const root = rowFor(null, doc.root, '$');
    const list = el('ul', { class: 'jf-children' }, root);
    treeBox.append(list);
    openLevels(root, 2);
  }

  function expandAll() {
    let budget = EXPAND_BUDGET;
    let cut = false;
    const visit = (li) => {
      const entry = treeData.get(li);
      if (entry.node.kind !== 'Object' && entry.node.kind !== 'Array') return;
      setOpen(li, true);
      for (const child of li.querySelectorAll(':scope > .jf-children > .jf-node')) {
        if (budget-- <= 0) {
          cut = true;
          return;
        }
        visit(child);
      }
      if (li.querySelector(':scope > .jf-children > .jf-more')) cut = true;
    };
    for (const root of treeBox.querySelectorAll(':scope > .jf-children > .jf-node')) visit(root);
    if (cut) lu.setStatus(status, 'Expanded the first rows of the tree. Open the rest, or use "Show more", where you need them.', 'warn');
  }

  function collapseAll() {
    for (const li of treeBox.querySelectorAll('.jf-node')) setOpen(li, false);
    const root = treeBox.querySelector(':scope > .jf-children > .jf-node');
    if (root) setOpen(root, true);
  }

  treeBox.addEventListener('click', (event) => {
    const target = event.target.closest('button');
    if (!target) return;
    if (target.classList.contains('jf-toggle')) {
      setOpen(target.closest('.jf-node'), target.getAttribute('aria-expanded') !== 'true');
    } else if (target.classList.contains('jf-path')) {
      lu.copyText(target.dataset.path, target);
    } else if (target.closest('.jf-more')) {
      fill(target.closest('.jf-node'));
    }
  });
  $('#jf-expand').addEventListener('click', expandAll);
  $('#jf-collapse').addEventListener('click', collapseAll);

  // --- The query ---

  function runQuery() {
    queryStale = false;
    lu.setStatus(queryStatus, '');
    queryOutput.value = '';
    queryCopy.disabled = true;
    const path = queryInput.value.trim();
    if (!doc) {
      queryCount.textContent = '–';
      return;
    }
    if (path === '') {
      queryCount.textContent = '–';
      return;
    }
    try {
      const result = queryDocument(doc, path, options());
      queryOutput.value = result.output;
      queryCount.textContent = plural(result.matches.length, 'match', 'matches');
      queryCopy.disabled = false;
    } catch (err) {
      if (!(err instanceof PathError)) throw err;
      queryCount.textContent = '–';
      lu.setStatus(queryStatus, `Position ${err.offset + 1}: ${err.detail}`, 'error');
    }
  }

  // --- Putting it together ---

  function sizeOfInput() {
    const text = input.value;
    const lines = text === '' ? 0 : text.split('\n').length;
    inputSize.textContent = `${plural(lines, 'line')} · ${lu.formatBytes(utf8Length(text))}`;
  }

  function update() {
    clearTimeout(timer);
    sizeOfInput();
    clearError();
    const text = input.value;
    output.value = '';
    download.disabled = true;
    doc = null;
    if (text.trim() === '') {
      setValidity('empty', 'Empty');
      showStats(null);
      outputSize.textContent = '';
    } else {
      try {
        doc = parse(text);
        const result = write(doc.root, options());
        output.value = result;
        download.disabled = false;
        setValidity('valid', 'Valid');
        showStats({
          inputBytes: utf8Length(text),
          outputBytes: utf8Length(result),
          keys: doc.keys,
          depth: doc.depth,
          root: doc.root.kind,
        });
        outputSize.textContent = plural(result.split('\n').length, 'line');
      } catch (err) {
        if (!(err instanceof JsonSyntaxError)) {
          setValidity('invalid', 'Invalid');
          lu.setStatus(status, lu.errorText(err), 'error');
          return;
        }
        showError(err);
        outputSize.textContent = '';
      }
    }
    treeStale = true;
    queryStale = true;
    if (activePanel() === 'jf-tab-tree') renderTree();
    if (activePanel() === 'jf-tab-query') runQuery();
  }

  const schedule = () => {
    clearTimeout(timer);
    timer = setTimeout(update, 150);
  };

  input.addEventListener('input', schedule);
  indent.addEventListener('change', update);
  sortKeys.addEventListener('change', update);
  queryInput.addEventListener('input', runQuery);

  lu.bindTabs($('#jf-tab-formatted').closest('.tab-group'), (panel) => {
    if (panel.id === 'jf-tab-tree' && treeStale) renderTree();
    if (panel.id === 'jf-tab-query' && queryStale) runQuery();
  });

  $('#jf-sample').addEventListener('click', () => {
    input.value = SAMPLE;
    fileName = '';
    update();
  });
  $('#jf-clear').addEventListener('click', () => {
    input.value = '';
    fileName = '';
    update();
    input.focus();
  });
  $('#jf-upload').addEventListener('click', () => fileInput.click());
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
      update();
    } catch (err) {
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  });
  download.addEventListener('click', () => {
    const minified = options().indent === '';
    lu.triggerDownload(`${fileName || 'data'}.${minified ? 'min' : 'formatted'}.json`, output.value, 'application/json');
  });

  update();
}

export const mcp = {
  format: ({ text, indent = '  ', sort_keys = false } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    return process(text, { indent, sortKeys: Boolean(sort_keys) });
  },
  query: ({ text, path, indent = '  ', sort_keys = false } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    if (typeof path !== 'string' || !path.trim()) throw new Error('path is required');
    return query(text, path, { indent, sortKeys: Boolean(sort_keys) });
  },
};
