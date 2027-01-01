// Audio Converter.
//
// This is the browser twin of the Go package pkg/tools/audioconv: the same
// recognition of audio files by their first bytes, the same resampling,
// mixing, trimming and normalising, and the same encoders for WAV, FLAC and
// MP3 and muxers for Ogg, WebM and MP4, so that the same audio gives the same
// bytes. The tests run both on the same inputs and compare them. Decoding is
// not done here: the browser decodes every input with decodeAudioData, and
// AudioEncoder makes the Opus and AAC packets that the muxers wrap.
//
// Everything that is computed uses additions, multiplications, divisions and
// square roots only, which IEEE 754 defines exactly, and the sines and cosines
// come from the series below rather than from Math.sin, so that Go and
// JavaScript cannot differ in the last bit.

const encoder = new TextEncoder();

export const MIN_RATE = 8000;
export const MAX_RATE = 192000;

const fail = (message) => {
  throw new Error(message);
};

// --- Deterministic maths ---------------------------------------------------------

const HALF_PI = Math.PI / 2;

function sinSmall(r) {
  const r2 = r * r;
  let t = 1;
  for (let n = 14; n >= 1; n--) t = 1 - (r2 / ((2 * n) * (2 * n + 1))) * t;
  return r * t;
}

function cosSmall(r) {
  const r2 = r * r;
  let t = 1;
  for (let n = 14; n >= 1; n--) t = 1 - (r2 / ((2 * n - 1) * (2 * n))) * t;
  return t;
}

function detSin(x) {
  const k = Math.floor(x / HALF_PI + 0.5);
  const r = x - k * HALF_PI;
  switch (k & 3) {
    case 0: return sinSmall(r);
    case 1: return cosSmall(r);
    case 2: return -sinSmall(r);
    default: return -cosSmall(r);
  }
}

function detCos(x) {
  const k = Math.floor(x / HALF_PI + 0.5);
  const r = x - k * HALF_PI;
  switch (k & 3) {
    case 0: return cosSmall(r);
    case 1: return -sinSmall(r);
    case 2: return -cosSmall(r);
    default: return sinSmall(r);
  }
}

function pow2(e) {
  let v = 1;
  for (; e > 0; e--) v *= 2;
  for (; e < 0; e++) v /= 2;
  return v;
}

// --- Bits and checksums ----------------------------------------------------------

// BitWriter collects bits, most significant first.
class BitWriter {
  constructor(capacity = 256) {
    this.buf = new Uint8Array(capacity);
    this.len = 0;
    this.cur = 0;
    this.nbits = 0;
  }

  push(byte) {
    if (this.len === this.buf.length) {
      const bigger = new Uint8Array(this.buf.length * 2);
      bigger.set(this.buf);
      this.buf = bigger;
    }
    this.buf[this.len++] = byte;
  }

  // put writes the low n bits of v, n at most 32.
  put(v, n) {
    if (n === 0) return;
    if (n > 16) {
      this.put(Math.floor(v / 65536), n - 16);
      this.put(v & 0xffff, 16);
      return;
    }
    this.cur = (this.cur << n) | (v & ((1 << n) - 1));
    this.nbits += n;
    while (this.nbits >= 8) {
      this.nbits -= 8;
      this.push((this.cur >> this.nbits) & 255);
    }
    this.cur &= (1 << this.nbits) - 1;
  }

  zeros(n) {
    for (; n > 16; n -= 16) this.put(0, 16);
    this.put(0, n);
  }

  align() {
    if (this.nbits !== 0) this.put(0, 8 - this.nbits);
  }

  bytes() {
    return this.buf.subarray(0, this.len);
  }
}

function bitLen(v) {
  return 32 - Math.clz32(v);
}

function crc8(b) {
  let crc = 0;
  for (const v of b) {
    crc ^= v;
    for (let i = 0; i < 8; i++) crc = crc & 0x80 ? ((crc << 1) ^ 0x07) & 255 : (crc << 1) & 255;
  }
  return crc;
}

function crc16(b) {
  let crc = 0;
  for (const v of b) {
    crc ^= v << 8;
    for (let i = 0; i < 8; i++) crc = crc & 0x8000 ? ((crc << 1) ^ 0x8005) & 0xffff : (crc << 1) & 0xffff;
  }
  return crc;
}

function crc16ARC(b) {
  let crc = 0;
  for (const v of b) {
    crc ^= v;
    for (let i = 0; i < 8; i++) crc = crc & 1 ? (crc >> 1) ^ 0xa001 : crc >> 1;
  }
  return crc;
}

function concat(parts) {
  let size = 0;
  for (const p of parts) size += p.length;
  const out = new Uint8Array(size);
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

const be16 = (v) => Uint8Array.of((v >> 8) & 255, v & 255);
const be32 = (v) => Uint8Array.of(Math.floor(v / 16777216) & 255, (v >> 16) & 255, (v >> 8) & 255, v & 255);
const le16 = (v) => Uint8Array.of(v & 255, (v >> 8) & 255);
const le32 = (v) => Uint8Array.of(v & 255, (v >> 8) & 255, (v >> 16) & 255, Math.floor(v / 16777216) & 255);
const ascii = (s) => encoder.encode(s);

// MD5, which FLAC stores for the audio. It is a checksum here, not a secret.
class Md5 {
  constructor() {
    this.state = [0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476];
    this.block = new Uint8Array(64);
    this.filled = 0;
    this.total = 0;
  }

  static K = Array.from({ length: 64 }, (_, i) => Math.floor(Math.abs(Math.sin(i + 1)) * 4294967296) >>> 0);
  static S = [7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22, 5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20,
    4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23, 6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21];

  compress(b, at) {
    const m = new Array(16);
    for (let i = 0; i < 16; i++) m[i] = (b[at + 4 * i] | (b[at + 4 * i + 1] << 8) | (b[at + 4 * i + 2] << 16) | (b[at + 4 * i + 3] << 24)) >>> 0;
    let [a, bb, c, d] = this.state;
    for (let i = 0; i < 64; i++) {
      let f;
      let g;
      if (i < 16) { f = (bb & c) | (~bb & d); g = i; }
      else if (i < 32) { f = (d & bb) | (~d & c); g = (5 * i + 1) % 16; }
      else if (i < 48) { f = bb ^ c ^ d; g = (3 * i + 5) % 16; }
      else { f = c ^ (bb | ~d); g = (7 * i) % 16; }
      const sum = (a + (f >>> 0) + Md5.K[i] + m[g]) >>> 0;
      a = d;
      d = c;
      c = bb;
      bb = (bb + ((sum << Md5.S[i]) | (sum >>> (32 - Md5.S[i])))) >>> 0;
    }
    this.state = [(this.state[0] + a) >>> 0, (this.state[1] + bb) >>> 0, (this.state[2] + c) >>> 0, (this.state[3] + d) >>> 0];
  }

  update(bytes) {
    this.total += bytes.length;
    let at = 0;
    if (this.filled > 0) {
      const take = Math.min(64 - this.filled, bytes.length);
      this.block.set(bytes.subarray(0, take), this.filled);
      this.filled += take;
      at = take;
      if (this.filled < 64) return;
      this.compress(this.block, 0);
      this.filled = 0;
    }
    for (; at + 64 <= bytes.length; at += 64) this.compress(bytes, at);
    this.block.set(bytes.subarray(at), 0);
    this.filled = bytes.length - at;
  }

  digest() {
    const bits = this.total * 8;
    const pad = new Uint8Array(((this.filled < 56 ? 56 : 120) - this.filled) + 8);
    pad[0] = 0x80;
    for (let i = 0; i < 8; i++) pad[pad.length - 8 + i] = Math.floor(bits / 2 ** (8 * i)) & 255;
    const total = this.total;
    this.update(pad);
    this.total = total;
    const out = new Uint8Array(16);
    for (let i = 0; i < 4; i++) {
      for (let k = 0; k < 4; k++) out[4 * i + k] = (this.state[i] >>> (8 * k)) & 255;
    }
    return out;
  }
}

// --- Checking the input ----------------------------------------------------------

function frames(ch) {
  if (!ch.length) fail('the audio must have one or two channels');
  const n = ch[0].length;
  for (const c of ch) if (c.length !== n) fail('the channels have different lengths');
  if (n === 0) fail('the audio has no samples');
  return n;
}

function checkRate(rate) {
  if (!(rate >= MIN_RATE && rate <= MAX_RATE)) fail('the sample rate is not supported');
}

// --- Resampling, mixing, trimming, normalising -----------------------------------

const SINC_HALF_WIDTH = 16;

function gcd(a, b) {
  while (b !== 0) [a, b] = [b, a % b];
  return a;
}

const resampledLength = (n, from, to) => Math.floor((2 * n * to + from) / (2 * from));

// resample converts audio from one sample rate to another. mode is 'sinc' or
// 'linear'.
export function resample(ch, from, to, mode = 'sinc') {
  const n = frames(ch);
  checkRate(from);
  checkRate(to);
  if (from === to) return ch;
  const outLen = resampledLength(n, from, to);
  const g = gcd(from, to);
  const up = to / g;
  const down = from / g;
  if (mode === 'linear') {
    return ch.map((x) => {
      const y = new Float32Array(outLen);
      for (let m = 0; m < outLen; m++) {
        const pos = m * down;
        const i = Math.floor(pos / up);
        const frac = (pos % up) / up;
        const a = x[i];
        const b = i + 1 < n ? x[i + 1] : a;
        y[m] = a + (b - a) * frac;
      }
      return y;
    });
  }
  const cutoff = to < from ? to / from : 1;
  const half = Math.ceil(SINC_HALF_WIDTH / cutoff);
  const taps = 2 * half;
  const filters = new Map();
  const filterFor = (phase) => {
    let f = filters.get(phase);
    if (f) return f;
    f = new Float64Array(taps);
    const frac = phase / up;
    let sum = 0;
    for (let j = 0; j < taps; j++) {
      const d = (j - half + 1) - frac;
      let w = 0;
      const u = d * cutoff / SINC_HALF_WIDTH;
      if (u > -1 && u < 1) w = 0.5 + 0.5 * detCos(Math.PI * u);
      let s = 1;
      if (d !== 0) s = detSin(Math.PI * d * cutoff) / (Math.PI * d * cutoff);
      f[j] = (cutoff * s) * w;
      sum += f[j];
    }
    for (let j = 0; j < taps; j++) f[j] /= sum;
    filters.set(phase, f);
    return f;
  };
  return ch.map((x) => {
    const y = new Float32Array(outLen);
    for (let m = 0; m < outLen; m++) {
      const pos = m * down;
      const i = Math.floor(pos / up);
      const f = filterFor(pos % up);
      let acc = 0;
      for (let j = 0; j < taps; j++) {
        const k = i + j - half + 1;
        if (k >= 0 && k < n) acc += x[k] * f[j];
      }
      y[m] = acc;
    }
    return y;
  });
}

// setChannels mixes audio to one channel (the mean of all of them) or to two.
export function setChannels(ch, want) {
  const n = frames(ch);
  if (want !== 1 && want !== 2) fail('the audio must have one or two channels');
  if (ch.length === want) return ch;
  if (want === 1) {
    const y = new Float32Array(n);
    for (let i = 0; i < n; i++) {
      let sum = 0;
      for (const c of ch) sum += c[i];
      y[i] = sum / ch.length;
    }
    return [y];
  }
  if (ch.length === 1) return [ch[0], Float32Array.from(ch[0])];
  const left = new Float32Array(n);
  const right = new Float32Array(n);
  for (let i = 0; i < n; i++) {
    let l = 0;
    let r = 0;
    let nl = 0;
    let nr = 0;
    ch.forEach((c, k) => {
      if (k % 2 === 0) { l += c[i]; nl++; } else { r += c[i]; nr++; }
    });
    left[i] = l / nl;
    right[i] = r / nr;
  }
  return [left, right];
}

// trim keeps the part of the audio from start to end, in seconds. end may be
// null, for the end of the audio. A range that is empty, backwards or outside
// the audio is refused.
export function trim(ch, rate, start, end) {
  const n = frames(ch);
  checkRate(rate);
  const hasEnd = end !== null && end !== undefined;
  if (!Number.isFinite(start) || (hasEnd && !Number.isFinite(end))) fail('the trim start and end must be numbers');
  if (start < 0) fail('the trim start cannot be negative');
  if (hasEnd && end <= start) fail('the trim start must be before the trim end');
  const s0 = Math.floor(start * rate + 0.5);
  let s1 = n;
  if (hasEnd) {
    s1 = Math.floor(end * rate + 0.5);
    if (s1 > n) fail('the trim range is outside the audio');
  }
  if (s0 >= n) fail('the trim range is outside the audio');
  if (s1 <= s0) fail('the trim leaves no audio');
  return ch.map((c) => c.subarray(s0, s1));
}

const PEAK_TARGET = 0.8912509381337456; // -1 dBFS
const SILENT_PEAK = 1e-7;

// normalize scales the audio so that its loudest sample sits at -1 dBFS. For
// silent audio it gives gain 1 and silent true, and leaves the audio alone.
export function normalize(ch) {
  frames(ch);
  let peak = 0;
  for (const c of ch) {
    for (let i = 0; i < c.length; i++) {
      const a = Math.abs(c[i]);
      if (a > peak) peak = a;
    }
  }
  if (peak < SILENT_PEAK) return { audio: ch, gain: 1, silent: true };
  const gain = PEAK_TARGET / peak;
  return { audio: ch.map((c) => Float32Array.from(c, (v) => v * gain)), gain, silent: false };
}

// quantize turns a sample in -1..1 into an integer of the given width,
// rounding halves up and clipping what does not fit. A sample that is not a
// finite number (NaN or an infinity) becomes silence.
export function quantize(v, bits) {
  if (!Number.isFinite(v)) return 0;
  const scale = 2 ** (bits - 1);
  let q = Math.floor(v * scale + 0.5);
  if (q > scale - 1) q = scale - 1;
  if (q < -scale) q = -scale;
  return q;
}

// --- WAV -------------------------------------------------------------------------

const PCM_GUID = Uint8Array.of(1, 0, 0, 0, 0, 0, 0x10, 0, 0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71);

// encodeWAV writes the audio as a RIFF/WAVE file of 16 or 24 bit integer PCM.
export function encodeWAV(ch, rate, bits) {
  const n = frames(ch);
  if (ch.length > 2) fail('the audio must have one or two channels');
  checkRate(rate);
  if (bits !== 16 && bits !== 24) fail('the bit depth must be 16 or 24');
  const width = bits / 8;
  const align = width * ch.length;
  const dataLen = n * align;
  const fmtLen = bits === 24 ? 40 : 16;
  const total = 4 + 8 + fmtLen + 8 + dataLen + (dataLen % 2);
  if (total > 0xffffff00) fail('the audio is too long for a WAV file (4 GiB)');
  const head = [ascii('RIFF'), le32(total), ascii('WAVEfmt '), le32(fmtLen), le16(bits === 24 ? 0xfffe : 1), le16(ch.length),
    le32(rate), le32(rate * align), le16(align), le16(bits)];
  if (bits === 24) head.push(le16(22), le16(bits), le32(ch.length === 2 ? 3 : 4), PCM_GUID);
  head.push(ascii('data'), le32(dataLen));
  const prefix = concat(head);
  const out = new Uint8Array(prefix.length + dataLen + (dataLen % 2));
  out.set(prefix);
  let at = prefix.length;
  for (let i = 0; i < n; i++) {
    for (const c of ch) {
      const q = quantize(c[i], bits);
      for (let b = 0; b < width; b++) out[at++] = (q >> (8 * b)) & 255;
    }
  }
  return out;
}

// --- FLAC ------------------------------------------------------------------------

export const FLAC_BLOCK_SIZE = 4096;
const FLAC_RATE_CODES = new Map([[88200, 1], [176400, 2], [192000, 3], [8000, 4], [16000, 5], [22050, 6], [24000, 7], [32000, 8], [44100, 9], [48000, 10], [96000, 11]]);

function utf8Number(w, n) {
  if (n < 0x80) {
    w.put(n, 8);
    return;
  }
  let count = 2;
  for (let lim = 0x800; n >= lim && count < 6; lim *= 32) count++;
  const prefix = [0, 0, 0xc0, 0xe0, 0xf0, 0xf8, 0xfc][count];
  w.put(prefix | Math.floor(n / 2 ** (6 * (count - 1))), 8);
  for (let i = count - 2; i >= 0; i--) w.put(0x80 | (Math.floor(n / 2 ** (6 * i)) & 0x3f), 8);
}

function zigzag(e) {
  return e >= 0 ? e * 2 : -e * 2 - 1;
}

function ricePartitions(u, n, order, partOrder) {
  const parts = 1 << partOrder;
  const size = n >> partOrder;
  const params = new Array(parts);
  let pos = 0;
  let bits = 0;
  for (let p = 0; p < parts; p++) {
    const count = p === 0 ? size - order : size;
    let sum = 0;
    for (let i = pos; i < pos + count; i++) sum += u[i];
    let k = 0;
    if (count > 0) {
      k = bitLen(Math.floor(sum / count)) - 1;
      if (k < 0) k = 0;
      if (k > 30) k = 30;
    }
    bits += count * (k + 1);
    for (let i = pos; i < pos + count; i++) bits += u[i] >>> k;
    params[p] = k;
    pos += count;
  }
  return { bits, params };
}

function fixedResidual(x, order) {
  const e = new Array(x.length - order);
  for (let i = order; i < x.length; i++) {
    let v = x[i];
    switch (order) {
      case 1: v -= x[i - 1]; break;
      case 2: v -= 2 * x[i - 1] - x[i - 2]; break;
      case 3: v -= 3 * x[i - 1] - 3 * x[i - 2] + x[i - 3]; break;
      case 4: v -= 4 * x[i - 1] - 6 * x[i - 2] + 4 * x[i - 3] - x[i - 4]; break;
      default: break;
    }
    e[i - order] = v;
  }
  return e;
}

// encodeSubframe codes the samples of one channel with the cheapest of
// constant, fixed predictor and verbatim.
function encodeSubframe(x, bps) {
  const n = x.length;
  const w = new BitWriter(64 + n * 2);
  let constant = true;
  for (let i = 1; i < n; i++) {
    if (x[i] !== x[0]) { constant = false; break; }
  }
  if (constant) {
    w.put(0, 8);
    w.put(x[0], bps);
    return { bits: 8 + bps, w };
  }
  const verbatimBits = 8 + n * bps;
  let best = -1;
  let bestSum = 0;
  let bestRes = null;
  for (let order = 0; order <= 4 && order < n; order++) {
    const e = fixedResidual(x, order);
    let sum = 0;
    for (const v of e) sum += Math.abs(v);
    if (best < 0 || sum < bestSum) { best = order; bestSum = sum; bestRes = e; }
  }
  const order = best;
  const u = new Array(bestRes.length);
  for (let i = 0; i < u.length; i++) u[i] = zigzag(bestRes[i]);
  let bestBits = -1;
  let bestPart = 0;
  let bestParams = null;
  for (let p = 0; p <= 8; p++) {
    if (n % (1 << p) !== 0 || n >> p <= order) break;
    const r = ricePartitions(u, n, order, p);
    if (bestBits < 0 || r.bits < bestBits) { bestBits = r.bits; bestPart = p; bestParams = r.params; }
  }
  let maxK = 0;
  for (const k of bestParams ?? []) maxK = Math.max(maxK, k);
  const method = maxK > 14 ? 1 : 0;
  const paramBits = method === 1 ? 5 : 4;
  const fixedBits = bestBits < 0 ? 0 : 8 + order * bps + 2 + 4 + bestParams.length * paramBits + bestBits;
  if (bestBits < 0 || fixedBits >= verbatimBits) {
    w.put(1 << 1, 8);
    for (let i = 0; i < n; i++) w.put(x[i], bps);
    return { bits: verbatimBits, w };
  }
  w.put((8 + order) << 1, 8);
  for (let i = 0; i < order; i++) w.put(x[i], bps);
  w.put(method, 2);
  w.put(bestPart, 4);
  let pos = 0;
  const size = n >> bestPart;
  bestParams.forEach((k, p) => {
    w.put(k, paramBits);
    const count = p === 0 ? size - order : size;
    for (let i = pos; i < pos + count; i++) {
      const v = u[i];
      w.zeros(v >>> k);
      w.put(1, 1);
      w.put(k === 0 ? 0 : v & ((1 << k) - 1), k);
    }
    pos += count;
  });
  return { bits: fixedBits, w };
}

function encodeFLACFrame(ints, start, end, index, rate, bps) {
  const size = end - start;
  const w = new BitWriter(1024 + size * ints.length * 4);
  w.put(0xfff8, 16);
  if (size === FLAC_BLOCK_SIZE) w.put(0xc, 4);
  else if (size <= 256) w.put(6, 4);
  else w.put(7, 4);
  w.put(FLAC_RATE_CODES.get(rate) ?? 0, 4);
  const left = ints[0].subarray(start, end);
  let assignment = ints.length - 1;
  let subs;
  if (ints.length === 2) {
    const right = ints[1].subarray(start, end);
    const side = new Int32Array(size);
    const mid = new Int32Array(size);
    for (let i = 0; i < size; i++) {
      side[i] = left[i] - right[i];
      mid[i] = Math.floor((left[i] + right[i]) / 2);
    }
    const l = encodeSubframe(left, bps);
    const r = encodeSubframe(right, bps);
    const s = encodeSubframe(side, bps + 1);
    const m = encodeSubframe(mid, bps);
    const options = [[l.bits + r.bits, assignment], [l.bits + s.bits, 8], [s.bits + r.bits, 9], [m.bits + s.bits, 10]];
    let pick = options[0];
    for (const o of options.slice(1)) if (o[0] < pick[0]) pick = o;
    assignment = pick[1];
    subs = { 8: [l, s], 9: [s, r], 10: [m, s] }[assignment] ?? [l, r];
  } else {
    subs = [encodeSubframe(left, bps)];
  }
  w.put(assignment, 4);
  w.put(bps === 24 ? 6 : 4, 3);
  w.put(0, 1);
  utf8Number(w, index);
  if (size !== FLAC_BLOCK_SIZE) w.put(size - 1, size <= 256 ? 8 : 16);
  w.align();
  w.put(crc8(w.bytes()), 8);
  for (const s of subs) {
    for (const b of s.w.bytes()) w.put(b, 8);
    if (s.w.nbits > 0) w.put(s.w.cur, s.w.nbits);
  }
  w.align();
  w.put(crc16(w.bytes()), 16);
  return w.bytes();
}

// encodeFLAC writes lossless FLAC of 16 or 24 bit audio.
export function encodeFLAC(ch, rate, bits) {
  const n = frames(ch);
  if (ch.length > 2) fail('the audio must have one or two channels');
  checkRate(rate);
  if (bits !== 16 && bits !== 24) fail('the bit depth must be 16 or 24');
  const ints = ch.map((c) => {
    const x = new Int32Array(n);
    for (let i = 0; i < n; i++) x[i] = quantize(c[i], bits);
    return x;
  });
  const sum = new Md5();
  const width = bits / 8;
  const chunk = new Uint8Array(FLAC_BLOCK_SIZE * ch.length * width);
  for (let start = 0; start < n; start += FLAC_BLOCK_SIZE) {
    const end = Math.min(start + FLAC_BLOCK_SIZE, n);
    let at = 0;
    for (let i = start; i < end; i++) {
      for (const x of ints) {
        for (let b = 0; b < width; b++) chunk[at++] = (x[i] >> (8 * b)) & 255;
      }
    }
    sum.update(chunk.subarray(0, at));
  }
  const frameBytes = [];
  let minFrame = 0;
  let maxFrame = 0;
  for (let start = 0, index = 0; start < n; start += FLAC_BLOCK_SIZE, index++) {
    const f = encodeFLACFrame(ints, start, Math.min(start + FLAC_BLOCK_SIZE, n), index, rate, bits);
    if (minFrame === 0 || f.length < minFrame) minFrame = f.length;
    maxFrame = Math.max(maxFrame, f.length);
    frameBytes.push(f);
  }
  const minBlock = n < FLAC_BLOCK_SIZE ? Math.max(n, 16) : FLAC_BLOCK_SIZE;
  const w = new BitWriter(64);
  for (const b of ascii('fLaC')) w.put(b, 8);
  w.put(0x80, 8);
  w.put(34, 24);
  w.put(minBlock, 16);
  w.put(minBlock, 16);
  w.put(minFrame, 24);
  w.put(maxFrame, 24);
  w.put(rate, 20);
  w.put(ch.length - 1, 3);
  w.put(bits - 1, 5);
  w.put(n, 36);
  return concat([w.bytes(), sum.digest(), ...frameBytes]);
}
// Layer III Huffman tables of ISO/IEC 11172-3 (Table B.7): the code and the length
// of every pair (or, for tables 32 and 33, quadruple) of values, and the first
// half of the analysis window of Table C.1 times 2^21. Generated; the Go engine
// holds the same numbers and the tests compare the two.
const HUFF_DATA = {
  1: { codes: [1,1,1,0],
    lens: [1,3,2,3] },
  2: { codes: [1,2,1,3,1,1,3,2,0],
    lens: [1,3,6,3,3,5,5,5,6] },
  3: { codes: [3,2,1,1,1,1,3,2,0],
    lens: [2,2,6,3,2,5,5,5,6] },
  5: { codes: [1,2,6,5,3,1,4,4,7,5,7,1,6,1,1,0],
    lens: [1,3,6,7,3,3,6,7,6,6,7,8,7,6,7,8] },
  6: { codes: [7,3,5,1,6,2,3,2,5,4,4,1,3,3,2,0],
    lens: [3,3,5,7,3,2,4,5,4,4,5,6,6,5,6,7] },
  7: { codes: [1,2,10,19,16,10,3,3,7,10,5,3,11,4,13,17,8,4,12,11,18,15,11,2,7,6,9,14,3,1,6,4,5,3,2,0],
    lens: [1,3,6,8,8,9,3,4,6,7,7,8,6,5,7,8,8,9,7,7,8,9,9,9,7,7,8,9,9,10,8,8,9,10,10,10] },
  8: { codes: [3,4,6,18,12,5,5,1,2,16,9,3,7,3,5,14,7,3,19,17,15,13,10,4,13,5,8,11,5,1,12,4,4,1,1,0],
    lens: [2,3,6,8,8,9,3,2,4,8,8,8,6,4,6,8,8,9,8,8,8,9,9,10,8,7,8,9,10,10,9,8,9,9,11,11] },
  9: { codes: [7,5,9,14,15,7,6,4,5,5,6,7,7,6,8,8,8,5,15,6,9,10,5,1,11,7,9,6,4,1,14,4,6,2,6,0],
    lens: [3,3,5,6,8,9,3,3,4,5,6,8,4,4,5,6,7,8,6,5,6,7,7,8,7,6,7,7,8,9,8,7,8,8,9,9] },
  10: { codes: [1,2,10,23,35,30,12,17,3,3,8,12,18,21,12,7,11,9,15,21,32,40,19,6,14,13,22,34,46,23,18,7,20,19,33,47,27,22,9,3,31,22,41,26,21,20,5,3,14,13,10,11,16,6,5,1,9,8,7,8,4,4,2,0],
    lens: [1,3,6,8,9,9,9,10,3,4,6,7,8,9,8,8,6,6,7,8,9,10,9,9,7,7,8,9,10,10,9,10,8,8,9,10,10,10,10,10,9,9,10,10,11,11,10,11,8,8,9,10,10,10,11,11,9,8,9,10,10,11,11,11] },
  11: { codes: [3,4,10,24,34,33,21,15,5,3,4,10,32,17,11,10,11,7,13,18,30,31,20,5,25,11,19,59,27,18,12,5,35,33,31,58,30,16,7,5,28,26,32,19,17,15,8,14,14,12,9,13,14,9,4,1,11,4,6,6,6,3,2,0],
    lens: [2,3,5,7,8,9,8,9,3,3,4,6,8,8,7,8,5,5,6,7,8,9,8,8,7,6,7,9,8,10,8,9,8,8,8,9,9,10,9,10,8,8,9,10,10,11,10,11,8,7,7,8,9,10,10,10,8,7,8,9,10,10,10,10] },
  12: { codes: [9,6,16,33,41,39,38,26,7,5,6,9,23,16,26,11,17,7,11,14,21,30,10,7,17,10,15,12,18,28,14,5,32,13,22,19,18,16,9,5,40,17,31,29,17,13,4,2,27,12,11,15,10,7,4,1,27,12,8,12,6,3,1,0],
    lens: [4,3,5,7,8,9,9,9,3,3,4,5,7,7,8,8,5,4,5,6,7,8,7,8,6,5,6,6,7,8,8,8,7,6,7,7,8,8,8,9,8,7,8,8,8,9,8,9,8,7,7,8,8,9,9,10,9,8,8,9,9,9,9,10] },
  13: { codes: [1,5,14,21,34,51,46,71,42,52,68,52,67,44,43,19,3,4,12,19,31,26,44,33,31,24,32,24,31,35,22,14,15,13,23,36,59,49,77,65,29,40,30,40,27,33,42,16,22,20,37,61,56,79,73,64,43,76,56,37,26,31,25,14,35,16,60,57,97,75,114,91,54,73,55,41,48,53,23,24,58,27,50,96,76,70,93,84,77,58,79,29,74,49,41,17,47,45,78,74,115,94,90,79,69,83,71,50,59,38,36,15,72,34,56,95,92,85,91,90,86,73,77,65,51,44,43,42,43,20,30,44,55,78,72,87,78,61,46,54,37,30,20,16,53,25,41,37,44,59,54,81,66,76,57,54,37,18,39,11,35,33,31,57,42,82,72,80,47,58,55,21,22,26,38,22,53,25,23,38,70,60,51,36,55,26,34,23,27,14,9,7,34,32,28,39,49,75,30,52,48,40,52,28,18,17,9,5,45,21,34,64,56,50,49,45,31,19,12,15,10,7,6,3,48,23,20,39,36,35,53,21,16,23,13,10,6,1,4,2,16,15,17,27,25,20,29,11,17,12,16,8,1,1,0,1],
    lens: [1,4,6,7,8,9,9,10,9,10,11,11,12,12,13,13,3,4,6,7,8,8,9,9,9,9,10,10,11,12,12,12,6,6,7,8,9,9,10,10,9,10,10,11,11,12,13,13,7,7,8,9,9,10,10,10,10,11,11,11,11,12,13,13,8,7,9,9,10,10,11,11,10,11,11,12,12,13,13,14,9,8,9,10,10,10,11,11,11,11,12,11,13,13,14,14,9,9,10,10,11,11,11,11,11,12,12,12,13,13,14,14,10,9,10,11,11,11,12,12,12,12,13,13,13,14,16,16,9,8,9,10,10,11,11,12,12,12,12,13,13,14,15,15,10,9,10,10,11,11,11,13,12,13,13,14,14,14,16,15,10,10,10,11,11,12,12,13,12,13,14,13,14,15,16,17,11,10,10,11,12,12,12,12,13,13,13,14,15,15,15,16,11,11,11,12,12,13,12,13,14,14,15,15,15,16,16,16,12,11,12,13,13,13,14,14,14,14,14,15,16,15,16,16,13,12,12,13,13,13,15,14,14,17,15,15,15,17,16,16,12,12,13,14,14,14,15,14,15,15,16,16,19,18,19,16] },
  15: { codes: [7,12,18,53,47,76,124,108,89,123,108,119,107,81,122,63,13,5,16,27,46,36,61,51,42,70,52,83,65,41,59,36,19,17,15,24,41,34,59,48,40,64,50,78,62,80,56,33,29,28,25,43,39,63,55,93,76,59,93,72,54,75,50,29,52,22,42,40,67,57,95,79,72,57,89,69,49,66,46,27,77,37,35,66,58,52,91,74,62,48,79,63,90,62,40,38,125,32,60,56,50,92,78,65,55,87,71,51,73,51,70,30,109,53,49,94,88,75,66,122,91,73,56,42,64,44,21,25,90,43,41,77,73,63,56,92,77,66,47,67,48,53,36,20,71,34,67,60,58,49,88,76,67,106,71,54,38,39,23,15,109,53,51,47,90,82,58,57,48,72,57,41,23,27,62,9,86,42,40,37,70,64,52,43,70,55,42,25,29,18,11,11,118,68,30,55,50,46,74,65,49,39,24,16,22,13,14,7,91,44,39,38,34,63,52,45,31,52,28,19,14,8,9,3,123,60,58,53,47,43,32,22,37,24,17,12,15,10,2,1,71,37,34,30,28,20,17,26,21,16,10,6,8,6,2,0],
    lens: [3,4,5,7,7,8,9,9,9,10,10,11,11,11,12,13,4,3,5,6,7,7,8,8,8,9,9,10,10,10,11,11,5,5,5,6,7,7,8,8,8,9,9,10,10,11,11,11,6,6,6,7,7,8,8,9,9,9,10,10,10,11,11,11,7,6,7,7,8,8,9,9,9,9,10,10,10,11,11,11,8,7,7,8,8,8,9,9,9,9,10,10,11,11,11,12,9,7,8,8,8,9,9,9,9,10,10,10,11,11,12,12,9,8,8,9,9,9,9,10,10,10,10,10,11,11,11,12,9,8,8,9,9,9,9,10,10,10,10,11,11,12,12,12,9,8,9,9,9,9,10,10,10,11,11,11,11,12,12,12,10,9,9,9,10,10,10,10,10,11,11,11,11,12,13,12,10,9,9,9,10,10,10,10,11,11,11,11,12,12,12,13,11,10,9,10,10,10,11,11,11,11,11,11,12,12,13,13,11,10,10,10,10,11,11,11,11,12,12,12,12,12,13,13,12,11,11,11,11,11,11,11,12,12,12,12,13,13,12,13,12,11,11,11,11,11,11,12,12,12,12,12,13,13,13,13] },
  16: { codes: [1,5,14,44,74,63,110,93,172,149,138,242,225,195,376,17,3,4,12,20,35,62,53,47,83,75,68,119,201,107,207,9,15,13,23,38,67,58,103,90,161,72,127,117,110,209,206,16,45,21,39,69,64,114,99,87,158,140,252,212,199,387,365,26,75,36,68,65,115,101,179,164,155,264,246,226,395,382,362,9,66,30,59,56,102,185,173,265,142,253,232,400,388,378,445,16,111,54,52,100,184,178,160,133,257,244,228,217,385,366,715,10,98,48,91,88,165,157,148,261,248,407,397,372,380,889,884,8,85,84,81,159,156,143,260,249,427,401,392,383,727,713,708,7,154,76,73,141,131,256,245,426,406,394,384,735,359,710,352,11,139,129,67,125,247,233,229,219,393,743,737,720,885,882,439,4,243,120,118,115,227,223,396,746,742,736,721,712,706,223,436,6,202,224,222,218,216,389,386,381,364,888,443,707,440,437,1728,4,747,211,210,208,370,379,734,723,714,1735,883,877,876,3459,865,2,377,369,102,187,726,722,358,711,709,866,1734,871,3458,870,434,0,12,10,7,11,10,17,11,9,13,12,10,7,5,3,1,3],
    lens: [1,4,6,8,9,9,10,10,11,11,11,12,12,12,13,9,3,4,6,7,8,9,9,9,10,10,10,11,12,11,12,8,6,6,7,8,9,9,10,10,11,10,11,11,11,12,12,9,8,7,8,9,9,10,10,10,11,11,12,12,12,13,13,10,9,8,9,9,10,10,11,11,11,12,12,12,13,13,13,9,9,8,9,9,10,11,11,12,11,12,12,13,13,13,14,10,10,9,9,10,11,11,11,11,12,12,12,12,13,13,14,10,10,9,10,10,11,11,11,12,12,13,13,13,13,15,15,10,10,10,10,11,11,11,12,12,13,13,13,13,14,14,14,10,11,10,10,11,11,12,12,13,13,13,13,14,13,14,13,11,11,11,10,11,12,12,12,12,13,14,14,14,15,15,14,10,12,11,11,11,12,12,13,14,14,14,14,14,14,13,14,11,12,12,12,12,12,13,13,13,13,15,14,14,14,14,16,11,14,12,12,12,13,13,14,14,14,16,15,15,15,17,15,11,13,13,11,12,14,14,13,14,14,15,16,15,17,15,14,11,9,8,8,9,9,10,10,10,11,11,11,11,11,11,11,8] },
  24: { codes: [15,13,46,80,146,262,248,434,426,669,653,649,621,517,1032,88,14,12,21,38,71,130,122,216,209,198,327,345,319,297,279,42,47,22,41,74,68,128,120,221,207,194,182,340,315,295,541,18,81,39,75,70,134,125,116,220,204,190,178,325,311,293,271,16,147,72,69,135,127,118,112,210,200,188,352,323,306,285,540,14,263,66,129,126,119,114,214,202,192,180,341,317,301,281,262,12,249,123,121,117,113,215,206,195,185,347,330,308,291,272,520,10,435,115,111,109,211,203,196,187,353,332,313,298,283,531,381,17,427,212,208,205,201,193,186,177,169,320,303,286,268,514,377,16,335,199,197,191,189,181,174,333,321,305,289,275,521,379,371,11,668,184,183,179,175,344,331,314,304,290,277,530,383,373,366,10,652,346,171,168,164,318,309,299,287,276,263,513,375,368,362,6,648,322,316,312,307,302,292,284,269,261,512,376,370,364,359,4,620,300,296,294,288,282,273,266,515,380,374,369,365,361,357,2,1033,280,278,274,267,264,259,382,378,372,367,363,360,358,356,0,43,20,19,17,15,13,11,9,7,6,4,7,5,3,1,3],
    lens: [4,4,6,7,8,9,9,10,10,11,11,11,11,11,12,9,4,4,5,6,7,8,8,9,9,9,10,10,10,10,10,8,6,5,6,7,7,8,8,9,9,9,9,10,10,10,11,7,7,6,7,7,8,8,8,9,9,9,9,10,10,10,10,7,8,7,7,8,8,8,8,9,9,9,10,10,10,10,11,7,9,7,8,8,8,8,9,9,9,9,10,10,10,10,10,7,9,8,8,8,8,9,9,9,9,10,10,10,10,10,11,7,10,8,8,8,9,9,9,9,10,10,10,10,10,11,11,8,10,9,9,9,9,9,9,9,9,10,10,10,10,11,11,8,10,9,9,9,9,9,9,10,10,10,10,10,11,11,11,8,11,9,9,9,9,10,10,10,10,10,10,11,11,11,11,8,11,10,9,9,9,10,10,10,10,10,10,11,11,11,11,8,11,10,10,10,10,10,10,10,10,10,11,11,11,11,11,8,11,10,10,10,10,10,10,10,11,11,11,11,11,11,11,8,12,10,10,10,10,10,10,11,11,11,11,11,11,11,11,8,8,7,7,7,7,7,7,7,7,7,7,8,8,8,8,4] },
  32: { codes: [1,5,4,5,6,5,4,4,7,3,6,0,7,2,3,1],
    lens: [1,4,4,5,4,6,5,6,4,5,5,6,5,6,6,6] },
  33: { codes: [15,14,13,12,11,10,9,8,7,6,5,4,3,2,1,0],
    lens: [4,4,4,4,4,4,4,4,4,4,4,4,4,4,4,4] },
};
const HUFF_SHAPE = [
  null, [1, 2, 0], [2, 3, 0], [3, 3, 0], null, [5, 4, 0], [6, 4, 0], [7, 6, 0], [8, 6, 0], [9, 6, 0], [10, 8, 0], [11, 8, 0], [12, 8, 0], [13, 16, 0], null, [15, 16, 0], [16, 16, 1], [16, 16, 2], [16, 16, 3], [16, 16, 4], [16, 16, 6], [16, 16, 8], [16, 16, 10], [16, 16, 13], [24, 16, 4], [24, 16, 5], [24, 16, 6], [24, 16, 7], [24, 16, 8], [24, 16, 9], [24, 16, 11], [24, 16, 13], [32, 1, 0], [33, 1, 0],
];
const EN_WINDOW_HALF = [0,-1,-1,-1,-1,-1,-1,-2,-2,-2,-2,-3,-3,-4,-4,-5,-5,-6,-7,-7,-8,-9,-10,-11,-13,-14,-16,-17,-19,-21,-24,-26,-29,-31,-35,-38,-41,-45,-49,-53,-58,-63,-68,-73,-79,-85,-91,-97,-104,-111,-117,-125,-132,-139,-147,-154,-161,-169,-176,-183,-190,-196,-202,-208,213,218,222,225,227,228,228,227,224,221,215,208,200,189,177,163,146,127,106,83,57,29,-2,-36,-72,-111,-153,-197,-244,-294,-347,-401,-459,-519,-581,-645,-711,-779,-848,-919,-991,-1064,-1137,-1210,-1283,-1356,-1428,-1498,-1567,-1634,-1698,-1759,-1817,-1870,-1919,-1962,-2001,-2032,-2057,-2075,-2085,-2087,-2080,-2063,2037,2000,1952,1893,1822,1739,1644,1535,1414,1280,1131,970,794,605,402,185,-45,-288,-545,-814,-1095,-1388,-1692,-2006,-2330,-2663,-3004,-3351,-3705,-4063,-4425,-4788,-5153,-5517,-5879,-6237,-6589,-6935,-7271,-7597,-7910,-8209,-8491,-8755,-8998,-9219,-9416,-9585,-9727,-9838,-9916,-9959,-9966,-9935,-9863,-9750,-9592,-9389,-9139,-8840,-8492,-8092,-7640,-7134,6574,5959,5288,4561,3776,2935,2037,1082,70,-998,-2122,-3300,-4533,-5818,-7154,-8540,-9975,-11455,-12980,-14548,-16155,-17799,-19478,-21189,-22929,-24694,-26482,-28289,-30112,-31947,-33791,-35640,-37489,-39336,-41176,-43006,-44821,-46617,-48390,-50137,-51853,-53534,-55178,-56778,-58333,-59838,-61289,-62684,-64019,-65290,-66494,-67629,-68692,-69679,-70590,-71420,-72169,-72835,-73415,-73908,-74313,-74630,-74856,-74992,75038];

// --- MP3 -------------------------------------------------------------------------
//
// MPEG-1 Layer III at constant bit rate: the 32 band polyphase filter bank and
// the 36 point MDCT of ISO/IEC 11172-3, a power-law quantiser with one global
// gain per granule, Huffman coding with the standard's tables, and plain frames
// with 0xFFFB headers. Blocks are always long, scale factors are zero and there
// is no bit reservoir: a baseline encoder that every player decodes.

export const MP3_BITRATES = [32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320];
export const MP3_SAMPLE_RATES = [44100, 48000, 32000];

const MP3_FRAME_SIZE = 1152;
const MP3_ENCODER_DELAY = 528;
const MP3_DECODER_DELAY = 529;
const MP3_MAX_IX = 8206;
const COST_INF = 1 << 24;

const SFB_LONG = [
  [0, 4, 8, 12, 16, 20, 24, 30, 36, 44, 52, 62, 74, 90, 110, 134, 162, 196, 238, 288, 342, 418, 576],
  [0, 4, 8, 12, 16, 20, 24, 30, 36, 42, 50, 60, 72, 88, 106, 128, 156, 190, 230, 276, 330, 384, 576],
  [0, 4, 8, 12, 16, 20, 24, 30, 36, 44, 54, 66, 82, 102, 126, 156, 194, 240, 296, 364, 448, 550, 576],
];

const HUFF = HUFF_SHAPE.map((shape) => (shape ? { xlen: shape[1], linbits: shape[2], codes: HUFF_DATA[shape[0]].codes, lens: HUFF_DATA[shape[0]].lens } : null));

const MP3_WINDOW = new Float64Array(512);
const MP3_MATRIX = new Float64Array(32 * 64);
const MP3_COS72 = new Float64Array(144);
const MP3_MDCT_WIN = new Float64Array(36);
const MP3_CS = new Float64Array(8);
const MP3_CA = new Float64Array(8);
const MP3_GAIN = new Float64Array(256);

(() => {
  for (let i = 0; i <= 256; i++) {
    let v = EN_WINDOW_HALF[i] / 2097152;
    MP3_WINDOW[i] = v;
    if (i !== 0) {
      if (i & 63) v = -v;
      MP3_WINDOW[512 - i] = v;
    }
  }
  const cos64 = new Float64Array(128);
  for (let m = 0; m < 128; m++) cos64[m] = detCos(m * (Math.PI / 64));
  for (let k = 0; k < 32; k++) {
    for (let i = 0; i < 64; i++) {
      let m = (2 * k + 1) * (i - 16);
      if (m < 0) m = -m;
      MP3_MATRIX[k * 64 + i] = cos64[m % 128];
    }
  }
  for (let m = 0; m < 144; m++) MP3_COS72[m] = detCos(m * (Math.PI / 72));
  for (let i = 0; i < 36; i++) {
    let m = 35 - 2 * i;
    if (m < 0) m = -m;
    MP3_MDCT_WIN[i] = MP3_COS72[m];
  }
  [-0.6, -0.535, -0.33, -0.185, -0.095, -0.041, -0.0142, -0.0037].forEach((c, i) => {
    const d = Math.sqrt(1 + c * c);
    MP3_CS[i] = 1 / d;
    MP3_CA[i] = c / d;
  });
  const base = Math.sqrt(Math.sqrt(Math.sqrt(Math.sqrt(2))));
  const pow16 = new Float64Array(16);
  pow16[0] = 1;
  for (let j = 1; j < 16; j++) pow16[j] = pow16[j - 1] * base;
  for (let g = 0; g < 256; g++) {
    const e = -3 * (g - 210);
    MP3_GAIN[g] = pow2(e >> 4) * pow16[e & 15];
  }
})();

const mp3FrameBytes = (kbps, rate, padding) => Math.floor((144 * kbps * 1000) / rate) + padding;

const BEST_TABLES = [1, 2, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31];

function tableLimit(t) {
  const h = HUFF[t];
  return h.linbits > 0 ? 15 + (1 << h.linbits) - 1 : h.xlen - 1;
}

// pairCost is the bits of coding a pair of magnitudes with a table, or COST_INF.
function pairCost(t, x, y) {
  const h = HUFF[t];
  if (h.linbits === 0) {
    if (x >= h.xlen || y >= h.xlen) return COST_INF;
    return h.lens[x * h.xlen + y] + (x !== 0 ? 1 : 0) + (y !== 0 ? 1 : 0);
  }
  let c = 0;
  if (x > 14) { x = 15; c += h.linbits; }
  if (y > 14) { y = 15; c += h.linbits; }
  return c + h.lens[x * 16 + y] + (x !== 0 ? 1 : 0) + (y !== 0 ? 1 : 0);
}

function newGranule() {
  return { ix: new Int32Array(576), neg: new Uint8Array(576), gain: 0, bigValues: 0, count1: 0, region0: 0, region1: 0, tables: [0, 0, 0], count1Table: 0, bits: 0 };
}

export class Mp3Encoder {
  constructor(rate, channels, kbps) {
    this.rate = rate;
    this.channels = channels;
    this.kbps = kbps;
    this.rateIdx = MP3_SAMPLE_RATES.indexOf(rate);
    const b = MP3_BITRATES.indexOf(kbps);
    if (this.rateIdx < 0) fail('MP3 needs a sample rate of 32, 44.1 or 48 kHz');
    if (b < 0) fail('MP3 needs a bit rate of 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256 or 320 kbps');
    this.bitrateIdx = b + 1;
    if (channels !== 1 && channels !== 2) fail('the audio must have one or two channels');
    this.sfb = SFB_LONG[this.rateIdx];
    this.x = [new Float64Array(512), new Float64Array(512)];
    this.prev = [new Float64Array(32 * 18), new Float64Array(32 * 18)];
    this.acc = 0;
    this.y = new Float64Array(64);
    this.sub = new Float64Array(18 * 32);
    this.tmp = new Float64Array(36);
  }

  // analyze feeds 32 samples to the polyphase filter bank of a channel.
  analyze(ch, input, at, out, outAt) {
    const x = this.x[ch];
    x.copyWithin(32, 0, 480);
    for (let i = 0; i < 32; i++) x[31 - i] = input[at + i];
    const y = this.y;
    for (let i = 0; i < 64; i++) {
      let sum = 0;
      for (let j = 0; j < 8; j++) sum += MP3_WINDOW[i + 64 * j] * x[i + 64 * j];
      y[i] = sum;
    }
    for (let k = 0; k < 32; k++) {
      let sum = 0;
      const row = k * 64;
      for (let i = 0; i < 64; i++) sum += MP3_MATRIX[row + i] * y[i];
      out[outAt + k] = sum;
    }
  }

  // granuleSpectrum turns 576 samples of a channel into 576 spectral lines.
  granuleSpectrum(ch, input, at, xr) {
    const sub = this.sub; // [slot * 32 + band]
    for (let slot = 0; slot < 18; slot++) this.analyze(ch, input, at + slot * 32, sub, slot * 32);
    for (let slot = 1; slot < 18; slot += 2) {
      for (let sb = 1; sb < 32; sb += 2) sub[slot * 32 + sb] = -sub[slot * 32 + sb];
    }
    const prev = this.prev[ch];
    const z = this.tmp;
    for (let sb = 0; sb < 32; sb++) {
      for (let i = 0; i < 18; i++) {
        z[i] = MP3_MDCT_WIN[i] * prev[sb * 18 + i];
        z[18 + i] = MP3_MDCT_WIN[18 + i] * sub[i * 32 + sb];
      }
      for (let k = 0; k < 18; k++) {
        let sum = 0;
        for (let i = 0; i < 36; i++) sum += z[i] * MP3_COS72[((2 * i + 19) * (2 * k + 1)) % 144];
        xr[sb * 18 + k] = sum * (1 / 9);
      }
      for (let i = 0; i < 18; i++) prev[sb * 18 + i] = sub[i * 32 + sb];
    }
    for (let sb = 1; sb < 32; sb++) {
      for (let i = 0; i < 8; i++) {
        const up = xr[sb * 18 - 1 - i];
        const down = xr[sb * 18 + i];
        xr[sb * 18 - 1 - i] = up * MP3_CS[i] + down * MP3_CA[i];
        xr[sb * 18 + i] = down * MP3_CS[i] - up * MP3_CA[i];
      }
    }
  }

  // plan chooses the Huffman coding of the quantised values.
  plan(g) {
    const ix = g.ix;
    let end = 576;
    while (end > 0 && ix[end - 1] === 0) end--;
    let k = end;
    while (k > 0 && ix[k - 1] <= 1) k--;
    let bv2 = (k + 1) & ~1;
    let n1 = end > bv2 ? Math.floor((end - bv2 + 3) / 4) : 0;
    if (bv2 + 4 * n1 > 576) {
      bv2 += 2;
      n1 = end > bv2 ? Math.floor((end - bv2 + 3) / 4) : 0;
    }
    g.bigValues = bv2 / 2;
    g.count1 = n1;
    g.tables = [0, 0, 0];
    g.region0 = 0;
    g.region1 = 0;
    g.bits = 0;

    const sfb = this.sfb;
    const bandMax = new Array(22).fill(0);
    let globalMax = 0;
    for (let b = 0; b < 22; b++) {
      const hi = Math.min(sfb[b + 1], bv2);
      for (let i = sfb[b]; i < hi; i++) bandMax[b] = Math.max(bandMax[b], ix[i]);
      globalMax = Math.max(globalMax, bandMax[b]);
    }
    const prefix = new Array(32);
    const candidates = globalMax <= 15 ? BEST_TABLES.slice(0, 13) : BEST_TABLES;
    for (const t of candidates) {
      const limit = tableLimit(t);
      const row = new Array(23).fill(0);
      for (let b = 0; b < 22; b++) {
        let c = 0;
        if (bandMax[b] > limit) {
          c = COST_INF;
        } else {
          const hi = Math.min(sfb[b + 1], bv2);
          for (let i = sfb[b]; i < hi; i += 2) c += pairCost(t, ix[i], ix[i + 1]);
        }
        row[b + 1] = row[b] + c;
      }
      prefix[t] = row;
    }
    const regionCost = (from, to) => {
      let zero = true;
      for (let b = from; b < to; b++) if (bandMax[b] !== 0) zero = false;
      if (zero) return [0, 0];
      let best = COST_INF;
      let table = 0;
      for (const t of candidates) {
        const c = prefix[t][to] - prefix[t][from];
        if (c < best) { best = c; table = t; }
      }
      return [best, table];
    };
    let bestBits = bv2 === 0 ? 0 : -1;
    for (let r0 = 0; r0 < 16 && bestBits !== 0; r0++) {
      for (let r1 = 0; r1 < 8; r1++) {
        const b1 = r0 + 1;
        const b2 = r0 + r1 + 2;
        if (b2 > 22) break;
        const [c0, t0] = regionCost(0, b1);
        const [c1, t1] = regionCost(b1, b2);
        const [c2, t2] = regionCost(b2, 22);
        const total = c0 + c1 + c2;
        if (total < COST_INF && (bestBits < 0 || total < bestBits)) {
          bestBits = total;
          g.region0 = r0;
          g.region1 = r1;
          g.tables = [t0, t1, t2];
        }
      }
    }
    if (bestBits < 0) {
      g.bits = COST_INF;
      return;
    }
    let bits = bestBits;
    let costA = 0;
    let costB = 0;
    const lens32 = HUFF[32].lens;
    for (let i = bv2; i < bv2 + 4 * n1; i += 4) {
      const idx = ix[i] + (ix[i + 1] << 1) + (ix[i + 2] << 2) + (ix[i + 3] << 3);
      const signs = (ix[i] !== 0 ? 1 : 0) + (ix[i + 1] !== 0 ? 1 : 0) + (ix[i + 2] !== 0 ? 1 : 0) + (ix[i + 3] !== 0 ? 1 : 0);
      costA += lens32[idx] + signs;
      costB += 4 + signs;
    }
    if (costB < costA) {
      g.count1Table = 1;
      bits += costB;
    } else {
      g.count1Table = 0;
      bits += costA;
    }
    g.bits = bits;
  }

  // encodeGranule finds the finest quantiser whose Huffman coding fits the budget.
  encodeGranule(xr, budget, g) {
    const a = new Float64Array(576);
    for (let i = 0; i < 576; i++) {
      g.neg[i] = xr[i] < 0 ? 1 : 0;
      const s = Math.sqrt(Math.abs(xr[i]));
      a[i] = s * Math.sqrt(s);
    }
    const fits = (gain) => {
      const f = MP3_GAIN[gain];
      for (let i = 0; i < 576; i++) {
        const v = Math.floor(a[i] * f + 0.4054);
        if (v > MP3_MAX_IX) return false;
        g.ix[i] = v;
      }
      this.plan(g);
      return g.bits <= budget;
    };
    let lo = 0;
    let hi = 255;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (fits(mid)) hi = mid;
      else lo = mid + 1;
    }
    fits(lo);
    g.gain = lo;
  }

  writeGranule(w, g) {
    const ix = g.ix;
    const put = (from, to, t) => {
      const h = HUFF[t];
      for (let i = from; i < to; i += 2) {
        const x = ix[i];
        const y = ix[i + 1];
        if (h.linbits === 0) {
          const idx = x * h.xlen + y;
          w.put(h.codes[idx], h.lens[idx]);
          if (x !== 0) w.put(g.neg[i], 1);
          if (y !== 0) w.put(g.neg[i + 1], 1);
          continue;
        }
        const idx = Math.min(x, 15) * 16 + Math.min(y, 15);
        w.put(h.codes[idx], h.lens[idx]);
        if (x > 14) w.put(x - 15, h.linbits);
        if (x !== 0) w.put(g.neg[i], 1);
        if (y > 14) w.put(y - 15, h.linbits);
        if (y !== 0) w.put(g.neg[i + 1], 1);
      }
    };
    const bv2 = g.bigValues * 2;
    const start1 = Math.min(this.sfb[g.region0 + 1], bv2);
    const start2 = Math.min(this.sfb[g.region0 + g.region1 + 2], bv2);
    if (g.tables[0] !== 0) put(0, start1, g.tables[0]);
    if (g.tables[1] !== 0) put(start1, start2, g.tables[1]);
    if (g.tables[2] !== 0) put(start2, bv2, g.tables[2]);
    const h = HUFF[32 + g.count1Table];
    for (let i = bv2; i < bv2 + 4 * g.count1; i += 4) {
      const idx = ix[i] + (ix[i + 1] << 1) + (ix[i + 2] << 2) + (ix[i + 3] << 3);
      w.put(h.codes[idx], h.lens[idx]);
      for (let j = 0; j < 4; j++) if (ix[i + j] !== 0) w.put(g.neg[i + j], 1);
    }
  }

  // encodeFrame encodes the next 1152 samples of every channel into one frame.
  // pcm is one array per channel and from is where the frame starts in it;
  // samples past the end count as silence.
  encodeFrame(pcm, from) {
    let padding = 0;
    this.acc += (144 * this.kbps * 1000) % this.rate;
    if (this.acc >= this.rate) {
      this.acc -= this.rate;
      padding = 1;
    }
    const frameBytes = mp3FrameBytes(this.kbps, this.rate, padding);
    const sideBytes = this.channels === 1 ? 17 : 32;
    const mainBits = (frameBytes - 4 - sideBytes) * 8;
    const block = new Float32Array(576);
    const grs = [[newGranule(), newGranule()], [newGranule(), newGranule()]];
    const xr = new Float64Array(576);
    let slots = 2 * this.channels;
    let remaining = mainBits;
    for (let gr = 0; gr < 2; gr++) {
      for (let ch = 0; ch < this.channels; ch++) {
        const src = pcm[ch];
        const at = from + gr * 576;
        block.fill(0);
        if (at < src.length) block.set(src.subarray(at, Math.min(at + 576, src.length)));
        this.granuleSpectrum(ch, block, 0, xr);
        const budget = Math.min(Math.floor(remaining / slots), 4095);
        this.encodeGranule(xr, budget, grs[gr][ch]);
        remaining -= grs[gr][ch].bits;
        slots--;
      }
    }
    const w = new BitWriter(frameBytes);
    mp3Header(w, this.bitrateIdx, this.rateIdx, padding, this.channels);
    w.put(0, 9);
    w.put(0, this.channels === 1 ? 5 : 3);
    w.put(0, 4 * this.channels);
    for (let gr = 0; gr < 2; gr++) {
      for (let ch = 0; ch < this.channels; ch++) {
        const g = grs[gr][ch];
        w.put(g.bits, 12);
        w.put(g.bigValues, 9);
        w.put(g.gain, 8);
        w.put(0, 4);
        w.put(0, 1);
        for (const t of g.tables) w.put(t, 5);
        w.put(g.region0, 4);
        w.put(g.region1, 3);
        w.put(0, 1);
        w.put(0, 1);
        w.put(g.count1Table, 1);
      }
    }
    for (let gr = 0; gr < 2; gr++) for (let ch = 0; ch < this.channels; ch++) this.writeGranule(w, grs[gr][ch]);
    w.align();
    const out = new Uint8Array(frameBytes);
    out.set(w.bytes());
    return out;
  }
}

function mp3Header(w, bitrateIdx, rateIdx, padding, channels) {
  w.put(0xfffb, 16);
  w.put(bitrateIdx, 4);
  w.put(rateIdx, 2);
  w.put(padding, 1);
  w.put(0, 1);
  w.put(channels === 1 ? 3 : 0, 2);
  w.put(0, 2);
  w.put(0, 1);
  w.put(1, 1);
  w.put(0, 2);
}

// mp3InfoFrame builds the first frame of a file: silence that carries an
// "Info" header with the number of frames and bytes and the delay and padding,
// so that players play exactly the audio that was encoded.
function mp3InfoFrame(kbps, rate, channels, audioFrames, audioBytes, samples) {
  const rateIdx = Math.max(0, MP3_SAMPLE_RATES.indexOf(rate));
  const bitrateIdx = MP3_BITRATES.indexOf(kbps) + 1;
  const size = mp3FrameBytes(kbps, rate, 0);
  const sideBytes = channels === 1 ? 17 : 32;
  if (size < 4 + sideBytes + 4 + 4 + 4 + 4 + 100 + 4 + 36) return null;
  const w = new BitWriter(size);
  mp3Header(w, bitrateIdx, rateIdx, 0, channels);
  w.zeros(sideBytes * 8);
  for (const c of ascii('Info')) w.put(c, 8);
  w.put(0xf, 32);
  w.put(audioFrames, 32);
  w.put(size + audioBytes, 32);
  for (let i = 0; i < 100; i++) w.put(Math.floor((i * 256) / 100), 8);
  w.put(0, 32);
  for (const c of ascii('LAME-LU01')) w.put(c, 8);
  w.put(1, 8);
  w.put(0, 8);
  w.zeros(64);
  w.put(0, 8);
  w.put(Math.min(kbps, 255), 8);
  const padding = audioFrames * MP3_FRAME_SIZE - MP3_ENCODER_DELAY - samples;
  w.put(MP3_ENCODER_DELAY * 4096 + padding, 24);
  w.put(0, 8);
  w.put(0, 8);
  w.put(0, 16);
  w.put(size + audioBytes, 32);
  w.put(0, 16);
  w.put(0, 16);
  const out = new Uint8Array(size);
  out.set(w.bytes());
  return out;
}

// mp3Frames returns how many audio frames encodeMP3 writes for a number of samples.
export function mp3Frames(samples) {
  return Math.floor((samples + MP3_ENCODER_DELAY + MP3_DECODER_DELAY + MP3_FRAME_SIZE - 1) / MP3_FRAME_SIZE);
}

// encodeMP3 writes an MP3 file of 1 or 2 channels at constant bit rate.
// onProgress(done, total) is called between frames; when it returns a promise
// the encoder waits for it, so that a page stays responsive. The encoder is
// async for that reason only: the bytes do not depend on it.
export async function encodeMP3(ch, rate, kbps, onProgress) {
  const n = frames(ch);
  const enc = new Mp3Encoder(rate, ch.length, kbps);
  const total = mp3Frames(n);
  const music = [];
  let musicBytes = 0;
  for (let f = 0; f < total; f++) {
    const frame = enc.encodeFrame(ch, f * MP3_FRAME_SIZE);
    music.push(frame);
    musicBytes += frame.length;
    if (onProgress && f % 16 === 15) await onProgress(f + 1, total);
  }
  const body = concat(music);
  const info = mp3InfoFrame(kbps, rate, ch.length, total, musicBytes, n);
  if (!info) return body;
  const side = ch.length === 1 ? 17 : 32;
  const crcAt = 4 + side + 4 + 4 + 4 + 4 + 100 + 4 + 36 - 4;
  const music16 = crc16ARC(body);
  info[crcAt] = music16 >> 8;
  info[crcAt + 1] = music16 & 255;
  const tag16 = crc16ARC(info.subarray(0, crcAt + 2));
  info[crcAt + 2] = tag16 >> 8;
  info[crcAt + 3] = tag16 & 255;
  return concat([info, body]);
}

// mp3Table describes table t of Layer III Huffman coding, for tests.
export function mp3Table(t) {
  const h = HUFF[t];
  return h ? { xlen: h.xlen, linbits: h.linbits, codes: h.codes, lens: h.lens } : null;
}

// mp3WindowHalf returns the first 257 coefficients of the analysis window, times 2^21.
export const mp3WindowHalf = () => EN_WINDOW_HALF;

// --- Opus in Ogg and WebM --------------------------------------------------------

const OPUS_FRAME_SAMPLES = [
  480, 960, 1920, 2880, 480, 960, 1920, 2880, 480, 960, 1920, 2880, 480, 960, 480, 960,
  120, 240, 480, 960, 120, 240, 480, 960, 120, 240, 480, 960, 120, 240, 480, 960,
];
const OPUS_VENDOR = 'LibreUtils';

// opusPacketSamples returns how many samples at 48 kHz a packet holds, or 0 if
// it is not a valid packet.
export function opusPacketSamples(p) {
  if (p.length === 0) return 0;
  const size = OPUS_FRAME_SAMPLES[p[0] >> 3];
  switch (p[0] & 3) {
    case 0: return size;
    case 1:
    case 2: return 2 * size;
    default: break;
  }
  if (p.length < 2) return 0;
  const count = p[1] & 0x3f;
  if (count === 0 || count * size > 5760) return 0;
  return count * size;
}

// A stream is { channels, inputRate, preSkip, serial, packets: Uint8Array[], samples }.
function validateOpus(s) {
  if (!(s.channels >= 1 && s.channels <= 2)) fail('the audio must have one or two channels');
  if (!s.packets.length) fail('the audio has no samples');
  let total = 0;
  for (const p of s.packets) {
    const n = opusPacketSamples(p);
    if (n === 0) fail('a packet is not a valid Opus packet');
    total += n;
  }
  if (!(s.samples > 0) || s.preSkip + s.samples > total) fail('the Opus packets hold less audio than the stream says');
  return total;
}

function opusHead(s) {
  return concat([ascii('OpusHead'), Uint8Array.of(1, s.channels), le16(s.preSkip), le32(s.inputRate), le16(0), Uint8Array.of(0)]);
}

const opusTags = () => concat([ascii('OpusTags'), le32(OPUS_VENDOR.length), ascii(OPUS_VENDOR), le32(0)]);

const OGG_TABLE = (() => {
  const t = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = (i << 24) >>> 0;
    for (let k = 0; k < 8; k++) c = c & 0x80000000 ? ((c << 1) ^ 0x04c11db7) >>> 0 : (c << 1) >>> 0;
    t[i] = c;
  }
  return t;
})();

function oggCRC(b) {
  let crc = 0;
  for (let i = 0; i < b.length; i++) crc = ((crc << 8) ^ OGG_TABLE[((crc >>> 24) ^ b[i]) & 255]) >>> 0;
  return crc;
}

function oggPage(kind, granule, serial, seq, packets) {
  const lacing = [];
  for (const p of packets) {
    let n = p.length;
    for (; n >= 255; n -= 255) lacing.push(255);
    lacing.push(n);
  }
  const head = concat([ascii('OggS'), Uint8Array.of(0, kind), le32(granule % 4294967296), le32(Math.floor(granule / 4294967296)),
    le32(serial), le32(seq), Uint8Array.of(0, 0, 0, 0, lacing.length), Uint8Array.from(lacing)]);
  const page = concat([head, ...packets]);
  page.set(le32(oggCRC(page)), 22);
  return page;
}

// muxOgg writes the packets as an Ogg Opus file (RFC 7845).
export function muxOgg(s) {
  validateOpus(s);
  const parts = [oggPage(0x02, 0, s.serial, 0, [opusHead(s)]), oggPage(0, 0, s.serial, 1, [opusTags()])];
  let seq = 2;
  let pos = 0;
  for (let i = 0; i < s.packets.length;) {
    const page = [];
    let segments = 0;
    let size = 0;
    while (i < s.packets.length) {
      const p = s.packets[i];
      const need = Math.floor(p.length / 255) + 1;
      if (page.length > 0 && (segments + need > 255 || size >= 4096)) break;
      page.push(p);
      segments += need;
      size += p.length;
      pos += opusPacketSamples(p);
      i++;
    }
    let kind = 0;
    let granule = s.preSkip + pos;
    if (i === s.packets.length) {
      kind = 0x04;
      granule = s.preSkip + s.samples;
    }
    parts.push(oggPage(kind, granule, s.serial, seq, page));
    seq++;
  }
  return concat(parts);
}

function ebmlVint(n) {
  let length = 1;
  while (n >= 2 ** (7 * length) - 1) length++;
  const b = new Uint8Array(length);
  for (let i = length - 1; i >= 0; i--) {
    b[i] = n % 256;
    n = Math.floor(n / 256);
  }
  b[0] |= 0x80 >> (length - 1);
  return b;
}

function ebmlElem(id, ...body) {
  const idBytes = [];
  for (let shift = 24; shift >= 0; shift -= 8) {
    const v = Math.floor(id / 2 ** shift) & 255;
    if (v !== 0 || idBytes.length > 0) idBytes.push(v);
  }
  let size = 0;
  for (const p of body) size += p.length;
  return concat([Uint8Array.from(idBytes), ebmlVint(size), ...body]);
}

function ebmlUintBytes(n, width) {
  const b = new Uint8Array(width);
  for (let i = width - 1; i >= 0; i--) {
    b[i] = n % 256;
    n = Math.floor(n / 256);
  }
  return b;
}

function ebmlMinUint(n) {
  let width = 1;
  for (let v = Math.floor(n / 256); v !== 0; v = Math.floor(v / 256)) width++;
  return ebmlUintBytes(n, width);
}

function ebmlFloat64(v) {
  const b = new Uint8Array(8);
  new DataView(b.buffer).setFloat64(0, v);
  return b;
}

const WEBM_CLUSTER_MILLIS = 5000;

// muxWebM writes the packets as a WebM file: one Opus track, clusters of about
// five seconds, cues so players can seek, and, on the last block, how much of
// it a decoder drops.
export function muxWebM(s) {
  const total = validateOpus(s);
  const header = ebmlElem(0x1a45dfa3, ebmlElem(0x4286, Uint8Array.of(1)), ebmlElem(0x42f7, Uint8Array.of(1)), ebmlElem(0x42f2, Uint8Array.of(4)),
    ebmlElem(0x42f3, Uint8Array.of(8)), ebmlElem(0x4282, ascii('webm')), ebmlElem(0x4287, Uint8Array.of(4)), ebmlElem(0x4285, Uint8Array.of(2)));
  const info = ebmlElem(0x1549a966, ebmlElem(0x2ad7b1, ebmlMinUint(1000000)), ebmlElem(0x4d80, ascii(OPUS_VENDOR)),
    ebmlElem(0x5741, ascii(OPUS_VENDOR)), ebmlElem(0x4489, ebmlFloat64(s.samples / 48)));
  const delay = Math.floor((s.preSkip * 1000000000) / 48000);
  const tracks = ebmlElem(0x1654ae6b, ebmlElem(0xae, ebmlElem(0xd7, Uint8Array.of(1)), ebmlElem(0x73c5, Uint8Array.of(1)),
    ebmlElem(0x83, Uint8Array.of(2)), ebmlElem(0x9c, Uint8Array.of(0)), ebmlElem(0x86, ascii('A_OPUS')),
    ebmlElem(0x56aa, ebmlMinUint(delay)), ebmlElem(0x56bb, ebmlMinUint(80000000)), ebmlElem(0x63a2, opusHead(s)),
    ebmlElem(0xe1, ebmlElem(0xb5, ebmlFloat64(48000)), ebmlElem(0x9f, Uint8Array.of(s.channels)))));

  const clusters = [];
  let current = null;
  let start = 0;
  let pos = 0;
  s.packets.forEach((p, i) => {
    const millis = Math.floor(pos / 48);
    if (current === null || millis - start >= WEBM_CLUSTER_MILLIS) {
      if (current !== null) clusters.push({ millis: start, body: concat(current) });
      start = millis;
      current = [ebmlElem(0xe7, ebmlMinUint(millis))];
    }
    const rel = be16(millis - start);
    if (i === s.packets.length - 1 && total - s.preSkip - s.samples > 0) {
      const padding = Math.floor(((total - s.preSkip - s.samples) * 1000000000) / 48000);
      current.push(ebmlElem(0xa0, ebmlElem(0xa1, Uint8Array.of(0x81), rel, Uint8Array.of(0), p), ebmlElem(0x75a2, ebmlMinUint(padding))));
    } else {
      current.push(ebmlElem(0xa3, Uint8Array.of(0x81), rel, Uint8Array.of(0x80), p));
    }
    pos += opusPacketSamples(p);
  });
  clusters.push({ millis: start, body: concat(current) });

  const clusterElems = clusters.map((c) => ebmlElem(0x1f43b675, c.body));
  const cues = (offset) => {
    const points = clusters.map((c, i) => {
      const point = ebmlElem(0xbb, ebmlElem(0xb3, ebmlUintBytes(c.millis, 4)),
        ebmlElem(0xb7, ebmlElem(0xf7, Uint8Array.of(1)), ebmlElem(0xf1, ebmlUintBytes(offset, 4))));
      offset += clusterElems[i].length;
      return point;
    });
    return ebmlElem(0x1c53bb6b, ...points);
  };
  const size = cues(0).length;
  const cueBytes = cues(info.length + tracks.length + size);
  return concat([header, ebmlElem(0x18538067, info, tracks, cueBytes, ...clusterElems)]);
}

// --- AAC in MP4 ------------------------------------------------------------------

export const AAC_FRAME_SAMPLES = 1024;

function box(kind, ...body) {
  let size = 8;
  for (const p of body) size += p.length;
  return concat([be32(size), ascii(kind), ...body]);
}

const u32 = (...v) => concat(v.map(be32));
const u16 = (...v) => concat(v.map(be16));

function mp4Descriptor(tag, ...body) {
  let size = 0;
  for (const p of body) size += p.length;
  const groups = [];
  do {
    groups.unshift(size & 0x7f);
    size >>= 7;
  } while (size !== 0);
  for (let i = 0; i < groups.length - 1; i++) groups[i] |= 0x80;
  return concat([Uint8Array.of(tag), Uint8Array.from(groups), ...body]);
}

const IDENTITY_MATRIX = u32(0x00010000, 0, 0, 0, 0x00010000, 0, 0, 0, 0x40000000);

// muxM4A writes raw AAC frames as an M4A file: ftyp, moov with the sample
// tables and an edit list that cuts the priming samples off, then mdat. A
// stream is { sampleRate, channels, config: Uint8Array, frames: Uint8Array[],
// samples, priming }.
export function muxM4A(s) {
  if (!(s.sampleRate >= MIN_RATE && s.sampleRate <= MAX_RATE) || !(s.channels >= 1 && s.channels <= 2) || !s.frames.length
    || s.config.length < 2 || !(s.samples > 0) || s.priming < 0) fail('the AAC stream is incomplete');
  let total = 0;
  for (const f of s.frames) {
    if (f.length === 0) fail('the AAC stream is incomplete');
    total += f.length;
  }
  const mediaDuration = s.frames.length * AAC_FRAME_SAMPLES;
  const ftyp = box('ftyp', ascii('M4A '), u32(0), ascii('M4A mp42isom'));
  const build = (offset) => {
    const rate = s.sampleRate;
    const mvhd = box('mvhd', u32(0, 0, 0, rate, s.samples), u32(0x00010000), u16(0x0100), new Uint8Array(10), IDENTITY_MATRIX, new Uint8Array(24), u32(2));
    const tkhd = box('tkhd', u32(3, 0, 0, 1, 0, s.samples), new Uint8Array(8), u16(0, 0, 0x0100, 0), IDENTITY_MATRIX, u32(0, 0));
    const edts = box('edts', box('elst', u32(0, 1, s.samples, s.priming, 0x00010000)));
    const mdhd = box('mdhd', u32(0, 0, 0, rate, mediaDuration), u16(0x55c4, 0));
    const hdlr = box('hdlr', u32(0, 0), ascii('soun'), new Uint8Array(12), ascii('SoundHandler\0'));
    const smhd = box('smhd', u32(0, 0));
    const dinf = box('dinf', box('dref', u32(0, 1), box('url ', u32(1))));
    const esds = box('esds', u32(0), mp4Descriptor(3, u16(1), Uint8Array.of(0),
      mp4Descriptor(4, Uint8Array.of(0x40, 0x15), new Uint8Array(3), u32(0, 0), mp4Descriptor(5, s.config)),
      mp4Descriptor(6, Uint8Array.of(2))));
    const mp4a = box('mp4a', new Uint8Array(6), u16(1), u16(0, 0), u32(0), u16(s.channels, 16, 0, 0), u32(Math.min(rate, 65535) * 65536), esds);
    const stsd = box('stsd', u32(0, 1), mp4a);
    const stts = box('stts', u32(0, 1, s.frames.length, AAC_FRAME_SAMPLES));
    const stsc = box('stsc', u32(0, 1, 1, s.frames.length, 1));
    const stsz = box('stsz', u32(0, 0, s.frames.length, ...s.frames.map((f) => f.length)));
    const stco = box('stco', u32(0, 1, offset));
    const stbl = box('stbl', stsd, stts, stsc, stsz, stco);
    const minf = box('minf', smhd, dinf, stbl);
    const mdia = box('mdia', mdhd, hdlr, minf);
    return box('moov', mvhd, box('trak', tkhd, edts, mdia));
  };
  const offset = ftyp.length + build(0).length + 8;
  if (offset + total > 0xffffffff) fail('the audio is too long for an M4A file (4 GiB)');
  return concat([ftyp, build(offset), be32(8 + total), ascii('mdat'), ...s.frames]);
}

// --- Recognising a file ----------------------------------------------------------

// Reader reads numbers from bytes, answering 0 and remembering it when the
// bytes end. detect never fails on short or damaged input; it gives less.
class Reader {
  constructor(b) {
    this.b = b;
    this.bad = false;
  }

  at(i) {
    if (i < 0 || i >= this.b.length) {
      this.bad = true;
      return 0;
    }
    return this.b[i];
  }

  u16be(i) { return (this.at(i) << 8) | this.at(i + 1); }
  u32be(i) { return this.at(i) * 16777216 + ((this.at(i + 1) << 16) | (this.at(i + 2) << 8) | this.at(i + 3)); }
  u16le(i) { return this.at(i) | (this.at(i + 1) << 8); }
  u32le(i) { return this.at(i + 3) * 16777216 + ((this.at(i + 2) << 16) | (this.at(i + 1) << 8) | this.at(i)); }

  str(i, n) {
    if (i < 0 || i + n > this.b.length) {
      this.bad = true;
      return '';
    }
    let s = '';
    for (let k = 0; k < n; k++) s += String.fromCharCode(this.b[i + k]);
    return s;
  }
}

const blank = () => ({ format: '', codec: '', sampleRate: 0, channels: 0, bits: 0, duration: 0 });
const found = (format) => ({ ...blank(), format });

// detect recognises an audio file by its magic bytes and reads what it can of
// the format, duration, sample rate and channels from its headers.
export function detect(b) {
  const r = new Reader(b);
  const tag = (from, n) => {
    let s = '';
    for (let i = from; i < from + n && i < b.length; i++) s += String.fromCharCode(b[i]);
    return s;
  };
  if (b.length >= 12 && tag(0, 4) === 'RIFF' && tag(8, 4) === 'WAVE') return detectWAV(r);
  if (b.length >= 4 && tag(0, 4) === 'fLaC') return detectFLAC(r);
  if (b.length >= 4 && tag(0, 4) === 'OggS') return detectOgg(r);
  if (b.length >= 12 && tag(4, 4) === 'ftyp') return detectMP4(r);
  if (b.length >= 4 && b[0] === 0x1a && b[1] === 0x45 && b[2] === 0xdf && b[3] === 0xa3) return detectEBML(r);
  return detectMP3(r);
}

function detectWAV(r) {
  const info = found('wav');
  let tag = 0;
  let align = 0;
  let dataLen = -1;
  for (let pos = 12; pos + 8 <= r.b.length;) {
    const id = r.str(pos, 4);
    const size = r.u32le(pos + 4);
    const body = pos + 8;
    if (id === 'fmt ') {
      if (size >= 16) {
        tag = r.u16le(body);
        info.channels = r.u16le(body + 2);
        info.sampleRate = r.u32le(body + 4);
        align = r.u16le(body + 12);
        info.bits = r.u16le(body + 14);
        if (tag === 0xfffe && size >= 26) tag = r.u16le(body + 24);
      }
    } else if (id === 'data') {
      dataLen = Math.min(size, r.b.length - body);
    }
    if (dataLen >= 0) break;
    pos = body + Math.min(size, r.b.length) + (size % 2);
  }
  if (tag === 1) info.codec = 'pcm';
  else if (tag === 3) info.codec = 'float';
  if (dataLen >= 0 && align > 0 && info.sampleRate > 0) info.duration = Math.floor(dataLen / align) / info.sampleRate;
  return r.bad ? found('wav') : info;
}

function detectFLAC(r) {
  const info = { ...found('flac'), codec: 'flac' };
  if (r.b.length >= 26 && (r.b[4] & 0x7f) === 0) {
    info.sampleRate = (r.at(18) << 12) | (r.at(19) << 4) | (r.at(20) >> 4);
    info.channels = ((r.at(20) >> 1) & 7) + 1;
    info.bits = (((r.at(20) & 1) << 4) | (r.at(21) >> 4)) + 1;
    const total = (r.at(21) & 15) * 4294967296 + r.u32be(22);
    if (info.sampleRate > 0 && total > 0) info.duration = total / info.sampleRate;
  }
  return info;
}

// oggGranule returns the granule position of the last page, or -1.
function oggGranule(r) {
  const b = r.b;
  for (let i = b.length - 27; i >= 0 && i >= b.length - 65536; i--) {
    if (b[i] === 0x4f && b[i + 1] === 0x67 && b[i + 2] === 0x67 && b[i + 3] === 0x53 && b[i + 4] === 0) {
      const lo = r.u32le(i + 6);
      const hi = r.u32le(i + 10);
      if (lo === 4294967295 && hi === 4294967295) return -1;
      return hi * 4294967296 + lo;
    }
  }
  return -1;
}

function detectOgg(r) {
  const info = found('ogg');
  const segments = r.at(26);
  const start = 27 + segments;
  if (r.bad || start >= r.b.length) return found('ogg');
  const p = r.b.subarray(start);
  const tag = (from, n) => {
    let s = '';
    for (let i = from; i < from + n && i < p.length; i++) s += String.fromCharCode(p[i]);
    return s;
  };
  const granule = oggGranule(r);
  if (p.length >= 19 && tag(0, 8) === 'OpusHead') {
    info.codec = 'opus';
    info.channels = p[9];
    info.sampleRate = 48000;
    const preSkip = p[10] | (p[11] << 8);
    if (granule >= preSkip) info.duration = (granule - preSkip) / 48000;
  } else if (p.length >= 16 && p[0] === 1 && tag(1, 6) === 'vorbis') {
    info.codec = 'vorbis';
    info.channels = p[11];
    info.sampleRate = p[15] * 16777216 + ((p[14] << 16) | (p[13] << 8) | p[12]);
    if (granule > 0 && info.sampleRate > 0) info.duration = granule / info.sampleRate;
  } else if (p.length >= 5 && p[0] === 0x7f && tag(1, 4) === 'FLAC') {
    info.codec = 'flac';
  } else if (p.length >= 8 && tag(0, 8) === 'Speex   ') {
    info.codec = 'speex';
  }
  return info;
}

const MP3_VERSIONS = [2, -1, 1, 0];
const MP3_RATE_TAB = [[44100, 48000, 32000], [22050, 24000, 16000], [11025, 12000, 8000]];
const MP3_KBPS_V1 = [0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0];
const MP3_KBPS_V2 = [0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0];

// parseMP3Header reads the Layer III frame header at a position, or returns null.
function parseMP3Header(b, i) {
  if (i < 0 || i + 4 > b.length || b[i] !== 0xff || (b[i + 1] & 0xe0) !== 0xe0) return null;
  const versionBits = (b[i + 1] >> 3) & 3;
  const layerBits = (b[i + 1] >> 1) & 3;
  const bitrateIdx = b[i + 2] >> 4;
  const rateIdx = (b[i + 2] >> 2) & 3;
  if (versionBits === 1 || layerBits !== 1 || bitrateIdx === 0 || bitrateIdx === 15 || rateIdx === 3) return null;
  const h = { version: MP3_VERSIONS[versionBits] };
  h.rate = MP3_RATE_TAB[h.version][rateIdx];
  if (h.version === 0) {
    h.kbps = MP3_KBPS_V1[bitrateIdx];
    h.samples = 1152;
  } else {
    h.kbps = MP3_KBPS_V2[bitrateIdx];
    h.samples = 576;
  }
  h.channels = b[i + 3] >> 6 === 3 ? 1 : 2;
  h.padding = (b[i + 2] >> 1) & 1;
  h.size = Math.floor(((h.samples / 8) * h.kbps * 1000) / h.rate) + h.padding;
  return h;
}

function detectMP3(r) {
  const b = r.b;
  let offset = 0;
  let limit = 0;
  const str = (from, n) => {
    let s = '';
    for (let i = from; i < from + n && i < b.length; i++) s += String.fromCharCode(b[i]);
    return s;
  };
  if (b.length >= 10 && str(0, 3) === 'ID3') {
    let size = ((b[6] & 0x7f) << 21) | ((b[7] & 0x7f) << 14) | ((b[8] & 0x7f) << 7) | (b[9] & 0x7f);
    if (b[5] & 0x10) size += 10;
    offset = 10 + size;
    limit = offset + 4096;
  }
  let first = -1;
  let h = null;
  for (let i = offset; i <= limit && i + 4 <= b.length; i++) {
    const candidate = parseMP3Header(b, i);
    if (!candidate) continue;
    // One frame is a coincidence in noise; two in a row are an MP3 file. A
    // single frame does, if it is whole and the file ends with it.
    if (i + candidate.size > b.length) continue;
    if (i + candidate.size + 4 <= b.length) {
      const next = parseMP3Header(b, i + candidate.size);
      if (!next || next.rate !== candidate.rate || next.version !== candidate.version) continue;
    }
    first = i;
    h = candidate;
    break;
  }
  if (first < 0) return blank();
  const info = { ...found('mp3'), codec: 'mp3', sampleRate: h.rate, channels: h.channels };
  let side = 17;
  if (h.version === 0 && h.channels === 2) side = 32;
  else if (h.version === 0) side = 17;
  else if (h.channels === 2) side = 17;
  else side = 9;
  const tag = first + 4 + side;
  if (tag + 12 <= b.length && (str(tag, 4) === 'Xing' || str(tag, 4) === 'Info') && (b[tag + 7] & 1) !== 0) {
    const frames = b[tag + 8] * 16777216 + ((b[tag + 9] << 16) | (b[tag + 10] << 8) | b[tag + 11]);
    info.duration = (frames * h.samples) / h.rate;
    return info;
  }
  let end = b.length;
  if (end - 128 >= first && str(end - 128, 3) === 'TAG') end -= 128;
  info.duration = ((end - first) * 8) / (h.kbps * 1000);
  return info;
}

// mp4Children lists the boxes between two positions.
function mp4Children(r, from, to) {
  const boxes = [];
  for (let pos = from; pos + 8 <= to;) {
    const size = r.u32be(pos);
    const kind = r.str(pos + 4, 4);
    let head = 8;
    let end = pos + size;
    if (size === 1) {
      end = pos + r.u32be(pos + 8) * 4294967296 + r.u32be(pos + 12);
      head = 16;
    } else if (size === 0) {
      end = to;
    }
    if (end < pos + head) break;
    if (end > to) end = to;
    boxes.push({ kind, start: pos + head, end });
    pos = end;
  }
  return boxes;
}

const mp4Find = (boxes, kind) => boxes.find((box) => box.kind === kind);

function detectMP4(r) {
  const info = found('m4a');
  const moov = mp4Find(mp4Children(r, 0, r.b.length), 'moov');
  if (!moov) return info;
  const moovKids = mp4Children(r, moov.start, moov.end);
  let movieScale = 0;
  let movieDuration = 0;
  const mvhd = mp4Find(moovKids, 'mvhd');
  if (mvhd) {
    if (r.at(mvhd.start) === 1) {
      movieScale = r.u32be(mvhd.start + 20);
      movieDuration = r.u32be(mvhd.start + 24) * 4294967296 + r.u32be(mvhd.start + 28);
    } else {
      movieScale = r.u32be(mvhd.start + 12);
      movieDuration = r.u32be(mvhd.start + 16);
    }
  }
  for (const trak of moovKids) {
    if (trak.kind !== 'trak') continue;
    const mdia = mp4Find(mp4Children(r, trak.start, trak.end), 'mdia');
    if (!mdia) continue;
    const mdiaKids = mp4Children(r, mdia.start, mdia.end);
    const hdlr = mp4Find(mdiaKids, 'hdlr');
    if (!hdlr || r.str(hdlr.start + 8, 4) !== 'soun') continue;
    let scale = 0;
    let duration = 0;
    const mdhd = mp4Find(mdiaKids, 'mdhd');
    if (mdhd) {
      if (r.at(mdhd.start) === 1) {
        scale = r.u32be(mdhd.start + 20);
        duration = r.u32be(mdhd.start + 24) * 4294967296 + r.u32be(mdhd.start + 28);
      } else {
        scale = r.u32be(mdhd.start + 12);
        duration = r.u32be(mdhd.start + 16);
      }
    }
    if (scale > 0) info.duration = duration / scale;
    else if (movieScale > 0) info.duration = movieDuration / movieScale;
    const minf = mp4Find(mdiaKids, 'minf') ?? { start: 0, end: 0 };
    const stbl = mp4Find(mp4Children(r, minf.start, minf.end), 'stbl') ?? { start: 0, end: 0 };
    const stsd = mp4Find(mp4Children(r, stbl.start, stbl.end), 'stsd');
    if (stsd && stsd.start + 16 + 28 <= stsd.end) {
      const entry = stsd.start + 8;
      const codecs = { mp4a: 'aac', alac: 'alac', Opus: 'opus', fLaC: 'flac' };
      info.codec = codecs[r.str(entry + 4, 4)] ?? '';
      info.channels = r.u16be(entry + 24);
      info.bits = r.u16be(entry + 26);
      info.sampleRate = Math.floor(r.u32be(entry + 32) / 65536);
    }
    break;
  }
  return r.bad ? found('m4a') : info;
}

// ebmlID reads an element ID at a position: its value and length.
function ebmlID(r, i) {
  const first = r.at(i);
  let n = 1;
  while (n <= 4 && (first & (0x100 >> n)) === 0) n++;
  if (n > 4) {
    r.bad = true;
    return [0, 1];
  }
  let id = 0;
  for (let k = 0; k < n; k++) id = id * 256 + r.at(i + k);
  return [id, n];
}

// ebmlSize reads a data size: its value (-1 when unknown) and length.
function ebmlSize(r, i) {
  const first = r.at(i);
  let n = 1;
  while (n <= 8 && (first & (0x100 >> n)) === 0) n++;
  if (n > 8) {
    r.bad = true;
    return [0, 1];
  }
  const mask = 0xff >> n;
  let size = first & mask;
  let all = (first & mask) === mask;
  for (let k = 1; k < n; k++) {
    const v = r.at(i + k);
    size = size * 256 + v;
    all = all && v === 0xff;
  }
  return [all ? -1 : size, n];
}

// ebmlChildren lists the elements between two positions. An element of unknown
// size runs to the end.
function ebmlChildren(r, from, to) {
  const list = [];
  for (let pos = from; pos < to && !r.bad;) {
    const [id, idLen] = ebmlID(r, pos);
    const [size, sizeLen] = ebmlSize(r, pos + idLen);
    const start = pos + idLen + sizeLen;
    if (start > to) {
      r.bad = true;
      break;
    }
    let end = to;
    if (size >= 0 && start + size < to) end = start + size;
    list.push({ id, start, end });
    pos = end;
  }
  return list;
}

function ebmlUint(r, e) {
  let v = 0;
  for (let i = e.start; i < e.end && i < e.start + 8; i++) v = v * 256 + r.at(i);
  return v;
}

// small keeps a number a header gave from being absurd: anything that could
// not be a count or a rate is taken for 0.
const small = (v) => (v >= 0 && v < 1e9 ? Math.floor(v) : 0);

function ebmlFloat(r, e) {
  const view = new DataView(r.b.buffer, r.b.byteOffset, r.b.length);
  switch (e.end - e.start) {
    case 4: return view.getFloat32(e.start);
    case 8: return view.getFloat64(e.start);
    default: return 0;
  }
}

function detectEBML(r) {
  const info = found('webm');
  const top = ebmlChildren(r, 0, r.b.length);
  for (const e of top) {
    if (e.id !== 0x1a45dfa3) continue;
    for (const k of ebmlChildren(r, e.start, e.end)) {
      if (k.id === 0x4282 && r.str(k.start, k.end - k.start) !== 'webm') info.format = 'mkv';
    }
  }
  const codecs = { A_OPUS: 'opus', A_VORBIS: 'vorbis', A_AAC: 'aac', A_FLAC: 'flac', 'A_MPEG/L3': 'mp3' };
  for (const seg of top) {
    if (seg.id !== 0x18538067) continue;
    let scale = 1000000;
    let duration = 0;
    for (const e of ebmlChildren(r, seg.start, seg.end)) {
      if (e.id === 0x1f43b675) break;
      if (e.id === 0x1549a966) {
        for (const k of ebmlChildren(r, e.start, e.end)) {
          if (k.id === 0x2ad7b1) scale = ebmlUint(r, k);
          else if (k.id === 0x4489) duration = ebmlFloat(r, k);
        }
      } else if (e.id === 0x1654ae6b) {
        for (const entry of ebmlChildren(r, e.start, e.end)) {
          if (entry.id !== 0xae) continue;
          let kind = 0;
          let codec = '';
          let channels = 0;
          let bits = 0;
          let rate = 0;
          for (const k of ebmlChildren(r, entry.start, entry.end)) {
            if (k.id === 0x83) kind = ebmlUint(r, k);
            else if (k.id === 0x86) codec = r.str(k.start, k.end - k.start);
            else if (k.id === 0xe1) {
              for (const a of ebmlChildren(r, k.start, k.end)) {
                if (a.id === 0xb5) rate = ebmlFloat(r, a);
                else if (a.id === 0x9f) channels = ebmlUint(r, a);
                else if (a.id === 0x6264) bits = ebmlUint(r, a);
              }
            }
          }
          if (kind !== 2) continue;
          info.sampleRate = small(Math.floor(rate + 0.5));
          info.channels = small(channels);
          info.bits = small(bits);
          info.codec = codecs[codec] ?? '';
          break;
        }
      }
    }
    const d = (duration * scale) / 1e9;
    if (duration > 0 && d < 1e12) info.duration = d;
  }
  return r.bad ? { ...blank(), format: info.format } : info;
}

// --- The page --------------------------------------------------------------------
//
// The browser decodes the audio that is put in. MP3, WAV and FLAC are written
// by the engine above; Opus and AAC by the browser's own WebCodecs encoders,
// whose packets the engine wraps in Ogg, WebM and MP4.

const MAX_FILE_BYTES = 128 * 1024 * 1024;
const MAX_SECONDS = 600;
const OPUS_RATE = 48000;
const OPUS_PRE_SKIP = 312;
const OPUS_PACKET = 960;
const AAC_PRIMING = 1024;

export const TARGETS = {
  mp3: { label: 'MP3', extension: 'mp3', mime: 'audio/mpeg', lossy: true },
  ogg: { label: 'Ogg Opus', extension: 'ogg', mime: 'audio/ogg', lossy: true, opus: true },
  wav: { label: 'WAV', extension: 'wav', mime: 'audio/wav', lossy: false },
  flac: { label: 'FLAC', extension: 'flac', mime: 'audio/flac', lossy: false },
  webm: { label: 'WebM Opus', extension: 'webm', mime: 'audio/webm', lossy: true, opus: true },
  m4a: { label: 'M4A AAC', extension: 'm4a', mime: 'audio/mp4', lossy: true },
};

const INPUT_LABELS = {
  wav: 'WAV', mp3: 'MP3', flac: 'FLAC', ogg: 'Ogg', webm: 'WebM', mkv: 'Matroska', m4a: 'M4A',
};
const CODEC_LABELS = {
  pcm: 'PCM', float: 'Float PCM', mp3: 'MP3', flac: 'FLAC', opus: 'Opus', vorbis: 'Vorbis', aac: 'AAC', alac: 'ALAC',
};

// stem is a file name without its extension.
export function stem(name) {
  const dot = name.lastIndexOf('.');
  return dot > 0 ? name.slice(0, dot) : name;
}

export function outputName(name, target) {
  return `${stem(name)}.${TARGETS[target].extension}`;
}

// outputRate is the sample rate a target is written at, given what the person
// asked for (0 for the original) and the rate of the audio.
export function outputRate(target, wanted, source) {
  const rate = wanted || source;
  if (target === 'mp3') {
    if (MP3_SAMPLE_RATES.includes(rate)) return rate;
    return rate <= 32000 ? 32000 : rate <= 44100 ? 44100 : 48000;
  }
  if (TARGETS[target].opus) return OPUS_RATE;
  if (target === 'm4a') return Math.min(Math.max(rate, MIN_RATE), 96000);
  return Math.min(Math.max(rate, MIN_RATE), MAX_RATE);
}

export function changeText(before, after) {
  if (after === before || !before) return 'the same size';
  const percent = Math.round((Math.abs(before - after) / before) * 100);
  return `${percent < 1 ? 'less than 1' : percent}% ${after < before ? 'smaller' : 'larger'}`;
}

export function clock(seconds) {
  if (!Number.isFinite(seconds) || seconds < 0) return '–';
  if (seconds < 60) return `${seconds.toFixed(2)} s`;
  const whole = Math.floor(seconds);
  const minutes = Math.floor(whole / 60);
  const rest = String(whole % 60).padStart(2, '0');
  return minutes >= 60 ? `${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, '0')}:${rest}` : `${minutes}:${rest}`;
}

export function rateText(rate) {
  return `${Number((rate / 1000).toFixed(3))} kHz`;
}

const channelText = (n) => (n === 1 ? 'mono' : n === 2 ? 'stereo' : `${n} channels`);

// sampleTone makes the sample: a second of a 440 Hz sine, as a WAV file.
export function sampleTone() {
  const n = 44100;
  const tone = new Float32Array(n);
  for (let i = 0; i < n; i++) tone[i] = 0.5 * Math.sin((2 * Math.PI * 440 * i) / 44100);
  return encodeWAV([tone], 44100, 16);
}

// A store-mode ZIP, for the batch download.
const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = i;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[i] = c >>> 0;
  }
  return table;
})();

function crc32(bytes) {
  let c = 0xffffffff;
  for (let i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function uniqueName(name, used) {
  const clean = name.replace(/[\\/]/g, '_');
  let candidate = clean;
  for (let n = 2; used.has(candidate); n++) {
    const dot = clean.lastIndexOf('.');
    candidate = dot > 0 ? `${clean.slice(0, dot)} (${n})${clean.slice(dot)}` : `${clean} (${n})`;
  }
  used.add(candidate);
  return candidate;
}

// buildStoreZip packs [{ name, data }] into an uncompressed ZIP archive.
export function buildStoreZip(entries) {
  const encoder = new TextEncoder();
  const used = new Set();
  const now = new Date();
  const dosTime = ((now.getHours() & 0x1f) << 11) | ((now.getMinutes() & 0x3f) << 5) | ((now.getSeconds() >> 1) & 0x1f);
  const dosDate = (((Math.max(1980, now.getFullYear()) - 1980) & 0x7f) << 9) | (((now.getMonth() + 1) & 0x0f) << 5) | (now.getDate() & 0x1f);
  const prepared = entries.map((entry) => ({ name: encoder.encode(uniqueName(entry.name, used)), data: entry.data, crc: crc32(entry.data) }));
  let size = 22;
  for (const item of prepared) size += 30 + 46 + 2 * item.name.length + item.data.length;
  const out = new Uint8Array(size);
  const view = new DataView(out.buffer);
  let at = 0;
  const offsets = [];
  for (const item of prepared) {
    offsets.push(at);
    view.setUint32(at, 0x04034b50, true);
    view.setUint16(at + 4, 20, true);
    view.setUint16(at + 6, 0x0800, true);
    view.setUint16(at + 10, dosTime, true);
    view.setUint16(at + 12, dosDate, true);
    view.setUint32(at + 14, item.crc, true);
    view.setUint32(at + 18, item.data.length, true);
    view.setUint32(at + 22, item.data.length, true);
    view.setUint16(at + 26, item.name.length, true);
    out.set(item.name, at + 30);
    out.set(item.data, at + 30 + item.name.length);
    at += 30 + item.name.length + item.data.length;
  }
  const centralStart = at;
  prepared.forEach((item, i) => {
    view.setUint32(at, 0x02014b50, true);
    view.setUint16(at + 4, 20, true);
    view.setUint16(at + 6, 20, true);
    view.setUint16(at + 8, 0x0800, true);
    view.setUint16(at + 12, dosTime, true);
    view.setUint16(at + 14, dosDate, true);
    view.setUint32(at + 16, item.crc, true);
    view.setUint32(at + 20, item.data.length, true);
    view.setUint32(at + 24, item.data.length, true);
    view.setUint16(at + 28, item.name.length, true);
    view.setUint32(at + 42, offsets[i], true);
    out.set(item.name, at + 46);
    at += 46 + item.name.length;
  });
  view.setUint32(at, 0x06054b50, true);
  view.setUint16(at + 8, prepared.length, true);
  view.setUint16(at + 10, prepared.length, true);
  view.setUint32(at + 12, at - centralStart, true);
  view.setUint32(at + 16, centralStart, true);
  return out.subarray(0, at + 22);
}

// --- Decoding ----------------------------------------------------------------------

// decode turns the bytes of a file into planar audio with the browser's own
// decoders. The audio keeps the rate it was recorded at, as far as the header
// says what that is.
async function decode(bytes, info) {
  const rate = Math.min(Math.max(info.sampleRate || 44100, MIN_RATE), MAX_RATE);
  const context = new OfflineAudioContext(Math.min(Math.max(1, info.channels || 2), 32), 1, rate);
  let buffer;
  try {
    buffer = await context.decodeAudioData(bytes.slice().buffer);
  } catch {
    throw new Error('Your browser could not decode this file. It may be damaged, or in a format it cannot read.');
  }
  const channels = [];
  for (let c = 0; c < buffer.numberOfChannels; c++) channels.push(buffer.getChannelData(c).slice());
  if (!channels.length || !channels[0].length) throw new Error('This file holds no audio.');
  return { channels, rate: buffer.sampleRate };
}

// --- Encoding with the browser ---------------------------------------------------------

const pause = () => new Promise((resolve) => setTimeout(resolve, 0));

// encodeWith runs audio through a WebCodecs encoder. It feeds the samples, then
// `extra` samples of silence so that the encoder can flush all that was put in,
// and gives back the chunks with the decoder configuration the first one came with.
export async function encodeWith(config, ch, extra, onProgress) {
  if (typeof AudioEncoder === 'undefined' || typeof AudioData === 'undefined') {
    throw new Error('Your browser cannot encode this format.');
  }
  const channels = ch.length;
  const n = ch[0].length;
  const chunks = [];
  let description = null;
  let failure = null;
  const encoder = new AudioEncoder({
    output: (chunk, meta) => {
      const data = new Uint8Array(chunk.byteLength);
      chunk.copyTo(data);
      chunks.push(data);
      if (!description && meta?.decoderConfig?.description) description = new Uint8Array(meta.decoderConfig.description.slice(0));
    },
    error: (err) => { failure = err; },
  });
  try {
    encoder.configure(config);
    const total = n + extra;
    const step = 4800;
    for (let at = 0; at < total && !failure; at += step) {
      const len = Math.min(step, total - at);
      const data = new Float32Array(len * channels);
      for (let c = 0; c < channels; c++) {
        const from = Math.min(len, Math.max(0, n - at));
        if (from > 0) data.set(ch[c].subarray(at, at + from), c * len);
      }
      const audio = new AudioData({ format: 'f32-planar', sampleRate: config.sampleRate, numberOfFrames: len, numberOfChannels: channels, timestamp: Math.round((at * 1e6) / config.sampleRate), data });
      try {
        encoder.encode(audio);
      } finally {
        audio.close();
      }
      while (encoder.encodeQueueSize > 8 && !failure) await pause();
      if (onProgress && (at / step) % 8 === 7) await onProgress(at, total);
    }
    if (!failure) await encoder.flush();
  } catch (err) {
    failure = failure || err;
  } finally {
    if (encoder.state !== 'closed') encoder.close();
  }
  if (failure) throw new Error(`Your browser could not encode this audio: ${failure.message || failure}`);
  if (!chunks.length) throw new Error('Your browser’s encoder returned no audio.');
  return { chunks, description };
}

async function encodeOpus(ch, kbps, onProgress) {
  const n = ch[0].length;
  // Whole packets beyond the end are not cut off by every player, so the
  // silence after the audio is only what the encoder's delay makes necessary.
  const padded = Math.ceil((n + OPUS_PRE_SKIP) / OPUS_PACKET) * OPUS_PACKET;
  const { chunks, description } = await encodeWith({
    codec: 'opus', sampleRate: OPUS_RATE, numberOfChannels: ch.length, bitrate: kbps * 1000, opus: { frameDuration: 20000 },
  }, ch, padded - n, onProgress);
  let preSkip = OPUS_PRE_SKIP;
  if (description && description.length >= 12 && String.fromCharCode(...description.subarray(0, 8)) === 'OpusHead') {
    preSkip = description[10] | (description[11] << 8);
  }
  const serial = crypto.getRandomValues(new Uint32Array(1))[0];
  return { channels: ch.length, inputRate: OPUS_RATE, preSkip, serial, packets: chunks, samples: n };
}

async function encodeAAC(ch, rate, kbps, onProgress) {
  const n = ch[0].length;
  const padded = Math.ceil((n + 2 * AAC_FRAME_SAMPLES + AAC_PRIMING) / AAC_FRAME_SAMPLES) * AAC_FRAME_SAMPLES;
  const { chunks, description } = await encodeWith({
    codec: 'mp4a.40.2', sampleRate: rate, numberOfChannels: ch.length, bitrate: kbps * 1000, aac: { format: 'aac' },
  }, ch, padded - n, onProgress);
  if (!description) throw new Error('Your browser’s AAC encoder did not describe its stream.');
  return { sampleRate: rate, channels: ch.length, config: description, frames: chunks, samples: n, priming: AAC_PRIMING };
}

// canEncode asks the browser which of its encoders work here.
export async function canEncode() {
  const ask = async (config) => {
    try {
      return typeof AudioEncoder !== 'undefined' && (await AudioEncoder.isConfigSupported(config)).supported === true;
    } catch {
      return false;
    }
  };
  return {
    opus: await ask({ codec: 'opus', sampleRate: OPUS_RATE, numberOfChannels: 2, bitrate: 128000 }),
    aac: await ask({ codec: 'mp4a.40.2', sampleRate: 44100, numberOfChannels: 2, bitrate: 128000, aac: { format: 'aac' } }),
  };
}

// --- One conversion ------------------------------------------------------------------------

// convert runs audio through the chosen steps and encodes it. The options are
// { target, kbps, depth, rate, channels, start, end, normalize }; rate and
// channels are 0 for the audio's own. It gives the file's bytes and what was done.
export async function convert(audio, options, onProgress) {
  if (!Object.hasOwn(TARGETS, options.target)) throw new Error('Choose a format to convert to.');
  const notes = [];
  let ch = audio.channels;
  let rate = audio.rate;
  const { target } = options;

  ch = trim(ch, rate, options.start, options.end);
  if (ch[0].length !== audio.channels[0].length) notes.push(`trimmed to ${clock(ch[0].length / rate)}`);

  ch = setChannels(ch, options.channels || Math.min(ch.length, 2));
  const wantRate = outputRate(target, options.rate, rate);
  if (wantRate !== rate) {
    ch = resample(ch, rate, wantRate, 'sinc');
    rate = wantRate;
    notes.push(`resampled to ${rateText(rate)}`);
  }
  if (!ch[0].length) throw new Error('The converted audio would be empty.');

  if (options.normalize) {
    const result = normalize(ch);
    if (result.silent) throw new Error('This audio is silent, so it cannot be normalised to −1 dBFS.');
    ch = result.audio;
    notes.push(`normalised by ${(20 * Math.log10(result.gain)).toFixed(1)} dB`);
  }

  let bytes;
  let quality;
  const report = onProgress ? (done, total) => onProgress(done / total) : null;
  switch (target) {
    case 'mp3':
      bytes = await encodeMP3(ch, rate, options.kbps, report);
      quality = `${options.kbps} kbps`;
      break;
    case 'wav':
      bytes = encodeWAV(ch, rate, options.depth);
      quality = `${options.depth}-bit`;
      break;
    case 'flac':
      bytes = encodeFLAC(ch, rate, options.depth);
      quality = `${options.depth}-bit, lossless`;
      break;
    case 'ogg':
    case 'webm': {
      const stream = await encodeOpus(ch, options.kbps, report);
      bytes = target === 'ogg' ? muxOgg(stream) : muxWebM(stream);
      quality = `${options.kbps} kbps`;
      break;
    }
    case 'm4a':
      bytes = muxM4A(await encodeAAC(ch, rate, options.kbps, report));
      quality = `${options.kbps} kbps`;
      break;
    default:
      throw new Error('Choose a format to convert to.');
  }
  const details = [TARGETS[target].label, quality, rateText(rate), channelText(ch.length), clock(ch[0].length / rate)];
  return { bytes, rate, channels: ch.length, seconds: ch[0].length / rate, details: details.join(' · '), notes };
}

// --- The waveform ------------------------------------------------------------------------------

// peaks gives the lowest and highest sample of each of `columns` slices of the audio.
export function peaks(ch, columns) {
  const n = ch[0].length;
  const low = new Float32Array(columns);
  const high = new Float32Array(columns);
  for (let x = 0; x < columns; x++) {
    const from = Math.floor((x * n) / columns);
    const to = Math.max(from + 1, Math.floor(((x + 1) * n) / columns));
    let lo = 0;
    let hi = 0;
    for (const c of ch) {
      for (let i = from; i < to && i < n; i++) {
        const v = c[i];
        if (v < lo) lo = v;
        if (v > hi) hi = v;
      }
    }
    low[x] = lo;
    high[x] = hi;
  }
  return { low, high };
}

// --- UI wiring ---------------------------------------------------------------------------------

export function init(lu) {
  const { $, $$, el } = lu;
  const zone = $('#ac-drop');
  const fileInput = $('#ac-file');
  const sampleBtn = $('#ac-sample');
  const clearBtn = $('#ac-clear');
  const status = $('#ac-status');
  const source = $('#ac-source');
  const sourceName = $('#ac-source-name');
  const sourceMeta = $('#ac-source-meta');
  const sourceStats = $('#ac-source-stats');
  const wave = $('#ac-wave');
  const audioIn = $('#ac-audio-in');
  const batch = $('#ac-batch');
  const batchTitle = $('#ac-batch-title');
  const batchSummary = $('#ac-batch-summary');
  const queue = $('#ac-queue');
  const zipBtn = $('#ac-download-zip');
  const result = $('#ac-result');
  const resultName = $('#ac-result-name');
  const resultMeta = $('#ac-result-meta');
  const resultStats = $('#ac-result-stats');
  const audioOut = $('#ac-audio-out');
  const downloadBtn = $('#ac-download');
  const formatButtons = $$('#ac-formats [data-format]');
  const formatNote = $('#ac-format-note');
  const bitrateField = $('#ac-bitrate-field');
  const bitrate = $('#ac-bitrate');
  const depthField = $('#ac-depth-field');
  const depth = $('#ac-depth');
  const rateSelect = $('#ac-rate');
  const rateNote = $('#ac-rate-note');
  const channelSelect = $('#ac-channels');
  const trimStart = $('#ac-trim-start');
  const trimEnd = $('#ac-trim-end');
  const trimNote = $('#ac-trim-note');
  const normalizeBox = $('#ac-normalize');
  const convertBtn = $('#ac-convert');
  const TRIM_HINT = trimNote.textContent;

  let items = []; // { file, name, info, audio, error, out: { blob, name, ... } }
  let active = 0;
  let target = 'mp3';
  let encoders = { opus: false, aac: false };
  let working = false;
  let inUrl = '';
  let outUrl = '';
  let peakCache = null;

  const controls = [convertBtn, sampleBtn, clearBtn, zipBtn, ...formatButtons, bitrate, depth, rateSelect, channelSelect, trimStart, trimEnd, normalizeBox, zone];
  const say = (message, kind = 'info') => lu.setStatus(status, message, kind);

  // --- Settings ---

  const settings = () => ({
    target,
    kbps: Number(bitrate.value),
    depth: Number(depth.value),
    rate: Number(rateSelect.value),
    channels: Number(channelSelect.value),
    start: trimStart.validity.badInput ? Number.NaN : trimStart.value === '' ? 0 : Number(trimStart.value),
    end: trimEnd.validity.badInput ? Number.NaN : trimEnd.value === '' ? null : Number(trimEnd.value),
    normalize: normalizeBox.checked,
  });

  const unavailable = (format) => (TARGETS[format].opus && !encoders.opus) || (format === 'm4a' && !encoders.aac);

  const syncFormat = () => {
    for (const button of formatButtons) {
      const format = button.dataset.format;
      button.setAttribute('aria-checked', String(format === target));
      button.disabled = unavailable(format);
      button.title = button.disabled ? 'Your browser cannot encode this format' : '';
    }
    const lossy = TARGETS[target].lossy;
    bitrateField.hidden = !lossy;
    depthField.hidden = lossy;
    const notes = [];
    if (!encoders.aac) notes.push('M4A (AAC) is unavailable: this browser cannot encode AAC.');
    if (!encoders.opus) notes.push('Ogg and WebM (Opus) are unavailable: this browser cannot encode Opus.');
    formatNote.textContent = notes.join(' ');
    formatNote.hidden = notes.length === 0;
    for (const option of rateSelect.options) option.disabled = target === 'mp3' && (option.value === '22050' || option.value === '16000');
    if (rateSelect.selectedOptions[0]?.disabled) rateSelect.value = '0';
    rateNote.textContent = {
      mp3: 'MP3 stores 32, 44.1 or 48 kHz. Other rates become the nearest one above.',
      ogg: 'Opus always plays at 48 kHz, so the audio is resampled to it.',
      webm: 'Opus always plays at 48 kHz, so the audio is resampled to it.',
    }[target] ?? '';
    rateNote.hidden = rateNote.textContent === '';
  };

  const forget = () => {
    for (const item of items) delete item.out;
    renderResult();
    renderQueue();
  };

  // --- Showing things ---

  const stat = (term, value) => el('div', { class: 'stat' }, el('dt', { text: term }), el('dd', { text: value }));

  const revoke = (url) => {
    if (url) URL.revokeObjectURL(url);
  };

  const drawWave = () => {
    const ctx = wave.getContext('2d');
    ctx.clearRect(0, 0, wave.width, wave.height);
    const item = items[active];
    if (!item?.audio) return;
    const ink = getComputedStyle(wave).color;
    const { channels, rate } = item.audio;
    if (!peakCache || peakCache.item !== item) peakCache = { item, ...peaks(channels, wave.width) };
    const seconds = channels[0].length / rate;
    const s = settings();
    let from = Number.isFinite(s.start) ? Math.min(Math.max(s.start, 0), seconds) : 0;
    let to = s.end !== null && Number.isFinite(s.end) ? Math.min(Math.max(s.end, 0), seconds) : seconds;
    if (to <= from) [from, to] = [0, seconds];
    const mid = wave.height / 2;
    for (let x = 0; x < wave.width; x++) {
      const t = ((x + 0.5) / wave.width) * seconds;
      ctx.globalAlpha = t >= from && t <= to ? 1 : 0.25;
      ctx.fillStyle = ink;
      const top = mid - peakCache.high[x] * mid * 0.95;
      const bottom = mid - peakCache.low[x] * mid * 0.95;
      ctx.fillRect(x, top, 1, Math.max(1, bottom - top));
    }
    ctx.globalAlpha = 0.3;
    ctx.fillRect(0, mid, wave.width, 1);
    ctx.globalAlpha = 1;
  };

  const renderSource = () => {
    const item = items[active];
    revoke(inUrl);
    inUrl = '';
    peakCache = null;
    if (!item?.audio) {
      source.hidden = true;
      audioIn.removeAttribute('src');
      return;
    }
    source.hidden = false;
    sourceName.textContent = item.name;
    const { info, audio } = item;
    const codec = CODEC_LABELS[info.codec] ?? info.codec;
    sourceMeta.textContent = [INPUT_LABELS[info.format] ?? info.format.toUpperCase(), codec && codec !== INPUT_LABELS[info.format] ? codec : ''].filter(Boolean).join(' · ');
    sourceStats.replaceChildren(
      stat('Duration', clock(audio.channels[0].length / audio.rate)),
      stat('Sample rate', rateText(audio.rate)),
      stat('Channels', channelText(audio.channels.length)),
      stat('Size', lu.formatBytes(item.file.size)),
    );
    inUrl = URL.createObjectURL(item.file);
    audioIn.src = inUrl;
    drawWave();
  };

  const renderResult = () => {
    const item = items[active];
    revoke(outUrl);
    outUrl = '';
    if (!item?.out) {
      result.hidden = true;
      audioOut.removeAttribute('src');
      return;
    }
    const { out } = item;
    result.hidden = false;
    resultName.textContent = out.name;
    resultMeta.textContent = out.details;
    const larger = out.blob.size > item.file.size;
    resultStats.replaceChildren(
      stat('Original', lu.formatBytes(item.file.size)),
      stat('Result', lu.formatBytes(out.blob.size)),
      el('div', { class: 'stat', data: { trend: larger ? 'up' : 'down' } }, el('dt', { text: 'Change' }), el('dd', { text: changeText(item.file.size, out.blob.size) })),
      stat('Steps', out.notes.length ? out.notes.join(', ') : 'none'),
    );
    outUrl = URL.createObjectURL(out.blob);
    audioOut.src = outUrl;
  };

  const renderQueue = () => {
    if (items.length < 2) {
      batch.hidden = true;
      queue.replaceChildren();
      return;
    }
    batch.hidden = false;
    const done = items.filter((item) => item.out);
    const before = done.reduce((sum, item) => sum + item.file.size, 0);
    const after = done.reduce((sum, item) => sum + item.out.blob.size, 0);
    batchTitle.textContent = `${items.filter((item) => item.audio).length} of ${items.length} files ready`;
    batchSummary.textContent = done.length ? `${lu.formatBytes(before)} → ${lu.formatBytes(after)} · ${changeText(before, after)}` : 'Choose a format and convert them all.';
    zipBtn.hidden = done.length < 2;
    queue.replaceChildren(...items.map((item, i) => {
      const input = item.error ? item.error : `${INPUT_LABELS[item.info.format] ?? item.info.format} · ${clock(item.audio.channels[0].length / item.audio.rate)}`;
      const output = item.out ? `${TARGETS[item.out.target].label} · ${lu.formatBytes(item.out.blob.size)}` : item.convertError ?? '–';
      const actions = el('div', { class: 'row' },
        el('button', { type: 'button', class: 'btn btn-quiet', text: i === active ? 'Shown' : 'Show', disabled: !item.audio || i === active, on: { click: () => select(i) } }),
        item.out ? el('button', { type: 'button', class: 'btn btn-secondary', text: 'Download', on: { click: () => lu.triggerDownload(item.out.name, item.out.blob) } }) : null);
      return el('tr', { data: { index: String(i), active: String(i === active) },
        }, el('td', { text: item.name }), el('td', { text: input }), el('td', { text: output }), el('td', {}, actions));
    }));
  };

  const render = () => {
    renderSource();
    renderResult();
    renderQueue();
    clearBtn.hidden = items.length === 0;
    convertBtn.disabled = !items.some((item) => item.audio);
  };

  const select = (index) => {
    active = index;
    render();
  };

  // --- Loading ---

  const load = async (file) => {
    const item = { file, name: file.name };
    try {
      if (file.size > MAX_FILE_BYTES) throw new Error(`The file ${file.name} is ${lu.formatBytes(file.size)}; the limit is ${MAX_FILE_BYTES / 1024 / 1024} MiB.`);
      const bytes = await lu.readFile(file, MAX_FILE_BYTES);
      const info = detect(bytes);
      if (!info.format) throw new Error(`The file ${file.name} is not an audio file this tool knows.`);
      if (info.duration > MAX_SECONDS) throw new Error(`The file ${file.name} is ${clock(info.duration)} long; the limit is ${MAX_SECONDS / 60} minutes.`);
      const audio = await decode(bytes, info);
      if (audio.channels[0].length / audio.rate > MAX_SECONDS) throw new Error(`The file ${file.name} is longer than ${MAX_SECONDS / 60} minutes.`);
      item.info = info;
      item.audio = audio;
    } catch (err) {
      item.error = lu.errorText(err);
    }
    return item;
  };

  const take = async (files) => {
    if (working || !files.length) return;
    working = true;
    try {
      await lu.busy(controls, async () => {
        const loaded = [];
        for (let i = 0; i < files.length; i++) {
          say(files.length > 1 ? `Reading ${i + 1} of ${files.length}: ${files[i].name}…` : `Reading ${files[i].name}…`);
          loaded.push(await load(files[i]));
        }
        items = loaded;
        active = Math.max(0, items.findIndex((item) => item.audio));
        render();
        const good = items.filter((item) => item.audio).length;
        if (!good) say(items.length === 1 ? items[0].error : `None of the ${items.length} files could be read. ${items[0].error}`, 'error');
        else if (good < items.length) say(`${good} of ${items.length} files are ready. ${items.find((item) => item.error).error}`, 'error');
        else say(good === 1 ? 'Ready to convert.' : `${good} files are ready to convert.`, 'success');
      });
    } finally {
      working = false;
      convertBtn.disabled = !items.some((item) => item.audio);
    }
  };

  // --- Converting ---

  const run = async () => {
    if (working) return;
    const ready = items.filter((item) => item.audio);
    if (!ready.length) return;
    working = true;
    const options = settings();
    try {
      await lu.busy(controls, async () => {
        let failures = 0;
        let lastError = '';
        for (const [n, item] of ready.entries()) {
          const prefix = ready.length > 1 ? `Converting ${n + 1} of ${ready.length}: ` : 'Converting: ';
          delete item.out;
          delete item.convertError;
          try {
            say(`${prefix}${item.name}…`);
            const made = await convert(item.audio, options, async (fraction) => {
              say(`${prefix}${item.name} · ${Math.round(fraction * 100)}%`);
              await pause();
            });
            const blob = new Blob([made.bytes], { type: TARGETS[options.target].mime });
            item.out = { blob, target: options.target, name: outputName(item.name, options.target), details: made.details, notes: made.notes };
          } catch (err) {
            failures++;
            lastError = lu.errorText(err);
            item.convertError = lastError;
          }
        }
        render();
        if (failures === 0) {
          const total = ready.reduce((sum, item) => sum + item.out.blob.size, 0);
          say(ready.length === 1 ? `Done: ${ready[0].out.name} is ${lu.formatBytes(total)}.` : `Done: ${ready.length} files, ${lu.formatBytes(total)} together.`, 'success');
        } else {
          say(ready.length === 1 ? lastError : `${failures} of ${ready.length} files could not be converted. ${lastError}`, 'error');
        }
      });
    } finally {
      working = false;
      convertBtn.disabled = !items.some((item) => item.audio);
    }
  };

  // --- Events ---

  lu.bindDropzone(zone, fileInput, (files) => take(files));
  sampleBtn.addEventListener('click', () => {
    take([new File([sampleTone()], 'sample-tone-440hz.wav', { type: 'audio/wav' })]);
  });
  clearBtn.addEventListener('click', () => {
    items = [];
    active = 0;
    fileInput.value = '';
    say('');
    render();
  });
  convertBtn.addEventListener('click', run);
  downloadBtn.addEventListener('click', () => {
    const out = items[active]?.out;
    if (out) lu.triggerDownload(out.name, out.blob);
  });
  zipBtn.addEventListener('click', async () => {
    const done = items.filter((item) => item.out);
    const entries = await Promise.all(done.map(async (item) => ({ name: item.out.name, data: new Uint8Array(await item.out.blob.arrayBuffer()) })));
    lu.triggerDownload('converted-audio.zip', buildStoreZip(entries), 'application/zip');
  });
  for (const button of formatButtons) {
    button.addEventListener('click', () => {
      if (button.disabled) return;
      target = button.dataset.format;
      syncFormat();
      forget();
    });
  }
  for (const control of [bitrate, depth, rateSelect, channelSelect, normalizeBox]) control.addEventListener('change', forget);
  const trimChanged = () => {
    forget();
    drawWave();
  };
  trimStart.addEventListener('input', trimChanged);
  trimEnd.addEventListener('input', trimChanged);

  // The drawing takes the colour of the theme, so it follows a change of it.
  new MutationObserver(drawWave).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', drawWave);

  trimNote.textContent = TRIM_HINT;
  syncFormat();
  render();
  canEncode().then((found) => {
    encoders = found;
    syncFormat();
  });
}
