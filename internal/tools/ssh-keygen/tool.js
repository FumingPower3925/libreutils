// SSH Key Generator & Fingerprint Viewer.
// Generates Ed25519, ECDSA (P-256/P-384), and RSA (2048/4096) OpenSSH keypairs
// locally via Web Crypto and inspects OpenSSH public keys (SHA-256, MD5, randomart).

export const ALGORITHMS = ['ed25519', 'ecdsa-p256', 'ecdsa-p384', 'rsa-2048', 'rsa-4096'];

const SAMPLE_PUBLIC_KEY = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl example@libreutils.org';

const textEncoder = new TextEncoder();
const textDecoder = new TextDecoder('utf-8');

function toBase64(bytes) {
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin);
}

function toBase64NoPad(bytes) {
  return toBase64(bytes).replace(/=+$/, '');
}

function fromBase64Strict(b64) {
  if (!b64 || b64.length % 4 !== 0 || !/^[A-Za-z0-9+/]+={0,2}$/.test(b64)) {
    throw new Error('invalid Base64 key data');
  }
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out;
}

function fromBase64URL(s) {
  const std = s.replace(/-/g, '+').replace(/_/g, '/');
  const pad = std.length % 4 === 0 ? '' : '='.repeat(4 - (std.length % 4));
  return fromBase64Strict(std + pad);
}

function concatBytes(...chunks) {
  const total = chunks.reduce((sum, c) => sum + c.length, 0);
  const out = new Uint8Array(total);
  let off = 0;
  for (const c of chunks) {
    out.set(c, off);
    off += c.length;
  }
  return out;
}

function u32be(n) {
  const b = new Uint8Array(4);
  new DataView(b.buffer).setUint32(0, n >>> 0, false);
  return b;
}

function sshString(data) {
  const bytes = typeof data === 'string' ? textEncoder.encode(data) : data;
  return concatBytes(u32be(bytes.length), bytes);
}

function sshMPInt(rawBytes) {
  let start = 0;
  while (start < rawBytes.length && rawBytes[start] === 0) start++;
  if (start === rawBytes.length) return u32be(0);
  const trimmed = rawBytes.subarray(start);
  if ((trimmed[0] & 0x80) !== 0) {
    return concatBytes(u32be(trimmed.length + 1), new Uint8Array([0]), trimmed);
  }
  return concatBytes(u32be(trimmed.length), trimmed);
}

function padLeft(bytes, size) {
  if (bytes.length === size) return bytes;
  if (bytes.length > size) return bytes.subarray(bytes.length - size);
  const out = new Uint8Array(size);
  out.set(bytes, size - bytes.length);
  return out;
}

// RFC 1321 MD5 for legacy OpenSSH MD5 fingerprints (Web Crypto omits MD5).
const MD5_S = [
  7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22,
  5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20,
  4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23,
  6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21,
];
const MD5_K = Array.from({ length: 64 }, (_, i) => Math.floor(Math.abs(Math.sin(i + 1)) * 0x100000000) >>> 0);

export function md5(input) {
  const bitLen = BigInt(input.length) * 8n;
  const padLen = ((56 - ((input.length + 1) % 64)) + 64) % 64;
  const msg = new Uint8Array(input.length + 1 + padLen + 8);
  msg.set(input, 0);
  msg[input.length] = 0x80;
  new DataView(msg.buffer).setBigUint64(msg.length - 8, bitLen, true);

  let a0 = 0x67452301;
  let b0 = 0xefcdab89;
  let c0 = 0x98badcfe;
  let d0 = 0x10325476;
  const view = new DataView(msg.buffer);
  const M = new Uint32Array(16);

  for (let off = 0; off < msg.length; off += 64) {
    for (let i = 0; i < 16; i++) M[i] = view.getUint32(off + i * 4, true);
    let A = a0;
    let B = b0;
    let C = c0;
    let D = d0;
    for (let i = 0; i < 64; i++) {
      let F;
      let g;
      if (i < 16) {
        F = (B & C) | (~B & D);
        g = i;
      } else if (i < 32) {
        F = (D & B) | (~D & C);
        g = (5 * i + 1) & 15;
      } else if (i < 48) {
        F = B ^ C ^ D;
        g = (3 * i + 5) & 15;
      } else {
        F = C ^ (B | ~D);
        g = (7 * i) & 15;
      }
      const sum = (A + F + MD5_K[i] + M[g]) >>> 0;
      const rot = ((sum << MD5_S[i]) | (sum >>> (32 - MD5_S[i]))) >>> 0;
      A = D;
      D = C;
      C = B;
      B = (B + rot) >>> 0;
    }
    a0 = (a0 + A) >>> 0;
    b0 = (b0 + B) >>> 0;
    c0 = (c0 + C) >>> 0;
    d0 = (d0 + D) >>> 0;
  }

  const out = new Uint8Array(16);
  const outView = new DataView(out.buffer);
  outView.setUint32(0, a0, true);
  outView.setUint32(4, b0, true);
  outView.setUint32(8, c0, true);
  outView.setUint32(12, d0, true);
  return out;
}

function colonHexLower(bytes) {
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join(':');
}

function randomartBorder(label, width) {
  const clipped = label.length > width ? label.slice(0, width) : label;
  const left = Math.floor((width - clipped.length) / 2);
  const right = width - clipped.length - left;
  return `+${'-'.repeat(left)}${clipped}${'-'.repeat(right)}+`;
}

export function randomart(digest, alg, bits) {
  const width = 17;
  const height = 9;
  const chars = ' .o+=*BOX@%&#/^SE';
  const field = Array.from({ length: height }, () => new Uint8Array(width));
  let x = 8;
  let y = 4;

  for (const byte of digest) {
    let v = byte;
    for (let step = 0; step < 4; step++) {
      x += (v & 0x01) ? 1 : -1;
      y += (v & 0x02) ? 1 : -1;
      x = Math.max(0, Math.min(width - 1, x));
      y = Math.max(0, Math.min(height - 1, y));
      if (field[y][x] < 14) field[y][x]++;
      v >>>= 2;
    }
  }
  field[4][8] = 15; // S
  field[y][x] = 16; // E

  const lines = [randomartBorder(`[${alg} ${bits}]`, width)];
  for (let row = 0; row < height; row++) {
    let line = '|';
    for (let col = 0; col < width; col++) line += chars[field[row][col]];
    lines.push(`${line}|`);
  }
  lines.push(randomartBorder('[SHA256]', width));
  return lines.join('\n');
}

function createWireReader(bytes) {
  let off = 0;
  return {
    remaining: () => bytes.length - off,
    readString() {
      if (bytes.length - off < 4) throw new Error('unexpected end of SSH key data');
      const len = new DataView(bytes.buffer, bytes.byteOffset + off, 4).getUint32(0, false);
      off += 4;
      if (len > bytes.length - off) throw new Error('truncated SSH wire field');
      const slice = bytes.subarray(off, off + len);
      off += len;
      return slice;
    },
  };
}

export async function inspectPublicKey(raw) {
  const trimmed = String(raw ?? '').trim();
  if (!trimmed) throw new Error('SSH public key is empty');
  if (trimmed.toUpperCase().includes('PRIVATE KEY-----')) {
    throw new Error('this looks like a private key, not an OpenSSH public key — paste a public key line (e.g. ssh-ed25519 AAAA...)');
  }
  if (/[\r\n]/.test(trimmed)) {
    throw new Error('paste a single OpenSSH public key line without line breaks');
  }

  const fields = trimmed.split(/\s+/);
  if (fields.length < 2) {
    throw new Error("malformed OpenSSH public key: expected '<type> <base64> [comment]'");
  }
  const prefixType = fields[0];
  const blob = fromBase64Strict(fields[1]);

  let comment = '';
  if (fields.length >= 3) {
    const idx = trimmed.indexOf(fields[1]);
    if (idx >= 0) comment = trimmed.slice(idx + fields[1].length).trim();
  }

  const reader = createWireReader(blob);
  const innerType = textDecoder.decode(reader.readString());
  if (innerType !== prefixType) {
    throw new Error(`key type mismatch: prefix says "${prefixType}", blob encodes "${innerType}"`);
  }

  let algorithm;
  let bits;
  if (innerType === 'ssh-ed25519') {
    const pub = reader.readString();
    if (pub.length !== 32) {
      throw new Error(`invalid Ed25519 public key length (${pub.length} bytes, expected 32)`);
    }
    algorithm = 'ED25519';
    bits = 256;
  } else if (innerType === 'ecdsa-sha2-nistp256' || innerType === 'ecdsa-sha2-nistp384' || innerType === 'ecdsa-sha2-nistp521') {
    const curve = textDecoder.decode(reader.readString());
    const point = reader.readString();
    const wantCurve = innerType.slice('ecdsa-sha2-'.length);
    if (curve !== wantCurve) {
      throw new Error(`ECDSA curve mismatch: expected "${wantCurve}", got "${curve}"`);
    }
    const curveMeta = {
      nistp256: { len: 65, bits: 256 },
      nistp384: { len: 97, bits: 384 },
      nistp521: { len: 133, bits: 521 },
    }[wantCurve];
    if (point.length !== curveMeta.len || point[0] !== 0x04) {
      throw new Error(`invalid uncompressed ECDSA ${wantCurve} point (${point.length} bytes)`);
    }
    algorithm = 'ECDSA';
    bits = curveMeta.bits;
  } else if (innerType === 'ssh-rsa') {
    const exp = reader.readString();
    const mod = reader.readString();
    if (exp.length === 0 || mod.length === 0) {
      throw new Error('empty RSA key parameter');
    }
    let start = 0;
    while (start < mod.length && mod[start] === 0) start++;
    bits = start < mod.length
      ? (mod.length - start - 1) * 8 + (32 - Math.clz32(mod[start]))
      : 0;
    if (bits < 512) {
      throw new Error(`RSA modulus too small (${bits} bits)`);
    }
    algorithm = 'RSA';
  } else {
    throw new Error(`unsupported SSH key type "${innerType}" (supported: ssh-ed25519, ssh-rsa, ecdsa-sha2-nistp256/384/521)`);
  }

  if (reader.remaining() !== 0) {
    throw new Error(`unexpected trailing bytes in SSH key blob (${reader.remaining()} bytes)`);
  }

  const sha256Digest = new Uint8Array(await crypto.subtle.digest('SHA-256', blob));
  const md5Digest = md5(blob);

  return {
    keyType: innerType,
    algorithm,
    bits,
    comment,
    sha256: `SHA256:${toBase64NoPad(sha256Digest)}`,
    md5: `MD5:${colonHexLower(md5Digest)}`,
    randomart: randomart(sha256Digest, algorithm, bits),
  };
}

function formatOpenSSHPrivateKey(pubBlob, privBody, comment) {
  const checkBytes = new Uint8Array(4);
  crypto.getRandomValues(checkBytes);
  const commentField = sshString(comment);
  const unpadded = concatBytes(checkBytes, checkBytes, privBody, commentField);
  const padLen = (8 - (unpadded.length % 8)) % 8;
  const pad = new Uint8Array(padLen);
  for (let i = 0; i < padLen; i++) pad[i] = i + 1;
  const privSection = concatBytes(unpadded, pad);

  const magic = textEncoder.encode('openssh-key-v1\0');
  const raw = concatBytes(
    magic,
    sshString('none'),
    sshString('none'),
    sshString(new Uint8Array(0)),
    u32be(1),
    sshString(pubBlob),
    sshString(privSection),
  );

  const b64 = toBase64(raw);
  const lines = ['-----BEGIN OPENSSH PRIVATE KEY-----'];
  for (let i = 0; i < b64.length; i += 70) {
    lines.push(b64.slice(i, i + 70));
  }
  lines.push('-----END OPENSSH PRIVATE KEY-----');
  return `${lines.join('\n')}\n`;
}

export async function generateKeyPair(alg, comment = '') {
  const cleanComment = String(comment ?? '').replace(/[\r\n]/g, '').trim();
  let keyType;
  let pubBlob;
  let privBody;
  let filename;

  if (alg === 'ed25519') {
    const kp = await crypto.subtle.generateKey({ name: 'Ed25519' }, true, ['sign', 'verify']);
    const jwk = await crypto.subtle.exportKey('jwk', kp.privateKey);
    const pub = padLeft(fromBase64URL(jwk.x), 32);
    const seed = padLeft(fromBase64URL(jwk.d), 32);
    keyType = 'ssh-ed25519';
    filename = 'id_ed25519';
    pubBlob = concatBytes(sshString(keyType), sshString(pub));
    privBody = concatBytes(sshString(keyType), sshString(pub), sshString(concatBytes(seed, pub)));
  } else if (alg === 'ecdsa-p256' || alg === 'ecdsa-p384') {
    const is384 = alg === 'ecdsa-p384';
    const namedCurve = is384 ? 'P-384' : 'P-256';
    const curveName = is384 ? 'nistp384' : 'nistp256';
    const coordBytes = is384 ? 48 : 32;
    const kp = await crypto.subtle.generateKey({ name: 'ECDSA', namedCurve }, true, ['sign', 'verify']);
    const jwk = await crypto.subtle.exportKey('jwk', kp.privateKey);
    const x = padLeft(fromBase64URL(jwk.x), coordBytes);
    const y = padLeft(fromBase64URL(jwk.y), coordBytes);
    const d = fromBase64URL(jwk.d);
    const point = concatBytes(new Uint8Array([0x04]), x, y);
    keyType = `ecdsa-sha2-${curveName}`;
    filename = 'id_ecdsa';
    pubBlob = concatBytes(sshString(keyType), sshString(curveName), sshString(point));
    privBody = concatBytes(sshString(keyType), sshString(curveName), sshString(point), sshMPInt(d));
  } else if (alg === 'rsa-2048' || alg === 'rsa-4096') {
    const modulusLength = alg === 'rsa-4096' ? 4096 : 2048;
    const kp = await crypto.subtle.generateKey(
      { name: 'RSASSA-PKCS1-v1_5', modulusLength, publicExponent: new Uint8Array([1, 0, 1]), hash: 'SHA-256' },
      true,
      ['sign', 'verify'],
    );
    const jwk = await crypto.subtle.exportKey('jwk', kp.privateKey);
    const n = fromBase64URL(jwk.n);
    const e = fromBase64URL(jwk.e);
    const d = fromBase64URL(jwk.d);
    const qi = fromBase64URL(jwk.qi);
    const p = fromBase64URL(jwk.p);
    const q = fromBase64URL(jwk.q);
    keyType = 'ssh-rsa';
    filename = 'id_rsa';
    pubBlob = concatBytes(sshString(keyType), sshMPInt(e), sshMPInt(n));
    privBody = concatBytes(
      sshString(keyType),
      sshMPInt(n),
      sshMPInt(e),
      sshMPInt(d),
      sshMPInt(qi),
      sshMPInt(p),
      sshMPInt(q),
    );
  } else {
    throw new Error(`unsupported SSH key algorithm "${alg}"`);
  }

  const publicKey = `${keyType} ${toBase64(pubBlob)}${cleanComment ? ` ${cleanComment}` : ''}`;
  const privateKey = formatOpenSSHPrivateKey(pubBlob, privBody, cleanComment);
  const info = await inspectPublicKey(publicKey);
  return { publicKey, privateKey, filename, info };
}

export function init(lu) {
  const { $, el, setStatus, busy, triggerDownload, bindTabs, errorText } = lu;

  const algEl = $('#ssh-alg');
  const commentEl = $('#ssh-comment');
  const genBtn = $('#ssh-generate');
  const genStatusEl = $('#ssh-gen-status');
  const genResultEl = $('#ssh-gen-result');
  const pubOutEl = $('#ssh-pub-out');
  const privOutEl = $('#ssh-priv-out');
  const pubDownloadBtn = $('#ssh-pub-download');
  const privDownloadBtn = $('#ssh-priv-download');
  const genSha256El = $('#ssh-gen-sha256');
  const genMd5El = $('#ssh-gen-md5');
  const genArtEl = $('#ssh-gen-art');

  const inspectInputEl = $('#ssh-inspect-input');
  const inspectSampleBtn = $('#ssh-inspect-sample');
  const inspectClearBtn = $('#ssh-inspect-clear');
  const inspectStatusEl = $('#ssh-inspect-status');
  const inspectResultEl = $('#ssh-inspect-result');
  const inspectTableEl = $('#ssh-inspect-table');
  const inspectSha256El = $('#ssh-inspect-sha256');
  const inspectMd5El = $('#ssh-inspect-md5');
  const inspectArtEl = $('#ssh-inspect-art');

  bindTabs($('.tab-group'));

  let lastPair = null;
  let inspectSeq = 0;

  genBtn.addEventListener('click', async () => {
    await busy([genBtn, algEl, commentEl], async () => {
      setStatus(genStatusEl, 'Generating key pair locally…', 'info');
      try {
        const pair = await generateKeyPair(algEl.value, commentEl.value);
        lastPair = pair;
        pubOutEl.value = pair.publicKey;
        privOutEl.value = pair.privateKey;
        genSha256El.textContent = pair.info.sha256;
        genMd5El.textContent = pair.info.md5;
        genArtEl.textContent = pair.info.randomart;
        genResultEl.hidden = false;
        setStatus(genStatusEl, `Generated ${pair.info.algorithm} (${pair.info.bits}-bit) SSH key pair locally.`, 'ok');
      } catch (err) {
        lastPair = null;
        genResultEl.hidden = true;
        setStatus(genStatusEl, errorText(err), 'error');
      }
    });
  });

  pubDownloadBtn.addEventListener('click', () => {
    if (!lastPair) return;
    triggerDownload(`${lastPair.filename}.pub`, `${lastPair.publicKey}\n`, 'text/plain;charset=utf-8');
  });

  privDownloadBtn.addEventListener('click', () => {
    if (!lastPair) return;
    triggerDownload(lastPair.filename, lastPair.privateKey, 'application/octet-stream');
  });

  async function runInspect() {
    const seq = ++inspectSeq;
    const raw = inspectInputEl.value;
    if (!raw.trim()) {
      inspectResultEl.hidden = true;
      setStatus(inspectStatusEl, '');
      return;
    }
    try {
      const info = await inspectPublicKey(raw);
      if (seq !== inspectSeq) return;
      const rows = [
        ['Key Type', info.keyType],
        ['Algorithm', info.algorithm],
        ['Bit Length', `${info.bits} bits`],
        ['Comment', info.comment || '—'],
      ];
      inspectTableEl.replaceChildren(
        ...rows.map(([k, v]) => el('tr', {}, el('th', { scope: 'row', text: k }), el('td', { class: 'mono', text: v }))),
      );
      inspectSha256El.textContent = info.sha256;
      inspectMd5El.textContent = info.md5;
      inspectArtEl.textContent = info.randomart;
      inspectResultEl.hidden = false;
      setStatus(inspectStatusEl, `Valid ${info.algorithm} (${info.bits}-bit) OpenSSH public key.`, 'ok');
    } catch (err) {
      if (seq !== inspectSeq) return;
      inspectResultEl.hidden = true;
      setStatus(inspectStatusEl, errorText(err), 'error');
    }
  }

  inspectInputEl.addEventListener('input', runInspect);

  inspectSampleBtn.addEventListener('click', () => {
    inspectInputEl.value = SAMPLE_PUBLIC_KEY;
    runInspect();
  });

  inspectClearBtn.addEventListener('click', () => {
    inspectSeq++;
    inspectInputEl.value = '';
    inspectResultEl.hidden = true;
    setStatus(inspectStatusEl, '');
  });
}

export const mcp = {
  generate: async ({ algorithm = 'ed25519', comment = '', inline_private = false } = {}) => {
    const pair = await generateKeyPair(algorithm || 'ed25519', comment || '');
    const out = {
      public_key: pair.publicKey, key_type: pair.info.keyType, algorithm: pair.info.algorithm,
      bits: pair.info.bits, fingerprint_sha256: pair.info.sha256, fingerprint_md5: pair.info.md5, randomart: pair.info.randomart,
    };
    if (inline_private) out.private_key = pair.privateKey;
    return out;
  },
  inspect: async ({ public_key = '' } = {}) => {
    if (!public_key || !String(public_key).trim()) throw new Error('public_key is required in browser mode');
    return inspectPublicKey(public_key);
  },
};
