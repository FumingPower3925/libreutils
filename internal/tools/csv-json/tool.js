// CSV and JSON Converter.
//
// This is the browser twin of the Go package pkg/tools/csvjson: the same
// reading of CSV (RFC 4180), the same detection of the delimiter, the same
// type inference, the same flattening of nested JSON into dotted columns and
// the same error messages with the same positions. The tests feed both the
// same generated tables and documents and hold every output to the other.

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

// --- CSV --------------------------------------------------------------------------

export const DELIMITERS = [
  { id: 'comma', label: 'Comma ( , )', char: ',' },
  { id: 'semicolon', label: 'Semicolon ( ; )', char: ';' },
  { id: 'tab', label: 'Tab (TSV)', char: '\t' },
  { id: 'pipe', label: 'Pipe ( | )', char: '|' },
];

export const MAX_COLUMNS = 5000;

// ConvertError is a problem in the text. Line is 0 for a problem about the
// input as a whole.
export class ConvertError extends Error {
  constructor(message, line = 0, column = 0) {
    super(line === 0 ? message : `line ${line}, column ${column}: ${message}`);
    this.name = 'ConvertError';
    this.detail = message;
    this.line = line;
    this.column = column;
  }
}

const isDelimiter = (c) => DELIMITERS.some((d) => d.char === c);
const withoutBOM = (text) => (text.startsWith('\ufeff') ? text.slice(1) : text);

// detectDelimiter guesses the delimiter of CSV text: the candidate that splits
// the first rows into the same number of fields, most of all.
export function detectDelimiter(text) {
  text = withoutBOM(text);
  const counts = DELIMITERS.map(() => []);
  let current = DELIMITERS.map(() => 0);
  let inQuote = false;
  let lines = 0;
  let seen = false;
  const flush = () => {
    if (seen) {
      current.forEach((n, i) => counts[i].push(n));
      lines++;
    }
    current = DELIMITERS.map(() => 0);
    seen = false;
  };
  const bytes = new TextEncoder().encode(text.slice(0, 8192));
  const head = new TextDecoder().decode(bytes.subarray(0, 8192));
  for (let i = 0; i < head.length && lines < 20; i++) {
    const c = head[i];
    if (c === '"') {
      inQuote = !inQuote;
      seen = true;
    } else if (inQuote) {
      seen = true;
    } else if (c === '\n' || c === '\r') {
      if (c === '\r' && head[i + 1] === '\n') i++;
      flush();
    } else {
      seen = true;
      DELIMITERS.forEach((d, j) => {
        if (c === d.char) current[j]++;
      });
    }
  }
  flush();
  let best = DELIMITERS[0].char;
  let bestScore = 0;
  DELIMITERS.forEach((d, i) => {
    // The commonest non-zero count, the larger one on a tie.
    const tally = new Map();
    let mode = 0;
    let modeLines = 0;
    for (const n of counts[i]) {
      if (n === 0) continue;
      const seenTimes = (tally.get(n) ?? 0) + 1;
      tally.set(n, seenTimes);
      if (seenTimes > modeLines || (seenTimes === modeLines && n > mode)) {
        mode = n;
        modeLines = seenTimes;
      }
    }
    const score = modeLines * 1000 + mode;
    if (score > bestScore) {
      best = d.char;
      bestScore = score;
    }
  });
  return best;
}

// describe names a character for a message.
function describe(c) {
  const code = c.codePointAt(0);
  if (code < 0x20 || code === 0x7f) return `character U+${code.toString(16).toUpperCase().padStart(4, '0')}`;
  return `"${c}"`;
}

// parseCSV reads CSV text into rows of fields. A row that is nothing at all
// is skipped.
export function parseCSV(text, delimiter) {
  text = withoutBOM(text);
  const fail = (pos, message) => {
    const { line, column } = locate(text, pos);
    return new ConvertError(message, line, column);
  };
  const rows = [];
  let pos = 0;
  while (pos < text.length) {
    const row = [];
    let blank = true;
    for (;;) {
      if (text[pos] === '"') {
        blank = false;
        const start = pos;
        pos++;
        let field = '';
        for (;;) {
          const end = text.indexOf('"', pos);
          if (end < 0) throw fail(start, 'Unclosed quote: this field opens with a double quote that is never closed');
          field += text.slice(pos, end);
          pos = end + 1;
          if (text[pos] === '"') {
            field += '"';
            pos++;
            continue;
          }
          break;
        }
        if (pos < text.length && text[pos] !== delimiter && text[pos] !== '\n' && text[pos] !== '\r') {
          throw fail(pos, `Unexpected ${describe(String.fromCodePoint(text.codePointAt(pos)))} after the closing quote, expected ${delimiter === '\t' ? 'a tab' : `"${delimiter}"`} or the end of the row`);
        }
        row.push(field);
      } else {
        const start = pos;
        while (pos < text.length && text[pos] !== delimiter && text[pos] !== '\n' && text[pos] !== '\r') pos++;
        if (pos > start) blank = false;
        row.push(text.slice(start, pos));
      }
      if (row.length > MAX_COLUMNS) throw fail(pos, `A row has more than ${MAX_COLUMNS} fields`);
      if (pos >= text.length) break;
      if (text[pos] === delimiter) {
        blank = false;
        pos++;
        continue;
      }
      if (text[pos] === '\r' && text[pos + 1] === '\n') pos++;
      pos++;
      break;
    }
    if (!blank) rows.push(row);
  }
  return rows;
}

const columnCount = (t) => t.rows.reduce((n, row) => Math.max(n, row.length), t.headers ? t.headers.length : 0);

// columnNames makes the column names: a name missing is "column N", and a
// name already taken gets _2, _3 and so on.
function columnNames(header, columns) {
  const taken = new Set();
  const out = [];
  for (let i = 0; i < columns; i++) {
    let name = i < header.length ? header[i] : '';
    if (name === '') name = `column ${i + 1}`;
    let unique = name;
    for (let n = 2; taken.has(unique); n++) unique = `${name}_${n}`;
    taken.add(unique);
    out.push(unique);
  }
  return out;
}

// readTable reads CSV text as a table: {delimiter, headers, rows}.
export function readTable(text, { delimiter = '', header = true } = {}) {
  if (delimiter === '') delimiter = detectDelimiter(text);
  if (!isDelimiter(delimiter)) throw new ConvertError(`csvjson: "${delimiter}" is not a delimiter this tool reads`);
  const rows = parseCSV(text, delimiter);
  if (rows.length === 0) throw new ConvertError('There is no data: the CSV has no rows');
  const table = { delimiter, headers: null, rows };
  if (header) {
    table.headers = rows[0];
    table.rows = rows.slice(1);
    table.headers = columnNames(table.headers, columnCount(table));
  }
  return table;
}

const asciiLower = (s) => s.replace(/[A-Z]/g, (c) => String.fromCharCode(c.charCodeAt(0) + 32));
const NUMBER = /^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$/;

// isNumber reports whether s is a JSON number of at most 15 digits, which
// every JSON reader holds exactly.
function isNumber(s) {
  const m = NUMBER.exec(s);
  return m !== null && m[1].length + (m[2] ? m[2].length - 1 : 0) <= 15;
}

// inferField gives a field the JSON type it looks like: empty and null are
// null, true and false are booleans, and a plain number is a number.
// Everything else stays text.
export function inferField(field) {
  const s = field.replace(/^[ \t]+|[ \t]+$/g, '');
  const lower = asciiLower(s);
  if (s === '' || lower === 'null') return newNull();
  if (lower === 'true') return newBool(true);
  if (lower === 'false') return newBool(false);
  if (isNumber(s)) return newNumber(s);
  return newString(field);
}

// tableJSON writes the table as a JSON array: of objects when it has column
// names, of arrays when it has not.
export function tableJSON(table, { infer = true, pretty = true } = {}) {
  const cell = (row, i) => {
    const field = i < row.length ? row[i] : '';
    return infer ? inferField(field) : newString(field);
  };
  const root = newArray();
  for (const row of table.rows) {
    if (table.headers === null) {
      root.items.push(newArray(row.map((_, i) => cell(row, i))));
      continue;
    }
    const item = newObject();
    table.headers.forEach((name, i) => setMember(item, name, cell(row, i)));
    root.items.push(item);
  }
  return writeJSON(root, pretty ? '  ' : '');
}

// csvToJSON converts CSV text to JSON text, and returns the table it read.
export function csvToJSON(text, options = {}) {
  const table = readTable(text, options);
  return { output: tableJSON(table, options), table };
}

// flatten adds the scalars of v to the row, under the path that leads to them.
function flatten(path, v, add) {
  const join = (key) => (path === '' ? key : `${path}.${key}`);
  switch (v.kind) {
    case 'Object':
      if (v.members.length === 0 && path !== '') add(path, '{}');
      for (const m of v.members) flatten(join(m.key), m.value, add);
      break;
    case 'Array':
      if (v.items.length === 0) add(path, '[]');
      v.items.forEach((item, i) => flatten(join(String(i)), item, add));
      break;
    case 'Null': add(path, ''); break;
    case 'String': add(path, v.str); break;
    default: add(path, v.raw);
  }
}

// quoteField writes a field, in double quotes when it needs them.
function quoteField(s, delimiter) {
  if (s === '') return s;
  const needs = s.includes('"') || s.includes('\r') || s.includes('\n') || s.includes(delimiter)
    || s[0] === ' ' || s[0] === '\t' || s[s.length - 1] === ' ' || s[s.length - 1] === '\t';
  return needs ? `"${s.replaceAll('"', '""')}"` : s;
}

function describeKind(v) {
  switch (v.kind) {
    case 'Object': return 'an object';
    case 'Array': return 'an array';
    case 'String': return 'a string';
    case 'Number': return 'a number';
    case 'Boolean': return 'a boolean';
    default: return 'null';
  }
}

const itemKind = (v) => (v.kind === 'Object' ? 'object' : v.kind === 'Array' ? 'array' : 'value');

// jsonToCSV converts JSON text, an array, to CSV text. Objects become rows
// whose columns are the keys of all of them, in the order they first appear,
// with nested values flattened into dotted names. Arrays become rows of their
// own, and plain values rows of one field, named "value". It returns the text
// and the names of the columns when they were written as a row.
export function convertJSON(text, { delimiter = '', header = true } = {}) {
  if (delimiter === '') delimiter = ',';
  if (!isDelimiter(delimiter)) throw new ConvertError(`csvjson: "${delimiter}" is not a delimiter this tool writes`);
  let root;
  try {
    root = parseJSON(text);
  } catch (err) {
    if (err instanceof JsonSyntaxError) throw new ConvertError(err.detail, err.line, err.column);
    throw err;
  }
  if (root.kind !== 'Array') throw new ConvertError(`JSON to CSV needs an array at the top, one item for each row, but the input is ${describeKind(root)}`);
  if (root.items.length === 0) throw new ConvertError('There is nothing to convert: the array is empty');
  const first = itemKind(root.items[0]);
  root.items.forEach((item, i) => {
    if (itemKind(item) !== first) {
      throw new ConvertError(`Every item must be an object, or every item an array, or every item a plain value, but item ${i + 1} is ${describeKind(item)} and item 1 is ${describeKind(root.items[0])}`);
    }
  });

  const names = [];
  const column = new Map();
  const rows = [];
  for (const item of root.items) {
    const cells = new Map();
    const add = (key, cell) => {
      let i = column.get(key);
      if (i === undefined) {
        i = names.length;
        column.set(key, i);
        names.push(key);
      }
      cells.set(i, cell);
    };
    if (first === 'object') flatten('', item, add);
    else if (first === 'array') item.items.forEach((child, i) => flatten(String(i), child, add));
    else flatten('value', item, add);
    rows.push(cells);
    if (names.length > MAX_COLUMNS) throw new ConvertError(`The table would have more than ${MAX_COLUMNS} columns`);
  }

  const lines = [];
  const written = first !== 'array' && header;
  if (written) lines.push(`${names.map((name) => quoteField(name, delimiter)).join(delimiter)}\n`);
  for (const cells of rows) {
    const fields = [];
    for (let i = 0; i < names.length; i++) fields.push(quoteField(cells.get(i) ?? '', delimiter));
    lines.push(`${fields.join(delimiter)}\n`);
  }
  return { output: lines.join(''), headers: written ? names : null };
}

export const jsonToCSV = (text, options = {}) => convertJSON(text, options).output;

// --- The page ---------------------------------------------------------------------

const SAMPLES = {
  people: { mode: 'csv', delimiter: 'auto', text: 'id,name,email,age,active,city\n1,Ada Lovelace,ada@example.com,36,true,London\n2,Alan Turing,alan@example.com,41,true,Manchester\n3,Grace Hopper,grace@example.com,85,false,New York\n4,Linus Torvalds,,54,true,Portland\n' },
  european: { mode: 'csv', delimiter: 'auto', text: 'Artikel;Preis;Menge;Bio\nVollkornbrot;3,50;12;ja\nÄpfel (1 kg);2,99;40;ja\nKäse "Bergblick";7,80;8;nein\n' },
  quoted: { mode: 'csv', delimiter: 'auto', text: 'id,comment,quote\n1,"Hello, world","She said ""hi"""\n2,"Two\nlines",plain\n3,007,"  padded  "\n' },
  nested: { mode: 'json', delimiter: 'auto', text: '[\n  { "id": 1, "user": { "name": "Ada", "email": "ada@example.com" }, "tags": ["math", "code"], "score": 9.5 },\n  { "id": 2, "user": { "name": "Alan" }, "tags": ["ops"], "score": null, "admin": true }\n]\n' },
};

const PREVIEW_ROWS = 100;
const MAX_FILE = 20 * 1024 * 1024;

const plural = (n, one, many) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;

export function init(lu) {
  const { $, el } = lu;

  const mode = $('#cj-mode');
  const delimiterSelect = $('#cj-delimiter');
  const header = $('#cj-header');
  const infer = $('#cj-infer');
  const pretty = $('#cj-pretty');
  const input = $('#cj-input');
  const output = $('#cj-output');
  const inputSize = $('#cj-input-size');
  const outputSize = $('#cj-output-size');
  const status = $('#cj-status');
  const summary = $('#cj-summary');
  const preview = $('#cj-preview');
  const previewHead = $('#cj-preview-head');
  const previewBody = $('#cj-preview-body');
  const previewNote = $('#cj-preview-note');
  const download = $('#cj-download');
  const swap = $('#cj-swap');
  const fileInput = $('#cj-file');
  let fileName = '';

  const size = (text) => `${plural(text === '' ? 0 : text.split('\n').length, 'line', 'lines')} · ${lu.formatBytes(new TextEncoder().encode(text).length)}`;

  // The delimiter the person chose, or '' to detect it.
  const chosenDelimiter = () => {
    const found = DELIMITERS.find((d) => d.id === delimiterSelect.value);
    return found ? found.char : '';
  };

  const showPreview = (table) => {
    if (!table) {
      preview.hidden = true;
      return;
    }
    const names = table.headers ?? Array.from({ length: columnCount(table) }, (_, i) => `${i + 1}`);
    previewHead.replaceChildren(el('tr', {}, ...names.map((name) => el('th', { scope: 'col', text: name }))));
    const shown = table.rows.slice(0, PREVIEW_ROWS);
    previewBody.replaceChildren(...shown.map((row) => el('tr', {}, ...names.map((_, i) => el('td', { class: 'mono', text: row[i] ?? '' })))));
    previewNote.textContent = table.rows.length > shown.length
      ? `Showing the first ${plural(shown.length, 'row', 'rows')} of ${table.rows.length.toLocaleString('en-US')}.`
      : '';
    previewNote.hidden = previewNote.textContent === '';
    preview.hidden = false;
  };

  const showResult = (text, info, table) => {
    output.value = text;
    outputSize.textContent = text === '' ? '' : size(text);
    download.disabled = text === '';
    swap.disabled = text === '';
    summary.textContent = info;
    summary.hidden = info === '';
    showPreview(table);
  };

  const update = () => {
    const text = input.value;
    inputSize.textContent = size(text);
    if (text.trim() === '') {
      showResult('', '', null);
      lu.setStatus(status);
      return;
    }
    try {
      if (mode.value === 'csv') {
        const { output: json, table } = csvToJSON(text, { delimiter: chosenDelimiter(), header: header.checked, infer: infer.checked, pretty: pretty.checked });
        const name = DELIMITERS.find((d) => d.char === table.delimiter).label.replace(/ \(.*/, '').toLowerCase();
        showResult(json, `${plural(table.rows.length, 'row', 'rows')} · ${plural(columnCount(table), 'column', 'columns')} · delimiter: ${name}`, table);
      } else {
        const delimiter = chosenDelimiter() || ',';
        const { output: csv, headers } = convertJSON(text, { delimiter, header: header.checked });
        const rows = parseCSV(csv, delimiter);
        const table = { delimiter, headers, rows: headers ? rows.slice(1) : rows };
        showResult(csv, `${plural(table.rows.length, 'row', 'rows')} · ${plural(columnCount(table), 'column', 'columns')}`, table);
      }
      lu.setStatus(status);
    } catch (err) {
      showResult('', '', null);
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  };

  // Things that only apply to one direction are greyed out in the other.
  const syncControls = () => {
    const toJSON = mode.value === 'csv';
    infer.disabled = !toJSON;
    pretty.disabled = !toJSON;
    delimiterSelect.options[0].text = toJSON ? 'Auto-detect' : 'Auto (comma)';
    header.closest('label').lastElementChild.textContent = toJSON ? 'First row is the header' : 'Write a header row';
  };

  const load = (key) => {
    const sample = SAMPLES[key];
    mode.value = sample.mode;
    delimiterSelect.value = sample.delimiter;
    input.value = sample.text;
    syncControls();
    update();
  };

  for (const control of [mode, delimiterSelect, header, infer, pretty]) {
    control.addEventListener('change', () => {
      syncControls();
      update();
    });
  }
  input.addEventListener('input', update);
  for (const button of lu.$$('[data-sample]')) button.addEventListener('click', () => load(button.dataset.sample));
  $('#cj-clear').addEventListener('click', () => {
    input.value = '';
    fileName = '';
    update();
    input.focus();
  });
  swap.addEventListener('click', () => {
    if (output.value === '') return;
    input.value = output.value;
    mode.value = mode.value === 'csv' ? 'json' : 'csv';
    syncControls();
    update();
  });
  $('#cj-upload').addEventListener('click', () => fileInput.click());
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
      mode.value = /\.json$/i.test(file.name) ? 'json' : 'csv';
      if (/\.tsv$/i.test(file.name)) delimiterSelect.value = 'tab';
      syncControls();
      update();
    } catch (err) {
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  });
  download.addEventListener('click', () => {
    const base = fileName || 'data';
    if (mode.value === 'csv') {
      lu.triggerDownload(`${base}.json`, output.value, 'application/json');
    } else {
      const tab = chosenDelimiter() === '\t';
      lu.triggerDownload(`${base}.${tab ? 'tsv' : 'csv'}`, output.value, tab ? 'text/tab-separated-values' : 'text/csv');
    }
  });

  syncControls();
  update();
}

export const mcp = {
  to_json: ({ text, delimiter = '', header = true, infer = false, pretty = true } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    const delim = delimiter === '\\t' ? '\t' : delimiter;
    const res = csvToJSON(text, { delimiter: delim, header: Boolean(header), infer: Boolean(infer), pretty: Boolean(pretty) });
    return { json: res.output, delimiter: detectDelimiter(text), columns: res.table.headers.length };
  },
  from_json: ({ text, delimiter = '', header = true } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    const delim = delimiter === '\\t' ? '\t' : delimiter;
    return { csv: jsonToCSV(text, { delimiter: delim, header: Boolean(header) }) };
  },
};
