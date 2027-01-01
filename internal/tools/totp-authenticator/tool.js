// TOTP / 2FA Authenticator & otpauth:// URI Inspector.
// Runs locally on Web Crypto HMAC-SHA1 / HMAC-SHA256 / HMAC-SHA512.

const BASE32_ALPHABET = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
const DEFAULT_PERIOD = 30;
const MIN_PERIOD = 1;
const MAX_PERIOD = 86400;
const DEFAULT_DIGITS = 6;
const MIN_SECRET_BITS = 128;

// RFC 4226 / RFC 6238 sample secret ("12345678901234567890").
const SAMPLE_SECRET = 'GEZD GNBV GY3T QOJQ GEZD GNBV GY3T QOJQ';
const SAMPLE_URI = 'otpauth://totp/LibreUtils:alice%40example.com?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=LibreUtils&algorithm=SHA1&digits=6&period=30';

export const ALGORITHMS = ['SHA1', 'SHA256', 'SHA512'];

const WEBCRYPTO_HASH = {
  SHA1: 'SHA-1',
  SHA256: 'SHA-256',
  SHA512: 'SHA-512',
};

export function normalizeAlgorithm(raw) {
  const trimmed = String(raw ?? '').trim();
  const cleaned = trimmed.toUpperCase().replace(/-/g, '');
  if (cleaned === 'SHA1' || cleaned === 'SHA256' || cleaned === 'SHA512') return cleaned;
  throw new Error(`unsupported algorithm "${trimmed}" (use SHA1, SHA256, or SHA512)`);
}

export function decodeSecret(raw) {
  const stripped = String(raw ?? '').replace(/[ \t\r\n-]/g, '').toUpperCase();
  if (!stripped) throw new Error('secret is empty');
  const unpadded = stripped.replace(/=+$/, '');
  const padCount = stripped.length - unpadded.length;
  if (!unpadded) throw new Error('secret contains only padding characters');
  if (unpadded.includes('=')) {
    throw new Error("invalid Base32 secret: padding '=' may only appear at the end");
  }
  if (padCount > 0 && (stripped.length % 8 !== 0 || padCount > 6)) {
    throw new Error("invalid Base32 secret: incorrect '=' padding length");
  }
  for (let i = 0; i < unpadded.length; i++) {
    const ch = unpadded[i];
    if (!BASE32_ALPHABET.includes(ch)) {
      throw new Error(`invalid Base32 character "${ch}" (allowed: A-Z and 2-7)`);
    }
  }
  const rem = unpadded.length % 8;
  if (rem === 1 || rem === 3 || rem === 6) {
    throw new Error(`invalid Base32 length (${unpadded.length} characters)`);
  }
  const outLen = Math.floor((unpadded.length * 5) / 8);
  const bytes = new Uint8Array(outLen);
  let bits = 0;
  let value = 0;
  let index = 0;
  for (let i = 0; i < unpadded.length; i++) {
    value = (value << 5) | BASE32_ALPHABET.indexOf(unpadded[i]);
    bits += 5;
    if (bits >= 8) {
      bits -= 8;
      bytes[index++] = (value >>> bits) & 0xff;
    }
  }
  if (bytes.length === 0) throw new Error('secret decoded to zero bytes');
  return { bytes, canonical: unpadded };
}

export function encodeBase32(bytes) {
  let out = '';
  let bits = 0;
  let value = 0;
  for (const byte of bytes) {
    value = (value << 8) | byte;
    bits += 8;
    while (bits >= 5) {
      bits -= 5;
      out += BASE32_ALPHABET[(value >>> bits) & 0x1f];
    }
  }
  if (bits > 0) {
    out += BASE32_ALPHABET[(value << (5 - bits)) & 0x1f];
  }
  return out;
}

export function randomSecret(byteLen = 20) {
  const bytes = new Uint8Array(byteLen);
  crypto.getRandomValues(bytes);
  return encodeBase32(bytes).replace(/(.{4})(?=.)/g, '$1 ');
}

export function formatCode(code) {
  if (code.length === 6) return `${code.slice(0, 3)} ${code.slice(3)}`;
  if (code.length === 8) return `${code.slice(0, 4)} ${code.slice(4)}`;
  return code;
}

export async function hotp(secretBytes, counter, digits = 6, alg = 'SHA1') {
  if (!(secretBytes instanceof Uint8Array) || secretBytes.length === 0) {
    throw new Error('secret is empty');
  }
  if (digits !== 6 && digits !== 8) {
    throw new Error(`unsupported digit count ${digits} (use 6 or 8)`);
  }
  const normAlg = normalizeAlgorithm(alg);
  const c = BigInt(counter);
  if (c < 0n) throw new Error('counter must not be negative');

  const msg = new Uint8Array(8);
  const view = new DataView(msg.buffer);
  view.setBigUint64(0, c, false);

  const key = await crypto.subtle.importKey(
    'raw',
    secretBytes,
    { name: 'HMAC', hash: { name: WEBCRYPTO_HASH[normAlg] } },
    false,
    ['sign'],
  );
  const mac = new Uint8Array(await crypto.subtle.sign('HMAC', key, msg));
  const offset = mac[mac.length - 1] & 0x0f;
  const binCode =
    (((mac[offset] & 0x7f) << 24) |
      (mac[offset + 1] << 16) |
      (mac[offset + 2] << 8) |
      mac[offset + 3]) >>> 0;
  const mod = digits === 8 ? 100_000_000 : 1_000_000;
  return String(binCode % mod).padStart(digits, '0');
}

export async function totp(secretBytes, unixSec, period = 30, digits = 6, alg = 'SHA1') {
  if (!Number.isInteger(period) || period < MIN_PERIOD || period > MAX_PERIOD) {
    throw new Error(`period must be between ${MIN_PERIOD} and ${MAX_PERIOD} seconds`);
  }
  if (!Number.isFinite(unixSec) || unixSec < 0) {
    throw new Error('timestamp must not be negative');
  }
  const sec = Math.floor(unixSec);
  const counter = Math.floor(sec / period);
  const remaining = period - (sec % period);
  const code = await hotp(secretBytes, counter, digits, alg);
  return { code, counter, remaining };
}

export async function totpWindow(secretBytes, unixSec, period = 30, digits = 6, alg = 'SHA1') {
  const { code: current, counter, remaining } = await totp(secretBytes, unixSec, period, digits, alg);
  const next = await hotp(secretBytes, counter + 1, digits, alg);
  const hasPrevious = counter > 0;
  const previous = hasPrevious ? await hotp(secretBytes, counter - 1, digits, alg) : '';
  return { previous, current, next, counter, remaining, period, hasPrevious };
}

function decodeQueryValue(raw) {
  return decodeURIComponent(raw.replace(/\+/g, '%20'));
}

function parseStrictQuery(rawQuery) {
  const out = {};
  if (!rawQuery) return out;
  for (const part of rawQuery.split('&')) {
    if (!part) continue;
    const eq = part.indexOf('=');
    const rawKey = eq >= 0 ? part.slice(0, eq) : part;
    const rawVal = eq >= 0 ? part.slice(eq + 1) : '';
    let key;
    let val;
    try {
      key = decodeQueryValue(rawKey).trim().toLowerCase();
    } catch {
      throw new Error(`invalid query key "${rawKey}"`);
    }
    try {
      val = decodeQueryValue(rawVal);
    } catch {
      throw new Error(`invalid query value for "${key}"`);
    }
    if (!(key in out)) out[key] = val;
  }
  return out;
}

export function parseURI(raw) {
  const trimmed = String(raw ?? '').trim();
  if (!trimmed) throw new Error('otpauth URI is empty');

  const schemeEnd = trimmed.indexOf('://');
  if (schemeEnd <= 0) {
    const colon = trimmed.indexOf(':');
    const scheme = colon > 0 ? trimmed.slice(0, colon) : '';
    throw new Error(`URI scheme must be otpauth://, got "${scheme}"`);
  }
  const scheme = trimmed.slice(0, schemeEnd);
  if (scheme.toLowerCase() !== 'otpauth') {
    throw new Error(`URI scheme must be otpauth://, got "${scheme}"`);
  }

  let rest = trimmed.slice(schemeEnd + 3);
  const hashIdx = rest.indexOf('#');
  if (hashIdx >= 0) rest = rest.slice(0, hashIdx);
  const qIdx = rest.indexOf('?');
  const rawQuery = qIdx >= 0 ? rest.slice(qIdx + 1) : '';
  const authorityAndPath = qIdx >= 0 ? rest.slice(0, qIdx) : rest;
  const slashIdx = authorityAndPath.indexOf('/');
  const rawHost = slashIdx >= 0 ? authorityAndPath.slice(0, slashIdx) : authorityAndPath;
  const rawPath = slashIdx >= 0 ? authorityAndPath.slice(slashIdx + 1) : '';

  const kind = rawHost.toLowerCase();
  if (kind !== 'totp' && kind !== 'hotp') {
    throw new Error(`unsupported OTP type "${rawHost}" (expected totp or hotp)`);
  }

  let label;
  try {
    label = decodeURIComponent(rawPath);
  } catch {
    throw new Error('invalid percent-encoding in label');
  }

  let labelIssuer = '';
  let account = '';
  const colonIdx = label.indexOf(':');
  if (colonIdx >= 0) {
    labelIssuer = label.slice(0, colonIdx).trim();
    account = label.slice(colonIdx + 1).trim();
  } else {
    account = label.trim();
  }

  const query = parseStrictQuery(rawQuery);
  const warnings = [];
  if (!label.trim()) {
    warnings.push('Label is empty; authenticator apps usually expect an account name.');
  }

  if (!query.secret || !query.secret.trim()) {
    throw new Error('missing required secret parameter');
  }
  let decoded;
  try {
    decoded = decodeSecret(query.secret);
  } catch (err) {
    throw new Error(`invalid secret parameter: ${err.message}`);
  }
  if (decoded.bytes.length * 8 < MIN_SECRET_BITS) {
    warnings.push(`Secret is ${decoded.bytes.length * 8} bits (${decoded.bytes.length} bytes); RFC 4226 recommends at least 128 bits.`);
  }

  const queryIssuer = (query.issuer ?? '').trim();
  let issuer = queryIssuer;
  if (!issuer) {
    issuer = labelIssuer;
  } else if (labelIssuer && labelIssuer !== queryIssuer) {
    warnings.push(`Label issuer "${labelIssuer}" does not match issuer parameter "${queryIssuer}".`);
  }

  let algorithm = 'SHA1';
  if (query.algorithm && query.algorithm.trim()) {
    algorithm = normalizeAlgorithm(query.algorithm);
    if (algorithm !== 'SHA1') {
      warnings.push(`Algorithm ${algorithm} is less widely supported than SHA1 in older authenticator apps.`);
    }
  }

  let digits = DEFAULT_DIGITS;
  if (query.digits && query.digits.trim()) {
    const rawDigits = query.digits.trim();
    if (!/^\d+$/.test(rawDigits)) {
      throw new Error(`unsupported digits parameter "${query.digits}" (use 6 or 8)`);
    }
    const d = Number(rawDigits);
    if (d !== 6 && d !== 8) {
      throw new Error(`unsupported digits parameter "${query.digits}" (use 6 or 8)`);
    }
    digits = d;
    if (digits !== DEFAULT_DIGITS) {
      warnings.push('8-digit codes may not be supported by all authenticator apps.');
    }
  }

  let period = 0;
  let counter = 0;
  if (kind === 'totp') {
    period = DEFAULT_PERIOD;
    if (query.period && query.period.trim()) {
      const rawPeriod = query.period.trim();
      if (!/^-?\d+$/.test(rawPeriod)) {
        throw new Error(`invalid period parameter "${query.period}" (must be between ${MIN_PERIOD} and ${MAX_PERIOD} seconds)`);
      }
      const p = Number(rawPeriod);
      if (!Number.isSafeInteger(p) || p < MIN_PERIOD || p > MAX_PERIOD) {
        throw new Error(`invalid period parameter "${query.period}" (must be between ${MIN_PERIOD} and ${MAX_PERIOD} seconds)`);
      }
      period = p;
      if (period !== DEFAULT_PERIOD) {
        warnings.push(`Non-standard period (${period}s); most authenticator apps expect 30 seconds.`);
      }
    }
    if ('counter' in query) {
      warnings.push('Counter parameter is ignored for TOTP URIs.');
    }
  } else {
    if (!('counter' in query) || !query.counter.trim()) {
      throw new Error('HOTP URI is missing required counter parameter');
    }
    const rawCounter = query.counter.trim();
    if (!/^\d+$/.test(rawCounter)) {
      throw new Error(`invalid counter parameter "${query.counter}" (must be a non-negative integer)`);
    }
    counter = Number(rawCounter);
    if (!Number.isSafeInteger(counter)) {
      throw new Error(`invalid counter parameter "${query.counter}" (must be a non-negative integer)`);
    }
    if ('period' in query) {
      warnings.push('Period parameter is ignored for HOTP URIs.');
    }
  }

  const known = new Set(['secret', 'issuer', 'algorithm', 'digits', 'period', 'counter']);
  const unknown = Object.keys(query).filter((k) => !known.has(k)).sort();
  for (const k of unknown) {
    warnings.push(`Unrecognized parameter "${k}".`);
  }

  return {
    type: kind,
    label,
    issuer,
    account,
    secret: decoded.canonical,
    secretBytes: decoded.bytes.length,
    algorithm,
    digits,
    period,
    counter,
    warnings,
  };
}

export function buildURI({ type = 'totp', issuer = '', account = '', secret = '', algorithm = 'SHA1', digits = 6, period = 30, counter = 0 }) {
  const kind = String(type).trim().toLowerCase();
  if (kind !== 'totp' && kind !== 'hotp') {
    throw new Error(`unsupported OTP type "${type}" (expected totp or hotp)`);
  }
  const { canonical } = decodeSecret(secret);
  const normAlg = algorithm ? normalizeAlgorithm(algorithm) : 'SHA1';
  const d = digits || DEFAULT_DIGITS;
  if (d !== 6 && d !== 8) {
    throw new Error(`unsupported digit count ${d} (use 6 or 8)`);
  }
  const cleanIssuer = String(issuer ?? '').trim();
  const cleanAccount = String(account ?? '').trim() || 'account';
  const labelEncoded = cleanIssuer
    ? `${encodeURIComponent(cleanIssuer)}:${encodeURIComponent(cleanAccount)}`
    : encodeURIComponent(cleanAccount);

  const params = [`secret=${canonical}`];
  if (cleanIssuer) params.push(`issuer=${encodeURIComponent(cleanIssuer)}`);
  params.push(`algorithm=${normAlg}`);
  params.push(`digits=${d}`);

  if (kind === 'totp') {
    const p = period || DEFAULT_PERIOD;
    if (!Number.isInteger(p) || p < MIN_PERIOD || p > MAX_PERIOD) {
      throw new Error(`period must be between ${MIN_PERIOD} and ${MAX_PERIOD} seconds`);
    }
    params.push(`period=${p}`);
  } else {
    const c = Number(counter);
    if (!Number.isInteger(c) || c < 0) {
      throw new Error('counter must be a non-negative integer');
    }
    params.push(`counter=${c}`);
  }

  return `otpauth://${kind}/${labelEncoded}?${params.join('&')}`;
}

export function init(lu) {
  const { $, el, setStatus, copyText, bindTabs, errorText } = lu;

  const modeEl = $('#totp-mode');
  const algEl = $('#totp-alg');
  const secretEl = $('#totp-secret');
  const digitsEl = $('#totp-digits');
  const periodWrap = $('#totp-period-wrap');
  const periodEl = $('#totp-period');
  const counterWrap = $('#totp-counter-wrap');
  const counterEl = $('#totp-counter');
  const counterIncBtn = $('#totp-counter-inc');
  const randomBtn = $('#totp-random');
  const sampleBtn = $('#totp-sample');
  const clearBtn = $('#totp-clear');
  const statusEl = $('#totp-status');
  const stageEl = $('#totp-stage');
  const stageMetaEl = $('#totp-stage-meta');
  const remainingEl = $('#totp-remaining');
  const codeEl = $('#totp-code');
  const copyBtn = $('#totp-copy');
  const timerEl = $('#totp-timer');
  const progressEl = $('#totp-progress');
  const prevLabelEl = $('#totp-prev-label');
  const prevCodeEl = $('#totp-prev-code');
  const currLabelEl = $('#totp-curr-label');
  const currCodeEl = $('#totp-curr-code');
  const nextLabelEl = $('#totp-next-label');
  const nextCodeEl = $('#totp-next-code');
  const issuerEl = $('#totp-issuer');
  const accountEl = $('#totp-account');
  const builtUriEl = $('#totp-built-uri');

  const uriInputEl = $('#totp-uri-input');
  const uriSampleBtn = $('#totp-uri-sample');
  const uriLoadBtn = $('#totp-uri-load');
  const uriClearBtn = $('#totp-uri-clear');
  const uriStatusEl = $('#totp-uri-status');
  const uriResultEl = $('#totp-uri-result');
  const uriMetaEl = $('#totp-uri-meta');
  const uriRemainingEl = $('#totp-uri-remaining');
  const uriCodeEl = $('#totp-uri-code');
  const uriCopyCodeBtn = $('#totp-uri-copy-code');
  const uriWarningsEl = $('#totp-uri-warnings');
  const uriTableEl = $('#totp-uri-table');

  const tabGroup = $('.tab-group');
  bindTabs(tabGroup);

  let currentRawCode = '';
  let inspectedRawCode = '';
  let parsedInspector = null;
  let genSeq = 0;
  let uriSeq = 0;

  function syncModeVisibility() {
    const isTotp = modeEl.value === 'totp';
    periodWrap.hidden = !isTotp;
    counterWrap.hidden = isTotp;
    timerEl.hidden = !isTotp;
    prevLabelEl.textContent = isTotp ? 'Previous' : 'Counter - 1';
    currLabelEl.textContent = isTotp ? 'Current' : 'Current';
    nextLabelEl.textContent = isTotp ? 'Next' : 'Counter + 1';
  }

  async function refreshGenerator() {
    const seq = ++genSeq;
    syncModeVisibility();
    const rawSecret = secretEl.value;
    if (!rawSecret.trim()) {
      stageEl.hidden = true;
      currentRawCode = '';
      builtUriEl.value = '';
      setStatus(statusEl, '');
      return;
    }

    let decoded;
    try {
      decoded = decodeSecret(rawSecret);
    } catch (err) {
      stageEl.hidden = true;
      currentRawCode = '';
      builtUriEl.value = '';
      setStatus(statusEl, errorText(err), 'error');
      return;
    }

    const mode = modeEl.value;
    const alg = algEl.value;
    const digits = Number(digitsEl.value);

    try {
      if (mode === 'totp') {
        const period = Number(periodEl.value);
        if (!Number.isInteger(period) || period < MIN_PERIOD || period > MAX_PERIOD) {
          throw new Error(`period must be an integer between ${MIN_PERIOD} and ${MAX_PERIOD} seconds`);
        }
        const nowSec = Math.floor(Date.now() / 1000);
        const win = await totpWindow(decoded.bytes, nowSec, period, digits, alg);
        if (seq !== genSeq) return;
        currentRawCode = win.current;
        stageEl.hidden = false;
        stageMetaEl.textContent = `TOTP · ${alg} · ${digits} digits · ${period}s`;
        remainingEl.textContent = `${win.remaining}s remaining`;
        codeEl.textContent = formatCode(win.current);
        progressEl.max = period;
        progressEl.value = win.remaining;
        prevCodeEl.textContent = win.hasPrevious ? formatCode(win.previous) : '—';
        currCodeEl.textContent = formatCode(win.current);
        nextCodeEl.textContent = formatCode(win.next);
        builtUriEl.value = buildURI({
          type: 'totp',
          issuer: issuerEl.value,
          account: accountEl.value,
          secret: decoded.canonical,
          algorithm: alg,
          digits,
          period,
        });
      } else {
        const rawCounter = counterEl.value.trim();
        if (!/^\d+$/.test(rawCounter)) {
          throw new Error('counter must be a non-negative integer');
        }
        const counter = Number(rawCounter);
        // The next code is counter + 1, so that must stay an exact integer too.
        if (!Number.isSafeInteger(counter) || counter < 0 || !Number.isSafeInteger(counter + 1)) {
          throw new Error(`counter must be a whole number from 0 to ${Number.MAX_SAFE_INTEGER - 1}`);
        }
        const current = await hotp(decoded.bytes, counter, digits, alg);
        const next = await hotp(decoded.bytes, counter + 1, digits, alg);
        const prev = counter > 0 ? await hotp(decoded.bytes, counter - 1, digits, alg) : '';
        if (seq !== genSeq) return;
        currentRawCode = current;
        stageEl.hidden = false;
        stageMetaEl.textContent = `HOTP · ${alg} · ${digits} digits`;
        remainingEl.textContent = `Counter ${counter}`;
        codeEl.textContent = formatCode(current);
        prevCodeEl.textContent = counter > 0 ? formatCode(prev) : '—';
        currCodeEl.textContent = formatCode(current);
        nextCodeEl.textContent = formatCode(next);
        builtUriEl.value = buildURI({
          type: 'hotp',
          issuer: issuerEl.value,
          account: accountEl.value,
          secret: decoded.canonical,
          algorithm: alg,
          digits,
          counter,
        });
      }
      const bits = decoded.bytes.length * 8;
      if (bits < MIN_SECRET_BITS) {
        setStatus(statusEl, `Active (${bits}-bit secret — RFC 4226 recommends at least 128 bits).`, 'warn');
      } else {
        setStatus(statusEl, `Active (${bits}-bit secret, ${decoded.bytes.length} bytes).`, 'ok');
      }
    } catch (err) {
      if (seq !== genSeq) return;
      stageEl.hidden = true;
      currentRawCode = '';
      builtUriEl.value = '';
      setStatus(statusEl, errorText(err), 'error');
    }
  }

  async function refreshInspectorCode() {
    if (!parsedInspector) return;
    const seq = ++uriSeq;
    const p = parsedInspector;
    try {
      const { bytes } = decodeSecret(p.secret);
      if (p.type === 'totp') {
        const nowSec = Math.floor(Date.now() / 1000);
        const { code, remaining } = await totp(bytes, nowSec, p.period, p.digits, p.algorithm);
        if (seq !== uriSeq) return;
        inspectedRawCode = code;
        uriMetaEl.textContent = `TOTP · ${p.algorithm} · ${p.digits} digits · ${p.period}s`;
        uriRemainingEl.textContent = `${remaining}s remaining`;
        uriCodeEl.textContent = formatCode(code);
      } else {
        const code = await hotp(bytes, p.counter, p.digits, p.algorithm);
        if (seq !== uriSeq) return;
        inspectedRawCode = code;
        uriMetaEl.textContent = `HOTP · ${p.algorithm} · ${p.digits} digits`;
        uriRemainingEl.textContent = `Counter ${p.counter}`;
        uriCodeEl.textContent = formatCode(code);
      }
    } catch (err) {
      if (seq !== uriSeq) return;
      setStatus(uriStatusEl, errorText(err), 'error');
    }
  }

  async function refreshInspector() {
    const raw = uriInputEl.value;
    if (!raw.trim()) {
      parsedInspector = null;
      inspectedRawCode = '';
      uriResultEl.hidden = true;
      uriLoadBtn.disabled = true;
      setStatus(uriStatusEl, '');
      return;
    }

    let parsed;
    try {
      parsed = parseURI(raw);
    } catch (err) {
      parsedInspector = null;
      inspectedRawCode = '';
      uriResultEl.hidden = true;
      uriLoadBtn.disabled = true;
      setStatus(uriStatusEl, errorText(err), 'error');
      return;
    }

    parsedInspector = parsed;
    uriResultEl.hidden = false;
    uriLoadBtn.disabled = false;

    const rows = [
      ['Type', parsed.type.toUpperCase()],
      ['Issuer', parsed.issuer || '—'],
      ['Account', parsed.account || '—'],
      ['Secret (Base32)', `${parsed.secret} (${parsed.secretBytes * 8} bits / ${parsed.secretBytes} bytes)`],
      ['Algorithm', parsed.algorithm],
      ['Digits', String(parsed.digits)],
      parsed.type === 'totp'
        ? ['Period', `${parsed.period} seconds`]
        : ['Counter', String(parsed.counter)],
    ];
    uriTableEl.replaceChildren(
      ...rows.map(([k, v]) => el('tr', {}, el('th', { scope: 'row', text: k }), el('td', { class: 'mono', text: v }))),
    );

    if (parsed.warnings.length > 0) {
      uriWarningsEl.replaceChildren(...parsed.warnings.map((w) => el('li', { text: w })));
      uriWarningsEl.hidden = false;
      setStatus(uriStatusEl, `Parsed ${parsed.type.toUpperCase()} URI with ${parsed.warnings.length} warning${parsed.warnings.length === 1 ? '' : 's'}.`, 'warn');
    } else {
      uriWarningsEl.replaceChildren();
      uriWarningsEl.hidden = true;
      setStatus(uriStatusEl, `Valid ${parsed.type.toUpperCase()} URI.`, 'ok');
    }

    await refreshInspectorCode();
  }

  for (const ctrl of [modeEl, algEl, secretEl, digitsEl, periodEl, counterEl, issuerEl, accountEl]) {
    ctrl.addEventListener('input', refreshGenerator);
    ctrl.addEventListener('change', refreshGenerator);
  }

  counterIncBtn.addEventListener('click', () => {
    const cur = Number(counterEl.value);
    const next = Number.isFinite(cur) && cur >= 0 ? Math.floor(cur) + 1 : 0;
    counterEl.value = String(Number.isSafeInteger(next + 1) ? next : Number.MAX_SAFE_INTEGER - 1);
    refreshGenerator();
  });

  randomBtn.addEventListener('click', () => {
    secretEl.value = randomSecret(20);
    refreshGenerator();
  });

  sampleBtn.addEventListener('click', () => {
    modeEl.value = 'totp';
    algEl.value = 'SHA1';
    digitsEl.value = '6';
    periodEl.value = '30';
    secretEl.value = SAMPLE_SECRET;
    issuerEl.value = 'LibreUtils';
    accountEl.value = 'alice@example.com';
    refreshGenerator();
  });

  clearBtn.addEventListener('click', () => {
    secretEl.value = '';
    issuerEl.value = '';
    accountEl.value = '';
    refreshGenerator();
  });

  copyBtn.addEventListener('click', () => copyText(currentRawCode, copyBtn));
  uriCopyCodeBtn.addEventListener('click', () => copyText(inspectedRawCode, uriCopyCodeBtn));

  uriInputEl.addEventListener('input', refreshInspector);

  uriSampleBtn.addEventListener('click', () => {
    uriInputEl.value = SAMPLE_URI;
    refreshInspector();
  });

  uriClearBtn.addEventListener('click', () => {
    uriInputEl.value = '';
    refreshInspector();
  });

  uriLoadBtn.addEventListener('click', () => {
    if (!parsedInspector) return;
    modeEl.value = parsedInspector.type;
    algEl.value = parsedInspector.algorithm;
    digitsEl.value = String(parsedInspector.digits);
    secretEl.value = parsedInspector.secret;
    issuerEl.value = parsedInspector.issuer;
    accountEl.value = parsedInspector.account;
    if (parsedInspector.type === 'totp') {
      periodEl.value = String(parsedInspector.period);
    } else {
      counterEl.value = String(parsedInspector.counter);
    }
    $('#totp-tab-generate-tab').click();
    refreshGenerator();
  });

  uriLoadBtn.disabled = true;
  syncModeVisibility();

  // Live 1-second tick updates countdowns and rolls codes across step boundaries.
  setInterval(() => {
    if (modeEl.value === 'totp' && secretEl.value.trim()) refreshGenerator();
    if (parsedInspector && parsedInspector.type === 'totp') refreshInspectorCode();
  }, 1000);
}

export const mcp = {
  totp: async ({ secret, unix_sec, period = 30, digits = 6, algorithm = 'SHA1' } = {}) => {
    const { bytes } = decodeSecret(secret);
    const sec = unix_sec !== undefined ? Number(unix_sec) : Math.floor(Date.now() / 1000);
    return totpWindow(bytes, sec, Number(period) || 30, Number(digits) || 6, algorithm || 'SHA1');
  },
  hotp: async ({ secret, counter, digits = 6, algorithm = 'SHA1' } = {}) => {
    if (counter === undefined || counter === null) throw new Error('counter is required');
    const { bytes } = decodeSecret(secret);
    const code = await hotp(bytes, Number(counter), Number(digits) || 6, algorithm || 'SHA1');
    return { code, formatted: formatCode(code), counter: Number(counter) };
  },
  parse_uri: ({ uri } = {}) => parseURI(uri),
  build_uri: ({ type = 'totp', issuer = '', account = '', secret = '', algorithm = 'SHA1', digits = 6, period = 30, counter = 0 } = {}) => ({
    uri: buildURI({ type, issuer, account, secret, algorithm, digits, period, counter }),
  }),
};
