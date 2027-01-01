// JWT Inspector & Signer.
//
// This is the browser twin of the Go package pkg/tools/jwttool: the same way
// of cleaning pasted text, the same errors for the same malformed tokens, the
// same pretty-printed JSON and the same status for the time claims. Signatures
// are made and checked with the browser's own Web Crypto, so no key, secret or
// token is ever sent anywhere.

const subtle = globalThis.crypto?.subtle;
const encoder = new TextEncoder();
// The byte order mark is kept, so that a header or payload that starts with
// one is refused as the invalid JSON it is, as the Go engine refuses it.
const decoder = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });

function fail(message) {
  throw new Error(message);
}

// --- Text and Base64URL -------------------------------------------------------

const WHITESPACE = ' \t\n\r\f\v\u00a0';
const SPACE = '[ \\t\\n\\r\\f\\v\\u00a0]';
const PREFIX = new RegExp(`^(?:authorization${SPACE}*:${SPACE}*)?(?:bearer${SPACE}+)?`, 'i');
const ALL_SPACE = new RegExp(`${SPACE}+`, 'g');

function trimSet(text, set) {
  let start = 0;
  let end = text.length;
  while (start < end && set.includes(text[start])) start++;
  while (end > start && set.includes(text[end - 1])) end--;
  return text.slice(start, end);
}

// cleanToken turns pasted text into a bare token: it drops surrounding
// quotes, an optional "Authorization:" and "Bearer " prefix, and every white
// space, so that a token wrapped over several lines still reads.
export function cleanToken(text) {
  let cleaned = trimSet(text, WHITESPACE);
  cleaned = trimSet(cleaned, '"\'');
  cleaned = trimSet(cleaned, WHITESPACE);
  cleaned = cleaned.replace(PREFIX, '').replace(ALL_SPACE, '');
  return trimSet(cleaned, '"\'');
}

export function encodeSegment(bytes) {
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '');
}

function decodeSegment(name, segment) {
  if (!/^[A-Za-z0-9_-]*$/.test(segment)) {
    if (/[+/]/.test(segment)) fail(`the ${name} uses + or /, the standard Base64 alphabet; a JWT uses Base64URL (- and _)`);
    if (segment.includes('=')) fail(`the ${name} has = padding, which a JWT leaves out`);
    fail(`the ${name} holds characters that are not Base64URL`);
  }
  if (segment.length % 4 === 1) fail(`the ${name} is not valid Base64URL (it has an impossible length)`);
  const binary = atob(segment.replaceAll('-', '+').replaceAll('_', '/'));
  return Uint8Array.from(binary, (char) => char.charCodeAt(0));
}

// parseSecret reads an HMAC secret: the UTF-8 bytes of text, or, with
// base64url, the bytes it encodes.
export function parseSecret(text, base64url) {
  if (!base64url) return encoder.encode(text);
  const cleaned = cleanToken(text).replace(/=+$/, '').replaceAll('+', '-').replaceAll('/', '_');
  try {
    return decodeSegment('secret', cleaned);
  } catch {
    return fail('the secret is not valid Base64URL');
  }
}

// --- JSON ---------------------------------------------------------------------

// formatJSON re-writes valid JSON text with two-space indentation, or with no
// white space at all, keeping every key, number and string exactly as written.
// JSON.stringify would reorder keys such as "1" and round long numbers.
export function formatJSON(text, pretty) {
  const step = pretty ? '  ' : '';
  const line = (depth) => (pretty ? `\n${step.repeat(depth)}` : '');
  let out = '';
  let depth = 0;
  let i = 0;
  while (i < text.length) {
    const char = text[i];
    if (' \t\n\r'.includes(char)) {
      i++;
    } else if (char === '"') {
      let end = i + 1;
      while (text[end] !== '"') end += text[end] === '\\' ? 2 : 1;
      out += text.slice(i, end + 1);
      i = end + 1;
    } else if (char === '{' || char === '[') {
      let next = i + 1;
      while (' \t\n\r'.includes(text[next])) next++;
      if (text[next] === (char === '{' ? '}' : ']')) {
        out += char + text[next];
        i = next + 1;
      } else {
        depth++;
        out += char + line(depth);
        i++;
      }
    } else if (char === '}' || char === ']') {
      depth--;
      out += line(depth) + char;
      i++;
    } else if (char === ',') {
      out += ',' + line(depth);
      i++;
    } else if (char === ':') {
      out += pretty ? ': ' : ':';
      i++;
    } else {
      let end = i;
      while (end < text.length && !' \t\n\r,:]}{["'.includes(text[end])) end++;
      out += text.slice(i, end);
      i = end;
    }
  }
  return out;
}

export const prettyJSON = (text) => formatJSON(text, true);
export const compactJSON = (text) => formatJSON(text, false);

// decodeObject checks that data is UTF-8 holding one JSON object, and
// returns the text and the parsed object.
function decodeObject(name, data) {
  let text;
  try {
    text = typeof data === 'string' ? data : decoder.decode(data);
  } catch {
    return fail(`the ${name} is not valid UTF-8 text`);
  }
  let value;
  try {
    value = JSON.parse(text);
  } catch {
    return fail(`the ${name} is not valid JSON`);
  }
  if (value === null || typeof value !== 'object' || Array.isArray(value)) fail(`the ${name} is JSON, but not a JSON object`);
  return { text, value };
}

// --- Tokens -------------------------------------------------------------------

// parseToken reads a token, accepting what people paste and refusing whatever
// is not a signed JWT, with a message that says why. Nothing is verified.
export function parseToken(text) {
  const cleaned = cleanToken(text);
  if (cleaned === '') fail('paste a token to inspect it');
  const parts = cleaned.split('.');
  if (parts.length === 5) fail('this token has five parts: it is an encrypted token (JWE), and only signed tokens can be inspected');
  if (parts.length !== 3) fail(`a JWT has three parts separated by dots (header.payload.signature); this has ${parts.length}`);
  const [header, payload, signature] = parts;
  if (header === '' || payload === '') fail('the header and the payload may not be empty');

  const headerBytes = decodeSegment('header', header);
  const payloadBytes = decodeSegment('payload', payload);
  const signatureBytes = decodeSegment('signature', signature);
  const decodedHeader = decodeObject('header', headerBytes);
  const decodedPayload = decodeObject('payload', payloadBytes);
  const { alg } = decodedHeader.value;
  return {
    header,
    payload,
    signature,
    headerJSON: decodedHeader.text,
    payloadJSON: decodedPayload.text,
    headerObject: decodedHeader.value,
    payloadObject: decodedPayload.value,
    signatureBytes,
    algorithm: typeof alg === 'string' ? alg : '',
    critical: Object.hasOwn(decodedHeader.value, 'crit'),
    signingInput: `${header}.${payload}`,
  };
}

// --- Claims -------------------------------------------------------------------

export const REGISTERED = [
  ['iss', 'Issuer: who created and signed the token'],
  ['sub', 'Subject: who the token is about'],
  ['aud', 'Audience: who the token is meant for'],
  ['exp', 'Expiration time: the token is not valid from this moment on'],
  ['nbf', 'Not before: the token is not valid until this moment'],
  ['iat', 'Issued at: when the token was created'],
  ['jti', 'JWT ID: a unique identifier of this token'],
];

// The range of dates every reader of NumericDate can show: the years 1 to 9999.
const MIN_DATE = -62135596800;
const MAX_DATE = 253402300799;

export function formatUTC(seconds) {
  return `${new Date(Math.floor(seconds) * 1000).toISOString().slice(0, 19).replace('T', ' ')} UTC`;
}

// formatLocal writes a date in the time zone of the reader.
export function formatLocal(seconds) {
  return new Date(Math.floor(seconds) * 1000).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'long' });
}

const UNITS = [['d', 86400], ['h', 3600], ['m', 60], ['s', 1]];

// formatSpan writes a length of time with its two largest units, leaving out a
// unit that is zero: "3d 4h", "2h 14m", "45s", "3d".
export function formatSpan(seconds) {
  const total = Math.floor(Math.abs(seconds));
  for (let i = 0; i < UNITS.length; i++) {
    const [name, size] = UNITS[i];
    if (total < size && i < UNITS.length - 1) continue;
    let text = `${Math.floor(total / size)}${name}`;
    if (i < UNITS.length - 1) {
      const rest = Math.floor((total % size) / UNITS[i + 1][1]);
      if (rest > 0) text += ` ${rest}${UNITS[i + 1][0]}`;
    }
    return text;
  }
  return '0s';
}

export function formatRelative(delta) {
  return delta >= 0 ? `in ${formatSpan(delta)}` : `${formatSpan(delta)} ago`;
}

// children lists the members of a JSON object, or the items of a JSON array,
// as { key, raw }, where raw is the text of the value exactly as written, so
// that a claim can be shown with the number it was written with.
function children(text) {
  const found = [];
  let isObject = false;
  let depth = 0;
  let key = null;
  let start = -1;
  let keyPending = false;
  const push = (end) => {
    const raw = start < 0 ? '' : text.slice(start, end).trim();
    if (raw !== '') found.push({ key, raw });
    start = -1;
  };
  for (let i = 0; i < text.length; i++) {
    const char = text[i];
    if (char === '"') {
      let end = i + 1;
      while (text[end] !== '"') end += text[end] === '\\' ? 2 : 1;
      if (depth === 1 && keyPending) {
        key = JSON.parse(text.slice(i, end + 1));
        keyPending = false;
      }
      i = end;
    } else if (char === '{' || char === '[') {
      depth++;
      if (depth === 1) {
        isObject = char === '{';
        keyPending = isObject;
        start = isObject ? -1 : i + 1;
      }
    } else if (char === '}' || char === ']') {
      depth--;
      if (depth === 0) push(i);
    } else if (depth === 1 && char === ',') {
      push(i);
      keyPending = isObject;
      start = isObject ? -1 : i + 1;
    } else if (depth === 1 && char === ':') {
      start = i + 1;
    }
  }
  return found;
}

// valueText shows a claim for reading: strings as they are, arrays of
// strings joined by commas, everything else as compact JSON.
function valueText(raw) {
  if (raw.startsWith('"')) return JSON.parse(raw);
  if (raw.startsWith('[')) {
    const items = children(raw);
    if (items.length > 0) return items.map((item) => valueText(item.raw)).join(', ');
  }
  return compactJSON(raw);
}

const isDate = (value) => typeof value === 'number' && Number.isFinite(value) && value >= MIN_DATE && value <= MAX_DATE;

// analyze explains the registered claims of a payload and, from exp and nbf,
// says whether the token is valid at nowMs.
export function analyze(payloadText, nowMs) {
  let object = null;
  try {
    object = JSON.parse(payloadText);
  } catch {
    // Reported below, like a payload that is not an object.
  }
  if (object === null || typeof object !== 'object' || Array.isArray(object)) {
    return { claims: [], status: { kind: 'invalid', text: 'The payload is not a JSON object' } };
  }
  const now = nowMs / 1000;
  const texts = new Map(children(payloadText).map(({ key, raw }) => [key, raw]));
  const claims = [];
  const dates = {};
  let invalid = '';
  for (const [name, meaning] of REGISTERED) {
    if (!Object.hasOwn(object, name)) continue;
    const value = object[name];
    const claim = { name, meaning, value: valueText(texts.get(name)), utc: '', relative: '', problem: '', seconds: null };
    if (name === 'exp' || name === 'nbf' || name === 'iat') {
      if (isDate(value)) {
        dates[name] = value;
        claim.seconds = value;
        claim.utc = formatUTC(value);
        claim.relative = formatRelative(value - now);
      } else {
        claim.problem = 'not a valid date: expected seconds since 1970';
        if (name !== 'iat' && invalid === '') invalid = name;
      }
    }
    claims.push(claim);
  }
  return { claims, status: statusOf(dates, invalid, now) };
}

function statusOf({ exp, nbf }, invalid, now) {
  if (invalid) return { kind: 'invalid', text: `Cannot tell: ${invalid} is not a valid date` };
  if (nbf !== undefined && nbf > now) return { kind: 'not-yet-valid', text: `Not yet valid · starts ${formatRelative(nbf - now)}` };
  if (exp !== undefined && exp <= now) return { kind: 'expired', text: `Expired ${formatSpan(now - exp)} ago` };
  if (exp !== undefined) return { kind: 'valid', text: `Valid · expires ${formatRelative(exp - now)}` };
  return { kind: 'no-expiry', text: 'No expiry: the token has no exp claim' };
}

// --- Algorithms and keys ------------------------------------------------------

const SHA = { 256: 'SHA-256', 384: 'SHA-384', 512: 'SHA-512' };
const CURVES = { ES256: ['P-256', 32], ES384: ['P-384', 48], ES512: ['P-521', 66] };

// ALGORITHMS maps every supported alg to what Web Crypto needs for it.
export const ALGORITHMS = {};
for (const bits of [256, 384, 512]) {
  ALGORITHMS[`HS${bits}`] = { kind: 'hmac', hash: SHA[bits], bytes: bits / 8, import: { name: 'HMAC', hash: SHA[bits] }, use: { name: 'HMAC' } };
  ALGORITHMS[`RS${bits}`] = { kind: 'rsa', hash: SHA[bits], import: { name: 'RSASSA-PKCS1-v1_5', hash: SHA[bits] }, use: { name: 'RSASSA-PKCS1-v1_5' } };
  ALGORITHMS[`PS${bits}`] = { kind: 'rsa', hash: SHA[bits], import: { name: 'RSA-PSS', hash: SHA[bits] }, use: { name: 'RSA-PSS', saltLength: bits / 8 } };
  const [curve, size] = CURVES[`ES${bits}`];
  ALGORITHMS[`ES${bits}`] = { kind: 'ec', hash: SHA[bits], curve, size, import: { name: 'ECDSA', namedCurve: curve }, use: { name: 'ECDSA', hash: SHA[bits] } };
}
ALGORITHMS.EdDSA = { kind: 'okp', import: { name: 'Ed25519' }, use: { name: 'Ed25519' } };

const NEEDS = {
  hmac: 'a secret',
  rsa: 'an RSA key',
  ec: (spec) => `an EC key on curve ${spec.curve}`,
  okp: 'an Ed25519 key',
};

function needs(alg) {
  const need = NEEDS[ALGORITHMS[alg].kind];
  return `the key does not suit the algorithm: ${alg} needs ${typeof need === 'function' ? need(ALGORITHMS[alg]) : need}`;
}

function specFor(alg) {
  if (alg.toLowerCase() === 'none') fail('the token is unsigned (alg is none), so there is nothing to verify');
  if (alg === '') fail('the header has no alg, so the algorithm is unknown');
  if (!Object.hasOwn(ALGORITHMS, alg)) fail(`unsupported algorithm: ${JSON.stringify(alg)}`);
  return ALGORITHMS[alg];
}

// keyKind says what a token of this algorithm is checked with: a "secret",
// a "public" key, or nothing for an unsigned or unknown algorithm.
export function keyKind(alg) {
  if (!Object.hasOwn(ALGORITHMS, alg)) return null;
  return ALGORITHMS[alg].kind === 'hmac' ? 'secret' : 'public';
}

// --- PEM and DER --------------------------------------------------------------

const PEM_BLOCK = /-----BEGIN ([A-Z0-9 ]+)-----([\s\S]*?)-----END \1-----/;

function parsePem(text) {
  const match = PEM_BLOCK.exec(text);
  if (!match) return null;
  try {
    return { label: match[1], der: Uint8Array.from(atob(match[2].replace(/\s+/g, '')), (char) => char.charCodeAt(0)) };
  } catch {
    return { label: match[1], der: null };
  }
}

export function toPem(label, bytes) {
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return `-----BEGIN ${label}-----\n${btoa(binary).replace(/(.{64})/g, '$1\n').replace(/\n$/, '')}\n-----END ${label}-----\n`;
}

function derLength(length) {
  if (length < 0x80) return [length];
  const bytes = [];
  for (let rest = length; rest > 0; rest = Math.floor(rest / 256)) bytes.unshift(rest % 256);
  return [0x80 | bytes.length, ...bytes];
}

const der = (tag, ...parts) => {
  const body = parts.flatMap((part) => Array.from(part));
  return [tag, ...derLength(body.length), ...body];
};

// The AlgorithmIdentifier of rsaEncryption: SEQUENCE { OID 1.2.840.113549.1.1.1, NULL }.
const RSA_ALGORITHM = [0x30, 0x0d, 0x06, 0x09, 0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x01, 0x01, 0x05, 0x00];

// A PKCS #1 key is the inside of what Web Crypto reads: wrap it.
const publicFromPkcs1 = (bytes) => Uint8Array.from(der(0x30, RSA_ALGORITHM, der(0x03, [0], bytes)));
const privateFromPkcs1 = (bytes) => Uint8Array.from(der(0x30, [0x02, 0x01, 0x00], RSA_ALGORITHM, der(0x04, bytes)));

// --- JWK ----------------------------------------------------------------------

// selectJWK reads one key from JWK JSON, or from a JWK Set: the one the kid
// names, or the only one there is.
function selectJWK(text, kid) {
  let value;
  try {
    value = JSON.parse(text);
  } catch {
    return fail('the key is not valid JSON');
  }
  if (value === null || typeof value !== 'object') fail('the JSON is not a key: it has no "kty"');
  if (!Array.isArray(value.keys)) {
    if (typeof value.kty !== 'string' || value.kty === '') fail('the JSON is not a key: it has no "kty"');
    return value;
  }
  const keys = value.keys.filter((key) => key !== null && typeof key === 'object');
  const named = kid ? keys.find((key) => key.kid === kid) : undefined;
  if (named) return named;
  if (keys.length === 1 && (!kid || !keys[0].kid)) return keys[0];
  if (kid) fail(`the key set has no key with kid ${JSON.stringify(kid)}`);
  if (keys.length === 0) fail('the key set is empty');
  return fail(`the key set has ${keys.length} keys and the token names none by kid`);
}

const pick = (source, names) => Object.fromEntries(names.filter((name) => typeof source[name] === 'string').map((name) => [name, source[name]]));

// jwkFor keeps the members Web Crypto needs of a key, for the public or the
// private half, and checks that the key type is the algorithm's.
function jwkFor(spec, alg, key, isPrivate) {
  const wrong = () => fail(needs(alg));
  switch (key.kty) {
    case 'oct':
      return fail(isPrivate ? 'a symmetric (oct) key is a secret, not a private key' : 'a symmetric (oct) key is a secret, not a public key');
    case 'RSA':
      if (spec.kind !== 'rsa') wrong();
      return { kty: 'RSA', ...pick(key, isPrivate ? ['n', 'e', 'd', 'p', 'q', 'dp', 'dq', 'qi'] : ['n', 'e']) };
    case 'EC':
      if (spec.kind !== 'ec') wrong();
      if (key.crv !== spec.curve) fail(`the key is on curve ${key.crv}, but ${alg} needs ${spec.curve}`);
      return { kty: 'EC', ...pick(key, isPrivate ? ['crv', 'x', 'y', 'd'] : ['crv', 'x', 'y']) };
    case 'OKP':
      if (spec.kind !== 'okp') wrong();
      if (key.crv !== 'Ed25519') fail(`unsupported curve ${JSON.stringify(key.crv)} (only Ed25519)`);
      return { kty: 'OKP', ...pick(key, isPrivate ? ['crv', 'x', 'd'] : ['crv', 'x']) };
    default:
      return fail(`unsupported key type ${JSON.stringify(key.kty)}`);
  }
}

async function importKey(alg, spec, format, data, usage) {
  try {
    return await subtle.importKey(format, data, spec.import, false, [usage]);
  } catch (err) {
    if (err?.name === 'NotSupportedError') fail(`this browser cannot use ${alg} keys`);
    return fail(needs(alg));
  }
}

async function importPublic(alg, spec, text, kid) {
  const trimmed = text.trim();
  if (trimmed.startsWith('{')) {
    const key = selectJWK(trimmed, kid);
    return importKey(alg, spec, 'jwk', jwkFor(spec, alg, key, false), 'verify');
  }
  const pem = parsePem(text);
  if (!pem) fail('the key is neither PEM (-----BEGIN PUBLIC KEY-----) nor a JWK');
  if (['PRIVATE KEY', 'RSA PRIVATE KEY', 'EC PRIVATE KEY'].includes(pem.label)) fail('this is a private key; paste the public key to verify with');
  if (pem.label === 'PUBLIC KEY' && pem.der) return importKey(alg, spec, 'spki', pem.der, 'verify');
  if (pem.label === 'RSA PUBLIC KEY' && pem.der) {
    if (spec.kind !== 'rsa') fail(needs(alg));
    return importKey(alg, spec, 'spki', publicFromPkcs1(pem.der), 'verify');
  }
  if (pem.label === 'PUBLIC KEY' || pem.label === 'RSA PUBLIC KEY') fail(`the ${pem.label} block is not a valid key`);
  return fail(`unsupported PEM block ${JSON.stringify(pem.label)}`);
}

async function importPrivate(alg, spec, text) {
  const trimmed = text.trim();
  if (trimmed.startsWith('{')) {
    const key = selectJWK(trimmed, '');
    if (key.kty === 'oct') fail(needs(alg));
    const jwk = jwkFor(spec, alg, key, true);
    if (typeof jwk.d !== 'string') fail('this key has no private part (d)');
    if (spec.kind === 'rsa' && !['p', 'q', 'dp', 'dq', 'qi'].every((name) => typeof jwk[name] === 'string')) {
      fail('the RSA key needs its primes (p, q, dp, dq and qi) to be used for signing');
    }
    return importKey(alg, spec, 'jwk', jwk, 'sign');
  }
  const pem = parsePem(text);
  if (!pem) fail('the key is neither PEM (-----BEGIN PRIVATE KEY-----) nor a JWK');
  if (['PUBLIC KEY', 'RSA PUBLIC KEY'].includes(pem.label)) fail('this is a public key; signing needs the private key');
  if (pem.label === 'PRIVATE KEY' && pem.der) return importKey(alg, spec, 'pkcs8', pem.der, 'sign');
  if (pem.label === 'RSA PRIVATE KEY' && pem.der) {
    if (spec.kind !== 'rsa') fail(needs(alg));
    return importKey(alg, spec, 'pkcs8', privateFromPkcs1(pem.der), 'sign');
  }
  if (pem.label === 'EC PRIVATE KEY') fail('an EC PRIVATE KEY (SEC 1) is not supported here; convert it to PKCS #8 (BEGIN PRIVATE KEY) or a JWK');
  if (pem.label === 'PRIVATE KEY' || pem.label === 'RSA PRIVATE KEY') fail(`the ${pem.label} block is not a valid key`);
  return fail(`unsupported PEM block ${JSON.stringify(pem.label)}`);
}

// --- Verifying ----------------------------------------------------------------

// verifyToken checks the signature of a parsed token. The key it needs depends
// on the algorithm of the header: input.secret (text, UTF-8 or, with
// input.base64url, Base64URL) for HS256, HS384 and HS512, and input.key (PEM
// or JWK text) for every other. The result is one of
//   { state: 'verified' }            the signature is valid,
//   { state: 'invalid' }             it is not,
//   { state: 'unverified' }          there is no key to check it with,
//   { state: 'none' }                the token is unsigned (alg none), which is
//                                    never accepted as valid,
//   { state: 'error', message }      the token or the key cannot be used.
export async function verifyToken(token, input = {}) {
  let spec;
  try {
    spec = specFor(token.algorithm);
  } catch (err) {
    if (token.algorithm.toLowerCase() === 'none') return { state: 'none', message: err.message };
    return { state: 'error', message: err.message };
  }
  if (token.critical) return { state: 'error', message: 'the header lists critical extensions (crit), which are not supported' };
  const data = encoder.encode(token.signingInput);
  const signature = token.signatureBytes;
  try {
    if (spec.kind === 'hmac') {
      const secret = parseSecret(input.secret ?? '', Boolean(input.base64url));
      if (secret.length === 0) return { state: 'unverified' };
      const key = await importKey(token.algorithm, spec, 'raw', secret, 'verify');
      return { state: await subtle.verify(spec.use, key, signature, data) ? 'verified' : 'invalid' };
    }
    if (!input.key || input.key.trim() === '') return { state: 'unverified' };
    const kid = typeof token.headerObject.kid === 'string' ? token.headerObject.kid : '';
    const key = await importPublic(token.algorithm, spec, input.key, kid);
    if (spec.kind === 'ec' && signature.length !== 2 * spec.size) return { state: 'invalid' };
    return { state: await subtle.verify(spec.use, key, signature, data) ? 'verified' : 'invalid' };
  } catch (err) {
    return { state: 'error', message: err.message };
  }
}

// --- Signing ------------------------------------------------------------------

// signToken writes a token. The alg of the header has to be alg, so that what
// is signed is what the header says. key is the secret text for HS256, HS384
// and HS512, and PEM (PKCS #8, PKCS #1) or JWK text for the others.
export async function signToken(alg, headerText, payloadText, key) {
  const spec = specFor(alg);
  const header = decodeObject('header', headerText);
  decodeObject('payload', payloadText);
  if (header.value.alg !== alg) fail(`the alg of the header must be ${JSON.stringify(alg)} to sign with ${alg}`);
  if (Object.hasOwn(header.value, 'crit')) fail('the header lists critical extensions (crit), which are not supported');
  const input = `${encodeSegment(encoder.encode(compactJSON(headerText)))}.${encodeSegment(encoder.encode(compactJSON(payloadText)))}`;
  const data = encoder.encode(input);
  let signing;
  if (spec.kind === 'hmac') {
    if (key === '') fail('enter a secret to sign with');
    signing = await importKey(alg, spec, 'raw', encoder.encode(key), 'sign');
  } else {
    signing = await importPrivate(alg, spec, key);
  }
  const signature = new Uint8Array(await subtle.sign(spec.use, signing, data));
  return `${input}.${encodeSegment(signature)}`;
}

// generateKeyPair makes an ephemeral key pair for alg, as PEM text: the
// private key as PKCS #8 and the public key as SubjectPublicKeyInfo.
export async function generateKeyPair(alg) {
  const spec = specFor(alg);
  let params;
  if (spec.kind === 'rsa') params = { ...spec.import, modulusLength: 2048, publicExponent: new Uint8Array([1, 0, 1]) };
  else if (spec.kind === 'ec' || spec.kind === 'okp') params = spec.import;
  else fail(`${alg} uses a shared secret, not a key pair`);
  let pair;
  try {
    pair = await subtle.generateKey(params, true, ['sign', 'verify']);
  } catch {
    return fail(`this browser cannot create ${alg} keys`);
  }
  const [pkcs8, spki] = await Promise.all([subtle.exportKey('pkcs8', pair.privateKey), subtle.exportKey('spki', pair.publicKey)]);
  return { privatePem: toPem('PRIVATE KEY', new Uint8Array(pkcs8)), publicPem: toPem('PUBLIC KEY', new Uint8Array(spki)) };
}

// randomSecret returns a random secret as long as the hash of an HS algorithm.
export function randomSecret(alg) {
  const spec = specFor(alg);
  if (spec.kind !== 'hmac') fail(`${alg} does not use a shared secret`);
  return encodeSegment(crypto.getRandomValues(new Uint8Array(spec.bytes)));
}

// --- The page -----------------------------------------------------------------

const SAMPLE_SECRET = 'libreutils-sample-secret';

const VERDICTS = {
  verified: ['ok', 'Signature verified'],
  invalid: ['error', 'Invalid signature'],
  unverified: ['info', 'Unverified — enter key'],
  none: ['warn', 'Warning: alg=none unsigned token'],
};
const EXPIRY_STATES = { valid: 'ok', expired: 'error', 'not-yet-valid': 'warn', 'no-expiry': 'info', invalid: 'warn' };

// KEY_HINTS tells what to enter for each kind of token.
const KEY_HINTS = {
  secret: (alg) => `${alg} is checked with the shared secret.`,
  public: (alg) => `${alg} is checked with the public key, as PEM (BEGIN PUBLIC KEY) or JWK.`,
};

export function init(lu) {
  const { $, el } = lu;

  // --- Inspect ---
  const tokenInput = $('#jwt-token');
  const segments = $('#jwt-segments');
  const result = $('#jwt-result');
  const status = $('#jwt-status');
  const verdict = $('#jwt-verdict');
  const expiry = $('#jwt-expiry');
  const secretGroup = $('#jwt-key-secret');
  const publicGroup = $('#jwt-key-public');
  const secretInput = $('#jwt-secret');
  const secretEncoded = $('#jwt-secret-encoded');
  const publicInput = $('#jwt-public');
  const keyHint = $('#jwt-key-hint');
  const keyStatus = $('#jwt-key-status');
  const claimsBody = $('#jwt-claims-body');
  const claimsEmpty = $('#jwt-claims-empty');

  let token = null;
  let ticking = null;
  let verifyRun = 0;
  const live = new Map();

  const setPill = (pill, state, text) => {
    pill.dataset.state = state;
    pill.textContent = text;
  };

  const renderSegments = () => {
    segments.replaceChildren(
      el('span', { class: 'jwt-part-header', text: token.header }),
      el('span', { class: 'jwt-dot', text: '.' }),
      el('span', { class: 'jwt-part-payload', text: token.payload }),
      el('span', { class: 'jwt-dot', text: '.' }),
      el('span', { class: 'jwt-part-signature', text: token.signature }),
    );
    segments.hidden = false;
  };

  // renderTime keeps the status and the relative times of the claims current.
  const renderTime = () => {
    if (!token) return;
    const analysis = analyze(token.payloadJSON, Date.now());
    setPill(expiry, EXPIRY_STATES[analysis.status.kind], analysis.status.text);
    for (const claim of analysis.claims) {
      if (claim.relative) live.get(claim.name).textContent = claim.relative;
    }
  };

  const renderClaims = () => {
    live.clear();
    const analysis = analyze(token.payloadJSON, Date.now());
    const rows = analysis.claims.map((claim) => {
      const value = el('td', { class: 'jwt-value' }, el('span', { class: 'mono', text: claim.value }));
      if (claim.utc) {
        const relative = el('span', { class: 'jwt-relative', text: claim.relative });
        live.set(claim.name, relative);
        value.append(
          el('div', { class: 'jwt-when', text: `Local: ${formatLocal(claim.seconds)}` }),
          el('div', { class: 'jwt-when', text: `UTC: ${claim.utc}` }),
          el('div', { class: 'jwt-when' }, relative),
        );
      }
      if (claim.problem) value.append(el('div', { class: 'jwt-when', text: `Problem: ${claim.problem}` }));
      return el('tr', {}, el('th', { scope: 'row', class: 'mono', text: claim.name }), value, el('td', { text: claim.meaning }));
    });
    claimsBody.replaceChildren(...rows);
    claimsEmpty.hidden = rows.length > 0;
    claimsBody.closest('.table-wrap').hidden = rows.length === 0;
  };

  const updateKeyFields = () => {
    const kind = token ? keyKind(token.algorithm) : null;
    secretGroup.hidden = kind !== 'secret';
    publicGroup.hidden = kind !== 'public';
    if (kind) keyHint.textContent = KEY_HINTS[kind](token.algorithm);
    else if (token && token.algorithm.toLowerCase() === 'none') keyHint.textContent = 'This token says it needs no signature, so there is no key to check. Never trust it.';
    else keyHint.textContent = token ? `${token.algorithm || 'This token'} cannot be verified here.` : '';
  };

  const verify = async () => {
    if (!token) return;
    const run = ++verifyRun;
    const outcome = await verifyToken(token, { secret: secretInput.value, base64url: secretEncoded.checked, key: publicInput.value });
    if (run !== verifyRun) return;
    if (outcome.state === 'error') {
      setPill(verdict, 'warn', 'Cannot verify');
      lu.setStatus(keyStatus, lu.errorText(outcome.message), 'error');
      return;
    }
    lu.setStatus(keyStatus);
    setPill(verdict, ...VERDICTS[outcome.state]);
  };

  const inspect = () => {
    verifyRun++;
    if (cleanToken(tokenInput.value) === '') {
      token = null;
      segments.hidden = true;
      result.hidden = true;
      clearInterval(ticking);
      lu.setStatus(status);
      return;
    }
    try {
      token = parseToken(tokenInput.value);
    } catch (err) {
      token = null;
      segments.hidden = true;
      result.hidden = true;
      clearInterval(ticking);
      lu.setStatus(status, lu.errorText(err), 'error');
      return;
    }
    lu.setStatus(status);
    renderSegments();
    $('#jwt-header-json').value = prettyJSON(token.headerJSON);
    $('#jwt-payload-json').value = prettyJSON(token.payloadJSON);
    renderClaims();
    renderTime();
    updateKeyFields();
    result.hidden = false;
    clearInterval(ticking);
    ticking = setInterval(renderTime, 1000);
    verify();
  };

  tokenInput.addEventListener('input', inspect);
  for (const control of [secretInput, publicInput]) control.addEventListener('input', verify);
  secretEncoded.addEventListener('change', verify);
  $('#jwt-clear').addEventListener('click', () => {
    tokenInput.value = '';
    inspect();
    tokenInput.focus();
  });
  $('#jwt-sample').addEventListener('click', async () => {
    const now = Math.floor(Date.now() / 1000);
    const header = '{"alg":"HS256","typ":"JWT"}';
    const payload = JSON.stringify({ iss: 'https://issuer.example', sub: '1234567890', aud: 'libreutils-sample', name: 'Jane Doe', iat: now, nbf: now, exp: now + 3600, jti: 'sample-token' });
    tokenInput.value = await signToken('HS256', header, payload, SAMPLE_SECRET);
    secretInput.value = SAMPLE_SECRET;
    secretEncoded.checked = false;
    inspect();
  });

  // --- Generate and sign ---
  const algSelect = $('#jwt-sign-alg');
  const headerInput = $('#jwt-sign-header');
  const payloadInput = $('#jwt-sign-payload');
  const signSecret = $('#jwt-sign-secret');
  const privateInput = $('#jwt-sign-private');
  const publicOutput = $('#jwt-sign-public');
  const output = $('#jwt-sign-output');
  const signStatus = $('#jwt-sign-status');
  const hmacGroup = $('#jwt-sign-hmac');
  const pairGroup = $('#jwt-sign-pair');
  let signRun = 0;
  let signed = '';

  const setAlg = (alg) => {
    const hmac = ALGORITHMS[alg].kind === 'hmac';
    hmacGroup.hidden = !hmac;
    pairGroup.hidden = hmac;
  };
  // A key suits every algorithm of its own shape: RSA keys the RS and PS
  // ones, a curve its ES one. Moving to another shape drops the key.
  const shape = (alg) => (ALGORITHMS[alg].kind === 'ec' ? ALGORITHMS[alg].curve : ALGORITHMS[alg].kind);
  let current = algSelect.value;

  const sign = async () => {
    const run = ++signRun;
    const alg = algSelect.value;
    try {
      const key = ALGORITHMS[alg].kind === 'hmac' ? signSecret.value : privateInput.value;
      if (ALGORITHMS[alg].kind !== 'hmac' && key.trim() === '') {
        output.value = '';
        signed = '';
        lu.setStatus(signStatus, 'Paste a private key, or generate a test key pair, to sign with.', 'info');
        return;
      }
      const token = await signToken(alg, headerInput.value, payloadInput.value, key);
      if (run !== signRun) return;
      output.value = token;
      signed = token;
      lu.setStatus(signStatus);
    } catch (err) {
      if (run !== signRun) return;
      output.value = '';
      signed = '';
      lu.setStatus(signStatus, lu.errorText(err), 'error');
    }
  };

  // The header names the algorithm, and the menu does too: change one and the
  // other follows.
  const syncHeader = () => {
    try {
      const header = JSON.parse(headerInput.value);
      header.alg = algSelect.value;
      headerInput.value = JSON.stringify(header, null, 2);
    } catch {
      // A header being typed is left alone; signing says what is wrong.
    }
  };
  algSelect.addEventListener('change', () => {
    setAlg(algSelect.value);
    if (shape(algSelect.value) !== shape(current)) {
      privateInput.value = '';
      publicOutput.value = '';
    }
    current = algSelect.value;
    syncHeader();
    sign();
  });
  headerInput.addEventListener('input', () => {
    try {
      const { alg } = JSON.parse(headerInput.value);
      if (typeof alg === 'string' && Object.hasOwn(ALGORITHMS, alg) && alg !== algSelect.value) {
        algSelect.value = alg;
        setAlg(alg);
      }
    } catch {
      // Not valid JSON yet.
    }
    sign();
  });
  for (const control of [payloadInput, signSecret, privateInput]) control.addEventListener('input', sign);

  // setClaim writes one member into the payload, keeping the rest as it is.
  const setClaim = (name, value) => {
    try {
      const payload = JSON.parse(payloadInput.value);
      if (payload === null || typeof payload !== 'object' || Array.isArray(payload)) throw new Error('not an object');
      payload[name] = value;
      payloadInput.value = JSON.stringify(payload, null, 2);
      lu.setStatus(signStatus);
    } catch {
      lu.setStatus(signStatus, 'The payload is not a JSON object, so it cannot be changed here.', 'error');
      return;
    }
    sign();
  };
  for (const button of lu.$$('[data-exp-preset]')) {
    button.addEventListener('click', () => setClaim('exp', Math.floor(Date.now() / 1000) + Number(button.dataset.expPreset)));
  }
  $('#jwt-sign-iat').addEventListener('click', () => setClaim('iat', Math.floor(Date.now() / 1000)));

  $('#jwt-sign-random').addEventListener('click', () => {
    signSecret.value = randomSecret(algSelect.value);
    sign();
  });
  $('#jwt-sign-keygen').addEventListener('click', () => lu.busy($('#jwt-sign-keygen'), async () => {
    try {
      const pair = await generateKeyPair(algSelect.value);
      privateInput.value = pair.privatePem;
      publicOutput.value = pair.publicPem;
      await sign();
    } catch (err) {
      lu.setStatus(signStatus, lu.errorText(err), 'error');
    }
  }));

  $('#jwt-sign-inspect').addEventListener('click', () => {
    if (!signed) {
      lu.setStatus(signStatus, 'There is no signed token yet: fix what is listed above first.', 'error');
      return;
    }
    tokenInput.value = signed;
    if (ALGORITHMS[algSelect.value].kind === 'hmac') {
      secretInput.value = signSecret.value;
      secretEncoded.checked = false;
    } else {
      publicInput.value = publicOutput.value;
    }
    $('#jwt-tab-inspect-tab').click();
    inspect();
  });

  lu.bindTabs($('.tab-group'));
  setAlg(algSelect.value);
  signSecret.value = randomSecret(algSelect.value);
  const issued = Math.floor(Date.now() / 1000);
  setClaim('iat', issued);
  setClaim('exp', issued + 3600);
}

export const mcp = {
  decode: ({ token } = {}) => {
    const tok = parseToken(token);
    return {
      algorithm: tok.algorithm, critical: tok.critical,
      header: prettyJSON(tok.headerText), payload: prettyJSON(tok.payloadText),
      analysis: analyze(tok.payloadText, Date.now()),
    };
  },
  verify: async ({ token, password = '', public_key = '', base64url_secret = false } = {}) => {
    const tok = parseToken(token);
    const res = await verifyToken(tok, { secret: password, key: public_key, base64url: Boolean(base64url_secret) });
    return { valid: res.state === 'verified', state: res.state, algorithm: tok.algorithm, ...(res.message ? { verify_error: res.message } : {}), analysis: analyze(tok.payloadText, Date.now()) };
  },
  sign: async ({ algorithm, payload, header = '', password = '', private_key = '' } = {}) => {
    const hdr = header && String(header).trim() ? header : JSON.stringify({ alg: algorithm, typ: 'JWT' });
    const key = String(algorithm || '').toUpperCase().startsWith('HS') ? password : private_key;
    const token = await signToken(algorithm, hdr, payload, key);
    return { token, algorithm };
  },
};
