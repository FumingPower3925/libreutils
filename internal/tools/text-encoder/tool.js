// Text Encoder / Decoder.
//
// This is the browser twin of the Go package pkg/tools/textencode. Both are
// held to the same cases in pkg/tools/textencode/testdata/vectors.json, so
// every rule here has a counterpart there. Decoding is strict on purpose:
// input that is not a well-formed encoding is an error, never a guess.

const utf8Encoder = new TextEncoder();
const utf8Decoder = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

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
  let binary = '';
  for (let i = 0; i < bytes.length; i += 0x8000) {
    binary += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
  }
  return btoa(binary);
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
  for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(digits.substr(i * 2, 2), 16);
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
  for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(bits.substr(i * 8, 8), 2);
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
      // A numeric reference, &#123; or &#x7B;. Anything shorter than "&#1;"
      // cannot be one.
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
          // 32-bit arithmetic that wraps around, as in the Go implementation.
          value = (Math.imul(value, hex ? 16 : 10) + digit) | 0;
          continue;
        }
        if (code !== 59) i--; // the reference ends here; a semicolon belongs to it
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

    // A named reference: letters and digits, then an optional semicolon.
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
      // Some references work without a semicolon, followed by anything:
      // "&notit;" is "¬it;". Try the longest such prefix first.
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

// --- The two operations -----------------------------------------------------

export const MODES = ['base64', 'base64url', 'url', 'urlComponent', 'html', 'unicode', 'hex', 'binary'];

export function encode(mode, text) {
  requireText(text);
  switch (mode) {
    case 'base64': return base64FromBytes(utf8Encoder.encode(text));
    case 'base64url': return base64FromBytes(utf8Encoder.encode(text)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
    case 'url': return encodeURI(text);
    case 'urlComponent': return encodeURIComponent(text);
    case 'html': return text.replace(/[&<>"']/g, (char) => HTML_ESCAPES[char]);
    case 'unicode': return escapeUnicode(text);
    case 'hex': return hexFromBytes(utf8Encoder.encode(text));
    case 'binary': return binaryFromBytes(utf8Encoder.encode(text));
    default: return fail(`Unsupported encoding mode "${mode}".`);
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
    default: return fail(`Unsupported encoding mode "${mode}".`);
  }
}

// measure describes a text by its length in characters and in UTF-8 bytes.
export function measure(text) {
  const chars = [...text].length;
  const bytes = new TextEncoder().encode(text).length;
  return `${chars} char${chars === 1 ? '' : 's'} · ${bytes} B`;
}

export function init(lu) {
  const { $ } = lu;
  const mode = $('#te-mode');
  const input = $('#te-input');
  const output = $('#te-output');
  const status = $('#te-status');
  const inputSize = $('#te-input-size');
  const outputSize = $('#te-output-size');
  const sizes = () => {
    inputSize.textContent = measure(input.value);
    outputSize.textContent = measure(output.value);
  };
  input.addEventListener('input', sizes);

  const run = async (operation, done) => {
    try {
      if (operation === decode && mode.value === 'html') await loadEntities(lu.data('entities.json'));
      output.value = operation(mode.value, input.value);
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
  });
  $('#te-clear').addEventListener('click', () => {
    input.value = '';
    output.value = '';
    lu.setStatus(status, '');
    sizes();
    input.focus();
  });
  sizes();
}
