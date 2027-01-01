// Encryption / Decryption v2.
//
// Supports multiple AEAD ciphers (AES-256/192/128-GCM, ChaCha20-Poly1305,
// XChaCha20-Poly1305), multiple key modes (Argon2id, PBKDF2-SHA256/SHA512,
// scrypt, Raw symmetric keys, and Keyfiles with direct/HKDF-SHA256), versioned
// LUE2 envelopes, Raw + IV detached mode, optional AAD, and full backwards
// compatibility with LUE1 and legacy v1 payloads.

export const MAGIC = 'LUE1';
export const MAGIC_V2 = 'LUE2';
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
export const MAX_KEYFILE_BYTES = 64 * 1024 * 1024;

const SALT_AT = 10;
const NONCE_AT = SALT_AT + SALT_SIZE;
const encoder = new TextEncoder();
const decoder = new TextDecoder();

const CIPHERS = {
  'aes-256-gcm': { label: 'AES-256-GCM', keyBytes: 32, nonceBytes: 12 },
  'xchacha20-poly1305': { label: 'XChaCha20-Poly1305', keyBytes: 32, nonceBytes: 24 },
  'chacha20-poly1305': { label: 'ChaCha20-Poly1305', keyBytes: 32, nonceBytes: 12 },
  'aes-192-gcm': { label: 'AES-192-GCM', keyBytes: 24, nonceBytes: 12 },
  'aes-128-gcm': { label: 'AES-128-GCM', keyBytes: 16, nonceBytes: 12 },
};

const KDF_SPECS = {
  argon2id: 'Argon2id (t=3, 32 MiB, p=1)',
  'pbkdf2-sha256': 'PBKDF2-HMAC-SHA256 (600,000)',
  'pbkdf2-sha512': 'PBKDF2-HMAC-SHA512 (210,000)',
  scrypt: 'scrypt (N=32768, r=8, p=1)',
};

const FORMAT_LABELS = {
  base64: 'Base64',
  armor: 'ASCII Armor',
  base64url: 'Base64URL',
  hex: 'Hex',
  raw: 'Raw + IV',
};

export function isEnvelope(bytes) {
  return bytes.length >= MAGIC.length && Array.from(MAGIC).every((char, i) => bytes[i] === char.charCodeAt(0));
}

export function isEnvelopeV2(bytes) {
  return bytes.length >= MAGIC_V2.length && Array.from(MAGIC_V2).every((char, i) => bytes[i] === char.charCodeAt(0));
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

// sealWithWebCrypto encrypts plaintext and returns a LUE1 envelope in two parts,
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

export function toBase64URL(bytes) {
  return toBase64(bytes).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export function fromBase64URL(text) {
  const cleaned = text.replace(/\s+/g, '');
  const std = cleaned.replace(/-/g, '+').replace(/_/g, '/');
  const pad = std.length % 4 === 0 ? '' : '='.repeat(4 - (std.length % 4));
  return fromBase64(std + pad);
}

export function toHex(bytes) {
  let out = '';
  for (let i = 0; i < bytes.length; i++) out += bytes[i].toString(16).padStart(2, '0');
  return out;
}

export function fromHex(text) {
  const cleaned = text.replace(/\s+/g, '');
  if (cleaned.length % 2 !== 0 || !/^[0-9a-fA-F]*$/.test(cleaned)) {
    throw new Error('invalid hex encoding');
  }
  const out = new Uint8Array(cleaned.length / 2);
  for (let i = 0; i < out.length; i++) out[i] = parseInt(cleaned.slice(i * 2, i * 2 + 2), 16);
  return out;
}

export function encodeBytes(bytes, format) {
  if (format === 'hex') return toHex(bytes);
  if (format === 'base64url') return toBase64URL(bytes);
  return toBase64(bytes);
}

export function decodeBytes(text, format, label = 'value') {
  const cleaned = text.replace(/\s+/g, '');
  if (cleaned === '') throw new Error(`${label} must not be empty`);
  try {
    if (format === 'hex') return fromHex(cleaned);
    if (format === 'base64url') return fromBase64URL(cleaned);
    const pad = cleaned.length % 4 === 0 ? '' : '='.repeat(4 - (cleaned.length % 4));
    return fromBase64(cleaned + pad);
  } catch {
    throw new Error(`invalid ${format} encoding for ${label}`);
  }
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

function sniffEnvelopeV2Text(bytes) {
  let start = bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf ? 3 : 0;
  while (start < bytes.length && [0x20, 0x09, 0x0a, 0x0d].includes(bytes[start])) start++;
  const head = String.fromCharCode(...bytes.subarray(start, start + 48));
  if (head.startsWith('-----BEGIN LIBREUTILS ENCRYPTED MESSAGE-----')) return true;
  if (head.startsWith('TFVFMg')) return true;
  const lower = head.slice(0, 8).toLowerCase();
  return lower === '4c554532' || lower === '4c554531';
}

const NOT_OURS = 'This was not encrypted with LibreUtils, or it is damaged.';
const EMPTY_BYTES = new Uint8Array(0);

function describeMeta(meta) {
  const parts = [];
  if (meta.cipher) parts.push(meta.cipher);
  if (meta.keyMode === 'raw') {
    parts.push('Raw key');
  } else if (meta.keyMode === 'keyfile-direct') {
    parts.push('Keyfile (direct)');
  } else if (meta.keyMode === 'keyfile-hkdf') {
    parts.push('Keyfile (HKDF-SHA256)');
  } else if (meta.kdf && meta.kdf !== 'None') {
    parts.push(meta.kdf);
  }
  if (meta.format && meta.format !== 'LUE2') parts.push(meta.format);
  if (meta.hasAAD) parts.push('AAD');
  return parts.join(' · ');
}

export function init(lu) {
  const { $ } = lu;
  const password = $('#enc-password');
  const passwordShow = $('#enc-password-show');
  const passwordGroup = $('#enc-key-password-group');

  const rawKey = $('#enc-raw-key');
  const rawKeyShow = $('#enc-raw-key-show');
  const rawKeyGroup = $('#enc-key-raw-group');
  const rawKeyFormat = $('#enc-raw-key-format');
  const rawKeyInfo = $('#enc-raw-key-info');
  const rawKeyHint = $('#enc-raw-key-hint');
  const rawKeyGenerate = $('#enc-raw-key-generate');
  const rawKeyDownload = $('#enc-raw-key-download');

  const keyfileGroup = $('#enc-key-keyfile-group');
  const keyfileDrop = $('#enc-keyfile-drop');
  const keyfileInput = $('#enc-keyfile-input');
  const keyfileInfo = $('#enc-keyfile-info');
  const keyfileClear = $('#enc-keyfile-clear');

  const cipherSelect = $('#enc-cipher');
  const keyModeSelect = $('#enc-key-mode');
  const kdfField = $('#enc-kdf-field');
  const kdfSelect = $('#enc-kdf');
  const outputFormatSelect = $('#enc-output-format');

  const text = $('#enc-text');
  const result = $('#enc-result');
  const rawNonceRow = $('#enc-raw-nonce-row');
  const rawNonce = $('#enc-raw-nonce');
  const rawNonceLen = $('#enc-nonce-len');
  const rawNonceFormat = $('#enc-raw-nonce-format');
  const rawNonceGenerate = $('#enc-raw-nonce-generate');
  const aadInput = $('#enc-aad');
  const detectedBadge = $('#enc-detected');
  const status = $('#enc-status');

  const specCipher = $('#enc-spec-cipher');
  const specSizes = $('#enc-spec-sizes');
  const specKdf = $('#enc-spec-kdf');
  const specContainer = $('#enc-spec-container');

  const controls = [
    $('#enc-text-encrypt'),
    $('#enc-text-decrypt'),
    $('#enc-file-drop'),
    $('#enc-open-drop'),
    cipherSelect,
    keyModeSelect,
    kdfSelect,
    outputFormatSelect,
  ];
  const hasWebCrypto = Boolean(globalThis.crypto?.subtle);

  let loadedKeyfile = null; // { name, bytes }
  let lastRawKeyFormat = rawKeyFormat.value;
  let lastRawNonceFormat = rawNonceFormat.value;

  const currentCipher = () => CIPHERS[cipherSelect.value] ?? CIPHERS['aes-256-gcm'];

  const showBadge = (label) => {
    if (!label) {
      detectedBadge.hidden = true;
      detectedBadge.textContent = '';
      return;
    }
    detectedBadge.textContent = label;
    detectedBadge.hidden = false;
  };

  const updateKeyfileInfo = () => {
    const spec = currentCipher();
    if (!loadedKeyfile) {
      keyfileInfo.textContent = `No keyfile selected (exact ${spec.keyBytes} B used directly; other sizes derived via HKDF-SHA256).`;
      keyfileClear.hidden = true;
      return;
    }
    const exact = loadedKeyfile.bytes.length === spec.keyBytes;
    const modeNote = exact
      ? `exact ${spec.keyBytes}-byte key length — used directly`
      : `derived via HKDF-SHA256 (${spec.keyBytes}-byte key)`;
    keyfileInfo.textContent = `${loadedKeyfile.name} (${lu.formatBytes(loadedKeyfile.bytes.length)}) — ${modeNote}.`;
    keyfileClear.hidden = false;
  };

  const syncUI = () => {
    const spec = currentCipher();
    const mode = keyModeSelect.value;
    const outFmt = outputFormatSelect.value;

    passwordGroup.hidden = mode !== 'password';
    rawKeyGroup.hidden = mode !== 'raw';
    keyfileGroup.hidden = mode !== 'keyfile';
    kdfField.hidden = mode !== 'password';
    rawNonceRow.hidden = outFmt !== 'raw';

    rawKeyInfo.textContent = `${spec.keyBytes} bytes (${spec.keyBytes * 8}-bit)`;
    const expectedChars = rawKeyFormat.value === 'hex'
      ? `${spec.keyBytes * 2} hex chars`
      : `${rawKeyFormat.value === 'base64url' ? Math.ceil((spec.keyBytes * 4) / 3) : Math.ceil(spec.keyBytes / 3) * 4} ${FORMAT_LABELS[rawKeyFormat.value]} chars`;
    rawKey.placeholder = `Paste or generate a ${spec.keyBytes}-byte key (${expectedChars})`;
    rawKeyHint.textContent = `Direct symmetric key with no KDF. ${spec.label} requires exactly ${spec.keyBytes} bytes (${expectedChars}).`;

    rawNonceLen.textContent = `${spec.nonceBytes} bytes (${spec.nonceBytes * 8}-bit)`;

    specCipher.textContent = spec.label;
    specSizes.textContent = `${spec.keyBytes * 8}-bit / ${spec.nonceBytes * 8}-bit`;
    if (mode === 'password') {
      specKdf.textContent = KDF_SPECS[kdfSelect.value] ?? KDF_SPECS.argon2id;
    } else if (mode === 'raw') {
      specKdf.textContent = 'None (direct raw key)';
    } else {
      specKdf.textContent = loadedKeyfile && loadedKeyfile.bytes.length === spec.keyBytes
        ? 'Keyfile (direct exact length)'
        : 'Keyfile (HKDF-SHA256)';
    }
    specContainer.textContent = outFmt === 'raw'
      ? 'Raw + IV (detached)'
      : `LUE2 · ${FORMAT_LABELS[outFmt] ?? 'Base64'}`;

    updateKeyfileInfo();
  };

  lu.bindTabs($('.tab-group'));

  const bindReveal = (button, input) => {
    button.addEventListener('click', () => {
      const reveal = input.type === 'password';
      input.type = reveal ? 'text' : 'password';
      button.setAttribute('aria-pressed', String(reveal));
    });
  };
  bindReveal(passwordShow, password);
  bindReveal(rawKeyShow, rawKey);

  cipherSelect.addEventListener('change', syncUI);
  keyModeSelect.addEventListener('change', syncUI);
  kdfSelect.addEventListener('change', syncUI);
  outputFormatSelect.addEventListener('change', syncUI);

  rawKeyFormat.addEventListener('change', () => {
    const nextFmt = rawKeyFormat.value;
    if (rawKey.value.trim() !== '') {
      try {
        const bytes = decodeBytes(rawKey.value, lastRawKeyFormat, 'symmetric key');
        rawKey.value = encodeBytes(bytes, nextFmt);
      } catch {
        // Leave user input untouched if it is not yet valid in the prior format.
      }
    }
    lastRawKeyFormat = nextFmt;
    syncUI();
  });

  rawNonceFormat.addEventListener('change', () => {
    const nextFmt = rawNonceFormat.value;
    if (rawNonce.value.trim() !== '') {
      try {
        const bytes = decodeBytes(rawNonce.value, lastRawNonceFormat, 'nonce/IV');
        rawNonce.value = encodeBytes(bytes, nextFmt);
      } catch {
        // Leave user input untouched if it is not yet valid.
      }
    }
    lastRawNonceFormat = nextFmt;
  });

  rawKeyGenerate.addEventListener('click', () => {
    const spec = currentCipher();
    const bytes = new Uint8Array(spec.keyBytes);
    crypto.getRandomValues(bytes);
    rawKey.value = encodeBytes(bytes, rawKeyFormat.value);
    lu.setStatus(status, `Generated a ${spec.keyBytes * 8}-bit random key for ${spec.label}.`, 'ok');
  });

  rawKeyDownload.addEventListener('click', () => {
    try {
      const spec = currentCipher();
      const bytes = decodeBytes(rawKey.value, rawKeyFormat.value, 'symmetric key');
      if (bytes.length !== spec.keyBytes) {
        throw new Error(`${spec.label} requires a ${spec.keyBytes}-byte key, got ${bytes.length} bytes`);
      }
      const filename = `libreutils-${cipherSelect.value}.key`;
      lu.triggerDownload(filename, bytes, 'application/octet-stream');
      lu.setStatus(status, `Downloaded ${spec.keyBytes}-byte raw key as ${filename}.`, 'ok');
    } catch (err) {
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  });

  rawNonceGenerate.addEventListener('click', () => {
    const spec = currentCipher();
    const bytes = new Uint8Array(spec.nonceBytes);
    crypto.getRandomValues(bytes);
    rawNonce.value = encodeBytes(bytes, rawNonceFormat.value);
    lu.setStatus(status, `Generated a ${spec.nonceBytes * 8}-bit random nonce for ${spec.label}.`, 'ok');
  });

  lu.bindDropzone(keyfileDrop, keyfileInput, async ([file]) => {
    try {
      const bytes = await lu.readFile(file, MAX_KEYFILE_BYTES);
      if (bytes.length === 0) throw new Error('Keyfile must not be empty.');
      loadedKeyfile = { name: file.name, bytes };
      syncUI();
      lu.setStatus(status, `Loaded keyfile ${file.name}.`, 'ok');
    } catch (err) {
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  });

  keyfileClear.addEventListener('click', () => {
    loadedKeyfile = null;
    const strip = $('.dropzone-file', keyfileDrop);
    if (strip) {
      strip.hidden = true;
      strip.replaceChildren();
    }
    syncUI();
    lu.setStatus(status, 'Keyfile cleared.', 'info');
  });

  syncUI();

  // Gather active credentials based on the selected key source.
  const readCredentials = (requireExactKeyLen) => {
    const mode = keyModeSelect.value;
    if (mode === 'password') {
      if (password.value === '') {
        password.focus();
        throw new Error('Enter a password first.');
      }
      return { mode, password: password.value, rawKey: EMPTY_BYTES, keyfile: EMPTY_BYTES };
    }
    if (mode === 'raw') {
      if (rawKey.value.trim() === '') {
        rawKey.focus();
        throw new Error('Enter or generate a symmetric key first.');
      }
      const keyBytes = decodeBytes(rawKey.value, rawKeyFormat.value, 'symmetric key');
      const spec = currentCipher();
      if (requireExactKeyLen && keyBytes.length !== spec.keyBytes) {
        throw new Error(`${spec.label} requires a ${spec.keyBytes}-byte key, got ${keyBytes.length} bytes.`);
      }
      return { mode, password: '', rawKey: keyBytes, keyfile: EMPTY_BYTES };
    }
    if (!loadedKeyfile) {
      throw new Error('Select a keyfile first.');
    }
    return { mode, password: '', rawKey: EMPTY_BYTES, keyfile: new Uint8Array(loadedKeyfile.bytes) };
  };

  const readAAD = () => (aadInput.value === '' ? EMPTY_BYTES : encoder.encode(aadInput.value));

  const openLUE1Fast = async (bytes, pwd) => {
    const plain = await decryptWithWebCrypto(bytes, pwd);
    const iter = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength).getUint32(6);
    return {
      data: plain,
      format: 'LUE1',
      cipher: 'AES-256-GCM',
      keyMode: 'password',
      kdf: 'PBKDF2-HMAC-SHA256',
      kdfDetail: `${iter} rounds`,
      hasAAD: false,
    };
  };

  const openLegacy = (payload, pwd) => lu.callWasm('crypto-hash', 'decryptLegacy', [payload, pwd], { transfer: [payload.buffer] });

  // run does one job at a time, with every control that could start another
  // one switched off until it is done.
  let working = false;
  const run = async (message, job) => {
    if (working) return;
    working = true;
    showBadge('');
    lu.setStatus(status, message);
    try {
      const outcome = await lu.busy(controls, job);
      if (typeof outcome === 'string') {
        lu.setStatus(status, outcome, 'ok');
      } else {
        showBadge(outcome.badge || '');
        lu.setStatus(status, outcome.message, 'ok');
      }
    } catch (err) {
      showBadge('');
      lu.setStatus(status, lu.errorText(err), 'error');
    } finally {
      working = false;
    }
  };

  $('#enc-text-encrypt').addEventListener('click', () => run('Encrypting…', async () => {
    result.value = '';
    const outFmt = outputFormatSelect.value;
    const creds = readCredentials(true);
    if (text.value === '') throw new Error('Enter the text to encrypt first.');
    if (outFmt === 'raw' && creds.mode === 'password') {
      throw new Error('Raw + IV mode requires a raw symmetric key or keyfile (there is no envelope header to store a password salt).');
    }
    const aad = readAAD();
    const plaintext = encoder.encode(text.value);
    let nonceBytes = EMPTY_BYTES;
    if (outFmt === 'raw' && rawNonce.value.trim() !== '') {
      nonceBytes = decodeBytes(rawNonce.value, rawNonceFormat.value, 'nonce/IV');
      const spec = currentCipher();
      if (nonceBytes.length !== spec.nonceBytes) {
        throw new Error(`${spec.label} requires a ${spec.nonceBytes}-byte nonce/IV, got ${nonceBytes.length} bytes.`);
      }
    }

    const res = await lu.callWasm(
      'crypto-hash',
      'encrypt',
      [
        plaintext,
        cipherSelect.value,
        creds.mode,
        kdfSelect.value,
        creds.password,
        creds.rawKey,
        creds.keyfile,
        aad,
        0,
        outFmt,
        nonceBytes,
      ],
      { transfer: [plaintext.buffer] },
    );

    if (outFmt === 'raw') {
      rawNonce.value = encodeBytes(res.nonce, rawNonceFormat.value);
      result.value = encodeBytes(res.data, rawNonceFormat.value);
      const badge = `Encrypted · ${describeMeta({ ...res, hasAAD: aad.length > 0 })}`;
      return {
        badge,
        message: `${badge}. Copy both the ciphertext and the Nonce/IV.`,
      };
    }

    result.value = res.text;
    const badge = `Encrypted · ${describeMeta({ ...res, hasAAD: aad.length > 0 })}`;
    return {
      badge,
      message: `${badge}. Copy the result and keep your key material safe.`,
    };
  }));

  $('#enc-text-decrypt').addEventListener('click', () => run('Decrypting…', async () => {
    result.value = '';
    const outFmt = outputFormatSelect.value;
    const isRawMode = outFmt === 'raw';
    const creds = readCredentials(isRawMode);
    const input = text.value.trim();
    if (input === '') throw new Error('Paste the encrypted text first.');
    const aad = readAAD();

    if (isRawMode) {
      if (creds.mode === 'password') {
        throw new Error('Raw + IV mode requires a raw symmetric key or keyfile.');
      }
      if (rawNonce.value.trim() === '') {
        rawNonce.focus();
        throw new Error('Enter the Nonce/IV to decrypt in Raw + IV mode.');
      }
      const spec = currentCipher();
      const nonceBytes = decodeBytes(rawNonce.value, rawNonceFormat.value, 'nonce/IV');
      if (nonceBytes.length !== spec.nonceBytes) {
        throw new Error(`${spec.label} requires a ${spec.nonceBytes}-byte nonce/IV, got ${nonceBytes.length} bytes.`);
      }
      const ctBytes = decodeBytes(input, rawNonceFormat.value, 'ciphertext');
      const res = await lu.callWasm(
        'crypto-hash',
        'decrypt',
        [ctBytes, cipherSelect.value, creds.mode, '', creds.rawKey, creds.keyfile, aad, 1, nonceBytes],
        { transfer: [ctBytes.buffer] },
      );
      result.value = decoder.decode(res.data);
      const badge = `Decrypted · ${describeMeta(res)}`;
      return { badge, message: `${badge}.` };
    }

    const inputBytes = encoder.encode(input);
    const sniff = sniffText(inputBytes);

    // Fast Web Crypto path for standard Base64 LUE1 without external AAD.
    if (sniff === 'envelope' && creds.mode === 'password' && aad.length === 0 && hasWebCrypto) {
      const rawLUE1 = fromBase64(input.replace(/\s+/g, ''));
      if (isEnvelope(rawLUE1)) {
        const res = await openLUE1Fast(rawLUE1, creds.password);
        result.value = decoder.decode(res.data);
        const badge = `Decrypted · ${describeMeta(res)}`;
        return { badge, message: `${badge}.` };
      }
    }

    // Legacy v1 JSON payload: uses dedicated decryptLegacy action.
    if (sniff === 'legacy') {
      if (creds.mode !== 'password') throw new Error('Legacy v1 payloads require a password.');
      if (aad.length > 0) throw new Error('Legacy v1 payloads do not support Additional Authenticated Data (AAD).');
      const legacy = await openLegacy(inputBytes, creds.password);
      const badge = `Decrypted · ${legacy.algorithm} · PBKDF2-HMAC-SHA256 · Legacy v1`;
      if (legacy.filename) {
        lu.triggerDownload(legacy.filename, legacy.data, legacy.mimeType || undefined);
        return {
          badge,
          message: `Decrypted a file from an earlier version of LibreUtils and saved it as ${legacy.filename}.`,
        };
      }
      result.value = decoder.decode(legacy.data);
      return { badge, message: `Decrypted text from an earlier version of LibreUtils (${legacy.algorithm}).` };
    }

    // LUE2 (Base64, ASCII Armor, Base64URL, Hex) or LUE1 fallback via WASM.
    const res = await lu.callWasm(
      'crypto-hash',
      'decrypt',
      [inputBytes, cipherSelect.value, creds.mode, creds.password, creds.rawKey, creds.keyfile, aad, 0, EMPTY_BYTES],
      { transfer: [inputBytes.buffer] },
    );
    if (res.filename) {
      lu.triggerDownload(res.filename, res.data, res.mimeType || undefined);
      const badge = `Decrypted · ${describeMeta(res)}`;
      return { badge, message: `${badge}. Saved as ${res.filename}.` };
    }
    result.value = decoder.decode(res.data);
    const badge = `Decrypted · ${describeMeta(res)}`;
    return { badge, message: `${badge}.` };
  }));

  lu.bindDropzone($('#enc-file-drop'), $('#enc-file-input'), ([file]) => run(`Encrypting ${file.name}…`, async () => {
    const creds = readCredentials(true);
    const aad = readAAD();
    const fileBytes = await lu.readFile(file, MAX_FILE_BYTES);
    const res = await lu.callWasm(
      'crypto-hash',
      'encrypt',
      [
        fileBytes,
        cipherSelect.value,
        creds.mode,
        kdfSelect.value,
        creds.password,
        creds.rawKey,
        creds.keyfile,
        aad,
        1,
        '',
        EMPTY_BYTES,
      ],
      { transfer: [fileBytes.buffer] },
    );
    const outName = `${file.name}.lue`;
    lu.triggerDownload(outName, res.data, 'application/octet-stream');
    const badge = `Encrypted · ${describeMeta({ ...res, hasAAD: aad.length > 0 })}`;
    return {
      badge,
      message: `Encrypted ${file.name} and saved it as ${outName} (${describeMeta({ ...res, hasAAD: aad.length > 0 })}).`,
    };
  }));

  lu.bindDropzone($('#enc-open-drop'), $('#enc-open-input'), ([file]) => run(`Decrypting ${file.name}…`, async () => {
    const creds = readCredentials(false);
    const aad = readAAD();
    // A legacy payload is Base64 text around more Base64: twice the size.
    const bytes = await lu.readFile(file, 2 * MAX_FILE_BYTES);
    let name = `decrypted-${file.name}`;
    let data;
    let type;
    let badge;
    let note = '';

    if (isEnvelope(bytes) && creds.mode === 'password' && aad.length === 0 && hasWebCrypto) {
      const res = await openLUE1Fast(bytes, creds.password);
      ({ data } = res);
      if (/\.lue$/i.test(file.name) && file.name.length > 4) name = file.name.slice(0, -4);
      badge = `Decrypted · ${describeMeta(res)}`;
    } else if (sniffText(bytes) === 'envelope' && creds.mode === 'password' && aad.length === 0 && hasWebCrypto) {
      const rawLUE1 = fromBase64(decoder.decode(bytes).replace(/\s+/g, ''));
      const res = await openLUE1Fast(rawLUE1, creds.password);
      ({ data } = res);
      badge = `Decrypted · ${describeMeta(res)}`;
    } else if (sniffText(bytes) === 'legacy') {
      if (creds.mode !== 'password') throw new Error('Legacy v1 files require a password.');
      if (aad.length > 0) throw new Error('Legacy v1 files do not support Additional Authenticated Data (AAD).');
      const legacy = await openLegacy(bytes, creds.password);
      ({ data } = legacy);
      type = legacy.mimeType || undefined;
      if (legacy.filename) name = legacy.filename;
      else if (/\.enc$/i.test(file.name) && file.name.length > 4) name = file.name.slice(0, -4);
      badge = `Decrypted · ${legacy.algorithm} · PBKDF2-HMAC-SHA256 · Legacy v1`;
      note = ' It was written by an earlier version of LibreUtils.';
    } else if (isEnvelopeV2(bytes) || isEnvelope(bytes) || sniffText(bytes) === 'envelope' || sniffEnvelopeV2Text(bytes)) {
      const wasBinary = isEnvelopeV2(bytes) || isEnvelope(bytes);
      const res = await lu.callWasm(
        'crypto-hash',
        'decrypt',
        [bytes, cipherSelect.value, creds.mode, creds.password, creds.rawKey, creds.keyfile, aad, 0, EMPTY_BYTES],
        { transfer: [bytes.buffer] },
      );
      ({ data } = res);
      if (wasBinary && /\.(lue|enc)$/i.test(file.name) && file.name.length > 4) {
        name = file.name.slice(0, -4);
      }
      badge = `Decrypted · ${describeMeta(res)}`;
    } else {
      throw new Error(NOT_OURS);
    }

    lu.triggerDownload(name, data, type);
    return {
      badge,
      message: `Decrypted ${file.name} and saved it as ${name}.${note}`,
    };
  }));
}

export const mcp = {
  encrypt: async ({ text, password = '', iterations = ITERATIONS } = {}) => {
    if (typeof text !== 'string') throw new Error('text is required in browser mode');
    if (!password) throw new Error('password is required');
    const env = await encryptWithWebCrypto(new TextEncoder().encode(text), password, Number(iterations) || ITERATIONS);
    return { format: 'base64', ciphertext: toBase64(env), bytes: env.length };
  },
  decrypt: async ({ text, password = '' } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required in browser mode');
    if (!password) throw new Error('password is required');
    const bytes = fromBase64(text.trim());
    const plain = await decryptWithWebCrypto(bytes, password);
    return { plaintext: new TextDecoder().decode(plain), bytes: plain.length };
  },
  inspect: ({ text = '' } = {}) => {
    if (!text.trim()) throw new Error('text is required');
    const bytes = fromBase64(text.trim());
    if (isEnvelope(bytes)) return { format: 'LUE1', bytes: bytes.length };
    if (isEnvelopeV2(bytes)) return { format: 'LUE2', bytes: bytes.length };
    throw new Error('unrecognized encrypted envelope');
  },
};
