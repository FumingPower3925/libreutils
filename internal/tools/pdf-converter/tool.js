// PDF Converter & Compressor: pure-JS twin of pkg/tools/pdfconv with
// Images -> PDF, PDF -> Images (Canvas2D page renderer), and PDF Compressor.
// Zero external dependencies.

const MAX_PDF_BYTES = 100 * 1024 * 1024;
const MAX_OBJECTS = 200_000;
const MAX_PAGES = 5000;
const MAX_INFLATE_BYTES = 32 * 1024 * 1024;
const MAX_NEST_DEPTH = 64;
const MAX_PREV_CHAIN = 64;
const MAX_IMAGES = 200;
const MAX_IMAGE_DIM = 16384;
const MAX_IMAGE_PIXELS = 64_000_000;
const MAX_PDF_PAGE_PT = 14400;
const MAX_CONTENT_OPS = 500_000;
const MAX_RENDER_DIM = 8192;
const MAX_RENDER_PIXELS = 32_000_000;

const latin1Decoder = new TextDecoder('latin1');
const asciiEncoder = new TextEncoder();

// --- Pure-JS RFC 1950/1951 Inflate & Zlib Compression ------------------------

const LEN_BASE = [3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258];
const LEN_EXTRA = [0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0];
const DIST_BASE = [1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577];
const DIST_EXTRA = [0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13];
const CL_ORDER = [16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15];

function buildHuffTable(lengths) {
  const counts = new Int32Array(16);
  let maxLen = 0;
  for (let i = 0; i < lengths.length; i++) {
    const l = lengths[i];
    if (l > 0) {
      counts[l]++;
      if (l > maxLen) maxLen = l;
    }
  }
  const offsets = new Int32Array(16);
  let sum = 0;
  for (let b = 1; b <= 15; b++) {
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

function adler32(data) {
  let a = 1;
  let b = 0;
  for (let i = 0; i < data.length; i++) {
    a = (a + data[i]) % 65521;
    b = (b + a) % 65521;
  }
  return ((b << 16) | a) >>> 0;
}

// Synchronous RFC 1950 zlib stream using stored deflate blocks (valid for every
// PDF reader and Go compress/zlib; used when CompressionStream is unavailable
// or in synchronous Node parity calls).
function zlibStoreSync(data) {
  const maxBlock = 65535;
  const blockCount = Math.max(1, Math.ceil(data.length / maxBlock));
  const out = new Uint8Array(2 + data.length + blockCount * 5 + 4);
  out[0] = 0x78;
  out[1] = 0x01;
  let pos = 2;
  let off = 0;
  for (let i = 0; i < blockCount; i++) {
    const len = Math.min(maxBlock, data.length - off);
    const isFinal = i === blockCount - 1 ? 1 : 0;
    const nlen = len ^ 0xFFFF;
    out[pos++] = isFinal;
    out[pos++] = len & 0xFF;
    out[pos++] = (len >> 8) & 0xFF;
    out[pos++] = nlen & 0xFF;
    out[pos++] = (nlen >> 8) & 0xFF;
    if (len > 0) {
      out.set(data.subarray(off, off + len), pos);
      pos += len;
      off += len;
    }
  }
  const sum = adler32(data);
  out[pos++] = (sum >>> 24) & 0xFF;
  out[pos++] = (sum >>> 16) & 0xFF;
  out[pos++] = (sum >>> 8) & 0xFF;
  out[pos++] = sum & 0xFF;
  return out;
}

async function compressZlibAsync(data) {
  if (typeof CompressionStream === 'undefined') return zlibStoreSync(data);
  try {
    const cs = new CompressionStream('deflate');
    const writer = cs.writable.getWriter();
    writer.write(data);
    writer.close();
    const chunks = [];
    const reader = cs.readable.getReader();
    let total = 0;
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      chunks.push(value);
      total += value.length;
    }
    const out = new Uint8Array(total);
    let off = 0;
    for (const c of chunks) {
      out.set(c, off);
      off += c.length;
    }
    return out;
  } catch {
    return zlibStoreSync(data);
  }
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

// --- Pure-JS PNG Decoder (for synchronous Node & browser PNG -> PDF) ---------

function decodePNGToRGBAlpha(data) {
  if (data.length < 33 || data[0] !== 0x89 || data[1] !== 0x50 || data[2] !== 0x4E || data[3] !== 0x47) {
    throw new Error('Not a valid PNG image.');
  }
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  let pos = 8;
  let width = 0;
  let height = 0;
  let bitDepth = 0;
  let colorType = 0;
  let interlace = 0;
  let palette = null;
  let trns = null;
  const idatChunks = [];
  let idatTotal = 0;

  while (pos + 12 <= data.length) {
    const len = view.getUint32(pos, false);
    const type = String.fromCharCode(data[pos + 4], data[pos + 5], data[pos + 6], data[pos + 7]);
    const chunkStart = pos + 8;
    const chunkEnd = chunkStart + len;
    if (chunkEnd + 4 > data.length) throw new Error('Truncated PNG chunk.');
    if (type === 'IHDR') {
      if (len < 13) throw new Error('Invalid PNG IHDR.');
      width = view.getUint32(chunkStart, false);
      height = view.getUint32(chunkStart + 4, false);
      bitDepth = data[chunkStart + 8];
      colorType = data[chunkStart + 9];
      interlace = data[chunkStart + 12];
      if (width < 1 || height < 1 || width > MAX_IMAGE_DIM || height > MAX_IMAGE_DIM || width * height > MAX_IMAGE_PIXELS) {
        throw new Error(`PNG dimensions ${width}x${height} out of bounds.`);
      }
      if (interlace !== 0 || bitDepth !== 8) {
        throw new Error('Only non-interlaced 8-bit PNGs are decoded directly.');
      }
    } else if (type === 'PLTE') {
      palette = data.subarray(chunkStart, chunkEnd);
    } else if (type === 'tRNS') {
      trns = data.subarray(chunkStart, chunkEnd);
    } else if (type === 'IDAT') {
      idatChunks.push(data.subarray(chunkStart, chunkEnd));
      idatTotal += len;
    } else if (type === 'IEND') {
      break;
    }
    pos = chunkEnd + 4;
  }

  if (!width || !height || idatChunks.length === 0) throw new Error('Incomplete PNG file.');
  const idat = new Uint8Array(idatTotal);
  let off = 0;
  for (const c of idatChunks) {
    idat.set(c, off);
    off += c.length;
  }
  const inflated = inflateZlib(idat);
  const channels = { 0: 1, 2: 3, 3: 1, 4: 2, 6: 4 }[colorType];
  if (!channels) throw new Error(`Unsupported PNG color type ${colorType}.`);
  const raw = undoPNGPredictor(inflated, width, channels, 8);

  const pixels = width * height;
  const rgb = new Uint8Array(pixels * 3);
  const alpha = new Uint8Array(pixels);
  let hasAlpha = false;

  for (let i = 0; i < pixels; i++) {
    let r = 0; let g = 0; let b = 0; let a = 255;
    if (colorType === 6) {
      const s = i * 4;
      r = raw[s]; g = raw[s + 1]; b = raw[s + 2]; a = raw[s + 3];
    } else if (colorType === 2) {
      const s = i * 3;
      r = raw[s]; g = raw[s + 1]; b = raw[s + 2];
    } else if (colorType === 0) {
      r = g = b = raw[i];
    } else if (colorType === 4) {
      const s = i * 2;
      r = g = b = raw[s]; a = raw[s + 1];
    } else if (colorType === 3) {
      if (!palette) throw new Error('Indexed PNG missing PLTE chunk.');
      const idx = raw[i];
      const po = idx * 3;
      if (po + 2 < palette.length) {
        r = palette[po]; g = palette[po + 1]; b = palette[po + 2];
      }
      if (trns && idx < trns.length) a = trns[idx];
    }
    const d = i * 3;
    rgb[d] = r; rgb[d + 1] = g; rgb[d + 2] = b;
    alpha[i] = a;
    if (a !== 255) hasAlpha = true;
  }
  return { width, height, rgb, alpha, hasAlpha };
}

// --- PDF Lexer, Parser & XRef Reader (matches pkg/tools/pdftool) -------------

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
    const v = Number.parseInt(latin1Decoder.decode(d.subarray(start, this.pos)), 10);
    if (!Number.isFinite(v)) {
      this.pos = start;
      return null;
    }
    return v;
  }

  parseValue(depth = 0) {
    if (depth > MAX_NEST_DEPTH) throw new Error('PDF file is corrupted or truncated: maximum nesting depth exceeded.');
    this.skipWS();
    if (this.pos >= this.data.length) throw new Error('PDF file is corrupted or truncated: unexpected EOF.');
    const c = this.data[this.pos];
    if (c === 60 && this.pos + 1 < this.data.length && this.data[this.pos + 1] === 60) return this.parseDictOrStream(depth);
    if (c === 60) return this.parseHexString();
    if (c === 40) return this.parseLiteralString();
    if (c === 91) return this.parseArray(depth);
    if (c === 47) return this.parseName();
    if (this.matchKeyword('true')) return { kind: 'bool', bool: true };
    if (this.matchKeyword('false')) return { kind: 'bool', bool: false };
    if (this.matchKeyword('null')) return { kind: 'null' };
    if (c === 43 || c === 45 || c === 46 || (c >= 48 && c <= 57)) return this.parseNumberOrRef();
    throw new Error(`PDF file is corrupted or truncated: unexpected token byte 0x${c.toString(16)}.`);
  }

  parseName() {
    this.pos++;
    const bytes = [];
    const d = this.data;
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
    return { kind: 'name', name: latin1Decoder.decode(new Uint8Array(bytes)) };
  }

  parseLiteralString() {
    this.pos++;
    const out = [];
    let depth = 1;
    const d = this.data;
    while (this.pos < d.length) {
      const c = d[this.pos++];
      if (c === 92) {
        if (this.pos >= d.length) throw new Error('Unterminated escape in string.');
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
          for (let k = 0; k < 2 && this.pos < d.length && d[this.pos] >= 48 && d[this.pos] <= 55; k++) {
            val = val * 8 + (d[this.pos++] - 48);
          }
          out.push(val & 0xFF);
        } else {
          out.push(esc);
        }
        continue;
      }
      if (c === 40) {
        depth++;
        out.push(c);
      } else if (c === 41) {
        depth--;
        if (depth === 0) return { kind: 'string', bytes: new Uint8Array(out), isHex: false };
        out.push(c);
      } else {
        out.push(c);
      }
    }
    throw new Error('Unterminated literal string.');
  }

  parseHexString() {
    this.pos++;
    const nibs = [];
    const d = this.data;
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
      if (n < 0) throw new Error('Invalid character in hex string.');
      nibs.push(n);
    }
    throw new Error('Unterminated hex string.');
  }

  parseArray(depth) {
    this.pos++;
    const arr = [];
    while (true) {
      this.skipWS();
      if (this.pos >= this.data.length) throw new Error('Unterminated array.');
      if (this.data[this.pos] === 93) {
        this.pos++;
        return { kind: 'array', array: arr };
      }
      arr.push(this.parseValue(depth + 1));
    }
  }

  parseDictOrStream(depth) {
    this.pos += 2;
    const entries = [];
    const d = this.data;
    while (true) {
      this.skipWS();
      if (this.pos >= d.length) throw new Error('Unterminated dictionary.');
      if (d[this.pos] === 62 && this.pos + 1 < d.length && d[this.pos + 1] === 62) {
        this.pos += 2;
        break;
      }
      if (d[this.pos] !== 47) throw new Error(`Expected name key in dictionary at ${this.pos}.`);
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
        throw new Error('Stream keyword not followed by newline.');
      }

      let length = -1;
      const lv = dictGet(dict, 'Length');
      if (lv) {
        if (lv.kind === 'int') length = lv.int;
        else if (lv.kind === 'ref' && this.doc) {
          if (this.doc.inProgress.has(lv.objNum)) {
            throw new Error(`PDF file is corrupted or truncated: stream /Length refers to its own object ${lv.objNum}.`);
          }
          try {
            const res = this.doc.resolve(lv);
            if (res && res.kind === 'int') length = res.int;
          } catch {
            // Fall through to endstream scan.
          }
        }
      }

      let stmBytes;
      if (length >= 0 && length <= d.length - this.pos) {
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
        if (endIdx < 0) throw new Error('Unterminated stream.');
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
    const tok = latin1Decoder.decode(d.subarray(start, this.pos));
    if (isReal) {
      if (!Number.isFinite(Number(tok))) throw new Error(`Invalid real number "${tok}".`);
      return { kind: 'real', real: tok };
    }
    const n = Number.parseInt(tok, 10);
    if (!Number.isFinite(n)) throw new Error(`Invalid integer "${tok}".`);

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

function decodeStreamBytes(stm, doc = null) {
  let data = stm.bytes;
  let filterVal = dictGet(stm, 'Filter');
  if (filterVal && doc && filterVal.kind === 'ref') filterVal = doc.resolve(filterVal);
  if (!filterVal) return data;

  const filters = [];
  if (filterVal.kind === 'name') filters.push(filterVal.name);
  else if (filterVal.kind === 'array') {
    for (const f of filterVal.array) {
      if (f.kind === 'name') filters.push(f.name);
    }
  } else {
    throw new Error('Unsupported /Filter type.');
  }

  for (const f of filters) {
    if (f === 'FlateDecode') {
      data = inflateZlib(data);
    } else {
      throw new Error(`Unsupported stream filter /${f}.`);
    }
  }

  let parms = dictGet(stm, 'DecodeParms');
  if (parms && doc && parms.kind === 'ref') parms = doc.resolve(parms);
  if (parms && parms.kind === 'array' && parms.array.length > 0) parms = parms.array[0];
  if (parms && parms.kind === 'dict') {
    const predVal = dictGet(parms, 'Predictor');
    if (predVal && predVal.kind === 'int' && predVal.int >= 10) {
      const cVal = dictGet(parms, 'Columns');
      const colVal = dictGet(parms, 'Colors');
      const bVal = dictGet(parms, 'BitsPerComponent');
      const cols = cVal && cVal.kind === 'int' && cVal.int > 0 ? cVal.int : 1;
      const colors = colVal && colVal.kind === 'int' && colVal.int > 0 ? colVal.int : 1;
      const bpc = bVal && bVal.kind === 'int' && bVal.int > 0 ? bVal.int : 8;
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
    const n = Number(v.real);
    return Number.isFinite(n) ? n : null;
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
    this.inProgress = new Set();
    this.pages = [];
  }

  objectCount() {
    let count = 0;
    for (const e of this.xref.values()) {
      if (e.inUse) count++;
    }
    return count;
  }

  resolve(v) {
    const seen = new Set();
    let cur = v;
    while (cur && cur.kind === 'ref') {
      if (seen.has(cur.objNum)) throw new Error(`PDF file is corrupted or truncated: cyclic reference ${cur.objNum}.`);
      seen.add(cur.objNum);
      cur = this.getObject(cur.objNum);
    }
    return cur;
  }

  getObject(objNum) {
    if (this.objCache.has(objNum)) return this.objCache.get(objNum);
    const entry = this.xref.get(objNum);
    if (!entry || !entry.inUse) return { kind: 'null' };
    if (this.inProgress.has(objNum)) {
      throw new Error(`PDF file is corrupted or truncated: cyclic reference to object ${objNum}.`);
    }
    this.inProgress.add(objNum);
    try {
      if (entry.kind === 2) return this.getObjectFromStream(entry.offset, objNum);
      const absOff = this.headerOffset + entry.offset;
      if (absOff < 0 || absOff >= this.data.length) {
        throw new Error(`PDF file is corrupted or truncated: object ${objNum} offset out of bounds.`);
      }
      const p = new PDFParser(this.data, absOff, this);
      p.skipWS();
      const num = p.readInt();
      p.skipWS();
      const gen = p.readInt();
      p.skipWS();
      if (num !== objNum || gen === null || !p.matchKeyword('obj')) {
        throw new Error(`PDF file is corrupted or truncated: invalid object header ${objNum}.`);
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
    const e = this.xref.get(stmObjNum);
    if (e && e.kind === 2) {
      throw new Error(`PDF file is corrupted or truncated: /ObjStm ${stmObjNum} is stored inside an object stream.`);
    }
    const stmObj = this.getObject(stmObjNum);
    if (!stmObj || stmObj.kind !== 'stream') {
      throw new Error(`PDF file is corrupted or truncated: invalid /ObjStm ${stmObjNum}.`);
    }
    const nVal = dictGet(stmObj, 'N');
    const firstVal = dictGet(stmObj, 'First');
    if (!nVal || !firstVal || nVal.kind !== 'int' || firstVal.kind !== 'int' || nVal.int < 0 || firstVal.int < 0) {
      throw new Error(`PDF file is corrupted or truncated: malformed /ObjStm ${stmObjNum}.`);
    }
    const decoded = decodeStreamBytes(stmObj, this);
    const first = firstVal.int;
    if (first > decoded.length) {
      throw new Error(`PDF file is corrupted or truncated: /ObjStm ${stmObjNum} /First out of bounds.`);
    }
    if (nVal.int > MAX_OBJECTS || nVal.int > Math.floor(decoded.length / 2)) {
      throw new Error(`PDF file is corrupted or truncated: /ObjStm ${stmObjNum} /N out of range.`);
    }
    const hdr = new PDFParser(decoded.subarray(0, first), 0);
    const pairs = [];
    for (let i = 0; i < nVal.int; i++) {
      hdr.skipWS();
      const on = hdr.readInt();
      hdr.skipWS();
      const of = hdr.readInt();
      if (on === null || of === null || of < 0) {
        throw new Error(`PDF file is corrupted or truncated: truncated /ObjStm ${stmObjNum} index.`);
      }
      pairs.push({ objNum: on, off: of });
    }
    const table = new Map();
    for (const pr of pairs) {
      const start = first + pr.off;
      if (start < first || start >= decoded.length) {
        throw new Error(`PDF file is corrupted or truncated: /ObjStm ${stmObjNum} entry offset out of bounds.`);
      }
      const op = new PDFParser(decoded, start, this);
      const val = op.parseValue(0);
      table.set(pr.objNum, val);
      this.objCache.set(pr.objNum, val);
    }
    this.objStmCache.set(stmObjNum, table);
    return table.get(targetObjNum) ?? { kind: 'null' };
  }

  loadXRefChain(offset) {
    const visited = new Set();
    let cur = offset;
    let steps = 0;
    while (cur >= 0) {
      if (visited.has(cur)) throw new Error('PDF file is corrupted or truncated: cyclic xref /Prev.');
      if (++steps > MAX_PREV_CHAIN) throw new Error('PDF file is corrupted or truncated: too many xref sections.');
      visited.add(cur);
      const absOff = this.headerOffset + cur;
      if (absOff < 0 || absOff >= this.data.length) {
        throw new Error('PDF file is corrupted or truncated: xref offset out of bounds.');
      }
      const p = new PDFParser(this.data, absOff, this);
      p.skipWS();
      let trailer;
      if (p.matchKeyword('xref')) {
        trailer = this.parseXRefTable(p);
        const stmOff = dictGet(trailer, 'XRefStm');
        if (stmOff && stmOff.kind === 'int') {
          const stmAbs = this.headerOffset + stmOff.int;
          if (stmAbs >= 0 && stmAbs < this.data.length) {
            try { this.parseXRefStream(new PDFParser(this.data, stmAbs, this)); } catch { /* optional hybrid */ }
          }
        }
      } else {
        trailer = this.parseXRefStream(p);
      }
      if (!this.trailer) {
        this.trailer = trailer;
      } else {
        for (const e of trailer.dict) {
          if (!dictGet(this.trailer, e.key)) this.trailer.dict.push(e);
        }
      }
      const prev = dictGet(trailer, 'Prev');
      if (prev && prev.kind === 'int') cur = prev.int;
      else break;
    }
  }

  parseXRefTable(p) {
    while (true) {
      p.skipWS();
      if (p.matchKeyword('trailer')) break;
      const startObj = p.readInt();
      p.skipWS();
      const count = p.readInt();
      if (startObj === null || count === null || startObj < 0 || count < 0 || count > MAX_OBJECTS) {
        throw new Error('PDF file is corrupted or truncated: invalid xref subsection.');
      }
      if (this.xref.size + count > MAX_OBJECTS) {
        throw new Error('PDF file is corrupted or truncated: xref exceeds object limit.');
      }
      for (let i = 0; i < count; i++) {
        p.skipWS();
        const off = p.readInt();
        p.skipWS();
        const gen = p.readInt();
        p.skipWS();
        if (off === null || gen === null || p.pos >= p.data.length) {
          throw new Error('PDF file is corrupted or truncated: truncated xref entry.');
        }
        const flag = p.data[p.pos++];
        if (flag !== 110 && flag !== 102) throw new Error('PDF file is corrupted or truncated: invalid xref flag.');
        const objNum = startObj + i;
        if (!this.xref.has(objNum)) {
          this.xref.set(objNum, flag === 110
            ? { kind: 1, offset: off, genOrIdx: gen, inUse: true }
            : { kind: 0, offset: 0, genOrIdx: 0, inUse: false });
        }
      }
    }
    p.skipWS();
    const trailer = p.parseValue(0);
    if (trailer.kind !== 'dict') throw new Error('PDF file is corrupted or truncated: invalid trailer.');
    return trailer;
  }

  parseXRefStream(p) {
    p.skipWS();
    const n1 = p.readInt();
    p.skipWS();
    const n2 = p.readInt();
    p.skipWS();
    if (n1 === null || n2 === null || !p.matchKeyword('obj')) {
      throw new Error('PDF file is corrupted or truncated: expected xref stream object.');
    }
    const val = p.parseValue(0);
    if (val.kind !== 'stream') throw new Error('PDF file is corrupted or truncated: invalid xref stream.');
    const typ = dictGet(val, 'Type');
    if (!typ || typ.kind !== 'name' || typ.name !== 'XRef') {
      throw new Error('PDF file is corrupted or truncated: object at startxref is not /XRef.');
    }
    const wVal = dictGet(val, 'W');
    if (!wVal || wVal.kind !== 'array' || wVal.array.length !== 3) {
      throw new Error('PDF file is corrupted or truncated: invalid /W in xref stream.');
    }
    const w = wVal.array.map((el) => {
      if (el.kind !== 'int' || el.int < 0 || el.int > 8) throw new Error('Invalid /W width.');
      return el.int;
    });
    const rowLen = w[0] + w[1] + w[2];
    if (rowLen === 0) throw new Error('Zero-width xref stream.');
    const sizeVal = dictGet(val, 'Size');
    if (!sizeVal || sizeVal.kind !== 'int' || sizeVal.int <= 0) throw new Error('Missing /Size in xref stream.');

    let indexPairs = [0, sizeVal.int];
    const idxVal = dictGet(val, 'Index');
    if (idxVal && idxVal.kind === 'array' && idxVal.array.length % 2 === 0) {
      indexPairs = idxVal.array.map((el) => {
        if (el.kind !== 'int') throw new Error('Invalid /Index in xref stream.');
        return el.int;
      });
    }

    const decoded = decodeStreamBytes(val, this);
    const readBE = (start, len) => {
      let out = 0;
      for (let i = 0; i < len; i++) out = out * 256 + decoded[start + i];
      return out;
    };

    let pos = 0;
    for (let pi = 0; pi < indexPairs.length; pi += 2) {
      const startObj = indexPairs[pi];
      const count = indexPairs[pi + 1];
      if (count < 0 || this.xref.size + count > MAX_OBJECTS) {
        throw new Error('PDF file is corrupted or truncated: xref stream exceeds object limit.');
      }
      for (let i = 0; i < count; i++) {
        if (pos + rowLen > decoded.length) throw new Error('Truncated xref stream data.');
        const f1 = w[0] > 0 ? readBE(pos, w[0]) : 1;
        const f2 = readBE(pos + w[0], w[1]);
        const f3 = readBE(pos + w[0] + w[1], w[2]);
        pos += rowLen;
        const objNum = startObj + i;
        if (!this.xref.has(objNum)) {
          if (f1 === 0) this.xref.set(objNum, { kind: 0, offset: 0, genOrIdx: 0, inUse: false });
          else if (f1 === 1) this.xref.set(objNum, { kind: 1, offset: f2, genOrIdx: f3, inUse: true });
          else if (f1 === 2) this.xref.set(objNum, { kind: 2, offset: f2, genOrIdx: f3, inUse: true });
        }
      }
    }
    return { kind: 'dict', dict: val.dict };
  }

  collectPages() {
    const rootRef = dictGet(this.trailer, 'Root');
    if (!rootRef) throw new Error('PDF file is corrupted or truncated: missing /Root.');
    const catalog = this.resolve(rootRef);
    if (!catalog || catalog.kind !== 'dict') throw new Error('PDF file is corrupted or truncated: invalid /Root.');
    const pagesRef = dictGet(catalog, 'Pages');
    if (!pagesRef) throw new Error('PDF file is corrupted or truncated: missing /Pages.');

    const visited = new Set();
    const walk = (ref, inherited, depth) => {
      if (depth > MAX_NEST_DEPTH) throw new Error('PDF file is corrupted or truncated: page tree depth exceeded.');
      let objNum = 0;
      if (ref.kind === 'ref') {
        objNum = ref.objNum;
        if (visited.has(objNum)) throw new Error('PDF file is corrupted or truncated: cyclic page tree.');
        visited.add(objNum);
      }
      const node = this.resolve(ref);
      if (!node || node.kind !== 'dict') throw new Error('PDF file is corrupted or truncated: invalid page tree node.');

      const nextInh = { ...inherited };
      for (const k of ['Resources', 'MediaBox', 'CropBox', 'Rotate']) {
        const v = dictGet(node, k);
        if (v !== undefined) nextInh[k] = v;
      }

      const typ = dictGet(node, 'Type');
      if (typ && typ.kind === 'name' && typ.name === 'Page') {
        if (this.pages.length >= MAX_PAGES) {
          throw new Error(`PDF exceeds the ${MAX_PAGES}-page limit.`);
        }
        let rot = 0;
        if (nextInh.Rotate) {
          const rv = this.resolve(nextInh.Rotate);
          if (rv && rv.kind === 'int') rot = normalizeRotation(rv.int);
        }
        let w = 0;
        let h = 0;
        if (nextInh.MediaBox) {
          const mb = this.resolve(nextInh.MediaBox);
          if (mb && mb.kind === 'array' && mb.array.length === 4) {
            const nums = mb.array.map((el) => valFloat(this.resolve(el)));
            if (nums.every((n) => n !== null)) {
              w = Math.abs(nums[2] - nums[0]);
              h = Math.abs(nums[3] - nums[1]);
            }
          }
        }
        this.pages.push({
          number: this.pages.length + 1,
          objNum,
          rotation: rot,
          width: w,
          height: h,
          inherited: nextInh,
        });
        return;
      }

      const kidsVal = dictGet(node, 'Kids');
      if (!kidsVal) throw new Error('PDF file is corrupted or truncated: /Pages missing /Kids.');
      const kids = this.resolve(kidsVal);
      if (!kids || kids.kind !== 'array') throw new Error('PDF file is corrupted or truncated: invalid /Kids.');
      for (const kid of kids.array) walk(kid, nextInh, depth + 1);
    };

    walk(pagesRef, {}, 0);
  }
}

export function parsePDF(data) {
  if (!data || data.length === 0) throw new Error('not a PDF file: missing %PDF- header');
  if (data.length > MAX_PDF_BYTES) throw new Error(`PDF exceeds the ${MAX_PDF_BYTES >> 20} MB size limit`);
  const searchLimit = Math.min(data.length, 1024);
  const hdrIdx = indexOfBytes(data.subarray(0, searchLimit), PDF_HDR_BYTES);
  if (hdrIdx < 0) throw new Error('not a PDF file: missing %PDF- header');

  let verEnd = hdrIdx + 5;
  while (verEnd < data.length && verEnd < hdrIdx + 12 && data[verEnd] !== 13 && data[verEnd] !== 10 && data[verEnd] !== 32) {
    verEnd++;
  }
  const version = latin1Decoder.decode(data.subarray(hdrIdx + 5, verEnd));

  const tailStart = Math.max(0, data.length - 8192);
  let sxIdx = lastIndexOfBytes(data, STARTXREF_BYTES, tailStart);
  if (sxIdx < 0) sxIdx = lastIndexOfBytes(data, STARTXREF_BYTES, 0);
  if (sxIdx < 0) throw new Error('PDF file is corrupted or truncated: missing startxref marker');
  const sp = new PDFParser(data, sxIdx + STARTXREF_BYTES.length);
  sp.skipWS();
  const startXRef = sp.readInt();
  if (startXRef === null || startXRef < 0) throw new Error('PDF file is corrupted or truncated: invalid startxref offset');

  const doc = new PDFDocument(data, hdrIdx, version);
  doc.loadXRefChain(startXRef);
  const enc = dictGet(doc.trailer, 'Encrypt');
  if (enc && enc.kind !== 'null') {
    throw new Error('this PDF is encrypted or password-protected and cannot be processed');
  }
  doc.collectPages();
  if (doc.pages.length === 0) throw new Error('PDF file is corrupted or truncated: document contains no pages');
  return doc;
}

export function parsePageRanges(spec, totalPages) {
  if (totalPages <= 0) throw new Error('document has no pages');
  const trimmed = String(spec || '').trim();
  if (!trimmed || trimmed.toLowerCase() === 'all') {
    const all = Array.from({ length: totalPages }, (_, i) => i + 1);
    return { pages: all, segments: [all] };
  }
  const pageWord = totalPages === 1 ? 'page' : 'pages';
  const pages = [];
  const segments = [];
  for (const rawPart of trimmed.split(',')) {
    const part = rawPart.trim();
    if (!part) throw new Error(`empty page range item in "${spec}"`);
    const dash = part.indexOf('-');
    if (dash >= 0) {
      const leftStr = part.slice(0, dash).trim();
      const rightStr = part.slice(dash + 1).trim();
      if (!/^\d+$/.test(leftStr) || !/^\d+$/.test(rightStr)) {
        throw new Error(`invalid page range "${part}"`);
      }
      const a = Number.parseInt(leftStr, 10);
      const b = Number.parseInt(rightStr, 10);
      if (a < 1 || a > totalPages) throw new Error(`page ${a} is out of range (document has ${totalPages} ${pageWord})`);
      if (b < 1 || b > totalPages) throw new Error(`page ${b} is out of range (document has ${totalPages} ${pageWord})`);
      const seg = [];
      if (a <= b) { for (let p = a; p <= b; p++) seg.push(p); }
      else { for (let p = a; p >= b; p--) seg.push(p); }
      pages.push(...seg);
      segments.push(seg);
    } else {
      if (!/^\d+$/.test(part)) throw new Error(`invalid page number "${part}"`);
      const p = Number.parseInt(part, 10);
      if (p < 1 || p > totalPages) throw new Error(`page ${p} is out of range (document has ${totalPages} ${pageWord})`);
      pages.push(p);
      segments.push([p]);
    }
  }
  if (pages.length > MAX_PAGES) throw new Error(`selection exceeds ${MAX_PAGES}-page limit`);
  return { pages, segments };
}

// --- PDF Canonical Serializer ------------------------------------------------

class ByteBuilder {
  constructor() {
    this.parts = [];
    this.length = 0;
  }

  pushStr(s) {
    const b = asciiEncoder.encode(s);
    this.parts.push(b);
    this.length += b.length;
  }

  pushBytes(b) {
    this.parts.push(b);
    this.length += b.length;
  }

  toUint8Array() {
    const out = new Uint8Array(this.length);
    let off = 0;
    for (const p of this.parts) {
      out.set(p, off);
      off += p.length;
    }
    return out;
  }
}

const HEX_CHARS = '0123456789ABCDEF';

function writePDFName(out, name) {
  let s = '/';
  for (let i = 0; i < name.length; i++) {
    const c = name.charCodeAt(i) & 0xFF;
    if (c < 0x21 || c > 0x7E || c === 35 || isPDFDelim(c)) {
      s += `#${HEX_CHARS[c >> 4]}${HEX_CHARS[c & 0x0F]}`;
    } else {
      s += String.fromCharCode(c);
    }
  }
  out.pushStr(s);
}

function writeValue(out, v) {
  if (!v || v.kind === 'null') { out.pushStr('null'); return; }
  if (v.kind === 'bool') { out.pushStr(v.bool ? 'true' : 'false'); return; }
  if (v.kind === 'int') { out.pushStr(String(v.int)); return; }
  if (v.kind === 'real') { out.pushStr(v.real); return; }
  if (v.kind === 'name') { writePDFName(out, v.name); return; }
  if (v.kind === 'ref') { out.pushStr(`${v.objNum} ${v.gen || 0} R`); return; }
  if (v.kind === 'string') {
    if (v.isHex) {
      let s = '<';
      for (let i = 0; i < v.bytes.length; i++) {
        const b = v.bytes[i];
        s += HEX_CHARS[b >> 4] + HEX_CHARS[b & 0x0F];
      }
      out.pushStr(`${s}>`);
    } else {
      const escaped = [40];
      for (let i = 0; i < v.bytes.length; i++) {
        const b = v.bytes[i];
        if (b === 92 || b === 40 || b === 41) { escaped.push(92, b); }
        else if (b === 13) { escaped.push(92, 114); }
        else if (b === 10) { escaped.push(92, 110); }
        else { escaped.push(b); }
      }
      escaped.push(41);
      out.pushBytes(new Uint8Array(escaped));
    }
    return;
  }
  if (v.kind === 'array') {
    out.pushStr('[');
    for (let i = 0; i < v.array.length; i++) {
      if (i > 0) out.pushStr(' ');
      writeValue(out, v.array[i]);
    }
    out.pushStr(']');
    return;
  }
  if (v.kind === 'dict') {
    out.pushStr('<<');
    for (const e of v.dict) {
      out.pushStr(' ');
      writePDFName(out, e.key);
      out.pushStr(' ');
      writeValue(out, e.val);
    }
    out.pushStr(' >>');
    return;
  }
  if (v.kind === 'stream') {
    writeValue(out, { kind: 'dict', dict: v.dict });
    out.pushStr('\nstream\n');
    out.pushBytes(v.bytes);
    out.pushStr('\nendstream');
  }
}

function serializePDFObjects(objects) {
  const out = new ByteBuilder();
  out.pushBytes(new Uint8Array([
    0x25, 0x50, 0x44, 0x46, 0x2D, 0x31, 0x2E, 0x37, 0x0A,
    0x25, 0xE2, 0xE3, 0xCF, 0xD3, 0x0A,
  ]));
  const offsets = new Array(objects.length + 1).fill(0);
  for (const obj of objects) {
    offsets[obj.num] = out.length;
    out.pushStr(`${obj.num} 0 obj\n`);
    writeValue(out, obj.val);
    out.pushStr('\nendobj\n');
  }
  const xrefOff = out.length;
  out.pushStr(`xref\n0 ${objects.length + 1}\n0000000000 65535 f \n`);
  for (let num = 1; num <= objects.length; num++) {
    out.pushStr(`${String(offsets[num]).padStart(10, '0')} 00000 n \n`);
  }
  out.pushStr(`trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${xrefOff}\n%%EOF\n`);
  return out.toUint8Array();
}

// --- Part 1: Images -> PDF (matches pkg/tools/pdfconv) -----------------------

function round2(v) {
  return Math.round(v * 100) / 100;
}

function formatNum(v) {
  const r = round2(v);
  if (Number.isInteger(r)) return String(r);
  return String(r);
}

function numVal(v) {
  const r = round2(v);
  if (Number.isInteger(r)) return { kind: 'int', int: r };
  return { kind: 'real', real: formatNum(r) };
}

export function computeImageLayout(imgW, imgH, opts = {}) {
  if (!Number.isInteger(imgW) || !Number.isInteger(imgH) || imgW < 1 || imgH < 1 || imgW > MAX_IMAGE_DIM || imgH > MAX_IMAGE_DIM) {
    throw new Error(`image dimensions ${imgW}x${imgH} must be between 1 and ${MAX_IMAGE_DIM} px`);
  }
  if (imgW * imgH > MAX_IMAGE_PIXELS) {
    throw new Error(`image exceeds the ${MAX_IMAGE_PIXELS / 1_000_000} megapixel limit`);
  }

  const marginKey = String(opts.margin || 'none').trim().toLowerCase();
  const marginMap = { '': 0, none: 0, small: 18, normal: 36 };
  if (!(marginKey in marginMap)) throw new Error(`unsupported margin "${opts.margin}"`);
  const marginPt = marginMap[marginKey];

  const orient = String(opts.orientation || 'auto').trim().toLowerCase() || 'auto';
  if (!['auto', 'portrait', 'landscape'].includes(orient)) {
    throw new Error(`unsupported orientation "${opts.orientation}"`);
  }

  const sizeKey = String(opts.pageSize || 'fit').trim().toLowerCase() || 'fit';
  let pageW;
  let pageH;
  if (sizeKey === 'fit') {
    let w = imgW;
    let h = imgH;
    const maxInner = MAX_PDF_PAGE_PT - 2 * marginPt;
    if (w > maxInner || h > maxInner) {
      const scale = Math.min(maxInner / w, maxInner / h);
      w *= scale;
      h *= scale;
    }
    return {
      pageWidth: round2(w + 2 * marginPt),
      pageHeight: round2(h + 2 * marginPt),
      drawX: round2(marginPt),
      drawY: round2(marginPt),
      drawWidth: round2(w),
      drawHeight: round2(h),
    };
  }
  if (sizeKey === 'a4') { pageW = 595; pageH = 842; }
  else if (sizeKey === 'letter') { pageW = 612; pageH = 792; }
  else throw new Error(`unsupported page size "${opts.pageSize}"`);

  if (orient === 'landscape' || (orient === 'auto' && imgW > imgH)) {
    [pageW, pageH] = [pageH, pageW];
  }

  const availW = pageW - 2 * marginPt;
  const availH = pageH - 2 * marginPt;
  const scale = Math.min(availW / imgW, availH / imgH);
  const drawW = round2(imgW * scale);
  const drawH = round2(imgH * scale);
  const drawX = round2(marginPt + (availW - drawW) / 2);
  const drawY = round2(marginPt + (availH - drawH) / 2);
  return {
    pageWidth: pageW,
    pageHeight: pageH,
    drawX,
    drawY,
    drawWidth: drawW,
    drawHeight: drawH,
  };
}

export function parseJPEGInfo(data) {
  if (!data || data.length < 4 || data[0] !== 0xFF || data[1] !== 0xD8) {
    throw new Error('not a valid JPEG image');
  }
  let pos = 2;
  while (pos + 1 < data.length) {
    if (data[pos] !== 0xFF) throw new Error('corrupt JPEG marker stream');
    while (pos < data.length && data[pos] === 0xFF) pos++;
    if (pos >= data.length) break;
    const marker = data[pos++];
    if (marker === 0xD9 || marker === 0xDA) break;
    if (marker === 0x01 || (marker >= 0xD0 && marker <= 0xD7)) continue;
    if (pos + 2 > data.length) throw new Error('truncated JPEG segment');
    const segLen = (data[pos] << 8) | data[pos + 1];
    if (segLen < 2 || pos + segLen > data.length) throw new Error('invalid JPEG segment length');
    const isSOF = (marker >= 0xC0 && marker <= 0xC3)
      || (marker >= 0xC5 && marker <= 0xC7)
      || (marker >= 0xC9 && marker <= 0xCB)
      || (marker >= 0xCD && marker <= 0xCF);
    if (isSOF) {
      if (segLen < 8) throw new Error('truncated JPEG SOF frame');
      const height = (data[pos + 3] << 8) | data[pos + 4];
      const width = (data[pos + 5] << 8) | data[pos + 6];
      const components = data[pos + 7];
      if (width < 1 || height < 1 || ![1, 3, 4].includes(components)) {
        throw new Error(`unsupported JPEG geometry ${width}x${height} (${components} components)`);
      }
      return { width, height, components };
    }
    pos += segLen;
  }
  throw new Error('JPEG missing start-of-frame marker');
}

function buildImagesPDFCore(preparedImages, opts = {}) {
  if (!preparedImages || preparedImages.length === 0) throw new Error('add at least one image to build a PDF');
  if (preparedImages.length > MAX_IMAGES) throw new Error(`cannot combine more than ${MAX_IMAGES} images into one PDF`);

  let nextNum = 3;
  const objects = [null, null];
  const pageRefs = [];
  const addObj = (val) => {
    const num = nextNum++;
    objects.push({ num, val });
    return num;
  };

  for (let idx = 0; idx < preparedImages.length; idx++) {
    const img = preparedImages[idx];
    let imgObjNum;
    if (img.kind === 'jpeg') {
      const cs = img.components === 1 ? 'DeviceGray' : img.components === 4 ? 'DeviceCMYK' : 'DeviceRGB';
      imgObjNum = addObj({
        kind: 'stream',
        dict: [
          { key: 'Type', val: { kind: 'name', name: 'XObject' } },
          { key: 'Subtype', val: { kind: 'name', name: 'Image' } },
          { key: 'Width', val: { kind: 'int', int: img.width } },
          { key: 'Height', val: { kind: 'int', int: img.height } },
          { key: 'ColorSpace', val: { kind: 'name', name: cs } },
          { key: 'BitsPerComponent', val: { kind: 'int', int: 8 } },
          { key: 'Filter', val: { kind: 'name', name: 'DCTDecode' } },
          { key: 'Length', val: { kind: 'int', int: img.bytes.length } },
        ],
        bytes: img.bytes,
      });
    } else {
      let smaskObjNum = 0;
      if (img.hasAlpha && img.zAlpha) {
        smaskObjNum = addObj({
          kind: 'stream',
          dict: [
            { key: 'Type', val: { kind: 'name', name: 'XObject' } },
            { key: 'Subtype', val: { kind: 'name', name: 'Image' } },
            { key: 'Width', val: { kind: 'int', int: img.width } },
            { key: 'Height', val: { kind: 'int', int: img.height } },
            { key: 'ColorSpace', val: { kind: 'name', name: 'DeviceGray' } },
            { key: 'BitsPerComponent', val: { kind: 'int', int: 8 } },
            { key: 'Filter', val: { kind: 'name', name: 'FlateDecode' } },
            { key: 'Length', val: { kind: 'int', int: img.zAlpha.length } },
          ],
          bytes: img.zAlpha,
        });
      }
      const imgDict = [
        { key: 'Type', val: { kind: 'name', name: 'XObject' } },
        { key: 'Subtype', val: { kind: 'name', name: 'Image' } },
        { key: 'Width', val: { kind: 'int', int: img.width } },
        { key: 'Height', val: { kind: 'int', int: img.height } },
        { key: 'ColorSpace', val: { kind: 'name', name: 'DeviceRGB' } },
        { key: 'BitsPerComponent', val: { kind: 'int', int: 8 } },
        { key: 'Filter', val: { kind: 'name', name: 'FlateDecode' } },
      ];
      if (smaskObjNum > 0) {
        imgDict.push({ key: 'SMask', val: { kind: 'ref', objNum: smaskObjNum, gen: 0 } });
      }
      imgDict.push({ key: 'Length', val: { kind: 'int', int: img.zRGB.length } });
      imgObjNum = addObj({ kind: 'stream', dict: imgDict, bytes: img.zRGB });
    }

    const rect = computeImageLayout(img.width, img.height, opts);
    const contentStr = `q ${formatNum(rect.drawWidth)} 0 0 ${formatNum(rect.drawHeight)} ${formatNum(rect.drawX)} ${formatNum(rect.drawY)} cm /Im1 Do Q\n`;
    const contentBytes = asciiEncoder.encode(contentStr);
    const contentObjNum = addObj({
      kind: 'stream',
      dict: [{ key: 'Length', val: { kind: 'int', int: contentBytes.length } }],
      bytes: contentBytes,
    });

    const pageObjNum = addObj({
      kind: 'dict',
      dict: [
        { key: 'Type', val: { kind: 'name', name: 'Page' } },
        { key: 'Parent', val: { kind: 'ref', objNum: 2, gen: 0 } },
        {
          key: 'MediaBox',
          val: {
            kind: 'array',
            array: [{ kind: 'int', int: 0 }, { kind: 'int', int: 0 }, numVal(rect.pageWidth), numVal(rect.pageHeight)],
          },
        },
        {
          key: 'Resources',
          val: {
            kind: 'dict',
            dict: [{
              key: 'XObject',
              val: { kind: 'dict', dict: [{ key: 'Im1', val: { kind: 'ref', objNum: imgObjNum, gen: 0 } }] },
            }],
          },
        },
        { key: 'Contents', val: { kind: 'ref', objNum: contentObjNum, gen: 0 } },
      ],
    });
    pageRefs.push({ kind: 'ref', objNum: pageObjNum, gen: 0 });
  }

  objects[0] = {
    num: 1,
    val: {
      kind: 'dict',
      dict: [
        { key: 'Type', val: { kind: 'name', name: 'Catalog' } },
        { key: 'Pages', val: { kind: 'ref', objNum: 2, gen: 0 } },
      ],
    },
  };
  objects[1] = {
    num: 2,
    val: {
      kind: 'dict',
      dict: [
        { key: 'Type', val: { kind: 'name', name: 'Pages' } },
        { key: 'Kids', val: { kind: 'array', array: pageRefs } },
        { key: 'Count', val: { kind: 'int', int: pageRefs.length } },
      ],
    },
  };

  return serializePDFObjects(objects);
}

export function buildImagesPDF(images, opts = {}) {
  if (!images || images.length === 0) throw new Error('add at least one image to build a PDF');
  const prepared = images.map((item, idx) => {
    const data = item.data;
    if (!data || data.length === 0) throw new Error(`image ${idx + 1} is empty`);
    let fmt = String(item.format || '').trim().toLowerCase();
    if (!fmt) {
      if (data.length >= 3 && data[0] === 0xFF && data[1] === 0xD8 && data[2] === 0xFF) fmt = 'jpeg';
      else if (data.length >= 8 && data[0] === 0x89 && data[1] === 0x50 && data[2] === 0x4E && data[3] === 0x47) fmt = 'png';
    }
    if (fmt === 'jpeg' || fmt === 'jpg') {
      const info = parseJPEGInfo(data);
      return { kind: 'jpeg', width: info.width, height: info.height, components: info.components, bytes: data };
    }
    if (fmt === 'png') {
      const dec = decodePNGToRGBAlpha(data);
      return {
        kind: 'flate',
        width: dec.width,
        height: dec.height,
        zRGB: zlibStoreSync(dec.rgb),
        hasAlpha: dec.hasAlpha,
        zAlpha: dec.hasAlpha ? zlibStoreSync(dec.alpha) : null,
      };
    }
    throw new Error(`image ${idx + 1}: unsupported format "${item.format}" (use JPEG or PNG)`);
  });
  return buildImagesPDFCore(prepared, opts);
}

// --- Part 2: PDF Content-Stream Parser & Inspector ---------------------------

export function parseContentOps(stream) {
  const ops = [];
  let args = [];
  let pos = 0;
  const n = stream.length;

  const skipWS = () => {
    while (pos < n) {
      const c = stream[pos];
      if (isPDFWS(c)) { pos++; continue; }
      if (c === 37) {
        while (pos < n && stream[pos] !== 10 && stream[pos] !== 13) pos++;
        continue;
      }
      break;
    }
  };

  const readLiteral = () => {
    const start = pos++;
    let depth = 1;
    while (pos < n && depth > 0) {
      const c = stream[pos++];
      if (c === 92 && pos < n) { pos++; continue; }
      if (c === 40) depth++;
      else if (c === 41) depth--;
    }
    return latin1Decoder.decode(stream.subarray(start, pos));
  };

  const readBracket = (openCh, closeCh) => {
    const start = pos++;
    let depth = 1;
    while (pos < n && depth > 0) {
      const c = stream[pos];
      if (c === 40) { readLiteral(); continue; }
      pos++;
      if (c === openCh) depth++;
      else if (c === closeCh) depth--;
    }
    return latin1Decoder.decode(stream.subarray(start, pos));
  };

  while (ops.length < MAX_CONTENT_OPS) {
    skipWS();
    if (pos >= n) break;
    const c = stream[pos];
    if (c === 40) {
      args.push(readLiteral());
    } else if (c === 91) {
      args.push(readBracket(91, 93));
    } else if (c === 60 && pos + 1 < n && stream[pos + 1] === 60) {
      const start = pos;
      pos += 2;
      let depth = 1;
      while (pos + 1 < n && depth > 0) {
        if (stream[pos] === 60 && stream[pos + 1] === 60) { depth++; pos += 2; }
        else if (stream[pos] === 62 && stream[pos + 1] === 62) { depth--; pos += 2; }
        else pos++;
      }
      args.push(latin1Decoder.decode(stream.subarray(start, pos)));
    } else if (c === 60) {
      const start = pos++;
      while (pos < n && stream[pos] !== 62) pos++;
      if (pos < n) pos++;
      args.push(latin1Decoder.decode(stream.subarray(start, pos)));
    } else if (c === 47 || c === 43 || c === 45 || c === 46 || (c >= 48 && c <= 57)) {
      const start = pos++;
      while (pos < n && !isPDFWS(stream[pos]) && !isPDFDelim(stream[pos])) pos++;
      args.push(latin1Decoder.decode(stream.subarray(start, pos)));
    } else {
      const start = pos;
      while (pos < n && !isPDFWS(stream[pos]) && !isPDFDelim(stream[pos])) pos++;
      if (pos === start) { pos++; continue; }
      const tok = latin1Decoder.decode(stream.subarray(start, pos));
      if (tok === 'true' || tok === 'false' || tok === 'null') {
        args.push(tok);
        continue;
      }
      ops.push({ op: tok, args });
      args = [];
    }
  }
  return ops;
}

function firstFilterName(doc, obj) {
  let fv = dictGet(obj, 'Filter');
  if (!fv) return '';
  if (fv.kind === 'ref') fv = doc.resolve(fv);
  if (fv.kind === 'name') return fv.name;
  if (fv.kind === 'array' && fv.array.length > 0 && fv.array[0].kind === 'name') return fv.array[0].name;
  return '';
}

function colorSpaceName(doc, obj) {
  let cv = dictGet(obj, 'ColorSpace');
  if (!cv) return '';
  if (cv.kind === 'ref') cv = doc.resolve(cv);
  if (cv.kind === 'name') return cv.name;
  if (cv.kind === 'array' && cv.array.length > 0 && cv.array[0].kind === 'name') return cv.array[0].name;
  return '';
}

function collectContentStreamBytes(doc, ref) {
  const resolved = doc.resolve(ref);
  const chunks = [];
  let total = 0;
  let firstWarn = '';
  const appendOne = (v) => {
    const obj = doc.resolve(v);
    if (!obj || obj.kind !== 'stream') return;
    try {
      const dec = decodeStreamBytes(obj, doc);
      if (total + dec.length <= MAX_INFLATE_BYTES) {
        if (chunks.length > 0) {
          chunks.push(new Uint8Array([10]));
          total += 1;
        }
        chunks.push(dec);
        total += dec.length;
      }
    } catch (err) {
      if (!firstWarn) firstWarn = `Page content stream uses an unsupported filter: ${err.message}`;
    }
  };
  if (resolved && resolved.kind === 'array') {
    for (const el of resolved.array) appendOne(el);
  } else if (resolved) {
    appendOne(resolved);
  }
  const out = new Uint8Array(total);
  let off = 0;
  for (const c of chunks) { out.set(c, off); off += c.length; }
  return { bytes: out, warning: firstWarn };
}

export function inspectPDFPages(data, rangeSpec = 'all') {
  const doc = parsePDF(data);
  const { pages: pageNums } = parsePageRanges(rangeSpec, doc.pages.length);
  const warnSet = new Set();
  const warnings = [];
  const addDocWarn = (w) => {
    if (w && !warnSet.has(w)) { warnSet.add(w); warnings.push(w); }
  };

  const inspected = pageNums.map((pn) => {
    const pInfo = doc.pages[pn - 1];
    const insp = {
      number: pn,
      width: pInfo.width > 0 ? pInfo.width : 612,
      height: pInfo.height > 0 ? pInfo.height : 792,
      rotation: pInfo.rotation,
      textOps: 0,
      pathOps: 0,
      imageOps: 0,
      images: [],
      warnings: [],
    };
    const pageObj = doc.getObject(pInfo.objNum);
    if (!pageObj || pageObj.kind !== 'dict') {
      insp.warnings.push('Could not load page dictionary.');
      return insp;
    }
    const resRef = dictGet(pageObj, 'Resources') ?? pInfo.inherited?.Resources;
    const resVal = resRef ? doc.resolve(resRef) : null;
    if (resVal && resVal.kind === 'dict') {
      const xoRef = dictGet(resVal, 'XObject');
      const xoDict = xoRef ? doc.resolve(xoRef) : null;
      if (xoDict && xoDict.kind === 'dict') {
        for (const e of xoDict.dict) {
          const obj = doc.resolve(e.val);
          if (!obj || obj.kind !== 'stream') continue;
          const sub = dictGet(obj, 'Subtype');
          if (!sub || sub.kind !== 'name' || sub.name !== 'Image') continue;
          const wv = dictGet(obj, 'Width');
          const hv = dictGet(obj, 'Height');
          const filter = firstFilterName(doc, obj);
          const cs = colorSpaceName(doc, obj);
          const hasSMask = Boolean(dictGet(obj, 'SMask'));
          const supported = filter === '' || filter === 'DCTDecode' || filter === 'FlateDecode';
          const note = supported ? '' : `Image /${e.key} uses unsupported filter /${filter}.`;
          insp.images.push({
            name: e.key,
            width: wv?.kind === 'int' ? wv.int : 0,
            height: hv?.kind === 'int' ? hv.int : 0,
            filter,
            colorSpace: cs,
            hasSMask,
            supported,
            note,
          });
          if (note) { insp.warnings.push(note); addDocWarn(note); }
        }
      }
      const fontRef = dictGet(resVal, 'Font');
      const fontDict = fontRef ? doc.resolve(fontRef) : null;
      if (fontDict && fontDict.kind === 'dict') {
        for (const e of fontDict.dict) {
          const fObj = doc.resolve(e.val);
          const sub = fObj ? dictGet(fObj, 'Subtype') : null;
          if (sub && sub.kind === 'name' && sub.name === 'Type0') {
            const msg = 'Page uses composite CID/Type0 embedded font; rendered with fallback system font.';
            insp.warnings.push(msg);
            addDocWarn(msg);
            break;
          }
        }
      }
    }

    const cRef = dictGet(pageObj, 'Contents');
    if (cRef) {
      const { bytes: rawStream, warning } = collectContentStreamBytes(doc, cRef);
      if (warning) { insp.warnings.push(warning); addDocWarn(warning); }
      const ops = parseContentOps(rawStream);
      for (const op of ops) {
        if (['Tj', 'TJ', "'", '"'].includes(op.op)) insp.textOps++;
        else if (['re', 'm', 'l', 'c', 'v', 'y', 'f', 'F', 'f*', 'S', 's', 'B', 'B*'].includes(op.op)) insp.pathOps++;
        else if (op.op === 'Do') insp.imageOps++;
      }
    }
    return insp;
  });

  return {
    version: doc.version,
    totalPages: doc.pages.length,
    byteSize: data.length,
    pages: inspected,
    warnings,
  };
}

// --- Part 3: PDF Compressor (matches pkg/tools/pdfconv.Compress) -------------

export function presetConfig(preset) {
  const key = String(preset || 'balanced').trim().toLowerCase() || 'balanced';
  if (key === 'light') return { quality: 85, maxDpi: 200, maxEdgePx: 2200 };
  if (key === 'balanced') return { quality: 70, maxDpi: 150, maxEdgePx: 1650 };
  if (key === 'maximum') return { quality: 50, maxDpi: 100, maxEdgePx: 1100 };
  throw new Error(`unsupported compression preset "${preset}"`);
}

function buildCompressedStructure(doc, opts) {
  const origObjs = doc.objectCount();
  let strippedMetadata = false;
  if (opts.stripMetadata) {
    if (dictGet(doc.trailer, 'Info')) strippedMetadata = true;
    const rootRef = dictGet(doc.trailer, 'Root');
    if (rootRef) {
      const cat = doc.resolve(rootRef);
      if (cat && cat.kind === 'dict' && dictGet(cat, 'Metadata')) strippedMetadata = true;
    }
  }

  let nextNum = 3;
  const objects = [null, null];
  const refMap = new Map();
  const pageRefs = [];

  const copyObject = (oldNum, depth) => {
    if (refMap.has(oldNum)) return refMap.get(oldNum);
    if (nextNum > MAX_OBJECTS) throw new Error('PDF file is corrupted or truncated: object limit exceeded.');
    const raw = doc.getObject(oldNum);
    if (raw.kind === 'dict') {
      const t = dictGet(raw, 'Type');
      if (t && t.kind === 'name' && (t.name === 'Catalog' || t.name === 'Pages')) return 0;
    }
    const newNum = nextNum++;
    refMap.set(oldNum, newNum);
    const slot = objects.length;
    objects.push({ num: newNum, val: null });
    objects[slot].val = copyValue(raw, depth + 1);
    return newNum;
  };

  const copyValue = (v, depth) => {
    if (!v || depth > MAX_NEST_DEPTH) return { kind: 'null' };
    if (v.kind === 'ref') {
      const mapped = copyObject(v.objNum, depth);
      return mapped === 0 ? { kind: 'null' } : { kind: 'ref', objNum: mapped, gen: 0 };
    }
    if (v.kind === 'array') return { kind: 'array', array: v.array.map((el) => copyValue(el, depth + 1)) };
    if (v.kind === 'dict') {
      const entries = [];
      for (const e of v.dict) {
        if (opts.stripMetadata && (e.key === 'Metadata' || e.key === 'PieceInfo' || e.key === 'Thumb')) {
          strippedMetadata = true;
          continue;
        }
        entries.push({ key: e.key, val: copyValue(e.val, depth + 1) });
      }
      return { kind: 'dict', dict: entries };
    }
    if (v.kind === 'stream') {
      const entries = [];
      let hasLen = false;
      for (const e of v.dict) {
        if (opts.stripMetadata && (e.key === 'Metadata' || e.key === 'PieceInfo')) {
          strippedMetadata = true;
          continue;
        }
        if (e.key === 'Length') {
          entries.push({ key: 'Length', val: { kind: 'int', int: v.bytes.length } });
          hasLen = true;
          continue;
        }
        entries.push({ key: e.key, val: copyValue(e.val, depth + 1) });
      }
      if (!hasLen) entries.push({ key: 'Length', val: { kind: 'int', int: v.bytes.length } });
      return { kind: 'stream', dict: entries, bytes: v.bytes };
    }
    return v;
  };

  for (const pInfo of doc.pages) {
    const origPage = doc.getObject(pInfo.objNum);
    if (!origPage || origPage.kind !== 'dict') throw new Error(`PDF file is corrupted or truncated: page ${pInfo.number}.`);
    const pageObjNum = nextNum++;
    const slot = objects.length;
    objects.push({ num: pageObjNum, val: null });

    const seenKeys = new Set();
    const newDict = [];
    for (const e of origPage.dict) {
      if (e.key === 'Parent') {
        newDict.push({ key: 'Parent', val: { kind: 'ref', objNum: 2, gen: 0 } });
        seenKeys.add('Parent');
      } else if (e.key === 'StructParents' || e.key === 'B') {
        // Drop global structure back-references.
      } else if (opts.stripMetadata && (e.key === 'Metadata' || e.key === 'PieceInfo' || e.key === 'Thumb')) {
        strippedMetadata = true;
      } else {
        newDict.push({ key: e.key, val: copyValue(e.val, 1) });
        seenKeys.add(e.key);
      }
    }
    if (!seenKeys.has('Parent')) newDict.push({ key: 'Parent', val: { kind: 'ref', objNum: 2, gen: 0 } });
    for (const inhKey of ['MediaBox', 'CropBox', 'Resources', 'Rotate']) {
      if (!seenKeys.has(inhKey) && pInfo.inherited && pInfo.inherited[inhKey] !== undefined) {
        newDict.push({ key: inhKey, val: copyValue(pInfo.inherited[inhKey], 1) });
      }
    }
    objects[slot].val = { kind: 'dict', dict: newDict };
    pageRefs.push({ kind: 'ref', objNum: pageObjNum, gen: 0 });
  }

  objects[0] = {
    num: 1,
    val: {
      kind: 'dict',
      dict: [
        { key: 'Type', val: { kind: 'name', name: 'Catalog' } },
        { key: 'Pages', val: { kind: 'ref', objNum: 2, gen: 0 } },
      ],
    },
  };
  objects[1] = {
    num: 2,
    val: {
      kind: 'dict',
      dict: [
        { key: 'Type', val: { kind: 'name', name: 'Pages' } },
        { key: 'Kids', val: { kind: 'array', array: pageRefs } },
        { key: 'Count', val: { kind: 'int', int: pageRefs.length } },
      ],
    },
  };

  return { objects, origObjs, strippedMetadata };
}

export function compressPDF(data, opts = {}) {
  presetConfig(opts.preset || 'balanced');
  const doc = parsePDF(data);
  const stripMetadata = opts.stripMetadata !== false;
  const { objects, origObjs, strippedMetadata } = buildCompressedStructure(doc, { stripMetadata });
  const outBytes = serializePDFObjects(objects);
  const savedBytes = data.length - outBytes.length;
  const savedPercent = data.length > 0 ? round2((savedBytes / data.length) * 100) : 0;
  return {
    bytes: outBytes,
    originalSize: data.length,
    compressedSize: outBytes.length,
    savedBytes,
    savedPercent,
    pageCount: doc.pages.length,
    originalObjects: origObjs,
    outputObjects: objects.length,
    removedObjects: Math.max(0, origObjs - objects.length),
    strippedMetadata,
    compressedStreams: 0,
    recompressedImages: 0,
  };
}

// --- Store ZIP Builder (for Tab 2 batch image download) ----------------------

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = i;
    for (let k = 0; k < 8; k++) c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1);
    table[i] = c >>> 0;
  }
  return table;
})();

function crc32(bytes) {
  let c = 0xFFFFFFFF;
  for (let i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xFF] ^ (c >>> 8);
  return (c ^ 0xFFFFFFFF) >>> 0;
}

export function buildZip(entries) {
  if (!entries || entries.length === 0) throw new Error('at least one ZIP entry is required');
  const dosTime = 0;
  const dosDate = (0 << 9) | (1 << 5) | 1;
  const recs = entries.map((e) => ({
    nameBytes: asciiEncoder.encode(e.name),
    crc: crc32(e.data),
    data: e.data,
  }));
  let localLen = 0;
  let cdLen = 0;
  for (const r of recs) {
    localLen += 30 + r.nameBytes.length + r.data.length;
    cdLen += 46 + r.nameBytes.length;
  }
  const out = new Uint8Array(localLen + cdLen + 22);
  const view = new DataView(out.buffer);
  let pos = 0;
  const offsets = [];
  for (const r of recs) {
    offsets.push(pos);
    view.setUint32(pos, 0x04034b50, true);
    view.setUint16(pos + 4, 20, true);
    view.setUint16(pos + 6, 0x0800, true);
    view.setUint16(pos + 8, 0, true);
    view.setUint16(pos + 10, dosTime, true);
    view.setUint16(pos + 12, dosDate, true);
    view.setUint32(pos + 14, r.crc, true);
    view.setUint32(pos + 18, r.data.length, true);
    view.setUint32(pos + 22, r.data.length, true);
    view.setUint16(pos + 26, r.nameBytes.length, true);
    pos += 30;
    out.set(r.nameBytes, pos);
    pos += r.nameBytes.length;
    out.set(r.data, pos);
    pos += r.data.length;
  }
  const cdOff = pos;
  for (let i = 0; i < recs.length; i++) {
    const r = recs[i];
    view.setUint32(pos, 0x02014b50, true);
    view.setUint16(pos + 4, 20, true);
    view.setUint16(pos + 6, 20, true);
    view.setUint16(pos + 8, 0x0800, true);
    view.setUint16(pos + 10, 0, true);
    view.setUint16(pos + 12, dosTime, true);
    view.setUint16(pos + 14, dosDate, true);
    view.setUint32(pos + 16, r.crc, true);
    view.setUint32(pos + 20, r.data.length, true);
    view.setUint32(pos + 24, r.data.length, true);
    view.setUint16(pos + 28, r.nameBytes.length, true);
    view.setUint32(pos + 42, offsets[i], true);
    pos += 46;
    out.set(r.nameBytes, pos);
    pos += r.nameBytes.length;
  }
  view.setUint32(pos, 0x06054b50, true);
  view.setUint16(pos + 8, recs.length, true);
  view.setUint16(pos + 10, recs.length, true);
  view.setUint32(pos + 12, pos - cdOff, true);
  view.setUint32(pos + 16, cdOff, true);
  return out;
}

// --- Browser Canvas2D Helpers (Images -> PDF, PDF -> Images, Compressor) -----

function loadImageElement(bytes, mime) {
  return new Promise((resolve, reject) => {
    const blob = new Blob([bytes], { type: mime });
    const url = URL.createObjectURL(blob);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(url);
      if (!img.naturalWidth || !img.naturalHeight) {
        reject(new Error('Image has zero dimensions.'));
        return;
      }
      resolve(img);
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error('Could not decode image file.'));
    };
    img.src = url;
  });
}

function canvasToBytes(canvas, mime, quality) {
  return new Promise((resolve, reject) => {
    canvas.toBlob(async (blob) => {
      if (!blob) {
        reject(new Error(`Browser could not encode ${mime}.`));
        return;
      }
      resolve(new Uint8Array(await blob.arrayBuffer()));
    }, mime, quality);
  });
}

function decodePDFStringToken(tok) {
  if (!tok) return '';
  if (tok.startsWith('(') && tok.endsWith(')')) {
    const body = tok.slice(1, -1);
    let out = '';
    for (let i = 0; i < body.length; i++) {
      const ch = body[i];
      if (ch === '\\' && i + 1 < body.length) {
        const nxt = body[++i];
        if (nxt === 'n') out += '\n';
        else if (nxt === 'r') out += '\r';
        else if (nxt === 't') out += '\t';
        else if (nxt >= '0' && nxt <= '7') {
          let oct = nxt;
          for (let k = 0; k < 2 && i + 1 < body.length && body[i + 1] >= '0' && body[i + 1] <= '7'; k++) {
            oct += body[++i];
          }
          out += String.fromCharCode(parseInt(oct, 8) & 0xFF);
        } else {
          out += nxt;
        }
      } else {
        out += ch;
      }
    }
    return out;
  }
  if (tok.startsWith('<') && tok.endsWith('>')) {
    const hex = tok.slice(1, -1).replace(/\s+/g, '');
    let out = '';
    for (let i = 0; i < hex.length; i += 2) {
      out += String.fromCharCode(parseInt(hex.slice(i, i + 2).padEnd(2, '0'), 16) || 0);
    }
    return out;
  }
  return '';
}

function decodeTJArray(tok) {
  if (!tok || !tok.startsWith('[') || !tok.endsWith(']')) return '';
  let out = '';
  let i = 1;
  const end = tok.length - 1;
  while (i < end) {
    const ch = tok[i];
    if (ch === '(') {
      const start = i++;
      let depth = 1;
      while (i < end && depth > 0) {
        if (tok[i] === '\\' && i + 1 < end) { i += 2; continue; }
        if (tok[i] === '(') depth++;
        else if (tok[i] === ')') depth--;
        i++;
      }
      out += decodePDFStringToken(tok.slice(start, i));
    } else if (ch === '<') {
      const start = i++;
      while (i < end && tok[i] !== '>') i++;
      if (i < end) i++;
      out += decodePDFStringToken(tok.slice(start, i));
    } else {
      i++;
    }
  }
  return out;
}

function rgbCSS(r, g, b) {
  const c = (x) => Math.max(0, Math.min(255, Math.round(x * 255)));
  return `rgb(${c(r)}, ${c(g)}, ${c(b)})`;
}

function cmykToRGB(c, m, y, k) {
  return [(1 - c) * (1 - k), (1 - m) * (1 - k), (1 - y) * (1 - k)];
}

async function decodePDFImageXObjectToCanvas(doc, imgObj) {
  const wv = dictGet(imgObj, 'Width');
  const hv = dictGet(imgObj, 'Height');
  const w = wv?.kind === 'int' ? wv.int : 0;
  const h = hv?.kind === 'int' ? hv.int : 0;
  if (w < 1 || h < 1 || w > MAX_IMAGE_DIM || h > MAX_IMAGE_DIM || w * h > MAX_IMAGE_PIXELS) {
    throw new Error('Image dimensions out of bounds.');
  }
  const filter = firstFilterName(doc, imgObj);
  if (filter === 'DCTDecode') {
    const elImg = await loadImageElement(imgObj.bytes, 'image/jpeg');
    const c = document.createElement('canvas');
    c.width = w;
    c.height = h;
    c.getContext('2d').drawImage(elImg, 0, 0, w, h);
    return c;
  }
  if (filter !== '' && filter !== 'FlateDecode') {
    throw new Error(`Unsupported image filter /${filter}.`);
  }

  const raw = decodeStreamBytes(imgObj, doc);
  const cs = colorSpaceName(doc, imgObj);
  const pixels = w * h;
  const rgba = new Uint8ClampedArray(pixels * 4);
  if (cs === 'DeviceGray') {
    for (let i = 0; i < pixels; i++) {
      const v = raw[i] ?? 0;
      const d = i * 4;
      rgba[d] = v; rgba[d + 1] = v; rgba[d + 2] = v; rgba[d + 3] = 255;
    }
  } else if (cs === 'DeviceCMYK') {
    for (let i = 0; i < pixels; i++) {
      const s = i * 4;
      const k = 1 - (raw[s + 3] ?? 0) / 255;
      const d = i * 4;
      rgba[d] = Math.round((1 - (raw[s] ?? 0) / 255) * k * 255);
      rgba[d + 1] = Math.round((1 - (raw[s + 1] ?? 0) / 255) * k * 255);
      rgba[d + 2] = Math.round((1 - (raw[s + 2] ?? 0) / 255) * k * 255);
      rgba[d + 3] = 255;
    }
  } else {
    // Default DeviceRGB
    for (let i = 0; i < pixels; i++) {
      const s = i * 3;
      const d = i * 4;
      rgba[d] = raw[s] ?? 0;
      rgba[d + 1] = raw[s + 1] ?? 0;
      rgba[d + 2] = raw[s + 2] ?? 0;
      rgba[d + 3] = 255;
    }
  }

  const smaskRef = dictGet(imgObj, 'SMask');
  if (smaskRef) {
    try {
      const smaskObj = doc.resolve(smaskRef);
      if (smaskObj && smaskObj.kind === 'stream') {
        const smRaw = decodeStreamBytes(smaskObj, doc);
        const sw = dictGet(smaskObj, 'Width')?.int || w;
        const sh = dictGet(smaskObj, 'Height')?.int || h;
        if (sw === w && sh === h && smRaw.length >= pixels) {
          for (let i = 0; i < pixels; i++) rgba[i * 4 + 3] = smRaw[i];
        }
      }
    } catch {
      // Ignore unreadable optional alpha mask.
    }
  }

  const c = document.createElement('canvas');
  c.width = w;
  c.height = h;
  const ctx = c.getContext('2d');
  const imgData = ctx.createImageData(w, h);
  imgData.data.set(rgba);
  ctx.putImageData(imgData, 0, 0);
  return c;
}

async function renderPageToCanvas(doc, pInfo, requestedScale) {
  const pageW = pInfo.width > 0 ? pInfo.width : 612;
  const pageH = pInfo.height > 0 ? pInfo.height : 792;
  const rot = pInfo.rotation || 0;
  const swapped = rot === 90 || rot === 270;
  const outPtW = swapped ? pageH : pageW;
  const outPtH = swapped ? pageW : pageH;

  let scale = requestedScale;
  if (outPtW * scale > MAX_RENDER_DIM) scale = MAX_RENDER_DIM / outPtW;
  if (outPtH * scale > MAX_RENDER_DIM) scale = Math.min(scale, MAX_RENDER_DIM / outPtH);
  if (outPtW * outPtH * scale * scale > MAX_RENDER_PIXELS) {
    scale = Math.sqrt(MAX_RENDER_PIXELS / (outPtW * outPtH));
  }
  const pxW = Math.max(1, Math.round(outPtW * scale));
  const pxH = Math.max(1, Math.round(outPtH * scale));

  const canvas = document.createElement('canvas');
  canvas.width = pxW;
  canvas.height = pxH;
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#ffffff';
  ctx.fillRect(0, 0, pxW, pxH);

  // Transform canvas space into PDF page user space (bottom-left origin, Y up).
  ctx.save();
  ctx.scale(scale, scale);
  if (rot === 90) {
    ctx.translate(pageH, 0);
    ctx.rotate(Math.PI / 2);
  } else if (rot === 180) {
    ctx.translate(pageW, pageH);
    ctx.rotate(Math.PI);
  } else if (rot === 270) {
    ctx.translate(0, pageW);
    ctx.rotate(-Math.PI / 2);
  }
  ctx.translate(0, pageH);
  ctx.scale(1, -1);

  const warnings = [];
  const pageObj = doc.getObject(pInfo.objNum);
  const resRef = dictGet(pageObj, 'Resources') ?? pInfo.inherited?.Resources;
  const resources = resRef ? doc.resolve(resRef) : null;
  const imageCache = new Map();

  const resolveFontFamily = (resDict, fontKey) => {
    const fallback = 'sans-serif';
    if (!resDict || resDict.kind !== 'dict') return fallback;
    const fRef = dictGet(resDict, 'Font');
    const fDict = fRef ? doc.resolve(fRef) : null;
    if (!fDict || fDict.kind !== 'dict') return fallback;
    const entry = dictGet(fDict, fontKey);
    const fObj = entry ? doc.resolve(entry) : null;
    if (!fObj || fObj.kind !== 'dict') return fallback;
    const base = dictGet(fObj, 'BaseFont')?.name || '';
    const lower = base.toLowerCase();
    if (lower.includes('courier') || lower.includes('mono')) return 'monospace';
    if (lower.includes('times') || lower.includes('serif')) return 'serif';
    return 'sans-serif';
  };

  const executeStream = async (streamBytes, resDict, formDepth) => {
    if (formDepth > 8) return;
    const ops = parseContentOps(streamBytes);
    const stateStack = [];
    let state = {
      fill: '#000000',
      stroke: '#000000',
      lineWidth: 1,
      fontSize: 12,
      fontFamily: 'sans-serif',
      leading: 0,
    };
    let tm = [1, 0, 0, 1, 0, 0];
    let tlm = [1, 0, 0, 1, 0, 0];
    let inPath = false;

    const nums = (args) => args.map((a) => Number.parseFloat(a)).filter((n) => Number.isFinite(n));
    const applyState = () => {
      ctx.fillStyle = state.fill;
      ctx.strokeStyle = state.stroke;
      ctx.lineWidth = state.lineWidth;
    };
    const drawText = (text) => {
      if (!text) return;
      ctx.save();
      ctx.transform(tm[0], tm[1], tm[2], tm[3], tm[4], tm[5]);
      ctx.scale(1, -1);
      ctx.fillStyle = state.fill;
      ctx.font = `${Math.max(1, state.fontSize)}px ${state.fontFamily}`;
      ctx.textBaseline = 'alphabetic';
      ctx.fillText(text, 0, 0);
      const metrics = ctx.measureText(text);
      ctx.restore();
      tm[4] += metrics.width * tm[0];
    };

    applyState();
    for (const { op, args } of ops) {
      if (op === 'q') {
        ctx.save();
        stateStack.push({ ...state });
      } else if (op === 'Q') {
        ctx.restore();
        if (stateStack.length) state = stateStack.pop();
        applyState();
      } else if (op === 'cm') {
        const n = nums(args);
        if (n.length >= 6) ctx.transform(n[0], n[1], n[2], n[3], n[4], n[5]);
      } else if (op === 'rg') {
        const n = nums(args);
        if (n.length >= 3) { state.fill = rgbCSS(n[0], n[1], n[2]); ctx.fillStyle = state.fill; }
      } else if (op === 'RG') {
        const n = nums(args);
        if (n.length >= 3) { state.stroke = rgbCSS(n[0], n[1], n[2]); ctx.strokeStyle = state.stroke; }
      } else if (op === 'g') {
        const n = nums(args);
        if (n.length >= 1) { state.fill = rgbCSS(n[0], n[0], n[0]); ctx.fillStyle = state.fill; }
      } else if (op === 'G') {
        const n = nums(args);
        if (n.length >= 1) { state.stroke = rgbCSS(n[0], n[0], n[0]); ctx.strokeStyle = state.stroke; }
      } else if (op === 'k') {
        const n = nums(args);
        if (n.length >= 4) { const [r, g, b] = cmykToRGB(n[0], n[1], n[2], n[3]); state.fill = rgbCSS(r, g, b); ctx.fillStyle = state.fill; }
      } else if (op === 'K') {
        const n = nums(args);
        if (n.length >= 4) { const [r, g, b] = cmykToRGB(n[0], n[1], n[2], n[3]); state.stroke = rgbCSS(r, g, b); ctx.strokeStyle = state.stroke; }
      } else if (op === 'w') {
        const n = nums(args);
        if (n.length >= 1) { state.lineWidth = Math.max(0.25, n[0]); ctx.lineWidth = state.lineWidth; }
      } else if (op === 're') {
        const n = nums(args);
        if (n.length >= 4) {
          if (!inPath) { ctx.beginPath(); inPath = true; }
          ctx.rect(n[0], n[1], n[2], n[3]);
        }
      } else if (op === 'm') {
        const n = nums(args);
        if (n.length >= 2) {
          if (!inPath) { ctx.beginPath(); inPath = true; }
          ctx.moveTo(n[0], n[1]);
        }
      } else if (op === 'l') {
        const n = nums(args);
        if (n.length >= 2 && inPath) ctx.lineTo(n[0], n[1]);
      } else if (op === 'c') {
        const n = nums(args);
        if (n.length >= 6 && inPath) ctx.bezierCurveTo(n[0], n[1], n[2], n[3], n[4], n[5]);
      } else if (op === 'h') {
        if (inPath) ctx.closePath();
      } else if (op === 'f' || op === 'F') {
        if (inPath) { ctx.fill(); inPath = false; }
      } else if (op === 'f*') {
        if (inPath) { ctx.fill('evenodd'); inPath = false; }
      } else if (op === 'S') {
        if (inPath) { ctx.stroke(); inPath = false; }
      } else if (op === 's') {
        if (inPath) { ctx.closePath(); ctx.stroke(); inPath = false; }
      } else if (op === 'B' || op === 'B*') {
        if (inPath) { ctx.fill(op === 'B*' ? 'evenodd' : 'nonzero'); ctx.stroke(); inPath = false; }
      } else if (op === 'n') {
        inPath = false;
      } else if (op === 'BT') {
        tm = [1, 0, 0, 1, 0, 0];
        tlm = [1, 0, 0, 1, 0, 0];
      } else if (op === 'Tf') {
        const fKey = (args[0] || '').replace(/^\//, '');
        const sz = Number.parseFloat(args[1]);
        if (Number.isFinite(sz) && sz > 0) state.fontSize = sz;
        state.fontFamily = resolveFontFamily(resDict, fKey);
      } else if (op === 'TL') {
        const n = nums(args);
        if (n.length >= 1) state.leading = n[0];
      } else if (op === 'Td' || op === 'TD') {
        const n = nums(args);
        if (n.length >= 2) {
          if (op === 'TD') state.leading = -n[1];
          tlm = [tlm[0], tlm[1], tlm[2], tlm[3], tlm[4] + n[0] * tlm[0] + n[1] * tlm[2], tlm[5] + n[0] * tlm[1] + n[1] * tlm[3]];
          tm = [...tlm];
        }
      } else if (op === 'Tm') {
        const n = nums(args);
        if (n.length >= 6) {
          tm = [n[0], n[1], n[2], n[3], n[4], n[5]];
          tlm = [...tm];
        }
      } else if (op === 'T*') {
        tlm = [tlm[0], tlm[1], tlm[2], tlm[3], tlm[4] - state.leading * tlm[2], tlm[5] - state.leading * tlm[3]];
        tm = [...tlm];
      } else if (op === 'Tj') {
        drawText(decodePDFStringToken(args[0]));
      } else if (op === 'TJ') {
        drawText(decodeTJArray(args[0]));
      } else if (op === "'" || op === '"') {
        tlm = [tlm[0], tlm[1], tlm[2], tlm[3], tlm[4] - state.leading * tlm[2], tlm[5] - state.leading * tlm[3]];
        tm = [...tlm];
        drawText(decodePDFStringToken(args[args.length - 1]));
      } else if (op === 'Do') {
        const name = (args[0] || '').replace(/^\//, '');
        if (!name || !resDict || resDict.kind !== 'dict') continue;
        const xoRef = dictGet(resDict, 'XObject');
        const xoDict = xoRef ? doc.resolve(xoRef) : null;
        if (!xoDict || xoDict.kind !== 'dict') continue;
        const entryRef = dictGet(xoDict, name);
        if (!entryRef) continue;
        const xoObj = doc.resolve(entryRef);
        if (!xoObj || xoObj.kind !== 'stream') continue;
        const sub = dictGet(xoObj, 'Subtype')?.name;
        if (sub === 'Image') {
          const cacheKey = entryRef.kind === 'ref' ? entryRef.objNum : name;
          let imgCanvas = imageCache.get(cacheKey);
          if (!imgCanvas) {
            try {
              imgCanvas = await decodePDFImageXObjectToCanvas(doc, xoObj);
              imageCache.set(cacheKey, imgCanvas);
            } catch (err) {
              warnings.push(`Page ${pInfo.number} image /${name}: ${err.message}`);
              continue;
            }
          }
          // PDF draws images in the unit square [0,0]..[1,1] with bottom-up Y.
          ctx.save();
          ctx.translate(0, 1);
          ctx.scale(1, -1);
          ctx.drawImage(imgCanvas, 0, 0, 1, 1);
          ctx.restore();
        } else if (sub === 'Form') {
          try {
            const formBytes = decodeStreamBytes(xoObj, doc);
            const formRes = dictGet(xoObj, 'Resources') ? doc.resolve(dictGet(xoObj, 'Resources')) : resDict;
            ctx.save();
            const mat = dictGet(xoObj, 'Matrix');
            if (mat && mat.kind === 'array' && mat.array.length === 6) {
              const m = mat.array.map((x) => valFloat(doc.resolve(x)) ?? 0);
              ctx.transform(m[0], m[1], m[2], m[3], m[4], m[5]);
            }
            await executeStream(formBytes, formRes, formDepth + 1);
            ctx.restore();
          } catch (err) {
            warnings.push(`Page ${pInfo.number} form /${name}: ${err.message}`);
          }
        }
      }
    }
  };

  const cRef = dictGet(pageObj, 'Contents');
  if (cRef) {
    const { bytes: rawStream, warning } = collectContentStreamBytes(doc, cRef);
    if (warning) warnings.push(`Page ${pInfo.number}: ${warning}`);
    await executeStream(rawStream, resources, 0);
  }
  ctx.restore();
  return { canvas, width: pxW, height: pxH, warnings };
}

async function compressPDFAsync(data, opts = {}) {
  const params = presetConfig(opts.preset || 'balanced');
  const doc = parsePDF(data);
  const stripMetadata = opts.stripMetadata !== false;
  const recompressImages = opts.recompressImages !== false;
  const { objects, origObjs, strippedMetadata } = buildCompressedStructure(doc, { stripMetadata });

  let compressedStreams = 0;
  let recompressedImages = 0;

  for (const obj of objects) {
    if (!obj || !obj.val || obj.val.kind !== 'stream') continue;
    const stm = obj.val;
    const sub = dictGet(stm, 'Subtype');
    const isImage = sub && sub.kind === 'name' && sub.name === 'Image';

    if (isImage && recompressImages) {
      if (dictGet(stm, 'SMask') || dictGet(stm, 'Mask') || dictGet(stm, 'ImageMask')?.bool) continue;
      const filter = firstFilterName(doc, stm);
      if (filter !== 'DCTDecode' && filter !== 'FlateDecode' && filter !== '') continue;
      try {
        const srcCanvas = await decodePDFImageXObjectToCanvas(doc, stm);
        let targetW = srcCanvas.width;
        let targetH = srcCanvas.height;
        if (params.maxEdgePx > 0 && (targetW > params.maxEdgePx || targetH > params.maxEdgePx)) {
          const scale = Math.min(params.maxEdgePx / targetW, params.maxEdgePx / targetH);
          targetW = Math.max(1, Math.round(targetW * scale));
          targetH = Math.max(1, Math.round(targetH * scale));
        }
        const outCanvas = document.createElement('canvas');
        outCanvas.width = targetW;
        outCanvas.height = targetH;
        const ctx = outCanvas.getContext('2d');
        ctx.fillStyle = '#ffffff';
        ctx.fillRect(0, 0, targetW, targetH);
        ctx.imageSmoothingEnabled = true;
        ctx.imageSmoothingQuality = 'high';
        ctx.drawImage(srcCanvas, 0, 0, targetW, targetH);

        const newBytes = await canvasToBytes(outCanvas, 'image/jpeg', params.quality / 100);
        if (newBytes.length < stm.bytes.length) {
          obj.val = {
            kind: 'stream',
            dict: [
              { key: 'Type', val: { kind: 'name', name: 'XObject' } },
              { key: 'Subtype', val: { kind: 'name', name: 'Image' } },
              { key: 'Width', val: { kind: 'int', int: targetW } },
              { key: 'Height', val: { kind: 'int', int: targetH } },
              { key: 'ColorSpace', val: { kind: 'name', name: 'DeviceRGB' } },
              { key: 'BitsPerComponent', val: { kind: 'int', int: 8 } },
              { key: 'Filter', val: { kind: 'name', name: 'DCTDecode' } },
              { key: 'Length', val: { kind: 'int', int: newBytes.length } },
            ],
            bytes: newBytes,
          };
          recompressedImages++;
        }
      } catch {
        // Keep original image stream untouched if decoding fails.
      }
      continue;
    }

    if (!isImage && !dictGet(stm, 'Filter') && stm.bytes.length >= 64) {
      const zBytes = await compressZlibAsync(stm.bytes);
      if (zBytes.length + 24 < stm.bytes.length) {
        const nextDict = stm.dict.map((e) => (e.key === 'Length'
          ? { key: 'Length', val: { kind: 'int', int: zBytes.length } }
          : e));
        nextDict.push({ key: 'Filter', val: { kind: 'name', name: 'FlateDecode' } });
        obj.val = { kind: 'stream', dict: nextDict, bytes: zBytes };
        compressedStreams++;
      }
    }
  }

  const outBytes = serializePDFObjects(objects);
  const savedBytes = data.length - outBytes.length;
  const savedPercent = data.length > 0 ? round2((savedBytes / data.length) * 100) : 0;
  return {
    bytes: outBytes,
    originalSize: data.length,
    compressedSize: outBytes.length,
    savedBytes,
    savedPercent,
    pageCount: doc.pages.length,
    originalObjects: origObjs,
    outputObjects: objects.length,
    removedObjects: Math.max(0, origObjs - objects.length),
    strippedMetadata,
    compressedStreams,
    recompressedImages,
  };
}

// --- Browser UI Initialization -----------------------------------------------

function sniffImgFormat(bytes) {
  if (bytes.length >= 8 && bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4E && bytes[3] === 0x47) return 'png';
  if (bytes.length >= 3 && bytes[0] === 0xFF && bytes[1] === 0xD8 && bytes[2] === 0xFF) return 'jpeg';
  if (bytes.length >= 12 && bytes[0] === 0x52 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x46
    && bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50) return 'webp';
  return '';
}

function baseStem(filename, fallback) {
  const clean = String(filename || '').replace(/\.pdf$/i, '').trim();
  return clean || fallback;
}

export function init(lu) {
  const { $, el, formatBytes, setStatus, errorText, triggerDownload, bindDropzone, bindTabs, readFile, busy } = lu;

  bindTabs($('.tab-group'));

  // ================= TAB 1: Images -> PDF =================
  const i2pDrop = $('#pdfc-i2p-drop');
  const i2pInput = $('#pdfc-i2p-files');
  const i2pSection = $('#pdfc-i2p-section');
  const i2pSummary = $('#pdfc-i2p-summary');
  const i2pList = $('#pdfc-i2p-list');
  const i2pBuildBtn = $('#pdfc-i2p-build');
  const i2pClearBtn = $('#pdfc-i2p-clear');
  const i2pStatus = $('#pdfc-i2p-status');
  const pageSizeSel = $('#pdfc-page-size');
  const orientSel = $('#pdfc-orientation');
  const marginSel = $('#pdfc-margin');

  let imageItems = [];
  let nextImgId = 1;

  function renderImageList() {
    const has = imageItems.length > 0;
    i2pSection.hidden = !has;
    i2pBuildBtn.disabled = !has;
    if (!has) {
      i2pList.replaceChildren();
      return;
    }
    const totalBytes = imageItems.reduce((s, it) => s + it.bytes.length, 0);
    i2pSummary.textContent = `${imageItems.length} ${imageItems.length === 1 ? 'image' : 'images'} · ${formatBytes(totalBytes)}`;

    const rows = imageItems.map((item, idx) => el('li', { class: 'pdf-file-row' },
      el('div', { class: 'pdf-file-info' },
        el('span', { class: 'pdf-file-order mono', text: `${idx + 1}.` }),
        el('span', { class: 'pdf-file-name', text: item.name }),
        el('span', { class: 'pdf-file-meta mono', text: `${item.format.toUpperCase()} · ${item.width}x${item.height} · ${formatBytes(item.bytes.length)}` }),
      ),
      el('div', { class: 'pdf-file-actions' },
        el('button', {
          type: 'button',
          class: 'btn btn-secondary pdf-mini-btn',
          text: 'Up',
          disabled: idx === 0,
          'aria-label': `Move ${item.name} up`,
          on: {
            click: () => {
              if (idx === 0) return;
              [imageItems[idx - 1], imageItems[idx]] = [imageItems[idx], imageItems[idx - 1]];
              renderImageList();
            },
          },
        }),
        el('button', {
          type: 'button',
          class: 'btn btn-secondary pdf-mini-btn',
          text: 'Down',
          disabled: idx === imageItems.length - 1,
          'aria-label': `Move ${item.name} down`,
          on: {
            click: () => {
              if (idx >= imageItems.length - 1) return;
              [imageItems[idx], imageItems[idx + 1]] = [imageItems[idx + 1], imageItems[idx]];
              renderImageList();
            },
          },
        }),
        el('button', {
          type: 'button',
          class: 'btn btn-quiet pdf-mini-btn',
          text: 'Remove',
          'aria-label': `Remove ${item.name}`,
          on: {
            click: () => {
              imageItems = imageItems.filter((other) => other.id !== item.id);
              renderImageList();
              if (imageItems.length === 0) setStatus(i2pStatus, '', 'info');
            },
          },
        }),
      ),
    ));
    i2pList.replaceChildren(...rows);
  }

  bindDropzone(i2pDrop, i2pInput, async (files) => {
    let added = 0;
    let firstErr = '';
    for (const file of files) {
      if (imageItems.length >= MAX_IMAGES) {
        firstErr = `Maximum of ${MAX_IMAGES} images per PDF reached.`;
        break;
      }
      try {
        const bytes = await readFile(file, 64 * 1024 * 1024);
        const fmt = sniffImgFormat(bytes);
        if (!fmt) {
          if (!firstErr) firstErr = `${file.name}: only PNG, JPEG, and WebP images are supported.`;
          continue;
        }
        const mime = fmt === 'png' ? 'image/png' : fmt === 'jpeg' ? 'image/jpeg' : 'image/webp';
        const imgEl = await loadImageElement(bytes, mime);
        if (imgEl.naturalWidth > MAX_IMAGE_DIM || imgEl.naturalHeight > MAX_IMAGE_DIM || imgEl.naturalWidth * imgEl.naturalHeight > MAX_IMAGE_PIXELS) {
          if (!firstErr) firstErr = `${file.name}: image dimensions exceed tool limits.`;
          continue;
        }
        imageItems.push({
          id: nextImgId++,
          name: file.name,
          format: fmt,
          bytes,
          imgEl,
          width: imgEl.naturalWidth,
          height: imgEl.naturalHeight,
        });
        added++;
      } catch (err) {
        if (!firstErr) firstErr = `${file.name}: ${errorText(err)}`;
      }
    }
    renderImageList();
    if (firstErr) {
      setStatus(i2pStatus, firstErr, 'error');
    } else if (added > 0) {
      setStatus(i2pStatus, `Added ${added} ${added === 1 ? 'image' : 'images'}. Ready to build PDF.`, 'ok');
    }
  });

  i2pBuildBtn.addEventListener('click', async () => {
    if (imageItems.length === 0) return;
    await busy([i2pBuildBtn, i2pClearBtn], async () => {
      try {
        setStatus(i2pStatus, `Building ${imageItems.length}-page PDF...`, 'info');
        const prepared = [];
        for (const item of imageItems) {
          if (item.format === 'jpeg') {
            const info = parseJPEGInfo(item.bytes);
            prepared.push({ kind: 'jpeg', width: info.width, height: info.height, components: info.components, bytes: item.bytes });
          } else {
            // PNG or WebP: render to Canvas2D -> extract RGB + optional alpha -> FlateDecode.
            const c = document.createElement('canvas');
            c.width = item.width;
            c.height = item.height;
            const ctx = c.getContext('2d');
            ctx.drawImage(item.imgEl, 0, 0);
            const rgba = ctx.getImageData(0, 0, item.width, item.height).data;
            const pixels = item.width * item.height;
            const rgb = new Uint8Array(pixels * 3);
            const alpha = new Uint8Array(pixels);
            let hasAlpha = false;
            for (let i = 0; i < pixels; i++) {
              const s = i * 4;
              const d = i * 3;
              rgb[d] = rgba[s];
              rgb[d + 1] = rgba[s + 1];
              rgb[d + 2] = rgba[s + 2];
              const a = rgba[s + 3];
              alpha[i] = a;
              if (a !== 255) hasAlpha = true;
            }
            const zRGB = await compressZlibAsync(rgb);
            const zAlpha = hasAlpha ? await compressZlibAsync(alpha) : null;
            prepared.push({ kind: 'flate', width: item.width, height: item.height, zRGB, hasAlpha, zAlpha });
          }
        }
        const pdfBytes = buildImagesPDFCore(prepared, {
          pageSize: pageSizeSel.value,
          orientation: orientSel.value,
          margin: marginSel.value,
        });
        triggerDownload('images.pdf', pdfBytes, 'application/pdf');
        setStatus(i2pStatus, `Built images.pdf (${imageItems.length} ${imageItems.length === 1 ? 'page' : 'pages'}, ${formatBytes(pdfBytes.length)}).`, 'ok');
      } catch (err) {
        setStatus(i2pStatus, errorText(err), 'error');
      }
    });
  });

  i2pClearBtn.addEventListener('click', () => {
    imageItems = [];
    renderImageList();
    setStatus(i2pStatus, '', 'info');
  });

  // ================= TAB 2: PDF -> Images =================
  const p2iDrop = $('#pdfc-p2i-drop');
  const p2iInput = $('#pdfc-p2i-file');
  const p2iControls = $('#pdfc-p2i-controls');
  const p2iMeta = $('#pdfc-p2i-meta');
  const p2iRenderBtn = $('#pdfc-p2i-render');
  const p2iZipBtn = $('#pdfc-p2i-zip');
  const p2iClearBtn = $('#pdfc-p2i-clear');
  const p2iWarn = $('#pdfc-p2i-warn');
  const p2iWarnList = $('#pdfc-p2i-warn-list');
  const p2iGrid = $('#pdfc-p2i-grid');
  const p2iStatus = $('#pdfc-p2i-status');
  const p2iFormatSel = $('#pdfc-p2i-format');
  const p2iScaleSel = $('#pdfc-p2i-scale');
  const p2iRangeInput = $('#pdfc-p2i-range');

  let loadedP2I = null;
  let renderedPages = [];
  let thumbURLs = [];

  function revokeThumbs() {
    for (const u of thumbURLs) URL.revokeObjectURL(u);
    thumbURLs = [];
  }

  function clearP2IResults() {
    revokeThumbs();
    renderedPages = [];
    p2iGrid.replaceChildren();
    p2iGrid.hidden = true;
    p2iWarn.hidden = true;
    p2iWarnList.replaceChildren();
    p2iZipBtn.disabled = true;
  }

  bindDropzone(p2iDrop, p2iInput, async (files) => {
    const file = files[0];
    if (!file) return;
    clearP2IResults();
    try {
      const bytes = await readFile(file, MAX_PDF_BYTES);
      const doc = parsePDF(bytes);
      loadedP2I = { name: file.name, bytes, doc };
      p2iMeta.textContent = `${file.name} · PDF ${doc.version} · ${doc.pages.length} ${doc.pages.length === 1 ? 'page' : 'pages'} · ${formatBytes(bytes.length)}`;
      p2iControls.hidden = false;
      p2iRangeInput.value = 'all';
      setStatus(p2iStatus, `Loaded ${file.name} (${doc.pages.length} ${doc.pages.length === 1 ? 'page' : 'pages'}). Click Render pages to export.`, 'ok');
    } catch (err) {
      loadedP2I = null;
      p2iControls.hidden = true;
      setStatus(p2iStatus, `${file.name}: ${errorText(err)}`, 'error');
    }
  });

  p2iRenderBtn.addEventListener('click', async () => {
    if (!loadedP2I) return;
    clearP2IResults();
    const fmt = p2iFormatSel.value;
    const mime = fmt === 'png' ? 'image/png' : fmt === 'jpeg' ? 'image/jpeg' : 'image/webp';
    const ext = fmt === 'jpeg' ? 'jpg' : fmt;
    const scale = Math.max(1, Math.min(3, Number.parseInt(p2iScaleSel.value, 10) || 2));

    let pageNums;
    try {
      pageNums = parsePageRanges(p2iRangeInput.value, loadedP2I.doc.pages.length).pages;
    } catch (err) {
      setStatus(p2iStatus, errorText(err), 'error');
      return;
    }

    p2iZipBtn.disabled = true;
    await busy([p2iRenderBtn, p2iClearBtn], async () => {
      try {
        setStatus(p2iStatus, `Rendering ${pageNums.length} ${pageNums.length === 1 ? 'page' : 'pages'}...`, 'info');
        const insp = inspectPDFPages(loadedP2I.bytes, p2iRangeInput.value);
        const allWarnings = new Set(insp.warnings || []);
        const stem = baseStem(loadedP2I.name, 'page');
        const cards = [];

        for (const pn of pageNums) {
          const pInfo = loadedP2I.doc.pages[pn - 1];
          const res = await renderPageToCanvas(loadedP2I.doc, pInfo, scale);
          for (const w of res.warnings) allWarnings.add(w);
          const outBytes = await canvasToBytes(res.canvas, mime, fmt === 'png' ? undefined : 0.9);
          const outName = `${stem}-page-${pn}.${ext}`;
          renderedPages.push({ page: pn, name: outName, bytes: outBytes, mime, width: res.width, height: res.height });

          const url = URL.createObjectURL(new Blob([outBytes], { type: mime }));
          thumbURLs.push(url);
          cards.push(el('figure', { class: 'pdfc-thumb-card' },
            el('div', { class: 'pdfc-thumb-frame' },
              el('img', { src: url, alt: `Rendered page ${pn}`, class: 'pdfc-thumb-img' }),
            ),
            el('figcaption', { class: 'pdfc-thumb-foot' },
              el('div', { class: 'pdfc-thumb-meta' },
                el('span', { class: 'pdf-page-num', text: `Page ${pn}` }),
                el('span', { class: 'pdf-file-meta mono', text: `${res.width}x${res.height} · ${formatBytes(outBytes.length)}` }),
              ),
              el('button', {
                type: 'button',
                class: 'btn btn-secondary pdf-mini-btn',
                text: 'Download',
                'aria-label': `Download ${outName}`,
                on: { click: () => triggerDownload(outName, outBytes, mime) },
              }),
            ),
          ));
        }

        p2iGrid.replaceChildren(...cards);
        p2iGrid.hidden = cards.length === 0;
        p2iZipBtn.disabled = renderedPages.length === 0;

        if (allWarnings.size > 0) {
          p2iWarnList.replaceChildren(...Array.from(allWarnings).map((w) => el('li', { class: 'uc-warning-item', text: w })));
          p2iWarn.hidden = false;
        }
        setStatus(p2iStatus, `Rendered ${renderedPages.length} ${renderedPages.length === 1 ? 'page' : 'pages'} as ${fmt.toUpperCase()} at ${scale * 72} DPI.`, 'ok');
      } catch (err) {
        setStatus(p2iStatus, errorText(err), 'error');
      }
    });
  });

  p2iZipBtn.addEventListener('click', () => {
    if (renderedPages.length === 0) return;
    try {
      const zipBytes = buildZip(renderedPages.map((p) => ({ name: p.name, data: p.bytes })));
      const stem = baseStem(loadedP2I?.name, 'pdf');
      triggerDownload(`${stem}-pages.zip`, zipBytes, 'application/zip');
      setStatus(p2iStatus, `Downloaded ${stem}-pages.zip (${renderedPages.length} images, ${formatBytes(zipBytes.length)}).`, 'ok');
    } catch (err) {
      setStatus(p2iStatus, errorText(err), 'error');
    }
  });

  p2iClearBtn.addEventListener('click', () => {
    loadedP2I = null;
    p2iControls.hidden = true;
    clearP2IResults();
    setStatus(p2iStatus, '', 'info');
  });

  // ================= TAB 3: PDF Compressor =================
  const cmpDrop = $('#pdfc-cmp-drop');
  const cmpInput = $('#pdfc-cmp-file');
  const cmpControls = $('#pdfc-cmp-controls');
  const cmpMeta = $('#pdfc-cmp-meta');
  const cmpRunBtn = $('#pdfc-cmp-run');
  const cmpDownloadBtn = $('#pdfc-cmp-download');
  const cmpClearBtn = $('#pdfc-cmp-clear');
  const cmpResultBox = $('#pdfc-cmp-result');
  const cmpStats = $('#pdfc-cmp-stats');
  const cmpStatus = $('#pdfc-cmp-status');
  const cmpPresetSel = $('#pdfc-cmp-preset');
  const cmpStripBox = $('#pdfc-cmp-strip');
  const cmpImagesBox = $('#pdfc-cmp-images');

  let loadedCmp = null;
  let lastCompressed = null;

  bindDropzone(cmpDrop, cmpInput, async (files) => {
    const file = files[0];
    if (!file) return;
    lastCompressed = null;
    cmpDownloadBtn.disabled = true;
    cmpResultBox.hidden = true;
    try {
      const bytes = await readFile(file, MAX_PDF_BYTES);
      const doc = parsePDF(bytes);
      loadedCmp = { name: file.name, bytes, doc };
      cmpMeta.textContent = `${file.name} · PDF ${doc.version} · ${doc.pages.length} ${doc.pages.length === 1 ? 'page' : 'pages'} · ${formatBytes(bytes.length)}`;
      cmpControls.hidden = false;
      setStatus(cmpStatus, `Loaded ${file.name} (${formatBytes(bytes.length)}). Choose a preset and click Compress PDF.`, 'ok');
    } catch (err) {
      loadedCmp = null;
      cmpControls.hidden = true;
      setStatus(cmpStatus, `${file.name}: ${errorText(err)}`, 'error');
    }
  });

  cmpRunBtn.addEventListener('click', async () => {
    if (!loadedCmp) return;
    cmpDownloadBtn.disabled = true;
    await busy([cmpRunBtn, cmpClearBtn], async () => {
      try {
        setStatus(cmpStatus, 'Compressing PDF...', 'info');
        const res = await compressPDFAsync(loadedCmp.bytes, {
          preset: cmpPresetSel.value,
          stripMetadata: cmpStripBox.checked,
          recompressImages: cmpImagesBox.checked,
        });
        lastCompressed = res;
        cmpDownloadBtn.disabled = false;

        const savedLabel = res.savedBytes >= 0
          ? `${formatBytes(res.savedBytes)} (${res.savedPercent.toFixed(1)}%)`
          : `0 B (already compact)`;
        const statRow = (label, value) => el('div', {},
          el('dt', { text: label }),
          el('dd', { class: 'mono', text: value }),
        );
        cmpStats.replaceChildren(
          statRow('Before', `${formatBytes(res.originalSize)} (${res.originalSize.toLocaleString()} B)`),
          statRow('After', `${formatBytes(res.compressedSize)} (${res.compressedSize.toLocaleString()} B)`),
          statRow('Saved', savedLabel),
          statRow('Objects', `${res.originalObjects} -> ${res.outputObjects} (${res.removedObjects} dropped)`),
          statRow('Streams / Images', `${res.compressedStreams} streams deflated · ${res.recompressedImages} images recompressed`),
          statRow('Metadata', res.strippedMetadata ? 'Stripped (/Info & XMP)' : 'None found / kept'),
        );
        cmpResultBox.hidden = false;
        setStatus(cmpStatus, `Compressed ${loadedCmp.name}: ${formatBytes(res.originalSize)} -> ${formatBytes(res.compressedSize)} (${res.savedPercent.toFixed(1)}% saved).`, 'ok');
      } catch (err) {
        setStatus(cmpStatus, errorText(err), 'error');
      }
    });
  });

  cmpDownloadBtn.addEventListener('click', () => {
    if (!lastCompressed || !loadedCmp) return;
    const stem = baseStem(loadedCmp.name, 'document');
    triggerDownload(`${stem}-compressed.pdf`, lastCompressed.bytes, 'application/pdf');
  });

  cmpClearBtn.addEventListener('click', () => {
    loadedCmp = null;
    lastCompressed = null;
    cmpControls.hidden = true;
    cmpResultBox.hidden = true;
    cmpDownloadBtn.disabled = true;
    setStatus(cmpStatus, '', 'info');
  });
}
