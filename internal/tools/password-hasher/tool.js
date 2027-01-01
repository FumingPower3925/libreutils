// Bcrypt & Argon2 Password Hash Generator & Verifier.
// Hashing and constant-time verification run in the TinyGo crypto-hash WASM
// worker; parseHash inspects PHC/bcrypt strings synchronously for instant feedback.

const ARGON2_VERSION = 19;
const MIN_ARGON2_MEMORY = 64;
const MAX_ARGON2_MEMORY = 131072;
const MIN_ARGON2_TIME = 1;
const MAX_ARGON2_TIME = 20;
const MIN_ARGON2_THREADS = 1;
const MAX_ARGON2_THREADS = 4;
const MIN_ARGON2_KEYLEN = 16;
const MAX_ARGON2_KEYLEN = 64;
const MIN_BCRYPT_COST = 4;
const MAX_BCRYPT_COST = 14;
const MAX_BCRYPT_PASSWORD_BYTES = 72;

const BCRYPT_ALPHABET = './ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789';

// Precomputed sample Argon2id hash for password "correct-horse-battery-staple"
// (m=4096 KiB, t=2, p=1, salt="libreutils-salt1") for fast interactive testing.
const SAMPLE_HASH = '$argon2id$v=19$m=4096,t=2,p=1$bGlicmV1dGlscy1zYWx0MQ$nB8rG1H0jH7gV+S2tZ6v4pK2nJ2W8tR5sV7cX9wL1mA';
const SAMPLE_BCRYPT_PREFIX = '$2b$';

function decodeUnpaddedBase64(s) {
  if (!s || s.includes('=') || !/^[A-Za-z0-9+/]+$/.test(s)) {
    throw new Error('PHC Base64 must be non-empty and unpadded');
  }
  const rem = s.length % 4;
  if (rem === 1) throw new Error('invalid Base64 length');
  const padded = rem === 0 ? s : s + '='.repeat(4 - rem);
  const bin = atob(padded);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

export function parseHash(encoded) {
  const trimmed = String(encoded ?? '').trim();
  if (!trimmed) throw new Error('hash string is empty');

  if (trimmed.startsWith('$argon2id$') || trimmed.startsWith('$argon2i$')) {
    const parts = trimmed.split('$');
    if (parts.length !== 6 || parts[0] !== '') {
      throw new Error('malformed Argon2 PHC string (expected $argon2id$v=19$m=...,t=...,p=...$salt$hash)');
    }
    const family = parts[1];
    if (!parts[2].startsWith('v=')) {
      throw new Error(`missing Argon2 version field (got "${parts[2]}", expected v=19)`);
    }
    const verStr = parts[2].slice(2);
    if (!/^\d+$/.test(verStr) || Number(verStr) !== ARGON2_VERSION) {
      throw new Error(`unsupported Argon2 version "${verStr}" (only v=19 is supported)`);
    }

    const params = {};
    for (const kv of parts[3].split(',')) {
      const eq = kv.indexOf('=');
      if (eq < 0) throw new Error(`malformed Argon2 parameter "${kv}"`);
      const k = kv.slice(0, eq);
      const v = kv.slice(eq + 1);
      if (k in params) throw new Error(`duplicate Argon2 parameter "${k}"`);
      if (k !== 'm' && k !== 't' && k !== 'p') throw new Error(`unknown Argon2 parameter "${k}"`);
      if (!/^\d+$/.test(v)) throw new Error(`invalid Argon2 parameter value "${v}"`);
      params[k] = Number(v);
    }
    if (!('m' in params) || !('t' in params) || !('p' in params)) {
      throw new Error('Argon2 parameters must include m, t, and p');
    }
    if (params.m < MIN_ARGON2_MEMORY || params.m > MAX_ARGON2_MEMORY) {
      throw new Error(`Argon2 memory ${params.m} KiB is out of supported range (${MIN_ARGON2_MEMORY}–${MAX_ARGON2_MEMORY} KiB)`);
    }
    if (params.t < MIN_ARGON2_TIME || params.t > MAX_ARGON2_TIME) {
      throw new Error(`Argon2 iterations ${params.t} is out of supported range (${MIN_ARGON2_TIME}–${MAX_ARGON2_TIME})`);
    }
    if (params.p < MIN_ARGON2_THREADS || params.p > MAX_ARGON2_THREADS) {
      throw new Error(`Argon2 parallelism ${params.p} is out of supported range (${MIN_ARGON2_THREADS}–${MAX_ARGON2_THREADS})`);
    }

    let salt;
    let hash;
    try {
      salt = decodeUnpaddedBase64(parts[4]);
    } catch {
      throw new Error('invalid Base64 Argon2 salt');
    }
    if (salt.length === 0) throw new Error('invalid Base64 Argon2 salt');
    try {
      hash = decodeUnpaddedBase64(parts[5]);
    } catch {
      throw new Error(`invalid Base64 Argon2 hash (expected ${MIN_ARGON2_KEYLEN}–${MAX_ARGON2_KEYLEN} bytes)`);
    }
    if (hash.length < MIN_ARGON2_KEYLEN || hash.length > MAX_ARGON2_KEYLEN) {
      throw new Error(`invalid Base64 Argon2 hash (expected ${MIN_ARGON2_KEYLEN}–${MAX_ARGON2_KEYLEN} bytes)`);
    }

    const label = family === 'argon2id' ? 'Argon2id' : 'Argon2i';
    return {
      family,
      version: String(ARGON2_VERSION),
      memoryKiB: params.m,
      time: params.t,
      threads: params.p,
      saltLen: salt.length,
      hashLen: hash.length,
      bcryptCost: 0,
      summary: `${label} · v=${ARGON2_VERSION} · m=${params.m} KiB · t=${params.t} · p=${params.p} · ${hash.length}-byte hash`,
    };
  }

  if (trimmed.startsWith('$2a$') || trimmed.startsWith(SAMPLE_BCRYPT_PREFIX) || trimmed.startsWith('$2y$')) {
    if (trimmed.length !== 60) {
      throw new Error(`malformed bcrypt hash: expected 60 characters, got ${trimmed.length}`);
    }
    const version = trimmed.slice(1, 3);
    if (trimmed[3] !== '$' || trimmed[6] !== '$') {
      throw new Error('malformed bcrypt hash structure');
    }
    const costStr = trimmed.slice(4, 6);
    if (!/^\d\d$/.test(costStr)) {
      throw new Error(`invalid bcrypt cost "${costStr}"`);
    }
    const cost = Number(costStr);
    if (cost < MIN_BCRYPT_COST || cost > 31) {
      throw new Error(`bcrypt cost ${cost} is out of valid range (4–31)`);
    }
    const body = trimmed.slice(7);
    for (let i = 0; i < body.length; i++) {
      if (!BCRYPT_ALPHABET.includes(body[i])) {
        throw new Error('bcrypt hash contains invalid Base64 characters');
      }
    }
    return {
      family: 'bcrypt',
      version,
      memoryKiB: 0,
      time: 0,
      threads: 0,
      saltLen: 16,
      hashLen: 23,
      bcryptCost: cost,
      summary: `Bcrypt ($${version}$) · cost=${cost} (2^${cost} iterations)`,
    };
  }

  throw new Error('unrecognized hash format (expected $argon2id$, $argon2i$, $2a$, $2b$, or $2y$)');
}

export function init(lu) {
  const { $, setStatus, busy, bindTabs, callWasm, errorText } = lu;

  const algEl = $('#ph-alg');
  const pwEl = $('#ph-password');
  const pwToggleBtn = $('#ph-pw-toggle');
  const argon2Wrap = $('#ph-argon2-params');
  const memEl = $('#ph-memory');
  const timeEl = $('#ph-time');
  const threadsEl = $('#ph-threads');
  const keylenEl = $('#ph-keylen');
  const bcryptWrap = $('#ph-bcrypt-params');
  const costEl = $('#ph-cost');
  const costReadout = $('#ph-cost-readout');
  const genBtn = $('#ph-generate');
  const clearBtn = $('#ph-clear');
  const genStatusEl = $('#ph-gen-status');
  const genResultEl = $('#ph-gen-result');
  const genSummaryEl = $('#ph-gen-summary');
  const hashOutEl = $('#ph-hash-out');
  const sendVerifyBtn = $('#ph-send-verify');

  const verifyHashEl = $('#ph-verify-hash');
  const parsedSummaryEl = $('#ph-parsed-summary');
  const verifyPwEl = $('#ph-verify-password');
  const verifyPwToggleBtn = $('#ph-verify-pw-toggle');
  const verifyBtn = $('#ph-verify-btn');
  const verifySampleBtn = $('#ph-verify-sample');
  const verifyClearBtn = $('#ph-verify-clear');
  const verdictEl = $('#ph-verdict');
  const verifyStatusEl = $('#ph-verify-status');

  bindTabs($('.tab-group'));

  function wirePasswordToggle(input, button) {
    button.addEventListener('click', () => {
      const showing = input.type === 'text';
      input.type = showing ? 'password' : 'text';
      button.textContent = showing ? 'Show' : 'Hide';
    });
  }
  wirePasswordToggle(pwEl, pwToggleBtn);
  wirePasswordToggle(verifyPwEl, verifyPwToggleBtn);

  function syncAlgorithmUI() {
    const isBcrypt = algEl.value.startsWith('bcrypt');
    argon2Wrap.hidden = isBcrypt;
    bcryptWrap.hidden = !isBcrypt;
  }
  algEl.addEventListener('change', syncAlgorithmUI);
  costEl.addEventListener('input', () => {
    costReadout.textContent = costEl.value;
  });

  genBtn.addEventListener('click', async () => {
    const password = pwEl.value;
    if (!password) {
      genResultEl.hidden = true;
      setStatus(genStatusEl, 'Enter a password to hash.', 'error');
      return;
    }

    const alg = algEl.value;
    const isBcrypt = alg.startsWith('bcrypt');
    const pwBytes = new TextEncoder().encode(password).length;
    if (isBcrypt && pwBytes > MAX_BCRYPT_PASSWORD_BYTES) {
      genResultEl.hidden = true;
      setStatus(genStatusEl, `Bcrypt passwords cannot exceed ${MAX_BCRYPT_PASSWORD_BYTES} bytes (got ${pwBytes} bytes); use Argon2id for longer passwords.`, 'error');
      return;
    }

    const memory = isBcrypt ? 0 : Number(memEl.value);
    const iterations = isBcrypt ? 0 : Number(timeEl.value);
    const threads = isBcrypt ? 0 : Number(threadsEl.value);
    const keyLen = isBcrypt ? 0 : Number(keylenEl.value);
    const cost = isBcrypt ? Number(costEl.value) : 0;

    if (!isBcrypt) {
      if (!Number.isInteger(memory) || memory < MIN_ARGON2_MEMORY || memory > MAX_ARGON2_MEMORY) {
        setStatus(genStatusEl, `Argon2 memory must be an integer between ${MIN_ARGON2_MEMORY} and ${MAX_ARGON2_MEMORY} KiB.`, 'error');
        return;
      }
      if (!Number.isInteger(iterations) || iterations < MIN_ARGON2_TIME || iterations > MAX_ARGON2_TIME) {
        setStatus(genStatusEl, `Argon2 iterations must be an integer between ${MIN_ARGON2_TIME} and ${MAX_ARGON2_TIME}.`, 'error');
        return;
      }
      if (!Number.isInteger(threads) || threads < MIN_ARGON2_THREADS || threads > MAX_ARGON2_THREADS) {
        setStatus(genStatusEl, `Argon2 parallelism must be an integer between ${MIN_ARGON2_THREADS} and ${MAX_ARGON2_THREADS}.`, 'error');
        return;
      }
      if (!Number.isInteger(keyLen) || keyLen < MIN_ARGON2_KEYLEN || keyLen > MAX_ARGON2_KEYLEN) {
        setStatus(genStatusEl, `Argon2 hash length must be an integer between ${MIN_ARGON2_KEYLEN} and ${MAX_ARGON2_KEYLEN} bytes.`, 'error');
        return;
      }
    } else if (!Number.isInteger(cost) || cost < MIN_BCRYPT_COST || cost > MAX_BCRYPT_COST) {
      setStatus(genStatusEl, `Bcrypt cost must be between ${MIN_BCRYPT_COST} and ${MAX_BCRYPT_COST}.`, 'error');
      return;
    }

    await busy([genBtn, algEl, pwEl], async () => {
      setStatus(genStatusEl, 'Deriving password hash in WebAssembly…', 'info');
      const start = performance.now();
      try {
        const res = await callWasm('crypto-hash', 'hashPassword', [
          password, alg, memory, iterations, threads, keyLen, cost,
        ]);
        const elapsed = Math.round(performance.now() - start);
        hashOutEl.value = res.hash;
        genSummaryEl.textContent = `${res.summary} · ${elapsed} ms`;
        genResultEl.hidden = false;
        setStatus(genStatusEl, `Generated hash locally in ${elapsed} ms.`, 'ok');
      } catch (err) {
        genResultEl.hidden = true;
        setStatus(genStatusEl, errorText(err), 'error');
      }
    });
  });

  clearBtn.addEventListener('click', () => {
    pwEl.value = '';
    hashOutEl.value = '';
    genSummaryEl.textContent = '';
    genResultEl.hidden = true;
    setStatus(genStatusEl, '');
  });

  sendVerifyBtn.addEventListener('click', () => {
    verifyHashEl.value = hashOutEl.value;
    verifyPwEl.value = pwEl.value;
    inspectVerifyHash();
    $('#ph-tab-verify-tab').click();
  });

  function inspectVerifyHash() {
    verdictEl.hidden = true;
    const raw = verifyHashEl.value;
    if (!raw.trim()) {
      parsedSummaryEl.hidden = true;
      setStatus(verifyStatusEl, '');
      return;
    }
    try {
      const info = parseHash(raw);
      parsedSummaryEl.textContent = info.summary;
      parsedSummaryEl.hidden = false;
      if (info.family === 'bcrypt' && info.bcryptCost > MAX_BCRYPT_COST) {
        setStatus(verifyStatusEl, `Parsed hash, but bcrypt cost ${info.bcryptCost} exceeds the browser verification limit of ${MAX_BCRYPT_COST}.`, 'warn');
      } else {
        setStatus(verifyStatusEl, 'Valid hash format detected. Enter a password and choose Verify.', 'info');
      }
    } catch (err) {
      parsedSummaryEl.hidden = true;
      setStatus(verifyStatusEl, errorText(err), 'error');
    }
  }

  verifyHashEl.addEventListener('input', inspectVerifyHash);

  verifyBtn.addEventListener('click', async () => {
    const hashStr = verifyHashEl.value.trim();
    const password = verifyPwEl.value;
    if (!hashStr) {
      verdictEl.hidden = true;
      setStatus(verifyStatusEl, 'Paste a password hash string to verify.', 'error');
      return;
    }
    if (!password) {
      verdictEl.hidden = true;
      setStatus(verifyStatusEl, 'Enter a candidate password to verify.', 'error');
      return;
    }

    try {
      const info = parseHash(hashStr);
      parsedSummaryEl.textContent = info.summary;
      parsedSummaryEl.hidden = false;
    } catch (err) {
      parsedSummaryEl.hidden = true;
      verdictEl.hidden = true;
      setStatus(verifyStatusEl, errorText(err), 'error');
      return;
    }

    await busy([verifyBtn, verifyHashEl, verifyPwEl], async () => {
      verdictEl.hidden = true;
      setStatus(verifyStatusEl, 'Verifying password in WebAssembly…', 'info');
      const start = performance.now();
      try {
        const res = await callWasm('crypto-hash', 'verifyPassword', [password, hashStr]);
        const elapsed = Math.round(performance.now() - start);
        parsedSummaryEl.textContent = res.summary;
        parsedSummaryEl.hidden = false;
        verdictEl.hidden = false;
        if (res.match) {
          verdictEl.dataset.state = 'ok';
          verdictEl.textContent = `Password matches (${elapsed} ms)`;
          setStatus(verifyStatusEl, `Verified: password matches the ${res.family} hash.`, 'ok');
        } else {
          verdictEl.dataset.state = 'error';
          verdictEl.textContent = `Password does not match (${elapsed} ms)`;
          setStatus(verifyStatusEl, 'Verification failed: password does not match this hash.', 'error');
        }
      } catch (err) {
        verdictEl.hidden = true;
        setStatus(verifyStatusEl, errorText(err), 'error');
      }
    });
  });

  verifySampleBtn.addEventListener('click', async () => {
    await busy([verifySampleBtn, verifyBtn], async () => {
      setStatus(verifyStatusEl, 'Generating a fresh Argon2id sample hash…', 'info');
      try {
        const res = await callWasm('crypto-hash', 'hashPassword', [
          'correct-horse-battery-staple', 'argon2id', 4096, 2, 1, 32, 0,
        ]);
        verifyHashEl.value = res.hash;
        verifyPwEl.value = 'correct-horse-battery-staple';
        inspectVerifyHash();
      } catch {
        verifyHashEl.value = SAMPLE_HASH;
        verifyPwEl.value = 'correct-horse-battery-staple';
        inspectVerifyHash();
      }
    });
  });

  verifyClearBtn.addEventListener('click', () => {
    verifyHashEl.value = '';
    verifyPwEl.value = '';
    parsedSummaryEl.hidden = true;
    verdictEl.hidden = true;
    setStatus(verifyStatusEl, '');
  });

  syncAlgorithmUI();
}

export const mcp = {
  hash: async ({ password = '', algorithm = 'argon2id', memory_kib = 65536, time = 3, threads = 1, key_len = 32, bcrypt_cost = 10 } = {}, lu) => {
    if (!password) throw new Error('password is required');
    if (!lu?.callWasm) throw new Error('WebAssembly runtime is required for password hashing');
    const res = await lu.callWasm('crypto-hash', 'hashPassword', [password, algorithm, memory_kib, time, threads, key_len, bcrypt_cost]);
    return { hash: res.hash, parsed: parseHash(res.hash) };
  },
  verify: async ({ password = '', hash = '' } = {}, lu) => {
    if (!password || !hash) throw new Error('password and hash are required');
    if (!lu?.callWasm) throw new Error('WebAssembly runtime is required for password verification');
    const res = await lu.callWasm('crypto-hash', 'verifyPassword', [password, hash]);
    return { matched: Boolean(res.match), parsed: parseHash(hash) };
  },
  parse: ({ hash = '' } = {}) => parseHash(hash),
};
