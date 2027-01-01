// UUID / ULID Generator & Inspector.
//
// Browser twin of pkg/tools/uuidulid: RFC 9562 UUID (v4, v5, monotonic v7,
// Nil/Max, plus parsing v1–v8) and Crockford Base32 ULID generation, parsing,
// validation, timestamp extraction, lossless 128-bit conversion and byte layout.

export const CROCKFORD_ALPHABET = '0123456789ABCDEFGHJKMNPQRSTVWXYZ';
export const MAX_TIMESTAMP_MS = 281474976710655; // 2^48 - 1
export const LIMITS = { minQuantity: 1, maxQuantity: 100, defaultQuantity: 1 };

export const NAMESPACES = {
  dns: '6ba7b810-9dad-11d1-80b4-00c04fd430c8',
  url: '6ba7b811-9dad-11d1-80b4-00c04fd430c8',
  oid: '6ba7b812-9dad-11d1-80b4-00c04fd430c8',
  x500: '6ba7b814-9dad-11d1-80b4-00c04fd430c8',
};

export const KINDS = [
  { id: 'uuidv7', label: 'UUID v7 (Time-ordered)' },
  { id: 'uuidv4', label: 'UUID v4 (Random)' },
  { id: 'ulid', label: 'ULID (Sortable Base32)' },
  { id: 'uuidv5', label: 'UUID v5 (Name-based SHA-1)' },
];

export const STYLES = [
  { id: 'plain', label: 'Standard (8-4-4-4-12)' },
  { id: 'compact', label: 'No hyphens (32 hex)' },
  { id: 'urn', label: 'URN (urn:uuid:…)' },
  { id: 'braces', label: 'Braces ({…})' },
];

export const EXPORT_FORMATS = [
  { id: 'newline', label: 'Newline' },
  { id: 'json', label: 'JSON array' },
  { id: 'csv', label: 'CSV' },
];

const GREGORIAN_OFFSET_100NS = 122192928000000000n;
const HEX_LOWER = '0123456789abcdef';
const HEX_UPPER = '0123456789ABCDEF';

const CROCKFORD_DECODE = (() => {
  const table = new Int8Array(256).fill(-1);
  for (let i = 0; i < CROCKFORD_ALPHABET.length; i++) {
    const code = CROCKFORD_ALPHABET.charCodeAt(i);
    table[code] = i;
    if (code >= 65 && code <= 90) table[code + 32] = i;
  }
  return table;
})();

const HEX_DECODE = (() => {
  const table = new Int8Array(256).fill(-1);
  for (let i = 0; i < 10; i++) table[48 + i] = i;
  for (let i = 0; i < 6; i++) {
    table[65 + i] = 10 + i;
    table[97 + i] = 10 + i;
  }
  return table;
})();

function fail(message) {
  throw new Error(message);
}

function encodeUUIDHex(bytes, uppercase) {
  const digits = uppercase ? HEX_UPPER : HEX_LOWER;
  let out = '';
  for (let i = 0; i < 16; i++) {
    if (i === 4 || i === 6 || i === 8 || i === 10) out += '-';
    const v = bytes[i];
    out += digits[v >>> 4] + digits[v & 0x0f];
  }
  return out;
}

function encodeCompactHex(bytes, uppercase) {
  const digits = uppercase ? HEX_UPPER : HEX_LOWER;
  let out = '';
  for (let i = 0; i < 16; i++) {
    const v = bytes[i];
    out += digits[v >>> 4] + digits[v & 0x0f];
  }
  return out;
}

export function formatUUID(bytes, { style = 'plain', uppercase = false } = {}) {
  const mode = style || 'plain';
  switch (mode) {
    case 'plain':
      return encodeUUIDHex(bytes, uppercase);
    case 'compact':
      return encodeCompactHex(bytes, uppercase);
    case 'urn':
      return 'urn:uuid:' + encodeUUIDHex(bytes, uppercase);
    case 'braces':
      return '{' + encodeUUIDHex(bytes, uppercase) + '}';
    default:
      fail(`Unknown UUID format style "${mode}".`);
  }
}

function encodeBlock40(bytes, offset) {
  const a = bytes[offset];
  const b = bytes[offset + 1];
  const c = bytes[offset + 2];
  const d = bytes[offset + 3];
  const e = bytes[offset + 4];
  return (
    CROCKFORD_ALPHABET[(a & 0xf8) >>> 3] +
    CROCKFORD_ALPHABET[((a & 0x07) << 2) | ((b & 0xc0) >>> 6)] +
    CROCKFORD_ALPHABET[(b & 0x3e) >>> 1] +
    CROCKFORD_ALPHABET[((b & 0x01) << 4) | ((c & 0xf0) >>> 4)] +
    CROCKFORD_ALPHABET[((c & 0x0f) << 1) | ((d & 0x80) >>> 7)] +
    CROCKFORD_ALPHABET[(d & 0x7c) >>> 2] +
    CROCKFORD_ALPHABET[((d & 0x03) << 3) | ((e & 0xe0) >>> 5)] +
    CROCKFORD_ALPHABET[e & 0x1f]
  );
}

export function formatULID(bytes) {
  const b0 = bytes[0];
  const b1 = bytes[1];
  const b2 = bytes[2];
  const b3 = bytes[3];
  const b4 = bytes[4];
  const b5 = bytes[5];
  const head =
    CROCKFORD_ALPHABET[(b0 & 0xe0) >>> 5] +
    CROCKFORD_ALPHABET[b0 & 0x1f] +
    CROCKFORD_ALPHABET[(b1 & 0xf8) >>> 3] +
    CROCKFORD_ALPHABET[((b1 & 0x07) << 2) | ((b2 & 0xc0) >>> 6)] +
    CROCKFORD_ALPHABET[(b2 & 0x3e) >>> 1] +
    CROCKFORD_ALPHABET[((b2 & 0x01) << 4) | ((b3 & 0xf0) >>> 4)] +
    CROCKFORD_ALPHABET[((b3 & 0x0f) << 1) | ((b4 & 0x80) >>> 7)] +
    CROCKFORD_ALPHABET[(b4 & 0x7c) >>> 2] +
    CROCKFORD_ALPHABET[((b4 & 0x03) << 3) | ((b5 & 0xe0) >>> 5)] +
    CROCKFORD_ALPHABET[b5 & 0x1f];
  return head + encodeBlock40(bytes, 6) + encodeBlock40(bytes, 11);
}

function decodeBlock40(dst, dstOffset, vals, valOffset) {
  const v0 = vals[valOffset];
  const v1 = vals[valOffset + 1];
  const v2 = vals[valOffset + 2];
  const v3 = vals[valOffset + 3];
  const v4 = vals[valOffset + 4];
  const v5 = vals[valOffset + 5];
  const v6 = vals[valOffset + 6];
  const v7 = vals[valOffset + 7];
  dst[dstOffset] = ((v0 << 3) | (v1 >>> 2)) & 0xff;
  dst[dstOffset + 1] = ((v1 << 6) | (v2 << 1) | (v3 >>> 4)) & 0xff;
  dst[dstOffset + 2] = ((v3 << 4) | (v4 >>> 1)) & 0xff;
  dst[dstOffset + 3] = ((v4 << 7) | (v5 << 2) | (v6 >>> 3)) & 0xff;
  dst[dstOffset + 4] = ((v6 << 5) | v7) & 0xff;
}

export function parseULID(input) {
  const s = String(input ?? '').trim();
  if (s.length !== 26) fail(`Invalid ULID: expected 26 characters, got ${s.length}.`);
  const v = new Uint8Array(26);
  for (let i = 0; i < 26; i++) {
    const code = s.charCodeAt(i);
    const digit = code < 256 ? CROCKFORD_DECODE[code] : -1;
    if (digit < 0) fail(`Invalid ULID: invalid Crockford Base32 character "${s[i]}" at position ${i + 1}.`);
    v[i] = digit;
  }
  if (v[0] > 7) {
    fail(`Invalid ULID: leading character "${s[0]}" overflows 128 bits (maximum is 7ZZZZZZZZZZZZZZZZZZZZZZZZZ).`);
  }
  const bytes = new Uint8Array(16);
  bytes[0] = ((v[0] << 5) | v[1]) & 0xff;
  bytes[1] = ((v[2] << 3) | (v[3] >>> 2)) & 0xff;
  bytes[2] = ((v[3] << 6) | (v[4] << 1) | (v[5] >>> 4)) & 0xff;
  bytes[3] = ((v[5] << 4) | (v[6] >>> 1)) & 0xff;
  bytes[4] = ((v[6] << 7) | (v[7] << 2) | (v[8] >>> 3)) & 0xff;
  bytes[5] = ((v[8] << 5) | v[9]) & 0xff;
  decodeBlock40(bytes, 6, v, 10);
  decodeBlock40(bytes, 11, v, 18);
  return bytes;
}

function decodeHex32(hexStr, errorMessage) {
  const bytes = new Uint8Array(16);
  for (let i = 0; i < 16; i++) {
    const c1 = hexStr.charCodeAt(2 * i);
    const c2 = hexStr.charCodeAt(2 * i + 1);
    const hi = c1 < 256 ? HEX_DECODE[c1] : -1;
    const lo = c2 < 256 ? HEX_DECODE[c2] : -1;
    if (hi < 0 || lo < 0) fail(errorMessage);
    bytes[i] = (hi << 4) | lo;
  }
  return bytes;
}

export function parseUUID(input) {
  const s = String(input ?? '').trim();
  if (!s) fail('Enter a UUID or ULID to inspect.');

  let format = 'Standard UUID';
  let raw = s;
  if (s.length >= 9 && s.slice(0, 9).toLowerCase() === 'urn:uuid:') {
    format = 'URN';
    raw = s.slice(9);
    if (raw.length !== 36) fail('Invalid UUID: URN must contain a 36-character hyphenated UUID.');
  } else if (s.startsWith('{') || s.endsWith('}')) {
    if (!s.startsWith('{') || !s.endsWith('}')) fail('Invalid UUID: unmatched braces.');
    format = 'Braced GUID';
    raw = s.slice(1, -1);
    if (raw.length !== 36) fail('Invalid UUID: braced UUID must contain a 36-character hyphenated UUID.');
  } else if (s.length === 32) {
    return {
      bytes: decodeHex32(s, 'Invalid UUID: compact UUID must contain 32 hexadecimal characters.'),
      inputFormat: 'Compact hex',
    };
  } else if (s.length !== 36) {
    fail('Invalid UUID: expected 36-character hyphenated UUID, 32-character hex, URN or braced GUID.');
  }

  if (raw[8] !== '-' || raw[13] !== '-' || raw[18] !== '-' || raw[23] !== '-') {
    fail('Invalid UUID: hyphens must be at positions 9, 14, 19 and 24 (8-4-4-4-12).');
  }
  const stripped = raw.slice(0, 8) + raw.slice(9, 13) + raw.slice(14, 18) + raw.slice(19, 23) + raw.slice(24, 36);
  return {
    bytes: decodeHex32(stripped, 'Invalid UUID: contains non-hexadecimal characters.'),
    inputFormat: format,
  };
}

export function parse(input) {
  const s = String(input ?? '').trim();
  if (!s) fail('Enter a UUID or ULID to inspect.');
  if (s.length === 26) {
    return { bytes: parseULID(s), inputKind: 'ulid', inputFormat: 'ULID' };
  }
  const parsed = parseUUID(s);
  return { bytes: parsed.bytes, inputKind: 'uuid', inputFormat: parsed.inputFormat };
}

export function uuidToULID(input) {
  return formatULID(parseUUID(input).bytes);
}

export function ulidToUUID(input) {
  return formatUUID(parseULID(input), { style: 'plain', uppercase: false });
}

// Pure-JS FIPS 180-4 SHA-1 so deterministic UUID v5 generation works
// synchronously in every context (including non-HTTPS local hosts and tests).
function sha1(data) {
  const len = data.length;
  const totalLen = ((len + 9 + 63) & ~63);
  const padded = new Uint8Array(totalLen);
  padded.set(data);
  padded[len] = 0x80;
  const view = new DataView(padded.buffer);
  const bitLenHi = Math.floor((len * 8) / 0x100000000);
  const bitLenLo = (len * 8) >>> 0;
  view.setUint32(totalLen - 8, bitLenHi, false);
  view.setUint32(totalLen - 4, bitLenLo, false);

  let h0 = 0x67452301;
  let h1 = 0xefcdab89;
  let h2 = 0x98badcfe;
  let h3 = 0x10325476;
  let h4 = 0xc3d2e1f0;
  const w = new Uint32Array(80);

  for (let offset = 0; offset < totalLen; offset += 64) {
    for (let i = 0; i < 16; i++) w[i] = view.getUint32(offset + i * 4, false);
    for (let i = 16; i < 80; i++) {
      const t = w[i - 3] ^ w[i - 8] ^ w[i - 14] ^ w[i - 16];
      w[i] = ((t << 1) | (t >>> 31)) >>> 0;
    }
    let a = h0;
    let b = h1;
    let c = h2;
    let d = h3;
    let e = h4;
    for (let i = 0; i < 80; i++) {
      let f;
      let k;
      if (i < 20) {
        f = (b & c) | (~b & d);
        k = 0x5a827999;
      } else if (i < 40) {
        f = b ^ c ^ d;
        k = 0x6ed9eba1;
      } else if (i < 60) {
        f = (b & c) | (b & d) | (c & d);
        k = 0x8f1bbcdc;
      } else {
        f = b ^ c ^ d;
        k = 0xca62c1d6;
      }
      const temp = ((((a << 5) | (a >>> 27)) >>> 0) + f + e + k + w[i]) >>> 0;
      e = d;
      d = c;
      c = ((b << 30) | (b >>> 2)) >>> 0;
      b = a;
      a = temp;
    }
    h0 = (h0 + a) >>> 0;
    h1 = (h1 + b) >>> 0;
    h2 = (h2 + c) >>> 0;
    h3 = (h3 + d) >>> 0;
    h4 = (h4 + e) >>> 0;
  }

  const out = new Uint8Array(20);
  const outView = new DataView(out.buffer);
  outView.setUint32(0, h0, false);
  outView.setUint32(4, h1, false);
  outView.setUint32(8, h2, false);
  outView.setUint32(12, h3, false);
  outView.setUint32(16, h4, false);
  return out;
}

export function generateV4(fillRandom = (buf) => crypto.getRandomValues(buf)) {
  const bytes = new Uint8Array(16);
  fillRandom(bytes);
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  return bytes;
}

export function generateV5(namespaceInput, name) {
  const nsBytes = namespaceInput instanceof Uint8Array ? namespaceInput : parseUUID(namespaceInput).bytes;
  if (nsBytes.length !== 16) fail('Namespace UUID must be 16 bytes.');
  const nameBytes = new TextEncoder().encode(String(name ?? ''));
  const combined = new Uint8Array(16 + nameBytes.length);
  combined.set(nsBytes, 0);
  combined.set(nameBytes, 16);
  const sum = sha1(combined);
  const bytes = sum.slice(0, 16);
  bytes[6] = (bytes[6] & 0x0f) | 0x50;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  return bytes;
}

function putUint48(bytes, value) {
  let v = value;
  for (let i = 5; i >= 0; i--) {
    bytes[i] = v % 256;
    v = Math.floor(v / 256);
  }
}

function getUint48(bytes) {
  return (
    bytes[0] * 0x10000000000 +
    bytes[1] * 0x100000000 +
    ((bytes[2] << 24) >>> 0) +
    (bytes[3] << 16) +
    (bytes[4] << 8) +
    bytes[5]
  );
}

function incUUIDv7Random(bytes) {
  for (let i = 15; i >= 9; i--) {
    bytes[i] = (bytes[i] + 1) & 0xff;
    if (bytes[i] !== 0) return true;
  }
  const low6 = (bytes[8] & 0x3f) + 1;
  if (low6 < 0x40) {
    bytes[8] = 0x80 | low6;
    return true;
  }
  bytes[8] = 0x80;
  bytes[7] = (bytes[7] + 1) & 0xff;
  if (bytes[7] !== 0) return true;
  const low4 = (bytes[6] & 0x0f) + 1;
  if (low4 < 0x10) {
    bytes[6] = 0x70 | low4;
    return true;
  }
  bytes[6] = 0x70;
  return false;
}

export function createGenerator({ fillRandom = (buf) => crypto.getRandomValues(buf), now = () => Date.now() } = {}) {
  let v7Init = false;
  let v7LastMs = 0;
  let v7Last = new Uint8Array(16);

  let ulidInit = false;
  let ulidLastMs = 0;
  let ulidLast = new Uint8Array(16);

  return {
    v4() {
      return generateV4(fillRandom);
    },
    v7(unixMs = now()) {
      if (!Number.isInteger(unixMs) || unixMs < 0 || unixMs > MAX_TIMESTAMP_MS) {
        fail('Timestamp must be between 0 and 281474976710655 ms.');
      }
      if (!v7Init || unixMs > v7LastMs) {
        const bytes = new Uint8Array(16);
        const rand = new Uint8Array(10);
        fillRandom(rand);
        bytes.set(rand, 6);
        putUint48(bytes, unixMs);
        bytes[6] = (bytes[6] & 0x0f) | 0x70;
        bytes[8] = (bytes[8] & 0x3f) | 0x80;
        v7Init = true;
        v7LastMs = unixMs;
        v7Last = bytes.slice();
        return bytes;
      }
      const bytes = v7Last.slice();
      if (!incUUIDv7Random(bytes)) {
        if (v7LastMs >= MAX_TIMESTAMP_MS) fail('Monotonic counter overflowed the 48-bit timestamp range.');
        v7LastMs += 1;
        putUint48(bytes, v7LastMs);
        bytes[6] = 0x70;
        bytes[7] = 0x00;
        bytes[8] = 0x80;
        bytes.fill(0, 9);
      }
      v7Last = bytes.slice();
      return bytes;
    },
    ulid(unixMs = now()) {
      if (!Number.isInteger(unixMs) || unixMs < 0 || unixMs > MAX_TIMESTAMP_MS) {
        fail('Timestamp must be between 0 and 281474976710655 ms.');
      }
      if (!ulidInit || unixMs > ulidLastMs) {
        const bytes = new Uint8Array(16);
        const rand = new Uint8Array(10);
        fillRandom(rand);
        bytes.set(rand, 6);
        putUint48(bytes, unixMs);
        ulidInit = true;
        ulidLastMs = unixMs;
        ulidLast = bytes.slice();
        return bytes;
      }
      const bytes = ulidLast.slice();
      let carried = true;
      for (let i = 15; i >= 6; i--) {
        bytes[i] = (bytes[i] + 1) & 0xff;
        if (bytes[i] !== 0) {
          carried = false;
          break;
        }
      }
      if (carried) {
        if (ulidLastMs >= MAX_TIMESTAMP_MS) fail('Monotonic counter overflowed the 48-bit timestamp range.');
        ulidLastMs += 1;
        putUint48(bytes, ulidLastMs);
      }
      ulidLast = bytes.slice();
      return bytes;
    },
  };
}

function isAllByte(bytes, val) {
  for (let i = 0; i < 16; i++) if (bytes[i] !== val) return false;
  return true;
}

function classifyVariant(octet8) {
  if ((octet8 & 0x80) === 0x00) return 'NCS (backward compatibility)';
  if ((octet8 & 0xc0) === 0x80) return 'RFC 9562 / RFC 4122';
  if ((octet8 & 0xe0) === 0xc0) return 'Microsoft (COM / DCOM)';
  return 'Reserved (future)';
}

function versionSummary(ver) {
  switch (ver) {
    case 1:
      return 'Gregorian time-based (100-ns ticks since 1582)';
    case 2:
      return 'DCE Security';
    case 3:
      return 'MD5 name-based (deterministic)';
    case 4:
      return 'Random (122 bits of entropy)';
    case 5:
      return 'SHA-1 name-based (deterministic)';
    case 6:
      return 'Reordered Gregorian time-based (RFC 9562)';
    case 7:
      return 'Unix epoch time-ordered (RFC 9562)';
    case 8:
      return 'Custom / vendor-specific (RFC 9562)';
    default:
      return 'Non-standard UUID';
  }
}

function gregorian100nsToUnixMs(ts100ns) {
  const diff = ts100ns - GREGORIAN_OFFSET_100NS;
  let q = diff / 10000n;
  const r = diff % 10000n;
  if (r < 0n) q -= 1n;
  return Number(q);
}

function extractV1TimestampMs(bytes) {
  const timeLow =
    (BigInt(bytes[0]) << 24n) | (BigInt(bytes[1]) << 16n) | (BigInt(bytes[2]) << 8n) | BigInt(bytes[3]);
  const timeMid = (BigInt(bytes[4]) << 8n) | BigInt(bytes[5]);
  const timeHigh = (BigInt(bytes[6] & 0x0f) << 8n) | BigInt(bytes[7]);
  return gregorian100nsToUnixMs((timeHigh << 48n) | (timeMid << 32n) | timeLow);
}

function extractV6TimestampMs(bytes) {
  const timeHigh =
    (BigInt(bytes[0]) << 24n) | (BigInt(bytes[1]) << 16n) | (BigInt(bytes[2]) << 8n) | BigInt(bytes[3]);
  const timeMid = (BigInt(bytes[4]) << 8n) | BigInt(bytes[5]);
  const timeLow = (BigInt(bytes[6] & 0x0f) << 8n) | BigInt(bytes[7]);
  return gregorian100nsToUnixMs((timeHigh << 28n) | (timeMid << 12n) | timeLow);
}

function formatNode(bytes) {
  const parts = [];
  for (let i = 10; i < 16; i++) {
    parts.push(HEX_LOWER[bytes[i] >>> 4] + HEX_LOWER[bytes[i] & 0x0f]);
  }
  return parts.join(':');
}

function byteRole(inputKind, ver, idx) {
  if (inputKind === 'ulid') {
    if (idx < 6) return { role: 'timestamp', label: 'Timestamp (48-bit Unix ms)' };
    return { role: 'random', label: 'Randomness (80-bit CSPRNG)' };
  }
  if (ver === 0 || ver === 15) return { role: 'fixed', label: 'Sentinel bits' };
  if (ver === 7) {
    if (idx < 6) return { role: 'timestamp', label: 'Timestamp (48-bit Unix ms)' };
    if (idx === 6) return { role: 'meta', label: 'Version (7) + rand_a' };
    if (idx === 7) return { role: 'random', label: 'rand_a' };
    if (idx === 8) return { role: 'meta', label: 'Variant (10) + rand_b' };
    return { role: 'random', label: 'rand_b' };
  }
  if (ver === 1 || ver === 6) {
    if (idx < 6) return { role: 'timestamp', label: 'Gregorian timestamp' };
    if (idx === 6) return { role: 'meta', label: `Version (${ver}) + timestamp` };
    if (idx === 7) return { role: 'timestamp', label: 'Gregorian timestamp' };
    if (idx === 8) return { role: 'meta', label: 'Variant (10) + clock_seq' };
    if (idx === 9) return { role: 'meta', label: 'clock_seq' };
    return { role: 'random', label: 'Node ID (48-bit)' };
  }
  if (ver === 3 || ver === 5) {
    if (idx === 6) return { role: 'meta', label: `Version (${ver}) + hash` };
    if (idx === 8) return { role: 'meta', label: 'Variant (10) + hash' };
    return { role: 'random', label: 'Hash bits' };
  }
  if (ver === 4) {
    if (idx === 6) return { role: 'meta', label: 'Version (4) + random' };
    if (idx === 8) return { role: 'meta', label: 'Variant (10) + random' };
    return { role: 'random', label: 'Random bits' };
  }
  if (idx === 6) return { role: 'meta', label: 'Version nibble' };
  if (idx === 8) return { role: 'meta', label: 'Variant bits' };
  return { role: 'random', label: 'Payload bits' };
}

function buildLayout(bytes, inputKind, ver) {
  const layout = [];
  for (let i = 0; i < 16; i++) {
    const { role, label } = byteRole(inputKind, ver, i);
    layout.push({
      index: i,
      hex: HEX_UPPER[bytes[i] >>> 4] + HEX_UPPER[bytes[i] & 0x0f],
      role,
      label,
    });
  }
  return layout;
}

export function inspect(input) {
  const { bytes, inputKind, inputFormat } = parse(input);
  const standard = encodeUUIDHex(bytes, false);
  const info = {
    inputKind,
    inputFormat,
    type: '',
    summary: '',
    version: -1,
    variant: '',
    hasTimestamp: false,
    timestampMs: 0,
    timestampUtc: '',
    hasClockSeq: false,
    clockSeq: 0,
    node: '',
    standard,
    compact: encodeCompactHex(bytes, false),
    urn: 'urn:uuid:' + standard,
    braces: '{' + standard + '}',
    ulid: formatULID(bytes),
    layout: [],
  };

  if (inputKind === 'ulid') {
    info.type = 'ULID';
    info.summary = 'Crockford Base32 · 48-bit Unix ms timestamp + 80-bit random';
    info.variant = 'ULID (Crockford Base32)';
    info.hasTimestamp = true;
    info.timestampMs = getUint48(bytes);
    info.timestampUtc = new Date(info.timestampMs).toISOString();
    info.layout = buildLayout(bytes, 'ulid', -1);
  } else if (isAllByte(bytes, 0x00)) {
    info.type = 'Nil UUID';
    info.summary = 'All-zero sentinel UUID (RFC 9562)';
    info.version = 0;
    info.variant = 'Nil (all zeros)';
    info.layout = buildLayout(bytes, 'uuid', 0);
  } else if (isAllByte(bytes, 0xff)) {
    info.type = 'Max UUID';
    info.summary = 'All-one sentinel UUID (RFC 9562)';
    info.version = 15;
    info.variant = 'Max (all ones)';
    info.layout = buildLayout(bytes, 'uuid', 15);
  } else {
    info.variant = classifyVariant(bytes[8]);
    const ver = bytes[6] >>> 4;
    info.version = ver;
    if (info.variant === 'RFC 9562 / RFC 4122' && ver >= 1 && ver <= 8) {
      info.type = `UUID v${ver}`;
      info.summary = versionSummary(ver);
      if (ver === 1) {
        info.hasTimestamp = true;
        info.timestampMs = extractV1TimestampMs(bytes);
        info.timestampUtc = new Date(info.timestampMs).toISOString();
        info.hasClockSeq = true;
        info.clockSeq = ((bytes[8] & 0x3f) << 8) | bytes[9];
        info.node = formatNode(bytes);
      } else if (ver === 6) {
        info.hasTimestamp = true;
        info.timestampMs = extractV6TimestampMs(bytes);
        info.timestampUtc = new Date(info.timestampMs).toISOString();
        info.hasClockSeq = true;
        info.clockSeq = ((bytes[8] & 0x3f) << 8) | bytes[9];
        info.node = formatNode(bytes);
      } else if (ver === 7) {
        info.hasTimestamp = true;
        info.timestampMs = getUint48(bytes);
        info.timestampUtc = new Date(info.timestampMs).toISOString();
      }
      info.layout = buildLayout(bytes, 'uuid', ver);
    } else {
      info.type = 'UUID (non-standard)';
      info.summary = 'Non-RFC 9562 variant or reserved version nibble';
      info.layout = buildLayout(bytes, 'uuid', -1);
    }
  }
  return info;
}

export function formatBatch(items, format = 'newline') {
  const mode = format || 'newline';
  switch (mode) {
    case 'newline':
      return items.join('\n');
    case 'json':
      return items.length === 0 ? '[]' : JSON.stringify(items, null, 2);
    case 'csv':
      return ['id', ...items.map((item) => (/[",\r\n]/.test(item) ? `"${item.replaceAll('"', '""')}"` : item))].join('\n');
    default:
      fail(`Unknown export format "${mode}".`);
  }
}

const KIND_HINTS = {
  uuidv7: 'RFC 9562 time-ordered UUID. Monotonic within the same millisecond using Web Crypto.',
  uuidv4: 'RFC 9562 random UUID with 122 bits of Web Crypto CSPRNG entropy.',
  ulid: '26-character Crockford Base32 ULID: 48-bit Unix ms timestamp + 80-bit monotonic Web Crypto randomness.',
  uuidv5: 'Deterministic SHA-1 name-based UUID. The same namespace and name always produce the same identifier.',
};

const ROLE_LEGEND = {
  timestamp: 'Timestamp bits',
  meta: 'Version / variant / clock_seq',
  random: 'Random / hash / node bits',
  fixed: 'Sentinel bits',
};

function formatLocalTime(unixMs) {
  const d = new Date(unixMs);
  if (Number.isNaN(d.getTime())) return 'Out of local Date range';
  try {
    return d.toLocaleString(undefined, {
      year: 'numeric',
      month: 'short',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      fractionalSecondDigits: 3,
      timeZoneName: 'short',
    });
  } catch {
    return d.toString();
  }
}

export function init(lu) {
  const { $, $$, el } = lu;
  const generator = createGenerator();

  const kindSelect = $('#uu-kind');
  const qtyWrap = $('#uu-qty-wrap');
  const qtyInput = $('#uu-qty');
  const qtyValue = $('#uu-qty-value');
  const qtyPresets = $$('[data-qty]');
  const v5Fields = $('#uu-v5-fields');
  const nsSelect = $('#uu-ns');
  const nsCustomWrap = $('#uu-ns-custom-wrap');
  const nsCustomInput = $('#uu-ns-custom');
  const nameInput = $('#uu-name');
  const formatFields = $('#uu-format-fields');
  const styleSelect = $('#uu-style');
  const upperCheck = $('#uu-upper');
  const kindHint = $('#uu-kind-hint');

  const singleWrap = $('#uu-single-wrap');
  const singleOutput = $('#uu-output');
  const singleMeta = $('#uu-single-meta');
  const bulkWrap = $('#uu-bulk-wrap');
  const bulkMeta = $('#uu-bulk-meta');
  const bulkList = $('#uu-bulk-list');
  const exportFormatSelect = $('#uu-export-format');
  const genStatus = $('#uu-gen-status');

  const inspectTabBtn = $('#uu-tab-inspect-tab');
  const inspectInput = $('#uu-inspect-input');
  const validityPill = $('#uu-validity');
  const typeLabel = $('#uu-type-label');
  const typeSummary = $('#uu-type-summary');
  const inspectStatus = $('#uu-inspect-status');
  const inspectResult = $('#uu-inspect-result');
  const metaSpec = $('#uu-meta-spec');
  const formsList = $('#uu-forms-list');
  const byteGrid = $('#uu-byte-grid');
  const byteLegend = $('#uu-byte-legend');

  let currentItems = [];
  let currentBytes = [];

  const openInspector = (idText) => {
    inspectInput.value = idText;
    renderInspect();
    inspectTabBtn.click();
    inspectInput.focus();
  };

  const syncPresetButtons = (qty) => {
    for (const btn of qtyPresets) {
      btn.setAttribute('aria-pressed', String(Number(btn.dataset.qty) === qty));
    }
  };

  const syncControls = () => {
    const kind = kindSelect.value;
    const isV5 = kind === 'uuidv5';
    const isULID = kind === 'ulid';

    v5Fields.hidden = !isV5;
    nsCustomWrap.hidden = !isV5 || nsSelect.value !== 'custom';
    qtyWrap.hidden = isV5;
    formatFields.hidden = isULID;
    styleSelect.disabled = isULID;
    upperCheck.disabled = isULID;
    kindHint.textContent = KIND_HINTS[kind] ?? '';
  };

  const formatCurrent = () => {
    const kind = kindSelect.value;
    const style = styleSelect.value;
    const uppercase = upperCheck.checked;
    currentItems = currentBytes.map((b) => (kind === 'ulid' ? formatULID(b) : formatUUID(b, { style, uppercase })));
    renderGenerated();
  };

  const renderGenerated = () => {
    const kind = kindSelect.value;
    const kindLabel = KINDS.find((k) => k.id === kind)?.label ?? kind;

    if (currentItems.length <= 1) {
      singleWrap.hidden = false;
      bulkWrap.hidden = true;
      const val = currentItems[0] ?? '';
      singleOutput.value = val;
      if (val && currentBytes[0]) {
        const meta = inspect(val);
        const detail = meta.hasTimestamp ? `${meta.type} · ${meta.timestampUtc}` : `${meta.type} · ${meta.summary}`;
        singleMeta.textContent = detail;
      } else {
        singleMeta.textContent = '–';
      }
      return;
    }

    singleWrap.hidden = true;
    bulkWrap.hidden = false;
    bulkMeta.textContent = `${currentItems.length} × ${kindLabel}`;
    const fragment = document.createDocumentFragment();
    currentItems.forEach((value, idx) => {
      const num = String(idx + 1).padStart(2, '0');
      const copyBtn = el('button', {
        type: 'button',
        class: 'btn btn-quiet',
        text: 'Copy',
        on: { click: () => lu.copyText(value, copyBtn) },
      });
      const inspectBtn = el('button', {
        type: 'button',
        class: 'btn btn-quiet',
        text: 'Inspect',
        on: { click: () => openInspector(value) },
      });
      fragment.append(
        el(
          'li',
          { class: 'uu-bulk-item' },
          el('span', { class: 'uu-bulk-idx mono', text: num }),
          el('code', { class: 'uu-bulk-val', text: value }),
          el('span', { class: 'uu-bulk-actions' }, copyBtn, inspectBtn),
        ),
      );
    });
    bulkList.replaceChildren(fragment);
  };

  const generate = () => {
    syncControls();
    const kind = kindSelect.value;
    try {
      let qty = 1;
      if (kind !== 'uuidv5') {
        const rawQty = Number(qtyInput.value);
        if (!Number.isInteger(rawQty) || rawQty < LIMITS.minQuantity || rawQty > LIMITS.maxQuantity) {
          fail(`Quantity must be a whole number between ${LIMITS.minQuantity} and ${LIMITS.maxQuantity}.`);
        }
        qty = rawQty;
        qtyValue.textContent = String(qty);
        syncPresetButtons(qty);
      }

      const generated = [];
      if (kind === 'uuidv7') {
        for (let i = 0; i < qty; i++) generated.push(generator.v7());
      } else if (kind === 'uuidv4') {
        for (let i = 0; i < qty; i++) generated.push(generator.v4());
      } else if (kind === 'ulid') {
        for (let i = 0; i < qty; i++) generated.push(generator.ulid());
      } else if (kind === 'uuidv5') {
        const nsKey = nsSelect.value;
        const nsUUID = nsKey === 'custom' ? nsCustomInput.value : NAMESPACES[nsKey];
        if (!nsUUID.trim()) fail('Enter a valid custom namespace UUID.');
        generated.push(generateV5(nsUUID, nameInput.value));
      }

      currentBytes = generated;
      lu.setStatus(genStatus, '');
      formatCurrent();
    } catch (err) {
      currentBytes = [];
      currentItems = [];
      singleOutput.value = '';
      singleMeta.textContent = '–';
      bulkList.replaceChildren();
      lu.setStatus(genStatus, lu.errorText(err), 'error');
    }
  };

  const downloadGenerated = () => {
    if (!currentItems.length) return;
    const isBulk = currentItems.length > 1;
    const text = isBulk ? formatBatch(currentItems, exportFormatSelect.value) : currentItems[0];
    const filename = kindSelect.value === 'ulid' ? 'ulids.txt' : 'uuids.txt';
    lu.triggerDownload(filename, text + '\n', 'text/plain;charset=utf-8');
  };

  const renderInspect = () => {
    const raw = inspectInput.value.trim();
    if (!raw) {
      validityPill.dataset.state = 'empty';
      validityPill.textContent = 'Empty';
      typeLabel.textContent = 'Waiting for input';
      typeSummary.textContent = '';
      inspectResult.hidden = true;
      lu.setStatus(inspectStatus, '');
      return;
    }
    try {
      const info = inspect(raw);
      validityPill.dataset.state = 'valid';
      validityPill.textContent = 'Valid';
      typeLabel.textContent = info.type;
      typeSummary.textContent = info.summary;
      lu.setStatus(inspectStatus, '');
      inspectResult.hidden = false;

      const metaRows = [
        ['Type', info.type],
        ['Input format', info.inputFormat],
        ['Version', info.version >= 0 ? String(info.version) : 'N/A (ULID)'],
        ['Variant', info.variant],
      ];
      if (info.hasTimestamp) {
        metaRows.push(['Timestamp (UTC)', info.timestampUtc]);
        metaRows.push(['Timestamp (Local)', formatLocalTime(info.timestampMs)]);
        metaRows.push(['Unix ms', String(info.timestampMs)]);
      } else {
        metaRows.push(['Timestamp', 'None (non-temporal)']);
      }
      if (info.hasClockSeq) {
        metaRows.push(['Clock seq', `${info.clockSeq} (0x${info.clockSeq.toString(16).padStart(4, '0')})`]);
        metaRows.push(['Node ID', info.node]);
      }

      metaSpec.replaceChildren(
        ...metaRows.map(([term, value]) =>
          el('div', {}, el('dt', { text: term }), el('dd', { class: 'mono', text: value })),
        ),
      );

      const forms = [
        ['Standard UUID', info.standard],
        ['Compact hex', info.compact],
        ['URN', info.urn],
        ['Braces', info.braces],
        ['ULID (128-bit)', info.ulid],
      ];
      formsList.replaceChildren(
        ...forms.map(([label, value]) => {
          const btn = el('button', {
            type: 'button',
            class: 'btn btn-quiet',
            text: 'Copy',
            on: { click: () => lu.copyText(value, btn) },
          });
          return el(
            'div',
            { class: 'uu-form-row' },
            el('dt', { text: label }),
            el('dd', { class: 'uu-form-val' }, el('code', { text: value }), btn),
          );
        }),
      );

      const seenRoles = [];
      byteGrid.replaceChildren(
        ...info.layout.map((cell) => {
          if (!seenRoles.includes(cell.role)) seenRoles.push(cell.role);
          return el(
            'div',
            {
              class: 'uu-byte',
              role: 'listitem',
              data: { role: cell.role },
              title: `Byte ${cell.index}: 0x${cell.hex} — ${cell.label}`,
            },
            el('span', { class: 'uu-byte-idx mono', text: String(cell.index).padStart(2, '0') }),
            el('span', { class: 'uu-byte-hex mono', text: cell.hex }),
          );
        }),
      );

      byteLegend.replaceChildren(
        ...seenRoles.map((role) =>
          el(
            'li',
            { class: 'uu-legend-item' },
            el('span', { class: 'uu-legend-swatch', data: { role }, 'aria-hidden': 'true' }),
            el('span', { text: ROLE_LEGEND[role] ?? role }),
          ),
        ),
      );
    } catch (err) {
      validityPill.dataset.state = 'invalid';
      validityPill.textContent = 'Invalid';
      typeLabel.textContent = 'Unrecognized identifier';
      typeSummary.textContent = '';
      inspectResult.hidden = true;
      lu.setStatus(inspectStatus, lu.errorText(err), 'error');
    }
  };

  lu.bindTabs($('.tab-group'));

  kindSelect.addEventListener('change', generate);
  qtyInput.addEventListener('input', generate);
  for (const btn of qtyPresets) {
    btn.addEventListener('click', () => {
      qtyInput.value = btn.dataset.qty;
      generate();
    });
  }
  nsSelect.addEventListener('change', generate);
  nsCustomInput.addEventListener('input', generate);
  nameInput.addEventListener('input', generate);

  // Changing UUID style or casing reformats the existing IDs without losing them.
  styleSelect.addEventListener('change', () => {
    if (currentBytes.length) formatCurrent();
    else generate();
  });
  upperCheck.addEventListener('change', () => {
    if (currentBytes.length) formatCurrent();
    else generate();
  });

  $('#uu-regenerate').addEventListener('click', generate);
  $('#uu-regenerate-bulk').addEventListener('click', generate);
  $('#uu-inspect-single').addEventListener('click', () => {
    if (singleOutput.value) openInspector(singleOutput.value);
  });
  $('#uu-copy-all').addEventListener('click', (event) => {
    if (!currentItems.length) return;
    lu.copyText(formatBatch(currentItems, exportFormatSelect.value), event.currentTarget);
  });
  $('#uu-download-single').addEventListener('click', downloadGenerated);
  $('#uu-download-bulk').addEventListener('click', downloadGenerated);

  inspectInput.addEventListener('input', renderInspect);
  $('#uu-inspect-sample').addEventListener('click', () => {
    inspectInput.value = '017f22e2-79b0-7cc3-98c4-dc0c0c07398f';
    renderInspect();
    inspectInput.focus();
  });
  $('#uu-inspect-clear').addEventListener('click', () => {
    inspectInput.value = '';
    renderInspect();
    inspectInput.focus();
  });

  generate();
}

export const mcp = {
  generate: ({ kind = 'uuidv4', count = 1, namespace = '', name = '', style = 'plain', uppercase = false, export_format = '' } = {}) => {
    const n = Number(count) || 1;
    if (n < 1 || n > 1000) throw new Error('count must be between 1 and 1000');
    const gen = createGenerator();
    const k = String(kind || 'uuidv4').toLowerCase();
    const items = [];
    for (let i = 0; i < n; i++) {
      let bytes;
      if (k === 'uuidv4') bytes = gen.v4();
      else if (k === 'uuidv7') bytes = gen.v7();
      else if (k === 'ulid') bytes = gen.ulid();
      else if (k === 'uuidv5') {
        const ns = NAMESPACES[String(namespace).toLowerCase()] || namespace;
        if (!ns) throw new Error('namespace is required for uuidv5');
        bytes = generateV5(ns, String(name ?? ''));
      } else {
        throw new Error(`unsupported kind "${kind}"`);
      }
      items.push(k === 'ulid' ? formatULID(bytes) : formatUUID(bytes, { style, uppercase: Boolean(uppercase) }));
    }
    const res = { kind: k, items };
    if (export_format) res.formatted = formatBatch(items, export_format);
    return res;
  },
  inspect: ({ input } = {}) => {
    if (typeof input !== 'string' || !input.trim()) throw new Error('input is required');
    return inspect(input);
  },
  convert: ({ input, to } = {}) => {
    const target = String(to || '').toLowerCase();
    if (target === 'ulid') return { output: uuidToULID(input), format: 'ulid' };
    if (target === 'uuid') return { output: ulidToUUID(input), format: 'uuid' };
    throw new Error('to must be "uuid" or "ulid"');
  },
};
