// Encryption / Decryption.
//
// New data is written in the LUE1 format of pkg/tools/envelope by the
// browser's Web Crypto API. The Go WebAssembly module opens what earlier
// releases wrote, and does the work where Web Crypto is not available (pages
// that are not served over HTTPS).

export const MAGIC = 'LUE1';
export const VERSION = 1;
export const KDF_PBKDF2_SHA256 = 1;
export const ITERATIONS = 600_000;
export const MIN_ITERATIONS = 10_000;
export const MAX_ITERATIONS = 5_000_000;
export const SALT_SIZE = 16;
export const NONCE_SIZE = 12;
export const TAG_SIZE = 16;
export const HEADER_SIZE = 4 + 1 + 1 + 4 + SALT_SIZE + NONCE_SIZE;
export const MAX_FILE_BYTES = 256 * 1024 * 1024;

const SALT_AT = 10;
const NONCE_AT = SALT_AT + SALT_SIZE;
const encoder = new TextEncoder();

export function isEnvelope(bytes) {
  return bytes.length >= MAGIC.length && Array.from(MAGIC).every((char, i) => bytes[i] === char.charCodeAt(0));
}

// The count is checked before the browser is asked to derive anything: a
// forged header must not be able to keep the processor busy for hours, nor to
// reduce the key stretching to nothing.
function checkIterations(iterations) {
  if (!Number.isInteger(iterations) || iterations < MIN_ITERATIONS || iterations > MAX_ITERATIONS) {
    throw new Error(`invalid encrypted envelope: iteration count ${iterations} outside [${MIN_ITERATIONS}, ${MAX_ITERATIONS}]`);
  }
}

async function deriveKey(password, salt, iterations, usage) {
  checkIterations(iterations);
  const material = await crypto.subtle.importKey('raw', encoder.encode(password), 'PBKDF2', false, ['deriveKey']);
  return crypto.subtle.deriveKey({ name: 'PBKDF2', hash: 'SHA-256', salt, iterations }, material, { name: 'AES-GCM', length: 256 }, false, [usage]);
}

// sealWithWebCrypto encrypts plaintext and returns the envelope in two parts,
// the header and the ciphertext with its tag, so that a large file does not
// have to be copied once more to join them.
export async function sealWithWebCrypto(plaintext, password, iterations = ITERATIONS) {
  if (password === '') throw new Error('password must not be empty');
  checkIterations(iterations);
  const header = new Uint8Array(HEADER_SIZE);
  header.set(encoder.encode(MAGIC));
  header[4] = VERSION;
  header[5] = KDF_PBKDF2_SHA256;
  new DataView(header.buffer).setUint32(6, iterations);
  crypto.getRandomValues(header.subarray(SALT_AT));
  const key = await deriveKey(password, header.subarray(SALT_AT, NONCE_AT), iterations, 'encrypt');
  // The whole header is authenticated along with the data.
  const sealed = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv: header.subarray(NONCE_AT), additionalData: header, tagLength: TAG_SIZE * 8 }, key, plaintext);
  return [header, new Uint8Array(sealed)];
}

export async function encryptWithWebCrypto(plaintext, password, iterations = ITERATIONS) {
  const [header, sealed] = await sealWithWebCrypto(plaintext, password, iterations);
  const envelope = new Uint8Array(header.length + sealed.length);
  envelope.set(header);
  envelope.set(sealed, header.length);
  return envelope;
}

export async function decryptWithWebCrypto(envelope, password) {
  if (password === '') throw new Error('password must not be empty');
  if (envelope.length < HEADER_SIZE + TAG_SIZE || !isEnvelope(envelope)) throw new Error('invalid encrypted envelope');
  if (envelope[4] !== VERSION || envelope[5] !== KDF_PBKDF2_SHA256) throw new Error('unsupported envelope version or KDF');
  const iterations = new DataView(envelope.buffer, envelope.byteOffset, envelope.byteLength).getUint32(6);
  const header = envelope.subarray(0, HEADER_SIZE);
  const key = await deriveKey(password, envelope.subarray(SALT_AT, NONCE_AT), iterations, 'decrypt');
  try {
    return new Uint8Array(await crypto.subtle.decrypt(
      { name: 'AES-GCM', iv: envelope.subarray(NONCE_AT, HEADER_SIZE), additionalData: header, tagLength: TAG_SIZE * 8 },
      key, envelope.subarray(HEADER_SIZE)));
  } catch {
    throw new Error('decryption failed: wrong password or tampered data');
  }
}

export function toBase64(bytes) {
  let binary = '';
  for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(binary);
}

export function fromBase64(text) {
  let binary;
  try {
    binary = atob(text);
  } catch {
    throw new Error('invalid encrypted envelope: invalid base64');
  }
  return Uint8Array.from(binary, (char) => char.charCodeAt(0));
}

// sniffText tells what a file that is not a binary envelope holds, from its
// first characters. An envelope saved as Base64 text starts with the encoding
// of "LUE1". A payload of the first release is the Base64 encoding of a JSON
// object, and the encoding of anything that starts with "{" starts with "e"
// followed by one of the sixteen characters below.
export function sniffText(bytes) {
  let start = bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf ? 3 : 0;
  while (start < bytes.length && [0x20, 0x09, 0x0a, 0x0d].includes(bytes[start])) start++;
  const head = String.fromCharCode(...bytes.subarray(start, start + 6));
  if (head === 'TFVFMQ') return 'envelope';
  if (/^e[w-z0-9+/]/.test(head)) return 'legacy';
  return 'unknown';
}

const NOT_OURS = 'This was not encrypted with LibreUtils, or it is damaged.';

export function init(lu) {
  const { $ } = lu;
  const password = $('#enc-password');
  const show = $('#enc-password-show');
  const text = $('#enc-text');
  const result = $('#enc-result');
  const status = $('#enc-status');
  const controls = [$('#enc-text-encrypt'), $('#enc-text-decrypt'), $('#enc-file-drop'), $('#enc-open-drop')];
  const hasWebCrypto = Boolean(globalThis.crypto?.subtle);

  lu.bindTabs($('.tab-group'));
  show.addEventListener('click', () => {
    const reveal = password.type === 'password';
    password.type = reveal ? 'text' : 'password';
    show.setAttribute('aria-pressed', String(reveal));
  });

  const seal = async (plaintext) => {
    if (hasWebCrypto) return sealWithWebCrypto(plaintext, password.value);
    const { data } = await lu.callWasm('crypto-hash', 'encrypt', [plaintext, password.value], { transfer: [plaintext.buffer] });
    return [data];
  };
  const open = async (envelope) => {
    if (hasWebCrypto) return decryptWithWebCrypto(envelope, password.value);
    const { data } = await lu.callWasm('crypto-hash', 'decrypt', [envelope, password.value], { transfer: [envelope.buffer] });
    return data;
  };
  const openLegacy = (payload) => lu.callWasm('crypto-hash', 'decryptLegacy', [payload, password.value], { transfer: [payload.buffer] });

  // run does one job at a time, with every control that could start another
  // one switched off until it is done.
  let working = false;
  const run = async (message, job) => {
    if (working) return;
    if (password.value === '') {
      lu.setStatus(status, 'Enter a password first.', 'error');
      password.focus();
      return;
    }
    working = true;
    lu.setStatus(status, message);
    try {
      lu.setStatus(status, await lu.busy(controls, job), 'ok');
    } catch (err) {
      lu.setStatus(status, lu.errorText(err), 'error');
    } finally {
      working = false;
    }
  };

  // The result of an earlier run is cleared first: it must never be left
  // standing next to the error message of a run that failed.
  $('#enc-text-encrypt').addEventListener('click', () => run('Encrypting…', async () => {
    result.value = '';
    if (text.value === '') throw new Error('Enter the text to encrypt first.');
    const parts = await seal(encoder.encode(text.value));
    result.value = toBase64(parts.length === 1 ? parts[0] : await encryptedBytes(parts));
    return 'Encrypted. Copy the result and keep the password safe.';
  }));

  $('#enc-text-decrypt').addEventListener('click', () => run('Decrypting…', async () => {
    result.value = '';
    const input = text.value.trim();
    if (input === '') throw new Error('Paste the encrypted text first.');
    const bytes = fromBase64(input);
    if (isEnvelope(bytes)) {
      result.value = new TextDecoder().decode(await open(bytes));
      return 'Decrypted.';
    }
    if (bytes[0] !== 0x7b) throw new Error(NOT_OURS);
    const legacy = await openLegacy(encoder.encode(input));
    if (legacy.filename) {
      // The text held a whole file: hand it back under its own name.
      lu.triggerDownload(legacy.filename, legacy.data, legacy.mimeType || undefined);
      return `Decrypted a file from an earlier version of LibreUtils and saved it as ${legacy.filename}.`;
    }
    result.value = new TextDecoder().decode(legacy.data);
    return 'Decrypted text from an earlier version of LibreUtils.';
  }));

  lu.bindDropzone($('#enc-file-drop'), $('#enc-file-input'), ([file]) => run(`Encrypting ${file.name}…`, async () => {
    const parts = await seal(await lu.readFile(file, MAX_FILE_BYTES));
    lu.triggerDownload(`${file.name}.lue`, new Blob(parts, { type: 'application/octet-stream' }));
    return `Encrypted ${file.name} and saved it as ${file.name}.lue.`;
  }));

  lu.bindDropzone($('#enc-open-drop'), $('#enc-open-input'), ([file]) => run(`Decrypting ${file.name}…`, async () => {
    // A legacy payload is Base64 text around more Base64: twice the size.
    const bytes = await lu.readFile(file, 2 * MAX_FILE_BYTES);
    let name = `decrypted-${file.name}`;
    let data;
    let type;
    let note = '';
    if (isEnvelope(bytes)) {
      data = await open(bytes);
      if (/\.lue$/i.test(file.name) && file.name.length > 4) name = file.name.slice(0, -4);
    } else if (sniffText(bytes) === 'envelope') {
      data = await open(fromBase64(new TextDecoder().decode(bytes).trim()));
    } else if (sniffText(bytes) === 'legacy') {
      const legacy = await openLegacy(bytes);
      ({ data } = legacy);
      type = legacy.mimeType || undefined;
      if (legacy.filename) name = legacy.filename;
      else if (/\.enc$/i.test(file.name) && file.name.length > 4) name = file.name.slice(0, -4);
      note = ' It was written by an earlier version of LibreUtils.';
    } else {
      throw new Error(NOT_OURS);
    }
    lu.triggerDownload(name, data, type);
    return `Decrypted ${file.name} and saved it as ${name}.${note}`;
  }));
}

// encryptedBytes joins the parts of an envelope into one array.
async function encryptedBytes(parts) {
  return new Uint8Array(await new Blob(parts).arrayBuffer());
}
