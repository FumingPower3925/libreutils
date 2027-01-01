// Document Converter.
//
// This is the browser twin of the Go package pkg/tools/docconv: the same
// reading of DOCX, PDF, Markdown, HTML and text into one small document model,
// the same limits against hostile files, the same writers and the same
// messages. The tests feed both the same files and hold every answer of one to
// the other.

// --- PDF limits ----------------------------------------------------------------------

const MAX_PDF_BYTES = 100 * 1024 * 1024;
const MAX_OBJECTS = 200_000;
const MAX_PAGES = 5000;
const MAX_INFLATE_BYTES = 32 * 1024 * 1024;
const MAX_NEST_DEPTH = 64;
const MAX_PREV_CHAIN = 64;

const asciiDecoder = new TextDecoder('latin1');
const asciiEncoder = new TextEncoder();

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

function inflateZlib(src) {
  if (src.length < 2) throw new Error('Truncated zlib header.');
  const cmf = src[0];
  const flg = src[1];
  if ((cmf & 0x0F) !== 8 || ((cmf << 8) | flg) % 31 !== 0) {
    throw new Error('Invalid zlib header.');
  }
  return inflateRaw(src, (flg & 0x20) ? 6 : 2, MAX_INFLATE_BYTES);
}

// --- ZIP and XML -------------------------------------------------------------------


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



// --- The document model (the twin of pkg/tools/docconv) ------------------------------

export const MAX_INPUT = 64 * 1024 * 1024;
export const MAX_TEXT = 8 * 1024 * 1024;
export const MAX_BLOCKS = 200_000;
export const MAX_NODES = 2_000_000;
export const MAX_DEPTH = 64;
export const MAX_NEST = 24;
export const MAX_IMAGES = 500;
export const MAX_IMAGE_BYTES = 20 * 1024 * 1024;
export const MAX_IMAGE_TOTAL = 64 * 1024 * 1024;
export const MAX_IMAGE_PIXELS = 50_000_000;
export const MAX_PDF_PAGES = 2000;
export const LIMITS = { maxArchive: MAX_INPUT, maxEntries: 2000, maxEntry: 64 * 1024 * 1024, maxTotal: 192 * 1024 * 1024, maxRatio: 200 };

export const ERR_EMPTY = 'the document is empty: there is nothing to convert';
export const ERR_NO_TEXT = 'the file is not valid UTF-8 text';
export const ERR_NOT_WORD = 'this ZIP file is not a Word document: it has no word/document.xml';
export const ERR_DOC_LEGACY = 'this is an old binary Word file (.doc) or a password-protected one, which cannot be read; save it as .docx first';
export const ERR_NOT_PDF = 'this is not a PDF file: it does not start with %PDF-';
export const ERR_SCANNED = 'this PDF has no text that can be extracted: it looks like a scan or a set of pictures';
export const ERR_ENCRYPT = 'this PDF is encrypted or password-protected and cannot be read';
export const ERR_CORRUPT = 'this PDF is damaged or truncated and cannot be read';
export const ERR_TOO_LARGE = 'the document has too many parts to convert';

const tooLarge = (what, limit) => new Error(`the document has more than ${limit} ${what}; the limit is ${limit}`);
const mibOf = (n) => `${Math.floor(n / 1048576)} MiB`;

export const FORMAT_PDF = 'pdf';
export const FORMAT_DOCX = 'docx';
export const FORMAT_MD = 'md';
export const FORMAT_HTML = 'html';
export const FORMAT_TXT = 'txt';

const newDoc = () => ({ title: '', author: '', blocks: [], notes: [], noText: false });
const note = (doc, text) => {
  if (!doc.notes.includes(text)) doc.notes.push(text);
};

const SPACE_RE = /[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+/;
const SPACE_CHARS = /^[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+|[\t\n\v\f\r \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+$/g;
// goTrim is strings.TrimSpace, goFields is strings.Fields.
const goTrim = (s) => s.replace(SPACE_CHARS, '');
const goFields = (s) => goTrim(s).split(SPACE_RE).filter((w) => w !== '');
const trimLeftChars = (s, chars) => {
  let i = 0;
  while (i < s.length && chars.includes(s[i])) i++;
  return s.slice(i);
};
const trimRightChars = (s, chars) => {
  let i = s.length;
  while (i > 0 && chars.includes(s[i - 1])) i--;
  return s.slice(0, i);
};
const atoi = (s) => (/^[+-]?[0-9]+$/.test(s) ? Number(s) : NaN);

export const newInline = (text, look = {}) => ({ text, bold: !!look.bold, italic: !!look.italic, underline: !!look.underline, code: !!look.code, link: look.link || '' });

// safeLink returns the address if it is one the converter lets through: only
// http, https, mailto and tel.
export function safeLink(u) {
  u = goTrim(u);
  let clean = '';
  for (const ch of u) {
    const c = ch.codePointAt(0);
    if (c >= 0x20 && c !== 0x7f) clean += ch;
  }
  const lower = clean.toLowerCase();
  // The two slashes are joined on, so that no address is spelled out in this file.
  const slashes = '/'.repeat(2);
  for (const scheme of [`http:${slashes}`, `https:${slashes}`, 'mailto:', 'tel:']) {
    if (lower.startsWith(scheme) && clean.length > scheme.length && !/[ <>"\\`{}|^]/.test(clean)) return clean;
  }
  return '';
}

const plain = (inlines) => inlines.map((i) => i.text).join('');
const sameLook = (a, b) => a.bold === b.bold && a.italic === b.italic && a.underline === b.underline && a.code === b.code && a.link === b.link;

function merge(inlines) {
  const out = [];
  for (const in_ of inlines) {
    if (in_.text === '') continue;
    const last = out[out.length - 1];
    if (last && sameLook(last, in_)) {
      last.text += in_.text;
      continue;
    }
    out.push({ ...in_ });
  }
  return out;
}

function trimInlines(inlines) {
  let out = merge(inlines).map((i) => ({ ...i }));
  const ws = ' \t\n\r';
  while (out.length > 0) {
    out[0].text = trimLeftChars(out[0].text, ws);
    if (out[0].text !== '') break;
    out = out.slice(1);
  }
  while (out.length > 0) {
    const last = out[out.length - 1];
    last.text = trimRightChars(last.text, ws);
    if (last.text !== '') break;
    out = out.slice(0, -1);
  }
  return out;
}

const blank = (inlines) => goTrim(plain(inlines)) === '';

export function docStats(doc) {
  const s = { words: 0, headings: 0, paragraphs: 0, lists: 0, tables: 0, images: 0, codeBlocks: 0 };
  const words = (text) => {
    s.words += goFields(text).length;
  };
  const walk = (blocks) => {
    for (const b of blocks) {
      switch (b.kind) {
        case 'heading':
          s.headings++;
          words(plain(b.inlines));
          break;
        case 'paragraph':
          s.paragraphs++;
          words(plain(b.inlines));
          break;
        case 'code':
          s.codeBlocks++;
          words(b.text);
          break;
        case 'quote':
          walk(b.blocks);
          break;
        case 'bullets':
        case 'numbered':
          s.lists++;
          for (const item of b.items) walk(item);
          break;
        case 'table':
          s.tables++;
          for (const row of b.rows) for (const cell of row) words(plain(cell));
          break;
        case 'image':
          s.images++;
          break;
      }
    }
  };
  walk(doc.blocks);
  return s;
}

// --- Pictures ---------------------------------------------------------------------------

const MIME_PNG = 'image/png';
const MIME_JPEG = 'image/jpeg';
const ERR_IMAGE = 'the picture is not a PNG or JPEG image';
const be32 = (d, at) => ((d[at] << 24) | (d[at + 1] << 16) | (d[at + 2] << 8) | d[at + 3]) >>> 0;
const be16 = (d, at) => (d[at] << 8) | d[at + 1];
const PNG_SIG = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];

function probeImage(data) {
  let mime = '';
  let w = 0;
  let h = 0;
  if (data.length >= 33 && PNG_SIG.every((b, i) => data[i] === b) && String.fromCharCode(data[12], data[13], data[14], data[15]) === 'IHDR' && be32(data, 8) === 13) {
    w = be32(data, 16);
    h = be32(data, 20);
    mime = MIME_PNG;
  } else if (data.length >= 4 && data[0] === 0xff && data[1] === 0xd8) {
    mime = MIME_JPEG;
    let pos = 2;
    for (let steps = 0; pos + 4 <= data.length && steps < 1000; steps++) {
      if (data[pos] !== 0xff) throw new Error(ERR_IMAGE);
      const marker = data[pos + 1];
      if (marker === 0xff) {
        pos++;
        continue;
      }
      if (marker === 0xd8 || marker === 0x01 || (marker >= 0xd0 && marker <= 0xd7)) {
        pos += 2;
        continue;
      }
      const n = be16(data, pos + 2);
      if (marker >= 0xc0 && marker <= 0xcf && marker !== 0xc4 && marker !== 0xc8 && marker !== 0xcc) {
        if (pos + 9 > data.length || n < 8) throw new Error(ERR_IMAGE);
        h = be16(data, pos + 5);
        w = be16(data, pos + 7);
        break;
      }
      if (marker === 0xda) throw new Error(ERR_IMAGE);
      pos += 2 + n;
    }
  } else {
    throw new Error(ERR_IMAGE);
  }
  if (w < 1 || h < 1 || w > 16384 || h > 16384 || w * h > MAX_IMAGE_PIXELS) throw new Error(`the picture is ${w} by ${h} pixels, which is out of range`);
  return { mime, w, h };
}

export function newImage(data, alt = '') {
  if (data.length > MAX_IMAGE_BYTES) throw new Error(`a picture is ${mibOf(data.length)}; the limit is ${mibOf(MAX_IMAGE_BYTES)}`);
  const { mime, w, h } = probeImage(data);
  return { data, mime, width: w, height: h, alt };
}

function jpegComponents(data) {
  let pos = 2;
  for (let steps = 0; pos + 4 <= data.length && steps < 1000; steps++) {
    if (data[pos] !== 0xff) return 0;
    const marker = data[pos + 1];
    if (marker === 0xff) {
      pos++;
      continue;
    }
    if (marker === 0xd8 || marker === 0x01 || (marker >= 0xd0 && marker <= 0xd7)) {
      pos += 2;
      continue;
    }
    const n = be16(data, pos + 2);
    if (marker >= 0xc0 && marker <= 0xcf && marker !== 0xc4 && marker !== 0xc8 && marker !== 0xcc) {
      if (pos + 10 > data.length) return 0;
      return data[pos + 9];
    }
    pos += 2 + n;
  }
  return 0;
}

// decodePNG reads a PNG that is not interlaced into 8-bit pixels, with
// transparency composited over white.
function decodePNG(data) {
  const { w, h } = probeImage(data);
  const depth = data[24];
  const ctype = data[25];
  if (data[28] !== 0) throw new Error('interlaced PNG pictures are not supported');
  const channels = { 0: 1, 2: 3, 3: 1, 4: 2, 6: 4 }[ctype] || 0;
  const valid = { 0: [1, 2, 4, 8, 16], 2: [8, 16], 3: [1, 2, 4, 8], 4: [8, 16], 6: [8, 16] }[ctype] || [];
  if (channels === 0 || !valid.includes(depth)) throw new Error('the PNG picture has an unsupported colour type');
  const idat = [];
  let idatLen = 0;
  let plte = new Uint8Array(0);
  let trns = new Uint8Array(0);
  let pos = 8;
  while (pos + 12 <= data.length) {
    const n = be32(data, pos);
    if (pos + 12 + n > data.length) throw new Error('the PNG picture is damaged');
    const body = data.subarray(pos + 8, pos + 8 + n);
    const type = String.fromCharCode(data[pos + 4], data[pos + 5], data[pos + 6], data[pos + 7]);
    if (type === 'IDAT') {
      if (idatLen + body.length > MAX_IMAGE_BYTES) throw new Error('the PNG picture is too large');
      idat.push(body);
      idatLen += body.length;
    } else if (type === 'PLTE') plte = body;
    else if (type === 'tRNS') trns = body;
    pos += 12 + n;
  }
  const bitsPerPixel = depth * channels;
  const stride = Math.floor((w * bitsPerPixel + 7) / 8);
  const want = (stride + 1) * h;
  if (want > 96 * 1024 * 1024) throw new Error('the PNG picture is too large to place in a PDF');
  const joined = new Uint8Array(idatLen);
  let at = 0;
  for (const part of idat) {
    joined.set(part, at);
    at += part.length;
  }
  let raw;
  try {
    if (joined.length < 2 || (joined[0] & 0x0f) !== 8 || ((joined[0] << 8) | joined[1]) % 31 !== 0) throw new Error('zlib');
    raw = inflateRaw(joined, (joined[1] & 0x20) ? 6 : 2, want + 1);
  } catch {
    throw new Error('the PNG picture is damaged');
  }
  if (raw.length !== want) throw new Error('the PNG picture is damaged');
  const bpp = Math.max(1, Math.floor(bitsPerPixel / 8));
  const rows = new Uint8Array(stride * h);
  for (let y = 0; y < h; y++) {
    const filter = raw[y * (stride + 1)];
    const line = y * (stride + 1) + 1;
    const cur = y * stride;
    const prev = (y - 1) * stride;
    for (let i = 0; i < stride; i++) {
      let a = 0;
      let b = 0;
      let c = 0;
      if (i >= bpp) a = rows[cur + i - bpp];
      if (y > 0) {
        b = rows[prev + i];
        if (i >= bpp) c = rows[prev + i - bpp];
      }
      let add = 0;
      switch (filter) {
        case 0:
          break;
        case 1:
          add = a;
          break;
        case 2:
          add = b;
          break;
        case 3:
          add = Math.floor((a + b) / 2);
          break;
        case 4: {
          const p = a + b - c;
          const pa = Math.abs(p - a);
          const pb = Math.abs(p - b);
          const pc = Math.abs(p - c);
          add = pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
          break;
        }
        default:
          throw new Error('the PNG picture is damaged');
      }
      rows[cur + i] = (raw[line + i] + add) & 0xff;
    }
  }
  const sample = (y, x, ch) => {
    const row = y * stride;
    const idx = x * channels + ch;
    if (depth === 16) return (rows[row + idx * 2] << 8) | rows[row + idx * 2 + 1];
    if (depth === 8) return rows[row + idx];
    const bit = idx * depth;
    return (rows[row + (bit >> 3)] >> (8 - depth - (bit % 8))) & ((1 << depth) - 1);
  };
  const colors = ctype === 0 || ctype === 4 ? 1 : 3;
  const out = new Uint8Array(w * h * colors);
  const maxv = (1 << depth) - 1;
  const scale = (v) => Math.floor((v * 255) / maxv);
  const over = (c, alpha) => Math.floor((c * alpha + 255 * (255 - alpha) + 127) / 255);
  for (let y = 0; y < h; y++) {
    for (let x = 0; x < w; x++) {
      const o = (y * w + x) * colors;
      switch (ctype) {
        case 0:
          out[o] = scale(sample(y, x, 0));
          break;
        case 2:
          for (let c = 0; c < 3; c++) out[o + c] = scale(sample(y, x, c));
          break;
        case 3: {
          const i = sample(y, x, 0);
          if ((i + 1) * 3 > plte.length) throw new Error('the PNG picture is damaged');
          const alpha = i < trns.length ? trns[i] : 255;
          for (let c = 0; c < 3; c++) out[o + c] = over(plte[i * 3 + c], alpha);
          break;
        }
        case 4:
          out[o] = over(scale(sample(y, x, 0)), scale(sample(y, x, 1)));
          break;
        case 6: {
          const alpha = scale(sample(y, x, 3));
          for (let c = 0; c < 3; c++) out[o + c] = over(scale(sample(y, x, c)), alpha);
          break;
        }
      }
    }
  }
  return { w, h, colors, data: out };
}


// --- Word ---------------------------------------------------------------------------------

class XNode {
  constructor(name, attrs) {
    this.name = name;
    this.attrs = attrs || [];
    this.children = [];
    this.text = '';
  }
}

const attrOfNode = (n, name) => {
  if (!n) return '';
  for (const a of n.attrs) if (a.name === name) return a.value;
  return '';
};
const childOf = (n, name) => {
  if (!n) return null;
  for (const c of n.children) if (c.name === name) return c;
  return null;
};
const elementsOf = (n, name = '') => {
  if (!n) return [];
  return n.children.filter((c) => c.name !== '' && (name === '' || c.name === name));
};

function parseTree(data, maxDepth, maxNodes) {
  const sc = new XMLScanner(data, maxDepth);
  const root = new XNode('#document');
  const stack = [root];
  let nodes = 0;
  for (;;) {
    const tok = sc.next();
    if (tok === null) break;
    if (++nodes > maxNodes) throw new Error(`the XML has more than ${maxNodes} nodes`);
    const top = stack[stack.length - 1];
    if (tok.kind === 'start') {
      const n = new XNode(tok.name, tok.attrs);
      top.children.push(n);
      stack.push(n);
    } else if (tok.kind === 'end') {
      stack.pop();
    } else {
      const n = new XNode('');
      n.text = tok.text;
      top.children.push(n);
    }
  }
  if (root.children.length === 0) throw new Error(`${MALFORMED}: the document is empty`);
  return root.children[0];
}

const isOn = (n) => {
  if (!n) return false;
  return !['0', 'false', 'off', 'none'].includes(attrOfNode(n, 'val').toLowerCase());
};

const MONO_FONTS = ['courier', 'consolas', 'mono', 'menlo', 'monaco', 'lucida console', 'source code'];

class DocxReader {
  constructor(pkg) {
    this.pkg = pkg;
    this.doc = newDoc();
    this.rels = new Map();
    this.styles = new Map();
    this.nums = new Map();
    this.abstract = new Map();
    this.overrides = new Map();
    this.images = 0;
    this.imageBytes = 0;
    this.skipped = 0;
  }

  part(name) {
    const data = this.pkg.read(name);
    if (data === null) return null;
    try {
      return parseTree(data, MAX_DEPTH, MAX_NODES);
    } catch (err) {
      throw new Error(`${name}: ${err.message}`);
    }
  }

  classify(id) {
    const k = { heading: 0, quote: false, code: false, bullet: false, number: false };
    for (let depth = 0; id !== '' && depth < 10; depth++) {
      const s = this.styles.get(id);
      const ok = s !== undefined;
      const name = ok ? s.name : id.toLowerCase();
      if (name.startsWith('heading ') || (name.startsWith('heading') && name.length === 8)) {
        const n = atoi(goTrim(name.slice(7)));
        if (!Number.isNaN(n) && n >= 1 && k.heading === 0) k.heading = Math.min(n, 6);
      } else if (name === 'title') {
        if (k.heading === 0) k.heading = 1;
      } else if (name === 'subtitle') {
        if (k.heading === 0) k.heading = 2;
      } else if (name === 'quote' || name === 'intense quote' || name === 'block text') {
        k.quote = true;
      } else if (['code', 'source code', 'preformatted text', 'html preformatted', 'macro text', 'verbatim char'].includes(name)) {
        k.code = true;
      } else if (name.startsWith('list bullet')) {
        k.bullet = true;
      } else if (name.startsWith('list number')) {
        k.number = true;
      }
      if (!ok) break;
      id = s.basedOn;
    }
    return k;
  }

  blocks(parent, depth) {
    if (depth > MAX_NEST) return [];
    const out = [];
    let items = [];
    const flush = () => {
      if (items.length > 0) {
        out.push(...nestItems(items, 0));
        items = [];
      }
    };
    const walk = (n) => {
      for (const c of elementsOf(n)) {
        switch (c.name) {
          case 'p':
            this.paragraph(c, out, items, flush);
            break;
          case 'tbl': {
            flush();
            const t = this.table(c);
            if (t) out.push(t);
            break;
          }
          case 'sdt': {
            const content = childOf(c, 'sdtContent');
            if (content) walk(content);
            break;
          }
          case 'customXml':
          case 'ins':
          case 'smartTag':
            walk(c);
            break;
        }
        if (out.length + items.length > MAX_BLOCKS) throw tooLarge('blocks', MAX_BLOCKS);
      }
    };
    walk(parent);
    flush();
    return mergeQuotes(out);
  }

  paragraph(p, out, items, flush) {
    const ppr = childOf(p, 'pPr');
    const style = this.classify(attrOfNode(childOf(ppr, 'pStyle'), 'val'));
    const { inlines: rawInlines, images } = this.content(p);
    const raw = rawInlines;
    const inlines = trimInlines(rawInlines);
    const empty = blank(inlines);

    const numPr = childOf(ppr, 'numPr');
    const numID = attrOfNode(childOf(numPr, 'numId'), 'val');
    const isList = (numID !== '' && numID !== '0') || style.bullet || style.number;
    if (isList && !empty && style.heading === 0) {
      let lvl = atoi(attrOfNode(childOf(numPr, 'ilvl'), 'val'));
      if (Number.isNaN(lvl)) lvl = 0;
      let info = { ordered: style.number, start: 1 };
      if (this.nums.has(numID)) {
        const abs = this.nums.get(numID);
        const levels = this.abstract.get(abs);
        if (levels && levels.has(lvl)) info = { ...levels.get(lvl) };
        const ov = this.overrides.get(numID);
        if (ov && ov.has(lvl)) info.start = ov.get(lvl);
      }
      lvl = Math.min(Math.max(lvl, 0), MAX_NEST - 1);
      if (items.length === 0) lvl = 0;
      else lvl = Math.min(lvl, items[items.length - 1].level + 1);
      const item = { level: lvl, ordered: info.ordered, start: info.start, numID, blocks: [{ kind: 'paragraph', inlines }] };
      items.push(item);
      for (const img of images) item.blocks.push({ kind: 'image', image: img });
      return;
    }
    flush();

    if (empty && images.length === 0) {
      if (childOf(childOf(ppr, 'pBdr'), 'bottom')) out.push({ kind: 'rule' });
    } else if (empty) {
      // pictures only
    } else if (style.heading > 0) {
      out.push({ kind: 'heading', level: style.heading, inlines });
    } else if (style.code) {
      out.push({ kind: 'code', text: trimRightChars(plain(raw), ' \r\n') });
    } else if (style.quote) {
      out.push({ kind: 'quote', blocks: [{ kind: 'paragraph', inlines }] });
    } else {
      out.push({ kind: 'paragraph', inlines });
    }
    for (const img of images) out.push({ kind: 'image', image: img });
  }

  content(p) {
    const inlines = [];
    const images = [];
    const walk = (n, link) => {
      for (const c of elementsOf(n)) {
        switch (c.name) {
          case 'r': {
            const look = { bold: false, italic: false, underline: false, code: false, link };
            const rpr = childOf(c, 'rPr');
            if (rpr) {
              look.bold = isOn(childOf(rpr, 'b'));
              look.italic = isOn(childOf(rpr, 'i'));
              const u = childOf(rpr, 'u');
              if (u) look.underline = isOn(u);
              const rf = childOf(rpr, 'rFonts');
              const fonts = (attrOfNode(rf, 'ascii') + ' ' + attrOfNode(rf, 'hAnsi')).toLowerCase();
              for (const m of MONO_FONTS) look.code = look.code || fonts.includes(m);
              const rs = attrOfNode(childOf(rpr, 'rStyle'), 'val').toLowerCase();
              if (rs.includes('code') || rs.includes('verbatim')) look.code = true;
            }
            let b = '';
            for (const rc of elementsOf(c)) {
              switch (rc.name) {
                case 't':
                  for (const t of rc.children) b += t.text;
                  break;
                case 'tab':
                  b += '\t';
                  break;
                case 'br':
                case 'cr':
                  if (attrOfNode(rc, 'type') !== 'page' && attrOfNode(rc, 'type') !== 'column') b += '\n';
                  break;
                case 'noBreakHyphen':
                  b += '-';
                  break;
                case 'drawing':
                case 'pict': {
                  const img = this.picture(rc);
                  if (img) images.push(img);
                  break;
                }
              }
            }
            if (b.length > 0) inlines.push({ ...look, text: b });
            break;
          }
          case 'hyperlink': {
            let target = '';
            const id = attrOfNode(c, 'id');
            if (id !== '') {
              const rl = this.rels.get(id);
              if (rl && rl.external) target = safeLink(rl.target);
            }
            walk(c, target);
            break;
          }
          case 'ins':
          case 'fldSimple':
          case 'smartTag':
          case 'sdt':
          case 'sdtContent':
          case 'customXml':
            walk(c, link);
            break;
          case 'del':
            note(this.doc, 'Tracked deletions were left out.');
            break;
        }
      }
    };
    walk(p, '');
    return { inlines: merge(inlines), images };
  }

  picture(n) {
    if (descendant(n, 'txbxContent', 0)) note(this.doc, 'Text boxes are not converted.');
    let id = '';
    let alt = '';
    const blip = descendant(n, 'blip', 0);
    if (blip) {
      id = attrOfNode(blip, 'embed');
      alt = attrOfNode(descendant(n, 'docPr', 0), 'descr');
    } else {
      const d = descendant(n, 'imagedata', 0);
      if (d) id = attrOfNode(d, 'id');
    }
    const rl = this.rels.get(id);
    if (id === '' || !rl || rl.external) return null;
    const name = rl.target.startsWith('/') ? cleanPath(rl.target).replace(/^\/+/, '') : cleanPath('word/' + rl.target);
    const data = this.pkg.read(name);
    if (data === null) {
      this.skipped++;
      return null;
    }
    if (++this.images > MAX_IMAGES) throw tooLarge('pictures', MAX_IMAGES);
    this.imageBytes += data.length;
    if (this.imageBytes > MAX_IMAGE_TOTAL) throw new Error(`the pictures of the document are more than ${mibOf(MAX_IMAGE_TOTAL)}`);
    try {
      return newImage(data, alt);
    } catch {
      this.skipped++;
      return null;
    }
  }

  table(tbl) {
    const t = { kind: 'table', rows: [], header: false };
    elementsOf(tbl, 'tr').forEach((tr, i) => {
      const row = [];
      for (const tc of elementsOf(tr, 'tc')) {
        let cell = [];
        for (const p of elementsOf(tc, 'p')) {
          let res;
          try {
            res = this.content(p);
          } catch {
            res = { inlines: [], images: [] };
          }
          this.skipped += res.images.length;
          if (cell.length > 0) cell.push(newInline('\n'));
          cell = cell.concat(res.inlines);
        }
        row.push(trimInlines(cell));
        const span = atoi(attrOfNode(childOf(childOf(tc, 'tcPr'), 'gridSpan'), 'val'));
        if (!Number.isNaN(span)) for (let k = 0; k < Math.min(span, 64) - 1; k++) row.push([]);
      }
      if (row.length > 0) t.rows.push(row);
      if (i === 0 && (childOf(childOf(tr, 'trPr'), 'tblHeader') || attrOfNode(childOf(childOf(tbl, 'tblPr'), 'tblLook'), 'firstRow') === '1')) t.header = true;
    });
    if (t.header && t.rows.length > 0) t.rows[0] = t.rows[0].map((cell) => unbold(cell));
    return t.rows.length > 0 ? t : null;
  }
}

function descendant(n, name, depth) {
  if (!n || depth > MAX_DEPTH) return null;
  for (const c of n.children) {
    if (c.name === name) return c;
    const found = descendant(c, name, depth + 1);
    if (found) return found;
  }
  return null;
}

// cleanPath is path.Clean.
function cleanPath(p) {
  const rooted = p.startsWith('/');
  const out = [];
  for (const part of p.split('/')) {
    if (part === '' || part === '.') continue;
    if (part === '..') {
      if (out.length > 0 && out[out.length - 1] !== '..') out.pop();
      else if (!rooted) out.push('..');
      continue;
    }
    out.push(part);
  }
  const joined = out.join('/');
  if (rooted) return '/' + joined;
  return joined === '' ? '.' : joined;
}

function mergeQuotes(blocks) {
  const out = [];
  for (const b of blocks) {
    const last = out[out.length - 1];
    if (last && b.kind === 'quote' && last.kind === 'quote') {
      last.blocks = last.blocks.concat(b.blocks);
      continue;
    }
    if (last && b.kind === 'code' && last.kind === 'code') {
      last.text += '\n' + b.text;
      continue;
    }
    out.push(b);
  }
  return out;
}

function nestItems(items, level) {
  const out = [];
  let i = 0;
  while (i < items.length) {
    const first = items[i];
    const cur = { kind: first.ordered ? 'numbered' : 'bullets', items: [], start: 0 };
    if (first.ordered) {
      cur.start = first.start;
      if (cur.start === 1) cur.start = 0;
    }
    while (i < items.length && items[i].level === level && items[i].ordered === first.ordered && (!first.ordered || items[i].numID === first.numID)) {
      let item = items[i].blocks;
      i++;
      let j = i;
      while (j < items.length && items[j].level > level) j++;
      if (j > i) {
        item = item.concat(nestItems(items.slice(i, j), level + 1));
        i = j;
      }
      cur.items.push(item);
    }
    out.push(cur);
  }
  return out;
}

function unbold(runs) {
  const all = runs.every((r) => r.bold);
  const out = runs.map((r) => ({ ...r }));
  if (all) for (const r of out) r.bold = false;
  return trimInlines(out);
}

export function readDOCX(data) {
  const pkg = new Package(data, LIMITS);
  if (!pkg.has('word/document.xml')) throw new Error(ERR_NOT_WORD);
  const r = new DocxReader(pkg);
  let root = r.part('word/_rels/document.xml.rels');
  if (root) for (const n of elementsOf(root, 'Relationship')) r.rels.set(attrOfNode(n, 'Id'), { target: attrOfNode(n, 'Target'), external: attrOfNode(n, 'TargetMode') === 'External' });
  root = r.part('word/styles.xml');
  if (root) for (const s of elementsOf(root, 'style')) r.styles.set(attrOfNode(s, 'styleId'), { name: attrOfNode(childOf(s, 'name'), 'val').toLowerCase(), basedOn: attrOfNode(childOf(s, 'basedOn'), 'val') });
  root = r.part('word/numbering.xml');
  if (root) {
    for (const a of elementsOf(root, 'abstractNum')) {
      const levels = new Map();
      for (const l of elementsOf(a, 'lvl')) {
        let n = atoi(attrOfNode(l, 'ilvl'));
        if (Number.isNaN(n)) n = 0;
        let start = 1;
        const s = atoi(attrOfNode(childOf(l, 'start'), 'val'));
        if (!Number.isNaN(s)) start = s;
        const fmt = attrOfNode(childOf(l, 'numFmt'), 'val');
        levels.set(n, { ordered: fmt !== 'bullet' && fmt !== 'none', start });
      }
      r.abstract.set(attrOfNode(a, 'abstractNumId'), levels);
    }
    for (const n of elementsOf(root, 'num')) {
      const id = attrOfNode(n, 'numId');
      r.nums.set(id, attrOfNode(childOf(n, 'abstractNumId'), 'val'));
      for (const o of elementsOf(n, 'lvlOverride')) {
        let lvl = atoi(attrOfNode(o, 'ilvl'));
        if (Number.isNaN(lvl)) lvl = 0;
        const s = atoi(attrOfNode(childOf(o, 'startOverride'), 'val'));
        if (!Number.isNaN(s)) {
          if (!r.overrides.has(id)) r.overrides.set(id, new Map());
          r.overrides.get(id).set(lvl, s);
        }
      }
    }
  }
  const body = r.part('word/document.xml');
  if (body.name !== 'document' || !childOf(body, 'body')) throw new Error('word/document.xml: this is not a Word document body');
  r.doc.blocks = r.blocks(childOf(body, 'body'), 0);
  if (r.skipped > 0) note(r.doc, `${r.skipped} pictures that are not PNG or JPEG, or are inside tables, were left out.`);
  let core = null;
  try {
    core = pkg.read('docProps/core.xml');
  } catch {
    core = null;
  }
  if (core !== null) {
    try {
      const sc = new XMLScanner(core, MAX_DEPTH);
      let field = '';
      for (;;) {
        const tok = sc.next();
        if (tok === null) break;
        if (tok.kind === 'start' && (tok.name === 'title' || tok.name === 'creator')) field = tok.name;
        else if (tok.kind === 'end') field = '';
        else if (tok.kind === 'text' && field === 'title') r.doc.title += tok.text;
        else if (tok.kind === 'text' && field === 'creator') r.doc.author += tok.text;
      }
    } catch {
      // the properties are optional
    }
  }
  for (const part of [['word/footnotes.xml', 'Footnotes and endnotes'], ['word/endnotes.xml', 'Footnotes and endnotes'], ['word/comments.xml', 'Comments']]) {
    let data2 = null;
    try {
      data2 = pkg.read(part[0]);
    } catch {
      data2 = null;
    }
    if (data2 === null) continue;
    try {
      const sc = new XMLScanner(data2, MAX_DEPTH);
      for (;;) {
        const tok = sc.next();
        if (tok === null) break;
        if (tok.kind === 'start' && ['footnote', 'endnote', 'comment'].includes(tok.name) && attrOfNode(tok, 'type') === '') {
          note(r.doc, `${part[1]} are not converted.`);
          break;
        }
      }
    } catch {
      // not worth a failure
    }
  }
  if (r.doc.blocks.length === 0) throw new Error(ERR_EMPTY);
  return r.doc;
}


const NS_W = 'http://schemas.openxmlformats.org/wordprocessingml/2006/main';
const NS_R = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';
const XML_HDR = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n';
const WORD_STYLES = XML_HDR + `<w:styles xmlns:w="` + NS_W + `"><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Calibri" w:cs="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/><w:lang w:val="en-US"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="259" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
	`<w:style w:type="character" w:default="1" w:styleId="DefaultParagraphFont"><w:name w:val="Default Paragraph Font"/><w:uiPriority w:val="1"/><w:semiHidden/></w:style>` +
	`<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/><w:uiPriority w:val="99"/><w:semiHidden/><w:tblPr><w:tblInd w:w="0" w:type="dxa"/><w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/></w:pPr><w:rPr><w:b/><w:sz w:val="40"/><w:szCs w:val="40"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="280" w:after="100"/><w:outlineLvl w:val="1"/></w:pPr><w:rPr><w:b/><w:sz w:val="32"/><w:szCs w:val="32"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="240" w:after="80"/><w:outlineLvl w:val="2"/></w:pPr><w:rPr><w:b/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading4"><w:name w:val="heading 4"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="200" w:after="60"/><w:outlineLvl w:val="3"/></w:pPr><w:rPr><w:b/><w:sz w:val="24"/><w:szCs w:val="24"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading5"><w:name w:val="heading 5"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="160" w:after="60"/><w:outlineLvl w:val="4"/></w:pPr><w:rPr><w:b/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading6"><w:name w:val="heading 6"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:keepNext/><w:spacing w:before="160" w:after="60"/><w:outlineLvl w:val="5"/></w:pPr><w:rPr><w:b/><w:i/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Quote"><w:name w:val="Quote"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/><w:pPr><w:pBdr><w:left w:val="single" w:sz="18" w:space="8" w:color="A6A6A6"/></w:pBdr><w:spacing w:after="120"/><w:ind w:left="567"/></w:pPr><w:rPr><w:i/><w:color w:val="404040"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Code"><w:name w:val="Code"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr><w:shd w:val="clear" w:color="auto" w:fill="F2F2F2"/><w:spacing w:after="0" w:line="240" w:lineRule="auto"/></w:pPr><w:rPr><w:rFonts w:ascii="Courier New" w:hAnsi="Courier New" w:cs="Courier New"/><w:sz w:val="19"/><w:szCs w:val="19"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:styleId="ListParagraph"><w:name w:val="List Paragraph"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr><w:spacing w:after="60"/><w:ind w:left="720"/></w:pPr></w:style>` +
	`<w:style w:type="character" w:styleId="Hyperlink"><w:name w:val="Hyperlink"/><w:basedOn w:val="DefaultParagraphFont"/><w:uiPriority w:val="99"/><w:unhideWhenUsed/><w:rPr><w:color w:val="0563C1"/><w:u w:val="single"/></w:rPr></w:style>` +
	`<w:style w:type="table" w:styleId="TableGrid"><w:name w:val="Table Grid"/><w:basedOn w:val="TableNormal"/><w:uiPriority w:val="39"/><w:pPr><w:spacing w:after="0" w:line="240" w:lineRule="auto"/></w:pPr><w:tblPr><w:tblBorders><w:top w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:left w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:bottom w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:right w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:insideH w:val="single" w:sz="4" w:space="0" w:color="808080"/><w:insideV w:val="single" w:sz="4" w:space="0" w:color="808080"/></w:tblBorders></w:tblPr></w:style></w:styles>`;

class DocxWriter {
  constructor(width) {
    this.b = '';
    this.rels = [];
    this.media = [];
    this.links = new Map();
    this.numbers = [];
    this.drawings = 0;
    this.width = width;
  }

  link(url) {
    if (this.links.has(url)) return this.links.get(url);
    const id = `rIdL${this.links.size + 1}`;
    this.links.set(url, id);
    this.rels.push(`<Relationship Id="${id}" Type="${NS_R}/hyperlink" Target="${escapeXML(url)}" TargetMode="External"/>`);
    return id;
  }

  runs(inlines, forceBold) {
    let b = '';
    for (const in_ of inlines) {
      if (in_.text === '') continue;
      let props = '';
      const link = safeLink(in_.link);
      if (link !== '') props += '<w:rStyle w:val="Hyperlink"/>';
      if (in_.code) props += '<w:rFonts w:ascii="Courier New" w:hAnsi="Courier New" w:cs="Courier New"/>';
      if (in_.bold || forceBold) props += '<w:b/>';
      if (in_.italic) props += '<w:i/>';
      if (in_.underline) props += '<w:u w:val="single"/>';
      let run = '<w:r>';
      if (props !== '') run += `<w:rPr>${props}</w:rPr>`;
      run += docxText(in_.text) + '</w:r>';
      if (link !== '') run = `<w:hyperlink r:id="${this.link(link)}" w:history="1">${run}</w:hyperlink>`;
      b += run;
    }
    return b;
  }

  paragraph(style, inlines, extra, forceBold) {
    this.b += '<w:p>';
    if (style !== '' || extra !== '') {
      this.b += '<w:pPr>';
      if (style !== '') this.b += `<w:pStyle w:val="${style}"/>`;
      this.b += `${extra}</w:pPr>`;
    }
    this.b += `${this.runs(inlines, forceBold)}</w:p>`;
  }

  image(img) {
    this.drawings++;
    const n = String(this.drawings);
    const ext = img.mime === MIME_JPEG ? 'jpeg' : 'png';
    const name = `image${n}.${ext}`;
    this.media.push({ name: `word/media/${name}`, data: img.data });
    const id = `rIdI${n}`;
    this.rels.push(`<Relationship Id="${id}" Type="${NS_R}/image" Target="media/${name}"/>`);
    let cx = img.width * 9525;
    let cy = img.height * 9525;
    if (cx > 5486400) {
      cy = Math.floor((cy * 5486400) / cx);
      cx = 5486400;
    }
    this.b +=
      `<w:p><w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="${cx}" cy="${cy}"/><wp:docPr id="${n}" name="Picture ${n}" descr="${escapeXML(img.alt || '')}"/>` +
      `<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic><pic:nvPicPr><pic:cNvPr id="0" name="${name}"/><pic:cNvPicPr/></pic:nvPicPr>` +
      `<pic:blipFill><a:blip r:embed="${id}"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>` +
      `<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="${cx}" cy="${cy}"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`;
  }

  list(b, level) {
    let numID = 1;
    if (b.kind === 'numbered') {
      this.numbers.push(Math.max(b.start || 0, 1));
      numID = this.numbers.length + 1;
    }
    const lvl = Math.min(level, 8);
    const numPr = `<w:numPr><w:ilvl w:val="${lvl}"/><w:numId w:val="${numID}"/></w:numPr>`;
    for (const item of b.items) {
      let rest = item;
      let first = [];
      if (item.length > 0 && item[0].kind === 'paragraph') {
        first = item[0].inlines;
        rest = item.slice(1);
      }
      this.paragraph('ListParagraph', first, numPr, false);
      for (const child of rest) {
        if (child.kind === 'bullets' || child.kind === 'numbered') this.list(child, level + 1);
        else if (child.kind === 'paragraph') this.paragraph('ListParagraph', child.inlines, `<w:ind w:left="${720 * (lvl + 1)}"/>`, false);
        else this.block(child, level + 1);
      }
    }
  }

  table(b) {
    let cols = 0;
    for (const row of b.rows) cols = Math.max(cols, row.length);
    if (cols === 0) return;
    const col = String(Math.floor(this.width / cols));
    this.b += `<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/><w:tblW w:w="5000" w:type="pct"/><w:tblLook w:val="04A0" w:firstRow="${b.header ? '1' : '0'}" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/></w:tblPr><w:tblGrid>`;
    for (let i = 0; i < cols; i++) this.b += `<w:gridCol w:w="${col}"/>`;
    this.b += '</w:tblGrid>';
    b.rows.forEach((row, i) => {
      this.b += '<w:tr>';
      if (i === 0 && b.header) this.b += '<w:trPr><w:tblHeader/></w:trPr>';
      for (let j = 0; j < cols; j++) {
        this.b += `<w:tc><w:tcPr><w:tcW w:w="${col}" w:type="dxa"/></w:tcPr>`;
        this.paragraph('', j < row.length ? row[j] : [], '', i === 0 && b.header);
        this.b += '</w:tc>';
      }
      this.b += '</w:tr>';
    });
    this.b += '</w:tbl><w:p/>';
  }

  block(b, level) {
    switch (b.kind) {
      case 'heading':
        this.paragraph(`Heading${Math.min(Math.max(b.level, 1), 6)}`, b.inlines, '', false);
        break;
      case 'paragraph':
        this.paragraph('', b.inlines, '', false);
        break;
      case 'code':
        for (const line of b.text.replace(/\r\n/g, '\n').split('\n')) this.paragraph('Code', [newInline(line)], '', false);
        break;
      case 'quote':
        for (const child of b.blocks) {
          if (child.kind === 'paragraph') this.paragraph('Quote', child.inlines, '', false);
          else this.block(child, level);
        }
        break;
      case 'bullets':
      case 'numbered':
        this.list(b, level);
        break;
      case 'table':
        this.table(b);
        break;
      case 'rule':
        this.b += '<w:p><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="808080"/></w:pBdr></w:pPr></w:p>';
        break;
      case 'image':
        if (b.image) this.image(b.image);
        break;
    }
  }
}

// docxText writes the text of a run, with tabs and line breaks as elements.
function docxText(s) {
  let b = '';
  let start = 0;
  const emit = (end) => {
    if (end > start) b += `<w:t xml:space="preserve">${escapeXML(s.slice(start, end))}</w:t>`;
  };
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === '\n') {
      emit(i);
      b += '<w:br/>';
      start = i + 1;
    } else if (c === '\t') {
      emit(i);
      b += '<w:tab/>';
      start = i + 1;
    } else if (c === '\r') {
      emit(i);
      start = i + 1;
    }
  }
  emit(s.length);
  return b;
}

function numberingXML(starts) {
  let b = `${XML_HDR}<w:numbering xmlns:w="${NS_W}">`;
  ['bullet', 'decimal'].forEach((fmtName, abs) => {
    b += `<w:abstractNum w:abstractNumId="${abs}"><w:multiLevelType w:val="hybridMultilevel"/>`;
    for (let l = 0; l < 9; l++) {
      const text = fmtName === 'decimal' ? `%${l + 1}.` : '•';
      b += `<w:lvl w:ilvl="${l}"><w:start w:val="1"/><w:numFmt w:val="${fmtName}"/><w:lvlText w:val="${text}"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="${720 * (l + 1)}" w:hanging="360"/></w:pPr></w:lvl>`;
    }
    b += '</w:abstractNum>';
  });
  b += '<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>';
  starts.forEach((start, i) => {
    b += `<w:num w:numId="${i + 2}"><w:abstractNumId w:val="1"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="${start}"/></w:lvlOverride></w:num>`;
  });
  return b + '</w:numbering>';
}

export async function writeDOCX(doc, opt = {}) {
  const w = new DocxWriter(opt.pageSize === 'letter' ? 9360 : 9026);
  const [pgW, pgH] = opt.pageSize === 'letter' ? [12240, 15840] : [11906, 16838];
  w.b = `${XML_HDR}<w:document xmlns:w="${NS_W}" xmlns:r="${NS_R}" xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><w:body>`;
  for (const b of doc.blocks) w.block(b, 0);
  w.b += `<w:sectPr><w:pgSz w:w="${pgW}" w:h="${pgH}"/><w:pgMar w:top="1440" w:right="1440" w:bottom="1440" w:left="1440" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`;
  const rels = `${XML_HDR}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rIdS" Type="${NS_R}/styles" Target="styles.xml"/><Relationship Id="rIdN" Type="${NS_R}/numbering" Target="numbering.xml"/>${w.rels.join('')}</Relationships>`;
  const types =
    `${XML_HDR}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Default Extension="jpeg" ContentType="image/jpeg"/>` +
    '<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/><Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/><Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/><Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/></Types>';
  const root = `${XML_HDR}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="${NS_R}/officeDocument" Target="word/document.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/></Relationships>`;
  const core = `${XML_HDR}<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>${escapeXML(doc.title)}</dc:title><dc:creator>${escapeXML(doc.author)}</dc:creator></cp:coreProperties>`;
  const enc = (s) => utf8Encoder.encode(s);
  const files = [
    { name: '[Content_Types].xml', data: enc(types) },
    { name: '_rels/.rels', data: enc(root) },
    { name: 'word/document.xml', data: enc(w.b) },
    { name: 'word/styles.xml', data: enc(WORD_STYLES) },
    { name: 'word/numbering.xml', data: enc(numberingXML(w.numbers)) },
    { name: 'word/_rels/document.xml.rels', data: enc(rels) },
    { name: 'docProps/core.xml', data: enc(core) },
  ];
  return { data: await writeZip(files.concat(w.media), !!opt.store), notes: [] };
}


// --- Markdown ------------------------------------------------------------------------------

const RE_FENCE = /^ {0,3}(`{3,}|~{3,})[ \t]*([^`\t\n\f\r ]*)[^`]*$/;
const RE_ATX = /^ {0,3}(#{1,6})(?:[ \t]+([^\n]*?))?(?:[ \t]+#+)?[ \t]*$/;
const RE_RULE = /^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$/;
const RE_QUOTE = /^ {0,3}>/;
const RE_ITEM = /^( {0,3})([-+*]|[0-9]{1,9}[.)])(?:([ \t]+)([^\n]*)|$)/;
const RE_SETEXT = /^ {0,3}(=+|-+)[ \t]*$/;
const RE_SEPARATOR = /^[ \t]*\|?[ \t]*:?-+:?[ \t]*(?:\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$/;
const RE_ENTITY = /^&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,8});/;
const RE_TAG = /^<(\/?)([A-Za-z][A-Za-z0-9]*)(?:[ \t\n][^<>]*)?(\/?)>/;
const RE_AUTOLINK = /^<((?:https?|mailto|tel):[^\t\n\f\r <>]+)>/;
const RE_DATA_URI = /^data:image\/(png|jpeg);base64,([A-Za-z0-9+/]+={0,2})$/;
const RE_LONE_PIC = /^!\[([^\]]*)\]\(([^()\t\n\f\r ]+)(?:[\t\n\f\r ]+"[^"]*")?\)$/;
const MD_WS = ' \t\n\r\f\v\u00a0\u0085\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000';
const ASCII_PUNCT = '!"#$%&\'()*+,-./:;<=>?@[\\]^_`{|}~';
const isMdWS = (r) => r !== '' && MD_WS.includes(r);
const isMdPunct = (r) => r !== '' && /^[\p{P}\p{S}]$/u.test(r);
const groups = (m) => (m ? Array.from(m, (x) => x ?? '') : null);
const indentOf = (line) => {
  let n = 0;
  while (n < line.length && line[n] === ' ') n++;
  return n;
};
const isBlankLine = (line) => goTrim(line) === '';
const runeAt = (s, i) => (i >= s.length ? '' : String.fromCodePoint(s.codePointAt(i)));
const runeBefore = (s, i) => {
  if (i <= 0) return '';
  const lo = s.charCodeAt(i - 1);
  if (lo >= 0xdc00 && lo <= 0xdfff && i >= 2) {
    const hi = s.charCodeAt(i - 2);
    if (hi >= 0xd800 && hi <= 0xdbff) return s.slice(i - 2, i);
  }
  return s[i - 1];
};

const NAMED_ENTITIES = {
  amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: '\u00a0', copy: '©', reg: '®', trade: '™',
  hellip: '…', mdash: '—', ndash: '–', lsquo: '‘', rsquo: '’', ldquo: '“', rdquo: '”', sbquo: '‚', bdquo: '„',
  bull: '•', middot: '·', laquo: '«', raquo: '»', euro: '€', pound: '£', yen: '¥', cent: '¢', sect: '§',
  para: '¶', deg: '°', plusmn: '±', times: '×', divide: '÷', frac12: '½', frac14: '¼', frac34: '¾',
  larr: '←', rarr: '→', uarr: '↑', darr: '↓', harr: '↔', hearts: '♥', check: '✓', dagger: '†', Dagger: '‡',
  permil: '‰', prime: '′', Prime: '″', infin: '∞', ne: '≠', le: '≤', ge: '≥', micro: 'µ', iexcl: '¡', iquest: '¿',
  szlig: 'ß', agrave: 'à', aacute: 'á', acirc: 'â', atilde: 'ã', auml: 'ä', aring: 'å', aelig: 'æ', ccedil: 'ç',
  egrave: 'è', eacute: 'é', ecirc: 'ê', euml: 'ë', igrave: 'ì', iacute: 'í', icirc: 'î', iuml: 'ï', ntilde: 'ñ',
  ograve: 'ò', oacute: 'ó', ocirc: 'ô', otilde: 'õ', ouml: 'ö', oslash: 'ø', ugrave: 'ù', uacute: 'ú', ucirc: 'û',
  uuml: 'ü', yacute: 'ý', yuml: 'ÿ', Agrave: 'À', Aacute: 'Á', Acirc: 'Â', Atilde: 'Ã', Auml: 'Ä', Aring: 'Å',
  AElig: 'Æ', Ccedil: 'Ç', Egrave: 'È', Eacute: 'É', Ecirc: 'Ê', Euml: 'Ë', Igrave: 'Ì', Iacute: 'Í', Icirc: 'Î',
  Iuml: 'Ï', Ntilde: 'Ñ', Ograve: 'Ò', Oacute: 'Ó', Ocirc: 'Ô', Otilde: 'Õ', Ouml: 'Ö', Oslash: 'Ø', Ugrave: 'Ù',
  Uacute: 'Ú', Ucirc: 'Û', Uuml: 'Ü', Yacute: 'Ý', ensp: '\u2002', emsp: '\u2003', thinsp: '\u2009', shy: '\u00ad',
};

function decodeEntity(e) {
  const body = e.slice(1, -1);
  if (body[0] === '#') {
    const n = body[1] === 'x' || body[1] === 'X' ? parseInt(body.slice(2), 16) : parseInt(body.slice(1), 10);
    if (!Number.isFinite(n) || n === 0 || n > 0x10ffff || (n >= 0xd800 && n <= 0xdfff)) return ['\uFFFD', true];
    return [String.fromCodePoint(n), true];
  }
  return Object.prototype.hasOwnProperty.call(NAMED_ENTITIES, body) ? [NAMED_ENTITIES[body], true] : ['', false];
}

function decodeEntities(s) {
  if (!s.includes('&')) return s;
  let b = '';
  for (let i = 0; i < s.length; ) {
    if (s[i] === '&') {
      const m = RE_ENTITY.exec(s.slice(i));
      if (m) {
        const [d, ok] = decodeEntity(m[0]);
        if (ok) {
          b += d;
          i += m[0].length;
          continue;
        }
      }
    }
    b += s[i];
    i++;
  }
  return b;
}

const startsBlock = (line) => {
  if (RE_FENCE.test(line) || RE_ATX.test(line) || RE_RULE.test(line) || RE_QUOTE.test(line)) return true;
  const m = groups(RE_ITEM.exec(line));
  if (m && m[4] !== '') return m[2] === '-' || m[2] === '+' || m[2] === '*' || m[2].startsWith('1');
  return false;
};

function splitRow(line) {
  line = goTrim(line);
  if (line.startsWith('|')) line = line.slice(1);
  const cells = [];
  let cur = '';
  for (let i = 0; i < line.length; i++) {
    if (line[i] === '\\' && i + 1 < line.length && line[i + 1] === '|') {
      cur += '\\|';
      i++;
    } else if (line[i] === '|') {
      cells.push(goTrim(cur));
      cur = '';
    } else {
      cur += line[i];
    }
  }
  const rest = goTrim(cur);
  if (rest !== '' || cells.length === 0) cells.push(rest);
  return cells;
}

function decodeBase64(s) {
  if (s.length % 4 !== 0) return null;
  try {
    const bin = atob(s);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  } catch {
    return null;
  }
}

class MdReader {
  constructor(doc) {
    this.doc = doc;
    this.blocks = 0;
    this.images = 0;
    this.imgSize = 0;
    this.inlined = 0;
  }

  add(out, b) {
    if (++this.blocks > MAX_BLOCKS) throw tooLarge('blocks', MAX_BLOCKS);
    out.push(b);
  }

  dataImage(src, alt) {
    const m = RE_DATA_URI.exec(src);
    if (!m || m[2].length > Math.floor((MAX_IMAGE_BYTES * 4) / 3) + 8 || this.images >= MAX_IMAGES) return null;
    const data = decodeBase64(m[2]);
    if (!data || this.imgSize + data.length > MAX_IMAGE_TOTAL) return null;
    let img;
    try {
      img = newImage(data, alt);
    } catch {
      return null;
    }
    this.images++;
    this.imgSize += data.length;
    return img;
  }

  lonePicture(text) {
    const m = RE_LONE_PIC.exec(goTrim(text));
    if (!m) return null;
    return this.dataImage(m[2], m[1]);
  }

  parse(lines, depth) {
    const out = [];
    let i = 0;
    while (i < lines.length) {
      const line = lines[i];
      if (isBlankLine(line)) {
        i++;
        continue;
      }
      if (goTrim(line).startsWith('<!--')) {
        while (i < lines.length && !lines[i].includes('-->')) i++;
        i++;
        continue;
      }
      let m = groups(RE_FENCE.exec(line));
      if (m) {
        const fence = m[1];
        const lang = m[2];
        i++;
        let body = [];
        while (i < lines.length) {
          const t = goTrim(lines[i]);
          if (t.startsWith(fence) && trimLeftChars(t, fence[0]) === '' && t.length >= fence.length) {
            i++;
            break;
          }
          body.push(lines[i]);
          i++;
        }
        const n = indentOf(line);
        if (n > 0) body = body.map((b) => b.slice(Math.min(n, indentOf(b))));
        this.add(out, { kind: 'code', text: body.join('\n'), lang });
        continue;
      }
      m = groups(RE_ATX.exec(line));
      if (m) {
        const inl = this.inline(m[2], false);
        if (!blank(inl)) this.add(out, { kind: 'heading', level: m[1].length, inlines: trimInlines(inl) });
        i++;
        continue;
      }
      if (RE_RULE.test(line)) {
        this.add(out, { kind: 'rule' });
        i++;
        continue;
      }
      if (RE_QUOTE.test(line)) {
        const inner = [];
        while (i < lines.length && !isBlankLine(lines[i])) {
          let l = lines[i];
          if (RE_QUOTE.test(l)) {
            l = trimLeftChars(l, ' ');
            l = l.slice(1);
            if (l.startsWith(' ')) l = l.slice(1);
          } else if (startsBlock(l)) {
            break;
          }
          inner.push(l);
          i++;
        }
        let children;
        if (depth < MAX_NEST) children = this.parse(inner, depth + 1);
        else children = [{ kind: 'paragraph', inlines: trimInlines(this.inline(inner.join('\n'), true)) }];
        this.add(out, { kind: 'quote', blocks: children });
        continue;
      }
      m = groups(RE_ITEM.exec(line));
      if (m && !RE_RULE.test(line)) {
        i = this.list(lines, i, depth, out);
        continue;
      }
      if (indentOf(line) >= 4) {
        let body = [];
        while (i < lines.length && (indentOf(lines[i]) >= 4 || isBlankLine(lines[i]))) {
          body.push(lines[i].startsWith('    ') ? lines[i].slice(4) : lines[i]);
          i++;
        }
        while (body.length > 0 && isBlankLine(body[body.length - 1])) body = body.slice(0, -1);
        this.add(out, { kind: 'code', text: body.join('\n') });
        continue;
      }
      if (line.includes('|') && i + 1 < lines.length && RE_SEPARATOR.test(lines[i + 1]) && lines[i + 1].includes('-')) {
        const head = splitRow(line);
        const sep = splitRow(lines[i + 1]);
        if (sep.length === head.length) {
          const t = { kind: 'table', header: true, rows: [] };
          const row = (cells) => {
            const r = head.map((_, k) => (k < cells.length ? trimInlines(this.inline(cells[k].split('\\|').join('|'), false)) : []));
            t.rows.push(r);
          };
          row(head);
          i += 2;
          while (i < lines.length && !isBlankLine(lines[i]) && lines[i].includes('|') && t.rows.length < 100000) {
            row(splitRow(lines[i]));
            i++;
          }
          this.add(out, t);
          continue;
        }
      }
      // A paragraph, or a setext heading.
      const para = [];
      let level = 0;
      while (i < lines.length && !isBlankLine(lines[i])) {
        if (para.length > 0) {
          const sm = groups(RE_SETEXT.exec(lines[i]));
          if (sm) {
            level = sm[1][0] === '-' ? 2 : 1;
            i++;
            break;
          }
          if (startsBlock(lines[i]) || (indentOf(lines[i]) < 4 && lines[i].includes('|') && i + 1 < lines.length && RE_SEPARATOR.test(lines[i + 1]) && lines[i + 1].includes('-') && lines[i + 1].includes('|'))) break;
        }
        para.push(trimLeftChars(lines[i], ' '));
        i++;
      }
      const text = para.join('\n');
      if (level > 0) {
        this.add(out, { kind: 'heading', level, inlines: trimInlines(this.inline(text, false)) });
        continue;
      }
      const img = this.lonePicture(text);
      if (img) {
        this.add(out, { kind: 'image', image: img });
        continue;
      }
      const inl = trimInlines(this.inline(text, true));
      if (!blank(inl)) this.add(out, { kind: 'paragraph', inlines: inl });
    }
    return out;
  }

  list(lines, i, depth, out) {
    const first = groups(RE_ITEM.exec(lines[i]));
    const ordered = first[2][0] >= '0' && first[2][0] <= '9';
    const b = { kind: ordered ? 'numbered' : 'bullets', items: [], start: 0 };
    if (ordered) {
      const n = atoi(first[2].slice(0, -1));
      b.start = Number.isNaN(n) ? 0 : n;
      if (b.start === 1) b.start = 0;
    }
    while (i < lines.length) {
      const m = groups(RE_ITEM.exec(lines[i]));
      if (!m || RE_RULE.test(lines[i]) || (m[2][0] >= '0' && m[2][0] <= '9') !== ordered) break;
      const marker = m[1].length + m[2].length;
      let gap = m[3].length;
      if (gap > 4 || m[4] === '') gap = 1;
      const content = marker + gap;
      let item = [m[4]];
      if (m[4] !== '' && m[3].length > 4) item = [' '.repeat(m[3].length - 1) + m[4]];
      i++;
      while (i < lines.length) {
        const l = lines[i];
        if (isBlankLine(l)) {
          let j = i;
          while (j < lines.length && isBlankLine(lines[j])) j++;
          if (j < lines.length && indentOf(lines[j]) >= content) {
            for (; i < j; i++) item.push('');
            continue;
          }
          break;
        }
        if (indentOf(l) >= content) {
          item.push(l.slice(content));
          i++;
          continue;
        }
        if (startsBlock(l) || RE_ITEM.test(l) || item.length === 0 || isBlankLine(item[item.length - 1])) break;
        item.push(trimLeftChars(l, ' '));
        i++;
      }
      let blocks = [];
      if (depth < MAX_NEST) {
        blocks = this.parse(item, depth + 1);
      } else {
        const text = item.join('\n');
        if (!isBlankLine(text)) blocks = [{ kind: 'paragraph', inlines: trimInlines(this.inline(text, true)) }];
      }
      b.items.push(blocks);
      this.blocks += blocks.length + 1;
      if (this.blocks > MAX_BLOCKS) throw tooLarge('blocks', MAX_BLOCKS);
      let j = i;
      while (j < lines.length && isBlankLine(lines[j])) j++;
      if (j < lines.length && j > i) {
        const m2 = groups(RE_ITEM.exec(lines[j]));
        if (m2 && !RE_RULE.test(lines[j]) && (m2[2][0] >= '0' && m2[2][0] <= '9') === ordered && indentOf(lines[j]) < content) i = j;
      }
    }
    out.push(b);
    return i;
  }

  inline(text, soft) {
    return this.inlineIn(text, newInline(''), 0);
  }

  inlineIn(text, base, depth) {
    const nodes = [];
    const lit = new LitBuffer();
    // What the scans for links may read in all, so that text made of brackets
    // that never close cannot make reading quadratic. Past it, a bracket is text.
    const budget = { left: 16 * text.length + 1024 };
    const flush = () => {
      if (lit.length > 0) {
        nodes.push({ text: lit.take(), inlines: null, ch: '', count: 0, orig: 0, open: false, cls: false, opens: [0, 0], closes: [0, 0], underline: 0, atom: false });
      }
    };
    const node = (o) => ({ text: '', inlines: null, ch: '', count: 0, orig: 0, open: false, cls: false, opens: [0, 0], closes: [0, 0], underline: 0, atom: false, ...o });
    for (let i = 0; i < text.length; ) {
      const c = text[i];
      if (c === '\\' && i + 1 < text.length && text[i + 1] === '\n') {
        lit.add('\n');
        i += 2;
        while (i < text.length && text[i] === ' ') i++;
      } else if (c === '\\' && i + 1 < text.length && ASCII_PUNCT.includes(text[i + 1])) {
        lit.add(text[i + 1]);
        i += 2;
      } else if (c === '\n') {
        lit.add(lit.trimSpaces() >= 2 ? '\n' : ' ');
        i++;
        while (i < text.length && text[i] === ' ') i++;
      } else if (c === '&') {
        const m = RE_ENTITY.exec(text.slice(i));
        if (m) {
          const [d, ok] = decodeEntity(m[0]);
          if (ok) {
            lit.add(d);
            i += m[0].length;
            continue;
          }
        }
        lit.add(c);
        i++;
      } else if (c === '`') {
        let n = 0;
        while (i + n < text.length && text[i + n] === '`') n++;
        let end = -1;
        for (let j = i + n; j < text.length; ) {
          let k = text.indexOf('`', j);
          if (k < 0) break;
          let m = 0;
          while (k + m < text.length && text[k + m] === '`') m++;
          if (m === n) {
            end = k;
            break;
          }
          j = k + m;
        }
        if (end < 0) {
          lit.add(text.slice(i, i + n));
          i += n;
          continue;
        }
        flush();
        let code = text.slice(i + n, end).replace(/\n/g, ' ');
        if (code.length > 2 && code[0] === ' ' && code[code.length - 1] === ' ' && trimLeftChars(code, ' ') !== '') code = code.slice(1, -1);
        nodes.push(node({ inlines: [{ ...base, text: code, code: true }], atom: true }));
        i = end + n;
      } else if (c === '<') {
        let m = RE_AUTOLINK.exec(text.slice(i));
        if (m) {
          flush();
          nodes.push(node({ inlines: [{ ...base, text: m[1], link: safeLink(m[1]) }], atom: true }));
          i += m[0].length;
          continue;
        }
        m = groups(RE_TAG.exec(text.slice(i)));
        if (m) {
          flush();
          const name = m[2].toLowerCase();
          if (name === 'br') {
            lit.add('\n');
          } else if (name === 'u' || name === 'ins') {
            nodes.push(node({ underline: m[1] === '/' ? -1 : 1, atom: true }));
          } else if (['b', 'strong', 'i', 'em'].includes(name)) {
            const idx = name === 'i' || name === 'em' ? 1 : 0;
            const n = node({ atom: true });
            if (m[1] === '/') n.closes[idx] = 1;
            else n.opens[idx] = 1;
            nodes.push(n);
          }
          i += m[0].length;
          note(this.doc, 'Raw HTML in the Markdown was reduced to its text.');
          continue;
        }
        lit.add(c);
        i++;
      } else if ((c === '!' && i + 1 < text.length && text[i + 1] === '[') || c === '[') {
        const isImage = c === '!';
        const start = i;
        if (isImage) i++;
        const lk = linkAt(text, i, budget);
        if (!lk) {
          lit.add(text.slice(start, start + 1));
          i = start + 1;
          continue;
        }
        flush();
        if (isImage) {
          this.inlined++;
          nodes.push(node({ inlines: [{ ...base, text: lk.label }], atom: true }));
        } else {
          const link = safeLink(lk.dest);
          let inner;
          if (depth < 8) inner = this.inlineIn(lk.label, { ...base, link }, depth + 1);
          else inner = [{ ...base, text: lk.label }];
          nodes.push(node({ inlines: inner, atom: true }));
        }
        i = lk.end;
      } else if (c === '*' || c === '_' || c === '~') {
        let n = 0;
        while (i + n < text.length && text[i + n] === c) n++;
        if (c === '~' && n !== 2) {
          lit.add(text.slice(i, i + n));
          i += n;
          continue;
        }
        flush();
        let nextR = i + n >= text.length ? ' ' : runeAt(text, i + n);
        const pr = i === 0 ? ' ' : runeBefore(text, i);
        const left = !isMdWS(nextR) && (!isMdPunct(nextR) || isMdWS(pr) || isMdPunct(pr));
        const right = !isMdWS(pr) && (!isMdPunct(pr) || isMdWS(nextR) || isMdPunct(nextR));
        const nd = node({ ch: c, count: n, orig: n });
        if (c === '_') {
          nd.open = left && (!right || isMdPunct(pr));
          nd.cls = right && (!left || isMdPunct(nextR));
        } else {
          nd.open = left;
          nd.cls = right;
        }
        nodes.push(nd);
        i += n;
      } else {
        const r = runeAt(text, i);
        lit.add(r);
        i += r.length;
      }
    }
    flush();
    resolveEmphasis(nodes);

    let out = [];
    let bold = 0;
    let italic = 0;
    let under = 0;
    const emit = (s) => {
      if (s !== '') out.push({ ...base, text: s, bold: base.bold || bold > 0, italic: base.italic || italic > 0, underline: base.underline || under > 0 });
    };
    for (const n of nodes) {
      if (n.atom && n.inlines !== null) {
        for (const in_ of n.inlines) out.push({ ...in_, bold: in_.bold || bold > 0, italic: in_.italic || italic > 0, underline: in_.underline || under > 0 });
      } else if (n.atom) {
        under = Math.max(0, under + n.underline);
        bold = Math.max(0, bold + n.opens[0] - n.closes[0]);
        italic = Math.max(0, italic + n.opens[1] - n.closes[1]);
      } else if (n.ch !== '') {
        emit(n.ch.repeat(n.count));
        bold += n.opens[0] - n.closes[0];
        italic += n.opens[1] - n.closes[1];
      } else {
        emit(n.text);
      }
    }
    return merge(out);
  }
}

// linkAt reads [label](destination "title") at text[i], which is a [. Every
// step it takes is paid from budget.left; when that is spent it finds no link.
function linkAt(text, i, budget) {
  const spend = (n) => {
    budget.left -= n;
    return budget.left >= 0;
  };
  if (!spend(1)) return null;
  let depth = 0;
  let j = i;
  for (; j < text.length; j++) {
    if (!spend(1)) return null;
    const ch = text[j];
    if (ch === '\\') {
      j++;
    } else if (ch === '`') {
      let n = 0;
      while (j + n < text.length && text[j + n] === '`') n++;
      if (!spend(n)) return null;
      const k = text.indexOf('`'.repeat(n), j + n);
      if (k >= 0) {
        if (!spend(k - j)) return null;
        j += k - j + n - 1;
      } else {
        if (!spend(text.length - (j + n))) return null;
        j += n - 1;
      }
    } else if (ch === '[') {
      depth++;
    } else if (ch === ']') {
      depth--;
    }
    if (depth === 0) break;
  }
  if (j >= text.length || text[j] !== ']' || j + 1 >= text.length || text[j + 1] !== '(') return null;
  const label = text.slice(i + 1, j);
  let k = j + 2;
  while (k < text.length && (text[k] === ' ' || text[k] === '\n')) {
    if (!spend(1)) return null;
    k++;
  }
  let dest = '';
  if (k < text.length && text[k] === '<') {
    const e = text.indexOf('>', k);
    if (e < 0) {
      spend(text.length - k);
      return null;
    }
    if (!spend(2 * (e - k)) || /[\n<]/.test(text.slice(k, e))) return null;
    dest = text.slice(k + 1, e);
    k = e + 1;
  } else {
    let parens = 0;
    const s = k;
    while (k < text.length && text[k] !== ' ' && text[k] !== '\n') {
      if (!spend(1)) return null;
      if (text[k] === '\\' && k + 1 < text.length) {
        k++;
      } else if (text[k] === '(') {
        parens++;
      } else if (text[k] === ')') {
        if (parens === 0) break;
        parens--;
      }
      k++;
    }
    dest = text.slice(s, k);
  }
  while (k < text.length && (text[k] === ' ' || text[k] === '\n')) {
    if (!spend(1)) return null;
    k++;
  }
  if (k < text.length && (text[k] === '"' || text[k] === "'" || text[k] === '(')) {
    const closer = { '"': '"', "'": "'", '(': ')' }[text[k]];
    const e = text.indexOf(closer, k + 1);
    if (e < 0) {
      spend(text.length - k);
      return null;
    }
    if (!spend(e - k - 1)) return null;
    k = e + 1;
    while (k < text.length && (text[k] === ' ' || text[k] === '\n')) {
      if (!spend(1)) return null;
      k++;
    }
  }
  if (k >= text.length || text[k] !== ')') return null;
  return { label, dest: dest.split('\\').join(''), end: k + 1 };
}

// LitBuffer collects literal text. Trimming the spaces at its end costs no more
// than the spaces, however much text came before: a string that is added to
// and read over and over would be copied each time.
class LitBuffer {
  constructor() {
    this.parts = [];
    this.length = 0;
  }

  add(s) {
    if (s.length === 0) return;
    this.parts.push(s);
    this.length += s.length;
  }

  // trimSpaces removes the spaces at the end and says how many there were.
  trimSpaces() {
    let removed = 0;
    while (this.parts.length > 0) {
      const last = this.parts[this.parts.length - 1];
      let n = last.length;
      while (n > 0 && last.charCodeAt(n - 1) === 32) n--;
      removed += last.length - n;
      this.length -= last.length - n;
      if (n === 0) {
        this.parts.pop();
        continue;
      }
      if (n < last.length) this.parts[this.parts.length - 1] = last.slice(0, n);
      break;
    }
    return removed;
  }

  take() {
    const s = this.parts.join('');
    this.parts = [];
    this.length = 0;
    return s;
  }
}

function resolveEmphasis(nodes) {
  let stack = [];
  for (let ci = 0; ci < nodes.length; ci++) {
    const c = nodes[ci];
    if (c.ch === '' || !c.cls) {
      if (c.ch !== '' && c.open) stack.push(ci);
      continue;
    }
    while (c.count > 0 && c.cls) {
      let found = -1;
      for (let si = stack.length - 1; si >= 0; si--) {
        const o = nodes[stack[si]];
        if (o.ch !== c.ch || !o.open || o.count === 0) continue;
        if ((o.cls || c.open) && (o.orig + c.orig) % 3 === 0 && (o.orig % 3 !== 0 || c.orig % 3 !== 0)) continue;
        if (c.ch === '~' && (o.count !== 2 || c.count !== 2)) continue;
        found = si;
        break;
      }
      if (found < 0) break;
      const o = nodes[stack[found]];
      let use = 1;
      if (c.ch === '~') use = 2;
      else if (o.count >= 2 && c.count >= 2) use = 2;
      if (c.ch !== '~') {
        o.opens[2 - use] += 1;
        c.closes[2 - use] += 1;
      }
      o.count -= use;
      c.count -= use;
      stack.length = found + 1;
      if (o.count === 0) stack.length = found;
    }
    if (c.count > 0 && c.open) stack.push(ci);
  }
}

export function parseMarkdown(text) {
  text = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  const lines = text.split('\n');
  let fence = '';
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i];
    if (fence !== '') {
      const t = goTrim(l);
      if (t.startsWith(fence) && trimLeftChars(t, fence[0]) === '') fence = '';
      continue;
    }
    const fm = RE_FENCE.exec(l);
    if (fm) {
      fence = fm[1];
      continue;
    }
    let j = 0;
    while (j < l.length && l[j] === '\t') j++;
    if (j > 0) lines[i] = '    '.repeat(j) + l.slice(j);
  }
  const doc = newDoc();
  const r = new MdReader(doc);
  const blocks = r.parse(lines, 0);
  doc.blocks = blocks;
  if (r.inlined > 0) note(doc, 'Pictures inside a line of text, and pictures that are not embedded PNG or JPEG data, were reduced to their description.');
  if (blocks.length === 0) throw new Error(ERR_EMPTY);
  return doc;
}


// --- HTML (reading) ------------------------------------------------------------------------

const HTML_VOID = new Set(['br', 'hr', 'img', 'meta', 'link', 'input', 'area', 'base', 'col', 'embed', 'source', 'track', 'wbr', 'param']);
const HTML_SKIP = new Set(['script', 'style', 'template', 'svg', 'math', 'iframe', 'object', 'canvas', 'audio', 'video', 'noscript', 'select', 'button', 'textarea', 'input', 'datalist', 'head']);
const HTML_RAW = new Set(['script', 'style', 'textarea', 'title']);
const HTML_CONTAINERS = new Set(['div', 'section', 'article', 'main', 'header', 'footer', 'nav', 'aside', 'figure', 'figcaption', 'details', 'summary', 'form', 'fieldset', 'address', 'body', 'html', 'dl', 'dd', 'dt', 'center', 'hgroup', '#root', 'caption', 'legend']);
const MAX_HTML_DEPTH = 200;
const P_CLOSERS = new Set(['p', 'div', 'ul', 'ol', 'dl', 'table', 'pre', 'blockquote', 'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'hr', 'section', 'article', 'aside', 'header', 'footer', 'nav', 'figure', 'form', 'fieldset', 'address', 'main']);

function htmlCloses(open, tag) {
  switch (tag) {
    case 'li':
      return open === 'li';
    case 'dt':
    case 'dd':
      return open === 'dt' || open === 'dd';
    case 'tr':
      return open === 'tr' || open === 'td' || open === 'th';
    case 'td':
    case 'th':
      return open === 'td' || open === 'th';
    case 'thead':
    case 'tbody':
    case 'tfoot':
      return ['thead', 'tbody', 'tfoot', 'tr', 'td', 'th'].includes(open);
    case 'option':
      return open === 'option';
  }
  return open === 'p' && P_CLOSERS.has(tag);
}

const isSpaceByte = (c) => c === ' ' || c === '\t' || c === '\n' || c === '\r' || c === '\f';

// indexFold finds a lower-case ASCII word in a text, ignoring the case of the text.
function indexFold(s, word) {
  for (let i = 0; i + word.length <= s.length; i++) {
    let j = 0;
    while (j < word.length) {
      let c = s.charCodeAt(i + j);
      if (c >= 65 && c <= 90) c += 32;
      if (c !== word.charCodeAt(j)) break;
      j++;
    }
    if (j === word.length) return i;
  }
  return -1;
}

function parseHTMLTree(src) {
  const root = { tag: '#root', text: '', attrs: {}, children: [] };
  const stack = [root];
  let nodes = 0;
  const add = (n) => {
    if (++nodes > MAX_NODES) throw tooLarge('elements', MAX_NODES);
    stack[stack.length - 1].children.push(n);
  };
  const text = (s) => {
    if (s !== '') add({ tag: '', text: decodeEntities(s), attrs: {}, children: [] });
  };
  let i = 0;
  while (i < src.length) {
    const lt = src.indexOf('<', i);
    if (lt < 0) {
      text(src.slice(i));
      break;
    }
    if (lt > i) {
      text(src.slice(i, lt));
      i = lt;
    }
    const rest = src.slice(i);
    if (rest.startsWith('<!--')) {
      const e = rest.indexOf('-->', 4);
      i = e < 0 ? src.length : i + e + 3;
      continue;
    }
    if (rest.startsWith('<!') || rest.startsWith('<?')) {
      const e = rest.indexOf('>');
      i = e < 0 ? src.length : i + e + 1;
      continue;
    }
    const closing = rest.length > 1 && rest[1] === '/';
    const p = closing ? 2 : 1;
    if (p >= rest.length || !/[A-Za-z]/.test(rest[p])) {
      text('<');
      i++;
      continue;
    }
    let q = p;
    while (q < rest.length && !isSpaceByte(rest[q]) && rest[q] !== '>' && rest[q] !== '/') q++;
    const tag = rest.slice(p, q).toLowerCase();
    const attrs = Object.create(null);
    let nAttrs = 0;
    let selfClose = false;
    while (q < rest.length && rest[q] !== '>') {
      if (isSpaceByte(rest[q])) {
        q++;
      } else if (rest[q] === '/') {
        selfClose = true;
        q++;
      } else {
        selfClose = false;
        const s = q;
        while (q < rest.length && !isSpaceByte(rest[q]) && rest[q] !== '=' && rest[q] !== '>' && rest[q] !== '/') q++;
        const name = rest.slice(s, q).toLowerCase();
        while (q < rest.length && isSpaceByte(rest[q])) q++;
        let val = '';
        if (q < rest.length && rest[q] === '=') {
          q++;
          while (q < rest.length && isSpaceByte(rest[q])) q++;
          if (q < rest.length && (rest[q] === '"' || rest[q] === "'")) {
            const e = rest.indexOf(rest[q], q + 1);
            if (e < 0) {
              val = rest.slice(q + 1);
              q = rest.length;
            } else {
              val = rest.slice(q + 1, e);
              q = e + 1;
            }
          } else {
            const s2 = q;
            while (q < rest.length && !isSpaceByte(rest[q]) && rest[q] !== '>') q++;
            val = rest.slice(s2, q);
          }
        }
        if (!(name in attrs) && name !== '' && nAttrs < 64) {
          attrs[name] = decodeEntities(val);
          nAttrs++;
        }
      }
    }
    if (q >= rest.length) {
      text(rest);
      break;
    }
    i += q + 1;
    if (closing) {
      for (let k = stack.length - 1; k > 0; k--) {
        if (stack[k].tag === tag) {
          stack.length = k;
          break;
        }
      }
      continue;
    }
    while (stack.length > 1 && htmlCloses(stack[stack.length - 1].tag, tag)) stack.pop();
    const n = { tag, text: '', attrs, children: [] };
    add(n);
    if (HTML_RAW.has(tag) && !selfClose) {
      let e = indexFold(src.slice(i), '</' + tag);
      if (e < 0) e = src.length - i;
      if (tag === 'title' || tag === 'textarea') n.children.push({ tag: '', text: decodeEntities(src.slice(i, i + e)), attrs: {}, children: [] });
      i += e;
      if (i < src.length) {
        const g = src.indexOf('>', i);
        i = g >= 0 ? g + 1 : src.length;
      }
      continue;
    }
    if (!HTML_VOID.has(tag) && !selfClose && stack.length < MAX_HTML_DEPTH) stack.push(n);
  }
  return root;
}

const htmlTextOf = (n) => (n.tag === '' ? n.text : n.children.map(htmlTextOf).join(''));
const collapseSpace = (s) => {
  let b = '';
  let last = true;
  for (let i = 0; i < s.length; i++) {
    if (isSpaceByte(s[i])) {
      if (!last) b += ' ';
      last = true;
      continue;
    }
    b += s[i];
    last = false;
  }
  return b;
};

function cleanLang(s) {
  let b = '';
  for (const r of s) if (/[A-Za-z0-9\-_+#.]/.test(r)) b += r;
  return b.length > 32 ? b.slice(0, 32) : b;
}

class HtmlConv {
  constructor(r, doc) {
    this.r = r;
    this.doc = doc;
    this.lastSpace = false;
    this.unsafe = false;
  }

  flushPara(pend) {
    const inl = trimInlines(pend.list);
    pend.list = [];
    this.lastSpace = false;
    return blank(inl) ? [] : [{ kind: 'paragraph', inlines: inl }];
  }

  children(n, st, pend, depth) {
    const out = [];
    for (const ch of n.children) {
      out.push(...this.node(ch, st, pend, depth));
      if (this.r.blocks + out.length > MAX_BLOCKS) throw tooLarge('blocks', MAX_BLOCKS);
    }
    return out;
  }

  addText(pend, s, st) {
    let b = '';
    for (const r of s) {
      if (r === ' ' || r === '\t' || r === '\n' || r === '\r' || r === '\f') {
        if (!this.lastSpace) b += ' ';
        this.lastSpace = true;
        continue;
      }
      b += r;
      this.lastSpace = false;
    }
    if (b.length > 0) pend.list.push({ text: b, bold: !!st.bold, italic: !!st.italic, underline: !!st.underline, code: !!st.code, link: st.link || '' });
  }

  node(n, st, pend, depth) {
    if (n.tag === '') {
      this.addText(pend, n.text, st);
      return [];
    }
    if (depth > MAX_NEST * 4) {
      this.addText(pend, htmlTextOf(n), st);
      return [];
    }
    const tag = n.tag;
    if (HTML_SKIP.has(tag)) return [];
    const block = (make) => {
      const out = this.flushPara(pend);
      out.push(...make());
      this.lastSpace = false;
      return out;
    };
    switch (tag) {
      case 'h1':
      case 'h2':
      case 'h3':
      case 'h4':
      case 'h5':
      case 'h6':
        return block(() => {
          const acc = { list: [] };
          this.lastSpace = false;
          this.inlineOnly(n, {}, acc);
          const inl = trimInlines(acc.list);
          if (blank(inl)) return [];
          return [{ kind: 'heading', level: tag.charCodeAt(1) - 48, inlines: inl }];
        });
      case 'p': {
        const out = this.flushPara(pend);
        out.push(...this.children(n, st, pend, depth + 1));
        out.push(...this.flushPara(pend));
        return out;
      }
      case 'pre':
        return block(() => {
          let text = htmlTextOf(n);
          if (text.startsWith('\n')) text = text.slice(1);
          text = trimRightChars(text, '\n');
          let lang = '';
          for (const ch of n.children) {
            if (ch.tag === 'code') {
              for (const cl of goFields(ch.attrs.class || '')) if (cl.startsWith('language-')) lang = cl.slice(9);
            }
          }
          if (goTrim(text) === '') return [];
          return [{ kind: 'code', text: text.replace(/\r\n/g, '\n'), lang: cleanLang(lang) }];
        });
      case 'blockquote':
        return block(() => {
          const p2 = { list: [] };
          const inner = this.children(n, st, p2, depth + 1);
          inner.push(...this.flushPara(p2));
          return inner.length === 0 ? [] : [{ kind: 'quote', blocks: inner }];
        });
      case 'ul':
      case 'ol':
        return block(() => {
          const b = { kind: tag === 'ol' ? 'numbered' : 'bullets', items: [], start: 0 };
          if (tag === 'ol') {
            const s = atoi(goTrim(n.attrs.start || ''));
            if (!Number.isNaN(s) && s > 0 && s < 1_000_000) b.start = s;
          }
          for (const li of n.children) {
            if (li.tag !== 'li') {
              if (li.tag === 'ul' || li.tag === 'ol') {
                const p2 = { list: [] };
                const nested = this.node(li, st, p2, depth + 1);
                if (b.items.length > 0) b.items[b.items.length - 1] = b.items[b.items.length - 1].concat(nested);
                else b.items.push(nested);
              }
              continue;
            }
            const p2 = { list: [] };
            this.lastSpace = false;
            const item = this.children(li, st, p2, depth + 1);
            item.push(...this.flushPara(p2));
            b.items.push(item);
          }
          return b.items.length === 0 ? [] : [b];
        });
      case 'table':
        return block(() => this.table(n));
      case 'hr':
        return block(() => [{ kind: 'rule' }]);
      case 'br': {
        const k = pend.list.length;
        if (k > 0) pend.list[k - 1].text = trimRightChars(pend.list[k - 1].text, ' ');
        pend.list.push(newInline('\n'));
        this.lastSpace = true;
        return [];
      }
      case 'img': {
        const alt = n.attrs.alt || '';
        const img = this.r.dataImage(goTrim(n.attrs.src || ''), alt);
        if (img) {
          const out = this.flushPara(pend);
          out.push({ kind: 'image', image: img });
          return out;
        }
        this.r.inlined++;
        this.addText(pend, alt, st);
        return [];
      }
    }
    if (HTML_CONTAINERS.has(tag)) {
      const out = this.flushPara(pend);
      out.push(...this.children(n, st, pend, depth + 1));
      out.push(...this.flushPara(pend));
      return out;
    }
    const s = { ...st };
    switch (tag) {
      case 'b':
      case 'strong':
        s.bold = true;
        break;
      case 'i':
      case 'em':
      case 'cite':
      case 'dfn':
      case 'var':
      case 'address':
        s.italic = true;
        break;
      case 'u':
      case 'ins':
        s.underline = true;
        break;
      case 'code':
      case 'kbd':
      case 'samp':
      case 'tt':
        s.code = true;
        break;
      case 'a':
        if ('href' in n.attrs) {
          const href = n.attrs.href;
          const l = safeLink(href);
          if (l !== '') s.link = l;
          else if (goTrim(href) !== '' && !goTrim(href).startsWith('#')) this.unsafe = true;
        }
        break;
    }
    return this.children(n, s, pend, depth + 1);
  }

  inlineOnly(n, st, out) {
    for (const ch of n.children) {
      if (ch.tag === '') {
        this.addText(out, ch.text, st);
        continue;
      }
      if (HTML_SKIP.has(ch.tag)) continue;
      const s = { ...st };
      switch (ch.tag) {
        case 'b':
        case 'strong':
          s.bold = true;
          break;
        case 'i':
        case 'em':
        case 'cite':
        case 'dfn':
        case 'var':
          s.italic = true;
          break;
        case 'u':
        case 'ins':
          s.underline = true;
          break;
        case 'code':
        case 'kbd':
        case 'samp':
        case 'tt':
          s.code = true;
          break;
        case 'a': {
          const l = safeLink(ch.attrs.href || '');
          if (l !== '') s.link = l;
          break;
        }
        case 'br':
        case 'p':
        case 'div':
        case 'li':
        case 'ul':
        case 'ol':
        case 'tr': {
          const k = out.list.length;
          if (k > 0 && out.list[k - 1].text !== '\n') {
            out.list[k - 1].text = trimRightChars(out.list[k - 1].text, ' ');
            out.list.push(newInline('\n'));
          }
          this.lastSpace = true;
          break;
        }
        case 'img': {
          const alt = ch.attrs.alt || '';
          if (alt !== '') {
            this.r.inlined++;
            this.addText(out, alt, st);
          }
          continue;
        }
      }
      this.inlineOnly(ch, s, out);
    }
  }

  table(n) {
    const t = { kind: 'table', rows: [], header: false };
    const caption = [];
    const walk = (node, inHead) => {
      for (const ch of node.children) {
        switch (ch.tag) {
          case 'caption': {
            const acc = { list: [] };
            this.lastSpace = false;
            this.inlineOnly(ch, {}, acc);
            const inl = trimInlines(acc.list);
            if (!blank(inl)) caption.push({ kind: 'paragraph', inlines: inl });
            break;
          }
          case 'thead':
            walk(ch, true);
            break;
          case 'tbody':
          case 'tfoot':
            walk(ch, false);
            break;
          case 'tr': {
            const row = [];
            let allTh = true;
            for (const cell of ch.children) {
              if (cell.tag !== 'td' && cell.tag !== 'th') continue;
              if (cell.tag === 'td') allTh = false;
              const acc = { list: [] };
              this.lastSpace = true;
              this.inlineOnly(cell, {}, acc);
              row.push(trimInlines(acc.list));
              const span = atoi(cell.attrs.colspan || '');
              if (!Number.isNaN(span) && span > 1 && span <= 64) for (let k = 1; k < span; k++) row.push([]);
            }
            if (row.length === 0) break;
            if (t.rows.length >= 100_000) throw tooLarge('table rows', 100_000);
            if (t.rows.length === 0 && (inHead || allTh)) t.header = true;
            t.rows.push(row);
            break;
          }
          default:
            if (ch.tag !== '' && !HTML_SKIP.has(ch.tag)) walk(ch, inHead);
        }
      }
    };
    walk(n, false);
    const out = caption;
    if (t.rows.length > 0) out.push(t);
    return out;
  }
}

export function parseHTML(src) {
  const root = parseHTMLTree(src);
  const doc = newDoc();
  const c = new HtmlConv(new MdReader(doc), doc);
  const find = (n) => {
    for (const ch of n.children) {
      if (ch.tag === 'title' && doc.title === '') doc.title = goTrim(collapseSpace(htmlTextOf(ch)));
      if (ch.tag === 'meta' && (ch.attrs.name || '').toLowerCase() === 'author' && doc.author === '') doc.author = goTrim(ch.attrs.content || '');
      if (ch.tag !== '') find(ch);
    }
  };
  find(root);
  const pend = { list: [] };
  const blocks = c.children(root, {}, pend, 0);
  doc.blocks = blocks.concat(c.flushPara(pend));
  if (c.r.inlined > 0) note(doc, 'Pictures that are not embedded PNG or JPEG data were reduced to their description.');
  if (c.unsafe) note(doc, 'Links that do not start with http, https, mailto or tel were left out.');
  if (doc.blocks.length === 0) throw new Error(ERR_EMPTY);
  return doc;
}


// --- Writing Markdown, HTML and text ------------------------------------------------------------

const MD_SPECIAL = '\\`*_[]<>|~';

function escapeMD(s) {
  let b = '';
  for (let i = 0; i < s.length; ) {
    const r = runeAt(s, i);
    if (r.length === 1 && r.charCodeAt(0) < 128 && MD_SPECIAL.includes(r)) {
      b += '\\' + r;
    } else if (r === '&' && RE_ENTITY.test(s.slice(i))) {
      b += '&amp;';
      i++;
      continue;
    } else {
      b += r;
    }
    i += r.length;
  }
  return b;
}

const mdURL = (u) => u.replace(/\(/g, '%28').replace(/\)/g, '%29').replace(/\[/g, '%5B').replace(/\]/g, '%5D');

function mdInline(inlines, inTable) {
  let b = '';
  for (const in_ of inlines) {
    let text = in_.text;
    if (text === '') continue;
    if (in_.code) {
      let n = 1;
      while (text.includes('`'.repeat(n))) n++;
      const fence = '`'.repeat(n);
      let inner = text.replace(/\n/g, ' ');
      if (inner.startsWith('`') || inner.endsWith('`') || (inner.startsWith(' ') && inner.endsWith(' '))) inner = ' ' + inner + ' ';
      text = fence + inner + fence;
      if (in_.bold) text = `**${text}**`;
      if (in_.italic) text = `*${text}*`;
      const link = safeLink(in_.link);
      if (link !== '') text = `[${text}](${mdURL(link)})`;
      b += text;
      continue;
    }
    const trimmed = trimLeftChars(text, ' ');
    const lead = text.slice(0, text.length - trimmed.length);
    let core = trimRightChars(trimmed, ' ');
    const trail = trimmed.slice(core.length);
    if (core === '') {
      b += text;
      continue;
    }
    const parts = core.split('\n').map(escapeMD);
    core = inTable ? parts.join('<br>') : parts.join('\\\n');
    if (in_.bold && in_.italic) core = `***${core}***`;
    else if (in_.bold) core = `**${core}**`;
    else if (in_.italic) core = `*${core}*`;
    const link = safeLink(in_.link);
    if (in_.underline && link === '') core = `<u>${core}</u>`;
    if (link !== '') core = `[${core}](${mdURL(link)})`;
    b += lead + core + trail;
  }
  return b;
}

function mdLineStart(s) {
  const lines = s.split('\n');
  return lines
    .map((l) => {
      const t = trimLeftChars(l, ' ');
      if (t.startsWith('#') || t.startsWith('+ ') || t.startsWith('- ') || t === '-' || t === '+' || t.startsWith('==') || t.startsWith('---') || t.startsWith('~~~')) return '\\' + t;
      let d = 0;
      while (d < t.length && t[d] >= '0' && t[d] <= '9') d++;
      if (d > 0 && d < t.length && (t[d] === '.' || t[d] === ')')) return t.slice(0, d) + '\\' + t.slice(d);
      return l;
    })
    .join('\n');
}

function indentLines(s, first, rest) {
  return s
    .split('\n')
    .map((l, i) => {
      const p = i === 0 ? first : rest;
      return l === '' && goTrim(p) === '' ? '' : p + l;
    })
    .join('\n');
}

const mdBlocks = (blocks) => blocks.map(mdBlock).filter((s) => s !== '').join('\n\n');
const dataURI = (img) => `data:${img.mime};base64,${toBase64(img.data)}`;

function toBase64(data) {
  let s = '';
  for (let i = 0; i < data.length; i += 0x8000) s += String.fromCharCode.apply(null, data.subarray(i, i + 0x8000));
  return btoa(s);
}

function mdBlock(b) {
  switch (b.kind) {
    case 'heading': {
      const level = Math.min(Math.max(b.level, 1), 6);
      return '#'.repeat(level) + ' ' + mdInline(b.inlines, false).split('\\\n').join(' ');
    }
    case 'paragraph':
      return mdLineStart(mdInline(b.inlines, false));
    case 'code': {
      let n = 3;
      while (b.text.includes('`'.repeat(n))) n++;
      const fence = '`'.repeat(n);
      return fence + cleanLang(b.lang || '') + '\n' + b.text + '\n' + fence;
    }
    case 'quote': {
      const inner = mdBlocks(b.blocks);
      return inner === '' ? '' : indentLines(inner, '> ', '> ');
    }
    case 'bullets':
    case 'numbered': {
      const items = [];
      let loose = false;
      b.items.forEach((item, i) => {
        let sb = '';
        item.forEach((blk, j) => {
          const s = mdBlock(blk);
          if (j > 0) {
            if (blk.kind === 'bullets' || blk.kind === 'numbered') sb += '\n';
            else {
              sb += '\n\n';
              loose = true;
            }
          }
          sb += s;
        });
        let marker = '- ';
        if (b.kind === 'numbered') marker = `${(b.start || 0) === 0 ? 1 + i : b.start + i}. `;
        if (sb === '') items.push(trimRightChars(marker, ' '));
        else items.push(indentLines(sb, marker, ' '.repeat(marker.length)));
      });
      return items.join(loose ? '\n\n' : '\n');
    }
    case 'table': {
      if (b.rows.length === 0) return '';
      let n = 0;
      for (const r of b.rows) n = Math.max(n, r.length);
      const row = (r) => {
        const cells = [];
        for (let i = 0; i < n; i++) cells.push(r && i < r.length ? mdInline(r[i], true) : '');
        return `| ${cells.join(' | ')} |`;
      };
      const lines = [];
      let rows = b.rows;
      if (b.header) {
        lines.push(row(rows[0]));
        rows = rows.slice(1);
      } else {
        lines.push(row(null));
      }
      lines.push(`| ${new Array(n).fill('---').join(' | ')} |`);
      for (const r of rows) lines.push(row(r));
      return lines.join('\n');
    }
    case 'rule':
      return '---';
    case 'image':
      if (!b.image) return '';
      return `![${(b.image.alt || '').replace(/[[\]]/g, '').replace(/\n/g, ' ')}](${dataURI(b.image)})`;
  }
  return '';
}

export const writeMarkdown = (doc) => mdBlocks(doc.blocks) + '\n';

const HTML_CSS = `:root{color-scheme:light dark}
body{font:16px/1.6 system-ui,sans-serif;max-width:46rem;margin:2rem auto;padding:0 1rem}
pre{background:rgba(127,127,127,.15);padding:.75rem 1rem;overflow:auto;border-radius:6px}
code{font-family:ui-monospace,monospace}
blockquote{margin:1rem 0;padding:.1rem 1rem;border-left:4px solid rgba(127,127,127,.5)}
table{border-collapse:collapse;max-width:100%}
th,td{border:1px solid rgba(127,127,127,.5);padding:.35rem .6rem;text-align:left;vertical-align:top}
th{background:rgba(127,127,127,.15)}
img{max-width:100%;height:auto}
hr{border:0;border-top:1px solid rgba(127,127,127,.5)}`;

const escapeHTML = (s) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');

function htmlInline(inlines) {
  let b = '';
  for (const in_ of inlines) {
    if (in_.text === '') continue;
    let s = escapeHTML(in_.text).split('\n').join('<br>\n');
    if (in_.code) s = `<code>${s}</code>`;
    if (in_.bold) s = `<strong>${s}</strong>`;
    if (in_.italic) s = `<em>${s}</em>`;
    if (in_.underline) s = `<u>${s}</u>`;
    const l = safeLink(in_.link);
    if (l !== '') s = `<a href="${escapeHTML(l)}" rel="noopener noreferrer">${s}</a>`;
    b += s;
  }
  return b;
}

function htmlBlocks(blocks, indent) {
  let b = '';
  for (const blk of blocks) {
    const s = htmlBlock(blk, indent);
    if (s !== '') b += indent + s + '\n';
  }
  return b;
}

function htmlBlock(b, indent) {
  switch (b.kind) {
    case 'heading': {
      const tag = `h${Math.min(Math.max(b.level, 1), 6)}`;
      return `<${tag}>${htmlInline(b.inlines)}</${tag}>`;
    }
    case 'paragraph':
      return `<p>${htmlInline(b.inlines)}</p>`;
    case 'code': {
      const l = cleanLang(b.lang || '');
      return `<pre><code${l !== '' ? ` class="language-${l}"` : ''}>${escapeHTML(b.text)}</code></pre>`;
    }
    case 'quote':
      return `<blockquote>\n${htmlBlocks(b.blocks, indent + '  ')}${indent}</blockquote>`;
    case 'bullets':
    case 'numbered': {
      let tag = 'ul';
      let attr = '';
      if (b.kind === 'numbered') {
        tag = 'ol';
        if ((b.start || 0) > 1) attr = ` start="${b.start}"`;
      }
      let s = `<${tag}${attr}>\n`;
      for (const item of b.items) {
        if (item.length === 1 && item[0].kind === 'paragraph') {
          s += `${indent}  <li>${htmlInline(item[0].inlines)}</li>\n`;
          continue;
        }
        s += `${indent}  <li>\n${htmlBlocks(item, indent + '    ')}${indent}  </li>\n`;
      }
      return s + `${indent}</${tag}>`;
    }
    case 'table': {
      if (b.rows.length === 0) return '';
      let s = '<table>\n';
      b.rows.forEach((r, i) => {
        let cell = 'td';
        if (b.header && i === 0) {
          cell = 'th';
          s += `${indent}  <thead>\n`;
        } else if (i === 0 || (b.header && i === 1)) {
          s += `${indent}  <tbody>\n`;
        }
        s += `${indent}    <tr>`;
        for (const c of r) s += `<${cell}>${htmlInline(c)}</${cell}>`;
        s += '</tr>\n';
        if (b.header && i === 0) s += `${indent}  </thead>\n`;
      });
      if (b.rows.length > 1 || !b.header) s += `${indent}  </tbody>\n`;
      return s + `${indent}</table>`;
    }
    case 'rule':
      return '<hr>';
    case 'image':
      if (!b.image) return '';
      return `<img src="${dataURI(b.image)}" alt="${escapeHTML(b.image.alt || '')}" width="${b.image.width}" height="${b.image.height}">`;
  }
  return '';
}

export function writeHTML(doc) {
  let title = doc.title;
  if (title === '') {
    for (const b of doc.blocks) {
      if (b.kind === 'heading') {
        title = plain(b.inlines);
        break;
      }
    }
  }
  let b = '<!DOCTYPE html>\n<html lang="en">\n<head>\n<meta charset="utf-8">\n<meta name="viewport" content="width=device-width, initial-scale=1">\n';
  if (doc.author !== '') b += `<meta name="author" content="${escapeHTML(doc.author)}">\n`;
  b += `<title>${escapeHTML(title)}</title>\n<style>\n${HTML_CSS}\n</style>\n</head>\n<body>\n`;
  b += htmlBlocks(doc.blocks, '');
  return b + '</body>\n</html>\n';
}

function textInline(inlines) {
  let b = '';
  for (const in_ of inlines) {
    b += in_.text;
    const l = safeLink(in_.link);
    if (l !== '' && goTrim(in_.text) !== l && 'mailto:' + goTrim(in_.text) !== l) b += ` (${l})`;
  }
  return b;
}

const textBlocks = (blocks) => blocks.map(textBlock).filter((s) => s !== '').join('\n\n');
const runeCount = (s) => Array.from(s).length;

function textBlock(b) {
  switch (b.kind) {
    case 'heading': {
      const t = textInline(b.inlines).replace(/\n/g, ' ');
      if (b.level === 1) return t + '\n' + '='.repeat(runeCount(t));
      if (b.level === 2) return t + '\n' + '-'.repeat(runeCount(t));
      return t;
    }
    case 'paragraph':
      return textInline(b.inlines);
    case 'code':
      return indentLines(b.text, '    ', '    ');
    case 'quote':
      return indentLines(textBlocks(b.blocks), '> ', '> ');
    case 'bullets':
    case 'numbered': {
      const items = b.items.map((item, i) => {
        let marker = '- ';
        if (b.kind === 'numbered') marker = `${(b.start || 0) === 0 ? 1 + i : b.start + i}. `;
        return indentLines(item.map(textBlock).join('\n'), marker, ' '.repeat(marker.length));
      });
      return items.join('\n');
    }
    case 'table': {
      let n = 0;
      for (const r of b.rows) n = Math.max(n, r.length);
      const widths = new Array(n).fill(0);
      const cells = b.rows.map((r) => {
        const row = [];
        for (let j = 0; j < n; j++) {
          row.push(j < r.length ? textInline(r[j]).replace(/\n/g, ' ') : '');
          widths[j] = Math.max(widths[j], runeCount(row[j]));
        }
        return row;
      });
      const lines = [];
      cells.forEach((r, i) => {
        lines.push(trimRightChars(r.map((c, j) => c + ' '.repeat(widths[j] - runeCount(c))).join(' | '), ' '));
        if (i === 0 && b.header) lines.push(widths.map((w) => '-'.repeat(Math.max(w, 1))).join('-+-'));
      });
      return lines.join('\n');
    }
    case 'rule':
      return '----------';
    case 'image':
      return b.image && b.image.alt ? `[image: ${b.image.alt}]` : '[image]';
  }
  return '';
}

export const writeText = (doc) => textBlocks(doc.blocks) + '\n';


// --- Fonts (the twin of fonts.go) -------------------------------------------------------------

const HELV_REGULAR = [278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, 1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556, 333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584];
const HELV_BOLD = [278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 333, 333, 584, 584, 584, 611, 975, 722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 333, 278, 333, 584, 556, 333, 556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500, 389, 280, 389, 584];
const WIN_ANSI_HIGH = [0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD, 0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178];
const LATIN_SYMBOLS = [278, 333, 556, 556, 556, 556, 260, 556, 333, 737, 370, 556, 584, 333, 737, 333, 400, 584, 333, 333, 333, 556, 537, 278, 333, 333, 365, 556, 834, 834, 834, 611];
const LATIN_BASE = "AAAAAA CEEEEIIII NOOOOO  UUUUY  aaaaaa ceeeeiiii nooooo  uuuuy y";

function winAnsiRune(code) {
  if (code >= 0x80 && code < 0xa0) return WIN_ANSI_HIGH[code - 0x80];
  if (code < 0x20) return 0x20;
  return code;
}

function winAnsiCode(r) {
  if ((r >= 0x20 && r < 0x7f) || (r >= 0xa0 && r <= 0xff)) return r;
  for (let i = 0; i < WIN_ANSI_HIGH.length; i++) if (WIN_ANSI_HIGH[i] === r && r !== 0xfffd) return 0x80 + i;
  return -1;
}

// helvWidth is the width of a code in Helvetica, or Helvetica Bold.
function helvWidth(code, bold) {
  const tbl = bold ? HELV_BOLD : HELV_REGULAR;
  if (code >= 32 && code <= 126) return tbl[code - 32];
  if (code >= 0xc0) {
    const b = LATIN_BASE[code - 0xc0];
    if (b !== ' ') return helvWidth(b.charCodeAt(0), bold);
    switch (code) {
      case 0xc6:
        return 1000;
      case 0xd0:
        return 722;
      case 0xd7:
      case 0xf7:
        return 584;
      case 0xd8:
        return 778;
      case 0xde:
        return 667;
      case 0xdf:
        return 611;
      case 0xe6:
        return 889;
      case 0xf0:
        return bold ? 611 : 556;
      case 0xf8:
        return 611;
      case 0xfe:
        return bold ? 611 : 556;
    }
    return 556;
  }
  if (code >= 0xa0) return LATIN_SYMBOLS[code - 0xa0];
  if (code >= 0x80) {
    const w = [556, 556, 222, 556, 333, 1000, 556, 556, 333, 1000, 667, 333, 1000, 556, 611, 556, 556, 222, 222, 333, 333, 350, 556, 1000, 333, 1000, 500, 333, 944, 556, 500, 667][code - 0x80];
    if (bold) {
      if (code === 0x82 || code === 0x91 || code === 0x92) return 278;
      if (code === 0x84 || code === 0x93 || code === 0x94) return 500;
    }
    return w;
  }
  return 278;
}


// --- Writing PDF (the twin of pdfwrite.go) ------------------------------------------------------

const PDF_MARGIN = 54;
const PDF_BOTTOM = 62;
const PDF_BODY_SIZE = 11;
const PDF_CODE_SIZE = 9.5;
const PDF_CELL_SIZE = 10;
const PDF_INDENT = 22;
const PDF_PAD = 6;
const PDF_CELL_PAD_Y = 4;
const PDF_FACES = ['Helvetica', 'Helvetica-Bold', 'Helvetica-Oblique', 'Helvetica-BoldOblique', 'Courier', 'Courier-Bold', 'Courier-Oblique', 'Courier-BoldOblique'];
const PDF_HEADING_SIZES = [0, 22, 18, 15, 13, 11, 11];
const LINK_COLOR = '0.05 0.27 0.66';

const r2 = (x) => Math.floor(x * 100 + 0.5) / 100;
const num = (x) => {
  x = r2(x);
  return x === 0 ? '0' : String(x);
};
const lineHeight = (size) => r2(size * 1.32);
const faceIndex = (mono, bold, italic) => (mono ? 4 : 0) + (bold ? 1 : 0) + (italic ? 2 : 0);
const codeWidth = (code, face) => (face >= 4 ? 600 : helvWidth(code, (face & 1) === 1));

function pdfString(codes) {
  let b = '(';
  for (const c of codes) {
    if (c === 40 || c === 41 || c === 92) b += '\\' + String.fromCharCode(c);
    else if (c < 0x20 || c > 0x7e) b += '\\' + ((c >> 6) & 7) + ((c >> 3) & 7) + (c & 7);
    else b += String.fromCharCode(c);
  }
  return b + ')';
}

const trimLine = (line) => {
  let n = line.length;
  while (n > 0 && line[n - 1].kind === 1) n--;
  return line.slice(0, n);
};

function wrapToks(toks, width) {
  const lines = [];
  let cur = [];
  let cw = 0;
  const push = () => {
    lines.push(trimLine(cur));
    cur = [];
    cw = 0;
  };
  for (const t of toks) {
    if (t.kind === 2) {
      push();
      continue;
    }
    if (t.kind === 1) {
      if (cur.length === 0) continue;
      cur.push(t);
      cw += t.w;
      continue;
    }
    if (cw + t.w <= width) {
      cur.push(t);
      cw += t.w;
      continue;
    }
    if (trimLine(cur).length > 0) push();
    else {
      cur = [];
      cw = 0;
    }
    if (t.w <= width) {
      cur.push(t);
      cw = t.w;
      continue;
    }
    let part = [];
    let pw = 0;
    for (const c of t.codes) {
      const w = (codeWidth(c, t.face) * t.size) / 1000;
      if (pw + w > width && part.length > 0) {
        cur.push({ codes: part, face: t.face, size: t.size, link: t.link, ul: t.ul, w: pw, kind: 0 });
        push();
        part = [];
        pw = 0;
      }
      part.push(c);
      pw += w;
    }
    if (part.length > 0) {
      cur.push({ codes: part, face: t.face, size: t.size, link: t.link, ul: t.ul, w: pw, kind: 0 });
      cw = pw;
    }
  }
  if (cur.length > 0 || lines.length === 0) push();
  return lines;
}

class PdfLayout {
  constructor(pw, ph) {
    this.pw = pw;
    this.ph = ph;
    this.pages = [];
    this.cur = null;
    this.y = 0;
    this.atTop = false;
    this.space = 0;
    this.marker = null;
    this.markerX = 0;
    this.faces = new Array(8).fill(false);
    this.images = [];
    this.lost = false;
    this.notes = [];
  }

  top() {
    return this.ph - PDF_MARGIN;
  }

  fullBody() {
    return this.top() - PDF_BOTTOM;
  }

  newPage() {
    this.cur = { ops: '', annots: [], images: [] };
    this.pages.push(this.cur);
    this.y = this.top();
    this.atTop = true;
    this.space = 0;
  }

  flush() {
    if (!this.atTop) this.y = this.y - this.space;
    this.space = 0;
  }

  want(h) {
    if (this.y - h < PDF_BOTTOM && !this.atTop) this.newPage();
  }

  gap(h) {
    if (h > this.space) this.space = h;
  }

  encode(s) {
    const codes = [];
    for (const ch of s) {
      const r = ch.codePointAt(0);
      if (r === 9) {
        codes.push(32, 32, 32, 32);
      } else if (r === 0xa0) {
        codes.push(0xa0);
      } else if (r < 0x20 || r === 0x7f || (r >= 0x80 && r < 0xa0)) {
        const c = winAnsiCode(r);
        if (c >= 0) codes.push(c);
      } else {
        let c = winAnsiCode(r);
        if (c < 0) {
          c = 63;
          this.lost = true;
        }
        codes.push(c);
      }
    }
    return codes;
  }

  words(inlines, size, bold, italic) {
    const out = [];
    for (const in_ of inlines) {
      const face = faceIndex(in_.code, in_.bold || bold, in_.italic || italic);
      const link = safeLink(in_.link);
      const text = in_.text.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
      let cur = '';
      const emit = (kind) => {
        if (kind === 0 && cur.length === 0) return;
        const t = { codes: [], face, size, link, ul: !!in_.underline || link !== '', w: 0, kind };
        if (kind === 0) t.codes = this.encode(cur);
        else if (kind === 1) t.codes = [32];
        let sum = 0;
        for (const c of t.codes) sum += codeWidth(c, face);
        t.w = (sum * size) / 1000;
        out.push(t);
        cur = '';
      };
      for (const r of text) {
        if (r === ' ') {
          emit(0);
          emit(1);
        } else if (r === '\n') {
          emit(0);
          emit(2);
        } else {
          cur += r;
        }
      }
      emit(0);
    }
    return out;
  }

  text(line, x, base) {
    line = trimLine(line);
    if (this.marker !== null) {
      const m = this.marker;
      this.marker = null;
      this.emit([m], this.markerX, base);
    }
    this.emit(line, x, base);
  }

  emit(line, x, base) {
    if (line.length === 0) return;
    for (const t of line) this.faces[t.face] = true;
    let o = `BT ${num(x)} ${num(base)} Td`;
    let lastFace = -1;
    let lastSize = 0;
    let lastLink = false;
    let cx = x;
    const unders = [];
    for (let i = 0; i < line.length; ) {
      let j = i;
      let codes = [];
      let w = 0;
      while (j < line.length && line[j].face === line[i].face && line[j].size === line[i].size && (line[j].link !== '') === (line[i].link !== '') && line[j].ul === line[i].ul && line[j].link === line[i].link) {
        codes = codes.concat(line[j].codes);
        w += line[j].w;
        j++;
      }
      const t = line[i];
      if (t.face !== lastFace || t.size !== lastSize) {
        o += ` /F${t.face + 1} ${num(t.size)} Tf`;
        lastFace = t.face;
        lastSize = t.size;
      }
      if ((t.link !== '') !== lastLink || i === 0) {
        o += t.link !== '' ? ` ${LINK_COLOR} rg` : ' 0 g';
        lastLink = t.link !== '';
      }
      o += ` ${pdfString(codes)} Tj`;
      if (t.ul) unders.push({ x1: cx, x2: cx + w, link: t.link !== '' });
      if (t.link !== '') this.cur.annots.push({ x1: cx, y1: base - t.size * 0.22, x2: cx + w, y2: base + t.size * 0.8, uri: t.link });
      cx += w;
      i = j;
    }
    o += ' ET\n';
    for (const u of unders) {
      o += u.link ? `q ${LINK_COLOR} RG 0.5 w ${num(u.x1)} ${num(base - 1.5)} m ${num(u.x2)} ${num(base - 1.5)} l S Q\n` : `q 0 G 0.5 w ${num(u.x1)} ${num(base - 1.5)} m ${num(u.x2)} ${num(base - 1.5)} l S Q\n`;
    }
    this.cur.ops += o;
  }

  flow(toks, x, width, size) {
    const lh = lineHeight(size);
    for (const line of wrapToks(toks, width)) {
      this.flush();
      this.want(lh);
      if (this.atTop) this.atTop = false;
      this.text(line, x, this.y - size);
      this.y = this.y - lh;
    }
  }

  blocks(blocks, x, width) {
    for (const b of blocks) this.block(b, x, width);
  }

  block(b, x, width) {
    switch (b.kind) {
      case 'heading': {
        const level = Math.min(Math.max(b.level, 1), 6);
        const size = PDF_HEADING_SIZES[level];
        const toks = this.words(b.inlines, size, true, level === 6);
        const lines = wrapToks(toks, width);
        const lh = lineHeight(size);
        this.gap(r2(size * 0.9));
        const need = this.space + lines.length * lh + 2 * lineHeight(PDF_BODY_SIZE);
        if (!this.atTop && this.y - need < PDF_BOTTOM) this.newPage();
        this.flow(toks, x, width, size);
        this.gap(r2(size * 0.35));
        break;
      }
      case 'paragraph':
        this.flow(this.words(b.inlines, PDF_BODY_SIZE, false, false), x, width, PDF_BODY_SIZE);
        this.gap(7);
        break;
      case 'code':
        this.code(b, x, width);
        break;
      case 'quote': {
        this.flush();
        const firstIdx = this.pages.length - 1;
        const startY = this.y;
        this.blocks(b.blocks, x + 18, Math.max(width - 18, 50));
        this.bar(firstIdx, startY, x + 4);
        this.gap(7);
        break;
      }
      case 'bullets':
      case 'numbered':
        this.list(b, x, width);
        break;
      case 'table':
        this.table(b, x, width);
        break;
      case 'rule':
        this.gap(6);
        this.flush();
        this.want(6);
        this.atTop = false;
        this.cur.ops += `q 0.6 G 0.75 w ${num(x)} ${num(this.y - 3)} m ${num(x + width)} ${num(this.y - 3)} l S Q\n`;
        this.y = this.y - 6;
        this.gap(8);
        break;
      case 'image':
        this.picture(b, x, width);
        break;
    }
  }

  bar(firstIdx, startY, x) {
    for (let i = firstIdx; i < this.pages.length; i++) {
      let top = this.top();
      let bottom = PDF_BOTTOM;
      if (i === firstIdx) top = startY;
      if (i === this.pages.length - 1) bottom = this.y;
      if (top - bottom > 0) this.pages[i].ops += `q 0.75 g ${num(x)} ${num(bottom)} 2.5 ${num(top - bottom)} re f Q\n`;
    }
  }

  list(b, x, width) {
    b.items.forEach((item, i) => {
      let m;
      if (b.kind === 'bullets') {
        m = { codes: [0x95], face: 0, size: PDF_BODY_SIZE, w: (350 * PDF_BODY_SIZE) / 1000, link: '', ul: false, kind: 0 };
        this.markerX = x + 6;
      } else {
        const start = (b.start || 0) === 0 ? 1 : b.start;
        const codes = this.encode(`${start + i}.`);
        let sum = 0;
        for (const c of codes) sum += codeWidth(c, 0);
        const w = (sum * PDF_BODY_SIZE) / 1000;
        m = { codes, face: 0, size: PDF_BODY_SIZE, w, link: '', ul: false, kind: 0 };
        this.markerX = x + Math.max(PDF_INDENT - 4 - w, 0);
      }
      this.marker = m;
      const mx = this.markerX;
      this.blocks(item, x + PDF_INDENT, Math.max(width - PDF_INDENT, 50));
      if (this.marker !== null) {
        this.flush();
        this.want(lineHeight(PDF_BODY_SIZE));
        this.atTop = false;
        this.markerX = mx;
        this.text([], x, this.y - PDF_BODY_SIZE);
        this.y = this.y - lineHeight(PDF_BODY_SIZE);
      }
      this.marker = null;
      this.gap(3);
    });
    this.gap(7);
  }

  code(b, x, width) {
    const size = PDF_CODE_SIZE;
    const lh = lineHeight(size);
    const per = Math.max(Math.floor(((width - 10) * 1000) / (600 * size)), 4);
    let lines = [];
    for (const raw of b.text.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n')) {
      let codes = this.encode(raw);
      if (codes.length === 0) lines.push([]);
      while (codes.length > 0) {
        const n = Math.min(per, codes.length);
        lines.push(codes.slice(0, n));
        codes = codes.slice(n);
      }
    }
    this.faces[4] = true;
    this.flush();
    while (lines.length > 0) {
      const avail = this.y - PDF_BOTTOM - 10;
      let n = Math.floor(avail / lh);
      if (n < 1) {
        if (this.atTop) n = 1;
        else {
          this.newPage();
          continue;
        }
      }
      n = Math.min(n, lines.length);
      const h = n * lh + 10;
      this.atTop = false;
      this.cur.ops += `q 0.95 g ${num(x)} ${num(this.y - h)} ${num(width)} ${num(h)} re f Q\n`;
      for (let i = 0; i < n; i++) {
        const base = this.y - 5 - size - i * lh;
        if (this.marker !== null && i === 0) {
          const m = this.marker;
          this.marker = null;
          this.emit([m], this.markerX, base);
        }
        if (lines[i].length > 0) {
          const w = (lines[i].length * 600 * size) / 1000;
          this.emit([{ codes: lines[i], face: 4, size, w, link: '', ul: false, kind: 0 }], x + 5, base);
        }
      }
      this.y = this.y - h;
      lines = lines.slice(n);
      if (lines.length > 0) this.newPage();
    }
    this.gap(7);
  }

  prepareImage(img) {
    for (const p of this.images) if (p.img === img) return p;
    const pi = { img, colors: 0, w: 0, h: 0, data: null, dct: false };
    if (img.mime === MIME_JPEG) {
      const n = jpegComponents(img.data);
      if (n !== 1 && n !== 3) throw new Error(ERR_PLACE);
      pi.colors = n;
      pi.w = img.width;
      pi.h = img.height;
      pi.data = img.data;
      pi.dct = true;
    } else {
      const px = decodePNG(img.data);
      pi.colors = px.colors;
      pi.w = px.w;
      pi.h = px.h;
      pi.data = px.data;
    }
    this.images.push(pi);
    return pi;
  }

  picture(b, x, width) {
    const img = b.image;
    if (!img) return;
    let pi;
    try {
      pi = this.prepareImage(img);
    } catch (err) {
      this.notes.push('A picture could not be placed in the PDF: ' + err.message);
      return;
    }
    let w = img.width * 0.75;
    let h = img.height * 0.75;
    if (w > width) {
      h = (h * width) / w;
      w = width;
    }
    const maxH = this.fullBody() - 4;
    if (h > maxH) {
      w = (w * maxH) / h;
      h = maxH;
    }
    this.flush();
    this.want(h);
    this.atTop = false;
    const idx = this.images.indexOf(pi);
    if (!this.cur.images.includes(idx)) this.cur.images.push(idx);
    if (this.marker !== null) {
      const m = this.marker;
      this.marker = null;
      this.emit([m], this.markerX, this.y - PDF_BODY_SIZE);
    }
    this.cur.ops += `q ${num(w)} 0 0 ${num(h)} ${num(x)} ${num(this.y - h)} cm /Im${idx + 1} Do Q\n`;
    this.y = this.y - h;
    this.gap(8);
  }

  table(b, x, width) {
    let ncols = 0;
    for (const r of b.rows) ncols = Math.max(ncols, r.length);
    if (ncols === 0) return;
    const lh = lineHeight(PDF_CELL_SIZE);
    const grid = [];
    const natural = new Array(ncols).fill(0);
    b.rows.forEach((r, ri) => {
      grid.push([]);
      for (let ci = 0; ci < ncols; ci++) {
        const toks = this.words(ci < r.length ? r[ci] : [], PDF_CELL_SIZE, b.header && ri === 0, false);
        grid[ri].push(toks);
        let longest = 0;
        let cur = 0;
        for (const t of toks) {
          if (t.kind === 2) {
            cur = 0;
            continue;
          }
          cur += t.w;
          longest = Math.max(longest, cur);
        }
        natural[ci] = Math.max(natural[ci], longest + 2 * PDF_PAD);
      }
    });
    let sum = 0;
    for (const w of natural) sum += w;
    const k = sum > width ? width / sum : 1;
    const colw = natural.map((w) => w * k);
    this.flush();
    for (let ri = 0; ri < grid.length; ri++) {
      const wrapped = [];
      let rows = 1;
      for (let ci = 0; ci < ncols; ci++) {
        wrapped.push(wrapToks(grid[ri][ci], Math.max(colw[ci] - 2 * PDF_PAD, 8)));
        rows = Math.max(rows, wrapped[ci].length);
      }
      const header = b.header && ri === 0;
      while (rows > 0) {
        const need = rows * lh + 2 * PDF_CELL_PAD_Y;
        const avail = this.y - PDF_BOTTOM;
        let n = rows;
        if (need <= avail) {
          // the whole row fits
        } else if (need <= this.fullBody()) {
          this.newPage();
          continue;
        } else {
          n = Math.floor((avail - 2 * PDF_CELL_PAD_Y) / lh);
          if (n < 1) {
            this.newPage();
            continue;
          }
        }
        const h = n * lh + 2 * PDF_CELL_PAD_Y;
        this.atTop = false;
        let cx = x;
        for (let ci = 0; ci < ncols; ci++) {
          if (header) this.cur.ops += `q 0.92 g ${num(cx)} ${num(this.y - h)} ${num(colw[ci])} ${num(h)} re f Q\n`;
          this.cur.ops += `q 0.6 G 0.5 w ${num(cx)} ${num(this.y - h)} ${num(colw[ci])} ${num(h)} re S Q\n`;
          for (let li = 0; li < n && li < wrapped[ci].length; li++) {
            if (this.marker !== null && ci === 0 && li === 0) {
              const m = this.marker;
              this.marker = null;
              this.emit([m], this.markerX, this.y - PDF_CELL_PAD_Y - PDF_CELL_SIZE);
            }
            this.emit(wrapped[ci][li], cx + PDF_PAD, this.y - PDF_CELL_PAD_Y - PDF_CELL_SIZE - li * lh);
          }
          wrapped[ci] = wrapped[ci].length > n ? wrapped[ci].slice(n) : [];
          cx += colw[ci];
        }
        this.y = this.y - h;
        rows -= n;
        if (rows > 0) this.newPage();
      }
    }
    this.gap(8);
  }
}

const ERR_PLACE = 'only PNG pictures that are not interlaced and JPEG pictures with one or three colour components can be placed';

function pdfText(s) {
  let ascii = true;
  for (let i = 0; i < s.length; i++) if (s.charCodeAt(i) >= 0x7f || s.charCodeAt(i) < 0x20) ascii = false;
  if (ascii) return pdfString(Array.from(s, (c) => c.charCodeAt(0)));
  let b = '<FEFF';
  const hex4 = (n) => n.toString(16).toUpperCase().padStart(4, '0');
  for (const ch of s) {
    let r = ch.codePointAt(0);
    if (r >= 0x10000) {
      r -= 0x10000;
      b += hex4(0xd800 + (r >> 10)) + hex4(0xdc00 + (r & 0x3ff));
    } else {
      b += hex4(r);
    }
  }
  return b + '>';
}

// zlibDeflate compresses with the browser's own codec, or returns null where there is none.
async function zlibDeflate(data) {
  if (typeof CompressionStream === 'undefined') return null;
  const stream = new Blob([data]).stream().pipeThrough(new CompressionStream('deflate'));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

class PdfOut {
  constructor() {
    this.chunks = [];
    this.length = 0;
    this.offsets = [];
  }

  raw(bytes) {
    this.chunks.push(bytes);
    this.length += bytes.length;
  }

  str(s) {
    const b = new Uint8Array(s.length);
    for (let i = 0; i < s.length; i++) b[i] = s.charCodeAt(i) & 0xff;
    this.raw(b);
  }

  obj(body) {
    this.offsets.push(this.length);
    const n = this.offsets.length;
    this.str(`${n} 0 obj\n${body}\nendobj\n`);
    return n;
  }

  async stream(dict, data, store) {
    let filter = '';
    if (!store && data.length > 0) {
      const z = await zlibDeflate(data);
      if (z && z.length < data.length) {
        data = z;
        filter = ' /Filter /FlateDecode';
      }
    }
    return this.rawStream(dict + filter, data);
  }

  rawStream(dict, data) {
    this.offsets.push(this.length);
    const n = this.offsets.length;
    this.str(`${n} 0 obj\n<<${dict} /Length ${data.length} >>\nstream\n`);
    this.raw(data);
    this.str('\nendstream\nendobj\n');
    return n;
  }

  bytes() {
    const out = new Uint8Array(this.length);
    let at = 0;
    for (const c of this.chunks) {
      out.set(c, at);
      at += c.length;
    }
    return out;
  }
}

export async function writePDF(doc, opt = {}) {
  const letter = opt.pageSize === 'letter';
  const l = new PdfLayout(letter ? 612 : 595, letter ? 792 : 842);
  const wide = l.pw - 2 * PDF_MARGIN;
  l.newPage();
  l.blocks(doc.blocks, PDF_MARGIN, wide);
  if (l.pages.length > MAX_PDF_PAGES) throw tooLarge('pages in the PDF', MAX_PDF_PAGES);
  l.pages.forEach((pg, i) => {
    const codes = l.encode(`Page ${i + 1} of ${l.pages.length}`);
    let sum = 0;
    for (const c of codes) sum += codeWidth(c, 0);
    const w = (sum * 9) / 1000;
    l.cur = pg;
    pg.ops += 'q 0.45 g\n';
    l.emit([{ codes, face: 0, size: 9, w, link: '', ul: false, kind: 0 }], (l.pw - w) / 2, 32);
    pg.ops += 'Q\n';
  });
  const notes = [];
  if (l.lost) notes.push('Characters outside the Western European set the PDF fonts have were replaced by ?.');
  notes.push(...l.notes);

  const p = new PdfOut();
  p.str('%PDF-1.4\n%');
  p.raw(Uint8Array.from([0xe2, 0xe3, 0xcf, 0xd3, 0x0a]));
  p.obj('<< /Type /Catalog /Pages 2 0 R >>');
  p.offsets.push(0);
  let title = doc.title;
  if (title === '') {
    for (const b of doc.blocks) {
      if (b.kind === 'heading') {
        title = plain(b.inlines);
        break;
      }
    }
  }
  let info = '<< /Producer (LibreUtils Document Converter)';
  if (title !== '') info += ' /Title ' + pdfText(title);
  if (doc.author !== '') info += ' /Author ' + pdfText(doc.author);
  p.obj(info + ' >>');
  const fontObj = new Array(8).fill(0);
  for (let i = 0; i < 8; i++) if (l.faces[i]) fontObj[i] = p.obj(`<< /Type /Font /Subtype /Type1 /BaseFont /${PDF_FACES[i]} /Encoding /WinAnsiEncoding >>`);
  const imgObj = [];
  for (const im of l.images) {
    const cs = im.colors === 1 ? '/DeviceGray' : '/DeviceRGB';
    const dict = ` /Type /XObject /Subtype /Image /Width ${im.w} /Height ${im.h} /ColorSpace ${cs} /BitsPerComponent 8`;
    if (im.dct) imgObj.push(p.rawStream(dict + ' /Filter /DCTDecode', im.data));
    else imgObj.push(await p.stream(dict, im.data, !!opt.store));
  }
  const kids = [];
  for (const pg of l.pages) {
    const content = await p.stream('', Uint8Array.from(pg.ops, (c) => c.charCodeAt(0) & 0xff), !!opt.store);
    const annots = [];
    for (const a of pg.annots) {
      const n = p.obj(`<< /Type /Annot /Subtype /Link /Rect [${num(a.x1)} ${num(a.y1)} ${num(a.x2)} ${num(a.y2)}] /Border [0 0 0] /A << /S /URI /URI ${pdfString(Array.from(utf8Encoder.encode(a.uri)))} >> >>`);
      annots.push(`${n} 0 R`);
    }
    let res = '<< /Font <<';
    for (let i = 0; i < 8; i++) if (l.faces[i]) res += ` /F${i + 1} ${fontObj[i]} 0 R`;
    res += ' >>';
    if (pg.images.length > 0) {
      res += ' /XObject <<';
      for (const i of pg.images) res += ` /Im${i + 1} ${imgObj[i]} 0 R`;
      res += ' >>';
    }
    res += ' >>';
    let body = `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${num(l.pw)} ${num(l.ph)}] /Resources ${res} /Contents ${content} 0 R`;
    if (annots.length > 0) body += ` /Annots [${annots.join(' ')}]`;
    const n = p.obj(body + ' >>');
    kids.push(`${n} 0 R`);
  }
  p.offsets[1] = p.length;
  p.str(`2 0 obj\n<< /Type /Pages /Kids [${kids.join(' ')}] /Count ${kids.length} >>\nendobj\n`);
  const xref = p.length;
  p.str(`xref\n0 ${p.offsets.length + 1}\n0000000000 65535 f \n`);
  for (const off of p.offsets) p.str(`${String(off).padStart(10, '0')} 00000 n \n`);
  p.str(`trailer\n<< /Size ${p.offsets.length + 1} /Root 1 0 R /Info 3 0 R >>\nstartxref\n${xref}\n%%EOF\n`);
  return { data: p.bytes(), notes };
}

// --- The PDF parser ---------------------------------------------------------------------
//
// The parser of the PDF Tools, copied so that this tool stays one file.

function paeth(a, b, c) {
  const p = a + b - c;
  const pa = Math.abs(p - a);
  const pb = Math.abs(p - b);
  const pc = Math.abs(p - c);
  if (pa <= pb && pa <= pc) return a;
  if (pb <= pc) return b;
  return c;
}

function undoPNGPredictor(data, cols, colors, bpc) {
  if (data.length === 0) return data;
  if (!Number.isInteger(colors) || colors < 1 || colors > 16 || ![1, 2, 4, 8, 16].includes(bpc)
    || !Number.isInteger(cols) || cols < 1 || cols > MAX_INFLATE_BYTES) {
    throw new Error('Invalid PNG predictor parameters.');
  }
  const bpp = Math.max(1, Math.floor((colors * bpc + 7) / 8));
  const rowBytes = Math.floor((cols * colors * bpc + 7) / 8);
  const stride = rowBytes + 1;
  if (stride <= 1 || stride > data.length || data.length % stride !== 0) {
    throw new Error('Invalid PNG predictor row length.');
  }
  const rows = data.length / stride;
  const out = new Uint8Array(rows * rowBytes);
  const prev = new Uint8Array(rowBytes);

  for (let r = 0; r < rows; r++) {
    const filterType = data[r * stride];
    const srcOff = r * stride + 1;
    const dstOff = r * rowBytes;
    if (filterType === 0) {
      out.set(data.subarray(srcOff, srcOff + rowBytes), dstOff);
    } else if (filterType === 1) {
      for (let i = 0; i < rowBytes; i++) {
        const left = i >= bpp ? out[dstOff + i - bpp] : 0;
        out[dstOff + i] = (data[srcOff + i] + left) & 0xFF;
      }
    } else if (filterType === 2) {
      for (let i = 0; i < rowBytes; i++) {
        out[dstOff + i] = (data[srcOff + i] + prev[i]) & 0xFF;
      }
    } else if (filterType === 3) {
      for (let i = 0; i < rowBytes; i++) {
        const left = i >= bpp ? out[dstOff + i - bpp] : 0;
        out[dstOff + i] = (data[srcOff + i] + ((left + prev[i]) >> 1)) & 0xFF;
      }
    } else if (filterType === 4) {
      for (let i = 0; i < rowBytes; i++) {
        const a = i >= bpp ? out[dstOff + i - bpp] : 0;
        const b = prev[i];
        const c = i >= bpp ? prev[i - bpp] : 0;
        out[dstOff + i] = (data[srcOff + i] + paeth(a, b, c)) & 0xFF;
      }
    } else {
      throw new Error(`Unknown PNG predictor filter ${filterType}.`);
    }
    prev.set(out.subarray(dstOff, dstOff + rowBytes));
  }
  return out;
}

// --- PDF Lexer, Parser & XRef Reader -----------------------------------------

function isPDFWS(c) {
  return c === 0 || c === 9 || c === 10 || c === 12 || c === 13 || c === 32;
}

function isPDFDelim(c) {
  return c === 40 || c === 41 || c === 60 || c === 62 || c === 91 || c === 93 || c === 123 || c === 125 || c === 47 || c === 37;
}

function hexNib(c) {
  if (c >= 48 && c <= 57) return c - 48;
  if (c >= 97 && c <= 102) return c - 87;
  if (c >= 65 && c <= 70) return c - 55;
  return -1;
}

function dictGet(val, key) {
  if (!val || !val.dict) return undefined;
  for (let i = 0; i < val.dict.length; i++) {
    if (val.dict[i].key === key) return val.dict[i].val;
  }
  return undefined;
}

function indexOfBytes(haystack, needle, from = 0) {
  outer: for (let i = from; i <= haystack.length - needle.length; i++) {
    for (let j = 0; j < needle.length; j++) {
      if (haystack[i + j] !== needle[j]) continue outer;
    }
    return i;
  }
  return -1;
}

function lastIndexOfBytes(haystack, needle, start = 0) {
  outer: for (let i = haystack.length - needle.length; i >= start; i--) {
    for (let j = 0; j < needle.length; j++) {
      if (haystack[i + j] !== needle[j]) continue outer;
    }
    return i;
  }
  return -1;
}

const PDF_HDR_BYTES = asciiEncoder.encode('%PDF-');
const STARTXREF_BYTES = asciiEncoder.encode('startxref');
const ENDSTREAM_BYTES = asciiEncoder.encode('endstream');

class PDFParser {
  constructor(data, pos = 0, doc = null) {
    this.data = data;
    this.pos = pos;
    this.doc = doc;
  }

  skipWS() {
    const d = this.data;
    while (this.pos < d.length) {
      const c = d[this.pos];
      if (isPDFWS(c)) {
        this.pos++;
        continue;
      }
      if (c === 37) {
        while (this.pos < d.length && d[this.pos] !== 10 && d[this.pos] !== 13) this.pos++;
        continue;
      }
      break;
    }
  }

  matchKeyword(kw) {
    const d = this.data;
    if (this.pos + kw.length > d.length) return false;
    for (let i = 0; i < kw.length; i++) {
      if (d[this.pos + i] !== kw.charCodeAt(i)) return false;
    }
    const end = this.pos + kw.length;
    if (end < d.length && !isPDFWS(d[end]) && !isPDFDelim(d[end])) return false;
    this.pos = end;
    return true;
  }

  readInt() {
    const d = this.data;
    const start = this.pos;
    if (this.pos < d.length && (d[this.pos] === 43 || d[this.pos] === 45)) this.pos++;
    const digits = this.pos;
    while (this.pos < d.length && d[this.pos] >= 48 && d[this.pos] <= 57) this.pos++;
    if (this.pos === digits) {
      this.pos = start;
      return null;
    }
    const n = Number.parseInt(asciiDecoder.decode(d.subarray(start, this.pos)), 10);
    if (!Number.isFinite(n)) {
      this.pos = start;
      return null;
    }
    return n;
  }

  parseValue(depth = 0) {
    if (depth > MAX_NEST_DEPTH) throw new Error('PDF exceeds maximum nesting depth.');
    this.skipWS();
    const d = this.data;
    if (this.pos >= d.length) throw new Error('Unexpected end of PDF.');
    const c = d[this.pos];
    if (c === 60 && this.pos + 1 < d.length && d[this.pos + 1] === 60) return this.parseDictOrStream(depth);
    if (c === 60) return this.parseHexString();
    if (c === 40) return this.parseLiteralString();
    if (c === 91) return this.parseArray(depth);
    if (c === 47) return this.parseName();
    if (this.matchKeyword('true')) return { kind: 'bool', bool: true };
    if (this.matchKeyword('false')) return { kind: 'bool', bool: false };
    if (this.matchKeyword('null')) return { kind: 'null' };
    if (c === 43 || c === 45 || c === 46 || (c >= 48 && c <= 57)) return this.parseNumberOrRef();
    throw new Error(`Unexpected PDF token byte 0x${c.toString(16)} at offset ${this.pos}.`);
  }

  parseName() {
    const d = this.data;
    this.pos++; // skip '/'
    const bytes = [];
    while (this.pos < d.length && !isPDFWS(d[this.pos]) && !isPDFDelim(d[this.pos])) {
      if (d[this.pos] === 35 && this.pos + 2 < d.length) {
        const h1 = hexNib(d[this.pos + 1]);
        const h2 = hexNib(d[this.pos + 2]);
        if (h1 >= 0 && h2 >= 0) {
          bytes.push((h1 << 4) | h2);
          this.pos += 3;
          continue;
        }
      }
      bytes.push(d[this.pos++]);
    }
    return { kind: 'name', name: asciiDecoder.decode(new Uint8Array(bytes)) };
  }

  parseLiteralString() {
    const d = this.data;
    this.pos++; // skip '('
    const out = [];
    let depth = 1;
    while (this.pos < d.length) {
      const c = d[this.pos++];
      if (c === 92) {
        if (this.pos >= d.length) throw new Error('Unterminated escape in PDF string.');
        const esc = d[this.pos++];
        if (esc === 110) out.push(10);
        else if (esc === 114) out.push(13);
        else if (esc === 116) out.push(9);
        else if (esc === 98) out.push(8);
        else if (esc === 102) out.push(12);
        else if (esc === 40 || esc === 41 || esc === 92) out.push(esc);
        else if (esc === 13) { if (this.pos < d.length && d[this.pos] === 10) this.pos++; }
        else if (esc === 10) { /* line continuation */ }
        else if (esc >= 48 && esc <= 55) {
          let val = esc - 48;
          for (let k = 0; k < 2; k++) {
            if (this.pos < d.length && d[this.pos] >= 48 && d[this.pos] <= 55) {
              val = val * 8 + (d[this.pos++] - 48);
            } else break;
          }
          out.push(val & 0xFF);
        } else out.push(esc);
        continue;
      }
      if (c === 40) { depth++; out.push(c); }
      else if (c === 41) {
        depth--;
        if (depth === 0) return { kind: 'string', bytes: new Uint8Array(out), isHex: false };
        out.push(c);
      } else {
        out.push(c);
      }
    }
    throw new Error('Unterminated PDF literal string.');
  }

  parseHexString() {
    const d = this.data;
    this.pos++; // skip '<'
    const nibs = [];
    while (this.pos < d.length) {
      const c = d[this.pos++];
      if (c === 62) {
        const out = new Uint8Array(Math.ceil(nibs.length / 2));
        for (let i = 0; i < nibs.length; i += 2) {
          out[i >> 1] = (nibs[i] << 4) | (i + 1 < nibs.length ? nibs[i + 1] : 0);
        }
        return { kind: 'string', bytes: out, isHex: true };
      }
      if (isPDFWS(c)) continue;
      const n = hexNib(c);
      if (n < 0) throw new Error('Invalid character in PDF hex string.');
      nibs.push(n);
    }
    throw new Error('Unterminated PDF hex string.');
  }

  parseArray(depth) {
    const d = this.data;
    this.pos++; // skip '['
    const items = [];
    while (true) {
      this.skipWS();
      if (this.pos >= d.length) throw new Error('Unterminated PDF array.');
      if (d[this.pos] === 93) {
        this.pos++;
        return { kind: 'array', array: items };
      }
      items.push(this.parseValue(depth + 1));
    }
  }

  parseDictOrStream(depth) {
    const d = this.data;
    this.pos += 2; // skip '<<'
    const entries = [];
    while (true) {
      this.skipWS();
      if (this.pos >= d.length) throw new Error('Unterminated PDF dictionary.');
      if (d[this.pos] === 62 && this.pos + 1 < d.length && d[this.pos + 1] === 62) {
        this.pos += 2;
        break;
      }
      if (d[this.pos] !== 47) throw new Error(`Expected dictionary key at offset ${this.pos}.`);
      const key = this.parseName();
      const val = this.parseValue(depth + 1);
      entries.push({ key: key.name, val });
    }
    const dict = { kind: 'dict', dict: entries };

    const saved = this.pos;
    this.skipWS();
    if (this.matchKeyword('stream')) {
      if (this.pos < d.length && d[this.pos] === 13) {
        this.pos++;
        if (this.pos < d.length && d[this.pos] === 10) this.pos++;
      } else if (this.pos < d.length && d[this.pos] === 10) {
        this.pos++;
      } else {
        throw new Error('PDF stream keyword not followed by newline.');
      }

      let length = -1;
      const lv = dictGet(dict, 'Length');
      if (lv) {
        if (lv.kind === 'int') length = lv.int;
        else if (lv.kind === 'ref' && this.doc) {
          if (this.doc.inProgress.has(lv.objNum)) {
            throw new Error(`PDF file is corrupted: stream /Length refers to its own object ${lv.objNum}.`);
          }
          try {
            const res = this.doc.resolve(lv);
            if (res.kind === 'int') length = res.int;
          } catch { /* fallback scan */ }
        }
      }

      let stmBytes;
      if (length >= 0 && this.pos + length <= d.length) {
        const start = this.pos;
        stmBytes = d.slice(start, start + length);
        this.pos += length;
        this.skipWS();
        if (!this.matchKeyword('endstream')) {
          const endIdx = indexOfBytes(d, ENDSTREAM_BYTES, start);
          if (endIdx >= 0) {
            let end = endIdx;
            while (end > start && (d[end - 1] === 10 || d[end - 1] === 13)) end--;
            stmBytes = d.slice(start, end);
            this.pos = endIdx + ENDSTREAM_BYTES.length;
          }
        }
      } else {
        const endIdx = indexOfBytes(d, ENDSTREAM_BYTES, this.pos);
        if (endIdx < 0) throw new Error('Unterminated PDF stream.');
        let end = endIdx;
        while (end > this.pos && (d[end - 1] === 10 || d[end - 1] === 13)) end--;
        stmBytes = d.slice(this.pos, end);
        this.pos = endIdx + ENDSTREAM_BYTES.length;
      }
      return { kind: 'stream', dict: entries, bytes: stmBytes };
    }
    this.pos = saved;
    return dict;
  }

  parseNumberOrRef() {
    const d = this.data;
    const start = this.pos;
    let isReal = false;
    if (d[this.pos] === 43 || d[this.pos] === 45) this.pos++;
    while (this.pos < d.length && ((d[this.pos] >= 48 && d[this.pos] <= 57) || d[this.pos] === 46)) {
      if (d[this.pos] === 46) isReal = true;
      this.pos++;
    }
    const tok = asciiDecoder.decode(d.subarray(start, this.pos));
    if (isReal) {
      if (!Number.isFinite(Number(tok))) throw new Error(`Invalid PDF real number "${tok}".`);
      return { kind: 'real', real: tok };
    }
    const n = Number.parseInt(tok, 10);
    if (!Number.isFinite(n)) throw new Error(`Invalid PDF integer "${tok}".`);

    if (n > 0) {
      const saved = this.pos;
      this.skipWS();
      const gen = this.readInt();
      if (gen !== null && gen >= 0) {
        this.skipWS();
        if (this.matchKeyword('R')) return { kind: 'ref', objNum: n, gen };
      }
      this.pos = saved;
    }
    return { kind: 'int', int: n };
  }
}

function decodeStreamBytes(stm) {
  let data = stm.bytes;
  const filterVal = dictGet(stm, 'Filter');
  if (filterVal) {
    const filters = [];
    if (filterVal.kind === 'name') filters.push(filterVal.name);
    else if (filterVal.kind === 'array') {
      for (const f of filterVal.array) if (f.kind === 'name') filters.push(f.name);
    } else throw new Error('Unsupported PDF /Filter type.');

    for (const f of filters) {
      if (f === 'FlateDecode') data = inflateZlib(data);
      else throw new Error(`Unsupported PDF stream filter /${f}.`);
    }
  }

  const parms = dictGet(stm, 'DecodeParms');
  if (parms && parms.kind === 'dict') {
    const pred = dictGet(parms, 'Predictor');
    if (pred && pred.kind === 'int' && pred.int >= 10) {
      const positive = (key, fallback) => {
        const v = dictGet(parms, key);
        return v && v.kind === 'int' && v.int > 0 ? v.int : fallback;
      };
      const cols = positive('Columns', 1);
      const colors = positive('Colors', 1);
      const bpc = positive('BitsPerComponent', 8);
      data = undoPNGPredictor(data, cols, colors, bpc);
    }
  }
  return data;
}

function normalizeRotation(deg) {
  const r = ((deg % 360) + 360) % 360;
  return Math.floor(r / 90) * 90;
}

function valFloat(v) {
  if (!v) return null;
  if (v.kind === 'int') return v.int;
  if (v.kind === 'real') {
    const f = Number(v.real);
    return Number.isFinite(f) ? f : null;
  }
  return null;
}

class PDFDocument {
  constructor(data, headerOffset, version) {
    this.data = data;
    this.headerOffset = headerOffset;
    this.version = version;
    this.xref = new Map();
    this.trailer = null;
    this.objCache = new Map();
    this.objStmCache = new Map();
    this.inProgress = new Set(); // objects being parsed right now, to refuse cycles
    this.pages = [];
  }

  get info() {
    return {
      version: this.version,
      pageCount: this.pages.length,
      byteSize: this.data.length,
      pages: this.pages.map((p) => ({
        number: p.number,
        objNum: p.objNum,
        rotation: p.rotation,
        width: p.width,
        height: p.height,
      })),
    };
  }

  resolve(val) {
    const seen = new Set();
    let cur = val;
    while (cur && cur.kind === 'ref') {
      if (seen.has(cur.objNum)) throw new Error(`PDF file is corrupted: cyclic indirect reference ${cur.objNum}.`);
      seen.add(cur.objNum);
      cur = this.getObject(cur.objNum);
    }
    return cur;
  }

  getObject(objNum) {
    if (this.objCache.has(objNum)) return this.objCache.get(objNum);
    const entry = this.xref.get(objNum);
    if (!entry || !entry.inUse) return { kind: 'null' };
    if (this.inProgress.has(objNum)) throw new Error(`PDF file is corrupted: cyclic reference to object ${objNum}.`);
    this.inProgress.add(objNum);
    try {
      if (entry.kind === 2) return this.getObjectFromStream(entry.offset, objNum);

      const absOff = this.headerOffset + entry.offset;
      if (absOff < 0 || absOff >= this.data.length) {
        throw new Error(`PDF file is corrupted: object ${objNum} offset out of bounds.`);
      }
      const p = new PDFParser(this.data, absOff, this);
      p.skipWS();
      const num = p.readInt();
      p.skipWS();
      const gen = p.readInt();
      p.skipWS();
      if (num !== objNum || gen === null || !p.matchKeyword('obj')) {
        throw new Error(`PDF file is corrupted: invalid object header for ${objNum}.`);
      }
      const val = p.parseValue(0);
      this.objCache.set(objNum, val);
      return val;
    } finally {
      this.inProgress.delete(objNum);
    }
  }

  getObjectFromStream(stmObjNum, targetObjNum) {
    if (this.objStmCache.has(stmObjNum)) {
      return this.objStmCache.get(stmObjNum).get(targetObjNum) ?? { kind: 'null' };
    }
    const stmEntry = this.xref.get(stmObjNum);
    if (stmEntry && stmEntry.kind === 2) {
      throw new Error(`PDF file is corrupted: /ObjStm ${stmObjNum} is stored inside an object stream.`);
    }
    const stmObj = this.getObject(stmObjNum);
    if (!stmObj || stmObj.kind !== 'stream') throw new Error(`PDF file is corrupted: invalid /ObjStm ${stmObjNum}.`);
    const nVal = dictGet(stmObj, 'N');
    const firstVal = dictGet(stmObj, 'First');
    if (!nVal || !firstVal || nVal.kind !== 'int' || firstVal.kind !== 'int' || nVal.int < 0 || firstVal.int < 0) {
      throw new Error(`PDF file is corrupted: malformed /ObjStm ${stmObjNum} header.`);
    }
    const decoded = decodeStreamBytes(stmObj);
    const first = firstVal.int;
    if (first > decoded.length) throw new Error(`PDF file is corrupted: /ObjStm ${stmObjNum} /First out of bounds.`);
    if (nVal.int > MAX_OBJECTS || nVal.int > Math.floor(decoded.length / 2)) {
      throw new Error(`PDF file is corrupted: /ObjStm ${stmObjNum} /N out of range.`);
    }

    const hdr = new PDFParser(decoded.subarray(0, first), 0);
    const pairs = [];
    for (let i = 0; i < nVal.int; i++) {
      hdr.skipWS();
      const on = hdr.readInt();
      hdr.skipWS();
      const of = hdr.readInt();
      if (on === null || of === null || of < 0) throw new Error(`PDF file is corrupted: truncated /ObjStm ${stmObjNum} index.`);
      pairs.push({ objNum: on, off: of });
    }
    const table = new Map();
    for (const pr of pairs) {
      const start = first + pr.off;
      if (start < first || start >= decoded.length) throw new Error(`PDF file is corrupted: /ObjStm ${stmObjNum} entry out of bounds.`);
      const op = new PDFParser(decoded, start, this);
      const val = op.parseValue(0);
      table.set(pr.objNum, val);
      this.objCache.set(pr.objNum, val);
    }
    this.objStmCache.set(stmObjNum, table);
    return table.get(targetObjNum) ?? { kind: 'null' };
  }
}

function parseXRefTable(doc, p) {
  while (true) {
    p.skipWS();
    if (p.matchKeyword('trailer')) break;
    const startObj = p.readInt();
    if (startObj === null || startObj < 0) throw new Error('PDF file is corrupted: invalid xref subsection start.');
    p.skipWS();
    const count = p.readInt();
    if (count === null || count < 0 || count > MAX_OBJECTS || doc.xref.size + count > MAX_OBJECTS) {
      throw new Error('PDF file is corrupted: invalid xref subsection count.');
    }
    for (let i = 0; i < count; i++) {
      p.skipWS();
      const off = p.readInt();
      p.skipWS();
      const gen = p.readInt();
      p.skipWS();
      if (off === null || gen === null || p.pos >= p.data.length) {
        throw new Error('PDF file is corrupted: truncated xref entry.');
      }
      const flag = p.data[p.pos++];
      if (flag !== 110 && flag !== 102) throw new Error('PDF file is corrupted: invalid xref entry flag.');
      const objNum = startObj + i;
      if (!doc.xref.has(objNum)) {
        if (flag === 110) doc.xref.set(objNum, { kind: 1, offset: off, genOrIdx: gen, inUse: true });
        else doc.xref.set(objNum, { kind: 0, offset: 0, genOrIdx: 0, inUse: false });
      }
    }
  }
  p.skipWS();
  const trailer = p.parseValue(0);
  if (trailer.kind !== 'dict') throw new Error('PDF file is corrupted: invalid trailer dictionary.');
  return trailer;
}

function parseXRefStream(doc, p) {
  p.skipWS();
  const n1 = p.readInt();
  p.skipWS();
  const n2 = p.readInt();
  p.skipWS();
  if (n1 === null || n2 === null || !p.matchKeyword('obj')) {
    throw new Error('PDF file is corrupted: expected xref stream object.');
  }
  const val = p.parseValue(0);
  if (val.kind !== 'stream') throw new Error('PDF file is corrupted: invalid xref stream.');
  const typ = dictGet(val, 'Type');
  if (!typ || typ.kind !== 'name' || typ.name !== 'XRef') {
    throw new Error('PDF file is corrupted: object at startxref is not /XRef.');
  }
  const wVal = dictGet(val, 'W');
  if (!wVal || wVal.kind !== 'array' || wVal.array.length !== 3) {
    throw new Error('PDF file is corrupted: invalid /W array in xref stream.');
  }
  const w = wVal.array.map((x) => {
    if (x.kind !== 'int' || x.int < 0 || x.int > 8) throw new Error('PDF file is corrupted: invalid /W width.');
    return x.int;
  });
  const rowLen = w[0] + w[1] + w[2];
  if (rowLen === 0) throw new Error('PDF file is corrupted: zero-width xref stream entry.');

  const sizeVal = dictGet(val, 'Size');
  if (!sizeVal || sizeVal.kind !== 'int' || sizeVal.int <= 0) {
    throw new Error('PDF file is corrupted: missing /Size in xref stream.');
  }

  let indexPairs = [0, sizeVal.int];
  const idxVal = dictGet(val, 'Index');
  if (idxVal && idxVal.kind === 'array' && idxVal.array.length % 2 === 0) {
    indexPairs = idxVal.array.map((e) => {
      if (e.kind !== 'int') throw new Error('PDF file is corrupted: invalid /Index in xref stream.');
      return e.int;
    });
  }

  const decoded = decodeStreamBytes(val);
  const readBE = (off, len) => {
    let v = 0;
    for (let i = 0; i < len; i++) v = v * 256 + decoded[off + i];
    return v;
  };

  let pos = 0;
  for (let pIdx = 0; pIdx < indexPairs.length; pIdx += 2) {
    const startObj = indexPairs[pIdx];
    const count = indexPairs[pIdx + 1];
    if (count < 0 || doc.xref.size + count > MAX_OBJECTS) {
      throw new Error('PDF file is corrupted: xref stream exceeds object limit.');
    }
    for (let i = 0; i < count; i++) {
      if (pos + rowLen > decoded.length) throw new Error('PDF file is corrupted: truncated xref stream data.');
      const f1 = w[0] > 0 ? readBE(pos, w[0]) : 1;
      const f2 = readBE(pos + w[0], w[1]);
      const f3 = readBE(pos + w[0] + w[1], w[2]);
      pos += rowLen;

      const objNum = startObj + i;
      if (!doc.xref.has(objNum)) {
        if (f1 === 0) doc.xref.set(objNum, { kind: 0, offset: 0, genOrIdx: 0, inUse: false });
        else if (f1 === 1) doc.xref.set(objNum, { kind: 1, offset: f2, genOrIdx: f3, inUse: true });
        else if (f1 === 2) doc.xref.set(objNum, { kind: 2, offset: f2, genOrIdx: f3, inUse: true });
      }
    }
  }
  return { kind: 'dict', dict: val.dict };
}

function parsePDF(rawBytes) {
  const data = rawBytes instanceof Uint8Array ? rawBytes : new Uint8Array(rawBytes);
  if (data.length === 0) throw new Error('Not a PDF file: missing %PDF- header.');
  if (data.length > MAX_PDF_BYTES) throw new Error(`PDF exceeds the ${MAX_PDF_BYTES >> 20} MB size limit.`);

  const searchLimit = Math.min(data.length, 1024);
  const hdrIdx = indexOfBytes(data.subarray(0, searchLimit), PDF_HDR_BYTES, 0);
  if (hdrIdx < 0) throw new Error('Not a PDF file: missing %PDF- header.');

  let verEnd = hdrIdx + 5;
  while (verEnd < data.length && verEnd < hdrIdx + 12 && data[verEnd] !== 13 && data[verEnd] !== 10 && data[verEnd] !== 32) verEnd++;
  const version = asciiDecoder.decode(data.subarray(hdrIdx + 5, verEnd));

  const tailStart = Math.max(0, data.length - 8192);
  let sxIdx = lastIndexOfBytes(data, STARTXREF_BYTES, tailStart);
  if (sxIdx < 0) sxIdx = lastIndexOfBytes(data, STARTXREF_BYTES, 0);
  if (sxIdx < 0) throw new Error('PDF file is corrupted or truncated: missing startxref marker.');

  const sxParser = new PDFParser(data, sxIdx + STARTXREF_BYTES.length);
  sxParser.skipWS();
  const startXRef = sxParser.readInt();
  if (startXRef === null || startXRef < 0) throw new Error('PDF file is corrupted or truncated: invalid startxref offset.');

  const doc = new PDFDocument(data, hdrIdx, version);
  const visited = new Set();
  let cur = startXRef;
  let steps = 0;

  while (cur >= 0) {
    if (visited.has(cur)) throw new Error('PDF file is corrupted: cyclic xref /Prev reference.');
    if (++steps > MAX_PREV_CHAIN) throw new Error('PDF file is corrupted: too many incremental xref sections.');
    visited.add(cur);

    const absOff = doc.headerOffset + cur;
    if (absOff < 0 || absOff >= data.length) {
      throw new Error(`PDF file is corrupted or truncated: xref offset ${cur} out of bounds.`);
    }
    const p = new PDFParser(data, absOff, doc);
    p.skipWS();

    let trailer;
    if (p.matchKeyword('xref')) {
      trailer = parseXRefTable(doc, p);
      const stmOff = dictGet(trailer, 'XRefStm');
      if (stmOff && stmOff.kind === 'int') {
        const stmAbs = doc.headerOffset + stmOff.int;
        if (stmAbs >= 0 && stmAbs < data.length) {
          try { parseXRefStream(doc, new PDFParser(data, stmAbs, doc)); } catch { /* optional hybrid */ }
        }
      }
    } else {
      trailer = parseXRefStream(doc, p);
    }

    if (!doc.trailer) {
      doc.trailer = { kind: 'dict', dict: trailer.dict.slice() };
    } else {
      for (const e of trailer.dict) {
        if (!dictGet(doc.trailer, e.key)) doc.trailer.dict.push(e);
      }
    }

    const prev = dictGet(trailer, 'Prev');
    if (prev && prev.kind === 'int') cur = prev.int;
    else break;
  }

  const enc = dictGet(doc.trailer, 'Encrypt');
  if (enc && enc.kind !== 'null') {
    throw new Error('This PDF is encrypted or password-protected and cannot be processed.');
  }

  const rootRef = dictGet(doc.trailer, 'Root');
  if (!rootRef) throw new Error('PDF file is corrupted: trailer missing /Root.');
  const catalog = doc.resolve(rootRef);
  if (!catalog || catalog.kind !== 'dict') throw new Error('PDF file is corrupted: invalid /Root catalog.');
  const pagesRef = dictGet(catalog, 'Pages');
  if (!pagesRef) throw new Error('PDF file is corrupted: catalog missing /Pages.');

  const visitedPages = new Set();
  const walk = (ref, inherited, depth) => {
    if (depth > MAX_NEST_DEPTH) throw new Error('PDF file is corrupted: page tree exceeds maximum depth.');
    let objNum = 0;
    if (ref.kind === 'ref') {
      objNum = ref.objNum;
      if (visitedPages.has(objNum)) throw new Error(`PDF file is corrupted: cyclic page tree node ${objNum}.`);
      visitedPages.add(objNum);
    }
    const node = doc.resolve(ref);
    if (!node || node.kind !== 'dict') throw new Error('PDF file is corrupted: invalid page tree node.');

    const nextInh = { ...inherited };
    for (const k of ['Resources', 'MediaBox', 'CropBox', 'Rotate']) {
      const v = dictGet(node, k);
      if (v !== undefined) nextInh[k] = v;
    }

    const typ = dictGet(node, 'Type');
    if (typ && typ.kind === 'name' && typ.name === 'Page') {
      if (doc.pages.length >= MAX_PAGES) throw new Error(`PDF exceeds ${MAX_PAGES}-page limit.`);
      let rotation = 0;
      if (nextInh.Rotate) {
        try {
          const rv = doc.resolve(nextInh.Rotate);
          if (rv && rv.kind === 'int') rotation = normalizeRotation(rv.int);
        } catch { /* ignore */ }
      }
      let width = 0;
      let height = 0;
      if (nextInh.MediaBox) {
        try {
          const mb = doc.resolve(nextInh.MediaBox);
          if (mb && mb.kind === 'array' && mb.array.length === 4) {
            const x0 = valFloat(mb.array[0]);
            const y0 = valFloat(mb.array[1]);
            const x1 = valFloat(mb.array[2]);
            const y1 = valFloat(mb.array[3]);
            if (x0 !== null && y0 !== null && x1 !== null && y1 !== null) {
              width = Math.abs(x1 - x0);
              height = Math.abs(y1 - y0);
            }
          }
        } catch { /* ignore */ }
      }
      doc.pages.push({
        number: doc.pages.length + 1,
        objNum,
        rotation,
        width,
        height,
        inherited: nextInh,
      });
      return;
    }

    const kidsVal = dictGet(node, 'Kids');
    if (!kidsVal) throw new Error('PDF file is corrupted: /Pages node missing /Kids.');
    const kids = doc.resolve(kidsVal);
    if (!kids || kids.kind !== 'array') throw new Error('PDF file is corrupted: invalid /Kids array.');
    for (const kid of kids.array) walk(kid, nextInh, depth + 1);
  };

  walk(pagesRef, {}, 0);
  if (doc.pages.length === 0) throw new Error('PDF file is corrupted: document contains no pages.');
  return doc;
}

// --- Page Range Parser & Document Assembler ----------------------------------


// --- Reading PDF (the twin of pdfcontent.go and pdfread.go) ---------------------------------

const MAX_PDF_ITEMS = 1_000_000;
const MAX_PDF_CHARS = 8 * 1024 * 1024;
const MAX_PDF_FORMS = 2000;
const MAX_PDF_DEPTH = 4;
const MAX_CMAP_BUDGET = 70_000;
const MAC_ROMAN = Array.from('ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø¿¡¬√ƒ≈∆«»…\u00a0ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔ\uF8FFÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ');

const GLYPH_NAMES = (() => {
  const m = new Map();
  const ascii = 'space exclam quotedbl numbersign dollar percent ampersand quotesingle parenleft parenright asterisk plus comma hyphen period slash zero one two three four five six seven eight nine colon semicolon less equal greater question at'.split(' ');
  ascii.forEach((n, i) => m.set(n, 32 + i));
  for (let c = 65; c <= 90; c++) m.set(String.fromCharCode(c), c);
  for (let c = 97; c <= 122; c++) m.set(String.fromCharCode(c), c);
  'bracketleft backslash bracketright asciicircum underscore grave'.split(' ').forEach((n, i) => m.set(n, 91 + i));
  'braceleft bar braceright asciitilde'.split(' ').forEach((n, i) => m.set(n, 123 + i));
  const latin =
    'nbspace exclamdown cent sterling currency yen brokenbar section dieresis copyright ordfeminine guillemotleft logicalnot sfthyphen registered macron degree plusminus twosuperior threesuperior acute mu paragraph periodcentered cedilla onesuperior ordmasculine guillemotright onequarter onehalf threequarters questiondown ' +
    'Agrave Aacute Acircumflex Atilde Adieresis Aring AE Ccedilla Egrave Eacute Ecircumflex Edieresis Igrave Iacute Icircumflex Idieresis Eth Ntilde Ograve Oacute Ocircumflex Otilde Odieresis multiply Oslash Ugrave Uacute Ucircumflex Udieresis Yacute Thorn germandbls ' +
    'agrave aacute acircumflex atilde adieresis aring ae ccedilla egrave eacute ecircumflex edieresis igrave iacute icircumflex idieresis eth ntilde ograve oacute ocircumflex otilde odieresis divide oslash ugrave uacute ucircumflex udieresis yacute thorn ydieresis';
  latin.split(' ').forEach((n, i) => m.set(n, 0xa0 + i));
  const extra = {
    bullet: 0x2022, endash: 0x2013, emdash: 0x2014, quoteleft: 0x2018, quoteright: 0x2019, quotedblleft: 0x201c, quotedblright: 0x201d, quotesinglbase: 0x201a, quotedblbase: 0x201e,
    ellipsis: 0x2026, dagger: 0x2020, daggerdbl: 0x2021, perthousand: 0x2030, guilsinglleft: 0x2039, guilsinglright: 0x203a, Euro: 0x20ac, trademark: 0x2122, fi: 0xfb01, fl: 0xfb02,
    florin: 0x0192, OE: 0x0152, oe: 0x0153, Scaron: 0x0160, scaron: 0x0161, Zcaron: 0x017d, zcaron: 0x017e, Ydieresis: 0x0178, circumflex: 0x02c6, tilde: 0x02dc, minus: 0x2212,
    dotlessi: 0x0131, Lslash: 0x0141, lslash: 0x0142, fraction: 0x2044, nbspace2: 0xa0, hyphenminus: 0x2d, nonbreakingspace: 0xa0, softhyphen: 0xad, middot: 0xb7,
  };
  for (const [n, r] of Object.entries(extra)) m.set(n, r);
  return m;
})();

function glyphRune(name) {
  if (GLYPH_NAMES.has(name)) return [String.fromCodePoint(GLYPH_NAMES.get(name)), true];
  if (name.startsWith('uni') && name.length >= 7) {
    let v = 0;
    for (let i = 3; i < 7; i++) {
      const h = hexVal(name.charCodeAt(i));
      if (h < 0) return ['', false];
      v = (v << 4) | h;
    }
    return [String.fromCodePoint(v), true];
  }
  return ['', false];
}

// decodeUTF16 is utf16.Decode: a surrogate without its pair becomes U+FFFD.
function decodeUTF16(units) {
  let out = '';
  for (let i = 0; i < units.length; i++) {
    const u = units[i];
    if (u >= 0xd800 && u < 0xdc00 && i + 1 < units.length && units[i + 1] >= 0xdc00 && units[i + 1] < 0xe000) {
      out += String.fromCodePoint(0x10000 + ((u - 0xd800) << 10) + (units[i + 1] - 0xdc00));
      i++;
    } else if (u >= 0xd800 && u < 0xe000) {
      out += '\uFFFD';
    } else {
      out += String.fromCharCode(u);
    }
  }
  return out;
}

const isWSByte = (c) => c === 0 || c === 9 || c === 10 || c === 12 || c === 13 || c === 32;
const isDelimByte = (c) => c === 40 || c === 41 || c === 60 || c === 62 || c === 91 || c === 93 || c === 123 || c === 125 || c === 47 || c === 37;
const hexVal = (c) => (c >= 48 && c <= 57 ? c - 48 : c >= 97 && c <= 102 ? c - 87 : c >= 65 && c <= 70 ? c - 55 : -1);

// parseNum reads a PDF number. It returns null when the token is not one.
function parseNum(t) {
  let i = 0;
  let neg = false;
  while (i < t.length && (t[i] === '+' || t[i] === '-')) {
    if (t[i] === '-') neg = true;
    i++;
  }
  const start = i;
  let digits = 0;
  while (i < t.length && t[i] >= '0' && t[i] <= '9') {
    i++;
    digits++;
  }
  if (i < t.length && t[i] === '.') {
    i++;
    while (i < t.length && t[i] >= '0' && t[i] <= '9') {
      i++;
      digits++;
    }
  }
  if (i !== t.length || digits === 0) return null;
  let f = Number(t.slice(start));
  if (!Number.isFinite(f)) return null;
  if (neg) f = -f;
  return f;
}

const latin1 = (bytes) => {
  let s = '';
  for (let i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i]);
  return s;
};

class Lexer {
  constructor(d) {
    this.d = d;
    this.p = 0;
  }

  // next reads the next operand or operator. An operator has kind 'o'.
  next(depth) {
    const d = this.d;
    while (this.p < d.length) {
      const c = d[this.p];
      if (isWSByte(c)) {
        this.p++;
      } else if (c === 0x25) {
        while (this.p < d.length && d[this.p] !== 10 && d[this.p] !== 13) this.p++;
      } else if (c === 0x28) {
        return { kind: 's', s: this.literal() };
      } else if (c === 0x3c && this.p + 1 < d.length && d[this.p + 1] === 0x3c) {
        this.p += 2;
        let level = 1;
        while (this.p < d.length && level > 0) {
          if (d[this.p] === 0x28) {
            this.literal();
          } else if (d[this.p] === 0x3c && this.p + 1 < d.length && d[this.p + 1] === 0x3c) {
            level++;
            this.p += 2;
          } else if (d[this.p] === 0x3e && this.p + 1 < d.length && d[this.p + 1] === 0x3e) {
            level--;
            this.p += 2;
          } else {
            this.p++;
          }
        }
        return { kind: 'd' };
      } else if (c === 0x3c) {
        this.p++;
        const out = [];
        let hi = -1;
        while (this.p < d.length && d[this.p] !== 0x3e) {
          const v = hexVal(d[this.p]);
          if (v >= 0) {
            if (hi < 0) hi = v;
            else {
              out.push((hi << 4) | v);
              hi = -1;
            }
          }
          this.p++;
        }
        if (hi >= 0) out.push(hi << 4);
        this.p++;
        return { kind: 's', s: Uint8Array.from(out) };
      } else if (c === 0x5b) {
        this.p++;
        const arr = [];
        while (depth < 8) {
          while (this.p < d.length && isWSByte(d[this.p])) this.p++;
          if (this.p >= d.length) break;
          if (d[this.p] === 0x5d) {
            this.p++;
            break;
          }
          const op = this.next(depth + 1);
          if (op === null) break;
          if (op.kind !== 'o' && arr.length < 1 << 20) arr.push(op);
        }
        return { kind: 'a', arr };
      } else if (c === 0x5d || c === 0x29 || c === 0x3e || c === 0x7b || c === 0x7d) {
        this.p++;
      } else if (c === 0x2f) {
        const s = this.p + 1;
        this.p++;
        while (this.p < d.length && !isWSByte(d[this.p]) && !isDelimByte(d[this.p])) this.p++;
        return { kind: '/', s: latin1(d.subarray(s, this.p)) };
      } else {
        const s = this.p;
        while (this.p < d.length && !isWSByte(d[this.p]) && !isDelimByte(d[this.p])) this.p++;
        const tok = latin1(d.subarray(s, this.p));
        const f = parseNum(tok);
        if (f !== null) return { kind: 'n', num: f };
        return { kind: 'o', s: tok };
      }
    }
    return null;
  }

  literal() {
    const d = this.d;
    this.p++;
    let level = 1;
    const out = [];
    while (this.p < d.length) {
      const c = d[this.p++];
      if (c === 0x5c) {
        if (this.p >= d.length) return Uint8Array.from(out);
        const e = d[this.p++];
        switch (e) {
          case 0x6e:
            out.push(10);
            break;
          case 0x72:
            out.push(13);
            break;
          case 0x74:
            out.push(9);
            break;
          case 0x62:
            out.push(8);
            break;
          case 0x66:
            out.push(12);
            break;
          case 13:
            if (this.p < d.length && d[this.p] === 10) this.p++;
            break;
          case 10:
            break;
          default:
            if (e >= 0x30 && e <= 0x37) {
              let v = e - 0x30;
              for (let k = 0; k < 2 && this.p < d.length && d[this.p] >= 0x30 && d[this.p] <= 0x37; k++) {
                v = v * 8 + (d[this.p] - 0x30);
                this.p++;
              }
              out.push(v & 0xff);
            } else {
              out.push(e);
            }
        }
      } else if (c === 0x28) {
        level++;
        out.push(c);
      } else if (c === 0x29) {
        level--;
        if (level === 0) return Uint8Array.from(out);
        out.push(c);
      } else {
        out.push(c);
      }
    }
    return Uint8Array.from(out);
  }
}

// --- What the PDF exposes to the reader (the twin of pdftool/access.go) ---

const NULL_VALUE = { kind: 'null' };
const dictVal = (pd, v, key) => {
  const e = dictGet(v, key);
  return e === undefined ? NULL_VALUE : pd.resolve(e);
};
const numOf = (v) => {
  if (!v) return null;
  if (v.kind === 'int') return v.int;
  if (v.kind === 'real') return parseNum(v.real);
  return null;
};
const CORRUPT_PREFIX = 'PDF file is corrupted';

function decodeStream(pd, stm) {
  if (!stm || stm.kind !== 'stream') throw new Error(`${CORRUPT_PREFIX}: not a stream`);
  const cp = { ...stm, dict: stm.dict.slice() };
  cp.dict = cp.dict.map((e) => {
    if (e.key !== 'Filter' && e.key !== 'DecodeParms') return e;
    let r = pd.resolve(e.val);
    if (r.kind === 'array' && e.key === 'DecodeParms' && r.array.length > 0) r = pd.resolve(r.array[0]);
    if (r.kind === 'dict' && e.key === 'DecodeParms') r = resolveDeep(pd, r);
    return { key: e.key, val: r };
  });
  return decodeStreamBytes(cp);
}

function resolveDeep(pd, v) {
  const cur = pd.resolve(v);
  if (cur.kind === 'dict' || cur.kind === 'stream') return { ...cur, dict: cur.dict.map((e) => (e.val.kind === 'ref' ? { key: e.key, val: pd.resolve(e.val) } : e)) };
  if (cur.kind === 'array') return { ...cur, array: cur.array.map((e) => (e.kind === 'ref' ? pd.resolve(e) : e)) };
  return cur;
}

function pageContents(pd, page) {
  let node = pd.getObject(pd.pages[page - 1].objNum);
  node = pd.resolve(node);
  if (!node || node.kind !== 'dict') throw new Error(`${CORRUPT_PREFIX}: invalid page object`);
  let cv = dictGet(node, 'Contents');
  if (cv === undefined) return null;
  cv = pd.resolve(cv);
  let streams = [];
  if (cv.kind === 'stream') streams = [cv];
  else if (cv.kind === 'array') {
    for (const e of cv.array) {
      const s = pd.resolve(e);
      if (s.kind === 'stream') streams.push(s);
    }
  }
  const parts = [];
  let total = 0;
  for (const s of streams) {
    const b = decodeStream(pd, s);
    if (total + b.length > 4 * MAX_INFLATE_BYTES) throw new Error(`${CORRUPT_PREFIX}: the content of page ${page} is too large`);
    parts.push(b, Uint8Array.of(10));
    total += b.length;
  }
  const out = new Uint8Array(total + streams.length);
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

function pageResources(pd, page) {
  const rv = pd.pages[page - 1].inherited.Resources;
  return rv === undefined ? NULL_VALUE : pd.resolve(rv);
}

// --- Fonts ---

function parseCMap(data, m) {
  const lx = new Lexer(data);
  let prev = [];
  let budget = MAX_CMAP_BUDGET - m.size;
  let codeBytes = 0;
  const hexText = (b) => {
    const u = [];
    for (let i = 0; i + 1 < b.length; i += 2) u.push((b[i] << 8) | b[i + 1]);
    return decodeUTF16(u);
  };
  const val = (b) => {
    if (b.length > 4) return -1;
    let v = 0;
    for (const c of b) v = v * 256 + c;
    return v;
  };
  let mode = '';
  for (;;) {
    const op = lx.next(0);
    if (op === null) break;
    if (op.kind === 'o') {
      switch (op.s) {
        case 'beginbfchar':
          mode = 'char';
          prev = [];
          break;
        case 'beginbfrange':
          mode = 'range';
          prev = [];
          break;
        case 'begincodespacerange':
          mode = 'space';
          prev = [];
          break;
        case 'endbfchar':
        case 'endbfrange':
        case 'endcodespacerange':
          mode = '';
          prev = [];
          break;
      }
      continue;
    }
    prev.push(op);
    if (mode === 'space' && prev.length === 2) {
      if (prev[0].kind === 's' && codeBytes === 0) codeBytes = prev[0].s.length;
      prev = [];
    } else if (mode === 'char' && prev.length === 2) {
      if (prev[0].kind === 's' && prev[1].kind === 's' && budget > 0) {
        m.set(val(prev[0].s), hexText(prev[1].s));
        budget--;
      }
      prev = [];
    } else if (mode === 'range' && prev.length === 3) {
      if (prev[0].kind === 's' && prev[1].kind === 's') {
        const lo = val(prev[0].s);
        const hi = val(prev[1].s);
        if (prev[2].kind === 's') {
          const base = Array.from(hexText(prev[2].s), (ch) => ch.codePointAt(0));
          for (let c = lo; c <= hi && budget > 0 && base.length > 0; c++) {
            const r = base.slice();
            let cp = r[r.length - 1] + (c - lo);
            if (cp > 0x10ffff || (cp >= 0xd800 && cp <= 0xdfff)) cp = 0xfffd;
            r[r.length - 1] = cp;
            m.set(c, String.fromCodePoint(...r));
            budget--;
          }
        } else if (prev[2].kind === 'a') {
          for (let i = 0; i < prev[2].arr.length; i++) {
            if (lo + i > hi || budget <= 0) break;
            const e = prev[2].arr[i];
            if (e.kind === 's') {
              m.set(lo + i, hexText(e.s));
              budget--;
            }
          }
        }
      }
      prev = [];
    }
  }
  return codeBytes;
}

const toI = (n) => Math.trunc(n);

function loadFont(pd, fv) {
  const f = { two: false, toUni: new Map(), enc: new Array(256).fill(''), widths: new Map(), dw: 0, hasW: false, missing: 0, face: 0, bold: false, italic: false, mono: false, unknown: false };
  const sub = dictVal(pd, fv, 'Subtype');
  const base = dictVal(pd, fv, 'BaseFont');
  let name = (base.name || '').toLowerCase();
  if (name.indexOf('+') === 6) name = name.slice(7);
  let desc = fv;
  if (sub.kind === 'name' && sub.name === 'Type0') {
    f.two = true;
    const da = dictVal(pd, fv, 'DescendantFonts');
    if (da.kind === 'array' && da.array.length > 0) {
      const d0 = pd.resolve(da.array[0]);
      if (d0.kind === 'dict') {
        desc = d0;
        f.dw = 1000;
        const dw = numOf(dictVal(pd, d0, 'DW'));
        if (dw !== null) f.dw = toI(dw);
        const w = dictVal(pd, d0, 'W');
        if (w.kind === 'array') {
          f.widths = new Map();
          f.hasW = true;
          const arr = w.array;
          for (let i = 0; i < arr.length && f.widths.size < 65536; ) {
            const c = numOf(pd.resolve(arr[i]));
            if (c === null || i + 1 >= arr.length) break;
            const nx = pd.resolve(arr[i + 1]);
            if (nx.kind === 'array') {
              nx.array.forEach((e, k) => {
                const n = numOf(pd.resolve(e));
                if (n !== null && f.widths.size < 65536) f.widths.set(toI(c) + k, toI(n));
              });
              i += 2;
            } else if (i + 2 < arr.length) {
              const hiV = numOf(nx) ?? 0;
              const n = numOf(pd.resolve(arr[i + 2]));
              if (n !== null) for (let k = toI(c); k <= toI(hiV) && k - toI(c) < 65536 && f.widths.size < 65536; k++) f.widths.set(k, toI(n));
              i += 3;
            } else {
              break;
            }
          }
        }
      }
    }
  } else {
    const w = dictVal(pd, fv, 'Widths');
    if (w.kind === 'array') {
      let fc = 0;
      const fcv = numOf(dictVal(pd, fv, 'FirstChar'));
      if (fcv !== null) fc = toI(fcv);
      f.widths = new Map();
      f.hasW = true;
      for (let i = 0; i < w.array.length; i++) {
        if (i > 1024) break;
        const n = numOf(pd.resolve(w.array[i]));
        if (n !== null) f.widths.set(fc + i, toI(n));
      }
    }
  }
  let flags = 0;
  const fd = dictVal(pd, desc, 'FontDescriptor');
  if (fd.kind === 'dict') {
    const fl = numOf(dictVal(pd, fd, 'Flags'));
    if (fl !== null) flags = toI(fl);
    const mw = numOf(dictVal(pd, fd, 'MissingWidth'));
    if (mw !== null) f.missing = toI(mw);
    const fn = dictVal(pd, fd, 'FontName');
    if (name === '') name = (fn.name || '').toLowerCase();
  }
  f.bold = name.includes('bold') || name.includes('black') || name.includes('heavy') || name.includes('semibold');
  f.italic = name.includes('italic') || name.includes('oblique') || (flags & 64) !== 0;
  f.mono = name.includes('courier') || name.includes('mono') || name.includes('consolas') || name.includes('menlo') || name.includes('typewriter') || (flags & 1) !== 0;
  f.face = faceIndex(f.mono, f.bold, f.italic);

  let codeBytes = 0;
  const tu = dictVal(pd, fv, 'ToUnicode');
  if (tu.kind === 'stream') {
    try {
      codeBytes = parseCMap(decodeStream(pd, tu), f.toUni);
    } catch {
      // a map that cannot be read is no map
    }
  }
  if (f.two && codeBytes === 1) f.two = false;
  if (!f.two) {
    for (let c = 0; c < 256; c++) f.enc[c] = c < 0x80 ? String.fromCharCode(c) : String.fromCodePoint(winAnsiRune(c));
    const ev = dictVal(pd, fv, 'Encoding');
    let baseName = '';
    if (ev.kind === 'name') baseName = ev.name;
    else if (ev.kind === 'dict') baseName = dictVal(pd, ev, 'BaseEncoding').name || '';
    if (baseName === 'MacRomanEncoding') for (let c = 0x80; c < 256; c++) f.enc[c] = MAC_ROMAN[c - 0x80];
    if (ev.kind === 'dict') {
      const diffs = dictVal(pd, ev, 'Differences');
      if (diffs.kind === 'array') {
        let code = 0;
        for (let i = 0; i < diffs.array.length; i++) {
          if (i > 1024) break;
          const e = pd.resolve(diffs.array[i]);
          const n = numOf(e);
          if (n !== null) {
            code = toI(n);
          } else if (e.kind === 'name') {
            if (code >= 0 && code < 256) {
              const [s, ok] = glyphRune(e.name);
              f.enc[code] = ok ? s : '\uFFFD';
            }
            code++;
          }
        }
      }
    }
  }
  return f;
}

function fontWidth(f, code) {
  if (f.hasW) {
    if (f.widths.has(code)) return f.widths.get(code);
    return f.two ? f.dw : f.missing;
  }
  if (f.two) return f.dw;
  if (f.mono) return 600;
  let c = code;
  const r = Array.from(f.enc[code & 255]);
  if (r.length === 1) {
    const wc = winAnsiCode(r[0].codePointAt(0));
    if (wc >= 0) c = wc;
  }
  return helvWidth(c, f.bold);
}

function fontDecode(f, s, fn) {
  if (f.two) {
    for (let i = 0; i + 1 < s.length; i += 2) {
      const code = (s[i] << 8) | s[i + 1];
      let text = f.toUni.get(code);
      if (text === undefined) {
        text = '\uFFFD';
        f.unknown = true;
      }
      fn(code, text, fontWidth(f, code), false);
    }
    return;
  }
  for (const b of s) {
    let text = f.toUni.get(b);
    if (text === undefined) text = f.enc[b];
    if (text === '\uFFFD') f.unknown = true;
    fn(b, text, fontWidth(f, b), true);
  }
}

// --- The interpreter ---

const mul = (a, b) => [a[0] * b[0] + a[1] * b[2], a[0] * b[1] + a[1] * b[3], a[2] * b[0] + a[3] * b[2], a[2] * b[1] + a[3] * b[3], a[4] * b[0] + a[5] * b[2] + b[4], a[4] * b[1] + a[5] * b[3] + b[5]];
const roundTo = (x, places) => Math.floor(x * places + 0.5) / places;

class Interp {
  constructor(pd) {
    this.pd = pd;
    this.items = [];
    this.fonts = new Map();
    this.forms = 0;
    this.chars = 0;
    this.images = 0;
    this.broken = false;
  }

  run(content, res, ctm, depth, active) {
    const pd = this.pd;
    const lx = new Lexer(content);
    let gs = { ctm, font: null, size: 0, tc: 0, tw: 0, th: 1, tl: 0 };
    const stack = [];
    let tm = [1, 0, 0, 1, 0, 0];
    let tlm = tm.slice();
    let args = [];
    const fontDict = dictVal(pd, res, 'Font');
    const xobjs = dictVal(pd, res, 'XObject');

    const show = (parts) => {
      if (!gs.font) return;
      const m = mul(tm, gs.ctm);
      const x = m[4];
      const y = m[5];
      if (Math.abs(m[1]) > Math.abs(m[0])) return;
      const sy = Math.sqrt(m[2] * m[2] + m[3] * m[3]);
      const size = roundTo(gs.size * sy, 100);
      let text = '';
      let tx = 0;
      for (const p of parts) {
        if (p.kind === 'n') {
          tx -= ((p.num / 1000) * gs.size) * gs.th;
          if (p.num <= -180 && text.length > 0 && !text.endsWith(' ')) text += ' ';
          continue;
        }
        fontDecode(gs.font, p.s, (code, t, w, single) => {
          text += t;
          let adv = (w / 1000) * gs.size + gs.tc;
          if (single && code === 32) adv += gs.tw;
          tx += adv * gs.th;
        });
      }
      tm[4] = tx * tm[0] + tm[4];
      tm[5] = tx * tm[1] + tm[5];
      const e = mul(tm, gs.ctm);
      const w = Math.abs(e[4] - x);
      if (text === '' || !Number.isFinite(x) || !Number.isFinite(y) || !Number.isFinite(size) || !Number.isFinite(w)) return;
      this.chars += utf8Encoder.encode(text).length;
      if (this.items.length >= MAX_PDF_ITEMS || this.chars > MAX_PDF_CHARS) throw new Error(`the PDF has more text than the converter reads (${MAX_PDF_ITEMS} items, ${MAX_PDF_CHARS >> 20} MiB)`);
      this.items.push({ x, y, w, size, text, bold: gs.font.bold, italic: gs.font.italic, mono: gs.font.mono });
    };
    const newline = () => {
      tlm = mul([1, 0, 0, 1, 0, -gs.tl], tlm);
      tm = tlm.slice();
    };

    for (;;) {
      const op = lx.next(0);
      if (op === null) break;
      if (op.kind !== 'o') {
        if (args.length < 64) args.push(op);
        continue;
      }
      const n = (i) => (i < args.length && args[i].kind === 'n' ? args[i].num : 0);
      switch (op.s) {
        case 'q':
          if (stack.length < 256) stack.push({ ...gs });
          break;
        case 'Q':
          if (stack.length > 0) gs = stack.pop();
          break;
        case 'cm':
          if (args.length >= 6) gs.ctm = mul([n(0), n(1), n(2), n(3), n(4), n(5)], gs.ctm);
          break;
        case 'BT':
          tm = [1, 0, 0, 1, 0, 0];
          tlm = tm.slice();
          break;
        case 'Tf':
          if (args.length >= 2 && args[0].kind === '/') {
            gs.size = n(1);
            gs.font = null;
            const fe = dictGet(fontDict, args[0].s);
            if (fe !== undefined) {
              const key = fe.kind === 'ref' ? fe.objNum : -1;
              if (key >= 0 && this.fonts.has(key)) {
                gs.font = this.fonts.get(key);
              } else {
                const fv = pd.resolve(fe);
                if (fv.kind === 'dict') {
                  const f = loadFont(pd, fv);
                  gs.font = f;
                  if (key >= 0) this.fonts.set(key, f);
                }
              }
            }
          }
          break;
        case 'Tc':
          gs.tc = n(0);
          break;
        case 'Tw':
          gs.tw = n(0);
          break;
        case 'Tz':
          gs.th = n(0) / 100;
          break;
        case 'TL':
          gs.tl = n(0);
          break;
        case 'Td':
          tlm = mul([1, 0, 0, 1, n(0), n(1)], tlm);
          tm = tlm.slice();
          break;
        case 'TD':
          gs.tl = -n(1);
          tlm = mul([1, 0, 0, 1, n(0), n(1)], tlm);
          tm = tlm.slice();
          break;
        case 'Tm':
          if (args.length >= 6) {
            tm = [n(0), n(1), n(2), n(3), n(4), n(5)];
            tlm = tm.slice();
          }
          break;
        case 'T*':
          newline();
          break;
        case 'Tj':
          if (args.length > 0 && args[0].kind === 's') show(args.slice(0, 1));
          break;
        case "'":
          newline();
          if (args.length > 0 && args[0].kind === 's') show(args.slice(0, 1));
          break;
        case '"':
          if (args.length >= 3) {
            gs.tw = n(0);
            gs.tc = n(1);
            newline();
            if (args[2].kind === 's') show(args.slice(2, 3));
          }
          break;
        case 'TJ':
          if (args.length > 0 && args[0].kind === 'a') show(args[0].arr);
          break;
        case 'BI': {
          this.images++;
          const EI = Uint8Array.of(0x45, 0x49);
          while (lx.p < content.length) {
            const e = indexOfBytes(content, EI, lx.p);
            if (e < 0) {
              lx.p = content.length;
              break;
            }
            if ((e === 0 || isWSByte(content[e - 1])) && (e + 2 >= content.length || isWSByte(content[e + 2]))) {
              lx.p = e + 2;
              break;
            }
            lx.p = e + 2;
          }
          break;
        }
        case 'Do':
          if (args.length > 0 && args[0].kind === '/') this.xobject(args[0].s, xobjs, res, gs.ctm, depth, active);
          break;
      }
      args = [];
    }
  }

  xobject(name, xobjs, res, ctm, depth, active) {
    const pd = this.pd;
    const xe = dictGet(xobjs, name);
    if (xe === undefined) return;
    const objNum = xe.kind === 'ref' ? xe.objNum : -1;
    const xv = pd.resolve(xe);
    if (xv.kind !== 'stream') return;
    const sub = dictVal(pd, xv, 'Subtype');
    if (sub.name === 'Image') {
      this.images++;
      return;
    }
    if (sub.name !== 'Form') return;
    if (depth >= MAX_PDF_DEPTH || this.forms >= MAX_PDF_FORMS || (objNum >= 0 && active.has(objNum))) {
      this.broken = true;
      return;
    }
    let data;
    try {
      data = decodeStream(pd, xv);
    } catch {
      this.broken = true;
      return;
    }
    this.forms++;
    let m = [1, 0, 0, 1, 0, 0];
    const mv = dictVal(pd, xv, 'Matrix');
    if (mv.kind === 'array' && mv.array.length === 6) m = mv.array.map((e) => numOf(pd.resolve(e)) ?? 0);
    let fres = res;
    const r = dictVal(pd, xv, 'Resources');
    if (r.kind === 'dict') fres = r;
    if (objNum >= 0) active.add(objNum);
    try {
      this.run(data, fres, mul(m, ctm), depth + 1, active);
    } finally {
      if (objNum >= 0) active.delete(objNum);
    }
  }
}

// --- Lines, blocks ---

const RE_PAGE_NO = /^page[ \t\n\f\r]+[0-9]+([ \t\n\f\r]+(of|\/)[ \t\n\f\r]+[0-9]+)?$/i;
const RE_DIGITS = /[0-9]+/g;
const RE_MARKER = /^(?:[•◦▪■●○‣·]|[-–*]|[0-9]{1,3}[.)])$/;
const RE_MARKER_TEXT = /^(?:([•◦▪■●○‣·])|([-–*])|([0-9]{1,3})[.)])[ \t\n\f\r]+[^ \t\n\f\r]/;

const segText = (s) => plain(s.runs);
const lineText = (l) => l.segs.map(segText).join(' ');

function addRun(runs, text, bold, italic, mono) {
  const last = runs[runs.length - 1];
  if (last && last.bold === bold && last.italic === italic && last.code === mono) {
    last.text += text;
    return runs;
  }
  runs.push({ text, bold, italic, underline: false, code: mono, link: '' });
  return runs;
}

const sortStable = (arr, less) => {
  // Array.prototype.sort is stable; the comparator turns less into an order.
  arr.sort((a, b) => (less(a, b) ? -1 : less(b, a) ? 1 : 0));
};

function buildLines(items, page, height) {
  const kept = items.filter((it) => it.text !== '');
  sortStable(kept, (a, b) => a.y > b.y);
  if (height <= 0) for (const it of kept) height = Math.max(height, it.y + it.size);
  const lines = [];
  for (let i = 0; i < kept.length; ) {
    const anchor = kept[i];
    let j = i;
    while (j < kept.length && anchor.y - kept[j].y <= anchor.size * 0.35) j++;
    const row = kept.slice(i, j);
    sortStable(row, (a, b) => a.x < b.x);
    i = j;
    const ln = { y: anchor.y, size: 0, x0: 0, segs: [], mono: true, bold: true, chars: 0, page, zone: false };
    let cur = null;
    let prev = null;
    for (const it of row) {
      const blankItem = goTrim(it.text) === '';
      if (!blankItem) {
        ln.size = Math.max(ln.size, it.size);
        if (!it.mono) ln.mono = false;
        if (!it.bold) ln.bold = false;
        ln.chars += Array.from(it.text).length;
      }
      if (prev && it.text === prev.text && Math.abs(it.x - prev.x) < 1 && Math.abs(it.y - prev.y) < 1) continue;
      const size = prev ? Math.max(prev.size, it.size) : it.size;
      const gap = prev ? it.x - (prev.x + prev.w) : 0;
      if (cur === null || (prev && gap > size * 0.9 && !(it.mono && prev.mono))) {
        cur = { x0: it.x, x1: 0, runs: [] };
        ln.segs.push(cur);
        addRun(cur.runs, it.text, it.bold, it.italic, it.mono);
      } else {
        let text = it.text;
        if (it.mono && prev.mono) {
          const cw = size * 0.6;
          const n = Math.trunc(roundTo(gap / cw, 1));
          if (n > 0 && !plain(cur.runs).endsWith(' ')) text = ' '.repeat(Math.min(n, 200)) + text;
        } else if (gap > size * 0.2 && !plain(cur.runs).endsWith(' ') && !text.startsWith(' ')) {
          text = ' ' + text;
        }
        addRun(cur.runs, text, it.bold, it.italic, it.mono);
      }
      cur.x1 = it.x + it.w;
      prev = it;
    }
    const segs = ln.segs.filter((s) => goTrim(plain(s.runs)) !== '');
    if (segs.length === 0) continue;
    for (const s of segs) {
      if (!ln.mono) s.runs = trimInlines(s.runs);
      else s.runs[s.runs.length - 1].text = trimRightChars(s.runs[s.runs.length - 1].text, ' ');
    }
    ln.segs = segs;
    ln.x0 = segs[0].x0;
    ln.zone = ln.y > height - 50 || ln.y < 50;
    lines.push(ln);
  }
  return lines;
}

function structurePDF(pages, heights) {
  const perPage = pages.map((items, i) => buildLines(items, i, heights[i]));
  const counts = new Map();
  for (const lines of perPage) {
    const seen = new Set();
    for (const l of lines) if (l.zone) seen.add(lineText(l).replace(RE_DIGITS, '#'));
    for (const k of seen) counts.set(k, (counts.get(k) || 0) + 1);
  }
  const need = Math.min(pages.length, 3);
  const all = [];
  for (const lines of perPage) {
    for (const l of lines) {
      if (RE_PAGE_NO.test(goTrim(lineText(l)))) continue;
      if (l.zone && need >= 2 && (counts.get(lineText(l).replace(RE_DIGITS, '#')) || 0) >= need) continue;
      all.push(l);
    }
  }
  if (all.length === 0) return [];
  const hist = new Map();
  let boldChars = 0;
  let totalChars = 0;
  for (const l of all) {
    if (!l.mono) {
      const k = roundTo(l.size, 2);
      hist.set(k, (hist.get(k) || 0) + l.chars);
      totalChars += l.chars;
      if (l.bold) boldChars += l.chars;
    }
  }
  let body = 0;
  let bestN = -1;
  for (const k of Array.from(hist.keys()).sort((a, b) => a - b)) {
    if (hist.get(k) > bestN) {
      body = k;
      bestN = hist.get(k);
    }
  }
  if (body <= 0) body = 11;
  const mostlyBold = totalChars > 0 && boldChars * 10 > totalChars * 6;
  return new PdfStructure(all, body, mostlyBold).run();
}

const segRuns = (l) => {
  const out = [];
  l.segs.forEach((sg, i) => {
    if (i > 0) addRun(out, ' ', false, false, false);
    for (const r of sg.runs) addRun(out, r.text, r.bold, r.italic, r.code);
  });
  return out;
};

class PdfStructure {
  constructor(lines, body, mostlyBold) {
    this.lines = lines;
    this.body = body;
    this.mostlyBold = mostlyBold;
    this.out = [];
  }

  listStart(l) {
    if (l.mono) return null;
    if (l.segs.length >= 2 && RE_MARKER.test(goTrim(segText(l.segs[0])))) {
      const m = goTrim(segText(l.segs[0]));
      let kind = 'bullets';
      let number = 0;
      if (m[0] >= '0' && m[0] <= '9') {
        kind = 'numbered';
        const n = atoi(m.replace(/[.)]+$/, ''));
        number = Number.isNaN(n) ? 0 : n;
      }
      let rest = [];
      l.segs.slice(1).forEach((sg, i) => {
        if (i > 0) rest = addRun(rest, ' ', false, false, false);
        rest.push(...sg.runs.map((r) => ({ ...r })));
      });
      return { kind, number, textX: l.segs[1].x0, runs: merge(rest) };
    }
    if (l.segs.length === 1) {
      const t = segText(l.segs[0]);
      const m = groups(RE_MARKER_TEXT.exec(t));
      if (m) {
        let kind = 'bullets';
        let number = 0;
        if (m[3] !== '') {
          kind = 'numbered';
          const n = atoi(m[3]);
          number = Number.isNaN(n) ? 0 : n;
        }
        const last = Array.from(m[0]).pop();
        let skip = m[0].length - last.length;
        let rest = [];
        for (const in_ of l.segs[0].runs) {
          if (skip >= in_.text.length) {
            skip -= in_.text.length;
            continue;
          }
          rest.push({ ...in_, text: in_.text.slice(skip) });
          skip = 0;
        }
        rest = trimInlines(rest);
        if (rest.length > 0) return { kind, number, textX: l.x0 + 14, runs: rest };
      }
    }
    return null;
  }

  isTabular(l) {
    return !l.mono && l.segs.length >= 2;
  }

  gapOK(a, b, limit) {
    if (a.page !== b.page) return false;
    const g = a.y - b.y;
    return g >= a.size * 0.3 && g <= a.size * limit;
  }

  run() {
    const ls = this.lines;
    for (let i = 0; i < ls.length; ) {
      const l = ls[i];
      if (l.mono) {
        i = this.code(i);
      } else if (this.listStart(l) !== null) {
        i = this.list(i);
      } else {
        if (this.isTabular(l)) {
          const t = this.table(i);
          if (t !== null) {
            i = t;
            continue;
          }
        }
        i = this.text(i);
      }
    }
    return this.out;
  }

  code(i) {
    const ls = this.lines;
    const rows = [];
    let minX = ls[i].x0;
    let j = i;
    while (j < ls.length && ls[j].mono && (j === i || this.gapOK(ls[j - 1], ls[j], 1.6) || (ls[j - 1].page === ls[j].page && ls[j - 1].y - ls[j].y > 0 && ls[j - 1].y - ls[j].y <= ls[j - 1].size * 3.2))) {
      minX = Math.min(minX, ls[j].x0);
      j++;
    }
    for (let k = i; k < j; k++) {
      const l = ls[k];
      const cw = l.size * 0.6;
      if (k > i) {
        const n = Math.trunc(roundTo((ls[k - 1].y - l.y) / lineHeight(l.size), 1)) - 1;
        if (n > 0) for (let e = 0; e < Math.min(n, 50); e++) rows.push('');
      }
      const indent = ' '.repeat(Math.min(Math.trunc(roundTo((l.x0 - minX) / cw, 1)), 200));
      let text = '';
      l.segs.forEach((sg, si) => {
        if (si > 0) {
          const n = Math.trunc(roundTo((sg.x0 - l.segs[si - 1].x1) / cw, 1));
          text += ' '.repeat(Math.max(Math.min(n, 200), 1));
        }
        text += segText(sg);
      });
      rows.push(indent + text);
    }
    this.out.push({ kind: 'code', text: rows.join('\n') });
    return j;
  }

  text(i) {
    const ls = this.lines;
    const l = ls[i];
    const ratio = l.size / this.body;
    let level = 0;
    if (ratio >= 1.75) level = 1;
    else if (ratio >= 1.5) level = 2;
    else if (ratio >= 1.28) level = 3;
    else if (ratio >= 1.1) level = 4;
    if (level > 0) {
      let runs = segRuns(l);
      let j = i + 1;
      while (j < ls.length && !ls[j].mono && Math.abs(ls[j].size - l.size) < 0.5 && this.gapOK(ls[j - 1], ls[j], 1.45)) {
        runs = addRun(runs, ' ', false, false, false);
        runs.push(...segRuns(ls[j]));
        j++;
      }
      this.out.push({ kind: 'heading', level, inlines: unbold(runs) });
      return j;
    }
    if (l.bold && !this.mostlyBold && l.chars <= 90 && ratio >= 0.9 && l.segs.length === 1) {
      const alone = i + 1 >= ls.length || !this.gapOK(l, ls[i + 1], 1.55) || Math.abs(ls[i + 1].size - l.size) >= 0.6;
      const before = i === 0 || !this.gapOK(ls[i - 1], l, 1.55);
      if (alone && before) {
        this.out.push({ kind: 'heading', level: 5, inlines: unbold(segRuns(l)) });
        return i + 1;
      }
    }
    let runs = segRuns(l);
    let j = i + 1;
    while (j < ls.length) {
      const n = ls[j];
      if (n.mono || Math.abs(n.size - l.size) >= 0.6) break;
      if (this.listStart(n) !== null) break;
      if (this.isTabular(n) && this.tableProbe(j) !== null) break;
      const prev = ls[j - 1];
      if (prev.page !== n.page) {
        const first = runeAt(lineText(n), 0);
        const last = Array.from(lineText(prev)).pop() || '';
        if (!/^\p{Ll}$/u.test(first) || '.!?:;'.includes(last) || n.size / this.body >= 1.1) break;
      } else if (!this.gapOK(prev, n, 1.55)) {
        break;
      }
      runs = addRun(runs, ' ', false, false, false);
      runs.push(...segRuns(n));
      j++;
    }
    runs = trimInlines(runs);
    if (!blank(runs)) this.out.push({ kind: 'paragraph', inlines: runs });
    return j;
  }

  list(i) {
    const ls = this.lines;
    const items = [];
    let xs = [];
    let j = i;
    while (j < ls.length) {
      const l = ls[j];
      const ls0 = this.listStart(l);
      if (ls0 === null) {
        if (items.length === 0 || l.mono || !this.gapOK(ls[j - 1], l, 1.6) || (l.x0 < items[items.length - 1].x - 3 && l.x0 < xs[xs.length - 1])) break;
        if (this.isTabular(l)) break;
        const it = items[items.length - 1];
        it.inline = addRun(it.inline, ' ', false, false, false);
        it.inline.push(...segRuns(l));
        j++;
        continue;
      }
      if (j > i && ls[j - 1].page === l.page && l.y - ls[j - 1].y > 0) break;
      if (j > i && ls[j - 1].page === l.page && !this.gapOK(ls[j - 1], l, 3.2)) break;
      const x = l.x0;
      while (xs.length > 1 && x < xs[xs.length - 1] - 3) xs = xs.slice(0, -1);
      if (xs.length === 0) xs.push(x);
      else if (x > xs[xs.length - 1] + 6) xs.push(x);
      items.push({ level: xs.length - 1, kind: ls0.kind, start: ls0.number, inline: ls0.runs, x: ls0.textX });
      j++;
    }
    const pos = { i: 0 };
    while (pos.i < items.length) this.out.push(nestFlat(items, pos, items[pos.i].level));
    return j;
  }

  tableProbe(i) {
    const n = this.out.length;
    const next = this.table(i);
    this.out.length = n;
    return next;
  }

  // table returns the line after the table that starts at line i, or null.
  table(i) {
    const ls = this.lines;
    const first = ls[i];
    const cols = first.segs.map((sg) => sg.x0);
    const colOf = (x) => cols.findIndex((c) => Math.abs(x - c) <= 3);
    const newRow = (l) => {
      const r = { cells: cols.map(() => []), bold: true };
      for (const sg of l.segs) {
        const k = colOf(sg.x0);
        r.cells[k].push(...sg.runs.map((x) => ({ ...x })));
        for (const run of sg.runs) if (!run.bold) r.bold = false;
      }
      return r;
    };
    const rows = [newRow(first)];
    let j = i + 1;
    while (j < ls.length) {
      const l = ls[j];
      if (l.mono || !this.gapOK(ls[j - 1], l, 3.2)) break;
      if (!l.segs.every((sg) => colOf(sg.x0) >= 0)) break;
      const continuation = this.gapOK(ls[j - 1], l, 1.6) && l.segs.length < cols.length;
      if (l.segs.length === 1 && !continuation) break;
      if (!continuation) {
        rows.push(newRow(l));
      } else {
        const last = rows[rows.length - 1];
        for (const sg of l.segs) {
          const k = colOf(sg.x0);
          last.cells[k] = addRun(last.cells[k], ' ', false, false, false);
          last.cells[k].push(...sg.runs.map((x) => ({ ...x })));
        }
      }
      j++;
    }
    if (rows.length < 2) return null;
    const t = { kind: 'table', header: rows[0].bold, rows: [] };
    for (const r of rows) {
      const cells = r.cells.map((c) => trimInlines(c));
      if (t.header && r.bold && t.rows.length === 0) for (let k = 0; k < cells.length; k++) cells[k] = unbold(cells[k]);
      t.rows.push(cells);
    }
    this.out.push(t);
    return j;
  }
}

function nestFlat(items, pos, level) {
  const first = items[pos.i];
  const b = { kind: first.kind, items: [], start: 0 };
  if (first.kind === 'numbered' && first.start > 1) b.start = first.start;
  while (pos.i < items.length && items[pos.i].level >= level) {
    const it = items[pos.i];
    if (it.level > level) {
      const child = nestFlat(items, pos, it.level);
      if (b.items.length === 0) b.items.push([]);
      b.items[b.items.length - 1].push(child);
      continue;
    }
    if (it.kind !== b.kind) break;
    b.items.push([{ kind: 'paragraph', inlines: trimInlines(it.inline) }]);
    pos.i++;
  }
  return b;
}

const plural = (n) => (n === 1 ? '' : 's');

function pdfTextString(pd, d, key) {
  const v = dictVal(pd, d, key);
  if (v.kind !== 'string') return '';
  const b = v.bytes;
  if (b.length >= 2 && b[0] === 0xfe && b[1] === 0xff) {
    const u = [];
    for (let i = 2; i + 1 < b.length; i += 2) u.push((b[i] << 8) | b[i + 1]);
    return goTrim(decodeUTF16(u));
  }
  let s = '';
  for (const c of b) if (c >= 0x20) s += String.fromCodePoint(winAnsiRune(c));
  return goTrim(s);
}

export function readPDF(data) {
  if (data.length > MAX_INPUT) throw new Error(`the PDF is ${mibOf(data.length)}; the limit is ${mibOf(MAX_INPUT)}`);
  let pd;
  try {
    pd = parsePDF(data);
  } catch (err) {
    const msg = String(err.message || err);
    if (/encrypted|password-protected/i.test(msg)) throw new Error(ERR_ENCRYPT);
    if (/^Not a PDF file/i.test(msg)) throw new Error(ERR_NOT_PDF);
    throw new Error(ERR_CORRUPT);
  }
  if (pd.pages.length > MAX_PDF_PAGES) throw new Error(`the PDF has ${pd.pages.length} pages; the limit is ${MAX_PDF_PAGES}`);
  const doc = newDoc();
  try {
    if (pd.trailer && pd.trailer.kind === 'dict') {
      const iv = dictVal(pd, pd.trailer, 'Info');
      if (iv.kind === 'dict') {
        doc.title = pdfTextString(pd, iv, 'Title');
        doc.author = pdfTextString(pd, iv, 'Author');
      }
    }
  } catch (err) {
    throw pdfFailure(err);
  }
  const it = new Interp(pd);
  const pages = [];
  for (let p = 1; p <= pd.pages.length; p++) {
    let content;
    try {
      content = pageContents(pd, p);
    } catch (err) {
      if (String(err.message).startsWith(CORRUPT_PREFIX)) throw new Error(ERR_CORRUPT);
      it.broken = true;
      pages.push([]);
      continue;
    }
    let res;
    try {
      res = pageResources(pd, p);
    } catch {
      throw new Error(ERR_CORRUPT);
    }
    const before = it.items.length;
    try {
      it.run(content || new Uint8Array(0), res, [1, 0, 0, 1, 0, 0], 0, new Set());
    } catch (err) {
      throw pdfFailure(err);
    }
    pages.push(it.items.slice(before));
  }
  const any = it.items.some((x) => goTrim(x.text) !== '');
  note(doc, "A PDF keeps no structure: headings, lists and tables were inferred from font sizes and positions, and links, colours, page layout and pictures are not carried over.");
  if (!any) {
    doc.noText = true;
    note(doc, 'This PDF has no text that can be extracted: it looks like a scan or a set of pictures. Converting it would need text recognition (OCR), which the converter does not do.');
    return doc;
  }
  if (it.images > 0) note(doc, `${it.images} picture${plural(it.images)} in the PDF were left out.`);
  if ([...it.fonts.values()].some((f) => f.unknown)) note(doc, "Some characters have no text in the PDF's fonts and show as \uFFFD.");
  if (it.broken) note(doc, 'Some content of the PDF could not be read and was left out.');
  doc.blocks = structurePDF(pages, pd.pages.map((pg) => pg.height));
  if (doc.blocks.length === 0) doc.noText = true;
  return doc;
}

// pdfFailure maps what went wrong inside a PDF to the error of the reader.
function pdfFailure(err) {
  const msg = String((err && err.message) || err);
  if (msg.startsWith('the PDF has more text')) return err;
  return new Error(ERR_CORRUPT);
}


// --- Reading and converting by content (the twin of docconv.go) -------------------------------

const RE_HTML_START = /^<(h[1-6]|p|div|ul|ol|table|section|article|body|head|pre|blockquote|span|a|b|i|em|strong)[ \t\n>/]/i;

export function parsePlain(text) {
  const doc = newDoc();
  text = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  let lines = [];
  const flush = () => {
    if (lines.length > 0) {
      doc.blocks.push({ kind: 'paragraph', inlines: [newInline(lines.join('\n'))] });
      lines = [];
    }
  };
  for (const line of text.split('\n')) {
    if (goTrim(line) === '') {
      flush();
      continue;
    }
    lines.push(trimRightChars(line, ' \t'));
    if (doc.blocks.length + 1 > MAX_BLOCKS) throw tooLarge('blocks', MAX_BLOCKS);
  }
  flush();
  if (doc.blocks.length === 0) throw new Error(ERR_EMPTY);
  return doc;
}

export function readText(text, lowerName = '') {
  if (text.startsWith('\ufeff')) text = text.slice(1);
  if (goTrim(text) === '') throw new Error(ERR_EMPTY);
  if (lowerName.endsWith('.html') || lowerName.endsWith('.htm') || lowerName.endsWith('.xhtml')) return parseHTML(text);
  if (lowerName.endsWith('.txt')) return parsePlain(text);
  if (lowerName.endsWith('.md') || lowerName.endsWith('.markdown')) return parseMarkdown(text);
  const trimmed = goTrim(text).toLowerCase();
  if (trimmed.startsWith('<!doctype html') || trimmed.startsWith('<html') || (trimmed.startsWith('<') && RE_HTML_START.test(trimmed) && trimmed.includes('</'))) return parseHTML(text);
  return parseMarkdown(text);
}

export function readDocument(data, name = '') {
  if (data.length === 0) throw new Error(ERR_EMPTY);
  const lower = name.toLowerCase();
  const head = data.subarray(0, Math.min(data.length, 1024));
  if (indexOfBytes(head, PDF_HDR_BYTES, 0) >= 0) return readPDF(data);
  if (data.length >= 2 && data[0] === 0x50 && data[1] === 0x4b) return readDOCX(data);
  if (data.length >= 4 && data[0] === 0xd0 && data[1] === 0xcf && data[2] === 0x11 && data[3] === 0xe0) throw new Error(ERR_DOC_LEGACY);
  if (lower.endsWith('.docx')) throw new Error(ERR_NOT_ZIP);
  if (lower.endsWith('.pdf')) throw new Error(ERR_NOT_PDF);
  if (data.length > MAX_TEXT) throw new Error(`the file is ${mib(data.length)}; the limit for text is ${mib(MAX_TEXT)}`);
  let text;
  try {
    text = new TextDecoder('utf-8', { fatal: true }).decode(data);
  } catch {
    throw new Error(ERR_NO_TEXT);
  }
  return readText(text, lower);
}

// convertDocument writes a document in one of the output formats. It returns
// the bytes, and what the conversion could not carry over.
export async function convertDocument(doc, format, opt = {}) {
  if (doc.noText) throw new Error(ERR_SCANNED);
  if (doc.blocks.length === 0) throw new Error(ERR_EMPTY);
  opt = { pageSize: opt.pageSize === 'letter' ? 'letter' : 'a4', store: !!opt.store };
  switch (format) {
    case FORMAT_PDF:
      return writePDF(doc, opt);
    case FORMAT_DOCX:
      return writeDOCX(doc, opt);
    case FORMAT_MD:
      return { data: utf8Encoder.encode(writeMarkdown(doc)), notes: [] };
    case FORMAT_HTML:
      return { data: utf8Encoder.encode(writeHTML(doc)), notes: [] };
    case FORMAT_TXT:
      return { data: utf8Encoder.encode(writeText(doc)), notes: [] };
  }
  throw new Error(`unknown format "${format}"`);
}


// --- The page ---------------------------------------------------------------------------------------

export const SAMPLES = {
  markdown: `# Quarterly report

This report covers the **third quarter**. Figures come from the *finance team* and are rounded; questions go to the [finance team](mailto:finance@example.com).

## Highlights

- Revenue grew by 12% compared with the last quarter
- Support tickets fell, and the average reply time is now under two hours
  - Chat replies take 4 minutes on average
  - Email replies take 90 minutes on average
- Two new offices opened

## Results by region

| Region | Revenue | Growth |
| --- | --- | --- |
| North | 1.20M | 14% |
| South | 0.85M | 9% |
| East | 1.05M | 12% |

## Next steps

1. Hire three engineers
2. Launch the mobile app
3. Review the pricing

> Quality is not an act, it is a habit.

\`\`\`js
const growth = (now, before) => (now - before) / before;
console.log(growth(112, 100));
\`\`\`

---

Thank you for reading.
`,
  html: `<!DOCTYPE html>
<html>
<head><title>Meeting notes</title></head>
<body>
<h1>Meeting notes</h1>
<p>Notes from the <em>planning meeting</em>. Action items are in <strong>bold</strong>.</p>
<ul><li>Agree the schedule</li><li>Assign owners</li></ul>
<table><thead><tr><th>Owner</th><th>Task</th></tr></thead><tbody><tr><td>Ann</td><td>Draft the plan</td></tr><tr><td>Bo</td><td>Book the room</td></tr></tbody></table>
</body>
</html>
`,
};

const PREVIEW_BLOCKS = 400;
const SHOW_CHARS = 200_000;

const FORMATS = {
  pdf: { ext: 'pdf', type: 'application/pdf' },
  docx: { ext: 'docx', type: 'application/vnd.openxmlformats-officedocument.wordprocessingml.document' },
  md: { ext: 'md', type: 'text/markdown' },
  html: { ext: 'html', type: 'text/html' },
  txt: { ext: 'txt', type: 'text/plain' },
};

const count = (n, one, many) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;

export function init(lu) {
  const { $, el } = lu;
  const input = $('#dc-input');
  const status = $('#dc-status');
  const banner = $('#dc-banner');
  const summary = $('#dc-summary');
  const preview = $('#dc-preview');
  const previewEmpty = $('#dc-preview-empty');
  const previewNote = $('#dc-preview-note');
  const notesBox = $('#dc-notes');
  const notesList = $('#dc-notes-list');
  const format = $('#dc-format');
  const pageSize = $('#dc-page-size');
  const output = $('#dc-output');
  const outputSize = $('#dc-output-size');
  const outputNote = $('#dc-output-note');
  const copy = $('#dc-copy');
  const download = $('#dc-download');

  const state = { doc: null, source: null, base: 'document', result: null, text: null, run: 0 };

  const syncControls = () => {
    $('#dc-page-field').hidden = format.value !== 'pdf' && format.value !== 'docx';
  };

  const showNotes = (notes) => {
    notesList.replaceChildren(...notes.map((n) => el('li', { text: n })));
    notesBox.hidden = notes.length === 0;
  };

  const reset = () => {
    state.doc = null;
    state.result = null;
    state.run++;
    banner.hidden = true;
    summary.hidden = true;
    preview.hidden = true;
    preview.replaceChildren();
    previewEmpty.hidden = false;
    previewNote.hidden = true;
    showNotes([]);
    output.value = '';
    outputSize.textContent = '';
    outputNote.hidden = true;
    copy.disabled = true;
    download.disabled = true;
    syncControls();
  };

  // runs shows the text of a paragraph with its look. Nothing in it is markup:
  // every piece is a text node.
  const runs = (inlines) =>
    inlines.map((in_) => {
      const node = el('span', { text: in_.text });
      let out = node;
      if (in_.code) out = el('code', {}, out);
      if (in_.bold) out = el('strong', {}, out);
      if (in_.italic) out = el('em', {}, out);
      if (in_.underline) out = el('u', {}, out);
      if (in_.link) {
        out = el('span', { class: 'dc-link', title: in_.link }, out);
      }
      return out;
    });

  const renderBlock = (b) => {
    switch (b.kind) {
      case 'heading':
        return el(`h${Math.min(Math.max(b.level, 1), 6)}`, {}, ...runs(b.inlines));
      case 'paragraph':
        return el('p', {}, ...runs(b.inlines));
      case 'code':
        return el('pre', { class: 'dc-code mono' }, el('code', { text: b.text }));
      case 'quote':
        return el('blockquote', { class: 'dc-quote' }, ...b.blocks.map(renderBlock));
      case 'bullets':
      case 'numbered': {
        const list = el(b.kind === 'bullets' ? 'ul' : 'ol', {}, ...b.items.map((item) => el('li', {}, ...item.map(renderBlock))));
        if (b.kind === 'numbered' && b.start > 1) list.start = b.start;
        return list;
      }
      case 'table':
        return el('div', { class: 'table-wrap' }, el('table', { class: 'data-table dc-table' },
          ...b.rows.map((row, i) => el('tr', {}, ...row.map((cell) => el(b.header && i === 0 ? 'th' : 'td', { scope: b.header && i === 0 ? 'col' : false }, ...runs(cell)))))));
      case 'rule':
        return el('hr', {});
      case 'image':
        return el('p', { class: 'dc-picture' }, `Picture, ${b.image.width} × ${b.image.height} pixels${b.image.alt ? `: ${b.image.alt}` : ''}`);
    }
    return el('span', {});
  };

  const renderPreview = () => {
    const doc = state.doc;
    const shown = doc.blocks.slice(0, PREVIEW_BLOCKS);
    preview.replaceChildren(...shown.map(renderBlock));
    preview.hidden = shown.length === 0;
    previewEmpty.hidden = shown.length > 0;
    previewNote.textContent = `The preview shows the first ${PREVIEW_BLOCKS} of ${doc.blocks.length.toLocaleString('en-US')} blocks; the conversion covers all of them.`;
    previewNote.hidden = doc.blocks.length <= PREVIEW_BLOCKS;
  };

  const describe = (doc) => {
    const s = docStats(doc);
    const parts = [count(s.words, 'word', 'words'), count(s.headings, 'heading', 'headings'), count(s.paragraphs, 'paragraph', 'paragraphs'), count(s.lists, 'list', 'lists'), count(s.tables, 'table', 'tables'), count(s.images, 'image', 'images')];
    if (s.codeBlocks > 0) parts.push(count(s.codeBlocks, 'code block', 'code blocks'));
    return parts.join(' · ');
  };

  const fileName = () => `${state.base}.${FORMATS[format.value].ext}`;

  const convertNow = async () => {
    if (!state.doc || state.doc.noText) return;
    const run = ++state.run;
    // Until the new file is ready there is nothing to save, so a click on
    // Download cannot hand over the file of the format that was chosen before.
    state.result = null;
    state.text = null;
    output.value = '';
    outputSize.textContent = '';
    outputNote.textContent = '';
    outputNote.hidden = true;
    copy.disabled = true;
    download.disabled = true;
    try {
      const result = await convertDocument(state.doc, format.value, { pageSize: pageSize.value });
      if (run !== state.run) return;
      state.result = result;
      showNotes(state.doc.notes.concat(result.notes));
      if (['md', 'html', 'txt'].includes(format.value)) {
        const text = new TextDecoder().decode(result.data);
        state.text = text;
        output.value = text.length > SHOW_CHARS ? text.slice(0, SHOW_CHARS) : text;
        outputNote.textContent = `Showing the first ${SHOW_CHARS.toLocaleString('en-US')} characters of ${text.length.toLocaleString('en-US')}; Copy and Download give all of it.`;
        outputNote.hidden = text.length <= SHOW_CHARS;
        copy.disabled = false;
      } else {
        state.text = null;
        output.value = '';
        outputNote.textContent = `${fileName()} is ready: ${lu.formatBytes(result.data.length)}. Choose Download to save it.`;
        outputNote.hidden = false;
        copy.disabled = true;
      }
      outputSize.textContent = lu.formatBytes(result.data.length);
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

  const show = (doc, label) => {
    state.doc = doc;
    state.result = null;
    banner.hidden = !doc.noText;
    summary.textContent = describe(doc);
    summary.hidden = doc.noText;
    if (doc.noText) {
      preview.hidden = true;
      preview.replaceChildren();
      previewEmpty.hidden = false;
      showNotes(doc.notes);
      output.value = '';
      outputSize.textContent = '';
      outputNote.hidden = true;
      copy.disabled = true;
      download.disabled = true;
      lu.setStatus(status, `Read ${label}, but it has no text to convert.`, 'error');
      return undefined;
    }
    renderPreview();
    syncControls();
    lu.setStatus(status, `Read ${label}.`, 'ok');
    return convertNow();
  };

  const fail = (err) => {
    reset();
    lu.setStatus(status, lu.errorText(err), 'error');
  };

  const load = (source) => {
    state.source = source;
    try {
      const doc = source.text !== undefined ? readText(source.text, source.name.toLowerCase()) : readDocument(source.bytes, source.name);
      const s = docStats(doc);
      return show(doc, `${source.name || 'pasted text'}: ${count(s.words, 'word', 'words')}`);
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
    state.base = 'document';
    load({ text: input.value, name: '' });
  };

  lu.bindDropzone($('#dc-drop'), $('#dc-file'), async ([file]) => {
    try {
      const bytes = await lu.readFile(file, MAX_INPUT);
      state.base = file.name.replace(/\.[^.]*$/, '').replace(/[^A-Za-z0-9._-]+/g, '_') || 'document';
      input.value = '';
      await load({ bytes, name: file.name });
    } catch (err) {
      fail(err);
    }
  });

  input.addEventListener('input', fromInput);
  $('#dc-sample-md').addEventListener('click', () => {
    input.value = SAMPLES.markdown;
    fromInput();
  });
  $('#dc-sample-html').addEventListener('click', () => {
    input.value = SAMPLES.html;
    fromInput();
  });
  $('#dc-clear').addEventListener('click', () => {
    input.value = '';
    state.source = null;
    lu.setStatus(status);
    reset();
    input.focus();
  });
  for (const control of [format, pageSize]) {
    control.addEventListener('change', () => {
      syncControls();
      convertNow();
    });
  }
  copy.addEventListener('click', () => {
    if (typeof state.text === 'string') lu.copyText(state.text, copy);
  });
  download.addEventListener('click', () => {
    if (!state.result) return;
    lu.triggerDownload(fileName(), new Blob([state.result.data], { type: FORMATS[format.value].type }));
  });

  syncControls();
}
