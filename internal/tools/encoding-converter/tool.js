// Encoding Detector and Converter: pure-JS twin of pkg/tools/encodingconv plus DOM wiring.

const MAX_FILE_BYTES = 20 * 1024 * 1024;

export const SAMPLES = {
  win1252: {
    name: 'sample-win1252.txt',
    bytes: new Uint8Array([
      0x93, 0x43, 0x61, 0x66, 0xe9, 0x20, 0x63, 0x61, 0x74, 0x61, 0x6c, 0xe0, 0x94,
      0x20, 0x97, 0x20, 0x80, 0x31, 0x32, 0x2e, 0x35, 0x30, 0x0d, 0x0a,
      0x53, 0x65, 0x63, 0x6f, 0x6e, 0x64, 0x20, 0x6c, 0x69, 0x6e, 0x65, 0x0d, 0x0a,
    ]),
  },
  utf8bom: {
    name: 'sample-utf8-bom.txt',
    bytes: new Uint8Array([
      0xef, 0xbb, 0xbf, 0x43, 0x61, 0x66, 0xc3, 0xa9, 0x20, 0xe2, 0x82, 0xac, 0x20,
      0xf0, 0x9f, 0x9a, 0x80, 0x0d, 0x0a, 0x48, 0x65, 0x6c, 0x6c, 0x6f, 0x0d, 0x0a,
    ]),
  },
  utf16le: {
    name: 'sample-utf16le.txt',
    bytes: new Uint8Array([
      0xff, 0xfe, 0x48, 0x00, 0x65, 0x00, 0x6c, 0x00, 0x6c, 0x00, 0x6f, 0x00,
      0x20, 0x00, 0xac, 0x20, 0x0a, 0x00,
    ]),
  },
  mojibake: {
    name: 'sample-invalid-utf8.txt',
    bytes: new Uint8Array([
      0x4f, 0x4b, 0x20, 0xff, 0x20, 0xc3, 0x28, 0x20, 0xef, 0xbf, 0xbd, 0x0a,
    ]),
  },
};

const LABELS = {
  ascii: 'ASCII',
  'utf-8': 'UTF-8',
  'utf-8-bom': 'UTF-8 with BOM',
  'utf-16le': 'UTF-16 LE',
  'utf-16be': 'UTF-16 BE',
  'utf-32le': 'UTF-32 LE',
  'utf-32be': 'UTF-32 BE',
  'windows-1252': 'Windows-1252',
  'iso-8859-1': 'ISO-8859-1 (Latin-1)',
  'iso-8859-15': 'ISO-8859-15 (Latin-9)',
};

const VALID_ENCODINGS = new Set(Object.keys(LABELS));
const TARGET_ENCODINGS = new Set(['utf-8', 'utf-8-bom', 'utf-16le', 'utf-16be', 'windows-1252', 'iso-8859-1', 'iso-8859-15']);

// WHATWG Windows-1252 table for 0x80..0x9F (exact parity with Go engine).
const WIN1252_HIGH = [
  0x20ac, 0x0081, 0x201a, 0x0192, 0x201e, 0x2026, 0x2020, 0x2021,
  0x02c6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008d, 0x017d, 0x008f,
  0x0090, 0x2018, 0x2019, 0x201c, 0x201d, 0x2022, 0x2013, 0x2014,
  0x02dc, 0x2122, 0x0161, 0x203a, 0x0153, 0x009d, 0x017e, 0x0178,
];

const ISO885915_OVERRIDES = new Map([
  [0xa4, 0x20ac],
  [0xa6, 0x0160],
  [0xa8, 0x0161],
  [0xb4, 0x017d],
  [0xb8, 0x017e],
  [0xbc, 0x0152],
  [0xbd, 0x0153],
  [0xbe, 0x0178],
]);

function decodeWin1252Byte(b) {
  return b >= 0x80 && b <= 0x9f ? WIN1252_HIGH[b - 0x80] : b;
}

function decodeISO885915Byte(b) {
  return ISO885915_OVERRIDES.get(b) ?? b;
}

const WIN1252_ENCODE = new Map();
const ISO885915_ENCODE = new Map();
for (let b = 0; b < 256; b++) {
  WIN1252_ENCODE.set(decodeWin1252Byte(b), b);
  ISO885915_ENCODE.set(decodeISO885915Byte(b), b);
}

function isWin1252Undefined(b) {
  return b === 0x81 || b === 0x8d || b === 0x8f || b === 0x90 || b === 0x9d;
}

export function labelOf(enc) {
  return LABELS[enc] ?? enc;
}

export function detectBOM(data) {
  if (data.length >= 4) {
    if (data[0] === 0xff && data[1] === 0xfe && data[2] === 0x00 && data[3] === 0x00) {
      return { bom: 'UTF-32 LE', length: 4 };
    }
    if (data[0] === 0x00 && data[1] === 0x00 && data[2] === 0xfe && data[3] === 0xff) {
      return { bom: 'UTF-32 BE', length: 4 };
    }
  }
  if (data.length >= 3 && data[0] === 0xef && data[1] === 0xbb && data[2] === 0xbf) {
    return { bom: 'UTF-8 BOM', length: 3 };
  }
  if (data.length >= 2) {
    if (data[0] === 0xff && data[1] === 0xfe) return { bom: 'UTF-16 LE', length: 2 };
    if (data[0] === 0xfe && data[1] === 0xff) return { bom: 'UTF-16 BE', length: 2 };
  }
  return { bom: 'None', length: 0 };
}

function isCont(b) {
  return b >= 0x80 && b <= 0xbf;
}

function decodeUTF8Step(data, i) {
  const b0 = data[i];
  if (b0 < 0x80) return [b0, 1];
  if (b0 >= 0xc2 && b0 <= 0xdf) {
    if (i + 1 < data.length && isCont(data[i + 1])) {
      return [((b0 & 0x1f) << 6) | (data[i + 1] & 0x3f), 2];
    }
    return [0xfffd, 1];
  }
  if (b0 >= 0xe0 && b0 <= 0xef) {
    if (i + 2 < data.length && isCont(data[i + 1]) && isCont(data[i + 2])) {
      if ((b0 === 0xe0 && data[i + 1] < 0xa0) || (b0 === 0xed && data[i + 1] >= 0xa0)) {
        return [0xfffd, 1];
      }
      return [((b0 & 0x0f) << 12) | ((data[i + 1] & 0x3f) << 6) | (data[i + 2] & 0x3f), 3];
    }
    return [0xfffd, 1];
  }
  if (b0 >= 0xf0 && b0 <= 0xf4) {
    if (i + 3 < data.length && isCont(data[i + 1]) && isCont(data[i + 2]) && isCont(data[i + 3])) {
      if ((b0 === 0xf0 && data[i + 1] < 0x90) || (b0 === 0xf4 && data[i + 1] > 0x8f)) {
        return [0xfffd, 1];
      }
      return [
        ((b0 & 0x07) << 18) | ((data[i + 1] & 0x3f) << 12) | ((data[i + 2] & 0x3f) << 6) | (data[i + 3] & 0x3f),
        4,
      ];
    }
    return [0xfffd, 1];
  }
  return [0xfffd, 1];
}

export function validateUTF8(data) {
  const offsets = [];
  let totalInvalid = 0;
  let i = 0;
  while (i < data.length) {
    if (data[i] < 0x80) {
      i++;
      continue;
    }
    const [cp, size] = decodeUTF8Step(data, i);
    if (cp === 0xfffd && size === 1) {
      totalInvalid++;
      if (offsets.length < 64) offsets.push(i);
    }
    i += size;
  }
  return { valid: totalInvalid === 0, totalInvalid, offsets };
}

export function detectLineEndings(text) {
  let crlf = 0;
  let lf = 0;
  let cr = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text.charCodeAt(i);
    if (c === 0x0d) {
      if (i + 1 < text.length && text.charCodeAt(i + 1) === 0x0a) {
        crlf++;
        i++;
      } else {
        cr++;
      }
    } else if (c === 0x0a) {
      lf++;
    }
  }
  const kinds = (crlf > 0 ? 1 : 0) + (lf > 0 ? 1 : 0) + (cr > 0 ? 1 : 0);
  let style = 'None';
  if (kinds > 1) style = 'Mixed';
  else if (crlf > 0) style = 'CRLF';
  else if (lf > 0) style = 'LF';
  else if (cr > 0) style = 'CR';
  return { style, crlf, lf, cr };
}

function hexByte(b) {
  return '0x' + b.toString(16).toUpperCase().padStart(2, '0');
}

function decodeBytes(data, enc) {
  const diags = [];
  let replCount = 0;
  const addDiag = (offset, b, kind, detail) => {
    if (diags.length < 64) diags.push({ offset, byte: hexByte(b), kind, detail });
  };

  const chunks = [];
  const flush = (arr) => {
    if (arr.length > 0) {
      chunks.push(String.fromCodePoint(...arr));
      arr.length = 0;
    }
  };
  const buf = [];
  const pushCP = (cp) => {
    buf.push(cp);
    if (buf.length >= 4096) flush(buf);
  };

  switch (enc) {
    case 'ascii':
      for (let i = 0; i < data.length; i++) {
        const b = data[i];
        if (b >= 0x80) {
          pushCP(0xfffd);
          replCount++;
          addDiag(i, b, 'replacement', 'Byte >= 0x80 is not valid 7-bit ASCII');
        } else {
          pushCP(b);
        }
      }
      break;

    case 'utf-8':
    case 'utf-8-bom': {
      let i = 0;
      if (data.length >= 3 && data[0] === 0xef && data[1] === 0xbb && data[2] === 0xbf) i = 3;
      while (i < data.length) {
        const [cp, size] = decodeUTF8Step(data, i);
        if (cp === 0xfffd && size === 1) {
          pushCP(0xfffd);
          replCount++;
          addDiag(i, data[i], 'invalid-utf8', 'Invalid UTF-8 byte sequence');
        } else {
          if (cp === 0xfffd) {
            replCount++;
            addDiag(i, data[i], 'replacement', 'Literal U+FFFD replacement character');
          }
          pushCP(cp);
        }
        i += size;
      }
      break;
    }

    case 'utf-16le':
    case 'utf-16be': {
      const le = enc === 'utf-16le';
      let i = 0;
      if (le && data.length >= 2 && data[0] === 0xff && data[1] === 0xfe) i = 2;
      else if (!le && data.length >= 2 && data[0] === 0xfe && data[1] === 0xff) i = 2;
      while (i < data.length) {
        if (i + 1 >= data.length) {
          pushCP(0xfffd);
          replCount++;
          addDiag(i, data[i], 'truncated', 'Trailing odd byte in UTF-16 stream');
          break;
        }
        const u = le ? (data[i] | (data[i + 1] << 8)) : ((data[i] << 8) | data[i + 1]);
        if (u >= 0xd800 && u <= 0xdbff) {
          if (i + 3 < data.length) {
            const u2 = le ? (data[i + 2] | (data[i + 3] << 8)) : ((data[i + 2] << 8) | data[i + 3]);
            if (u2 >= 0xdc00 && u2 <= 0xdfff) {
              pushCP(0x10000 + (((u - 0xd800) << 10) | (u2 - 0xdc00)));
              i += 4;
              continue;
            }
          }
          pushCP(0xfffd);
          replCount++;
          addDiag(i, data[i], 'surrogate', 'Unpaired UTF-16 high surrogate');
          i += 2;
          continue;
        }
        if (u >= 0xdc00 && u <= 0xdfff) {
          pushCP(0xfffd);
          replCount++;
          addDiag(i, data[i], 'surrogate', 'Unpaired UTF-16 low surrogate');
          i += 2;
          continue;
        }
        if (u === 0xfffd) {
          replCount++;
          addDiag(i, data[i], 'replacement', 'Literal U+FFFD replacement character');
        }
        pushCP(u);
        i += 2;
      }
      break;
    }

    case 'utf-32le':
    case 'utf-32be': {
      const le = enc === 'utf-32le';
      let i = 0;
      if (le && data.length >= 4 && data[0] === 0xff && data[1] === 0xfe && data[2] === 0x00 && data[3] === 0x00) i = 4;
      else if (!le && data.length >= 4 && data[0] === 0x00 && data[1] === 0x00 && data[2] === 0xfe && data[3] === 0xff) i = 4;
      while (i < data.length) {
        if (i + 3 >= data.length) {
          pushCP(0xfffd);
          replCount++;
          addDiag(i, data[i], 'truncated', 'Truncated trailing bytes in UTF-32 stream');
          break;
        }
        const v = le
          ? ((data[i] | (data[i + 1] << 8) | (data[i + 2] << 16) | (data[i + 3] << 24)) >>> 0)
          : (((data[i] << 24) | (data[i + 1] << 16) | (data[i + 2] << 8) | data[i + 3]) >>> 0);
        if (v > 0x10ffff || (v >= 0xd800 && v <= 0xdfff)) {
          pushCP(0xfffd);
          replCount++;
          addDiag(i, data[i], 'replacement', 'Out-of-range or surrogate UTF-32 scalar value');
        } else {
          if (v === 0xfffd) {
            replCount++;
            addDiag(i, data[i], 'replacement', 'Literal U+FFFD replacement character');
          }
          pushCP(v);
        }
        i += 4;
      }
      break;
    }

    case 'windows-1252':
      for (let i = 0; i < data.length; i++) pushCP(decodeWin1252Byte(data[i]));
      break;

    case 'iso-8859-1':
      for (let i = 0; i < data.length; i++) pushCP(data[i]);
      break;

    case 'iso-8859-15':
      for (let i = 0; i < data.length; i++) pushCP(decodeISO885915Byte(data[i]));
      break;
  }

  flush(buf);
  return { text: chunks.join(''), replCount, diags };
}

function detectNoBOM(data, det) {
  // Heuristic UTF-32 without BOM.
  if (data.length >= 4 && data.length % 4 === 0) {
    const quads = data.length / 4;
    let leHits = 0;
    let beHits = 0;
    for (let i = 0; i < data.length; i += 4) {
      if (data[i] >= 0x09 && data[i] <= 0x7e && data[i + 1] === 0 && data[i + 2] === 0 && data[i + 3] === 0) leHits++;
      if (data[i] === 0 && data[i + 1] === 0 && data[i + 2] === 0 && data[i + 3] >= 0x09 && data[i + 3] <= 0x7e) beHits++;
    }
    if (leHits * 4 >= quads * 3 && beHits === 0) {
      det.encoding = 'utf-32le';
      det.label = labelOf('utf-32le');
      det.confidence = 'Medium';
      det.reason = 'No BOM; 4-byte null-padded little-endian pattern matches UTF-32 LE.';
      return;
    }
    if (beHits * 4 >= quads * 3 && leHits === 0) {
      det.encoding = 'utf-32be';
      det.label = labelOf('utf-32be');
      det.confidence = 'Medium';
      det.reason = 'No BOM; 4-byte null-padded big-endian pattern matches UTF-32 BE.';
      return;
    }
  }

  // Heuristic UTF-16 without BOM.
  if (data.length >= 2 && data.length % 2 === 0) {
    const pairs = data.length / 2;
    let leHits = 0;
    let beHits = 0;
    for (let i = 0; i < data.length; i += 2) {
      if (data[i] >= 0x09 && data[i] <= 0x7e && data[i + 1] === 0) leHits++;
      if (data[i] === 0 && data[i + 1] >= 0x09 && data[i + 1] <= 0x7e) beHits++;
    }
    if (leHits * 10 >= pairs * 3 && beHits * 20 <= pairs) {
      det.encoding = 'utf-16le';
      det.label = labelOf('utf-16le');
      det.confidence = 'Medium';
      det.reason = 'No BOM; alternating null high bytes match UTF-16 LE.';
      return;
    }
    if (beHits * 10 >= pairs * 3 && leHits * 20 <= pairs) {
      det.encoding = 'utf-16be';
      det.label = labelOf('utf-16be');
      det.confidence = 'Medium';
      det.reason = 'No BOM; alternating null high bytes match UTF-16 BE.';
      return;
    }
  }

  // Pure 7-bit ASCII.
  let allASCII = true;
  for (let i = 0; i < data.length; i++) {
    if (data[i] >= 0x80) {
      allASCII = false;
      break;
    }
  }
  if (allASCII) {
    det.encoding = 'ascii';
    det.label = labelOf('ascii');
    det.confidence = 'High';
    det.reason = 'All bytes are 7-bit ASCII (fully compatible with UTF-8).';
    return;
  }

  // Strict UTF-8 with multibyte sequences.
  if (det.validUTF8) {
    det.encoding = 'utf-8';
    det.label = labelOf('utf-8');
    det.confidence = 'High';
    det.reason = 'Valid multibyte UTF-8 sequences with no BOM.';
    return;
  }

  // Legacy single-byte heuristic.
  let c1Printable = 0;
  let c1Undefined = 0;
  let hasEuroA4 = false;
  for (let i = 0; i < data.length; i++) {
    const b = data[i];
    if (b >= 0x80 && b <= 0x9f) {
      if (isWin1252Undefined(b)) c1Undefined++;
      else c1Printable++;
    }
    if (b === 0xa4) hasEuroA4 = true;
  }

  if (c1Printable > 0 && c1Undefined === 0) {
    det.encoding = 'windows-1252';
    det.label = labelOf('windows-1252');
    det.confidence = c1Printable >= 2 ? 'High' : 'Medium';
    det.reason = `Invalid UTF-8 with ${c1Printable} Windows-1252 printable byte(s) in 0x80-0x9F.`;
    return;
  }

  if (c1Printable === 0 && c1Undefined === 0 && hasEuroA4) {
    det.encoding = 'iso-8859-15';
    det.label = labelOf('iso-8859-15');
    det.confidence = 'Medium';
    det.reason = 'Invalid UTF-8 with 0xA4 (Euro sign in ISO-8859-15) and no 0x80-0x9F bytes.';
    return;
  }

  det.encoding = 'iso-8859-1';
  det.label = labelOf('iso-8859-1');
  if (c1Undefined > 0) {
    det.confidence = 'Low';
    det.reason = 'Invalid UTF-8 with bytes in C1 control range; decoded as ISO-8859-1 (Latin-1).';
  } else {
    det.confidence = 'Medium';
    det.reason = 'Invalid UTF-8 with high bytes in 0xA0-0xFF; decoded as ISO-8859-1 (Latin-1).';
  }
}

export function detect(data) {
  const { bom, length: bomLength } = detectBOM(data);
  const { valid: validUTF8, totalInvalid: invalidUTF8Count, offsets: invalidUTF8Offsets } = validateUTF8(data);

  const det = {
    encoding: '',
    label: '',
    confidence: '',
    reason: '',
    bom,
    bomLength,
    validUTF8,
    invalidUTF8Count,
    invalidUTF8Offsets,
    lineEnding: 'None',
    crlfCount: 0,
    lfCount: 0,
    crCount: 0,
  };

  switch (bom) {
    case 'UTF-8 BOM':
      det.encoding = 'utf-8-bom';
      det.label = labelOf('utf-8-bom');
      if (validUTF8) {
        det.confidence = 'High';
        det.reason = 'UTF-8 BOM (EF BB BF) detected and all bytes are valid UTF-8.';
      } else {
        det.confidence = 'Medium';
        det.reason = `UTF-8 BOM detected, but ${invalidUTF8Count} invalid UTF-8 byte(s) follow.`;
      }
      break;
    case 'UTF-16 LE':
      det.encoding = 'utf-16le';
      det.label = labelOf('utf-16le');
      det.confidence = 'High';
      det.reason = 'UTF-16 LE BOM (FF FE) detected.';
      break;
    case 'UTF-16 BE':
      det.encoding = 'utf-16be';
      det.label = labelOf('utf-16be');
      det.confidence = 'High';
      det.reason = 'UTF-16 BE BOM (FE FF) detected.';
      break;
    case 'UTF-32 LE':
      det.encoding = 'utf-32le';
      det.label = labelOf('utf-32le');
      det.confidence = 'High';
      det.reason = 'UTF-32 LE BOM (FF FE 00 00) detected.';
      break;
    case 'UTF-32 BE':
      det.encoding = 'utf-32be';
      det.label = labelOf('utf-32be');
      det.confidence = 'High';
      det.reason = 'UTF-32 BE BOM (00 00 FE FF) detected.';
      break;
    default:
      detectNoBOM(data, det);
  }

  const decoded = decodeBytes(data, det.encoding).text;
  const eol = detectLineEndings(decoded);
  det.lineEnding = eol.style;
  det.crlfCount = eol.crlf;
  det.lfCount = eol.lf;
  det.crCount = eol.cr;
  return det;
}

function runeCount(s) {
  let n = 0;
  for (const _ of s) n++;
  return n;
}

export function inspect(data, override = '') {
  if (!data || data.length === 0) {
    throw new Error('input is empty; drop a file or enter hex/base64 bytes');
  }
  if (override !== '' && !VALID_ENCODINGS.has(override)) {
    throw new Error(`unsupported encoding: "${override}"`);
  }

  const det = detect(data);
  const active = override !== '' ? override : det.encoding;
  const { text: decodedText, replCount: replacementCount, diags: diagnostics } = decodeBytes(data, active);
  if (override !== '') {
    const eol = detectLineEndings(decodedText);
    det.lineEnding = eol.style;
    det.crlfCount = eol.crlf;
    det.lfCount = eol.lf;
    det.crCount = eol.cr;
  }

  return {
    byteLength: data.length,
    codePoints: runeCount(decodedText),
    detection: det,
    activeEncoding: active,
    activeLabel: labelOf(active),
    decodedText,
    replacementCount,
    diagnostics,
  };
}

function applyLineEnding(text, target) {
  if (target === 'preserve') return text;
  const normalized = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  return target === 'crlf' ? normalized.replace(/\n/g, '\r\n') : normalized;
}

const utf8Encoder = new TextEncoder();

function encodeText(text, target) {
  const lossyChars = [];
  let lossyCount = 0;
  const recordLossy = (cp) => {
    lossyCount++;
    if (lossyChars.length < 12) {
      lossyChars.push('U+' + cp.toString(16).toUpperCase().padStart(4, '0'));
    }
  };

  switch (target) {
    case 'utf-8':
      return { bytes: utf8Encoder.encode(text), lossyCount: 0, lossyChars };

    case 'utf-8-bom': {
      const body = utf8Encoder.encode(text);
      const out = new Uint8Array(3 + body.length);
      out[0] = 0xef;
      out[1] = 0xbb;
      out[2] = 0xbf;
      out.set(body, 3);
      return { bytes: out, lossyCount: 0, lossyChars };
    }

    case 'utf-16le':
    case 'utf-16be': {
      const le = target === 'utf-16le';
      const out = new Uint8Array(2 + text.length * 2);
      out[0] = le ? 0xff : 0xfe;
      out[1] = le ? 0xfe : 0xff;
      let p = 2;
      for (let i = 0; i < text.length; i++) {
        const u = text.charCodeAt(i);
        if (le) {
          out[p++] = u & 0xff;
          out[p++] = u >> 8;
        } else {
          out[p++] = u >> 8;
          out[p++] = u & 0xff;
        }
      }
      return { bytes: out, lossyCount: 0, lossyChars };
    }

    case 'windows-1252': {
      const arr = [];
      for (const ch of text) {
        const cp = ch.codePointAt(0);
        const b = WIN1252_ENCODE.get(cp);
        if (b !== undefined) {
          arr.push(b);
        } else {
          arr.push(0x3f);
          recordLossy(cp);
        }
      }
      return { bytes: new Uint8Array(arr), lossyCount, lossyChars };
    }

    case 'iso-8859-1': {
      const arr = [];
      for (const ch of text) {
        const cp = ch.codePointAt(0);
        if (cp <= 0xff) {
          arr.push(cp);
        } else {
          arr.push(0x3f);
          recordLossy(cp);
        }
      }
      return { bytes: new Uint8Array(arr), lossyCount, lossyChars };
    }

    case 'iso-8859-15': {
      const arr = [];
      for (const ch of text) {
        const cp = ch.codePointAt(0);
        const b = ISO885915_ENCODE.get(cp);
        if (b !== undefined) {
          arr.push(b);
        } else {
          arr.push(0x3f);
          recordLossy(cp);
        }
      }
      return { bytes: new Uint8Array(arr), lossyCount, lossyChars };
    }
  }
  return { bytes: utf8Encoder.encode(text), lossyCount: 0, lossyChars };
}

export function convert(data, sourceOverride = '', target = 'utf-8', lineEnding = 'preserve') {
  if (!data || data.length === 0) {
    throw new Error('input is empty; drop a file or enter hex/base64 bytes');
  }
  if (sourceOverride !== '' && !VALID_ENCODINGS.has(sourceOverride)) {
    throw new Error(`unsupported encoding: "${sourceOverride}"`);
  }
  if (!TARGET_ENCODINGS.has(target)) {
    throw new Error(`unsupported target encoding: "${target}"`);
  }
  const eolTarget = lineEnding || 'preserve';
  if (eolTarget !== 'preserve' && eolTarget !== 'lf' && eolTarget !== 'crlf') {
    throw new Error(`unsupported line ending target: "${eolTarget}"`);
  }

  const source = sourceOverride !== '' ? sourceOverride : detect(data).encoding;
  let text = decodeBytes(data, source).text;
  text = applyLineEnding(text, eolTarget);
  const outStyle = detectLineEndings(text).style;
  const { bytes, lossyCount, lossyChars } = encodeText(text, target);

  return {
    bytes,
    sourceEncoding: source,
    targetEncoding: target,
    lineEnding: outStyle,
    lossyCount,
    lossyChars,
    decodedText: text,
  };
}

export function parseHex(input) {
  let cleaned = '';
  for (let i = 0; i < input.length; i++) {
    const c = input[i];
    if (c === ' ' || c === '\t' || c === '\r' || c === '\n' || c === ',' || c === ':') continue;
    if (c === '0' && i + 1 < input.length && (input[i + 1] === 'x' || input[i + 1] === 'X')) {
      i++;
      continue;
    }
    cleaned += c;
  }
  if (cleaned === '') throw new Error('hex input is empty');
  if (cleaned.length % 2 !== 0) throw new Error(`hex input has an odd number of digits (${cleaned.length})`);
  const out = new Uint8Array(cleaned.length / 2);
  for (let i = 0; i < cleaned.length; i += 2) {
    const pair = cleaned.slice(i, i + 2);
    if (!/^[0-9a-fA-F]{2}$/.test(pair)) {
      throw new Error(`invalid hex byte "${pair}" at position ${i}`);
    }
    out[i / 2] = Number.parseInt(pair, 16);
  }
  return out;
}

export function parseBase64(input) {
  const s = input.replace(/[ \t\r\n]+/g, '');
  if (s === '') throw new Error('base64 input is empty');
  if (s.length % 4 !== 0) throw new Error(`base64 input length (${s.length}) must be a multiple of 4`);
  if (!/^[A-Za-z0-9+/]*={0,2}$/.test(s)) throw new Error('invalid base64 input: illegal character');
  const bin = atob(s);
  if (bin.length === 0) throw new Error('base64 decoded to empty bytes');
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function outputFilename(baseName, targetEnc) {
  const dot = baseName.lastIndexOf('.');
  if (dot > 0) {
    return `${baseName.slice(0, dot)}-${targetEnc}${baseName.slice(dot)}`;
  }
  return `${baseName}-${targetEnc}.txt`;
}

export function init(lu) {
  const { $, $$, el, bindTabs, bindDropzone, readFile, formatBytes, triggerDownload, setStatus, errorText } = lu;

  const statusEl = $('#ec-status');
  const resultsEl = $('#ec-results');
  const statEnc = $('#ec-stat-encoding');
  const statConf = $('#ec-stat-confidence');
  const statBom = $('#ec-stat-bom');
  const statEol = $('#ec-stat-eol');
  const statUtf8 = $('#ec-stat-utf8');
  const statIssues = $('#ec-stat-issues');
  const reasonEl = $('#ec-reason');
  const sourceEncEl = $('#ec-source-enc');
  const previewEl = $('#ec-preview');
  const targetEncEl = $('#ec-target-enc');
  const targetEolEl = $('#ec-target-eol');
  const lossyBannerEl = $('#ec-lossy-banner');
  const outMetaEl = $('#ec-out-meta');
  const downloadBtn = $('#ec-download');
  const hexDumpEl = $('#ec-hex-dump');
  const diagsBody = $('#ec-diags-body');
  const diagsEmpty = $('#ec-diags-empty');

  const hexInputEl = $('#ec-hex-input');
  const b64InputEl = $('#ec-b64-input');

  const tabGroup = $('.tab-group');
  if (tabGroup) bindTabs(tabGroup);

  let currentBytes = null;
  let currentName = 'converted.txt';

  const renderHexDump = (data, bomLen, invalidOffsets) => {
    const badSet = new Set(invalidOffsets);
    const limit = Math.min(data.length, 256);
    const rows = [];
    for (let off = 0; off < limit; off += 16) {
      const slice = data.subarray(off, Math.min(off + 16, limit));
      const hexSpans = [];
      let ascii = '';
      for (let j = 0; j < 16; j++) {
        if (j < slice.length) {
          const idx = off + j;
          const b = slice[j];
          const span = el('span', { class: 'ec-byte', text: b.toString(16).toUpperCase().padStart(2, '0') });
          if (idx < bomLen) span.classList.add('ec-byte-bom');
          else if (badSet.has(idx)) span.classList.add('ec-byte-bad');
          hexSpans.push(span);
          ascii += b >= 0x20 && b <= 0x7e ? String.fromCharCode(b) : '.';
        } else {
          hexSpans.push(el('span', { class: 'ec-byte ec-byte-pad', text: '  ' }));
        }
      }
      rows.push(el('div', { class: 'ec-hex-row' },
        el('span', { class: 'ec-hex-off', text: off.toString(16).toUpperCase().padStart(4, '0') }),
        el('span', { class: 'ec-hex-bytes' }, ...hexSpans),
        el('span', { class: 'ec-hex-ascii', text: ascii }),
      ));
    }
    if (data.length > limit) {
      rows.push(el('p', { class: 'hint', text: `Showing first ${limit} of ${data.length} bytes.` }));
    }
    hexDumpEl.replaceChildren(...rows);
  };

  const renderConversionPreview = () => {
    if (!currentBytes) return;
    try {
      const res = convert(currentBytes, sourceEncEl.value, targetEncEl.value, targetEolEl.value);
      outMetaEl.textContent = `Output: ${formatBytes(res.bytes.length)} (${res.bytes.length} B) · ${labelOf(res.targetEncoding)} · Line endings: ${res.lineEnding}`;
      if (res.lossyCount > 0) {
        const sample = res.lossyChars.join(', ');
        lossyBannerEl.textContent = `Lossy conversion warning: ${res.lossyCount} character(s) cannot be represented in ${labelOf(res.targetEncoding)} and will be replaced with '?' (${sample}).`;
        lossyBannerEl.hidden = false;
      } else {
        lossyBannerEl.textContent = '';
        lossyBannerEl.hidden = true;
      }
    } catch (err) {
      setStatus(statusEl, errorText(err), 'error');
    }
  };

  // discard forgets the loaded bytes and everything drawn from them, the decoded
  // preview included, so a failed load never leaves the text of the one before.
  const discard = () => {
    currentBytes = null;
    resultsEl.hidden = true;
    previewEl.value = '';
  };

  const render = () => {
    if (!currentBytes) {
      resultsEl.hidden = true;
      return;
    }
    try {
      const report = inspect(currentBytes, sourceEncEl.value);
      const det = report.detection;
      statEnc.textContent = det.label;
      statConf.textContent = det.confidence;
      statBom.textContent = det.bom;
      statEol.textContent = det.lineEnding;
      statUtf8.textContent = det.validUTF8 ? 'Valid' : `Invalid (${det.invalidUTF8Count})`;
      statIssues.textContent = String(report.replacementCount + (det.validUTF8 ? 0 : det.invalidUTF8Count));
      reasonEl.textContent = det.reason;

      const PREVIEW_LIMIT = 100_000;
      previewEl.value = report.decodedText.length > PREVIEW_LIMIT
        ? `${report.decodedText.slice(0, PREVIEW_LIMIT)}\n… (preview truncated at ${PREVIEW_LIMIT} characters)`
        : report.decodedText;

      const badOffsets = det.invalidUTF8Offsets.concat(report.diagnostics.map((d) => d.offset));
      renderHexDump(currentBytes, det.bomLength, badOffsets);

      diagsBody.replaceChildren(...report.diagnostics.map((d) =>
        el('tr', {},
          el('td', { class: 'mono', text: `0x${d.offset.toString(16).toUpperCase().padStart(4, '0')} (${d.offset})` }),
          el('td', { class: 'mono', text: d.byte }),
          el('td', { class: 'mono', text: d.kind }),
          el('td', { text: d.detail }),
        ),
      ));
      diagsEmpty.hidden = report.diagnostics.length > 0;

      resultsEl.hidden = false;
      renderConversionPreview();

      if (report.replacementCount > 0 || !det.validUTF8) {
        setStatus(statusEl, `Detected ${det.label} (${det.confidence} confidence); decoded with ${report.activeLabel}.`, 'warn');
      } else {
        setStatus(statusEl, `Detected ${det.label} (${det.confidence} confidence, ${formatBytes(report.byteLength)}).`, 'ok');
      }
    } catch (err) {
      resultsEl.hidden = true;
      previewEl.value = '';
      setStatus(statusEl, errorText(err), 'error');
    }
  };

  const loadBytes = (bytes, name) => {
    if (!bytes || bytes.length === 0) {
      discard();
      setStatus(statusEl, 'Input is empty; choose a non-empty file or enter hex/base64 bytes.', 'error');
      return;
    }
    currentBytes = bytes;
    currentName = name || 'converted.txt';
    sourceEncEl.value = '';
    render();
  };

  bindDropzone($('#ec-dropzone'), $('#ec-file'), async (files) => {
    const file = files[0];
    if (!file) return;
    try {
      const bytes = await readFile(file, MAX_FILE_BYTES);
      loadBytes(bytes, file.name);
    } catch (err) {
      discard();
      setStatus(statusEl, errorText(err), 'error');
    }
  });

  for (const button of $$('[data-sample]')) {
    button.addEventListener('click', () => {
      const s = SAMPLES[button.dataset.sample];
      if (s) loadBytes(s.bytes, s.name);
    });
  }

  $('#ec-hex-load').addEventListener('click', () => {
    try {
      const bytes = parseHex(hexInputEl.value);
      loadBytes(bytes, 'hex-input.txt');
    } catch (err) {
      discard();
      setStatus(statusEl, errorText(err), 'error');
    }
  });

  $('#ec-hex-clear').addEventListener('click', () => {
    hexInputEl.value = '';
    discard();
    setStatus(statusEl, '', 'info');
  });

  $('#ec-b64-load').addEventListener('click', () => {
    try {
      const bytes = parseBase64(b64InputEl.value);
      loadBytes(bytes, 'base64-input.txt');
    } catch (err) {
      discard();
      setStatus(statusEl, errorText(err), 'error');
    }
  });

  $('#ec-b64-clear').addEventListener('click', () => {
    b64InputEl.value = '';
    discard();
    setStatus(statusEl, '', 'info');
  });

  sourceEncEl.addEventListener('change', render);
  targetEncEl.addEventListener('change', renderConversionPreview);
  targetEolEl.addEventListener('change', renderConversionPreview);

  downloadBtn.addEventListener('click', () => {
    if (!currentBytes) return;
    try {
      const res = convert(currentBytes, sourceEncEl.value, targetEncEl.value, targetEolEl.value);
      const outName = outputFilename(currentName, res.targetEncoding);
      triggerDownload(outName, res.bytes, 'application/octet-stream');
      if (res.lossyCount > 0) {
        setStatus(statusEl, `Downloaded ${outName} with ${res.lossyCount} lossy '?' replacement(s).`, 'warn');
      } else {
        setStatus(statusEl, `Downloaded ${outName} (${formatBytes(res.bytes.length)}).`, 'ok');
      }
    } catch (err) {
      setStatus(statusEl, errorText(err), 'error');
    }
  });
}

export const mcp = {
  inspect: ({ text = '', input_hex = '', input_base64 = '', source_encoding = '' } = {}) => {
    let bytes;
    if (text) bytes = new TextEncoder().encode(text);
    else if (input_hex) bytes = parseHex(input_hex);
    else if (input_base64) bytes = parseBase64(input_base64);
    else throw new Error('provide one of text, input_hex, or input_base64');
    return inspect(bytes, source_encoding || '');
  },
  convert: ({ text = '', input_hex = '', input_base64 = '', source_encoding = '', target_encoding, line_ending = 'preserve' } = {}) => {
    if (!target_encoding) throw new Error('target_encoding is required');
    let bytes;
    if (text) bytes = new TextEncoder().encode(text);
    else if (input_hex) bytes = parseHex(input_hex);
    else if (input_base64) bytes = parseBase64(input_base64);
    else throw new Error('provide one of text, input_hex, or input_base64');
    const res = convert(bytes, source_encoding || '', target_encoding, line_ending || 'preserve');
    let bin = '';
    for (let i = 0; i < res.bytes.length; i++) bin += String.fromCharCode(res.bytes[i]);
    return { source_encoding: res.sourceEncoding, target_encoding: res.targetEncoding, line_ending: res.lineEnding, lossy_count: res.lossyCount, base64: btoa(bin), bytes: res.bytes.length };
  },
};
