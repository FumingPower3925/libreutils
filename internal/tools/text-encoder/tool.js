// Text Encoder / Decoder v2.
//
// This is the browser twin of the Go package pkg/tools/textencode. Both are
// held to the same cases in pkg/tools/textencode/testdata/vectors.json, so
// every rule here has a counterpart there. Decoding is strict on purpose:
// input that is not a well-formed encoding is an error, never a guess.

const utf8Encoder = new TextEncoder();
const utf8Decoder = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

const MAX_FILE_BYTES = 20 * 1024 * 1024;
const MAX_TEXTAREA_CHARS = 262_144;
const PREVIEW_TEXTAREA_CHARS = 65_536;

function fail(message) {
  throw new Error(message);
}

// A JavaScript string may hold half of a surrogate pair, which is not text.
function requireText(text) {
  const ok = typeof text.isWellFormed === 'function'
    ? text.isWellFormed()
    : (() => { try { encodeURIComponent(text); return true; } catch { return false; } })();
  if (!ok) fail('The input is not valid Unicode text.');
}

function textFromBytes(bytes) {
  try {
    return utf8Decoder.decode(bytes);
  } catch {
    return fail('The decoded bytes are not UTF-8 text.');
  }
}

// Space, tab, carriage return and line feed may wrap or group Base64,
// hexadecimal and binary input.
const stripSpace = (text) => text.replace(/[ \t\r\n]+/g, '');

function base64FromBytes(bytes) {
  const parts = [];
  for (let i = 0; i < bytes.length; i += 0x8000) {
    parts.push(String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000)));
  }
  return btoa(parts.join(''));
}

function bytesFromBase64(text, urlSafe) {
  const match = (urlSafe ? /^([A-Za-z0-9_-]*)(={0,2})$/ : /^([A-Za-z0-9+/]*)(={0,2})$/).exec(stripSpace(text));
  const rest = match ? match[1].length % 4 : 1;
  const padding = match ? match[2].length : 0;
  // With padding the length must come to a multiple of four; without it,
  // one leftover character can never be a whole byte.
  if (!match || rest === 1 || (padding > 0 && rest + padding !== 4)) {
    fail('Not Base64 in this alphabet, or wrongly padded.');
  }
  let body = match[1];
  if (urlSafe) body = body.replace(/-/g, '+').replace(/_/g, '/');
  const binary = atob(body + '='.repeat((4 - rest) % 4));
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

function hexFromBytes(bytes) {
  let out = '';
  for (const byte of bytes) out += byte.toString(16).padStart(2, '0');
  return out;
}

function bytesFromHex(text) {
  const digits = stripSpace(text);
  if (digits.length % 2 !== 0 || /[^0-9a-fA-F]/.test(digits)) {
    fail('Hexadecimal needs an even number of the digits 0-9 and a-f.');
  }
  const bytes = new Uint8Array(digits.length / 2);
  for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(digits.slice(i * 2, i * 2 + 2), 16);
  return bytes;
}

function binaryFromBytes(bytes) {
  const groups = [];
  for (const byte of bytes) groups.push(byte.toString(2).padStart(8, '0'));
  return groups.join(' ');
}

function bytesFromBinary(text) {
  const bits = stripSpace(text);
  if (bits.length % 8 !== 0) fail('Binary needs groups of 8 digits.');
  if (/[^01]/.test(bits)) fail('Binary uses only the digits 0 and 1.');
  const bytes = new Uint8Array(bits.length / 8);
  for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(bits.slice(i * 8, i * 8 + 8), 2);
  return bytes;
}

function percentDecode(decoder, text) {
  try {
    return decoder(text);
  } catch {
    return fail('Malformed percent-encoding.');
  }
}

const HTML_ESCAPES = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&#34;', "'": '&#39;' };

function escapeHTMLNumeric(text, hexStyle) {
  let out = '';
  for (const char of text) {
    const code = char.codePointAt(0);
    if (char === '&' || char === '<' || char === '>' || char === '"' || char === "'" || code >= 0xA0) {
      out += hexStyle ? `&#x${code.toString(16).toUpperCase()};` : `&#${code};`;
    } else {
      out += char;
    }
  }
  return out;
}

function escapeUnicode(text) {
  let out = '';
  for (const char of text) {
    const code = char.codePointAt(0);
    out += code <= 0xFFFF ? `\\u${code.toString(16).padStart(4, '0')}` : `\\u{${code.toString(16)}}`;
  }
  return out;
}

// One pass over the text, so that the output of one escape is never read as
// the start of another. The alternatives are, in order: a surrogate pair, a
// braced escape, a four-digit escape, an eight-digit escape, and finally any
// \u or \U that is none of those, which is an error.
const UNICODE_ESCAPE = /\\u([dD][89abAB][0-9a-fA-F]{2})\\u([dD][c-fC-F][0-9a-fA-F]{2})|\\u\{([0-9a-fA-F]+)\}|\\u([0-9a-fA-F]{4})|\\U([0-9a-fA-F]{8})|\\[uU]/g;

function unescapeUnicode(text) {
  return text.replace(UNICODE_ESCAPE, (escape, high, low, braced, four, eight) => {
    let code;
    if (high !== undefined) {
      code = 0x10000 + ((parseInt(high, 16) - 0xD800) << 10) + (parseInt(low, 16) - 0xDC00);
    } else if (braced !== undefined) {
      code = parseInt(braced, 16);
    } else if (four !== undefined) {
      code = parseInt(four, 16);
    } else if (eight !== undefined) {
      code = parseInt(eight, 16);
    } else if (escape === '\\U') {
      fail('\\U needs exactly 8 hexadecimal digits.');
    } else {
      fail('\\u needs 4 hexadecimal digits, or digits in braces.');
    }
    if (code > 0x10FFFF) fail('An escape is beyond U+10FFFF.');
    if (code >= 0xD800 && code <= 0xDFFF) fail('An escape is half of a surrogate pair.');
    return String.fromCodePoint(code);
  });
}

// --- JSON string literal (RFC 8259) -----------------------------------------

function escapeJSON(text) {
  let out = '';
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    const code = text.charCodeAt(i);
    if (ch === '"') out += '\\"';
    else if (ch === '\\') out += '\\\\';
    else if (ch === '\b') out += '\\b';
    else if (ch === '\f') out += '\\f';
    else if (ch === '\n') out += '\\n';
    else if (ch === '\r') out += '\\r';
    else if (ch === '\t') out += '\\t';
    else if (code < 0x20) out += `\\u00${code.toString(16).padStart(2, '0')}`;
    else out += ch;
  }
  return out;
}

function unhexChar(code) {
  if (code >= 48 && code <= 57) return code - 48;
  if (code >= 97 && code <= 102) return code - 87;
  if (code >= 65 && code <= 70) return code - 55;
  return -1;
}

function readHexRun(text, index, count) {
  if (index + count > text.length) return -1;
  let value = 0;
  for (let k = 0; k < count; k++) {
    const d = unhexChar(text.charCodeAt(index + k));
    if (d < 0) return -1;
    value = value * 16 + d;
  }
  return value;
}

function unescapeJSON(text) {
  if (text === '') return '';
  let body = text;
  if (body.length >= 2 && body[0] === '"' && body[body.length - 1] === '"') {
    body = body.slice(1, -1);
  }
  let out = '';
  for (let i = 0; i < body.length;) {
    const code = body.charCodeAt(i);
    if (code < 0x20) fail('Unescaped control character in JSON string.');
    if (code === 0x22) fail('Unescaped quote in JSON string.');
    if (code !== 0x5C) {
      out += body[i];
      i++;
      continue;
    }
    if (i + 1 >= body.length) fail('Trailing backslash in JSON string.');
    const esc = body[i + 1];
    if (esc === '"' || esc === '\\' || esc === '/') {
      out += esc;
      i += 2;
    } else if (esc === 'b') {
      out += '\b';
      i += 2;
    } else if (esc === 'f') {
      out += '\f';
      i += 2;
    } else if (esc === 'n') {
      out += '\n';
      i += 2;
    } else if (esc === 'r') {
      out += '\r';
      i += 2;
    } else if (esc === 't') {
      out += '\t';
      i += 2;
    } else if (esc === 'u') {
      let cp = readHexRun(body, i + 2, 4);
      if (cp < 0) fail('\\u in JSON string needs 4 hexadecimal digits.');
      let next = i + 6;
      if (cp >= 0xD800 && cp <= 0xDBFF) {
        let low = -1;
        if (next + 1 < body.length && body[next] === '\\' && body[next + 1] === 'u') {
          low = readHexRun(body, next + 2, 4);
        }
        if (low < 0xDC00 || low > 0xDFFF) fail('Unpaired high surrogate in JSON string.');
        cp = 0x10000 + ((cp - 0xD800) << 10) + (low - 0xDC00);
        next += 6;
      } else if (cp >= 0xDC00 && cp <= 0xDFFF) {
        fail('Unpaired low surrogate in JSON string.');
      }
      out += String.fromCodePoint(cp);
      i = next;
    } else {
      fail(`Unknown JSON escape \\${esc}.`);
    }
  }
  return out;
}

// --- Go / C string literal --------------------------------------------------

function escapeGoC(text) {
  let out = '';
  for (const ch of text) {
    const cp = ch.codePointAt(0);
    if (ch === '\\') out += '\\\\';
    else if (ch === '"') out += '\\"';
    else if (cp === 0x07) out += '\\a';
    else if (cp === 0x08) out += '\\b';
    else if (cp === 0x0C) out += '\\f';
    else if (cp === 0x0A) out += '\\n';
    else if (cp === 0x0D) out += '\\r';
    else if (cp === 0x09) out += '\\t';
    else if (cp === 0x0B) out += '\\v';
    else if (cp < 0x20 || cp === 0x7F) out += `\\x${cp.toString(16).padStart(2, '0')}`;
    else if (cp >= 0x80 && cp <= 0x9F) out += `\\u00${cp.toString(16).padStart(2, '0')}`;
    else out += ch;
  }
  return out;
}

function pushCodePointUTF8(bytes, cp) {
  if (cp < 0x80) {
    bytes.push(cp);
  } else if (cp < 0x800) {
    bytes.push(0xC0 | (cp >> 6), 0x80 | (cp & 0x3F));
  } else if (cp < 0x10000) {
    bytes.push(0xE0 | (cp >> 12), 0x80 | ((cp >> 6) & 0x3F), 0x80 | (cp & 0x3F));
  } else {
    bytes.push(
      0xF0 | (cp >> 18),
      0x80 | ((cp >> 12) & 0x3F),
      0x80 | ((cp >> 6) & 0x3F),
      0x80 | (cp & 0x3F),
    );
  }
}

function unescapeGoC(text) {
  if (text === '') return '';
  let body = text;
  if (body.length >= 2 && body[0] === '"' && body[body.length - 1] === '"') {
    body = body.slice(1, -1);
  }
  const bytes = [];
  for (let i = 0; i < body.length;) {
    const ch = body[i];
    if (ch === '"' || ch === '\n' || ch === '\r') {
      fail('Unescaped quote or line break in Go/C string.');
    }
    if (ch !== '\\') {
      const cp = body.codePointAt(i);
      pushCodePointUTF8(bytes, cp);
      i += cp > 0xFFFF ? 2 : 1;
      continue;
    }
    if (i + 1 >= body.length) fail('Trailing backslash in Go/C string.');
    const esc = body[i + 1];
    if (esc === 'a') { bytes.push(0x07); i += 2; }
    else if (esc === 'b') { bytes.push(0x08); i += 2; }
    else if (esc === 'f') { bytes.push(0x0C); i += 2; }
    else if (esc === 'n') { bytes.push(0x0A); i += 2; }
    else if (esc === 'r') { bytes.push(0x0D); i += 2; }
    else if (esc === 't') { bytes.push(0x09); i += 2; }
    else if (esc === 'v') { bytes.push(0x0B); i += 2; }
    else if (esc === '\\' || esc === '"' || esc === "'" || esc === '?') {
      bytes.push(esc.charCodeAt(0));
      i += 2;
    } else if (esc === 'x') {
      const v = readHexRun(body, i + 2, 2);
      if (v < 0) fail('\\x in Go/C string needs 2 hexadecimal digits.');
      bytes.push(v);
      i += 4;
    } else if (esc === 'u') {
      const cp = readHexRun(body, i + 2, 4);
      if (cp < 0) fail('\\u in Go/C string needs 4 hexadecimal digits.');
      if (cp >= 0xD800 && cp <= 0xDFFF) fail('Surrogate code point in Go/C string.');
      pushCodePointUTF8(bytes, cp);
      i += 6;
    } else if (esc === 'U') {
      const cp = readHexRun(body, i + 2, 8);
      if (cp < 0) fail('\\U in Go/C string needs 8 hexadecimal digits.');
      if ((cp >= 0xD800 && cp <= 0xDFFF) || cp > 0x10FFFF) fail('Invalid Unicode code point in Go/C string.');
      pushCodePointUTF8(bytes, cp);
      i += 10;
    } else if (esc >= '0' && esc <= '7') {
      let val = esc.charCodeAt(0) - 48;
      let j = i + 2;
      for (let count = 1; count < 3 && j < body.length && body[j] >= '0' && body[j] <= '7'; count++) {
        val = val * 8 + (body.charCodeAt(j) - 48);
        j++;
      }
      if (val > 0xFF) fail('Octal escape exceeds 255.');
      bytes.push(val);
      i = j;
    } else {
      fail(`Unknown Go/C escape \\${esc}.`);
    }
  }
  return textFromBytes(new Uint8Array(bytes));
}

// --- Regular expression metacharacters --------------------------------------

const REGEX_META = /[\\.+*?()|[\]{}^$]/g;
const REGEX_ESCAPABLE = '\\.+*?()|[]{}^$/-';

function escapeRegex(text) {
  return text.replace(REGEX_META, '\\$&');
}

function unescapeRegex(text) {
  let out = '';
  for (let i = 0; i < text.length;) {
    if (text[i] !== '\\') {
      out += text[i];
      i++;
      continue;
    }
    if (i + 1 >= text.length) fail('Trailing backslash in escaped regex.');
    const next = text[i + 1];
    if (!REGEX_ESCAPABLE.includes(next)) {
      fail(`\\${next} is not an escaped regex metacharacter.`);
    }
    out += next;
    i += 2;
  }
  return out;
}

// --- POSIX shell argument ---------------------------------------------------

function escapeShell(text) {
  if (text === '') return "''";
  let out = '';
  for (let i = 0; i < text.length;) {
    if (text[i] === "'") {
      out += "\\'";
      i++;
      continue;
    }
    let j = i;
    while (j < text.length && text[j] !== "'") j++;
    out += `'${text.slice(i, j)}'`;
    i = j;
  }
  return out;
}

const SHELL_META = ' \t\r\n|&;<>()$`';

function unescapeShell(text) {
  if (text === '') return '';
  let out = '';
  for (let i = 0; i < text.length;) {
    const ch = text[i];
    if (ch === "'") {
      const end = text.indexOf("'", i + 1);
      if (end < 0) fail('Unterminated single quote in shell argument.');
      out += text.slice(i + 1, end);
      i = end + 1;
    } else if (ch === '"') {
      i++;
      let closed = false;
      while (i < text.length) {
        const c = text[i];
        if (c === '"') {
          i++;
          closed = true;
          break;
        }
        if (c === '$' || c === '`') {
          fail('Unescaped expansion character inside double quotes.');
        }
        if (c === '\\') {
          if (i + 1 >= text.length) fail('Trailing backslash inside double quotes.');
          const next = text[i + 1];
          if (next === '"' || next === '\\' || next === '$' || next === '`') {
            out += next;
          } else if (next !== '\n') {
            out += `\\${next}`;
          }
          i += 2;
          continue;
        }
        out += c;
        i++;
      }
      if (!closed) fail('Unterminated double quote in shell argument.');
    } else if (ch === '\\') {
      if (i + 1 >= text.length) fail('Trailing backslash in shell argument.');
      if (text[i + 1] === '\n') {
        i += 2;
        continue;
      }
      const cp = text.codePointAt(i + 1);
      out += String.fromCodePoint(cp);
      i += 1 + (cp > 0xFFFF ? 2 : 1);
    } else {
      if (SHELL_META.includes(ch)) fail('Unquoted whitespace or shell metacharacter.');
      out += ch;
      i++;
    }
  }
  return out;
}

// --- HTML entities ----------------------------------------------------------

let entities = null;
let entitiesLoading = null;

// loadEntities fetches the table of named character references. It is only
// needed to decode HTML, so it is not part of the script itself.
export function loadEntities(url) {
  if (!entitiesLoading) {
    entitiesLoading = fetch(url)
      .then((response) => (response.ok ? response.json() : fail(`Could not load the entity table (HTTP ${response.status}).`)))
      .then((table) => { entities = new Map(Object.entries(table)); })
      .catch((err) => { entitiesLoading = null; throw err; });
  }
  return entitiesLoading;
}

let entityRef = null;
let entityRefLoading = null;

function loadEntityRef(url) {
  if (!entityRefLoading) {
    entityRefLoading = fetch(url)
      .then((response) => (response.ok ? response.json() : fail(`Could not load the entity reference (HTTP ${response.status}).`)))
      .then((rows) => {
        entityRef = rows.map(([name, glyph, category, description]) => {
          const cp = glyph.codePointAt(0);
          const named = `&${name}`;
          const dec = `&#${cp};`;
          const hex = `&#x${cp.toString(16).toUpperCase()};`;
          return {
            name,
            named,
            glyph,
            category,
            description,
            dec,
            hex,
            search: `${glyph} ${named} ${dec} ${hex} ${cp} ${cp.toString(16)} ${category} ${description}`.toLowerCase(),
          };
        });
        return entityRef;
      })
      .catch((err) => { entityRefLoading = null; throw err; });
  }
  return entityRefLoading;
}

// What browsers show for the code points 0x80 to 0x9F: the characters of
// Windows-1252.
const WINDOWS_1252 = [
  0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F,
  0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178,
];
const LONGEST_ENTITY_WITHOUT_SEMICOLON = 6;

const isAlphanumeric = (code) => (code >= 97 && code <= 122) || (code >= 65 && code <= 90) || (code >= 48 && code <= 57);

// unescapeHTML follows html.UnescapeString of the Go standard library step
// for step, including what it does with malformed references, so that both
// implementations give the same answer for any input.
function unescapeHTML(text) {
  if (!entities) fail('The entity table has not been loaded yet.');
  let at = text.indexOf('&');
  if (at < 0) return text;

  let out = text.slice(0, at);
  const end = text.length;
  while (at < end) {
    if (text[at] !== '&') {
      const next = text.indexOf('&', at);
      if (next < 0) {
        out += text.slice(at);
        break;
      }
      out += text.slice(at, next);
      at = next;
    }

    const left = end - at;
    if (left <= 1) {
      out += '&';
      at += 1;
      continue;
    }

    if (text[at + 1] === '#') {
      if (left <= 3) {
        out += '&';
        at += 1;
        continue;
      }
      let i = 2;
      let hex = false;
      if (text[at + 2] === 'x' || text[at + 2] === 'X') {
        hex = true;
        i = 3;
      }
      let value = 0;
      while (i < left) {
        const code = text.charCodeAt(at + i);
        i++;
        let digit = -1;
        if (code >= 48 && code <= 57) digit = code - 48;
        else if (hex && code >= 97 && code <= 102) digit = code - 87;
        else if (hex && code >= 65 && code <= 70) digit = code - 55;
        if (digit >= 0) {
          value = (Math.imul(value, hex ? 16 : 10) + digit) | 0;
          continue;
        }
        if (code !== 59) i--;
        break;
      }
      if (i <= 3) {
        out += '&';
        at += 1;
        continue;
      }
      if (value >= 0x80 && value <= 0x9F) {
        value = WINDOWS_1252[value - 0x80];
      } else if (value <= 0 || (value >= 0xD800 && value <= 0xDFFF) || value > 0x10FFFF) {
        value = 0xFFFD;
      }
      out += String.fromCodePoint(value);
      at += i;
      continue;
    }

    let i = 1;
    while (i < left) {
      const code = text.charCodeAt(at + i);
      i++;
      if (isAlphanumeric(code)) continue;
      if (code !== 59) i--;
      break;
    }
    const name = text.slice(at + 1, at + i);
    let replacement = name ? entities.get(name) : undefined;
    let consumed = i;
    if (replacement === undefined && name) {
      for (let j = Math.min(name.length - 1, LONGEST_ENTITY_WITHOUT_SEMICOLON); j > 1; j--) {
        const short = entities.get(name.slice(0, j));
        if (short !== undefined) {
          replacement = short;
          consumed = j + 1;
          break;
        }
      }
    }
    out += replacement !== undefined ? replacement : text.slice(at, at + i);
    at += replacement !== undefined ? consumed : i;
  }
  return out;
}

// --- Data URI & MIME detection ----------------------------------------------

const MIME_EXTENSIONS = {
  'image/png': '.png',
  'image/jpeg': '.jpg',
  'image/jpg': '.jpg',
  'image/gif': '.gif',
  'image/webp': '.webp',
  'image/svg+xml': '.svg',
  'image/avif': '.avif',
  'image/bmp': '.bmp',
  'image/x-icon': '.ico',
  'image/vnd.microsoft.icon': '.ico',
  'image/tiff': '.tiff',
  'application/pdf': '.pdf',
  'application/zip': '.zip',
  'application/gzip': '.gz',
  'application/json': '.json',
  'application/xml': '.xml',
  'application/wasm': '.wasm',
  'text/plain': '.txt',
  'text/html': '.html',
  'text/css': '.css',
  'text/javascript': '.js',
  'application/javascript': '.js',
  'text/csv': '.csv',
  'text/xml': '.xml',
  'text/markdown': '.md',
  'audio/mpeg': '.mp3',
  'audio/wav': '.wav',
  'audio/ogg': '.ogg',
  'video/mp4': '.mp4',
  'video/webm': '.webm',
  'font/woff2': '.woff2',
  'font/woff': '.woff',
  'application/octet-stream': '.bin',
};

const PREVIEWABLE_IMAGE_MIMES = new Set([
  'image/png',
  'image/jpeg',
  'image/jpg',
  'image/gif',
  'image/webp',
  'image/svg+xml',
  'image/avif',
  'image/bmp',
  'image/x-icon',
  'image/vnd.microsoft.icon',
]);

export function extensionForMIME(mimeType) {
  let base = String(mimeType || '').trim().toLowerCase();
  const semi = base.indexOf(';');
  if (semi >= 0) base = base.slice(0, semi).trim();
  return MIME_EXTENSIONS[base] ?? '.bin';
}

function bytesStartWith(bytes, prefix) {
  if (bytes.length < prefix.length) return false;
  for (let i = 0; i < prefix.length; i++) {
    if (bytes[i] !== prefix[i]) return false;
  }
  return true;
}

function looksLikeSVG(bytes) {
  if (bytes.length < 4) return false;
  let limit = Math.min(bytes.length, 1024);
  if (limit < bytes.length) {
    while (limit > 0 && (bytes[limit] & 0xC0) === 0x80) limit--;
    if (limit > 0 && (bytes[limit] & 0xC0) === 0x80) limit--;
  }
  let head;
  try {
    head = utf8Decoder.decode(bytes.subarray(0, limit));
  } catch {
    return false;
  }
  let s = head.startsWith('\uFEFF') ? head.slice(1) : head;
  while (true) {
    s = s.replace(/^[ \t\r\n]+/, '');
    if (s.startsWith('<?')) {
      const end = s.indexOf('?>');
      if (end < 0) return false;
      s = s.slice(end + 2);
    } else if (s.startsWith('<!--')) {
      const end = s.indexOf('-->');
      if (end < 0) return false;
      s = s.slice(end + 3);
    } else if (s.slice(0, 9).toLowerCase() === '<!doctype') {
      const end = s.indexOf('>');
      if (end < 0) return false;
      s = s.slice(end + 1);
    } else {
      if (s.length < 4 || s.slice(0, 4).toLowerCase() !== '<svg') return false;
      if (s.length === 4) return true;
      const c = s[4];
      return c === ' ' || c === '\t' || c === '\r' || c === '\n' || c === '>' || c === '/';
    }
  }
}

export function detectMIME(bytes) {
  if (bytesStartWith(bytes, [0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A])) {
    return { mimeType: 'image/png', extension: '.png' };
  }
  if (bytesStartWith(bytes, [0xFF, 0xD8, 0xFF])) {
    return { mimeType: 'image/jpeg', extension: '.jpg' };
  }
  if (bytesStartWith(bytes, [0x47, 0x49, 0x46, 0x38, 0x37, 0x61]) || bytesStartWith(bytes, [0x47, 0x49, 0x46, 0x38, 0x39, 0x61])) {
    return { mimeType: 'image/gif', extension: '.gif' };
  }
  if (bytes.length >= 12 && bytesStartWith(bytes, [0x52, 0x49, 0x46, 0x46]) &&
      bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50) {
    return { mimeType: 'image/webp', extension: '.webp' };
  }
  if (bytesStartWith(bytes, [0x25, 0x50, 0x44, 0x46, 0x2D])) {
    return { mimeType: 'application/pdf', extension: '.pdf' };
  }
  if (bytes.length >= 4 && bytes[0] === 0x50 && bytes[1] === 0x4B &&
      ((bytes[2] === 0x03 && bytes[3] === 0x04) || (bytes[2] === 0x05 && bytes[3] === 0x06) || (bytes[2] === 0x07 && bytes[3] === 0x08))) {
    return { mimeType: 'application/zip', extension: '.zip' };
  }
  if (looksLikeSVG(bytes)) {
    return { mimeType: 'image/svg+xml', extension: '.svg' };
  }
  if (bytes.length > 0 && !bytes.includes(0)) {
    try {
      utf8Decoder.decode(bytes);
      return { mimeType: 'text/plain', extension: '.txt' };
    } catch {
      // Binary fallback below.
    }
  }
  return { mimeType: 'application/octet-stream', extension: '.bin' };
}

function isValidMIME(m) {
  return /^[a-z0-9.+_-]+\/[a-z0-9.+_-]+$/.test(m) && !m.includes('_');
}

function decodeFlexibleBase64Bytes(text) {
  const cleaned = stripSpace(text);
  const urlSafe = /[-_]/.test(cleaned) && !/[+/]/.test(cleaned);
  return bytesFromBase64(cleaned, urlSafe);
}

function percentDecodeRawBytes(text) {
  const out = [];
  for (let i = 0; i < text.length;) {
    if (text[i] !== '%') {
      const cp = text.codePointAt(i);
      pushCodePointUTF8(out, cp);
      i += cp > 0xFFFF ? 2 : 1;
      continue;
    }
    const v = readHexRun(text, i + 1, 2);
    if (v < 0) fail('Malformed percent-encoding in Data URI.');
    out.push(v);
    i += 3;
  }
  return new Uint8Array(out);
}

export function decodeDataInput(input) {
  requireText(input);
  const trimmed = input.trim();
  if (!trimmed) fail('Empty Base64 or Data URI input.');

  if (trimmed.slice(0, 5).toLowerCase() === 'data:') {
    const comma = trimmed.indexOf(',');
    if (comma < 0) fail('Data URI is missing a comma separator.');
    const meta = trimmed.slice(5, comma);
    const payload = trimmed.slice(comma + 1);
    const parts = meta.split(';');
    const declaredMIME = parts[0].trim().toLowerCase();
    const isBase64 = parts.slice(1).some((p) => p.trim().toLowerCase() === 'base64');
    const data = isBase64 ? decodeFlexibleBase64Bytes(payload) : percentDecodeRawBytes(payload);
    if (declaredMIME) {
      if (!isValidMIME(declaredMIME)) fail('Invalid MIME type in Data URI.');
      return {
        data,
        mimeType: declaredMIME,
        extension: extensionForMIME(declaredMIME),
        mimeSource: 'data-uri',
        isDataURI: true,
      };
    }
    const detected = detectMIME(data);
    return {
      data,
      mimeType: detected.mimeType,
      extension: detected.extension,
      mimeSource: 'magic',
      isDataURI: true,
    };
  }

  const data = decodeFlexibleBase64Bytes(trimmed);
  const detected = detectMIME(data);
  return {
    data,
    mimeType: detected.mimeType,
    extension: detected.extension,
    mimeSource: 'magic',
    isDataURI: false,
  };
}

// --- The operations ---------------------------------------------------------

export const MODES = [
  'base64',
  'base64url',
  'url',
  'urlComponent',
  'html',
  'unicode',
  'hex',
  'binary',
  'json',
  'goc',
  'regex',
  'shell',
];

export function encode(mode, text, options = {}) {
  requireText(text);
  switch (mode) {
    case 'base64':
      return base64FromBytes(utf8Encoder.encode(text));
    case 'base64url': {
      const b64 = base64FromBytes(utf8Encoder.encode(text)).replace(/\+/g, '-').replace(/\//g, '_');
      return options.base64URLPadding ? b64 : b64.replace(/=+$/, '');
    }
    case 'url':
      return encodeURI(text);
    case 'urlComponent':
      return encodeURIComponent(text);
    case 'html': {
      const style = options.htmlStyle || 'named';
      if (style === 'named') return text.replace(/[&<>"']/g, (char) => HTML_ESCAPES[char]);
      if (style === 'hex') return escapeHTMLNumeric(text, true);
      if (style === 'decimal') return escapeHTMLNumeric(text, false);
      return fail(`Unsupported HTML style "${style}".`);
    }
    case 'unicode':
      return escapeUnicode(text);
    case 'hex':
      return hexFromBytes(utf8Encoder.encode(text));
    case 'binary':
      return binaryFromBytes(utf8Encoder.encode(text));
    case 'json':
      return escapeJSON(text);
    case 'goc':
      return escapeGoC(text);
    case 'regex':
      return escapeRegex(text);
    case 'shell':
      return escapeShell(text);
    default:
      return fail(`Unsupported encoding mode "${mode}".`);
  }
}

export function decode(mode, text) {
  requireText(text);
  switch (mode) {
    case 'base64': return textFromBytes(bytesFromBase64(text, false));
    case 'base64url': return textFromBytes(bytesFromBase64(text, true));
    case 'url': return percentDecode(decodeURI, text);
    case 'urlComponent': return percentDecode(decodeURIComponent, text);
    case 'html': return unescapeHTML(text);
    case 'unicode': return unescapeUnicode(text);
    case 'hex': return textFromBytes(bytesFromHex(text));
    case 'binary': return textFromBytes(bytesFromBinary(text));
    case 'json': return unescapeJSON(text);
    case 'goc': return unescapeGoC(text);
    case 'regex': return unescapeRegex(text);
    case 'shell': return unescapeShell(text);
    default: return fail(`Unsupported encoding mode "${mode}".`);
  }
}

// measure describes a text by its length in characters and in UTF-8 bytes.
export function measure(text) {
  const chars = [...text].length;
  const bytes = utf8Encoder.encode(text).length;
  return `${chars} char${chars === 1 ? '' : 's'} · ${bytes} B`;
}

const COMPARE_FORMATS = [
  ['Base64', 'base64'],
  ['Base64URL', 'base64url'],
  ['URL component', 'urlComponent'],
  ['HTML entities', 'html'],
  ['JSON string', 'json'],
  ['Go / C string', 'goc'],
  ['Shell POSIX', 'shell'],
  ['Regex', 'regex'],
  ['Hex', 'hex'],
];

function escapeAttr(text) {
  return text.replace(/[&<>"]/g, (ch) => HTML_ESCAPES[ch]);
}

function formatFileOutput(format, base64Text, mimeType, filename) {
  if (format === 'base64') return base64Text;
  if (format === 'base64url') return base64Text.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
  const dataUri = `data:${mimeType};base64,${base64Text}`;
  if (format === 'img') return `<img src="${dataUri}" alt="${escapeAttr(filename || 'image')}">`;
  if (format === 'css') return `url("${dataUri}")`;
  return dataUri;
}

export function init(lu) {
  const { $, $$, el } = lu;

  // --- Tab 1: Text & Escape -------------------------------------------------
  const mode = $('#te-mode');
  const optB64URL = $('#te-opt-b64url');
  const b64URLNoPad = $('#te-b64url-nopad');
  const optHTML = $('#te-opt-html');
  const htmlStyle = $('#te-html-style');
  const input = $('#te-input');
  const output = $('#te-output');
  const status = $('#te-status');
  const inputSize = $('#te-input-size');
  const outputSize = $('#te-output-size');
  const compareDetails = $('#te-compare');
  const compareEmpty = $('#te-compare-empty');
  const compareWrap = $('#te-compare-wrap');
  const compareBody = $('#te-compare-body');

  const currentOptions = () => ({
    base64URLPadding: !b64URLNoPad.checked,
    htmlStyle: htmlStyle.value,
  });

  const syncModeOptions = () => {
    optB64URL.hidden = mode.value !== 'base64url';
    optHTML.hidden = mode.value !== 'html';
  };

  const renderCompare = () => {
    if (!compareDetails.open) return;
    const text = input.value;
    if (!text) {
      compareEmpty.hidden = false;
      compareWrap.hidden = true;
      compareBody.replaceChildren();
      return;
    }
    compareEmpty.hidden = true;
    compareWrap.hidden = false;
    const opts = currentOptions();
    const rows = COMPARE_FORMATS.map(([label, id]) => {
      let value = '';
      try {
        value = encode(id, text, id === 'base64url' || id === 'html' ? opts : {});
      } catch {
        value = '';
      }
      const copyBtn = el('button', {
        type: 'button',
        class: 'btn btn-quiet',
        text: 'Copy',
        on: { click: () => lu.copyText(value, copyBtn) },
      });
      return el('tr', {},
        el('th', { scope: 'row', text: label }),
        el('td', { class: 'mono te-compare-val', text: value }),
        el('td', { class: 'cell-action' }, copyBtn),
      );
    });
    compareBody.replaceChildren(...rows);
  };

  const sizes = () => {
    inputSize.textContent = measure(input.value);
    outputSize.textContent = measure(output.value);
  };

  input.addEventListener('input', () => {
    sizes();
    renderCompare();
  });
  mode.addEventListener('change', syncModeOptions);
  b64URLNoPad.addEventListener('change', renderCompare);
  htmlStyle.addEventListener('change', renderCompare);
  compareDetails.addEventListener('toggle', renderCompare);

  const run = async (operation, done) => {
    try {
      if (operation === decode && mode.value === 'html') await loadEntities(lu.data('entities.json'));
      output.value = operation === encode
        ? encode(mode.value, input.value, currentOptions())
        : decode(mode.value, input.value);
      lu.setStatus(status, done, 'ok');
    } catch (err) {
      output.value = '';
      lu.setStatus(status, err.message, 'error');
    }
    sizes();
  };

  $('#te-encode').addEventListener('click', () => run(encode, 'Encoded.'));
  $('#te-decode').addEventListener('click', () => run(decode, 'Decoded.'));
  $('#te-swap').addEventListener('click', () => {
    [input.value, output.value] = [output.value, input.value];
    lu.setStatus(status, '');
    sizes();
    renderCompare();
  });
  $('#te-clear').addEventListener('click', () => {
    input.value = '';
    output.value = '';
    lu.setStatus(status, '');
    sizes();
    renderCompare();
    input.focus();
  });

  syncModeOptions();
  sizes();

  // --- Tab 2: File ↔ Base64 / Data URI --------------------------------------
  const fileDrop = $('#te-file-drop');
  const fileInput = $('#te-file-input');
  const fileFormat = $('#te-file-format');
  const fileCopy = $('#te-file-copy');
  const fileDownloadTxt = $('#te-file-download-txt');
  const fileClear = $('#te-file-clear');
  const fileOutput = $('#te-file-output');
  const fileOutputSize = $('#te-file-output-size');
  const fileStatus = $('#te-file-status');
  const filePreviewWrap = $('#te-file-preview-wrap');
  const filePreviewImg = $('#te-file-preview');
  const filePreviewName = $('#te-file-preview-name');
  const filePreviewMeta = $('#te-file-preview-meta');

  let loadedFile = null; // { name, size, mimeType, base64, previewUrl }
  let fileOutputFull = '';

  const revokeFilePreview = () => {
    if (loadedFile?.previewUrl) {
      URL.revokeObjectURL(loadedFile.previewUrl);
      loadedFile.previewUrl = null;
    }
    filePreviewImg.removeAttribute('src');
    filePreviewWrap.hidden = true;
  };

  const renderFileOutput = () => {
    if (!loadedFile) {
      fileOutputFull = '';
      fileOutput.value = '';
      fileOutputSize.textContent = '0 chars';
      fileCopy.disabled = true;
      fileDownloadTxt.disabled = true;
      return;
    }
    const fmt = fileFormat.value;
    fileOutputFull = formatFileOutput(fmt, loadedFile.base64, loadedFile.mimeType, loadedFile.name);
    const totalChars = fileOutputFull.length;
    fileOutputSize.textContent = `${totalChars.toLocaleString()} char${totalChars === 1 ? '' : 's'}`;
    fileCopy.disabled = false;
    fileDownloadTxt.disabled = false;

    if (totalChars > MAX_TEXTAREA_CHARS) {
      fileOutput.value = `${fileOutputFull.slice(0, PREVIEW_TEXTAREA_CHARS)}\n\n… [Preview truncated for browser responsiveness — Copy output and Download .txt include all ${totalChars.toLocaleString()} characters.]`;
      lu.setStatus(
        fileStatus,
        `Encoded ${loadedFile.name} (${lu.formatBytes(loadedFile.size)}, ${loadedFile.mimeType}). Preview truncated; Copy and Download .txt contain the complete output.`,
        'ok',
      );
    } else {
      fileOutput.value = fileOutputFull;
      const note = fmt === 'img' && !PREVIEWABLE_IMAGE_MIMES.has(loadedFile.mimeType)
        ? ` Note: ${loadedFile.mimeType} is not a standard image MIME type.`
        : '';
      lu.setStatus(
        fileStatus,
        `Encoded ${loadedFile.name} (${lu.formatBytes(loadedFile.size)}, ${loadedFile.mimeType}).${note}`,
        note ? 'warn' : 'ok',
      );
    }
  };

  const clearFileToBase64 = () => {
    revokeFilePreview();
    loadedFile = null;
    const strip = $('.dropzone-file', fileDrop);
    if (strip) strip.hidden = true;
    renderFileOutput();
    lu.setStatus(fileStatus, '');
  };

  lu.bindDropzone(fileDrop, fileInput, async ([file]) => {
    if (!file) return;
    if (file.size > MAX_FILE_BYTES) {
      revokeFilePreview();
      loadedFile = null;
      renderFileOutput();
      lu.setStatus(
        fileStatus,
        `${file.name} is ${lu.formatBytes(file.size)}; the limit is ${lu.formatBytes(MAX_FILE_BYTES)} so your browser stays responsive.`,
        'error',
      );
      return;
    }
    try {
      lu.setStatus(fileStatus, `Encoding ${file.name}…`, 'info');
      const bytes = await lu.readFile(file, MAX_FILE_BYTES);
      const detected = detectMIME(bytes);
      const mimeType = file.type && isValidMIME(file.type.toLowerCase()) ? file.type.toLowerCase() : detected.mimeType;
      const b64 = base64FromBytes(bytes);

      revokeFilePreview();
      let previewUrl = null;
      if (PREVIEWABLE_IMAGE_MIMES.has(mimeType)) {
        previewUrl = URL.createObjectURL(new Blob([bytes], { type: mimeType }));
        filePreviewName.textContent = file.name;
        filePreviewMeta.textContent = `${mimeType} · ${lu.formatBytes(bytes.length)}`;
        filePreviewImg.onload = () => {
          if (filePreviewImg.naturalWidth && filePreviewImg.naturalHeight) {
            filePreviewMeta.textContent = `${mimeType} · ${lu.formatBytes(bytes.length)} · ${filePreviewImg.naturalWidth} × ${filePreviewImg.naturalHeight} px`;
          }
        };
        filePreviewImg.src = previewUrl;
        filePreviewWrap.hidden = false;
      }

      loadedFile = { name: file.name, size: bytes.length, mimeType, base64: b64, previewUrl };
      renderFileOutput();
    } catch (err) {
      revokeFilePreview();
      loadedFile = null;
      renderFileOutput();
      lu.setStatus(fileStatus, lu.errorText(err), 'error');
    }
  });

  fileFormat.addEventListener('change', renderFileOutput);
  fileCopy.addEventListener('click', () => {
    if (fileOutputFull) lu.copyText(fileOutputFull, fileCopy);
  });
  fileDownloadTxt.addEventListener('click', () => {
    if (!loadedFile || !fileOutputFull) return;
    const suffix = fileFormat.value === 'datauri' ? 'datauri' : fileFormat.value;
    lu.triggerDownload(`${loadedFile.name}.${suffix}.txt`, fileOutputFull, 'text/plain;charset=utf-8');
  });
  fileClear.addEventListener('click', clearFileToBase64);

  // Base64 / Data URI → File
  const b64Input = $('#te-b64file-input');
  const b64Size = $('#te-b64file-size');
  const b64Meta = $('#te-b64file-meta');
  const b64Mime = $('#te-b64file-mime');
  const b64Source = $('#te-b64file-source');
  const b64Bytes = $('#te-b64file-bytes');
  const b64PreviewWrap = $('#te-b64file-preview-wrap');
  const b64PreviewImg = $('#te-b64file-preview');
  const b64PreviewMeta = $('#te-b64file-preview-meta');
  const b64Name = $('#te-b64file-name');
  const b64Download = $('#te-b64file-download');
  const b64Clear = $('#te-b64file-clear');
  const b64Status = $('#te-b64file-status');

  let decodedFile = null;
  let decodedPreviewUrl = null;
  let userEditedFilename = false;

  const revokeDecodedPreview = () => {
    if (decodedPreviewUrl) {
      URL.revokeObjectURL(decodedPreviewUrl);
      decodedPreviewUrl = null;
    }
    b64PreviewImg.removeAttribute('src');
    b64PreviewWrap.hidden = true;
  };

  const resetDecodedState = () => {
    revokeDecodedPreview();
    decodedFile = null;
    b64Meta.hidden = true;
    b64Download.disabled = true;
  };

  const inspectBase64File = () => {
    const raw = b64Input.value;
    b64Size.textContent = `${raw.length.toLocaleString()} char${raw.length === 1 ? '' : 's'}`;
    if (!raw.trim()) {
      resetDecodedState();
      if (!userEditedFilename) b64Name.value = '';
      lu.setStatus(b64Status, '');
      return;
    }
    try {
      const res = decodeDataInput(raw);
      decodedFile = res;
      b64Mime.textContent = res.mimeType;
      b64Source.textContent = res.mimeSource === 'data-uri' ? 'Data URI header' : 'Magic bytes';
      b64Bytes.textContent = `${lu.formatBytes(res.data.length)} (${res.data.length.toLocaleString()} B)`;
      b64Meta.hidden = false;
      b64Download.disabled = false;

      if (!userEditedFilename || !b64Name.value.trim()) {
        b64Name.value = `decoded${res.extension}`;
        userEditedFilename = false;
      }

      revokeDecodedPreview();
      if (PREVIEWABLE_IMAGE_MIMES.has(res.mimeType)) {
        decodedPreviewUrl = URL.createObjectURL(new Blob([res.data], { type: res.mimeType }));
        b64PreviewMeta.textContent = `${res.mimeType} · ${lu.formatBytes(res.data.length)}`;
        b64PreviewImg.onload = () => {
          if (b64PreviewImg.naturalWidth && b64PreviewImg.naturalHeight) {
            b64PreviewMeta.textContent = `${res.mimeType} · ${lu.formatBytes(res.data.length)} · ${b64PreviewImg.naturalWidth} × ${b64PreviewImg.naturalHeight} px`;
          }
        };
        b64PreviewImg.src = decodedPreviewUrl;
        b64PreviewWrap.hidden = false;
      }

      lu.setStatus(b64Status, `Ready to download ${b64Name.value} (${lu.formatBytes(res.data.length)}).`, 'ok');
    } catch (err) {
      resetDecodedState();
      lu.setStatus(b64Status, lu.errorText(err), 'error');
    }
  };

  let decodeTimer = null;
  b64Input.addEventListener('input', () => {
    clearTimeout(decodeTimer);
    if (b64Input.value.length <= 65_536) {
      inspectBase64File();
    } else {
      decodeTimer = setTimeout(inspectBase64File, 120);
    }
  });
  b64Name.addEventListener('input', () => {
    userEditedFilename = b64Name.value.trim() !== '';
  });
  b64Download.addEventListener('click', () => {
    if (!decodedFile) return;
    const filename = b64Name.value.trim() || `decoded${decodedFile.extension}`;
    lu.triggerDownload(filename, decodedFile.data, decodedFile.mimeType);
    lu.setStatus(b64Status, `Downloaded ${filename} (${lu.formatBytes(decodedFile.data.length)}).`, 'ok');
  });
  b64Clear.addEventListener('click', () => {
    b64Input.value = '';
    b64Name.value = '';
    userEditedFilename = false;
    inspectBase64File();
    b64Input.focus();
  });

  // --- Tab 3: HTML Entity Reference -----------------------------------------
  const entitySearch = $('#te-entity-search');
  const entitySearchClear = $('#te-entity-search-clear');
  const entityTally = $('#te-entity-tally');
  const entityCats = $('#te-entity-cats');
  const entityTableWrap = $('#te-entity-table-wrap');
  const entityBody = $('#te-entity-body');
  const entityEmpty = $('#te-entity-empty');
  const entityStatus = $('#te-entity-status');

  let activeCategory = 'all';
  let entitiesRendered = false;

  const wireCopyChip = (btn, text) => {
    btn.addEventListener('click', () => lu.copyText(text, btn));
    return btn;
  };

  const renderEntities = () => {
    if (!entityRef) return;
    const query = entitySearch.value.trim().toLowerCase();
    entitySearchClear.hidden = query === '';

    const matched = entityRef.filter((item) => {
      if (activeCategory !== 'all' && item.category !== activeCategory) return false;
      if (query && !item.search.includes(query)) return false;
      return true;
    });

    entityTally.textContent = `${matched.length} of ${entityRef.length} entities`;
    entityTableWrap.hidden = matched.length === 0;
    entityEmpty.hidden = matched.length !== 0;

    const rows = matched.map((item) => el('tr', {},
      el('td', { class: 'te-entity-glyph-cell' },
        wireCopyChip(el('button', { type: 'button', class: 'btn btn-quiet te-glyph-btn', 'aria-label': `Copy character: ${item.glyph}`, text: item.glyph }), item.glyph),
      ),
      el('td', {},
        wireCopyChip(el('button', { type: 'button', class: 'btn btn-quiet te-copy-chip mono', 'aria-label': `Copy named entity: ${item.named}`, text: item.named }), item.named),
      ),
      el('td', {},
        wireCopyChip(el('button', { type: 'button', class: 'btn btn-quiet te-copy-chip mono', 'aria-label': `Copy decimal entity: ${item.dec}`, text: item.dec }), item.dec),
      ),
      el('td', {},
        wireCopyChip(el('button', { type: 'button', class: 'btn btn-quiet te-copy-chip mono', 'aria-label': `Copy hex entity: ${item.hex}`, text: item.hex }), item.hex),
      ),
      el('td', { text: item.description }),
    ));
    entityBody.replaceChildren(...rows);
    entitiesRendered = true;
  };

  const ensureEntityRefLoaded = async () => {
    if (entityRef) {
      if (!entitiesRendered) renderEntities();
      return;
    }
    try {
      entityTally.textContent = 'Loading…';
      await loadEntityRef(lu.data('entity-ref.json'));
      renderEntities();
      lu.setStatus(entityStatus, '');
    } catch (err) {
      entityTally.textContent = '';
      lu.setStatus(entityStatus, lu.errorText(err), 'error');
    }
  };

  entitySearch.addEventListener('input', renderEntities);
  entitySearchClear.addEventListener('click', () => {
    entitySearch.value = '';
    renderEntities();
    entitySearch.focus();
  });

  for (const btn of $$('[data-entity-cat]', entityCats)) {
    btn.addEventListener('click', () => {
      activeCategory = btn.dataset.entityCat;
      for (const other of $$('[data-entity-cat]', entityCats)) {
        other.setAttribute('aria-pressed', String(other === btn));
      }
      renderEntities();
    });
  }

  // --- Tabs wiring ----------------------------------------------------------
  lu.bindTabs($('.tab-group'), (panel) => {
    if (panel?.id === 'te-tab-entities') ensureEntityRefLoaded();
  });
}

export const mcp = {
  encode: ({ mode, text = '', base64url_padding = false, html_style = '' } = {}) => {
    if (!mode || !String(mode).trim()) throw new Error('mode is required');
    return { mode, output: encode(mode, text, { base64urlPadding: Boolean(base64url_padding), htmlStyle: html_style }), modes: MODES };
  },
  decode: ({ mode, text = '' } = {}) => {
    if (!mode || !String(mode).trim()) throw new Error('mode is required');
    return { mode, output: decode(mode, text) };
  },
  detect_mime: ({ input_base64 = '' } = {}) => {
    if (!input_base64) throw new Error('input_base64 is required in browser mode');
    const decoded = decodeDataInput(input_base64);
    const detected = detectMIME(decoded.bytes);
    return { mime: detected.mimeType ?? detected.mime ?? detected[0], extension: detected.ext ?? detected.extension ?? detected[1], bytes: decoded.bytes.length };
  },
};
