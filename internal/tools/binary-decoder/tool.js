// Protobuf / MessagePack Decoder & Encoder: mirrors pkg/tools/bindec.

export const MAX_BINARY_BYTES = 2 << 20;
const MAX_DEPTH = 64;

export const SAMPLE_PROTOBUF_HEX = '08 96 01 12 0a 6c 69 62 72 65 75 74 69 6c 73 1a 0a 0a 06 76 30 2e 36 2e 30 10 53 21 1f 85 eb 51 b8 1e 09 40 28 01 28 02';
export const SAMPLE_PROTOBUF_MAP = '1=id\n2=service\n3=meta\n3.1=version\n3.2=delta\n4=score\n5=tags';
export const SAMPLE_MSGPACK_JSON = `{
  "service": "libreutils",
  "version": 6,
  "ok": true,
  "ratio": 0.75,
  "tags": ["go", "wasm"],
  "note": null
}`;

export class BinaryDecodeError extends Error {
  constructor(detail, offset = -1) {
    super(offset >= 0 ? `${detail} at byte offset ${offset}` : detail);
    this.name = 'BinaryDecodeError';
    this.detail = detail;
    this.offset = offset;
  }
}

const utf8Encoder = new TextEncoder();
const utf8DecoderStrict = new TextDecoder('utf-8', { fatal: true });

function bytesToHex(bytes, spaced = false) {
  let out = '';
  for (let i = 0; i < bytes.length; i++) {
    if (spaced && i > 0) out += ' ';
    out += bytes[i].toString(16).padStart(2, '0');
  }
  return out;
}

function bytesToBase64(bytes) {
  let bin = '';
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    bin += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(bin);
}

export function decodeInputBytes(raw, encoding = 'hex') {
  const trimmed = String(raw || '').trim();
  if (!trimmed) throw new BinaryDecodeError('input payload is empty', 0);
  if (encoding === 'base64') return decodeBase64Flexible(trimmed);
  return decodeHexFlexible(trimmed);
}

function decodeHexFlexible(s) {
  let clean = '';
  let i = 0;
  while (i < s.length) {
    const ch = s[i];
    if (ch === ' ' || ch === '\t' || ch === '\n' || ch === '\r' || ch === ':' || ch === '-' || ch === ',') {
      i++;
      continue;
    }
    if (ch === '0' && i + 1 < s.length && (s[i + 1] === 'x' || s[i + 1] === 'X')) {
      i += 2;
      continue;
    }
    const c = s.charCodeAt(i);
    if ((c >= 48 && c <= 57) || (c >= 97 && c <= 102) || (c >= 65 && c <= 70)) {
      clean += ch;
      i++;
      continue;
    }
    throw new BinaryDecodeError(`invalid hex character '${ch}'`, i);
  }
  if (!clean) throw new BinaryDecodeError('input payload is empty', 0);
  if (clean.length % 2 !== 0) throw new BinaryDecodeError('hex input has an odd number of digits', clean.length - 1);
  if (clean.length / 2 > MAX_BINARY_BYTES) throw new BinaryDecodeError(`payload exceeds ${MAX_BINARY_BYTES} bytes`, 0);
  const out = new Uint8Array(clean.length / 2);
  for (let k = 0; k < out.length; k++) {
    out[k] = parseInt(clean.slice(k * 2, k * 2 + 2), 16);
  }
  return out;
}

function decodeBase64Flexible(s) {
  let str = '';
  for (let i = 0; i < s.length; i++) {
    const ch = s[i];
    if (ch === ' ' || ch === '\t' || ch === '\n' || ch === '\r') continue;
    if (ch === '-') str += '+';
    else if (ch === '_') str += '/';
    else str += ch;
  }
  if (!str) throw new BinaryDecodeError('input payload is empty', 0);
  const unpadded = str.replace(/=+$/, '');
  const padCount = str.length - unpadded.length;
  if (padCount > 2 || unpadded.length % 4 === 1) {
    throw new BinaryDecodeError('invalid Base64 length', unpadded.length);
  }
  for (let i = 0; i < unpadded.length; i++) {
    const c = unpadded.charCodeAt(i);
    const ok = (c >= 65 && c <= 90) || (c >= 97 && c <= 122) || (c >= 48 && c <= 57) || c === 43 || c === 47;
    if (!ok) throw new BinaryDecodeError(`invalid Base64 character '${unpadded[i]}'`, i);
  }
  if (padCount > 0 && str.length % 4 !== 0) {
    throw new BinaryDecodeError('invalid Base64 padding', str.length - 1);
  }
  const padded = unpadded + '='.repeat((4 - (unpadded.length % 4)) % 4);
  let bin;
  try {
    bin = atob(padded);
  } catch {
    throw new BinaryDecodeError('invalid Base64 payload', 0);
  }
  if (bin.length > MAX_BINARY_BYTES) throw new BinaryDecodeError(`payload exceeds ${MAX_BINARY_BYTES} bytes`, 0);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export function parseFieldMap(raw) {
  const trimmed = String(raw || '').trim();
  if (!trimmed) return {};
  if (trimmed.startsWith('{')) {
    try {
      const parsed = JSON.parse(trimmed);
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        const out = {};
        for (const [k, v] of Object.entries(parsed)) out[String(k)] = String(v);
        return out;
      }
    } catch {
      throw new BinaryDecodeError('invalid JSON in field-name map', -1);
    }
    throw new BinaryDecodeError('invalid JSON in field-name map', -1);
  }
  const out = {};
  for (const line of trimmed.split('\n')) {
    for (const part of line.split(',')) {
      const p = part.trim();
      if (!p || p.startsWith('#')) continue;
      let idx = p.indexOf('=');
      if (idx < 0) idx = p.indexOf(':');
      if (idx < 0) throw new BinaryDecodeError(`invalid field mapping "${p}" (use number=name)`, -1);
      const k = p.slice(0, idx).trim();
      const v = p.slice(idx + 1).trim();
      if (!k || !v) throw new BinaryDecodeError(`empty key or name in field mapping "${p}"`, -1);
      out[k] = v;
    }
  }
  return out;
}

// --- Protobuf Decoder --------------------------------------------------------

function readVarint(data, pos) {
  let val = 0n;
  let shift = 0n;
  const start = pos;
  for (let i = 0; i < 10; i++) {
    if (pos >= data.length) throw new BinaryDecodeError('truncated varint', pos);
    const b = data[pos++];
    if (i === 9 && b > 1) throw new BinaryDecodeError('varint overflows 64 bits', start);
    val |= BigInt(b & 0x7f) << shift;
    if ((b & 0x80) === 0) return [val, pos];
    shift += 7n;
  }
  throw new BinaryDecodeError('varint exceeds 10 bytes', start);
}

function asInt64(u64) {
  return u64 >= (1n << 63n) ? u64 - (1n << 64n) : u64;
}

function decodeZigZag64(u64) {
  return (u64 >> 1n) ^ -(u64 & 1n);
}

function isPlainPrintableUTF8(bytes) {
  if (bytes.length === 0) return false;
  let str;
  try {
    str = utf8DecoderStrict.decode(bytes);
  } catch {
    return false;
  }
  for (let i = 0; i < str.length; i++) {
    const code = str.charCodeAt(i);
    if (code < 0x20 && code !== 10 && code !== 13 && code !== 9) return false;
    if (code === 0x7f) return false;
  }
  return true;
}

function formatFloat(v) {
  if (Number.isNaN(v)) return 'NaN';
  if (v === Infinity) return 'Infinity';
  if (v === -Infinity) return '-Infinity';
  if (Object.is(v, -0)) return '-0';
  return String(v);
}

function decodeProtoFields(data, baseOffset, depth, fieldMap, pathPrefix, inGroup) {
  if (depth > MAX_DEPTH) throw new BinaryDecodeError('maximum nesting depth exceeded', baseOffset);
  const fields = [];
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  let pos = 0;

  while (pos < data.length) {
    const fieldStart = pos;
    let tag;
    try {
      [tag, pos] = readVarint(data, pos);
    } catch (err) {
      if (err instanceof BinaryDecodeError) throw new BinaryDecodeError(err.detail, err.offset + baseOffset);
      throw err;
    }
    const wireType = Number(tag & 7n);
    const fieldNumBig = tag >> 3n;

    if (wireType === 4) {
      if (inGroup !== 0n && fieldNumBig === inGroup) return [fields, pos];
      throw new BinaryDecodeError(`unexpected end-group tag for field ${fieldNumBig}`, baseOffset + fieldStart);
    }

    if (fieldNumBig === 0n || fieldNumBig > 536870911n) {
      throw new BinaryDecodeError(`invalid Protobuf field number ${fieldNumBig}`, baseOffset + fieldStart);
    }
    const fieldNumber = Number(fieldNumBig);
    const numStr = String(fieldNumber);
    const fullPath = pathPrefix ? `${pathPrefix}.${numStr}` : numStr;
    let mappedName = '';
    if (fieldMap) {
      if (Object.hasOwn(fieldMap, fullPath)) mappedName = fieldMap[fullPath];
      else if (!pathPrefix && Object.hasOwn(fieldMap, numStr)) mappedName = fieldMap[numStr];
    }

    if (wireType === 0) {
      let val;
      let endPos;
      try {
        [val, endPos] = readVarint(data, pos);
      } catch (err) {
        if (err instanceof BinaryDecodeError) throw new BinaryDecodeError(err.detail, err.offset + baseOffset);
        throw err;
      }
      fields.push({
        fieldNumber,
        name: mappedName || undefined,
        wireType: 0,
        wireName: 'varint',
        offset: baseOffset + fieldStart,
        length: endPos - fieldStart,
        uint64: val.toString(),
        int64: asInt64(val).toString(),
        sint64: decodeZigZag64(val).toString(),
      });
      pos = endPos;
    } else if (wireType === 1) {
      if (pos + 8 > data.length) throw new BinaryDecodeError('truncated 64-bit fixed field', baseOffset + pos);
      const u64 = view.getBigUint64(pos, true);
      const f64 = formatFloat(view.getFloat64(pos, true));
      fields.push({
        fieldNumber,
        name: mappedName || undefined,
        wireType: 1,
        wireName: 'fixed64',
        offset: baseOffset + fieldStart,
        length: (pos + 8) - fieldStart,
        uint64: u64.toString(),
        int64: asInt64(u64).toString(),
        float64: f64,
        hex: bytesToHex(data.subarray(pos, pos + 8)),
      });
      pos += 8;
    } else if (wireType === 2) {
      let lengthBig;
      let valStart;
      try {
        [lengthBig, valStart] = readVarint(data, pos);
      } catch (err) {
        if (err instanceof BinaryDecodeError) throw new BinaryDecodeError(err.detail, err.offset + baseOffset);
        throw err;
      }
      const remaining = BigInt(data.length - valStart);
      if (lengthBig > remaining) {
        throw new BinaryDecodeError(
          `length-delimited field ${fieldNumber} declares ${lengthBig} bytes, only ${remaining} remaining`,
          baseOffset + pos,
        );
      }
      const length = Number(lengthBig);
      const endPos = valStart + length;
      const sub = data.subarray(valStart, endPos);
      const field = {
        fieldNumber,
        name: mappedName || undefined,
        wireType: 2,
        wireName: 'length-delimited',
        offset: baseOffset + fieldStart,
        length: endPos - fieldStart,
        hex: bytesToHex(sub),
      };
      if (sub.length === 0) {
        field.utf8 = '';
      } else if (isPlainPrintableUTF8(sub)) {
        field.utf8 = utf8DecoderStrict.decode(sub);
      } else {
        try {
          const [nested, consumed] = decodeProtoFields(sub, baseOffset + valStart, depth + 1, fieldMap, fullPath, 0n);
          if (consumed === sub.length && nested.length > 0) field.nested = nested;
        } catch {
          // Keep as raw hex bytes
        }
      }
      fields.push(field);
      pos = endPos;
    } else if (wireType === 3) {
      const [nested, consumed] = decodeProtoFields(data.subarray(pos), baseOffset + pos, depth + 1, fieldMap, fullPath, fieldNumBig);
      const endPos = pos + consumed;
      fields.push({
        fieldNumber,
        name: mappedName || undefined,
        wireType: 3,
        wireName: 'group',
        offset: baseOffset + fieldStart,
        length: endPos - fieldStart,
        nested,
      });
      pos = endPos;
    } else if (wireType === 5) {
      if (pos + 4 > data.length) throw new BinaryDecodeError('truncated 32-bit fixed field', baseOffset + pos);
      const u32 = view.getUint32(pos, true);
      const i32 = view.getInt32(pos, true);
      const f32 = formatFloat(Math.fround(view.getFloat32(pos, true)));
      fields.push({
        fieldNumber,
        name: mappedName || undefined,
        wireType: 5,
        wireName: 'fixed32',
        offset: baseOffset + fieldStart,
        length: (pos + 4) - fieldStart,
        uint64: String(u32),
        int64: String(i32),
        float32: f32,
        hex: bytesToHex(data.subarray(pos, pos + 4)),
      });
      pos += 4;
    } else {
      throw new BinaryDecodeError(`invalid Protobuf wire type ${wireType}`, baseOffset + fieldStart);
    }
  }

  if (inGroup !== 0n) {
    throw new BinaryDecodeError(`unclosed Protobuf group for field ${inGroup}`, baseOffset + pos);
  }
  return [fields, pos];
}

function protoFieldJSONValue(f, indent) {
  if (f.wireType === 0) {
    const u = BigInt(f.uint64);
    return u <= 9007199254740991n ? f.uint64 : JSON.stringify(f.uint64);
  }
  if (f.wireType === 1) {
    if (f.float64 !== undefined && f.float64 !== 'NaN' && f.float64 !== 'Infinity' && f.float64 !== '-Infinity') {
      return f.float64;
    }
    return JSON.stringify(f.uint64);
  }
  if (f.wireType === 5) {
    if (f.float32 !== undefined && f.float32 !== 'NaN' && f.float32 !== 'Infinity' && f.float32 !== '-Infinity') {
      return f.float32;
    }
    return f.uint64;
  }
  if (f.wireType === 2) {
    if (f.nested && f.nested.length > 0) return renderProtoJSON(f.nested, indent);
    if (f.utf8 !== undefined) return JSON.stringify(f.utf8);
    return JSON.stringify('0x' + f.hex);
  }
  if (f.wireType === 3) return renderProtoJSON(f.nested || [], indent);
  return 'null';
}

function indentMultiline(s, pad) {
  return s.includes('\n') ? s.replaceAll('\n', '\n' + pad) : s;
}

function renderProtoJSON(fields, indent) {
  if (fields.length === 0) return '{}';
  const entries = [];
  const idxByKey = new Map();
  for (const f of fields) {
    const key = f.name || String(f.fieldNumber);
    const val = protoFieldJSONValue(f, indent + 1);
    if (idxByKey.has(key)) {
      entries[idxByKey.get(key)].values.push(val);
    } else {
      idxByKey.set(key, entries.length);
      entries.push({ key, values: [val] });
    }
  }
  const pad = '  '.repeat(indent);
  const innerPad = '  '.repeat(indent + 1);
  let out = '{\n';
  for (let i = 0; i < entries.length; i++) {
    const e = entries[i];
    out += `${innerPad}${JSON.stringify(e.key)}: `;
    if (e.values.length === 1) {
      out += e.values[0];
    } else {
      out += '[\n';
      const itemPad = '  '.repeat(indent + 2);
      for (let j = 0; j < e.values.length; j++) {
        out += itemPad + indentMultiline(e.values[j], itemPad);
        if (j + 1 < e.values.length) out += ',';
        out += '\n';
      }
      out += `${innerPad}]`;
    }
    if (i + 1 < entries.length) out += ',';
    out += '\n';
  }
  out += `${pad}}`;
  return out;
}

export function decodeProtobuf(data, fieldMap = {}) {
  if (!data || data.length === 0) throw new BinaryDecodeError('input payload is empty', 0);
  if (data.length > MAX_BINARY_BYTES) throw new BinaryDecodeError(`payload exceeds ${MAX_BINARY_BYTES} bytes`, 0);
  const [fields] = decodeProtoFields(data, 0, 0, fieldMap, '', 0n);
  return {
    byteLength: data.length,
    fields,
    json: renderProtoJSON(fields, 0),
  };
}

// --- MessagePack Decoder & Encoder -------------------------------------------

function formatJSONFloat(v) {
  if (Number.isNaN(v)) return '"NaN"';
  if (v === Infinity) return '"Infinity"';
  if (v === -Infinity) return '"-Infinity"';
  if (Object.is(v, -0)) return '-0';
  return String(v);
}

function formatMsgPackTimestamp(secBig, nsec) {
  const ms = Number(secBig) * 1000 + Math.floor(nsec / 1e6);
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return null;
  let iso = d.toISOString();
  if (nsec === 0) return iso.replace('.000Z', 'Z');
  const sub = String(nsec).padStart(9, '0').replace(/0+$/, '');
  return iso.replace(/\.\d{3}Z$/, `.${sub}Z`);
}

function decodeMsgPackTimestamp(raw) {
  const view = new DataView(raw.buffer, raw.byteOffset, raw.byteLength);
  if (raw.length === 4) {
    return formatMsgPackTimestamp(BigInt(view.getUint32(0, false)), 0);
  }
  if (raw.length === 8) {
    const v = view.getBigUint64(0, false);
    const nsec = Number(v >> 34n);
    const sec = v & ((1n << 34n) - 1n);
    if (nsec > 999999999) return null;
    return formatMsgPackTimestamp(sec, nsec);
  }
  if (raw.length === 12) {
    const nsec = view.getUint32(0, false);
    const sec = view.getBigInt64(4, false);
    if (nsec > 999999999) return null;
    return formatMsgPackTimestamp(sec, nsec);
  }
  return null;
}

export function decodeMsgPack(data) {
  if (!data || data.length === 0) throw new BinaryDecodeError('input payload is empty', 0);
  if (data.length > MAX_BINARY_BYTES) throw new BinaryDecodeError(`payload exceeds ${MAX_BINARY_BYTES} bytes`, 0);
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  let pos = 0;

  const readBytes = (n, label) => {
    if (n < 0 || n > data.length - pos) throw new BinaryDecodeError(`truncated ${label}`, pos);
    const sub = data.subarray(pos, pos + n);
    pos += n;
    return sub;
  };

  const decodeStr = (len) => {
    const raw = readBytes(len, 'string');
    try {
      return JSON.stringify(utf8DecoderStrict.decode(raw));
    } catch {
      throw new BinaryDecodeError('invalid UTF-8 in MessagePack string', pos - len);
    }
  };

  const decodeBin = (len) => {
    const raw = readBytes(len, 'binary');
    return `{"$bin": ${JSON.stringify(bytesToBase64(raw))}, "hex": ${JSON.stringify(bytesToHex(raw))}}`;
  };

  const decodeExt = (len) => {
    const typeByte = readBytes(1, 'ext type');
    const extType = typeByte[0] >= 128 ? typeByte[0] - 256 : typeByte[0];
    const raw = readBytes(len, 'ext payload');
    if (extType === -1) {
      const ts = decodeMsgPackTimestamp(raw);
      if (ts) return `{"$ext": -1, "timestamp": ${JSON.stringify(ts)}, "hex": ${JSON.stringify(bytesToHex(raw))}}`;
    }
    return `{"$ext": ${extType}, "hex": ${JSON.stringify(bytesToHex(raw))}}`;
  };

  const decodeArray = (count, depth, indent) => {
    if (count < 0 || count > data.length - pos) {
      throw new BinaryDecodeError(`truncated array (declares ${count} items)`, pos);
    }
    if (count === 0) return '[]';
    const pad = '  '.repeat(indent);
    const itemPad = '  '.repeat(indent + 1);
    let out = '[\n';
    for (let i = 0; i < count; i++) {
      out += itemPad + decodeValue(depth, indent + 1);
      if (i + 1 < count) out += ',';
      out += '\n';
    }
    return `${out}${pad}]`;
  };

  const decodeMap = (count, depth, indent) => {
    if (count < 0 || count > Math.floor((data.length - pos) / 2)) {
      throw new BinaryDecodeError(`truncated map (declares ${count} entries)`, pos);
    }
    if (count === 0) return '{}';
    const pad = '  '.repeat(indent);
    const itemPad = '  '.repeat(indent + 1);
    let out = '{\n';
    for (let i = 0; i < count; i++) {
      let k = decodeValue(depth, indent + 1);
      if (!k.startsWith('"')) k = JSON.stringify(k);
      const v = decodeValue(depth, indent + 1);
      out += `${itemPad}${k}: ${v}`;
      if (i + 1 < count) out += ',';
      out += '\n';
    }
    return `${out}${pad}}`;
  };

  const decodeValue = (depth, indent) => {
    if (depth > MAX_DEPTH) throw new BinaryDecodeError('maximum MessagePack nesting depth exceeded', pos);
    if (pos >= data.length) throw new BinaryDecodeError('unexpected end of MessagePack input', pos);
    const start = pos;
    const b = data[pos++];

    if (b <= 0x7f) return String(b);
    if (b >= 0x80 && b <= 0x8f) return decodeMap(b & 0x0f, depth + 1, indent);
    if (b >= 0x90 && b <= 0x9f) return decodeArray(b & 0x0f, depth + 1, indent);
    if (b >= 0xa0 && b <= 0xbf) return decodeStr(b & 0x1f);
    if (b >= 0xe0) return String(b - 256);

    switch (b) {
      case 0xc0: return 'null';
      case 0xc1: throw new BinaryDecodeError('invalid MessagePack byte 0xc1 (never used)', start);
      case 0xc2: return 'false';
      case 0xc3: return 'true';
      case 0xc4: return decodeBin(readBytes(1, 'bin8 length')[0]);
      case 0xc5: {
        const s = readBytes(2, 'bin16 length');
        return decodeBin((s[0] << 8) | s[1]);
      }
      case 0xc6: {
        const o = pos;
        readBytes(4, 'bin32 length');
        return decodeBin(view.getUint32(o, false));
      }
      case 0xc7: return decodeExt(readBytes(1, 'ext8 length')[0]);
      case 0xc8: {
        const s = readBytes(2, 'ext16 length');
        return decodeExt((s[0] << 8) | s[1]);
      }
      case 0xc9: {
        const o = pos;
        readBytes(4, 'ext32 length');
        return decodeExt(view.getUint32(o, false));
      }
      case 0xca: {
        const o = pos;
        readBytes(4, 'float32');
        return formatJSONFloat(Math.fround(view.getFloat32(o, false)));
      }
      case 0xcb: {
        const o = pos;
        readBytes(8, 'float64');
        return formatJSONFloat(view.getFloat64(o, false));
      }
      case 0xcc: return String(readBytes(1, 'uint8')[0]);
      case 0xcd: {
        const o = pos;
        readBytes(2, 'uint16');
        return String(view.getUint16(o, false));
      }
      case 0xce: {
        const o = pos;
        readBytes(4, 'uint32');
        return String(view.getUint32(o, false));
      }
      case 0xcf: {
        const o = pos;
        readBytes(8, 'uint64');
        const u = view.getBigUint64(o, false);
        return u > 9007199254740991n ? JSON.stringify(u.toString()) : u.toString();
      }
      case 0xd0: {
        const o = pos;
        readBytes(1, 'int8');
        return String(view.getInt8(o));
      }
      case 0xd1: {
        const o = pos;
        readBytes(2, 'int16');
        return String(view.getInt16(o, false));
      }
      case 0xd2: {
        const o = pos;
        readBytes(4, 'int32');
        return String(view.getInt32(o, false));
      }
      case 0xd3: {
        const o = pos;
        readBytes(8, 'int64');
        const v = view.getBigInt64(o, false);
        return (v > 9007199254740991n || v < -9007199254740991n) ? JSON.stringify(v.toString()) : v.toString();
      }
      case 0xd4: return decodeExt(1);
      case 0xd5: return decodeExt(2);
      case 0xd6: return decodeExt(4);
      case 0xd7: return decodeExt(8);
      case 0xd8: return decodeExt(16);
      case 0xd9: return decodeStr(readBytes(1, 'str8 length')[0]);
      case 0xda: {
        const o = pos;
        readBytes(2, 'str16 length');
        return decodeStr(view.getUint16(o, false));
      }
      case 0xdb: {
        const o = pos;
        readBytes(4, 'str32 length');
        return decodeStr(view.getUint32(o, false));
      }
      case 0xdc: {
        const o = pos;
        readBytes(2, 'array16 length');
        return decodeArray(view.getUint16(o, false), depth + 1, indent);
      }
      case 0xdd: {
        const o = pos;
        readBytes(4, 'array32 length');
        return decodeArray(view.getUint32(o, false), depth + 1, indent);
      }
      case 0xde: {
        const o = pos;
        readBytes(2, 'map16 length');
        return decodeMap(view.getUint16(o, false), depth + 1, indent);
      }
      case 0xdf: {
        const o = pos;
        readBytes(4, 'map32 length');
        return decodeMap(view.getUint32(o, false), depth + 1, indent);
      }
      default:
        throw new BinaryDecodeError(`unsupported MessagePack format byte 0x${b.toString(16).padStart(2, '0')}`, start);
    }
  };

  const json = decodeValue(0, 0);
  if (pos < data.length) {
    throw new BinaryDecodeError(`trailing data (${data.length - pos} unconsumed bytes)`, pos);
  }
  return { byteLength: data.length, json };
}

export function encodeJSONToMsgPack(jsonText) {
  const trimmed = String(jsonText || '').trim();
  if (!trimmed) throw new BinaryDecodeError('JSON input is empty', 0);
  if (utf8Encoder.encode(trimmed).length > MAX_BINARY_BYTES) {
    throw new BinaryDecodeError(`JSON input exceeds ${MAX_BINARY_BYTES} bytes`, 0);
  }
  let parsed;
  try {
    parsed = JSON.parse(trimmed);
  } catch (err) {
    throw new BinaryDecodeError(`invalid JSON: ${err.message}`, -1);
  }

  const out = [];
  const pushU16 = (v) => { out.push((v >>> 8) & 0xff, v & 0xff); };
  const pushU32 = (v) => { out.push((v >>> 24) & 0xff, (v >>> 16) & 0xff, (v >>> 8) & 0xff, v & 0xff); };
  const pushStr = (s) => {
    const bytes = utf8Encoder.encode(s);
    const n = bytes.length;
    if (n <= 31) out.push(0xa0 | n);
    else if (n <= 0xff) { out.push(0xd9, n); }
    else if (n <= 0xffff) { out.push(0xda); pushU16(n); }
    else { out.push(0xdb); pushU32(n); }
    for (let i = 0; i < bytes.length; i++) out.push(bytes[i]);
  };
  const pushInt = (n) => {
    if (n >= 0) {
      if (n <= 0x7f) out.push(n);
      else if (n <= 0xff) out.push(0xcc, n);
      else if (n <= 0xffff) { out.push(0xcd); pushU16(n); }
      else if (n <= 0xffffffff) { out.push(0xce); pushU32(n); }
      else {
        out.push(0xcf);
        const buf = new ArrayBuffer(8);
        new DataView(buf).setBigUint64(0, BigInt(n), false);
        for (const b of new Uint8Array(buf)) out.push(b);
      }
      return;
    }
    if (n >= -32) out.push(n & 0xff);
    else if (n >= -128) out.push(0xd0, n & 0xff);
    else if (n >= -32768) { out.push(0xd1); pushU16(n & 0xffff); }
    else if (n >= -2147483648) { out.push(0xd2); pushU32(n >>> 0); }
    else {
      out.push(0xd3);
      const buf = new ArrayBuffer(8);
      new DataView(buf).setBigInt64(0, BigInt(n), false);
      for (const b of new Uint8Array(buf)) out.push(b);
    }
  };

  const encodeVal = (v, depth) => {
    if (depth > MAX_DEPTH) throw new BinaryDecodeError('JSON nesting depth exceeded', -1);
    if (v === null) {
      out.push(0xc0);
    } else if (typeof v === 'boolean') {
      out.push(v ? 0xc3 : 0xc2);
    } else if (typeof v === 'number') {
      if (Number.isInteger(v) && !Object.is(v, -0) && Number.isSafeInteger(v)) {
        pushInt(v);
      } else {
        out.push(0xcb);
        const buf = new ArrayBuffer(8);
        new DataView(buf).setFloat64(0, v, false);
        for (const b of new Uint8Array(buf)) out.push(b);
      }
    } else if (typeof v === 'string') {
      pushStr(v);
    } else if (Array.isArray(v)) {
      const n = v.length;
      if (n <= 15) out.push(0x90 | n);
      else if (n <= 0xffff) { out.push(0xdc); pushU16(n); }
      else { out.push(0xdd); pushU32(n); }
      for (const item of v) encodeVal(item, depth + 1);
    } else if (typeof v === 'object') {
      const entries = Object.entries(v);
      const n = entries.length;
      if (n <= 15) out.push(0x80 | n);
      else if (n <= 0xffff) { out.push(0xde); pushU16(n); }
      else { out.push(0xdf); pushU32(n); }
      for (const [k, val] of entries) {
        pushStr(k);
        encodeVal(val, depth + 1);
      }
    }
  };

  encodeVal(parsed, 0);
  const bytes = new Uint8Array(out);
  return {
    bytes,
    byteLength: bytes.length,
    hex: bytesToHex(bytes, true),
    base64: bytesToBase64(bytes),
  };
}

// --- UI Rendering ------------------------------------------------------------

function buildProtoTree(lu, fields) {
  const list = lu.el('ul', { class: 'bd-tree-list' });
  for (const f of fields) {
    const header = lu.el('div', { class: 'bd-field-head' },
      lu.el('span', { class: 'bd-field-num', text: `#${f.fieldNumber}` }),
      f.name ? lu.el('span', { class: 'bd-field-name', text: f.name }) : null,
      lu.el('span', { class: 'bd-wire-badge', text: f.wireName }),
      lu.el('span', { class: 'bd-field-meta', text: `offset ${f.offset} · ${f.length} B` }),
    );

    const details = lu.el('div', { class: 'bd-field-values' });
    if (f.wireType === 0) {
      details.append(
        lu.el('span', { class: 'bd-kv', text: `uint64: ${f.uint64}` }),
        lu.el('span', { class: 'bd-kv', text: `sint64 (zigzag): ${f.sint64}` }),
      );
      if (f.int64 !== f.uint64) details.append(lu.el('span', { class: 'bd-kv', text: `int64: ${f.int64}` }));
    } else if (f.wireType === 1) {
      details.append(
        lu.el('span', { class: 'bd-kv', text: `double: ${f.float64}` }),
        lu.el('span', { class: 'bd-kv', text: `fixed64: ${f.uint64}` }),
        lu.el('span', { class: 'bd-kv', text: `hex: ${f.hex}` }),
      );
    } else if (f.wireType === 5) {
      details.append(
        lu.el('span', { class: 'bd-kv', text: `float: ${f.float32}` }),
        lu.el('span', { class: 'bd-kv', text: `fixed32: ${f.uint64}` }),
        lu.el('span', { class: 'bd-kv', text: `hex: ${f.hex}` }),
      );
    } else if (f.wireType === 2) {
      if (f.utf8 !== undefined) {
        details.append(lu.el('span', { class: 'bd-kv', text: `utf8: ${JSON.stringify(f.utf8)}` }));
      }
      if (!f.nested) {
        details.append(lu.el('span', { class: 'bd-kv', text: `hex: ${f.hex}` }));
      }
    }

    const item = lu.el('li', { class: 'bd-tree-item' }, header, details);
    if (f.nested && f.nested.length > 0) {
      item.append(buildProtoTree(lu, f.nested));
    }
    list.append(item);
  }
  return list;
}

export function init(lu) {
  lu.bindTabs(lu.$('.tab-group'));

  // Protobuf elements
  const protoEncEl = lu.$('#bd-proto-encoding');
  const protoInputEl = lu.$('#bd-proto-input');
  const protoMapEl = lu.$('#bd-proto-map');
  const protoSizeEl = lu.$('#bd-proto-size');
  const protoStatusEl = lu.$('#bd-proto-status');
  const protoTreeEl = lu.$('#bd-proto-tree');
  const protoJsonEl = lu.$('#bd-proto-json');
  const protoSampleBtn = lu.$('#bd-proto-sample');
  const protoClearBtn = lu.$('#bd-proto-clear');
  const protoDropEl = lu.$('#bd-proto-drop');
  const protoFileEl = lu.$('#bd-proto-file');

  const updateProto = () => {
    const raw = protoInputEl.value;
    if (!raw.trim()) {
      protoSizeEl.textContent = '0 B';
      protoJsonEl.value = '';
      protoTreeEl.replaceChildren(lu.el('p', { class: 'bd-empty', text: 'Enter hex or Base64 bytes, or load the sample.' }));
      lu.setStatus(protoStatusEl, '', 'info');
      return;
    }
    try {
      const bytes = decodeInputBytes(raw, protoEncEl.value);
      protoSizeEl.textContent = lu.formatBytes(bytes.length);
      const fmap = parseFieldMap(protoMapEl.value);
      const res = decodeProtobuf(bytes, fmap);
      protoJsonEl.value = res.json;
      protoTreeEl.replaceChildren(buildProtoTree(lu, res.fields));
      const word = res.fields.length === 1 ? 'field' : 'fields';
      lu.setStatus(protoStatusEl, `Decoded ${res.fields.length} top-level Protobuf ${word} (${lu.formatBytes(res.byteLength)}).`, 'ok');
    } catch (err) {
      protoJsonEl.value = '';
      protoTreeEl.replaceChildren(lu.el('p', { class: 'bd-empty', text: 'Could not decode payload.' }));
      lu.setStatus(protoStatusEl, lu.errorText(err), 'error');
    }
  };

  protoEncEl.addEventListener('change', updateProto);
  protoInputEl.addEventListener('input', updateProto);
  protoMapEl.addEventListener('input', updateProto);

  protoSampleBtn.addEventListener('click', () => {
    protoEncEl.value = 'hex';
    protoInputEl.value = SAMPLE_PROTOBUF_HEX;
    protoMapEl.value = SAMPLE_PROTOBUF_MAP;
    updateProto();
  });

  protoClearBtn.addEventListener('click', () => {
    protoInputEl.value = '';
    protoMapEl.value = '';
    updateProto();
    protoInputEl.focus();
  });

  lu.bindDropzone(protoDropEl, protoFileEl, async (files) => {
    try {
      const data = await lu.readFile(files[0], MAX_BINARY_BYTES);
      protoEncEl.value = 'hex';
      protoInputEl.value = bytesToHex(data, true);
      updateProto();
    } catch (err) {
      lu.setStatus(protoStatusEl, lu.errorText(err), 'error');
    }
  });

  // MessagePack elements
  const mpModeEl = lu.$('#bd-mp-mode');
  const mpEncEl = lu.$('#bd-mp-encoding');
  const mpSampleBtn = lu.$('#bd-mp-sample');
  const mpClearBtn = lu.$('#bd-mp-clear');
  const mpStatusEl = lu.$('#bd-mp-status');
  const mpDecodeBox = lu.$('#bd-mp-decode-box');
  const mpEncodeBox = lu.$('#bd-mp-encode-box');
  const mpInputEl = lu.$('#bd-mp-input');
  const mpSizeEl = lu.$('#bd-mp-size');
  const mpJsonOutEl = lu.$('#bd-mp-json-out');
  const mpDropEl = lu.$('#bd-mp-drop');
  const mpFileEl = lu.$('#bd-mp-file');
  const mpJsonInEl = lu.$('#bd-mp-json-in');
  const mpHexOutEl = lu.$('#bd-mp-hex-out');
  const mpB64OutEl = lu.$('#bd-mp-b64-out');
  const mpEncSizeEl = lu.$('#bd-mp-enc-size');
  const mpDownloadBtn = lu.$('#bd-mp-download');

  let lastEncodedBytes = null;

  const updateMsgPack = () => {
    const isEncode = mpModeEl.value === 'encode';
    mpDecodeBox.hidden = isEncode;
    mpEncodeBox.hidden = !isEncode;
    mpEncEl.disabled = isEncode;

    if (!isEncode) {
      const raw = mpInputEl.value;
      if (!raw.trim()) {
        mpSizeEl.textContent = '0 B';
        mpJsonOutEl.value = '';
        lu.setStatus(mpStatusEl, '', 'info');
        return;
      }
      try {
        const bytes = decodeInputBytes(raw, mpEncEl.value);
        mpSizeEl.textContent = lu.formatBytes(bytes.length);
        const res = decodeMsgPack(bytes);
        mpJsonOutEl.value = res.json;
        lu.setStatus(mpStatusEl, `Decoded MessagePack payload (${lu.formatBytes(res.byteLength)}).`, 'ok');
      } catch (err) {
        mpJsonOutEl.value = '';
        lu.setStatus(mpStatusEl, lu.errorText(err), 'error');
      }
      return;
    }

    const rawJson = mpJsonInEl.value;
    if (!rawJson.trim()) {
      mpHexOutEl.value = '';
      mpB64OutEl.value = '';
      mpEncSizeEl.textContent = '0 B';
      mpDownloadBtn.disabled = true;
      lastEncodedBytes = null;
      lu.setStatus(mpStatusEl, '', 'info');
      return;
    }
    try {
      const res = encodeJSONToMsgPack(rawJson);
      mpHexOutEl.value = res.hex;
      mpB64OutEl.value = res.base64;
      mpEncSizeEl.textContent = lu.formatBytes(res.byteLength);
      lastEncodedBytes = res.bytes;
      mpDownloadBtn.disabled = false;
      lu.setStatus(mpStatusEl, `Encoded JSON to MessagePack (${lu.formatBytes(res.byteLength)}).`, 'ok');
    } catch (err) {
      mpHexOutEl.value = '';
      mpB64OutEl.value = '';
      mpEncSizeEl.textContent = '0 B';
      mpDownloadBtn.disabled = true;
      lastEncodedBytes = null;
      lu.setStatus(mpStatusEl, lu.errorText(err), 'error');
    }
  };

  mpModeEl.addEventListener('change', updateMsgPack);
  mpEncEl.addEventListener('change', updateMsgPack);
  mpInputEl.addEventListener('input', updateMsgPack);
  mpJsonInEl.addEventListener('input', updateMsgPack);

  mpSampleBtn.addEventListener('click', () => {
    if (mpModeEl.value === 'encode') {
      mpJsonInEl.value = SAMPLE_MSGPACK_JSON;
    } else {
      mpEncEl.value = 'hex';
      mpInputEl.value = encodeJSONToMsgPack(SAMPLE_MSGPACK_JSON).hex;
    }
    updateMsgPack();
  });

  mpClearBtn.addEventListener('click', () => {
    if (mpModeEl.value === 'encode') {
      mpJsonInEl.value = '';
      mpJsonInEl.focus();
    } else {
      mpInputEl.value = '';
      mpInputEl.focus();
    }
    updateMsgPack();
  });

  mpDownloadBtn.addEventListener('click', () => {
    if (lastEncodedBytes) lu.triggerDownload('payload.msgpack', lastEncodedBytes, 'application/vnd.msgpack');
  });

  lu.bindDropzone(mpDropEl, mpFileEl, async (files) => {
    try {
      const data = await lu.readFile(files[0], MAX_BINARY_BYTES);
      mpModeEl.value = 'decode';
      mpEncEl.value = 'hex';
      mpInputEl.value = bytesToHex(data, true);
      updateMsgPack();
    } catch (err) {
      lu.setStatus(mpStatusEl, lu.errorText(err), 'error');
    }
  });

  updateProto();
  updateMsgPack();
}

export const mcp = {
  decode_protobuf: ({ input_hex = '', input_base64 = '', field_map = '' } = {}) => {
    let bytes;
    if (input_hex) bytes = decodeInputBytes(input_hex, 'hex');
    else if (input_base64) bytes = decodeInputBytes(input_base64, 'base64');
    else throw new Error('provide input_hex or input_base64');
    const fm = field_map ? parseFieldMap(field_map) : {};
    return decodeProtobuf(bytes, fm);
  },
  decode_msgpack: ({ input_hex = '', input_base64 = '' } = {}) => {
    let bytes;
    if (input_hex) bytes = decodeInputBytes(input_hex, 'hex');
    else if (input_base64) bytes = decodeInputBytes(input_base64, 'base64');
    else throw new Error('provide input_hex or input_base64');
    return decodeMsgPack(bytes);
  },
  encode_msgpack: ({ json_text } = {}) => {
    if (typeof json_text !== 'string' || !json_text.trim()) throw new Error('json_text is required');
    return encodeJSONToMsgPack(json_text);
  },
};
