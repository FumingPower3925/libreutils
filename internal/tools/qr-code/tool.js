// QR Code Generator & Reader: zero-dependency pure-JS twin of pkg/tools/qrcode.
// Full ISO/IEC 18004 encoder (versions 1-40, EC L/M/Q/H, Byte mode UTF-8,
// Reed-Solomon GF(256), optimal 8-mask penalty evaluation) plus finder-pattern
// and Reed-Solomon QR image decoder with optional BarcodeDetector acceleration.

const SVG_NS = 'http://www.w3.org/2000/svg';
const MAX_IMAGE_BYTES = 25 * 1024 * 1024;

const LEVEL_INDEX = { L: 0, M: 1, Q: 2, H: 3 };
const INDEX_LEVEL = ['L', 'M', 'Q', 'H'];
const FORMAT_BITS = [1, 0, 3, 2];

const EC_CODEWORDS_PER_BLOCK = [
  [0, 7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28, 28, 28, 30, 30, 26, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30],
  [0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26, 26, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28, 28],
  [0, 13, 22, 18, 26, 18, 24, 18, 22, 20, 24, 28, 26, 24, 20, 30, 24, 28, 28, 26, 30, 28, 30, 30, 30, 30, 28, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30],
  [0, 17, 28, 22, 16, 22, 28, 26, 26, 24, 28, 24, 28, 22, 24, 24, 30, 28, 28, 26, 28, 30, 24, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30],
];

const NUM_EC_BLOCKS = [
  [0, 1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8, 8, 9, 9, 10, 12, 12, 12, 13, 14, 15, 16, 17, 18, 19, 19, 20, 21, 22, 24, 25],
  [0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49],
  [0, 1, 1, 2, 2, 4, 4, 6, 6, 8, 8, 8, 10, 12, 16, 12, 17, 16, 18, 21, 20, 23, 23, 25, 27, 29, 34, 34, 35, 38, 40, 43, 45, 48, 51, 53, 56, 59, 62, 65, 68],
  [0, 1, 1, 2, 4, 4, 4, 5, 6, 8, 8, 11, 11, 16, 16, 18, 16, 19, 21, 25, 25, 25, 34, 30, 32, 35, 37, 40, 42, 45, 48, 51, 54, 57, 60, 63, 66, 70, 74, 77, 81],
];

const GF_EXP = new Uint8Array(512);
const GF_LOG = new Uint8Array(256);
{
  let x = 1;
  for (let i = 0; i < 255; i++) {
    GF_EXP[i] = x;
    GF_LOG[x] = i;
    x <<= 1;
    if (x & 0x100) x ^= 0x11D;
  }
  for (let i = 255; i < 512; i++) GF_EXP[i] = GF_EXP[i - 255];
}

function gfMul(a, b) {
  if (a === 0 || b === 0) return 0;
  return GF_EXP[GF_LOG[a] + GF_LOG[b]];
}

function gfDiv(a, b) {
  if (b === 0) throw new Error('Division by zero in GF(256)');
  if (a === 0) return 0;
  return GF_EXP[(GF_LOG[a] - GF_LOG[b] + 255) % 255];
}

export function alignmentCoords(version) {
  if (version <= 1) return [];
  const numAlign = Math.floor(version / 7) + 2;
  const step = version === 32 ? 26 : Math.floor((version * 4 + numAlign * 2 + 1) / (numAlign * 2 - 2)) * 2;
  const coords = new Array(numAlign);
  coords[0] = 6;
  let pos = version * 4 + 10;
  for (let i = numAlign - 1; i >= 1; i--) {
    coords[i] = pos;
    pos -= step;
  }
  return coords;
}

export function rawCodewords(version) {
  const dim = 17 + 4 * version;
  let bits = dim * dim - (192 + 2 * (dim - 16) + 31);
  if (version >= 7) bits -= 36;
  if (version >= 2) {
    const k = Math.floor(version / 7) + 2;
    bits -= (k * k - 3) * 25 - 2 * (k - 2) * 5;
  }
  return Math.floor(bits / 8);
}

function dataCodewords(version, ecIdx) {
  return rawCodewords(version) - EC_CODEWORDS_PER_BLOCK[ecIdx][version] * NUM_EC_BLOCKS[ecIdx][version];
}

export function byteCapacity(version, level) {
  const ecIdx = LEVEL_INDEX[level];
  if (ecIdx === undefined || version < 1 || version > 40) {
    throw new Error('Invalid QR version or error correction level');
  }
  const dataBits = dataCodewords(version, ecIdx) * 8;
  const countBits = version >= 10 ? 16 : 8;
  return Math.floor((dataBits - 4 - countBits) / 8);
}

function buildDataCodewords(bytes, version, ecIdx) {
  const dataCap = dataCodewords(version, ecIdx);
  const capBits = dataCap * 8;
  const bits = [];
  const push = (val, len) => {
    for (let i = len - 1; i >= 0; i--) bits.push(((val >> i) & 1) !== 0);
  };
  push(0b0100, 4);
  push(bytes.length, version >= 10 ? 16 : 8);
  for (let i = 0; i < bytes.length; i++) push(bytes[i], 8);
  push(0, Math.min(4, capBits - bits.length));
  while (bits.length % 8 !== 0) bits.push(false);
  const out = new Uint8Array(dataCap);
  let pos = 0;
  for (let i = 0; i < bits.length; i += 8) {
    let v = 0;
    for (let j = 0; j < 8; j++) {
      if (bits[i + j]) v |= 1 << (7 - j);
    }
    out[pos++] = v;
  }
  for (let i = 0; pos < dataCap; i++) {
    out[pos++] = (i & 1) === 0 ? 0xEC : 0x11;
  }
  return out;
}

function rsGeneratorPoly(degree) {
  let gen = new Uint8Array([1]);
  for (let i = 0; i < degree; i++) {
    const next = new Uint8Array(gen.length + 1);
    const root = GF_EXP[i];
    for (let j = 0; j < gen.length; j++) {
      next[j] ^= gen[j];
      next[j + 1] ^= gfMul(gen[j], root);
    }
    gen = next;
  }
  return gen.subarray(1);
}

function rsRemainder(data, gen) {
  const rem = new Uint8Array(gen.length);
  for (let d = 0; d < data.length; d++) {
    const factor = data[d] ^ rem[0];
    rem.copyWithin(0, 1);
    rem[rem.length - 1] = 0;
    if (factor !== 0) {
      for (let i = 0; i < gen.length; i++) {
        rem[i] ^= gfMul(gen[i], factor);
      }
    }
  }
  return rem;
}

function interleaveBlocks(data, version, ecIdx) {
  const rawCW = rawCodewords(version);
  const nBlocks = NUM_EC_BLOCKS[ecIdx][version];
  const ecLen = EC_CODEWORDS_PER_BLOCK[ecIdx][version];
  const numLong = rawCW % nBlocks;
  const numShort = nBlocks - numLong;
  const shortBlockLen = Math.floor(rawCW / nBlocks);
  const shortDataLen = shortBlockLen - ecLen;

  const gen = rsGeneratorPoly(ecLen);
  const dataBlocks = new Array(nBlocks);
  const ecBlocks = new Array(nBlocks);

  let offset = 0;
  for (let i = 0; i < nBlocks; i++) {
    const dLen = shortDataLen + (i >= numShort ? 1 : 0);
    const blk = data.subarray(offset, offset + dLen);
    offset += dLen;
    dataBlocks[i] = blk;
    ecBlocks[i] = rsRemainder(blk, gen);
  }

  const out = new Uint8Array(rawCW);
  let pos = 0;
  const maxDataLen = shortDataLen + (numLong > 0 ? 1 : 0);
  for (let i = 0; i < maxDataLen; i++) {
    for (let b = 0; b < nBlocks; b++) {
      if (i < dataBlocks[b].length) out[pos++] = dataBlocks[b][i];
    }
  }
  for (let i = 0; i < ecLen; i++) {
    for (let b = 0; b < nBlocks; b++) out[pos++] = ecBlocks[b][i];
  }
  return out;
}

function formatInfoBits(ecIdx, mask) {
  const data = (FORMAT_BITS[ecIdx] << 3) | mask;
  let rem = data;
  for (let i = 0; i < 10; i++) rem = (rem << 1) ^ ((rem >> 9) * 0x537);
  return ((data << 10) | rem) ^ 0x5412;
}

function versionInfoBits(version) {
  let rem = version;
  for (let i = 0; i < 12; i++) rem = (rem << 1) ^ ((rem >> 11) * 0x1F25);
  return (version << 12) | rem;
}

function drawFunctionPatterns(grid, isFunc, version, dim) {
  const set = (x, y, dark) => {
    if (x >= 0 && y >= 0 && x < dim && y < dim) {
      grid[y * dim + x] = dark ? 1 : 0;
      isFunc[y * dim + x] = 1;
    }
  };
  for (let i = 0; i < dim; i++) {
    set(6, i, i % 2 === 0);
    set(i, 6, i % 2 === 0);
  }
  const drawFinder = (cx, cy) => {
    for (let dy = -4; dy <= 4; dy++) {
      for (let dx = -4; dx <= 4; dx++) {
        const dist = Math.max(Math.abs(dx), Math.abs(dy));
        set(cx + dx, cy + dy, dist !== 2 && dist !== 4);
      }
    }
  };
  drawFinder(3, 3);
  drawFinder(dim - 4, 3);
  drawFinder(3, dim - 4);

  const align = alignmentCoords(version);
  for (let i = 0; i < align.length; i++) {
    for (let j = 0; j < align.length; j++) {
      if ((i === 0 && j === 0) || (i === 0 && j === align.length - 1) || (i === align.length - 1 && j === 0)) continue;
      const cx = align[j];
      const cy = align[i];
      for (let dy = -2; dy <= 2; dy++) {
        for (let dx = -2; dx <= 2; dx++) {
          const dist = Math.max(Math.abs(dx), Math.abs(dy));
          set(cx + dx, cy + dy, dist !== 1);
        }
      }
    }
  }

  for (let i = 0; i < 9; i++) {
    if (i !== 6) {
      set(8, i, false);
      set(i, 8, false);
    }
  }
  for (let i = 0; i < 8; i++) {
    set(dim - 1 - i, 8, false);
    set(8, dim - 1 - i, false);
  }
  set(8, dim - 8, true);

  if (version >= 7) {
    const bits = versionInfoBits(version);
    for (let i = 0; i < 18; i++) {
      const dark = ((bits >> i) & 1) !== 0;
      const a = dim - 11 + (i % 3);
      const b = Math.floor(i / 3);
      set(a, b, dark);
      set(b, a, dark);
    }
  }
}

function drawFormatBits(grid, dim, ecIdx, mask) {
  const bits = formatInfoBits(ecIdx, mask);
  for (let i = 0; i < 6; i++) grid[8 * dim + i] = (bits >> (14 - i)) & 1;
  grid[8 * dim + 7] = (bits >> 8) & 1;
  grid[8 * dim + 8] = (bits >> 7) & 1;
  grid[7 * dim + 8] = (bits >> 6) & 1;
  for (let i = 0; i < 6; i++) grid[(5 - i) * dim + 8] = (bits >> (5 - i)) & 1;

  for (let i = 0; i < 7; i++) grid[(dim - 1 - i) * dim + 8] = (bits >> (14 - i)) & 1;
  for (let i = 0; i < 8; i++) grid[8 * dim + (dim - 8 + i)] = (bits >> (7 - i)) & 1;
  grid[(dim - 8) * dim + 8] = 1;
}

function drawCodewords(grid, isFunc, codewords, dim) {
  let bitIdx = 0;
  const totalBits = codewords.length * 8;
  let upward = true;
  for (let right = dim - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5;
    for (let vert = 0; vert < dim; vert++) {
      const y = upward ? dim - 1 - vert : vert;
      for (let j = 0; j < 2; j++) {
        const x = right - j;
        if (!isFunc[y * dim + x]) {
          let dark = 0;
          if (bitIdx < totalBits) {
            dark = (codewords[bitIdx >> 3] >> (7 - (bitIdx & 7))) & 1;
            bitIdx++;
          }
          grid[y * dim + x] = dark;
        }
      }
    }
    upward = !upward;
  }
}

function maskBit(mask, x, y) {
  switch (mask) {
    case 0: return (x + y) % 2 === 0;
    case 1: return y % 2 === 0;
    case 2: return x % 3 === 0;
    case 3: return (x + y) % 3 === 0;
    case 4: return (Math.floor(y / 2) + Math.floor(x / 3)) % 2 === 0;
    case 5: return ((x * y) % 2) + ((x * y) % 3) === 0;
    case 6: return (((x * y) % 2) + ((x * y) % 3)) % 2 === 0;
    case 7: return (((x + y) % 2) + ((x * y) % 3)) % 2 === 0;
    default: return false;
  }
}

function applyMask(grid, isFunc, dim, mask) {
  for (let y = 0; y < dim; y++) {
    for (let x = 0; x < dim; x++) {
      const idx = y * dim + x;
      if (!isFunc[idx] && maskBit(mask, x, y)) grid[idx] ^= 1;
    }
  }
}

function penaltyScore(grid, dim) {
  let score = 0;
  for (let y = 0; y < dim; y++) {
    let runColor = grid[y * dim];
    let runLen = 1;
    for (let x = 1; x < dim; x++) {
      const c = grid[y * dim + x];
      if (c === runColor) {
        runLen++;
      } else {
        if (runLen >= 5) score += 3 + (runLen - 5);
        runColor = c;
        runLen = 1;
      }
    }
    if (runLen >= 5) score += 3 + (runLen - 5);
  }
  for (let x = 0; x < dim; x++) {
    let runColor = grid[x];
    let runLen = 1;
    for (let y = 1; y < dim; y++) {
      const c = grid[y * dim + x];
      if (c === runColor) {
        runLen++;
      } else {
        if (runLen >= 5) score += 3 + (runLen - 5);
        runColor = c;
        runLen = 1;
      }
    }
    if (runLen >= 5) score += 3 + (runLen - 5);
  }
  for (let y = 0; y < dim - 1; y++) {
    for (let x = 0; x < dim - 1; x++) {
      const c = grid[y * dim + x];
      if (c === grid[y * dim + x + 1] && c === grid[(y + 1) * dim + x] && c === grid[(y + 1) * dim + x + 1]) {
        score += 3;
      }
    }
  }
  const matchN3 = (vals) => {
    let hits = 0;
    for (let i = 0; i <= vals.length - 11; i++) {
      if (vals[i] && !vals[i + 1] && vals[i + 2] && vals[i + 3] && vals[i + 4] && !vals[i + 5] && vals[i + 6] &&
        !vals[i + 7] && !vals[i + 8] && !vals[i + 9] && !vals[i + 10]) hits++;
      if (!vals[i] && !vals[i + 1] && !vals[i + 2] && !vals[i + 3] && vals[i + 4] && !vals[i + 5] && vals[i + 6] &&
        vals[i + 7] && vals[i + 8] && !vals[i + 9] && vals[i + 10]) hits++;
    }
    return hits * 40;
  };
  const line = new Uint8Array(dim);
  for (let y = 0; y < dim; y++) {
    line.set(grid.subarray(y * dim, (y + 1) * dim));
    score += matchN3(line);
  }
  for (let x = 0; x < dim; x++) {
    for (let y = 0; y < dim; y++) line[y] = grid[y * dim + x];
    score += matchN3(line);
  }
  let dark = 0;
  for (let i = 0; i < grid.length; i++) if (grid[i]) dark++;
  const total = dim * dim;
  const k = Math.floor(Math.abs(dark * 20 - total * 10) / total);
  score += k * 10;
  return score;
}

export function encodeQR(text, level = 'M') {
  const bytes = new TextEncoder().encode(String(text ?? ''));
  if (bytes.length === 0) throw new Error('Payload cannot be empty.');
  const ecIdx = LEVEL_INDEX[level];
  if (ecIdx === undefined) throw new Error(`Unknown error correction level "${level}".`);

  let version = 0;
  for (let v = 1; v <= 40; v++) {
    if (bytes.length <= byteCapacity(v, level)) {
      version = v;
      break;
    }
  }
  if (version === 0) {
    const maxCap = byteCapacity(40, level);
    throw new Error(`Payload is ${bytes.length} bytes, exceeding the ${maxCap}-byte limit for error correction ${level}.`);
  }

  const dataCW = buildDataCodewords(bytes, version, ecIdx);
  const allCW = interleaveBlocks(dataCW, version, ecIdx);
  const dim = 17 + 4 * version;
  const base = new Uint8Array(dim * dim);
  const isFunc = new Uint8Array(dim * dim);
  drawFunctionPatterns(base, isFunc, version, dim);
  drawCodewords(base, isFunc, allCW, dim);

  let bestMask = 0;
  let bestPenalty = Infinity;
  let bestGrid = null;
  for (let mask = 0; mask < 8; mask++) {
    const grid = new Uint8Array(base);
    applyMask(grid, isFunc, dim, mask);
    drawFormatBits(grid, dim, ecIdx, mask);
    const pen = penaltyScore(grid, dim);
    if (pen < bestPenalty) {
      bestPenalty = pen;
      bestMask = mask;
      bestGrid = grid;
    }
  }

  return {
    version,
    size: dim,
    level,
    mask: bestMask,
    byteLength: bytes.length,
    modules: Array.from(bestGrid, (v) => v !== 0),
  };
}

export function qrToSVGPath(code, margin = 4) {
  const m = Math.max(0, margin | 0);
  const parts = [];
  for (let y = 0; y < code.size; y++) {
    for (let x = 0; x < code.size; x++) {
      if (code.modules[y * code.size + x]) {
        parts.push(`M${x + m},${y + m}h1v1h-1z`);
      }
    }
  }
  return parts.join('');
}

export function qrToSVGString(code, margin = 4, fg = '#000000', bg = '#ffffff') {
  const m = Math.max(0, margin | 0);
  const total = code.size + 2 * m;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${total} ${total}" shape-rendering="crispEdges"><rect width="100%" height="100%" fill="${bg}"/><path d="${qrToSVGPath(code, m)}" fill="${fg}"/></svg>`;
}

// --- Payload presets ---------------------------------------------------------

export function formatWiFi(ssid, password, security = 'WPA', hidden = false) {
  if (!String(ssid ?? '').trim()) throw new Error('Wi-Fi SSID cannot be empty.');
  const rawSec = String(security ?? '').trim().toUpperCase();
  let sec = 'WPA';
  if (rawSec === '' || rawSec === 'WPA' || rawSec === 'WPA2' || rawSec === 'WPA3') sec = 'WPA';
  else if (rawSec === 'WEP') sec = 'WEP';
  else if (rawSec === 'NOPASS' || rawSec === 'NONE') sec = 'nopass';
  else throw new Error(`Unsupported Wi-Fi security type "${security}".`);

  const esc = (s) => String(s ?? '').replace(/([\\;,:"])/g, (ch) => (ch === '"' ? ch : '\\' + ch));
  let out = `WIFI:T:${sec};S:${esc(ssid)};`;
  if (sec !== 'nopass' && password) out += `P:${esc(password)};`;
  if (hidden) out += 'H:true;';
  return out + ';';
}

export function formatVCard(contact) {
  const name = String(contact?.name ?? '').trim();
  if (!name) throw new Error('Contact name cannot be empty.');
  const clean = (s) => String(s ?? '').replace(/\r/g, '').replace(/\n/g, ' ').trim();
  const lines = ['BEGIN:VCARD', 'VERSION:3.0', `FN:${clean(name)}`];
  if (clean(contact?.org)) lines.push(`ORG:${clean(contact.org)}`);
  if (clean(contact?.phone)) lines.push(`TEL:${clean(contact.phone)}`);
  if (clean(contact?.email)) lines.push(`EMAIL:${clean(contact.email)}`);
  if (clean(contact?.url)) lines.push(`URL:${clean(contact.url)}`);
  lines.push('END:VCARD');
  return lines.join('\n');
}

export function formatEmail(to, subject = '', body = '') {
  const addr = String(to ?? '').trim();
  if (!addr) throw new Error('Email address cannot be empty.');
  const params = [];
  if (subject) params.push(`subject=${encodeURIComponent(subject)}`);
  if (body) params.push(`body=${encodeURIComponent(body)}`);
  return params.length ? `mailto:${addr}?${params.join('&')}` : `mailto:${addr}`;
}

export function describePayload(text) {
  const upper = String(text ?? '').toUpperCase();
  if (upper.startsWith('HTTP://') || upper.startsWith('HTTPS://')) return 'URL';
  if (upper.startsWith('WIFI:')) return 'Wi-Fi';
  if (upper.startsWith('BEGIN:VCARD')) return 'Contact (vCard)';
  if (upper.startsWith('MAILTO:')) return 'Email';
  return 'Text';
}

// --- Pure-JS QR Matrix & RGBA Decoder ----------------------------------------

function popcount15(v) {
  let c = 0;
  let n = v & 0x7FFF;
  while (n) {
    c += n & 1;
    n >>= 1;
  }
  return c;
}

function matchFormatBits(copy1, copy2) {
  let bestDist = 99;
  let bestEC = -1;
  let bestMask = -1;
  for (let ec = 0; ec < 4; ec++) {
    for (let m = 0; m < 8; m++) {
      const target = formatInfoBits(ec, m);
      const d = Math.min(popcount15(copy1 ^ target), popcount15(copy2 ^ target));
      if (d < bestDist) {
        bestDist = d;
        bestEC = ec;
        bestMask = m;
      }
    }
  }
  if (bestDist > 3) throw new Error('Unreadable QR format information.');
  return { ecIdx: bestEC, mask: bestMask };
}

function rsCorrect(cw, ecLen) {
  const n = cw.length;
  const synd = new Uint8Array(ecLen);
  let hasErr = false;
  for (let i = 0; i < ecLen; i++) {
    let s = 0;
    const alpha = GF_EXP[i];
    for (let j = 0; j < n; j++) s = gfMul(s, alpha) ^ cw[j];
    synd[i] = s;
    if (s !== 0) hasErr = true;
  }
  if (!hasErr) return;

  let C = [1];
  let B = [1];
  let L = 0;
  let m = 1;
  let b = 1;
  for (let r = 0; r < ecLen; r++) {
    let d = synd[r];
    for (let i = 1; i <= L; i++) d ^= gfMul(C[i], synd[r - i]);
    if (d === 0) {
      m++;
      continue;
    }
    const T = C.slice();
    const coef = gfDiv(d, b);
    while (C.length < B.length + m) C.push(0);
    for (let i = 0; i < B.length; i++) C[i + m] ^= gfMul(coef, B[i]);
    if (2 * L <= r) {
      L = r + 1 - L;
      B = T;
      b = d;
      m = 1;
    } else {
      m++;
    }
  }
  if (L > Math.floor(ecLen / 2)) throw new Error('Too many errors to correct.');

  const errPos = [];
  for (let j = 0; j < n; j++) {
    const invX = GF_EXP[(255 - (j % 255)) % 255];
    let val = 0;
    let p = 1;
    for (let i = 0; i < C.length; i++) {
      val ^= gfMul(C[i], p);
      p = gfMul(p, invX);
    }
    if (val === 0) errPos.push(j);
  }
  if (errPos.length !== L) throw new Error('Error locator roots do not match degree.');

  const omega = new Uint8Array(ecLen);
  for (let i = 0; i < ecLen; i++) {
    for (let j = 0; j < C.length && i + j < ecLen; j++) {
      omega[i + j] ^= gfMul(synd[i], C[j]);
    }
  }

  for (const j of errPos) {
    const invX = GF_EXP[(255 - (j % 255)) % 255];
    let num = 0;
    let p = 1;
    for (let i = 0; i < omega.length; i++) {
      num ^= gfMul(omega[i], p);
      p = gfMul(p, invX);
    }
    let den = 0;
    p = 1;
    const invX2 = gfMul(invX, invX);
    for (let i = 1; i < C.length; i += 2) {
      den ^= gfMul(C[i], p);
      p = gfMul(p, invX2);
    }
    if (den === 0) throw new Error('Degenerate error locator derivative.');
    const xPos = GF_EXP[j % 255];
    cw[n - 1 - j] ^= gfMul(xPos, gfDiv(num, den));
  }

  for (let i = 0; i < ecLen; i++) {
    let s = 0;
    const alpha = GF_EXP[i];
    for (let j = 0; j < n; j++) s = gfMul(s, alpha) ^ cw[j];
    if (s !== 0) throw new Error('Post-correction syndrome non-zero.');
  }
}

const ALPHANUMERIC = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:';

function countBits(mode, version) {
  const tier = version <= 9 ? 0 : version <= 26 ? 1 : 2;
  if (mode === 0b0001) return [10, 12, 14][tier];
  if (mode === 0b0010) return [9, 11, 13][tier];
  if (mode === 0b0100) return [8, 16, 16][tier];
  return 0;
}

function decodeDataSegments(data, version) {
  let bitPos = 0;
  const totalBits = data.length * 8;
  const read = (n) => {
    if (bitPos + n > totalBits) throw new Error('Unexpected end of QR data stream.');
    let v = 0;
    for (let i = 0; i < n; i++) {
      const bit = (data[bitPos >> 3] >> (7 - (bitPos & 7))) & 1;
      v = (v << 1) | bit;
      bitPos++;
    }
    return v;
  };

  const out = [];
  while (totalBits - bitPos >= 4) {
    const mode = read(4);
    if (mode === 0b0000) break;
    if (mode === 0b0111) {
      const first = read(8);
      if ((first & 0xC0) === 0x80) read(8);
      else if ((first & 0xE0) === 0xC0) read(16);
    } else if (mode === 0b0100) {
      const n = read(countBits(mode, version));
      for (let i = 0; i < n; i++) out.push(read(8));
    } else if (mode === 0b0001) {
      let n = read(countBits(mode, version));
      while (n >= 3) {
        const v = read(10);
        if (v >= 1000) throw new Error('Invalid numeric QR segment.');
        out.push(48 + Math.floor(v / 100), 48 + Math.floor((v / 10) % 10), 48 + (v % 10));
        n -= 3;
      }
      if (n === 2) {
        const v = read(7);
        if (v >= 100) throw new Error('Invalid numeric QR segment.');
        out.push(48 + Math.floor(v / 10), 48 + (v % 10));
      } else if (n === 1) {
        const v = read(4);
        if (v >= 10) throw new Error('Invalid numeric QR segment.');
        out.push(48 + v);
      }
    } else if (mode === 0b0010) {
      let n = read(countBits(mode, version));
      while (n >= 2) {
        const v = read(11);
        if (v >= 45 * 45) throw new Error('Invalid alphanumeric QR segment.');
        out.push(ALPHANUMERIC.charCodeAt(Math.floor(v / 45)), ALPHANUMERIC.charCodeAt(v % 45));
        n -= 2;
      }
      if (n === 1) {
        const v = read(6);
        if (v >= 45) throw new Error('Invalid alphanumeric QR segment.');
        out.push(ALPHANUMERIC.charCodeAt(v));
      }
    } else {
      throw new Error(`Unsupported QR segment mode 0b${mode.toString(2).padStart(4, '0')}.`);
    }
  }
  return new TextDecoder('utf-8').decode(new Uint8Array(out));
}

export function decodeMatrix(modules, dim) {
  if (dim < 21 || dim > 177 || (dim - 17) % 4 !== 0 || modules.length !== dim * dim) {
    throw new Error(`Invalid QR matrix dimension ${dim}.`);
  }
  const version = (dim - 17) / 4;

  let copy1 = 0;
  for (let i = 0; i < 6; i++) if (modules[8 * dim + i]) copy1 |= 1 << (14 - i);
  if (modules[8 * dim + 7]) copy1 |= 1 << 8;
  if (modules[8 * dim + 8]) copy1 |= 1 << 7;
  if (modules[7 * dim + 8]) copy1 |= 1 << 6;
  for (let i = 0; i < 6; i++) if (modules[(5 - i) * dim + 8]) copy1 |= 1 << (5 - i);

  let copy2 = 0;
  for (let i = 0; i < 7; i++) if (modules[(dim - 1 - i) * dim + 8]) copy2 |= 1 << (14 - i);
  for (let i = 0; i < 8; i++) if (modules[8 * dim + (dim - 8 + i)]) copy2 |= 1 << (7 - i);

  const { ecIdx, mask } = matchFormatBits(copy1, copy2);

  const dummy = new Uint8Array(dim * dim);
  const isFunc = new Uint8Array(dim * dim);
  drawFunctionPatterns(dummy, isFunc, version, dim);

  const rawCWCount = rawCodewords(version);
  const rawCW = new Uint8Array(rawCWCount);
  let bitIdx = 0;
  const totalBits = rawCWCount * 8;
  let upward = true;
  for (let right = dim - 1; right >= 1; right -= 2) {
    if (right === 6) right = 5;
    for (let vert = 0; vert < dim; vert++) {
      const y = upward ? dim - 1 - vert : vert;
      for (let j = 0; j < 2; j++) {
        const x = right - j;
        if (!isFunc[y * dim + x] && bitIdx < totalBits) {
          let dark = Boolean(modules[y * dim + x]);
          if (maskBit(mask, x, y)) dark = !dark;
          if (dark) rawCW[bitIdx >> 3] |= 1 << (7 - (bitIdx & 7));
          bitIdx++;
        }
      }
    }
    upward = !upward;
  }

  const nBlocks = NUM_EC_BLOCKS[ecIdx][version];
  const ecLen = EC_CODEWORDS_PER_BLOCK[ecIdx][version];
  const numLong = rawCWCount % nBlocks;
  const numShort = nBlocks - numLong;
  const shortDataLen = Math.floor(rawCWCount / nBlocks) - ecLen;

  const dataBlocks = Array.from({ length: nBlocks }, (_, b) => new Uint8Array(shortDataLen + (b >= numShort ? 1 : 0)));
  const ecBlocks = Array.from({ length: nBlocks }, () => new Uint8Array(ecLen));
  let pos = 0;
  const maxDataLen = shortDataLen + (numLong > 0 ? 1 : 0);
  for (let i = 0; i < maxDataLen; i++) {
    for (let b = 0; b < nBlocks; b++) {
      if (i < dataBlocks[b].length) dataBlocks[b][i] = rawCW[pos++];
    }
  }
  for (let i = 0; i < ecLen; i++) {
    for (let b = 0; b < nBlocks; b++) ecBlocks[b][i] = rawCW[pos++];
  }

  const dataCW = new Uint8Array(dataCodewords(version, ecIdx));
  let dPos = 0;
  for (let b = 0; b < nBlocks; b++) {
    const cw = new Uint8Array(dataBlocks[b].length + ecLen);
    cw.set(dataBlocks[b], 0);
    cw.set(ecBlocks[b], dataBlocks[b].length);
    rsCorrect(cw, ecLen);
    dataCW.set(cw.subarray(0, dataBlocks[b].length), dPos);
    dPos += dataBlocks[b].length;
  }

  return {
    text: decodeDataSegments(dataCW, version),
    version,
    level: INDEX_LEVEL[ecIdx],
    mask,
  };
}

function otsuThreshold(hist, total) {
  let sum = 0;
  for (let i = 0; i < 256; i++) sum += i * hist[i];
  let sumB = 0;
  let wB = 0;
  let maxVar = -1;
  let bestStart = 128;
  let bestEnd = 128;
  for (let t = 0; t < 256; t++) {
    wB += hist[t];
    if (wB === 0) continue;
    const wF = total - wB;
    if (wF === 0) break;
    sumB += t * hist[t];
    const mB = sumB / wB;
    const mF = (sum - sumB) / wF;
    const diff = mB - mF;
    const between = wB * wF * diff * diff;
    if (between > maxVar + 1e-9) {
      maxVar = between;
      bestStart = t;
      bestEnd = t;
    } else if (Math.abs(between - maxVar) <= 1e-9) {
      bestEnd = t;
    }
  }
  return Math.floor((bestStart + bestEnd + 1) / 2);
}

function checkRatio11311(s) {
  const total = s[0] + s[1] + s[2] + s[3] + s[4];
  if (total < 7) return 0;
  const unit = total / 7;
  const tol = unit * 0.55;
  if (Math.abs(s[0] - unit) < tol &&
    Math.abs(s[1] - unit) < tol &&
    Math.abs(s[2] - 3 * unit) < 3 * tol &&
    Math.abs(s[3] - unit) < tol &&
    Math.abs(s[4] - unit) < tol) {
    return unit;
  }
  return 0;
}

function crossCheckVertical(bin, w, h, startY, cx, maxRun) {
  const s = [0, 0, 0, 0, 0];
  let y = startY;
  while (y >= 0 && bin[y * w + cx]) { s[2]++; y--; }
  if (y < 0 || s[2] > maxRun * 2) return null;
  while (y >= 0 && !bin[y * w + cx] && s[1] <= maxRun) { s[1]++; y--; }
  if (y < 0 || s[1] > maxRun) return null;
  while (y >= 0 && bin[y * w + cx] && s[0] <= maxRun) { s[0]++; y--; }
  if (s[0] > maxRun) return null;

  y = startY + 1;
  while (y < h && bin[y * w + cx]) { s[2]++; y++; }
  if (y >= h || s[2] > maxRun * 2) return null;
  while (y < h && !bin[y * w + cx] && s[3] <= maxRun) { s[3]++; y++; }
  if (y >= h || s[3] > maxRun) return null;
  while (y < h && bin[y * w + cx] && s[4] <= maxRun) { s[4]++; y++; }
  if (s[4] > maxRun) return null;

  const unit = checkRatio11311(s);
  if (!unit) return null;
  return { cy: (y - s[4] - s[3]) - s[2] / 2, unit };
}

function crossCheckHorizontal(bin, w, startX, cy, maxRun) {
  const s = [0, 0, 0, 0, 0];
  let x = startX;
  while (x >= 0 && bin[cy * w + x]) { s[2]++; x--; }
  if (x < 0 || s[2] > maxRun * 2) return null;
  while (x >= 0 && !bin[cy * w + x] && s[1] <= maxRun) { s[1]++; x--; }
  if (x < 0 || s[1] > maxRun) return null;
  while (x >= 0 && bin[cy * w + x] && s[0] <= maxRun) { s[0]++; x--; }
  if (s[0] > maxRun) return null;

  x = startX + 1;
  while (x < w && bin[cy * w + x]) { s[2]++; x++; }
  if (x >= w || s[2] > maxRun * 2) return null;
  while (x < w && !bin[cy * w + x] && s[3] <= maxRun) { s[3]++; x++; }
  if (x >= w || s[3] > maxRun) return null;
  while (x < w && bin[cy * w + x] && s[4] <= maxRun) { s[4]++; x++; }
  if (s[4] > maxRun) return null;

  const unit = checkRatio11311(s);
  if (!unit) return null;
  return { cx: (x - s[4] - s[3]) - s[2] / 2, unit };
}

function findFinderPatterns(bin, w, h) {
  const cands = [];
  const step = Math.max(1, Math.floor(Math.min(w, h) / 250));
  const addCand = (cx, cy, unit) => {
    for (const c of cands) {
      if (Math.abs(c.x - cx) <= unit * 2.5 && Math.abs(c.y - cy) <= unit * 2.5 && Math.abs(c.modSize - unit) <= Math.max(1.5, unit * 0.5)) {
        const n = c.count + 1;
        c.x = (c.x * c.count + cx) / n;
        c.y = (c.y * c.count + cy) / n;
        c.modSize = (c.modSize * c.count + unit) / n;
        c.count = n;
        return;
      }
    }
    cands.push({ x: cx, y: cy, modSize: unit, count: 1 });
  };

  for (let y = 0; y < h; y += step) {
    const s = [0, 0, 0, 0, 0];
    let cur = 0;
    for (let x = 0; x < w; x++) {
      if (bin[y * w + x]) {
        if (cur & 1) cur++;
        s[cur]++;
      } else if ((cur & 1) === 0) {
        if (cur === 4) {
          const unit = checkRatio11311(s);
          if (unit) {
            const cx = (x - s[4] - s[3]) - s[2] / 2;
            const v = crossCheckVertical(bin, w, h, y, Math.round(cx), s[2]);
            if (v) {
              const hz = crossCheckHorizontal(bin, w, Math.round(cx), Math.round(v.cy), s[2]);
              if (hz) addCand(hz.cx, v.cy, (unit + v.unit + hz.unit) / 3);
            }
          }
          s[0] = s[2]; s[1] = s[3]; s[2] = s[4]; s[3] = 1; s[4] = 0;
          cur = 3;
        } else {
          cur++;
          s[cur]++;
        }
      } else {
        s[cur]++;
      }
    }
    if (cur === 4) {
      const unit = checkRatio11311(s);
      if (unit) {
        const cx = (w - s[4] - s[3]) - s[2] / 2;
        const v = crossCheckVertical(bin, w, h, y, Math.round(cx), s[2]);
        if (v) {
          const hz = crossCheckHorizontal(bin, w, Math.round(cx), Math.round(v.cy), s[2]);
          if (hz) addCand(hz.cx, v.cy, (unit + v.unit + hz.unit) / 3);
        }
      }
    }
  }
  cands.sort((a, b) => b.count - a.count);
  return cands;
}

function orderThreeFinders(a, b, c) {
  const ab = Math.hypot(a.x - b.x, a.y - b.y);
  const bc = Math.hypot(b.x - c.x, b.y - c.y);
  const ca = Math.hypot(c.x - a.x, c.y - a.y);
  let tl, p1, p2;
  if (ab >= bc && ab >= ca) { tl = c; p1 = a; p2 = b; }
  else if (bc >= ab && bc >= ca) { tl = a; p1 = b; p2 = c; }
  else { tl = b; p1 = c; p2 = a; }
  const cross = (p1.x - tl.x) * (p2.y - tl.y) - (p1.y - tl.y) * (p2.x - tl.x);
  return cross > 0 ? [tl, p1, p2] : [tl, p2, p1];
}

function decodeBinaryImage(bin, w, h) {
  const cands = findFinderPatterns(bin, w, h).slice(0, 8);
  if (cands.length < 3) return null;

  for (let i = 0; i < cands.length; i++) {
    for (let j = i + 1; j < cands.length; j++) {
      for (let k = j + 1; k < cands.length; k++) {
        const [tl, tr, bl] = orderThreeFinders(cands[i], cands[j], cands[k]);
        const dTop = Math.hypot(tr.x - tl.x, tr.y - tl.y);
        const dLeft = Math.hypot(bl.x - tl.x, bl.y - tl.y);
        if (dTop < 10 || dLeft < 10) continue;
        const ratio = dTop / dLeft;
        if (ratio < 0.75 || ratio > 1.33) continue;
        const avgMod = (tl.modSize + tr.modSize + bl.modSize) / 3;
        const estDim = Math.round(((dTop + dLeft) / 2) / avgMod) + 7;
        const baseV = Math.max(1, Math.min(40, Math.round((estDim - 17) / 4)));
        for (const dv of [0, -1, 1]) {
          const v = baseV + dv;
          if (v < 1 || v > 40) continue;
          const dim = 17 + 4 * v;
          const span = dim - 7;
          const ux = (tr.x - tl.x) / span;
          const uy = (tr.y - tl.y) / span;
          const vx = (bl.x - tl.x) / span;
          const vy = (bl.y - tl.y) / span;
          const grid = new Array(dim * dim);
          for (let my = 0; my < dim; my++) {
            const dy = my - 3;
            for (let mx = 0; mx < dim; mx++) {
              const dx = mx - 3;
              const px = Math.round(tl.x + dx * ux + dy * vx);
              const py = Math.round(tl.y + dx * uy + dy * vy);
              grid[my * dim + mx] = px >= 0 && py >= 0 && px < w && py < h ? bin[py * w + px] === 1 : false;
            }
          }
          try {
            return decodeMatrix(grid, dim);
          } catch {
            // Try next candidate or version.
          }
        }
      }
    }
  }
  return null;
}

export function decodeRGBA(rgba, width, height) {
  if (width < 21 || height < 21 || rgba.length < width * height * 4) {
    throw new Error('Image is too small or invalid to contain a QR code.');
  }
  const total = width * height;
  const luma = new Uint8Array(total);
  const hist = new Int32Array(256);
  for (let i = 0; i < total; i++) {
    const p = i * 4;
    let r = rgba[p];
    let g = rgba[p + 1];
    let b = rgba[p + 2];
    const a = rgba[p + 3];
    if (a < 255) {
      r = Math.floor((r * a + 255 * (255 - a)) / 255);
      g = Math.floor((g * a + 255 * (255 - a)) / 255);
      b = Math.floor((b * a + 255 * (255 - a)) / 255);
    }
    const y = Math.floor((299 * r + 587 * g + 114 * b + 500) / 1000);
    luma[i] = y;
    hist[y]++;
  }
  const thresh = otsuThreshold(hist, total);
  const bin = new Uint8Array(total);
  for (let i = 0; i < total; i++) bin[i] = luma[i] < thresh ? 1 : 0;

  let res = decodeBinaryImage(bin, width, height);
  if (res) return res;

  for (let i = 0; i < total; i++) bin[i] ^= 1;
  res = decodeBinaryImage(bin, width, height);
  if (res) return res;

  throw new Error('No readable QR code found in this image.');
}

// --- UI wiring ---------------------------------------------------------------

const PALETTES = {
  classic: { fg: '#141517', bg: '#ffffff' },
  paper: { fg: '#141517', bg: '#f6f5f0' },
  terracotta: { fg: '#a8391f', bg: '#fdfdfb' },
  inverted: { fg: '#eceae4', bg: '#141517' },
};

function buildSVGElement(code, margin, fg, bg) {
  const total = code.size + 2 * margin;
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('viewBox', `0 0 ${total} ${total}`);
  svg.setAttribute('role', 'img');
  svg.setAttribute('aria-label', `QR code, version ${code.version}, error correction ${code.level}`);
  svg.setAttribute('shape-rendering', 'crispEdges');

  const rect = document.createElementNS(SVG_NS, 'rect');
  rect.setAttribute('width', '100%');
  rect.setAttribute('height', '100%');
  rect.setAttribute('fill', bg);

  const path = document.createElementNS(SVG_NS, 'path');
  path.setAttribute('d', qrToSVGPath(code, margin));
  path.setAttribute('fill', fg);

  svg.append(rect, path);
  return svg;
}

function loadImageElement(file) {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(url);
      resolve(img);
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error('Could not decode this image file.'));
    };
    img.src = url;
  });
}

export function init(lu) {
  const { $, $$, el, bindTabs, bindDropzone, setStatus, copyText, triggerDownload, errorText } = lu;

  bindTabs($('.tab-group'));

  // --- Generate tab ---
  const presetBtns = $$('[data-qr-preset]');
  const panes = {
    text: $('#qr-pane-text'),
    wifi: $('#qr-pane-wifi'),
    vcard: $('#qr-pane-vcard'),
    email: $('#qr-pane-email'),
  };
  const textInput = $('#qr-text');
  const wifiSSID = $('#qr-wifi-ssid');
  const wifiPass = $('#qr-wifi-pass');
  const wifiSec = $('#qr-wifi-sec');
  const wifiHidden = $('#qr-wifi-hidden');
  const vcName = $('#qr-vc-name');
  const vcOrg = $('#qr-vc-org');
  const vcPhone = $('#qr-vc-phone');
  const vcEmail = $('#qr-vc-email');
  const vcURL = $('#qr-vc-url');
  const emTo = $('#qr-em-to');
  const emSubject = $('#qr-em-subject');
  const emBody = $('#qr-em-body');

  const ecSelect = $('#qr-ec');
  const sizeSelect = $('#qr-size');
  const marginSelect = $('#qr-margin');
  const paletteSelect = $('#qr-palette');
  const previewEl = $('#qr-preview');
  const metaEl = $('#qr-meta');
  const genStatus = $('#qr-gen-status');
  const dlSvgBtn = $('#qr-download-svg');
  const dlPngBtn = $('#qr-download-png');
  const copyPayloadBtn = $('#qr-copy-payload');

  let activePreset = 'text';
  let currentCode = null;
  let currentPayload = '';

  function buildPayload() {
    if (activePreset === 'text') {
      const val = textInput.value;
      if (!val) throw new Error('Enter text or a URL to generate a QR code.');
      return val;
    }
    if (activePreset === 'wifi') {
      return formatWiFi(wifiSSID.value, wifiPass.value, wifiSec.value, wifiHidden.checked);
    }
    if (activePreset === 'vcard') {
      return formatVCard({
        name: vcName.value,
        org: vcOrg.value,
        phone: vcPhone.value,
        email: vcEmail.value,
        url: vcURL.value,
      });
    }
    return formatEmail(emTo.value, emSubject.value, emBody.value);
  }

  function renderQR() {
    const level = ecSelect.value;
    const margin = Number(marginSelect.value) || 4;
    const pal = PALETTES[paletteSelect.value] ?? PALETTES.classic;

    try {
      const payload = buildPayload();
      const code = encodeQR(payload, level);
      currentCode = code;
      currentPayload = payload;

      previewEl.replaceChildren(buildSVGElement(code, margin, pal.fg, pal.bg));
      metaEl.textContent = `Version ${code.version} (${code.size}x${code.size}) · EC ${code.level} · Mask ${code.mask} · ${code.byteLength} bytes`;
      dlSvgBtn.disabled = false;
      dlPngBtn.disabled = false;
      copyPayloadBtn.disabled = false;
      setStatus(genStatus, `Ready: version ${code.version} QR code (${code.byteLength} bytes).`, 'ok');
    } catch (err) {
      currentCode = null;
      currentPayload = '';
      previewEl.replaceChildren(el('p', { class: 'qr-placeholder', text: 'Enter valid content to render a QR code.' }));
      metaEl.textContent = '';
      dlSvgBtn.disabled = true;
      dlPngBtn.disabled = true;
      copyPayloadBtn.disabled = true;
      setStatus(genStatus, errorText(err), 'error');
    }
  }

  for (const btn of presetBtns) {
    btn.addEventListener('click', () => {
      activePreset = btn.dataset.qrPreset;
      for (const other of presetBtns) {
        other.setAttribute('aria-pressed', String(other === btn));
      }
      for (const [key, pane] of Object.entries(panes)) {
        pane.hidden = key !== activePreset;
      }
      renderQR();
    });
  }

  for (const ctrl of [
    textInput, wifiSSID, wifiPass, wifiSec, wifiHidden,
    vcName, vcOrg, vcPhone, vcEmail, vcURL,
    emTo, emSubject, emBody,
    ecSelect, sizeSelect, marginSelect, paletteSelect,
  ]) {
    ctrl.addEventListener('input', renderQR);
    ctrl.addEventListener('change', renderQR);
  }

  dlSvgBtn.addEventListener('click', () => {
    if (!currentCode) return;
    const margin = Number(marginSelect.value) || 4;
    const pal = PALETTES[paletteSelect.value] ?? PALETTES.classic;
    const svgText = qrToSVGString(currentCode, margin, pal.fg, pal.bg);
    triggerDownload('qrcode.svg', svgText, 'image/svg+xml;charset=utf-8');
    setStatus(genStatus, 'Downloaded qrcode.svg.', 'ok');
  });

  dlPngBtn.addEventListener('click', () => {
    if (!currentCode) return;
    const sizePx = Number(sizeSelect.value) || 512;
    const margin = Number(marginSelect.value) || 4;
    const pal = PALETTES[paletteSelect.value] ?? PALETTES.classic;
    const totalMods = currentCode.size + 2 * margin;
    const canvas = document.createElement('canvas');
    canvas.width = sizePx;
    canvas.height = sizePx;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = pal.bg;
    ctx.fillRect(0, 0, sizePx, sizePx);
    ctx.fillStyle = pal.fg;
    const scale = sizePx / totalMods;
    for (let y = 0; y < currentCode.size; y++) {
      for (let x = 0; x < currentCode.size; x++) {
        if (currentCode.modules[y * currentCode.size + x]) {
          const rx = Math.floor((x + margin) * scale);
          const ry = Math.floor((y + margin) * scale);
          const rw = Math.ceil((x + margin + 1) * scale) - rx;
          const rh = Math.ceil((y + margin + 1) * scale) - ry;
          ctx.fillRect(rx, ry, rw, rh);
        }
      }
    }
    canvas.toBlob((blob) => {
      if (!blob) {
        setStatus(genStatus, 'Failed to render PNG image.', 'error');
        return;
      }
      triggerDownload('qrcode.png', blob, 'image/png');
      setStatus(genStatus, `Downloaded qrcode.png (${sizePx}x${sizePx}).`, 'ok');
    }, 'image/png');
  });

  copyPayloadBtn.addEventListener('click', () => {
    if (!currentPayload) return;
    copyText(currentPayload, copyPayloadBtn);
  });

  // --- Read / Decode tab ---
  const readStatus = $('#qr-read-status');
  const readResult = $('#qr-read-result');
  const readPreview = $('#qr-read-preview');
  const readMeta = $('#qr-read-meta');
  const readOutput = $('#qr-read-output');
  const readClearBtn = $('#qr-read-clear');
  let previewURL = '';

  function clearRead() {
    if (previewURL) {
      URL.revokeObjectURL(previewURL);
      previewURL = '';
    }
    readPreview.removeAttribute('src');
    readOutput.value = '';
    readMeta.textContent = '';
    readResult.hidden = true;
    setStatus(readStatus, '');
  }

  readClearBtn.addEventListener('click', clearRead);

  async function decodeUploadedImage(file) {
    if (file.size > MAX_IMAGE_BYTES) {
      throw new Error(`${file.name} exceeds the 25 MB image limit.`);
    }
    const img = await loadImageElement(file);
    const maxDim = 1600;
    let w = img.naturalWidth || img.width;
    let h = img.naturalHeight || img.height;
    if (!w || !h) throw new Error('Image has zero dimensions.');
    if (w > maxDim || h > maxDim) {
      const s = maxDim / Math.max(w, h);
      w = Math.max(21, Math.round(w * s));
      h = Math.max(21, Math.round(h * s));
    }

    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d', { willReadFrequently: true });
    ctx.fillStyle = '#ffffff';
    ctx.fillRect(0, 0, w, h);
    ctx.drawImage(img, 0, 0, w, h);

    // Try built-in BarcodeDetector first when supported by the browser.
    if (typeof window !== 'undefined' && 'BarcodeDetector' in window) {
      try {
        const detector = new window.BarcodeDetector({ formats: ['qr_code'] });
        const found = await detector.detect(canvas);
        if (Array.isArray(found) && found.length > 0 && found[0].rawValue) {
          return { text: found[0].rawValue, engine: 'BarcodeDetector', version: 0, level: '', mask: -1 };
        }
      } catch {
        // Fall through to pure-JS finder-pattern + Reed-Solomon decoder.
      }
    }

    const imgData = ctx.getImageData(0, 0, w, h);
    const decoded = decodeRGBA(imgData.data, w, h);
    return { ...decoded, engine: 'built-in decoder' };
  }

  bindDropzone($('#qr-dropzone'), $('#qr-file'), async (files) => {
    const file = files[0];
    if (!file) return;
    setStatus(readStatus, `Decoding ${file.name}…`, 'info');
    try {
      const res = await decodeUploadedImage(file);
      if (previewURL) URL.revokeObjectURL(previewURL);
      previewURL = URL.createObjectURL(file);
      readPreview.src = previewURL;
      readOutput.value = res.text;
      const kind = describePayload(res.text);
      const spec = res.version > 0 ? ` · Version ${res.version} · EC ${res.level}` : '';
      readMeta.textContent = `${kind}${spec} · ${res.engine}`;
      readResult.hidden = false;
      setStatus(readStatus, `Decoded ${kind} payload (${res.text.length} characters).`, 'ok');
    } catch (err) {
      readResult.hidden = true;
      readOutput.value = '';
      setStatus(readStatus, errorText(err), 'error');
    }
  });

  renderQR();
}
