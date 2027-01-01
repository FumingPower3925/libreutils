// PDF Merge, Split & Rotate: zero-dependency pure-JS twin of pkg/tools/pdftool.
// Supports classic xref tables, incremental updates, PDF 1.5+ xref streams and
// object streams (/ObjStm) via built-in RFC 1950/1951 inflate + PNG predictors.

const MAX_PDF_BYTES = 100 * 1024 * 1024;
const MAX_OBJECTS = 200_000;
const MAX_PAGES = 5000;
const MAX_INFLATE_BYTES = 32 * 1024 * 1024;
const MAX_NEST_DEPTH = 64;
const MAX_PREV_CHAIN = 64;

const asciiDecoder = new TextDecoder('latin1');
const asciiEncoder = new TextEncoder();

// --- Pure-JS synchronous RFC 1950/1951 Inflate (zlib) ------------------------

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

function inflateRaw(src, startOffset) {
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
    if (outLen + extra > MAX_INFLATE_BYTES) throw new Error('Decompressed stream exceeds size limit.');
    if (outLen + extra <= out.length) return;
    let cap = out.length;
    while (cap < outLen + extra) cap = Math.min(MAX_INFLATE_BYTES, cap * 2);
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
  const offset = (flg & 0x20) ? 6 : 2;
  return inflateRaw(src, offset);
}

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

export class PDFDocument {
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

export function parsePDF(rawBytes) {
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

export function parsePageRanges(spec, totalPages) {
  if (!totalPages || totalPages <= 0) throw new Error('Document has no pages.');
  const trimmed = String(spec ?? '').trim();
  const pageWord = totalPages === 1 ? 'page' : 'pages';
  if (trimmed === '' || trimmed.toLowerCase() === 'all') {
    const all = Array.from({ length: totalPages }, (_, i) => i + 1);
    return { pages: all, segments: [all] };
  }

  const pages = [];
  const segments = [];
  for (const rawPart of trimmed.split(',')) {
    const part = rawPart.trim();
    if (!part) throw new Error(`Empty page range item in "${spec}".`);
    const dash = part.indexOf('-');
    if (dash >= 0) {
      const leftStr = part.slice(0, dash).trim();
      const rightStr = part.slice(dash + 1).trim();
      if (!/^\d+$/.test(leftStr) || !/^\d+$/.test(rightStr)) {
        throw new Error(`Invalid page range "${part}".`);
      }
      const a = Number.parseInt(leftStr, 10);
      const b = Number.parseInt(rightStr, 10);
      if (a < 1 || a > totalPages) throw new Error(`Page ${a} is out of range (document has ${totalPages} ${pageWord}).`);
      if (b < 1 || b > totalPages) throw new Error(`Page ${b} is out of range (document has ${totalPages} ${pageWord}).`);
      const seg = [];
      if (a <= b) { for (let p = a; p <= b; p++) seg.push(p); }
      else { for (let p = a; p >= b; p--) seg.push(p); }
      pages.push(...seg);
      segments.push(seg);
    } else {
      if (!/^\d+$/.test(part)) throw new Error(`Invalid page number "${part}".`);
      const p = Number.parseInt(part, 10);
      if (p < 1 || p > totalPages) throw new Error(`Page ${p} is out of range (document has ${totalPages} ${pageWord}).`);
      pages.push(p);
      segments.push([p]);
    }
  }
  if (pages.length > MAX_PAGES) throw new Error(`Selection exceeds ${MAX_PAGES}-page limit.`);
  return { pages, segments };
}

class ByteBuilder {
  constructor() {
    this.chunks = [];
    this.length = 0;
  }

  writeStr(s) {
    const b = asciiEncoder.encode(s);
    this.chunks.push(b);
    this.length += b.length;
  }

  writeBytes(b) {
    this.chunks.push(b);
    this.length += b.length;
  }

  toUint8Array() {
    const out = new Uint8Array(this.length);
    let off = 0;
    for (const c of this.chunks) {
      out.set(c, off);
      off += c.length;
    }
    return out;
  }
}

const HEX_CHARS = '0123456789ABCDEF';

function encodePDFName(name) {
  let out = '';
  for (let i = 0; i < name.length; i++) {
    const c = name.charCodeAt(i);
    if (c < 0x21 || c > 0x7E || c === 0x23 || isPDFDelim(c)) {
      out += '#' + HEX_CHARS[c >> 4] + HEX_CHARS[c & 0x0F];
    } else {
      out += name[i];
    }
  }
  return out;
}

function writeValue(buf, v) {
  switch (v.kind) {
    case 'null': buf.writeStr('null'); break;
    case 'bool': buf.writeStr(v.bool ? 'true' : 'false'); break;
    case 'int': buf.writeStr(String(v.int)); break;
    case 'real': buf.writeStr(v.real); break;
    case 'name': buf.writeStr('/' + encodePDFName(v.name)); break;
    case 'string':
      if (v.isHex) {
        let s = '<';
        for (let i = 0; i < v.bytes.length; i++) {
          const b = v.bytes[i];
          s += HEX_CHARS[b >> 4] + HEX_CHARS[b & 0x0F];
        }
        buf.writeStr(s + '>');
      } else {
        const out = [40];
        for (let i = 0; i < v.bytes.length; i++) {
          const b = v.bytes[i];
          if (b === 92 || b === 40 || b === 41) { out.push(92, b); }
          else if (b === 13) { out.push(92, 114); }
          else if (b === 10) { out.push(92, 110); }
          else out.push(b);
        }
        out.push(41);
        buf.writeBytes(new Uint8Array(out));
      }
      break;
    case 'array':
      buf.writeStr('[');
      for (let i = 0; i < v.array.length; i++) {
        if (i > 0) buf.writeStr(' ');
        writeValue(buf, v.array[i]);
      }
      buf.writeStr(']');
      break;
    case 'dict':
      buf.writeStr('<<');
      for (const e of v.dict) {
        buf.writeStr(' /' + encodePDFName(e.key) + ' ');
        writeValue(buf, e.val);
      }
      buf.writeStr(' >>');
      break;
    case 'ref':
      buf.writeStr(`${v.objNum} ${v.gen} R`);
      break;
    case 'stream':
      writeValue(buf, { kind: 'dict', dict: v.dict });
      buf.writeStr('\nstream\n');
      buf.writeBytes(v.bytes);
      buf.writeStr('\nendstream');
      break;
    default:
      buf.writeStr('null');
  }
}

export function assemblePDF(docs, selections) {
  if (!selections || selections.length === 0) throw new Error('No pages selected.');

  let nextNum = 3;
  const objects = [{ num: 1, val: null }, { num: 2, val: null }];
  const refMap = new Map();
  const pageRefs = [];

  const copyObject = (docIdx, oldNum, depth) => {
    const key = `${docIdx}:${oldNum}`;
    if (refMap.has(key)) return refMap.get(key);
    const raw = docs[docIdx].getObject(oldNum);
    if (raw.kind === 'dict') {
      const t = dictGet(raw, 'Type');
      if (t && t.kind === 'name' && (t.name === 'Catalog' || t.name === 'Pages')) return 0;
    }
    const newNum = nextNum++;
    refMap.set(key, newNum);
    const slot = objects.length;
    objects.push({ num: newNum, val: null });
    objects[slot].val = copyValue(docIdx, raw, depth + 1);
    return newNum;
  };

  const copyValue = (docIdx, v, depth) => {
    if (depth > MAX_NEST_DEPTH) return { kind: 'null' };
    switch (v.kind) {
      case 'ref': {
        const mapped = copyObject(docIdx, v.objNum, depth);
        return mapped === 0 ? { kind: 'null' } : { kind: 'ref', objNum: mapped, gen: 0 };
      }
      case 'array':
        return { kind: 'array', array: v.array.map((el) => copyValue(docIdx, el, depth + 1)) };
      case 'dict':
        return { kind: 'dict', dict: v.dict.map((e) => ({ key: e.key, val: copyValue(docIdx, e.val, depth + 1) })) };
      case 'stream': {
        const entries = [];
        let hasLen = false;
        for (const e of v.dict) {
          if (e.key === 'Length') {
            entries.push({ key: 'Length', val: { kind: 'int', int: v.bytes.length } });
            hasLen = true;
          } else {
            entries.push({ key: e.key, val: copyValue(docIdx, e.val, depth + 1) });
          }
        }
        if (!hasLen) entries.push({ key: 'Length', val: { kind: 'int', int: v.bytes.length } });
        return { kind: 'stream', dict: entries, bytes: v.bytes };
      }
      default:
        return v;
    }
  };

  for (const sel of selections) {
    const doc = docs[sel.docIndex];
    if (!doc) throw new Error(`Invalid document index ${sel.docIndex}.`);
    const pInfo = doc.pages[sel.pageIndex];
    if (!pInfo) throw new Error(`Invalid page index ${sel.pageIndex}.`);
    const origPage = doc.getObject(pInfo.objNum);
    if (!origPage || origPage.kind !== 'dict') throw new Error(`Could not load page ${pInfo.number}.`);

    const pageObjNum = nextNum++;
    const slot = objects.length;
    objects.push({ num: pageObjNum, val: null });

    const seenKeys = new Set();
    const newDict = [];
    for (const e of origPage.dict) {
      if (e.key === 'Parent') {
        newDict.push({ key: 'Parent', val: { kind: 'ref', objNum: 2, gen: 0 } });
        seenKeys.add('Parent');
      } else if (e.key === 'Rotate' || e.key === 'StructParents' || e.key === 'B') {
        continue;
      } else {
        newDict.push({ key: e.key, val: copyValue(sel.docIndex, e.val, 1) });
        seenKeys.add(e.key);
      }
    }
    if (!seenKeys.has('Parent')) newDict.push({ key: 'Parent', val: { kind: 'ref', objNum: 2, gen: 0 } });
    for (const inhKey of ['MediaBox', 'CropBox', 'Resources']) {
      if (!seenKeys.has(inhKey) && pInfo.inherited[inhKey]) {
        newDict.push({ key: inhKey, val: copyValue(sel.docIndex, pInfo.inherited[inhKey], 1) });
      }
    }
    const extraRot = sel.extraRotate || 0;
    const finalRot = normalizeRotation(pInfo.rotation + extraRot);
    if (finalRot !== 0 || extraRot !== 0) {
      newDict.push({ key: 'Rotate', val: { kind: 'int', int: finalRot } });
    }
    objects[slot].val = { kind: 'dict', dict: newDict };
    pageRefs.push({ kind: 'ref', objNum: pageObjNum, gen: 0 });
  }

  objects[0].val = {
    kind: 'dict',
    dict: [
      { key: 'Type', val: { kind: 'name', name: 'Catalog' } },
      { key: 'Pages', val: { kind: 'ref', objNum: 2, gen: 0 } },
    ],
  };
  objects[1].val = {
    kind: 'dict',
    dict: [
      { key: 'Type', val: { kind: 'name', name: 'Pages' } },
      { key: 'Kids', val: { kind: 'array', array: pageRefs } },
      { key: 'Count', val: { kind: 'int', int: pageRefs.length } },
    ],
  };

  const buf = new ByteBuilder();
  buf.writeBytes(new Uint8Array([0x25, 0x50, 0x44, 0x46, 0x2D, 0x31, 0x2E, 0x37, 0x0A, 0x25, 0xE2, 0xE3, 0xCF, 0xD3, 0x0A]));

  const offsets = new Array(objects.length + 1).fill(0);
  for (const obj of objects) {
    offsets[obj.num] = buf.length;
    buf.writeStr(`${obj.num} 0 obj\n`);
    writeValue(buf, obj.val);
    buf.writeStr('\nendobj\n');
  }

  const xrefOff = buf.length;
  buf.writeStr(`xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`);
  for (let num = 1; num <= objects.length; num++) {
    buf.writeStr(`${String(offsets[num]).padStart(10, '0')} 00000 n \n`);
  }
  buf.writeStr(`trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${xrefOff}\n%%EOF\n`);
  return buf.toUint8Array();
}

export function mergePDFs(inputs) {
  if (!inputs || inputs.length < 2) throw new Error('Select at least two PDF files to merge.');
  const docs = [];
  const sels = [];
  for (let i = 0; i < inputs.length; i++) {
    const doc = parsePDF(inputs[i]);
    docs.push(doc);
    for (let p = 0; p < doc.pages.length; p++) {
      sels.push({ docIndex: i, pageIndex: p, extraRotate: 0 });
    }
  }
  return assemblePDF(docs, sels);
}

export function extractAndRotatePDF(input, rangeSpec, rotations = {}) {
  const doc = parsePDF(input);
  const { pages } = parsePageRanges(rangeSpec, doc.pages.length);
  const sels = pages.map((pn) => ({
    docIndex: 0,
    pageIndex: pn - 1,
    extraRotate: rotations[pn] || 0,
  }));
  return assemblePDF([doc], sels);
}

export function splitPDFParts(input, rangeSpec, rotations = {}, splitEachPage = true) {
  const doc = parsePDF(input);
  const { pages, segments } = parsePageRanges(rangeSpec, doc.pages.length);
  const groups = splitEachPage ? pages.map((pn) => [pn]) : segments;
  return groups.map((grp) => {
    const sels = grp.map((pn) => ({
      docIndex: 0,
      pageIndex: pn - 1,
      extraRotate: rotations[pn] || 0,
    }));
    const label = grp.length === 1 ? `page-${grp[0]}` : `pages-${grp[0]}-${grp[grp.length - 1]}`;
    return { label, pages: grp, bytes: assemblePDF([doc], sels) };
  });
}

// --- UI wiring ---------------------------------------------------------------

export function init(lu) {
  const { $, el, bindTabs, bindDropzone, readFile, formatBytes, triggerDownload, setStatus, errorText } = lu;

  bindTabs($('.tab-group'));

  // --- Merge tab ---
  const mergeSection = $('#pdf-merge-section');
  const mergeList = $('#pdf-merge-list');
  const mergeSummary = $('#pdf-merge-summary');
  const mergeRunBtn = $('#pdf-merge-run');
  const mergeClearBtn = $('#pdf-merge-clear');
  const mergeStatus = $('#pdf-merge-status');

  const mergeItems = []; // { name, size, bytes, doc }

  function renderMergeList() {
    if (mergeItems.length === 0) {
      mergeSection.hidden = true;
      mergeList.replaceChildren();
      mergeRunBtn.disabled = true;
      mergeSummary.textContent = '';
      return;
    }
    mergeSection.hidden = false;
    const totalPages = mergeItems.reduce((sum, item) => sum + item.doc.pages.length, 0);
    const totalBytes = mergeItems.reduce((sum, item) => sum + item.size, 0);
    mergeSummary.textContent = `${mergeItems.length} ${mergeItems.length === 1 ? 'file' : 'files'} · ${totalPages} ${totalPages === 1 ? 'page' : 'pages'} · ${formatBytes(totalBytes)}`;
    mergeRunBtn.disabled = mergeItems.length < 2;

    mergeList.replaceChildren(
      ...mergeItems.map((item, idx) => el('li', { class: 'pdf-file-row' },
        el('div', { class: 'pdf-file-info' },
          el('span', { class: 'pdf-file-order', text: `${idx + 1}.` }),
          el('span', { class: 'pdf-file-name', text: item.name }),
          el('span', { class: 'pdf-file-meta', text: `${item.doc.pages.length} ${item.doc.pages.length === 1 ? 'page' : 'pages'} · ${formatBytes(item.size)}` }),
        ),
        el('div', { class: 'pdf-file-actions' },
          el('button', {
            type: 'button',
            class: 'btn btn-secondary pdf-mini-btn',
            disabled: idx === 0,
            'aria-label': `Move ${item.name} up`,
            text: 'Up',
            on: {
              click: () => {
                [mergeItems[idx - 1], mergeItems[idx]] = [mergeItems[idx], mergeItems[idx - 1]];
                renderMergeList();
              },
            },
          }),
          el('button', {
            type: 'button',
            class: 'btn btn-secondary pdf-mini-btn',
            disabled: idx === mergeItems.length - 1,
            'aria-label': `Move ${item.name} down`,
            text: 'Down',
            on: {
              click: () => {
                [mergeItems[idx + 1], mergeItems[idx]] = [mergeItems[idx], mergeItems[idx + 1]];
                renderMergeList();
              },
            },
          }),
          el('button', {
            type: 'button',
            class: 'btn btn-secondary pdf-mini-btn',
            'aria-label': `Remove ${item.name}`,
            text: 'Remove',
            on: {
              click: () => {
                mergeItems.splice(idx, 1);
                renderMergeList();
                setStatus(mergeStatus, mergeItems.length ? `Removed ${item.name}.` : '');
              },
            },
          }),
        ),
      )),
    );
  }

  bindDropzone($('#pdf-merge-drop'), $('#pdf-merge-files'), async (files) => {
    setStatus(mergeStatus, 'Reading PDF files…', 'info');
    const errors = [];
    let added = 0;
    for (const file of files) {
      try {
        const bytes = await readFile(file, MAX_PDF_BYTES);
        const doc = parsePDF(bytes);
        mergeItems.push({ name: file.name, size: file.size, bytes, doc });
        added++;
      } catch (err) {
        errors.push(`${file.name}: ${errorText(err)}`);
      }
    }
    renderMergeList();
    if (errors.length > 0) {
      setStatus(mergeStatus, errors.join(' '), 'error');
    } else if (added > 0) {
      const hint = mergeItems.length < 2 ? ' Add at least one more PDF to merge.' : ' Ready to merge.';
      setStatus(mergeStatus, `Added ${added} ${added === 1 ? 'PDF' : 'PDFs'}.${hint}`, 'ok');
    }
  });

  mergeRunBtn.addEventListener('click', () => {
    try {
      const docs = mergeItems.map((i) => i.doc);
      const sels = [];
      for (let d = 0; d < docs.length; d++) {
        for (let p = 0; p < docs[d].pages.length; p++) {
          sels.push({ docIndex: d, pageIndex: p, extraRotate: 0 });
        }
      }
      const out = assemblePDF(docs, sels);
      triggerDownload('merged.pdf', out, 'application/pdf');
      setStatus(mergeStatus, `Merged ${mergeItems.length} files (${sels.length} pages, ${formatBytes(out.length)}) into merged.pdf.`, 'ok');
    } catch (err) {
      setStatus(mergeStatus, errorText(err), 'error');
    }
  });

  mergeClearBtn.addEventListener('click', () => {
    mergeItems.length = 0;
    renderMergeList();
    setStatus(mergeStatus, '');
  });

  // --- Split & Rotate tab ---
  const splitControls = $('#pdf-split-controls');
  const splitMeta = $('#pdf-split-meta');
  const rangesInput = $('#pdf-ranges');
  const pagesList = $('#pdf-pages-list');
  const extractBtn = $('#pdf-extract-btn');
  const splitEachBtn = $('#pdf-split-each-btn');
  const splitClearBtn = $('#pdf-split-clear');
  const splitResults = $('#pdf-split-results');
  const splitPartsList = $('#pdf-split-parts-list');
  const splitDownloadAllBtn = $('#pdf-split-download-all');
  const splitStatus = $('#pdf-split-status');

  let activeDoc = null;
  let activeFileName = '';
  let pageExtraRot = {}; // 1-based pageNum -> 0|90|180|270
  let generatedParts = []; // { filename, label, bytes, pageCount }

  function baseStem(name) {
    return name.replace(/\.pdf$/i, '') || 'document';
  }

  function renderPagesList() {
    if (!activeDoc) {
      splitControls.hidden = true;
      pagesList.replaceChildren();
      return;
    }
    splitControls.hidden = false;
    splitMeta.textContent = `${activeFileName} · ${activeDoc.pages.length} ${activeDoc.pages.length === 1 ? 'page' : 'pages'} · PDF ${activeDoc.version || '1.x'} · ${formatBytes(activeDoc.data.length)}`;

    pagesList.replaceChildren(
      ...activeDoc.pages.map((pg) => {
        const extra = pageExtraRot[pg.number] || 0;
        const effective = normalizeRotation(pg.rotation + extra);
        const dimText = pg.width && pg.height ? ` · ${Math.round(pg.width)}x${Math.round(pg.height)} pt` : '';
        return el('li', { class: 'pdf-page-row' },
          el('div', { class: 'pdf-page-info' },
            el('span', { class: 'pdf-page-num', text: `Page ${pg.number}` }),
            el('span', { class: 'pdf-page-rot', text: `${effective}°${extra ? ` (+${extra}°)` : ''}${dimText}` }),
          ),
          el('div', { class: 'pdf-file-actions' },
            el('button', {
              type: 'button',
              class: 'btn btn-secondary pdf-mini-btn',
              'aria-label': `Rotate page ${pg.number} 90 degrees clockwise`,
              text: '+90°',
              on: {
                click: () => {
                  pageExtraRot[pg.number] = normalizeRotation((pageExtraRot[pg.number] || 0) + 90);
                  renderPagesList();
                },
              },
            }),
            el('button', {
              type: 'button',
              class: 'btn btn-secondary pdf-mini-btn',
              'aria-label': `Rotate page ${pg.number} 180 degrees`,
              text: '180°',
              on: {
                click: () => {
                  pageExtraRot[pg.number] = normalizeRotation((pageExtraRot[pg.number] || 0) + 180);
                  renderPagesList();
                },
              },
            }),
            el('button', {
              type: 'button',
              class: 'btn btn-secondary pdf-mini-btn',
              'aria-label': `Rotate page ${pg.number} 270 degrees clockwise`,
              text: '+270°',
              on: {
                click: () => {
                  pageExtraRot[pg.number] = normalizeRotation((pageExtraRot[pg.number] || 0) + 270);
                  renderPagesList();
                },
              },
            }),
            el('button', {
              type: 'button',
              class: 'btn btn-secondary pdf-mini-btn',
              disabled: extra === 0,
              'aria-label': `Reset page ${pg.number} rotation`,
              text: 'Reset',
              on: {
                click: () => {
                  pageExtraRot[pg.number] = 0;
                  renderPagesList();
                },
              },
            }),
          ),
        );
      }),
    );
  }

  function rotateAll(delta) {
    if (!activeDoc) return;
    for (const pg of activeDoc.pages) {
      pageExtraRot[pg.number] = delta === 0 ? 0 : normalizeRotation((pageExtraRot[pg.number] || 0) + delta);
    }
    renderPagesList();
    setStatus(splitStatus, delta === 0 ? 'Reset all page rotations.' : `Rotated all ${activeDoc.pages.length} pages by +${delta}° CW.`, 'info');
  }

  $('#pdf-rot-all-90').addEventListener('click', () => rotateAll(90));
  $('#pdf-rot-all-180').addEventListener('click', () => rotateAll(180));
  $('#pdf-rot-all-270').addEventListener('click', () => rotateAll(270));
  $('#pdf-rot-reset').addEventListener('click', () => rotateAll(0));

  bindDropzone($('#pdf-split-drop'), $('#pdf-split-file'), async (files) => {
    const file = files[0];
    if (!file) return;
    setStatus(splitStatus, `Reading ${file.name}…`, 'info');
    try {
      const bytes = await readFile(file, MAX_PDF_BYTES);
      activeDoc = parsePDF(bytes);
      activeFileName = file.name;
      pageExtraRot = {};
      generatedParts = [];
      rangesInput.value = 'all';
      splitResults.hidden = true;
      splitPartsList.replaceChildren();
      renderPagesList();
      setStatus(splitStatus, `Loaded ${file.name} (${activeDoc.pages.length} ${activeDoc.pages.length === 1 ? 'page' : 'pages'}).`, 'ok');
    } catch (err) {
      activeDoc = null;
      activeFileName = '';
      pageExtraRot = {};
      generatedParts = [];
      splitControls.hidden = true;
      splitResults.hidden = true;
      setStatus(splitStatus, errorText(err), 'error');
    }
  });

  extractBtn.addEventListener('click', () => {
    if (!activeDoc) return;
    try {
      const { pages } = parsePageRanges(rangesInput.value, activeDoc.pages.length);
      const sels = pages.map((pn) => ({
        docIndex: 0,
        pageIndex: pn - 1,
        extraRotate: pageExtraRot[pn] || 0,
      }));
      const out = assemblePDF([activeDoc], sels);
      const outName = `${baseStem(activeFileName)}-edited.pdf`;
      triggerDownload(outName, out, 'application/pdf');
      setStatus(splitStatus, `Downloaded ${outName} (${pages.length} ${pages.length === 1 ? 'page' : 'pages'}, ${formatBytes(out.length)}).`, 'ok');
    } catch (err) {
      setStatus(splitStatus, errorText(err), 'error');
    }
  });

  splitEachBtn.addEventListener('click', () => {
    if (!activeDoc) return;
    try {
      const { pages, segments } = parsePageRanges(rangesInput.value, activeDoc.pages.length);
      // If user entered multiple comma-separated ranges, split by segment; otherwise split every page.
      const groups = segments.length > 1 ? segments : pages.map((pn) => [pn]);
      const stem = baseStem(activeFileName);
      generatedParts = groups.map((grp, idx) => {
        const sels = grp.map((pn) => ({
          docIndex: 0,
          pageIndex: pn - 1,
          extraRotate: pageExtraRot[pn] || 0,
        }));
        const bytes = assemblePDF([activeDoc], sels);
        const label = grp.length === 1 ? `Page ${grp[0]}` : `Pages ${grp[0]}-${grp[grp.length - 1]}`;
        const suffix = grp.length === 1 ? `p${grp[0]}` : `part${idx + 1}-p${grp[0]}-${grp[grp.length - 1]}`;
        return { filename: `${stem}-${suffix}.pdf`, label, bytes, pageCount: grp.length };
      });

      splitPartsList.replaceChildren(
        ...generatedParts.map((part) => el('li', { class: 'pdf-file-row' },
          el('div', { class: 'pdf-file-info' },
            el('span', { class: 'pdf-file-name', text: part.filename }),
            el('span', { class: 'pdf-file-meta', text: `${part.label} · ${formatBytes(part.bytes.length)}` }),
          ),
          el('div', { class: 'pdf-file-actions' },
            el('button', {
              type: 'button',
              class: 'btn btn-secondary pdf-mini-btn',
              text: 'Download',
              on: {
                click: () => triggerDownload(part.filename, part.bytes, 'application/pdf'),
              },
            }),
          ),
        )),
      );
      splitResults.hidden = false;
      setStatus(splitStatus, `Prepared ${generatedParts.length} split PDF ${generatedParts.length === 1 ? 'file' : 'files'}.`, 'ok');
    } catch (err) {
      splitResults.hidden = true;
      setStatus(splitStatus, errorText(err), 'error');
    }
  });

  splitDownloadAllBtn.addEventListener('click', () => {
    for (const part of generatedParts) {
      triggerDownload(part.filename, part.bytes, 'application/pdf');
    }
    if (generatedParts.length > 0) {
      setStatus(splitStatus, `Triggered downloads for ${generatedParts.length} PDF files.`, 'ok');
    }
  });

  splitClearBtn.addEventListener('click', () => {
    activeDoc = null;
    activeFileName = '';
    pageExtraRot = {};
    generatedParts = [];
    splitControls.hidden = true;
    splitResults.hidden = true;
    splitPartsList.replaceChildren();
    setStatus(splitStatus, '');
  });
}
