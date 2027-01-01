// Spreadsheet Converter.
//
// This is the browser twin of the Go package pkg/tools/sheetconv, which sits
// on pkg/tools/ooxml: the same reading of XLSX, ODS, CSV, TSV and JSON, the
// same limits against zip bombs and repeat counts, the same writers, and the
// same messages. The tests feed both the same files and hold every answer of
// one to the other.

// --- Inflate -----------------------------------------------------------------------
//
// Synchronous RFC 1951 inflate, the twin of compress/flate, with a hard limit on
// the output so that a zip bomb cannot fill the memory.

const LEN_BASE = [3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258];
const LEN_EXTRA = [0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0];
const DIST_BASE = [1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577];
const DIST_EXTRA = [0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13];
const CL_ORDER = [16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15];

function buildHuffTable(lengths) {
  const maxBits = 15;
  const counts = new Int32Array(maxBits + 1);
  let maxLen = 0;
  for (let i = 0; i < lengths.length; i++) {
    const l = lengths[i];
    if (l > 0) {
      counts[l]++;
      if (l > maxLen) maxLen = l;
    }
  }
  const offsets = new Int32Array(maxBits + 1);
  let sum = 0;
  for (let b = 1; b <= maxBits; b++) {
    offsets[b] = sum;
    sum += counts[b];
  }
  const syms = new Int32Array(sum);
  for (let i = 0; i < lengths.length; i++) {
    const l = lengths[i];
    if (l > 0) syms[offsets[l]++] = i;
  }
  return { counts, syms, maxLen };
}

const FIXED_LIT = (() => {
  const lens = new Uint8Array(288);
  lens.fill(8, 0, 144);
  lens.fill(9, 144, 256);
  lens.fill(7, 256, 280);
  lens.fill(8, 280, 288);
  return buildHuffTable(lens);
})();

const FIXED_DIST = (() => {
  const lens = new Uint8Array(32);
  lens.fill(5);
  return buildHuffTable(lens);
})();

function inflateRaw(src, startOffset, limit) {
  let bytePos = startOffset;
  let bitBuf = 0;
  let bitCount = 0;

  const readBits = (n) => {
    while (bitCount < n) {
      if (bytePos >= src.length) throw new Error('Truncated deflate stream.');
      bitBuf |= src[bytePos++] << bitCount;
      bitCount += 8;
    }
    const val = bitBuf & ((1 << n) - 1);
    bitBuf >>>= n;
    bitCount -= n;
    return val;
  };

  const decodeSym = (tbl) => {
    let code = 0;
    let first = 0;
    let index = 0;
    for (let len = 1; len <= tbl.maxLen; len++) {
      code |= readBits(1);
      const count = tbl.counts[len];
      if (code - count < first) return tbl.syms[index + (code - first)];
      index += count;
      first = (first + count) << 1;
      code <<= 1;
    }
    throw new Error('Invalid Huffman code in deflate stream.');
  };

  let out = new Uint8Array(1024);
  let outLen = 0;
  const ensure = (extra) => {
    if (outLen + extra > limit) throw new LimitError('Decompressed stream exceeds size limit.');
    if (outLen + extra <= out.length) return;
    let cap = out.length;
    while (cap < outLen + extra) cap = Math.min(limit, cap * 2);
    const next = new Uint8Array(cap);
    next.set(out.subarray(0, outLen));
    out = next;
  };

  let bfinal = 0;
  while (!bfinal) {
    bfinal = readBits(1);
    const btype = readBits(2);
    if (btype === 0) {
      bitBuf = 0;
      bitCount = 0;
      if (bytePos + 4 > src.length) throw new Error('Truncated stored deflate block.');
      const len = src[bytePos] | (src[bytePos + 1] << 8);
      const nlen = src[bytePos + 2] | (src[bytePos + 3] << 8);
      bytePos += 4;
      if ((len ^ 0xFFFF) !== nlen || bytePos + len > src.length) throw new Error('Corrupted stored deflate block.');
      ensure(len);
      out.set(src.subarray(bytePos, bytePos + len), outLen);
      outLen += len;
      bytePos += len;
    } else if (btype === 1 || btype === 2) {
      let litTbl = FIXED_LIT;
      let distTbl = FIXED_DIST;
      if (btype === 2) {
        const hlit = readBits(5) + 257;
        const hdist = readBits(5) + 1;
        const hclen = readBits(4) + 4;
        const clLens = new Uint8Array(19);
        for (let i = 0; i < hclen; i++) clLens[CL_ORDER[i]] = readBits(3);
        const clTbl = buildHuffTable(clLens);
        const total = hlit + hdist;
        const lens = new Uint8Array(total);
        let idx = 0;
        while (idx < total) {
          const sym = decodeSym(clTbl);
          if (sym < 16) {
            lens[idx++] = sym;
          } else if (sym === 16) {
            if (idx === 0) throw new Error('Invalid deflate repeat code.');
            const rep = readBits(2) + 3;
            const prev = lens[idx - 1];
            for (let r = 0; r < rep && idx < total; r++) lens[idx++] = prev;
          } else if (sym === 17) {
            const rep = readBits(3) + 3;
            for (let r = 0; r < rep && idx < total; r++) lens[idx++] = 0;
          } else if (sym === 18) {
            const rep = readBits(7) + 11;
            for (let r = 0; r < rep && idx < total; r++) lens[idx++] = 0;
          } else {
            throw new Error('Invalid code length symbol.');
          }
        }
        litTbl = buildHuffTable(lens.subarray(0, hlit));
        distTbl = buildHuffTable(lens.subarray(hlit, total));
      }

      while (true) {
        const sym = decodeSym(litTbl);
        if (sym < 256) {
          ensure(1);
          out[outLen++] = sym;
        } else if (sym === 256) {
          break;
        } else {
          const lenIdx = sym - 257;
          if (lenIdx < 0 || lenIdx >= LEN_BASE.length) throw new Error('Invalid deflate length code.');
          const length = LEN_BASE[lenIdx] + readBits(LEN_EXTRA[lenIdx]);
          const distSym = decodeSym(distTbl);
          if (distSym >= DIST_BASE.length) throw new Error('Invalid deflate distance code.');
          const dist = DIST_BASE[distSym] + readBits(DIST_EXTRA[distSym]);
          if (dist > outLen) throw new Error('Invalid deflate back-reference.');
          ensure(length);
          for (let i = 0; i < length; i++) {
            out[outLen] = out[outLen - dist];
            outLen++;
          }
        }
      }
    } else {
      throw new Error('Invalid deflate block type.');
    }
  }
  return out.subarray(0, outLen);
}

// --- JSON and CSV ------------------------------------------------------------------
//
// The same reading of JSON and CSV as the CSV and JSON Converter.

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

// --- ZIP and XML (the twin of pkg/tools/ooxml) ---------------------------------------

class LimitError extends Error {}

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c >>> 0;
  }
  return table;
})();

function crc32(data) {
  let c = 0xffffffff;
  for (let i = 0; i < data.length; i++) c = CRC_TABLE[(c ^ data[i]) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

const mib = (n) => `${Math.floor(n / 1048576)} MiB`;
const BOMB_FLOOR = 1 << 20;

const ERR_NOT_ZIP = 'this is not a ZIP-based document: the file is damaged or in another format';
const ERR_LEGACY = 'this file is in a legacy binary format or is password-protected, so it cannot be read';
const ERR_ENCRYPTED = 'this document is password-protected: an entry of the package is encrypted';
const ERR_ZIP64 = 'ZIP64 packages are not supported';
const ERR_DOCTYPE = 'the XML declares a DOCTYPE or an entity, which is refused';

const utf8 = new TextDecoder('utf-8');
const utf8Encoder = new TextEncoder();

class Package {
  // lim: { maxArchive, maxEntries, maxEntry, maxTotal, maxRatio }
  constructor(data, lim) {
    if (data.length > lim.maxArchive) throw new Error(`the file is ${mib(data.length)}; the limit is ${mib(lim.maxArchive)}`);
    if (data.length >= 8 && [0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1].every((b, i) => data[i] === b)) throw new Error(ERR_LEGACY);
    const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
    let end = -1;
    const lo = Math.max(data.length - (22 + 65535), 0);
    for (let i = data.length - 22; i >= lo; i--) {
      if (view.getUint32(i, true) === 0x06054b50 && i + 22 + view.getUint16(i + 20, true) <= data.length) {
        end = i;
        break;
      }
    }
    if (end < 0) throw new Error(ERR_NOT_ZIP);
    const count = view.getUint16(end + 10, true);
    const size = view.getUint32(end + 12, true);
    const offset = view.getUint32(end + 16, true);
    if (count === 0xffff || size === 0xffffffff || offset === 0xffffffff) throw new Error(ERR_ZIP64);
    if (count > lim.maxEntries) throw new Error(`the package lists ${count} entries; the limit is ${lim.maxEntries}`);
    if (offset + size > end) throw new Error(ERR_NOT_ZIP);
    this.data = data;
    this.view = view;
    this.lim = lim;
    this.entries = new Map();
    this.total = 0;
    let pos = offset;
    for (let i = 0; i < count; i++) {
      if (pos + 46 > data.length || view.getUint32(pos, true) !== 0x02014b50) throw new Error(ERR_NOT_ZIP);
      const n = view.getUint16(pos + 28, true);
      const m = view.getUint16(pos + 30, true);
      const k = view.getUint16(pos + 32, true);
      if (pos + 46 + n + m + k > data.length) throw new Error(ERR_NOT_ZIP);
      const e = {
        name: utf8.decode(data.subarray(pos + 46, pos + 46 + n)).replaceAll('\\', '/'),
        flags: view.getUint16(pos + 8, true),
        method: view.getUint16(pos + 10, true),
        crc: view.getUint32(pos + 16, true),
        csize: view.getUint32(pos + 20, true),
        usize: view.getUint32(pos + 24, true),
        offset: view.getUint32(pos + 42, true),
      };
      if (e.csize === 0xffffffff || e.usize === 0xffffffff || e.offset === 0xffffffff) throw new Error(ERR_ZIP64);
      if (!this.entries.has(e.name)) this.entries.set(e.name, e);
      pos += 46 + n + m + k;
    }
  }

  get names() {
    return Array.from(this.entries.keys());
  }

  has(name) {
    return this.entries.has(name);
  }

  // read unpacks one entry. It returns null when there is no such entry.
  read(name) {
    const e = this.entries.get(name);
    if (!e) return null;
    if (e.flags & 1) throw new Error(ERR_ENCRYPTED);
    if (e.method !== 0 && e.method !== 8) throw new Error(`the package entry "${name}" uses compression method ${e.method}, which is not supported`);
    const { usize, csize } = e;
    const lim = this.lim;
    if (usize > lim.maxEntry) throw new Error(`the package entry "${name}" unpacks to more than ${mib(lim.maxEntry)}; refusing to read it`);
    if (usize > BOMB_FLOOR && usize > Math.max(csize, 1) * lim.maxRatio) {
      throw new Error(`the package entry "${name}" unpacks to more than ${lim.maxRatio} times its size; refusing to read it (possible zip bomb)`);
    }
    if (this.total + usize > lim.maxTotal) throw new Error(`the package unpacks to more than ${mib(lim.maxTotal)}; refusing to read it (possible zip bomb)`);
    const damaged = new Error(`the package entry "${name}" is damaged`);
    const at = e.offset;
    if (at + 30 > this.data.length || this.view.getUint32(at, true) !== 0x04034b50) throw damaged;
    const start = at + 30 + this.view.getUint16(at + 26, true) + this.view.getUint16(at + 28, true);
    if (start + csize > this.data.length) throw damaged;
    const raw = this.data.subarray(start, start + csize);
    let out;
    if (e.method === 0) {
      if (usize !== csize) throw damaged;
      out = raw;
    } else {
      try {
        out = inflateRaw(raw, 0, usize);
      } catch {
        throw damaged;
      }
      if (out.length !== usize) throw damaged;
    }
    if (crc32(out) !== e.crc) throw damaged;
    this.total += usize;
    return out;
  }
}

// deflate compresses with the browser's own codec, or returns null where there
// is none.
async function deflate(data) {
  if (typeof CompressionStream === 'undefined') return null;
  const stream = new Blob([data]).stream().pipeThrough(new CompressionStream('deflate-raw'));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

// writeZip makes a ZIP file the way pkg/tools/ooxml.Write does. Without store
// the entries are deflated, where the browser can.
async function writeZip(files, store) {
  const parts = [];
  const central = [];
  let size = 0;
  const u16 = (n) => [n & 0xff, (n >>> 8) & 0xff];
  const u32 = (n) => [n & 0xff, (n >>> 8) & 0xff, (n >>> 16) & 0xff, (n >>> 24) & 0xff];
  const push = (list, ...chunks) => {
    for (const chunk of chunks) list.push(Uint8Array.from(chunk));
  };
  for (const f of files) {
    let data = f.data;
    let method = 0;
    if (!store && !f.store && data.length > 0) {
      const z = await deflate(data);
      if (z && z.length < data.length) {
        data = z;
        method = 8;
      }
    }
    const name = utf8Encoder.encode(f.name);
    const header = [...u16(20), ...u16(0), ...u16(method), ...u16(0), ...u16(0x21), ...u32(crc32(f.data)), ...u32(data.length), ...u32(f.data.length), ...u16(name.length), ...u16(0)];
    const offset = size;
    push(parts, u32(0x04034b50), header);
    parts.push(name, data);
    size += 30 + name.length + data.length;
    push(central, u32(0x02014b50), u16(20), header, new Array(6).fill(0), u32(0), u32(offset));
    central.push(name);
  }
  if (files.length > 0xfffe || size > 2 ** 31) throw new Error('the package is too large to write');
  const dirSize = central.reduce((n, c) => n + c.length, 0);
  push(central, u32(0x06054b50), [0, 0, 0, 0], u16(files.length), u16(files.length), u32(dirSize), u32(size), [0, 0]);
  const all = [...parts, ...central];
  const out = new Uint8Array(all.reduce((n, c) => n + c.length, 0));
  let at = 0;
  for (const c of all) {
    out.set(c, at);
    at += c.length;
  }
  return out;
}

const MALFORMED = 'the XML is not well formed';
const isSpace = (c) => c === ' ' || c === '\t' || c === '\n' || c === '\r';
const localName = (name) => name.slice(name.lastIndexOf(':') + 1);

function unescapeXML(s) {
  if (!s.includes('&')) return s;
  let out = '';
  for (;;) {
    const i = s.indexOf('&');
    if (i < 0) return out + s;
    out += s.slice(0, i);
    s = s.slice(i);
    const end = s.indexOf(';');
    if (end < 0 || end > 12) throw new Error(`${MALFORMED}: an & is not an entity`);
    const ref = s.slice(1, end);
    s = s.slice(end + 1);
    switch (ref) {
      case 'amp': out += '&'; break;
      case 'lt': out += '<'; break;
      case 'gt': out += '>'; break;
      case 'quot': out += '"'; break;
      case 'apos': out += "'"; break;
      default: {
        if (ref.length < 2 || ref[0] !== '#') throw new Error(`${MALFORMED}: &${ref}; is not a known entity`);
        const hex = ref[1] === 'x';
        const digits = hex ? ref.slice(2) : ref.slice(1);
        if (!(hex ? /^[0-9a-fA-F]+$/ : /^[0-9]+$/).test(digits)) throw new Error(`${MALFORMED}: &${ref}; is not a character`);
        const n = parseInt(digits, hex ? 16 : 10);
        if (n > 0xffffffff) throw new Error(`${MALFORMED}: &${ref}; is not a character`);
        out += n === 0 || n > 0x10ffff || (n >= 0xd800 && n <= 0xdfff) ? '\ufffd' : String.fromCodePoint(n);
      }
    }
  }
}

// XMLScanner reads XML as tokens: { kind: 'start', name, attrs }, { kind:
// 'end', name } and { kind: 'text', text }. Namespace prefixes are dropped.
class XMLScanner {
  constructor(data, maxDepth) {
    this.s = typeof data === 'string' ? data : utf8.decode(data);
    this.pos = 0;
    this.maxDepth = maxDepth;
    this.stack = [];
    this.pending = null;
    this.rootDone = false;
  }

  // next returns the next token, or null at the end of the document.
  next() {
    const s = this.s;
    for (;;) {
      if (this.pending !== null) {
        const name = this.pending;
        this.pending = null;
        return { kind: 'end', name: localName(name) };
      }
      if (this.pos >= s.length) {
        if (this.stack.length > 0) throw new Error(`${MALFORMED}: the document ends inside <${this.stack[this.stack.length - 1]}>`);
        return null;
      }
      if (s[this.pos] !== '<') {
        let end = s.indexOf('<', this.pos);
        if (end < 0) end = s.length;
        const raw = s.slice(this.pos, end);
        this.pos = end;
        if (this.stack.length === 0) {
          if (/[^ \t\r\n]/.test(raw)) throw new Error(`${MALFORMED}: text outside the root element`);
          continue;
        }
        return { kind: 'text', text: unescapeXML(raw) };
      }
      if (s.startsWith('<!--', this.pos)) {
        const end = s.indexOf('-->', this.pos + 4);
        if (end < 0) throw new Error(`${MALFORMED}: a comment is never closed`);
        this.pos = end + 3;
      } else if (s.startsWith('<![CDATA[', this.pos)) {
        const end = s.indexOf(']]>', this.pos + 9);
        if (end < 0 || this.stack.length === 0) throw new Error(`${MALFORMED}: a CDATA section is misplaced or never closed`);
        const text = s.slice(this.pos + 9, end);
        this.pos = end + 3;
        return { kind: 'text', text };
      } else if (s.startsWith('<!', this.pos)) {
        throw new Error(ERR_DOCTYPE);
      } else if (s.startsWith('<?', this.pos)) {
        const end = s.indexOf('?>', this.pos);
        if (end < 0) throw new Error(`${MALFORMED}: a processing instruction is never closed`);
        this.pos = end + 2;
      } else if (s.startsWith('</', this.pos)) {
        const end = s.indexOf('>', this.pos);
        if (end < 0) throw new Error(`${MALFORMED}: an end tag is never closed`);
        const name = s.slice(this.pos + 2, end).replace(/[ \t\r\n]+$/, '');
        if (this.stack.length === 0 || this.stack[this.stack.length - 1] !== name) throw new Error(`${MALFORMED}: </${name}> closes nothing that is open`);
        this.stack.pop();
        this.rootDone = this.rootDone || this.stack.length === 0;
        this.pos = end + 1;
        return { kind: 'end', name: localName(name) };
      } else {
        return this.startTag();
      }
    }
  }

  startTag() {
    const rest = this.s;
    const base = this.pos;
    let i = base + 1;
    while (i < rest.length && !isSpace(rest[i]) && rest[i] !== '/' && rest[i] !== '>') i++;
    const name = rest.slice(base + 1, i);
    if (name === '') throw new Error(`${MALFORMED}: an element has no name`);
    const tok = { kind: 'start', name: localName(name), attrs: [] };
    for (;;) {
      while (i < rest.length && isSpace(rest[i])) i++;
      if (i >= rest.length) throw new Error(`${MALFORMED}: the tag <${name} is never closed`);
      if (rest[i] === '>' || rest[i] === '/') break;
      let j = i;
      while (j < rest.length && !isSpace(rest[j]) && rest[j] !== '=' && rest[j] !== '>' && rest[j] !== '/') j++;
      const attr = rest.slice(i, j);
      while (j < rest.length && isSpace(rest[j])) j++;
      if (attr === '' || j >= rest.length || rest[j] !== '=') throw new Error(`${MALFORMED}: an attribute of <${name} has no value`);
      j++;
      while (j < rest.length && isSpace(rest[j])) j++;
      if (j >= rest.length || (rest[j] !== '"' && rest[j] !== "'")) throw new Error(`${MALFORMED}: the value of an attribute of <${name} is not quoted`);
      const end = rest.indexOf(rest[j], j + 1);
      if (end < 0) throw new Error(`${MALFORMED}: the value of an attribute of <${name} is never closed`);
      tok.attrs.push({ name: localName(attr), value: unescapeXML(rest.slice(j + 1, end)) });
      i = end + 1;
    }
    let selfClosing = false;
    if (rest[i] === '/') {
      if (rest[i + 1] !== '>') throw new Error(`${MALFORMED}: the tag <${name} ends badly`);
      selfClosing = true;
      i++;
    }
    this.pos = i + 1;
    if (this.stack.length === 0 && this.rootDone) throw new Error(`${MALFORMED}: more than one root element`);
    if (this.stack.length + 1 > this.maxDepth) throw new Error(`the XML is nested more than ${this.maxDepth} levels deep`);
    if (selfClosing) {
      this.pending = name;
      if (this.stack.length === 0) this.rootDone = true;
    } else {
      this.stack.push(name);
    }
    return tok;
  }
}

const attrOf = (tok, name) => {
  for (const a of tok.attrs) if (a.name === name) return a.value;
  return '';
};

// escapeXML writes text for an XML text node or a double-quoted attribute.
// Characters that XML 1.0 cannot carry are dropped.
function escapeXML(s) {
  let out = '';
  for (const ch of s) {
    const r = ch.codePointAt(0);
    if (ch === '&') out += '&amp;';
    else if (ch === '<') out += '&lt;';
    else if (ch === '>') out += '&gt;';
    else if (ch === '"') out += '&quot;';
    else if (r === 9 || r === 10 || r === 13 || (r >= 0x20 && r !== 0xfffe && r !== 0xffff)) out += ch;
  }
  return out;
}

// --- The engine (the twin of pkg/tools/sheetconv) ------------------------------------

export const MAX_INPUT = 64 * 1024 * 1024;
export const MAX_SHEETS = 256;
export const MAX_ROWS = 1_048_576;
export const MAX_COLS = 16_384;
export const MAX_CELLS = 1_000_000;
export const MAX_AREA = 16_000_000;
export const MAX_STRINGS = 2_000_000;
export const MAX_XML_DEPTH = 64;
export const MAX_REPEAT = MAX_ROWS;
// The longest text of one cell, and the most text all cells hold together, in
// UTF-16 code units: shared and repeated cells count each time they are used.
export const MAX_CELL_CHARS = 64 * 1024;
export const MAX_TOTAL_CHARS = 16 * 1024 * 1024;

export const LIMITS = { maxArchive: MAX_INPUT, maxEntries: 4000, maxEntry: 96 * 1024 * 1024, maxTotal: 256 * 1024 * 1024, maxRatio: 200 };

export const EMPTY = 0;
export const TEXT = 1;
export const NUMBER = 2;
export const BOOL = 3;
export const DATE = 4;

const E = Object.freeze({ kind: EMPTY, value: '' });
const cell = (kind, value) => ({ kind, value });

export const ERR_EMPTY = 'the spreadsheet is empty: it has no cells with data';
const ERR_NO_TEXT = 'the file is not valid UTF-8 text';
const ERR_NOT_BOOK = 'this ZIP file is not a spreadsheet: it has neither xl/workbook.xml nor an OpenDocument content.xml';
const ERR_NOT_ODS_SHEET = 'this OpenDocument file is not a spreadsheet';

const errCellChars = () => new Error(`a cell holds more than ${MAX_CELL_CHARS} characters of text`);
const errTotalChars = () => new Error(`the workbook holds more than ${MAX_TOTAL_CHARS} characters of cell text; the limit is ${MAX_TOTAL_CHARS}`);

// charge counts the text of a cell that is used `times` times, and refuses a
// cell that is too long and a workbook whose text is too much.
function charge(counter, c, times) {
  const l = c.value.length;
  if (l > MAX_CELL_CHARS) throw errCellChars();
  counter.chars += l * times;
  if (counter.chars > MAX_TOTAL_CHARS) throw errTotalChars();
}

// checkText refuses a workbook with a cell of too much text, or too much text in
// all its cells, so that no output can grow beyond what the input looks like.
export function checkText(wb) {
  const counter = { n: 0, chars: 0 };
  for (const sh of wb.sheets) {
    for (const row of sh.rows) {
      for (const c of row) if (c.kind !== EMPTY) charge(counter, c, 1);
    }
  }
}

const tooMany = (what, limit) => new Error(`the workbook has more than ${limit} ${what}; the limit is ${limit}`);

export const sheetWidth = (sheet) => sheet.rows.reduce((w, row) => Math.max(w, row.length), 0);
export const sheetCellCount = (sheet) => sheet.rows.reduce((n, row) => n + row.reduce((m, c) => m + (c.kind === EMPTY ? 0 : 1), 0), 0);

class Grid {
  constructor(counter) {
    this.rows = [];
    this.counter = counter;
  }

  put(row, col, c) {
    if (row >= MAX_ROWS || col >= MAX_COLS) throw new Error(`a cell lies beyond row ${MAX_ROWS} or column ${MAX_COLS}, the limits of a sheet`);
    if (c.kind === EMPTY) return;
    if (++this.counter.n > MAX_CELLS) throw tooMany('cells', MAX_CELLS);
    charge(this.counter, c, 1);
    while (this.rows.length <= row) this.rows.push([]);
    const r = this.rows[row];
    while (r.length <= col) r.push(E);
    r[col] = c;
  }

  finish() {
    const rows = this.rows;
    let width = 0;
    for (const r of rows) {
      let n = r.length;
      while (n > 0 && r[n - 1].kind === EMPTY) n--;
      r.length = n;
      width = Math.max(width, n);
    }
    while (rows.length > 0 && rows[rows.length - 1].length === 0) rows.pop();
    if (rows.length * width > MAX_AREA) {
      throw new Error(`the used range of a sheet is ${rows.length} rows by ${width} columns, more than the ${MAX_AREA} cells the converter handles`);
    }
    return rows;
  }
}

// --- Numbers and dates ---

const NUMERAL = /^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$/;
const JSON_NUM = /^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$/;
const ISO_DATE = /^([0-9]{4})-([0-9]{2})-([0-9]{2})(?:T([0-9]{2}):([0-9]{2}):([0-9]{2}))?$/;
const ISO_TIME = /^([0-9]{2}):([0-9]{2}):([0-9]{2})$/;
const ODS_DATE = /^([0-9]{4,})-([0-9]{2})-([0-9]{2})(?:T([0-9]{2}):([0-9]{2}):([0-9]{2})(?:\.[0-9]+)?(?:Z|[+-][0-9]{2}:[0-9]{2})?)?$/;
const ODS_TIME = /^PT([0-9]+)H([0-9]+)M([0-9]+)(?:\.[0-9]+)?S$/;

const int = (s) => (s === undefined || s === '' ? 0 : parseInt(s, 10));

export function isNumeral(s) {
  return NUMERAL.test(s) && Number.isFinite(Number(s));
}

function isPlainNumber(s) {
  if (!JSON_NUM.test(s)) return false;
  const e = s.search(/[eE]/);
  const mantissa = e >= 0 ? s.slice(0, e) : s;
  return (mantissa.match(/[0-9]/g) ?? []).length <= 15;
}

const divFloor = Math.floor;

function daysFromCivil(y, m, d) {
  if (m <= 2) y--;
  const era = divFloor(y / 400);
  const yoe = y - era * 400;
  const mp = (m + 9) % 12;
  const doy = divFloor((153 * mp + 2) / 5) + d - 1;
  const doe = yoe * 365 + divFloor(yoe / 4) - divFloor(yoe / 100) + doy;
  return era * 146097 + doe - 719468;
}

function civilFromDays(z) {
  z += 719468;
  const era = divFloor(z / 146097);
  const doe = z - era * 146097;
  const yoe = divFloor((doe - divFloor(doe / 1460) + divFloor(doe / 36524) - divFloor(doe / 146096)) / 365);
  let y = yoe + era * 400;
  const doy = doe - (365 * yoe + divFloor(yoe / 4) - divFloor(yoe / 100));
  const mp = divFloor((5 * doy + 2) / 153);
  const d = doy - divFloor((153 * mp + 2) / 5) + 1;
  let m = mp + 3;
  if (m > 12) m -= 12;
  if (m <= 2) y++;
  return [y, m, d];
}

function daysIn(y, m) {
  if (m === 2) return y % 4 === 0 && (y % 100 !== 0 || y % 400 === 0) ? 29 : 28;
  return [4, 6, 9, 11].includes(m) ? 30 : 31;
}

const validDate = (y, m, d, hh, mm, ss) => y >= 1 && m >= 1 && m <= 12 && d >= 1 && d <= daysIn(y, m) && hh < 24 && mm < 60 && ss < 60;

function isoValue(s) {
  let m = ISO_DATE.exec(s);
  if (m) return validDate(int(m[1]), int(m[2]), int(m[3]), int(m[4]), int(m[5]), int(m[6]));
  m = ISO_TIME.exec(s);
  return m !== null && int(m[1]) < 24 && int(m[2]) < 60 && int(m[3]) < 60;
}

const pad = (n, width) => String(n).padStart(width, '0');
const EXCEL_BASE = 25569;

export function serialToISO(serial, date1904) {
  if (!(serial >= 0) || serial >= 2958466) return null;
  const day = Math.floor(serial);
  let secs = Math.floor((serial - day) * 86400 + 0.5);
  let n = day;
  if (secs >= 86400) {
    n++;
    secs -= 86400;
  }
  const clock = `${pad(Math.floor(secs / 3600), 2)}:${pad(Math.floor((secs % 3600) / 60), 2)}:${pad(secs % 60, 2)}`;
  let ymd;
  if (date1904) ymd = civilFromDays(n + daysFromCivil(1904, 1, 1));
  else if (n === 0) return clock;
  else if (n === 60) ymd = [1900, 2, 29];
  else if (n < 60) ymd = civilFromDays(n + daysFromCivil(1899, 12, 31));
  else ymd = civilFromDays(n + daysFromCivil(1899, 12, 30));
  const date = `${pad(ymd[0], 4)}-${pad(ymd[1], 2)}-${pad(ymd[2], 2)}`;
  return secs === 0 ? date : `${date}T${clock}`;
}

const trimFloat = (f) => f.toFixed(10).replace(/0+$/, '').replace(/\.$/, '');

export function isoToSerial(s) {
  let m = ISO_TIME.exec(s);
  if (m) return { text: trimFloat((int(m[1]) * 3600 + int(m[2]) * 60 + int(m[3])) / 86400), style: 3 };
  m = ISO_DATE.exec(s);
  if (!m) return null;
  const days = daysFromCivil(int(m[1]), int(m[2]), int(m[3])) + EXCEL_BASE;
  if (days < 61 || days > 2958465) return null;
  if (m[4] === undefined) return { text: String(days), style: 1 };
  const secs = int(m[4]) * 3600 + int(m[5]) * 60 + int(m[6]);
  return { text: trimFloat(days + secs / 86400), style: 2 };
}

export function colName(i) {
  let out = '';
  for (i++; i > 0; i = Math.floor((i - 1) / 26)) out = String.fromCharCode(65 + ((i - 1) % 26)) + out;
  return out;
}

function cellRef(ref) {
  const m = /^([$A-Za-z]*)([$0-9]*)$/.exec(ref);
  if (!m) return null;
  const letters = m[1].replaceAll('$', '').toUpperCase();
  const digits = m[2].replaceAll('$', '');
  if (!/^[A-Z]{1,3}$/.test(letters) || !/^[0-9]{1,8}$/.test(digits)) return null;
  let col = 0;
  for (const c of letters) col = col * 26 + (c.charCodeAt(0) - 64);
  const row = Number(digits);
  if (row < 1) return null;
  return { row: row - 1, col: col - 1 };
}

const truncate = (s, n) => Array.from(s).slice(0, n).join('');

function cleanSheetName(s) {
  s = s.replace(/[[\]:*?/\\\u0000-\u001f]/g, '_');
  s = truncate(s, 31).replace(/^'+|'+$/g, '');
  return s.trim();
}

function normalizeNames(wb) {
  const seen = new Set();
  wb.sheets.forEach((sheet, i) => {
    let name = cleanSheetName(sheet.name);
    if (name === '') name = `Sheet${i + 1}`;
    for (let n = 2; seen.has(name.toLowerCase()); n++) {
      const suffix = ` (${n})`;
      name = truncate(cleanSheetName(sheet.name), 31 - suffix.length) + suffix;
    }
    seen.add(name.toLowerCase());
    sheet.name = name;
  });
}

export const workbookIsEmpty = (wb) => wb.sheets.every((s) => s.rows.length === 0);

// --- XLSX ---

const xmlPart = (pkg, name) => {
  const data = pkg.read(name);
  return data === null ? null : new XMLScanner(data, MAX_XML_DEPTH);
};

const badPart = (name, err) => new Error(`${name}: ${err.message}`);

function* tokens(sc, name) {
  for (;;) {
    let tok;
    try {
      tok = sc.next();
    } catch (err) {
      throw badPart(name, err);
    }
    if (tok === null) return;
    yield tok;
  }
}

function readSharedStrings(pkg) {
  const sc = xmlPart(pkg, 'xl/sharedStrings.xml');
  if (!sc) return [];
  const out = [];
  let cur = '';
  let inSI = false;
  let inT = false;
  let phonetic = 0;
  for (const tok of tokens(sc, 'xl/sharedStrings.xml')) {
    if (tok.kind === 'start') {
      if (tok.name === 'si') {
        if (out.length >= MAX_STRINGS) throw tooMany('shared strings', MAX_STRINGS);
        inSI = true;
        cur = '';
      } else if (tok.name === 'rPh') phonetic++;
      else if (tok.name === 't') inT = inSI && phonetic === 0;
    } else if (tok.kind === 'end') {
      if (tok.name === 'si') {
        out.push(cur);
        inSI = false;
      } else if (tok.name === 'rPh') phonetic--;
      else if (tok.name === 't') inT = false;
    } else if (inT) cur += tok.text;
  }
  return out;
}

const ELAPSED = /\[(?:h+|m+|s+)\]/i;
const QUOTED = /"[^"]*"/g;
const BRACKETED = /\[[^\]]*\]/g;
const ESCAPED = /\\[\s\S]|_[\s\S]|\*[\s\S]/g;
const DATE_CHARS = /[dmyhs]/i;

function isDateFormat(id, code, custom) {
  if (!custom) return (id >= 14 && id <= 22) || (id >= 27 && id <= 36) || (id >= 45 && id <= 47) || (id >= 50 && id <= 58);
  if (ELAPSED.test(code)) return true;
  return DATE_CHARS.test(code.replace(QUOTED, '').replace(ESCAPED, '').replace(BRACKETED, ''));
}

function readDateStyles(pkg) {
  const sc = xmlPart(pkg, 'xl/styles.xml');
  if (!sc) return [];
  const formats = new Map();
  const styles = [];
  let inXfs = false;
  for (const tok of tokens(sc, 'xl/styles.xml')) {
    if (tok.kind === 'start' && tok.name === 'numFmt') {
      const id = attrOf(tok, 'numFmtId');
      if (/^[+-]?[0-9]+$/.test(id)) formats.set(Number(id), attrOf(tok, 'formatCode'));
    } else if (tok.kind === 'start' && tok.name === 'cellXfs') inXfs = true;
    else if (tok.kind === 'end' && tok.name === 'cellXfs') inXfs = false;
    else if (tok.kind === 'start' && tok.name === 'xf' && inXfs) {
      if (styles.length >= MAX_STRINGS) throw tooMany('cell formats', MAX_STRINGS);
      const id = int(attrOf(tok, 'numFmtId'));
      styles.push(isDateFormat(id, formats.get(id) ?? '', formats.has(id)));
    }
  }
  return styles;
}

// goAtoi mirrors strconv.Atoi: an optional sign and digits, nothing else.
const goAtoi = (s) => (/^[+-]?[0-9]+$/.test(s) ? Number(s) : NaN);

function readWorksheet(pkg, name, shared, dateStyles, date1904, counter) {
  const sc = xmlPart(pkg, name);
  if (!sc) throw new Error(`the workbook lists a sheet whose file ${name} is missing`);
  const g = new Grid(counter);
  let rowNo = -1;
  let colNo = -1;
  let inCell = false;
  let inV = false;
  let inT = false;
  let inInline = false;
  let phonetic = 0;
  let typ = '';
  let style = -1;
  let v = '';
  let inline = '';
  let hasInline = false;
  let cellRow = 0;
  let cellCol = 0;
  const finish = () => {
    let c = E;
    const val = v.trim();
    switch (typ) {
      case 's': {
        const n = goAtoi(val);
        if (n >= 0 && n < shared.length && shared[n] !== '') c = cell(TEXT, shared[n]);
        break;
      }
      case 'inlineStr':
        if (inline.length > 0) c = cell(TEXT, inline);
        break;
      case 'str':
        if (v.length > 0) c = cell(TEXT, v);
        break;
      case 'b':
        if (val === '1') c = cell(BOOL, 'true');
        else if (val === '0') c = cell(BOOL, 'false');
        break;
      case 'e':
        if (val !== '') c = cell(TEXT, val);
        break;
      case 'd':
        if (isoValue(val)) c = cell(DATE, val);
        else if (val !== '') c = cell(TEXT, val);
        break;
      default:
        if (val === '') {
          if (hasInline && inline.length > 0) c = cell(TEXT, inline);
        } else if (isNumeral(val)) {
          c = cell(NUMBER, val);
          if (style >= 0 && style < dateStyles.length && dateStyles[style]) {
            const iso = serialToISO(Number(val), date1904);
            if (iso !== null) c = cell(DATE, iso);
          }
        } else {
          c = cell(TEXT, val);
        }
    }
    g.put(cellRow, cellCol, c);
  };
  for (const tok of tokens(sc, name)) {
    if (tok.kind === 'start') {
      switch (tok.name) {
        case 'row': {
          const n = goAtoi(attrOf(tok, 'r'));
          if (n >= 1) rowNo = n - 1;
          else rowNo++;
          colNo = -1;
          break;
        }
        case 'c': {
          inCell = true;
          hasInline = false;
          typ = attrOf(tok, 't');
          const s = goAtoi(attrOf(tok, 's'));
          style = Number.isNaN(s) ? -1 : s;
          const ref = attrOf(tok, 'r');
          if (ref !== '') {
            const at = cellRef(ref);
            if (!at) throw new Error(`${name}: "${ref}" is not a cell reference`);
            cellRow = at.row;
            cellCol = at.col;
            rowNo = at.row;
            colNo = at.col;
          } else {
            colNo++;
            cellRow = Math.max(rowNo, 0);
            cellCol = colNo;
          }
          v = '';
          inline = '';
          break;
        }
        case 'v': inV = inCell; break;
        case 'is':
          inInline = inCell;
          hasInline = true;
          break;
        case 'rPh': phonetic++; break;
        case 't': inT = inInline && phonetic === 0; break;
        default:
      }
    } else if (tok.kind === 'end') {
      switch (tok.name) {
        case 'c':
          if (inCell) finish();
          inCell = false;
          break;
        case 'v': inV = false; break;
        case 'is': inInline = false; break;
        case 'rPh': phonetic--; break;
        case 't': inT = false; break;
        default:
      }
    } else if (inV) v += tok.text;
    else if (inT) inline += tok.text;
  }
  return g.finish();
}

function readXLSX(pkg) {
  const refs = [];
  let date1904 = false;
  const sc = xmlPart(pkg, 'xl/workbook.xml');
  if (!sc) throw new Error(ERR_NOT_BOOK);
  for (const tok of tokens(sc, 'xl/workbook.xml')) {
    if (tok.kind !== 'start') continue;
    if (tok.name === 'workbookPr') date1904 = attrOf(tok, 'date1904') === '1' || attrOf(tok, 'date1904') === 'true';
    else if (tok.name === 'sheet') {
      if (refs.length >= MAX_SHEETS) throw tooMany('sheets', MAX_SHEETS);
      refs.push({ name: attrOf(tok, 'name'), rid: attrOf(tok, 'id') });
    }
  }
  if (refs.length === 0) throw new Error('the workbook has no sheets');

  const targets = new Map();
  const rels = xmlPart(pkg, 'xl/_rels/workbook.xml.rels');
  if (rels) {
    for (const tok of tokens(rels, 'xl/_rels/workbook.xml.rels')) {
      if (tok.kind === 'start' && tok.name === 'Relationship' && attrOf(tok, 'Type').endsWith('/worksheet')) {
        let target = attrOf(tok, 'Target');
        target = target.startsWith('/') ? cleanPath(target).replace(/^\//, '') : cleanPath(`xl/${target}`);
        targets.set(attrOf(tok, 'Id'), target);
      }
    }
  }
  const shared = readSharedStrings(pkg);
  const dateStyles = readDateStyles(pkg);
  const wb = { sheets: [] };
  const counter = { n: 0, chars: 0 };
  refs.forEach((ref, i) => {
    const target = targets.get(ref.rid) || `xl/worksheets/sheet${i + 1}.xml`;
    wb.sheets.push({ name: ref.name, rows: readWorksheet(pkg, target, shared, dateStyles, date1904, counter) });
  });
  normalizeNames(wb);
  if (workbookIsEmpty(wb)) throw new Error(ERR_EMPTY);
  return wb;
}

// cleanPath resolves . and .. the way path.Clean does.
function cleanPath(p) {
  const rooted = p.startsWith('/');
  const out = [];
  for (const part of p.split('/')) {
    if (part === '' || part === '.') continue;
    if (part === '..') {
      if (out.length > 0 && out[out.length - 1] !== '..') out.pop();
      else if (!rooted) out.push('..');
    } else out.push(part);
  }
  return (rooted ? '/' : '') + out.join('/') || (rooted ? '/' : '.');
}

// --- ODS ---

function repeatCount(tok, attr, limit) {
  const raw = attrOf(tok, attr);
  if (raw === '') return 1;
  const digits = raw.replace(/^0+/, '');
  if (!/^[0-9]*$/.test(raw) || digits === '') throw new Error(`${attr}="${raw}" is not a repeat count`);
  if (digits.length > 9 || Number(digits) > limit) throw new Error(`the repeat count ${digits} of ${attr} is beyond the limit of ${limit}`);
  return Number(digits);
}

function odsDateValue(s) {
  const m = ODS_DATE.exec(s);
  if (!m || m[1].length !== 4 || !validDate(int(m[1]), int(m[2]), int(m[3]), int(m[4]), int(m[5]), int(m[6]))) return null;
  return `${m[1]}-${m[2]}-${m[3]}${m[4] === undefined ? '' : `T${m[4]}:${m[5]}:${m[6]}`}`;
}

function odsTimeValue(s) {
  const m = ODS_TIME.exec(s);
  return m ? `${pad(int(m[1]), 2)}:${pad(int(m[2]), 2)}:${pad(int(m[3]), 2)}` : null;
}

function readODS(pkg) {
  const mime = pkg.read('mimetype');
  if (mime !== null && !utf8.decode(mime).trim().startsWith('application/vnd.oasis.opendocument.spreadsheet')) throw new Error(ERR_NOT_ODS_SHEET);
  const sc = xmlPart(pkg, 'content.xml');
  if (!sc) throw new Error(ERR_NOT_BOOK);

  const wb = { sheets: [] };
  const counter = { n: 0, chars: 0 };
  let g = new Grid(counter);
  let tableDepth = 0;
  let sheetName = '';
  let sawSheet = false;
  let rowPos = 0;
  let inRow = false;
  let row = [];
  let rowRepeat = 1;
  let colPos = 0;
  let inCell = 0;
  let inP = 0;
  let skip = 0;
  let cellRepeat = 1;
  let cellText = '';
  let paragraphs = 0;
  let valueType = '';
  let valueAttr = '';

  const endCell = () => {
    let c = E;
    let text = cellText;
    switch (valueType) {
      case 'float':
      case 'percentage':
      case 'currency':
        if (isNumeral(valueAttr)) c = cell(NUMBER, valueAttr);
        else if (text !== '') c = cell(TEXT, text);
        break;
      case 'boolean':
        if (valueAttr === 'true' || valueAttr === 'false') c = cell(BOOL, valueAttr);
        break;
      case 'date': {
        const iso = odsDateValue(valueAttr);
        if (iso !== null) c = cell(DATE, iso);
        else if (valueAttr !== '') c = cell(TEXT, valueAttr);
        break;
      }
      case 'time': {
        const t = odsTimeValue(valueAttr);
        if (t !== null) c = cell(DATE, t);
        else if (valueAttr !== '') c = cell(TEXT, valueAttr);
        break;
      }
      default:
        if (valueType === 'string' && valueAttr !== '' && text === '') text = valueAttr;
        if (text !== '') c = cell(TEXT, text);
    }
    if (c.kind === EMPTY) {
      colPos += cellRepeat;
      return;
    }
    if (colPos + cellRepeat > MAX_COLS) throw new Error(`a row has more than ${MAX_COLS} columns, the limit of a sheet`);
    if (counter.n + cellRepeat > MAX_CELLS) throw tooMany('cells', MAX_CELLS);
    charge(counter, c, cellRepeat);
    for (let i = 0; i < cellRepeat; i++) {
      while (row.length < colPos) row.push(E);
      row[colPos] = c;
      colPos++;
    }
    counter.n += cellRepeat;
  };

  const endRow = () => {
    const nonEmpty = row.some((c) => c.kind !== EMPTY);
    if (!nonEmpty) {
      rowPos += rowRepeat;
      if (rowPos > MAX_ROWS) throw new Error(`a sheet has more than ${MAX_ROWS} rows`);
      return;
    }
    if (rowPos + rowRepeat > MAX_ROWS) throw new Error(`a sheet has more than ${MAX_ROWS} rows`);
    if (rowRepeat > 1) {
      if (counter.n + (rowRepeat - 1) * row.length > MAX_CELLS) throw tooMany('cells', MAX_CELLS);
      for (const c of row) {
        if (c.kind === EMPTY) continue;
        counter.n += rowRepeat - 1;
        charge(counter, c, rowRepeat - 1);
      }
    }
    while (g.rows.length < rowPos) g.rows.push([]);
    for (let i = 0; i < rowRepeat; i++) g.rows.push(row);
    rowPos += rowRepeat;
  };

  for (const tok of tokens(sc, 'content.xml')) {
    if (tok.kind === 'start' && tok.name === 'spreadsheet') sawSheet = true;
    if (tok.kind === 'start') {
      switch (tok.name) {
        case 'table':
          if (tableDepth === 0) {
            if (wb.sheets.length >= MAX_SHEETS) throw tooMany('sheets', MAX_SHEETS);
            sheetName = attrOf(tok, 'name');
            g = new Grid(counter);
            rowPos = 0;
          }
          tableDepth++;
          break;
        case 'table-row':
          if (tableDepth !== 1) break;
          inRow = true;
          row = [];
          colPos = 0;
          rowRepeat = repeatCount(tok, 'number-rows-repeated', MAX_REPEAT);
          break;
        case 'table-cell':
        case 'covered-table-cell':
          if (!inRow || inCell > 0 || tableDepth !== 1) {
            if (inCell > 0) inCell++;
            break;
          }
          inCell = 1;
          paragraphs = 0;
          cellText = '';
          valueType = attrOf(tok, 'value-type');
          valueAttr = '';
          switch (valueType) {
            case 'float':
            case 'percentage':
            case 'currency': valueAttr = attrOf(tok, 'value'); break;
            case 'boolean': valueAttr = attrOf(tok, 'boolean-value'); break;
            case 'date': valueAttr = attrOf(tok, 'date-value'); break;
            case 'time': valueAttr = attrOf(tok, 'time-value'); break;
            case 'string': valueAttr = attrOf(tok, 'string-value'); break;
            default:
          }
          if (tok.name === 'covered-table-cell') {
            valueType = '';
            valueAttr = '';
          }
          cellRepeat = repeatCount(tok, 'number-columns-repeated', MAX_COLS);
          break;
        case 'annotation':
          if (inCell > 0) skip++;
          break;
        case 'p':
          if (inCell > 0 && skip === 0) {
            inP++;
            if (inP === 1) {
              if (paragraphs > 0) cellText += '\n';
              paragraphs++;
            }
          }
          break;
        case 's':
          if (inP > 0 && skip === 0) {
            const c = goAtoi(attrOf(tok, 'c'));
            cellText += ' '.repeat(c > 0 ? Math.min(c, 1000) : 1);
          }
          break;
        case 'tab':
          if (inP > 0 && skip === 0) cellText += '\t';
          break;
        case 'line-break':
          if (inP > 0 && skip === 0) cellText += '\n';
          break;
        default:
      }
    } else if (tok.kind === 'end') {
      switch (tok.name) {
        case 'table':
          tableDepth--;
          if (tableDepth === 0) wb.sheets.push({ name: sheetName, rows: g.finish() });
          break;
        case 'table-row':
          if (inRow && tableDepth === 1) {
            endRow();
            inRow = false;
          }
          break;
        case 'table-cell':
        case 'covered-table-cell':
          if (inCell > 1) inCell--;
          else if (inCell === 1) {
            inCell = 0;
            endCell();
          }
          break;
        case 'annotation':
          if (skip > 0) skip--;
          break;
        case 'p':
          if (inP > 0 && skip === 0) inP--;
          break;
        default:
      }
    } else if (inP > 0 && skip === 0) cellText += tok.text;
  }
  if (!sawSheet) throw new Error(ERR_NOT_ODS_SHEET);
  if (wb.sheets.length === 0) throw new Error('the spreadsheet has no sheets');
  normalizeNames(wb);
  if (workbookIsEmpty(wb)) throw new Error(ERR_EMPTY);
  return wb;
}

function openPackage(data) {
  return new Package(data, LIMITS);
}

export function readXLSXBytes(data) {
  return readXLSX(openPackage(data));
}

export function readODSBytes(data) {
  return readODS(openPackage(data));
}

function readPackage(data) {
  const pkg = openPackage(data);
  if (pkg.has('xl/workbook.xml')) return readXLSX(pkg);
  if (pkg.has('content.xml')) return readODS(pkg);
  throw new Error(ERR_NOT_BOOK);
}

// --- Text ---

function infer(field) {
  const s = field.replace(/^[ \t]+|[ \t]+$/g, '');
  if (s === '') return E;
  const lower = s.toLowerCase();
  if (lower === 'true') return cell(BOOL, 'true');
  if (lower === 'false') return cell(BOOL, 'false');
  if (isPlainNumber(s)) return cell(NUMBER, s);
  if (s === field && isoValue(s) && !ISO_TIME.test(s)) return cell(DATE, s);
  return cell(TEXT, field);
}

export function parseCSVWorkbook(text, delimiter = '', inferTypes = true) {
  text = text.startsWith('\ufeff') ? text.slice(1) : text;
  if (text.trim() === '') throw new Error(ERR_EMPTY);
  if (delimiter === '') delimiter = detectDelimiter(text);
  const records = parseCSV(text, delimiter);
  const sheet = { name: 'Sheet1', rows: [] };
  let cells = 0;
  for (const record of records) {
    const row = record.map((field) => {
      if (field === '') return E;
      const c = inferTypes ? infer(field) : cell(TEXT, field);
      if (c.kind !== EMPTY && ++cells > MAX_CELLS) throw tooMany('cells', MAX_CELLS);
      return c;
    });
    if (sheet.rows.length >= MAX_ROWS) throw new Error(`the table has more than ${MAX_ROWS} rows, the limit of a sheet`);
    sheet.rows.push(row);
  }
  const g = new Grid({ n: 0, chars: 0 });
  g.rows = sheet.rows;
  sheet.rows = g.finish();
  if (sheet.rows.length === 0) throw new Error(ERR_EMPTY);
  return { sheets: [sheet] };
}

function jsonCell(v) {
  switch (v.kind) {
    case 'Null': return E;
    case 'Boolean': return cell(BOOL, v.raw);
    case 'Number': return cell(NUMBER, v.raw);
    case 'String': return cell(TEXT, v.str);
    default: return cell(TEXT, writeJSON(v, ''));
  }
}

function jsonSheet(name, v, counter) {
  const sheet = { name, rows: [] };
  if (v.kind !== 'Array') throw new Error('JSON must be an array of objects, an array of arrays, or an object of those');
  const count = (c) => {
    if (c.kind !== EMPTY && ++counter.n > MAX_CELLS) throw tooMany('cells', MAX_CELLS);
  };
  if (v.items.length > MAX_ROWS) throw new Error(`the table has more than ${MAX_ROWS} rows, the limit of a sheet`);
  const objects = v.items.filter((i) => i.kind === 'Object').length;
  const arrays = v.items.filter((i) => i.kind === 'Array').length;
  if (objects === v.items.length && objects > 0) {
    const keys = [];
    const index = new Map();
    for (const item of v.items) {
      for (const m of item.members) {
        if (!index.has(m.key)) {
          index.set(m.key, keys.length);
          keys.push(m.key);
          if (keys.length > MAX_COLS) throw new Error(`the objects have more than ${MAX_COLS} different keys, the column limit of a sheet`);
        }
      }
    }
    sheet.rows.push(keys.map((k) => (k === '' ? E : cell(TEXT, k))));
    for (const item of v.items) {
      const row = keys.map(() => E);
      for (const m of item.members) {
        const c = jsonCell(m.value);
        row[index.get(m.key)] = c;
        count(c);
      }
      sheet.rows.push(row);
    }
  } else if (arrays === v.items.length && arrays > 0) {
    for (const item of v.items) {
      if (item.items.length > MAX_COLS) throw new Error(`a row has more than ${MAX_COLS} values, the column limit of a sheet`);
      sheet.rows.push(item.items.map((x) => {
        const c = jsonCell(x);
        count(c);
        return c;
      }));
    }
  } else if (v.items.length !== 0) {
    throw new Error('the JSON array mixes objects, arrays and plain values; use only objects or only arrays');
  }
  const g = new Grid({ n: 0, chars: 0 });
  g.rows = sheet.rows;
  sheet.rows = g.finish();
  return sheet;
}

export function parseJSONWorkbook(text) {
  text = text.startsWith('\ufeff') ? text.slice(1) : text;
  if (text.trim() === '') throw new Error(ERR_EMPTY);
  let v;
  try {
    v = parseJSON(text);
  } catch (err) {
    throw new Error(`the JSON is not valid: ${err.message}`);
  }
  const wb = { sheets: [] };
  const counter = { n: 0, chars: 0 };
  if (v.kind === 'Array') wb.sheets.push(jsonSheet('Sheet1', v, counter));
  else if (v.kind === 'Object') {
    if (v.members.length > MAX_SHEETS) throw new Error(`the object has more than ${MAX_SHEETS} keys, the sheet limit`);
    for (const m of v.members) {
      try {
        wb.sheets.push(jsonSheet(m.key, m.value, counter));
      } catch (err) {
        throw new Error(`${quote(m.key)}: ${err.message}`);
      }
    }
  } else throw new Error('JSON must be an array of objects, an array of arrays, or an object of those');
  normalizeNames(wb);
  if (workbookIsEmpty(wb)) throw new Error(ERR_EMPTY);
  return wb;
}

// readWorkbook opens a file of any of the formats. The name only helps to tell
// the text formats apart.
export function readWorkbook(data, name = '', inferTypes = true) {
  if (data.length === 0) throw new Error(ERR_EMPTY);
  if (data.length > MAX_INPUT) throw new Error(`the file is ${mib(data.length)}; the limit is ${mib(MAX_INPUT)}`);
  const lower = name.toLowerCase();
  const isZip = data.length >= 4 && data[0] === 0x50 && data[1] === 0x4b;
  const isOLE = data.length >= 8 && data[0] === 0xd0 && data[1] === 0xcf && data[2] === 0x11 && data[3] === 0xe0;
  if (isZip || isOLE) return readPackage(data);
  if (lower.endsWith('.xlsx') || lower.endsWith('.ods')) throw new Error(ERR_NOT_ZIP);
  let text;
  try {
    text = new TextDecoder('utf-8', { fatal: true }).decode(data);
  } catch {
    throw new Error(ERR_NO_TEXT);
  }
  return readText(text, lower, inferTypes);
}

export function readText(text, lowerName = '', inferTypes = true) {
  text = text.startsWith('\ufeff') ? text.slice(1) : text;
  const trimmed = text.replace(/^[ \t\r\n]+/, '');
  const csv = lowerName.endsWith('.csv') || lowerName.endsWith('.tsv');
  if (lowerName.endsWith('.json') || (!csv && (trimmed.startsWith('[') || trimmed.startsWith('{')))) return parseJSONWorkbook(text);
  return parseCSVWorkbook(text, lowerName.endsWith('.tsv') ? '\t' : '', inferTypes);
}

// --- Writing ---

const cellText = (c) => (c.kind === BOOL ? (c.value === 'true' ? 'TRUE' : 'FALSE') : c.kind === EMPTY ? '' : c.value);

const NS_MAIN = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main';
const NS_REL = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';
const XML_HDR = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n';

const needsPreserve = (s) => s !== s.trim() || s.includes('\n') || s.includes('  ') || s.includes('\t');

function columnWidths(sheet) {
  const widths = new Array(sheetWidth(sheet)).fill(0);
  for (let i = 0; i < sheet.rows.length && i < 500; i++) {
    sheet.rows[i].forEach((c, j) => {
      let n = 0;
      for (const ch of c.value) {
        if (ch === '\n') break;
        n++;
      }
      widths[j] = Math.max(widths[j], n);
    });
  }
  return widths.map((n) => Math.min(60, Math.max(8, n + 2)));
}

const bytes = (s) => utf8Encoder.encode(s);

export async function writeXLSX(source, opt = {}) {
  const book = { sheets: source.sheets.length ? source.sheets.map((s) => ({ ...s })) : [{ name: 'Sheet1', rows: [] }] };
  normalizeNames(book);
  const strs = [];
  const index = new Map();
  let refs = 0;
  const sst = (s) => {
    refs++;
    if (index.has(s)) return index.get(s);
    index.set(s, strs.length);
    strs.push(s);
    return strs.length - 1;
  };
  const sheetFiles = [];
  book.sheets.forEach((s, si) => {
    let b = `${XML_HDR}<worksheet xmlns="${NS_MAIN}">`;
    const width = sheetWidth(s);
    if (s.rows.length > 0 && width > 0) b += `<dimension ref="A1:${colName(width - 1)}${s.rows.length}"/>`;
    b += '<sheetViews><sheetView workbookViewId="0"';
    if (si === 0) b += ' tabSelected="1"';
    if (opt.header && s.rows.length > 1) b += '><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/><selection pane="bottomLeft"/></sheetView></sheetViews>';
    else b += '/></sheetViews>';
    b += '<sheetFormatPr defaultRowHeight="15"/>';
    if (width > 0) {
      b += '<cols>';
      columnWidths(s).forEach((w, j) => {
        b += `<col min="${j + 1}" max="${j + 1}" width="${w}" customWidth="1"/>`;
      });
      b += '</cols>';
    }
    b += '<sheetData>';
    s.rows.forEach((row, ri) => {
      if (row.length === 0) return;
      const rn = ri + 1;
      b += `<row r="${rn}">`;
      row.forEach((c, ci) => {
        if (c.kind === EMPTY) return;
        const at = colName(ci) + rn;
        const bold = opt.header && ri === 0 ? ' s="4"' : '';
        if (c.kind === NUMBER && isNumeral(c.value)) {
          b += `<c r="${at}"${bold}><v>${c.value}</v></c>`;
        } else if (c.kind === BOOL) {
          b += `<c r="${at}"${bold} t="b"><v>${c.value === 'true' ? '1' : '0'}</v></c>`;
        } else {
          const serial = c.kind === DATE ? isoToSerial(c.value) : null;
          if (serial) b += `<c r="${at}" s="${serial.style}"><v>${serial.text}</v></c>`;
          else b += `<c r="${at}"${bold} t="s"><v>${sst(c.value)}</v></c>`;
        }
      });
      b += '</row>';
    });
    b += '</sheetData></worksheet>';
    sheetFiles.push({ name: `xl/worksheets/sheet${si + 1}.xml`, data: bytes(b) });
  });

  let types = `${XML_HDR}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`;
  let bookRels = `${XML_HDR}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`;
  let sheets = `${XML_HDR}<workbook xmlns="${NS_MAIN}" xmlns:r="${NS_REL}"><bookViews><workbookView/></bookViews><sheets>`;
  book.sheets.forEach((s, i) => {
    const n = i + 1;
    types += `<Override PartName="/xl/worksheets/sheet${n}.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`;
    bookRels += `<Relationship Id="rId${n}" Type="${NS_REL}/worksheet" Target="worksheets/sheet${n}.xml"/>`;
    sheets += `<sheet name="${escapeXML(s.name)}" sheetId="${n}" r:id="rId${n}"/>`;
  });
  const k = book.sheets.length;
  types += '<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/><Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/></Types>';
  bookRels += `<Relationship Id="rId${k + 1}" Type="${NS_REL}/styles" Target="styles.xml"/><Relationship Id="rId${k + 2}" Type="${NS_REL}/sharedStrings" Target="sharedStrings.xml"/></Relationships>`;
  sheets += '</sheets></workbook>';
  const rels = `${XML_HDR}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="${NS_REL}/officeDocument" Target="xl/workbook.xml"/></Relationships>`;

  let sstXML = `${XML_HDR}<sst xmlns="${NS_MAIN}" count="${refs}" uniqueCount="${strs.length}">`;
  for (const s of strs) sstXML += needsPreserve(s) ? `<si><t xml:space="preserve">${escapeXML(s)}</t></si>` : `<si><t>${escapeXML(s)}</t></si>`;
  sstXML += '</sst>';

  const styles = `${XML_HDR}<styleSheet xmlns="${NS_MAIN}"><numFmts count="3"><numFmt numFmtId="164" formatCode="yyyy\\-mm\\-dd"/><numFmt numFmtId="165" formatCode="yyyy\\-mm\\-dd\\ hh:mm:ss"/><numFmt numFmtId="166" formatCode="hh:mm:ss"/></numFmts>`
    + '<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>'
    + '<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>'
    + '<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>'
    + '<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>'
    + '<cellXfs count="5"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>'
    + '<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>'
    + '<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>'
    + '<xf numFmtId="166" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>'
    + '<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs>'
    + '<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>';

  return writeZip([
    { name: '[Content_Types].xml', data: bytes(types) },
    { name: '_rels/.rels', data: bytes(rels) },
    { name: 'xl/workbook.xml', data: bytes(sheets) },
    { name: 'xl/_rels/workbook.xml.rels', data: bytes(bookRels) },
    { name: 'xl/styles.xml', data: bytes(styles) },
    { name: 'xl/sharedStrings.xml', data: bytes(sstXML) },
    ...sheetFiles,
  ], Boolean(opt.store));
}

const ODS_MIME = 'application/vnd.oasis.opendocument.spreadsheet';
const ODS_NS = 'xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:number="urn:oasis:names:tc:opendocument:xmlns:datastyle:1.0" xmlns:xlink="http://www.w3.org/1999/xlink"';

function odsParagraphs(s) {
  let b = '';
  for (const line of s.replaceAll('\r\n', '\n').replaceAll('\r', '\n').split('\n')) {
    b += '<text:p>';
    let i = 0;
    while (i < line.length) {
      if (line[i] === ' ') {
        let j = i;
        while (j < line.length && line[j] === ' ') j++;
        b += j - i === 1 && i > 0 && j < line.length ? ' ' : `<text:s text:c="${j - i}"/>`;
        i = j;
      } else if (line[i] === '\t') {
        b += '<text:tab/>';
        i++;
      } else {
        let j = i;
        while (j < line.length && line[j] !== ' ' && line[j] !== '\t') j++;
        b += escapeXML(line.slice(i, j));
        i = j;
      }
    }
    b += '</text:p>';
  }
  return b;
}

export async function writeODS(source, opt = {}) {
  const book = { sheets: source.sheets.length ? source.sheets.map((s) => ({ ...s })) : [{ name: 'Sheet1', rows: [] }] };
  normalizeNames(book);
  let b = `${XML_HDR}<office:document-content ${ODS_NS} office:version="1.3"><office:automatic-styles>`
    + '<number:date-style style:name="N1"><number:year number:style="long"/><number:text>-</number:text><number:month number:style="long"/><number:text>-</number:text><number:day number:style="long"/></number:date-style>'
    + '<number:date-style style:name="N2"><number:year number:style="long"/><number:text>-</number:text><number:month number:style="long"/><number:text>-</number:text><number:day number:style="long"/><number:text> </number:text><number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/><number:text>:</number:text><number:seconds number:style="long"/></number:date-style>'
    + '<number:time-style style:name="N3"><number:hours number:style="long"/><number:text>:</number:text><number:minutes number:style="long"/><number:text>:</number:text><number:seconds number:style="long"/></number:time-style>'
    + '<style:style style:name="ce1" style:family="table-cell" style:parent-style-name="Default" style:data-style-name="N1"/>'
    + '<style:style style:name="ce2" style:family="table-cell" style:parent-style-name="Default" style:data-style-name="N2"/>'
    + '<style:style style:name="ce3" style:family="table-cell" style:parent-style-name="Default" style:data-style-name="N3"/>'
    + '<style:style style:name="ce4" style:family="table-cell" style:parent-style-name="Default"><style:text-properties fo:font-weight="bold"/></style:style>'
    + '</office:automatic-styles><office:body><office:spreadsheet>';
  for (const s of book.sheets) {
    const width = sheetWidth(s);
    b += `<table:table table:name="${escapeXML(s.name)}">`;
    if (width > 0) b += `<table:table-column table:number-columns-repeated="${width}"/>`;
    s.rows.forEach((row, ri) => {
      b += '<table:table-row>';
      let empty = 0;
      const flush = () => {
        if (empty === 1) b += '<table:table-cell/>';
        else if (empty > 1) b += `<table:table-cell table:number-columns-repeated="${empty}"/>`;
        empty = 0;
      };
      for (const c of row) {
        if (c.kind === EMPTY) {
          empty++;
          continue;
        }
        flush();
        const bold = opt.header && ri === 0 ? ' table:style-name="ce4"' : '';
        if (c.kind === NUMBER && isNumeral(c.value)) {
          b += `<table:table-cell${bold} office:value-type="float" office:value="${c.value}"><text:p>${escapeXML(c.value)}</text:p></table:table-cell>`;
        } else if (c.kind === BOOL) {
          b += `<table:table-cell${bold} office:value-type="boolean" office:boolean-value="${c.value}"><text:p>${cellText(c)}</text:p></table:table-cell>`;
        } else if (c.kind === DATE && isoValue(c.value)) {
          if (ISO_TIME.test(c.value)) {
            b += `<table:table-cell table:style-name="ce3" office:value-type="time" office:time-value="PT${c.value.slice(0, 2)}H${c.value.slice(3, 5)}M${c.value.slice(6, 8)}S"><text:p>${c.value}</text:p></table:table-cell>`;
          } else {
            const style = c.value.includes('T') ? 'ce2' : 'ce1';
            b += `<table:table-cell table:style-name="${style}" office:value-type="date" office:date-value="${c.value}"><text:p>${c.value.replace('T', ' ')}</text:p></table:table-cell>`;
          }
        } else {
          b += `<table:table-cell${bold} office:value-type="string">${odsParagraphs(c.value)}</table:table-cell>`;
        }
      }
      if (row.length === 0) b += '<table:table-cell/>';
      b += '</table:table-row>';
    });
    b += '</table:table>';
  }
  b += '</office:spreadsheet></office:body></office:document-content>';
  const meta = `${XML_HDR}<office:document-meta ${ODS_NS} office:version="1.3"><office:meta><meta:generator xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0">LibreUtils</meta:generator></office:meta></office:document-meta>`;
  const styles = `${XML_HDR}<office:document-styles ${ODS_NS} office:version="1.3"><office:styles><style:default-style style:family="table-cell"/><style:style style:name="Default" style:family="table-cell"/></office:styles></office:document-styles>`;
  const manifest = `${XML_HDR}<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.3"><manifest:file-entry manifest:full-path="/" manifest:version="1.3" manifest:media-type="${ODS_MIME}"/><manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/><manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/></manifest:manifest>`;
  return writeZip([
    { name: 'mimetype', data: bytes(ODS_MIME), store: true },
    { name: 'META-INF/manifest.xml', data: bytes(manifest) },
    { name: 'content.xml', data: bytes(b) },
    { name: 'styles.xml', data: bytes(styles) },
    { name: 'meta.xml', data: bytes(meta) },
  ], Boolean(opt.store));
}

const quoteField = (s, delimiter) => {
  if (s === '') return s;
  if (s.includes('"') || s.includes('\r') || s.includes('\n') || s.includes(delimiter) || s[0] === ' ' || s[0] === '\t' || s.endsWith(' ') || s.endsWith('\t')) {
    return `"${s.replaceAll('"', '""')}"`;
  }
  return s;
};

export function writeCSV(sheet, opt = {}) {
  const delimiter = opt.delimiter || ',';
  const width = sheetWidth(sheet);
  const lines = [];
  for (const row of sheet.rows) {
    const fields = [];
    for (let j = 0; j < width; j++) fields.push(j < row.length ? quoteField(cellText(row[j]), delimiter) : '');
    lines.push(`${fields.join(delimiter)}\n`);
  }
  return (opt.bom ? '\ufeff' : '') + lines.join('');
}

function jsonValue(c) {
  if (c.kind === EMPTY) return newNull();
  if (c.kind === BOOL) return newBool(c.value === 'true');
  if (c.kind === NUMBER && JSON_NUM.test(c.value)) return newNumber(c.value);
  return newString(c.value);
}

function headerNames(row, width) {
  const seen = new Set();
  const names = [];
  for (let j = 0; j < width; j++) {
    let name = j < row.length ? cellText(row[j]) : '';
    if (name === '') name = `column${j + 1}`;
    const base = name;
    for (let n = 2; seen.has(name); n++) name = `${base}_${n}`;
    seen.add(name);
    names.push(name);
  }
  return names;
}

function sheetJSON(sheet, opt) {
  const width = sheetWidth(sheet);
  const out = newArray();
  let rows = sheet.rows;
  let names = null;
  if (opt.objects && opt.header && rows.length > 0) {
    names = headerNames(rows[0], width);
    rows = rows.slice(1);
  } else if (opt.objects) {
    names = Array.from({ length: width }, (_, j) => colName(j));
  }
  for (const row of rows) {
    if (names) {
      const obj = newObject();
      names.forEach((name, j) => setMember(obj, name, jsonValue(j < row.length ? row[j] : E)));
      out.items.push(obj);
    } else {
      const arr = newArray();
      for (let j = 0; j < width; j++) arr.items.push(jsonValue(j < row.length ? row[j] : E));
      out.items.push(arr);
    }
  }
  return out;
}

export function writeJSONText(wb, sheet, opt = {}) {
  const indent = opt.pretty ? '  ' : '';
  if (opt.allSheets) {
    const obj = newObject();
    for (const s of wb.sheets) setMember(obj, s.name, sheetJSON(s, opt));
    return `${writeJSON(obj, indent)}\n`;
  }
  return `${writeJSON(sheetJSON(wb.sheets[sheet], opt), indent)}\n`;
}

const mdCell = (s) => s.replaceAll('\\', '\\\\').replaceAll('|', '\\|').replaceAll('\r\n', '<br>').replaceAll('\n', '<br>').replaceAll('\r', '<br>');

export function writeMarkdown(sheet, opt = {}) {
  const width = sheetWidth(sheet);
  if (width === 0) return '';
  let rows = sheet.rows;
  let head;
  if (opt.header && rows.length > 0) {
    head = Array.from({ length: width }, (_, j) => (j < rows[0].length ? mdCell(cellText(rows[0][j])) : ''));
    rows = rows.slice(1);
  } else {
    head = Array.from({ length: width }, (_, j) => colName(j));
  }
  const right = Array.from({ length: width }, (_, j) => {
    let numbers = 0;
    for (const row of rows) {
      if (j < row.length && row[j].kind === NUMBER) numbers++;
      else if (j < row.length && row[j].kind !== EMPTY) numbers = -(2 ** 30);
    }
    return numbers > 0;
  });
  const line = (cells) => `|${cells.map((c) => ` ${c} |`).join('')}\n`;
  let out = line(head) + line(right.map((r) => (r ? '---:' : '---')));
  for (const row of rows) out += line(Array.from({ length: width }, (_, j) => (j < row.length ? mdCell(cellText(row[j])) : '')));
  return out;
}

// convert writes a workbook in one of the formats: text for the text formats
// and a Uint8Array for xlsx and ods. Text formats write the sheet at index
// sheet; JSON may write all of them.
export async function convert(wb, format, sheet, opt = {}) {
  if (sheet < 0 || sheet >= wb.sheets.length) throw new Error('there is no such sheet');
  checkText(wb);
  switch (format) {
    case 'xlsx': return writeXLSX(wb, opt);
    case 'ods': return writeODS(wb, opt);
    case 'csv': return writeCSV(wb.sheets[sheet], opt);
    case 'tsv': return writeCSV(wb.sheets[sheet], { ...opt, delimiter: '\t' });
    case 'json': return writeJSONText(wb, sheet, opt);
    case 'md': return writeMarkdown(wb.sheets[sheet], opt);
    default: throw new Error(`unknown format "${format}"`);
  }
}

// --- The page ------------------------------------------------------------------------

export const SAMPLES = {
  workbook: JSON.stringify({
    Sales: [
      { region: 'North', product: 'Widget', units: 120, price: 9.99, shipped: '2026-01-15', paid: true },
      { region: 'South', product: 'Gadget', units: 75, price: 24.5, shipped: '2026-01-18', paid: false },
      { region: 'East', product: 'Widget', units: 240, price: 9.99, shipped: '2026-02-02T09:30:00', paid: true },
      { region: 'West', product: 'Sprocket', units: 18, price: 103, shipped: '2026-02-11', paid: true },
    ],
    Team: [
      ['Name', 'Role', 'Started', 'Zip'],
      ['Ada', 'Engineer', '2024-03-01', '02134'],
      ['Grace', 'Admiral, USN', '2023-11-20', '10001'],
    ],
  }, null, 2),
  csv: 'name,quantity,price,ordered,gift\nWidget,4,9.99,2026-03-01,true\nGadget,1,24.50,2026-03-02,false\n"Gizmo, large",12,3,2026-03-05T14:30:00,false\n',
};

const PREVIEW_PAGE = 50;
const PREVIEW_ROWS = 10_000;
const PREVIEW_COLS = 50;
const SHOW_CHARS = 200_000;

const FORMATS = {
  xlsx: { ext: 'xlsx', type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' },
  ods: { ext: 'ods', type: 'application/vnd.oasis.opendocument.spreadsheet' },
  csv: { ext: 'csv', type: 'text/csv' },
  tsv: { ext: 'tsv', type: 'text/tab-separated-values' },
  json: { ext: 'json', type: 'application/json' },
  md: { ext: 'md', type: 'text/markdown' },
};

const plural = (n, one, many) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;

export function init(lu) {
  const { $, el } = lu;
  const input = $('#sc-input');
  const infer = $('#sc-infer');
  const status = $('#sc-status');
  const summary = $('#sc-summary');
  const tabs = $('#sc-sheet-tabs');
  // The tabs are made as the sheets of a file are known, so the group is marked here.
  tabs.setAttribute('role', 'tablist');
  const preview = $('#sc-preview');
  const previewEmpty = $('#sc-preview-empty');
  const head = $('#sc-preview-head');
  const body = $('#sc-preview-body');
  const previewNote = $('#sc-preview-note');
  const prev = $('#sc-prev');
  const next = $('#sc-next');
  const pageInfo = $('#sc-page-info');
  const format = $('#sc-format');
  const header = $('#sc-header');
  const delimiter = $('#sc-delimiter');
  const shape = $('#sc-json-shape');
  const pretty = $('#sc-pretty');
  const allSheets = $('#sc-all-sheets');
  const bom = $('#sc-bom');
  const output = $('#sc-output');
  const outputSize = $('#sc-output-size');
  const outputNote = $('#sc-output-note');
  const copy = $('#sc-copy');
  const download = $('#sc-download');

  const state = { wb: null, source: null, base: 'spreadsheet', sheet: 0, page: 0, result: null, run: 0 };

  const reset = () => {
    state.wb = null;
    state.result = null;
    summary.hidden = true;
    tabs.replaceChildren();
    tabs.hidden = true;
    head.replaceChildren();
    body.replaceChildren();
    preview.hidden = true;
    previewEmpty.hidden = false;
    output.value = '';
    outputSize.textContent = '';
    outputNote.hidden = true;
    copy.disabled = true;
    download.disabled = true;
    syncControls();
  };

  const syncControls = () => {
    const f = format.value;
    $('#sc-delimiter-field').hidden = f !== 'csv';
    $('#sc-json-field').hidden = f !== 'json';
    $('#sc-pretty-field').hidden = f !== 'json';
    $('#sc-all-field').hidden = f !== 'json';
    $('#sc-bom-field').hidden = f !== 'csv' && f !== 'tsv';
    allSheets.disabled = !state.wb || state.wb.sheets.length < 2;
    if (allSheets.disabled) allSheets.checked = false;
  };

  const currentSheet = () => state.wb.sheets[state.sheet];

  const renderTabs = () => {
    const sheets = state.wb.sheets;
    tabs.hidden = sheets.length < 2;
    tabs.replaceChildren(...sheets.map((s, i) => el('button', {
      type: 'button',
      class: 'tab-btn',
      role: 'tab',
      'aria-selected': String(i === state.sheet),
      tabindex: i === state.sheet ? '0' : '-1',
      text: s.name,
      on: {
        click: () => selectSheet(i),
        keydown: (event) => {
          const move = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: sheets.length - 1 }[event.key];
          if (move === undefined) return;
          event.preventDefault();
          selectSheet((move + sheets.length) % sheets.length, true);
        },
      },
    })));
  };

  const selectSheet = (index, focus = false) => {
    state.sheet = index;
    state.page = 0;
    renderTabs();
    if (focus) tabs.children[index].focus();
    renderPreview();
    convertNow();
  };

  const renderPreview = () => {
    const sheet = currentSheet();
    const width = sheetWidth(sheet);
    const shownRows = Math.min(sheet.rows.length, PREVIEW_ROWS);
    const pages = Math.max(1, Math.ceil(shownRows / PREVIEW_PAGE));
    state.page = Math.min(state.page, pages - 1);
    const first = state.page * PREVIEW_PAGE;
    const last = Math.min(first + PREVIEW_PAGE, shownRows);
    const cols = Math.min(width, PREVIEW_COLS);
    preview.hidden = false;
    previewEmpty.hidden = true;
    head.replaceChildren(el('tr', {}, el('th', { scope: 'col', class: 'sc-rownum', text: '#' }),
      ...Array.from({ length: cols }, (_, j) => el('th', { scope: 'col', text: colName(j) }))));
    body.replaceChildren(...sheet.rows.slice(first, last).map((row, i) => {
      const tr = el('tr', {}, el('th', { scope: 'row', class: 'sc-rownum', text: String(first + i + 1) }));
      if (header.checked && first + i === 0) tr.classList.add('sc-header-row');
      for (let j = 0; j < cols; j++) {
        const c = row[j] ?? E;
        const td = el('td', { class: 'mono', text: cellText(c) });
        if (c.kind === NUMBER) td.classList.add('sc-num');
        tr.append(td);
      }
      return tr;
    }));
    pageInfo.textContent = shownRows === 0 ? 'This sheet has no rows.' : `Rows ${(first + 1).toLocaleString('en-US')} to ${last.toLocaleString('en-US')} of ${sheet.rows.length.toLocaleString('en-US')}`;
    prev.disabled = state.page === 0;
    next.disabled = state.page >= pages - 1;
    const notes = [];
    if (sheet.rows.length > PREVIEW_ROWS) notes.push(`The preview shows the first ${PREVIEW_ROWS.toLocaleString('en-US')} rows; the conversion covers all ${sheet.rows.length.toLocaleString('en-US')}.`);
    if (width > PREVIEW_COLS) notes.push(`The preview shows the first ${PREVIEW_COLS} of ${plural(width, 'column', 'columns')}.`);
    previewNote.textContent = notes.join(' ');
    previewNote.hidden = notes.length === 0;
  };

  const describe = (wb) => {
    const cells = wb.sheets.reduce((n, s) => n + sheetCellCount(s), 0);
    const parts = wb.sheets.map((s) => `${s.name}: ${sheetSize(s)}`);
    return `${plural(wb.sheets.length, 'sheet', 'sheets')} · ${plural(cells, 'cell', 'cells')} · ${parts.join(' · ')}`;
  };
  const sheetSize = (s) => `${plural(s.rows.length, 'row', 'rows')} × ${plural(sheetWidth(s), 'column', 'columns')}`;

  const options = () => ({
    header: header.checked,
    delimiter: delimiter.value,
    bom: bom.checked,
    objects: shape.value === 'objects',
    pretty: pretty.checked,
    allSheets: allSheets.checked,
  });

  const fileName = () => {
    const f = FORMATS[format.value];
    let base = state.base;
    if (state.wb.sheets.length > 1 && !['xlsx', 'ods'].includes(format.value) && !allSheets.checked) {
      base += `-${currentSheet().name.replace(/[^A-Za-z0-9._-]+/g, '_')}`;
    }
    return `${base}.${f.ext}`;
  };

  const convertNow = async () => {
    if (!state.wb) return;
    const run = ++state.run;
    try {
      const result = await convert(state.wb, format.value, state.sheet, options());
      if (run !== state.run) return;
      state.result = result;
      if (typeof result === 'string') {
        output.value = result.length > SHOW_CHARS ? result.slice(0, SHOW_CHARS) : result;
        outputNote.textContent = `Showing the first ${SHOW_CHARS.toLocaleString('en-US')} characters of ${result.length.toLocaleString('en-US')}; Copy and Download give all of it.`;
        outputNote.hidden = result.length <= SHOW_CHARS;
        outputSize.textContent = lu.formatBytes(utf8Encoder.encode(result).length);
        copy.disabled = false;
      } else {
        output.value = '';
        outputNote.textContent = `${fileName()} is ready: ${lu.formatBytes(result.length)}. Choose Download to save it.`;
        outputNote.hidden = false;
        outputSize.textContent = lu.formatBytes(result.length);
        copy.disabled = true;
      }
      download.disabled = false;
    } catch (err) {
      if (run !== state.run) return;
      state.result = null;
      output.value = '';
      outputSize.textContent = '';
      outputNote.hidden = true;
      copy.disabled = true;
      download.disabled = true;
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  };

  const show = (wb, label) => {
    state.wb = wb;
    state.sheet = 0;
    state.page = 0;
    summary.textContent = describe(wb);
    summary.hidden = false;
    renderTabs();
    renderPreview();
    syncControls();
    lu.setStatus(status, `Read ${label}.`, 'ok');
    return convertNow();
  };

  const fail = (err) => {
    reset();
    lu.setStatus(status, lu.errorText(err), 'error');
  };

  // The source is kept so that changing how CSV is read can read it again.
  const load = (source) => {
    state.source = source;
    try {
      let wb;
      if (source.text !== undefined) {
        wb = readText(source.text, source.name.toLowerCase(), infer.checked);
      } else {
        wb = readWorkbook(source.bytes, source.name, infer.checked);
      }
      const cells = wb.sheets.reduce((n, s) => n + sheetCellCount(s), 0);
      return show(wb, `${source.name || 'pasted text'}: ${plural(wb.sheets.length, 'sheet', 'sheets')}, ${plural(cells, 'cell', 'cells')}`);
    } catch (err) {
      return fail(err);
    }
  };

  const fromInput = () => {
    if (input.value.trim() === '') {
      state.source = null;
      lu.setStatus(status);
      reset();
      return;
    }
    state.base = 'spreadsheet';
    load({ text: input.value, name: '' });
  };

  lu.bindDropzone($('#sc-drop'), $('#sc-file'), async ([file]) => {
    try {
      const bytes = await lu.readFile(file, MAX_INPUT);
      state.base = file.name.replace(/\.[^.]*$/, '').replace(/[^A-Za-z0-9._-]+/g, '_') || 'spreadsheet';
      input.value = '';
      await load({ bytes, name: file.name });
    } catch (err) {
      fail(err);
    }
  });

  input.addEventListener('input', fromInput);
  $('#sc-sample-workbook').addEventListener('click', () => {
    input.value = SAMPLES.workbook;
    fromInput();
  });
  $('#sc-sample-csv').addEventListener('click', () => {
    input.value = SAMPLES.csv;
    fromInput();
  });
  $('#sc-clear').addEventListener('click', () => {
    input.value = '';
    state.source = null;
    lu.setStatus(status);
    reset();
    input.focus();
  });
  infer.addEventListener('change', () => {
    if (state.source) load(state.source);
  });
  for (const control of [format, header, delimiter, shape, pretty, allSheets, bom]) {
    control.addEventListener('change', () => {
      syncControls();
      if (state.wb) {
        if (control === header) renderPreview();
        convertNow();
      }
    });
  }
  prev.addEventListener('click', () => {
    state.page--;
    renderPreview();
  });
  next.addEventListener('click', () => {
    state.page++;
    renderPreview();
  });
  copy.addEventListener('click', () => {
    if (typeof state.result === 'string') lu.copyText(state.result, copy);
  });
  download.addEventListener('click', () => {
    if (!state.result) return;
    const f = FORMATS[format.value];
    const data = typeof state.result === 'string' ? utf8Encoder.encode(state.result) : state.result;
    lu.triggerDownload(fileName(), new Blob([data], { type: f.type }));
  });

  syncControls();
}
