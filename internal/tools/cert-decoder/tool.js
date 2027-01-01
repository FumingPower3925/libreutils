// SSL/TLS X.509 Certificate Decoder (pure-JS ASN.1 DER/PEM + Web Crypto fingerprints).

const MAX_INPUT_BYTES = 1024 * 1024;
const MAX_CHAIN_LEN = 32;
const MAX_ASN1_DEPTH = 32;

const SAMPLE_CERT_PEM = `-----BEGIN CERTIFICATE-----
MIICJDCCAcqgAwIBAgIGGis8TV5vMAoGCCqGSM49BAMCMEsxCzAJBgNVBAYTAlVT
MRswGQYDVQQKExJMaWJyZVV0aWxzIEV4YW1wbGUxHzAdBgNVBAMTFmV4YW1wbGUu
bGlicmV1dGlscy5vcmcwHhcNMjYwMTAxMDAwMDAwWhcNMzYwMTAxMDAwMDAwWjBL
MQswCQYDVQQGEwJVUzEbMBkGA1UEChMSTGlicmVVdGlscyBFeGFtcGxlMR8wHQYD
VQQDExZleGFtcGxlLmxpYnJldXRpbHMub3JnMFkwEwYHKoZIzj0CAQYIKoZIzj0D
AQcDQgAEl7ponZZYATm6OGyEAz9Vn15znFoa3/2fP96h3Zn2/xyTbLUzY0caQ928
BJWyKqeZ2KYCF7equvZhPu5K/15ZyKOBmTCBljAOBgNVHQ8BAf8EBAMCBaAwHQYD
VR0lBBYwFAYIKwYBBQUHAwEGCCsGAQUFBwMCMAwGA1UdEwEB/wQCMAAwVwYDVR0R
BFAwToIWZXhhbXBsZS5saWJyZXV0aWxzLm9yZ4IYKi5leGFtcGxlLmxpYnJldXRp
bHMub3JngRRzZWN1cml0eUBleGFtcGxlLm9yZ4cEwAACCjAKBggqhkjOPQQDAgNI
ADBFAiAif6kPO1+lyS2SPYpZPPAP4Rh0wZvDFc3w5PpWi7VRCAIhAMx1P3fNCbha
3bKa9PORi2rtnsTWz1Kdkbq6sxZJYxqI
-----END CERTIFICATE-----`;

const DN_OID_NAMES = {
  '2.5.4.3': 'CN',
  '2.5.4.5': 'SERIALNUMBER',
  '2.5.4.6': 'C',
  '2.5.4.7': 'L',
  '2.5.4.8': 'ST',
  '2.5.4.9': 'STREET',
  '2.5.4.10': 'O',
  '2.5.4.11': 'OU',
  '1.2.840.113549.1.9.1': 'E',
};

const SIG_ALG_OIDS = {
  '1.2.840.113549.1.1.4': 'MD5-RSA',
  '1.2.840.113549.1.1.5': 'SHA1-RSA',
  '1.2.840.113549.1.1.11': 'SHA256-RSA',
  '1.2.840.113549.1.1.12': 'SHA384-RSA',
  '1.2.840.113549.1.1.13': 'SHA512-RSA',
  '1.2.840.113549.1.1.10': 'RSA-PSS',
  '1.2.840.10045.4.1': 'ECDSA-SHA1',
  '1.2.840.10045.4.3.2': 'ECDSA-SHA256',
  '1.2.840.10045.4.3.3': 'ECDSA-SHA384',
  '1.2.840.10045.4.3.4': 'ECDSA-SHA512',
  '1.3.101.112': 'Ed25519',
};

const EC_CURVE_OIDS = {
  '1.2.840.10045.3.1.7': { name: 'P-256', bits: 256 },
  '1.3.132.0.34': { name: 'P-384', bits: 384 },
  '1.3.132.0.35': { name: 'P-521', bits: 521 },
  '1.3.132.0.33': { name: 'P-224', bits: 224 },
};

const KEY_USAGE_NAMES = [
  'Digital Signature',
  'Content Commitment',
  'Key Encipherment',
  'Data Encipherment',
  'Key Agreement',
  'Certificate Sign',
  'CRL Sign',
  'Encipher Only',
  'Decipher Only',
];

const EXT_KEY_USAGE_OIDS = {
  '2.5.29.37.0': 'Any Extended Key Usage',
  '1.3.6.1.5.5.7.3.1': 'Server Auth',
  '1.3.6.1.5.5.7.3.2': 'Client Auth',
  '1.3.6.1.5.5.7.3.3': 'Code Signing',
  '1.3.6.1.5.5.7.3.4': 'Email Protection',
  '1.3.6.1.5.5.7.3.5': 'IPsec End System',
  '1.3.6.1.5.5.7.3.6': 'IPsec Tunnel',
  '1.3.6.1.5.5.7.3.7': 'IPsec User',
  '1.3.6.1.5.5.7.3.8': 'Time Stamping',
  '1.3.6.1.5.5.7.3.9': 'OCSP Signing',
  '1.3.6.1.4.1.311.10.3.3': 'Microsoft SGC',
  '2.16.840.1.113730.4.1': 'Netscape SGC',
};

const utf8Decoder = new TextDecoder('utf-8');
const utf16beDecoder = new TextDecoder('utf-16be');

function colonHex(bytes) {
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0').toUpperCase()).join(':');
}

function bytesEqual(a, b) {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

function decodeBase64Strict(b64) {
  const cleaned = b64.replace(/[\r\n\t ]+/g, '');
  if (!cleaned || cleaned.length % 4 !== 0 || !/^[A-Za-z0-9+/]+={0,2}$/.test(cleaned)) {
    throw new Error('invalid Base64 data in PEM block');
  }
  const binary = atob(cleaned);
  const out = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) out[i] = binary.charCodeAt(i);
  return out;
}

function readTLV(bytes, offset, end, depth = 0) {
  if (depth > MAX_ASN1_DEPTH) throw new Error('ASN.1 nesting depth exceeded');
  if (offset >= end) throw new Error('unexpected end of ASN.1 data');

  const start = offset;
  const tag = bytes[offset++];
  if ((tag & 0x1f) === 0x1f) {
    throw new Error('unsupported high-tag-number ASN.1 encoding');
  }
  if (offset >= end) throw new Error('truncated ASN.1 length');

  let length = bytes[offset++];
  if (length === 0x80) {
    throw new Error('indefinite ASN.1 length is not valid in DER');
  }
  if (length & 0x80) {
    const count = length & 0x7f;
    if (count === 0 || count > 4 || offset + count > end) {
      throw new Error('invalid or truncated ASN.1 length');
    }
    length = 0;
    for (let i = 0; i < count; i++) {
      length = (length * 256) + bytes[offset++];
    }
  }
  if (offset + length > end) {
    throw new Error('truncated ASN.1 element');
  }

  return {
    tag,
    start,
    valueStart: offset,
    valueEnd: offset + length,
    end: offset + length,
    raw: bytes.subarray(start, offset + length),
    value: bytes.subarray(offset, offset + length),
    depth,
  };
}

function readChildren(bytes, node) {
  const items = [];
  let pos = node.valueStart;
  while (pos < node.valueEnd) {
    const child = readTLV(bytes, pos, node.valueEnd, node.depth + 1);
    items.push(child);
    pos = child.end;
  }
  return items;
}

function readOID(value) {
  if (value.length === 0) throw new Error('empty ASN.1 OID');
  const first = value[0];
  const v0 = first < 40 ? 0 : first < 80 ? 1 : 2;
  const v1 = first - v0 * 40;
  const arcs = [v0, v1];
  let acc = 0n;
  let inArc = false;
  for (let i = 1; i < value.length; i++) {
    const b = value[i];
    if (!inArc && b === 0x80) throw new Error('non-canonical OID encoding');
    inArc = true;
    acc = (acc << 7n) | BigInt(b & 0x7f);
    if ((b & 0x80) === 0) {
      arcs.push(acc.toString());
      acc = 0n;
      inArc = false;
    }
  }
  if (inArc) throw new Error('truncated ASN.1 OID');
  return arcs.join('.');
}

function readString(node) {
  switch (node.tag) {
    case 0x1e: // BMPString (UTF-16BE)
      return utf16beDecoder.decode(node.value);
    case 0x1c: { // UniversalString (UTF-32BE)
      let out = '';
      const dv = new DataView(node.value.buffer, node.value.byteOffset, node.value.byteLength);
      for (let i = 0; i + 4 <= node.value.byteLength; i += 4) {
        out += String.fromCodePoint(dv.getUint32(i, false));
      }
      return out;
    }
    default:
      return utf8Decoder.decode(node.value);
  }
}

function readInteger(node) {
  if (node.tag !== 0x02 || node.value.length === 0) {
    throw new Error('expected ASN.1 INTEGER');
  }
  let val = 0;
  for (const b of node.value) val = (val * 256) + b;
  return val;
}

function formatSerial(node) {
  if (node.tag !== 0x02 || node.value.length === 0) {
    throw new Error('invalid certificate serial number');
  }
  let start = 0;
  while (start < node.value.length - 1 && node.value[start] === 0) start++;
  return colonHex(node.value.subarray(start));
}

function parseASN1Time(node) {
  const text = utf8Decoder.decode(node.value);
  let year;
  let month;
  let day;
  let hour;
  let minute;
  let second;
  if (node.tag === 0x17) {
    const m = /^(\d{2})(\d{2})(\d{2})(\d{2})(\d{2})(\d{2})?Z$/.exec(text);
    if (!m) throw new Error(`invalid UTCTime "${text}"`);
    const yy = Number(m[1]);
    year = yy >= 50 ? 1900 + yy : 2000 + yy;
    month = Number(m[2]);
    day = Number(m[3]);
    hour = Number(m[4]);
    minute = Number(m[5]);
    second = m[6] ? Number(m[6]) : 0;
  } else if (node.tag === 0x18) {
    const m = /^(\d{4})(\d{2})(\d{2})(\d{2})(\d{2})(\d{2})(?:\.\d+)?Z$/.exec(text);
    if (!m) throw new Error(`invalid GeneralizedTime "${text}"`);
    year = Number(m[1]);
    month = Number(m[2]);
    day = Number(m[3]);
    hour = Number(m[4]);
    minute = Number(m[5]);
    second = Number(m[6]);
  } else {
    throw new Error('unexpected tag in certificate validity');
  }
  const ms = Date.UTC(year, month - 1, day, hour, minute, second);
  if (!Number.isFinite(ms)) throw new Error(`invalid certificate timestamp "${text}"`);
  const pad2 = (n) => String(n).padStart(2, '0');
  const pad4 = (n) => String(n).padStart(4, '0');
  return {
    iso: `${pad4(year)}-${pad2(month)}-${pad2(day)}T${pad2(hour)}:${pad2(minute)}:${pad2(second)}Z`,
    unix: Math.floor(ms / 1000),
  };
}

function parseName(bytes, node) {
  if (node.tag !== 0x30) throw new Error('expected ASN.1 Name SEQUENCE');
  const rdns = readChildren(bytes, node);
  const parts = [];
  let commonName = '';
  for (const rdn of rdns) {
    if (rdn.tag !== 0x31) throw new Error('expected ASN.1 RDN SET');
    for (const atv of readChildren(bytes, rdn)) {
      if (atv.tag !== 0x30) throw new Error('expected ASN.1 AttributeTypeAndValue');
      const pair = readChildren(bytes, atv);
      if (pair.length < 2 || pair[0].tag !== 0x06) throw new Error('malformed Name attribute');
      const oid = readOID(pair[0].value);
      const val = readString(pair[1]);
      if (oid === '2.5.4.3' && !commonName) commonName = val;
      const label = DN_OID_NAMES[oid] ?? oid;
      parts.push(`${label}=${val}`);
    }
  }
  return {
    formatted: parts.length ? parts.join(', ') : '(empty)',
    commonName,
  };
}

function formatIPv4(bytes) {
  return `${bytes[0]}.${bytes[1]}.${bytes[2]}.${bytes[3]}`;
}

function formatIPv6(bytes) {
  // Check for IPv4-mapped IPv6 (::ffff:a.b.c.d).
  let isV4Mapped = true;
  for (let i = 0; i < 10; i++) if (bytes[i] !== 0) isV4Mapped = false;
  if (isV4Mapped && bytes[10] === 0xff && bytes[11] === 0xff) {
    return formatIPv4(bytes.subarray(12, 16));
  }
  const groups = [];
  for (let i = 0; i < 16; i += 2) {
    groups.push((bytes[i] << 8) | bytes[i + 1]);
  }
  let bestStart = -1;
  let bestLen = 0;
  for (let i = 0; i < 8;) {
    if (groups[i] !== 0) {
      i++;
      continue;
    }
    let j = i;
    while (j < 8 && groups[j] === 0) j++;
    if (j - i > bestLen && j - i > 1) {
      bestStart = i;
      bestLen = j - i;
    }
    i = j;
  }
  const hexGroups = groups.map((g) => g.toString(16));
  if (bestStart === -1) return hexGroups.join(':');
  const left = hexGroups.slice(0, bestStart).join(':');
  const right = hexGroups.slice(bestStart + bestLen).join(':');
  return `${left}::${right}`;
}

function parsePublicKey(bytes, spkiNode) {
  if (spkiNode.tag !== 0x30) throw new Error('expected SubjectPublicKeyInfo SEQUENCE');
  const children = readChildren(bytes, spkiNode);
  if (children.length < 2 || children[0].tag !== 0x30 || children[1].tag !== 0x03) {
    throw new Error('malformed SubjectPublicKeyInfo');
  }
  const algKids = readChildren(bytes, children[0]);
  if (algKids.length < 1 || algKids[0].tag !== 0x06) {
    throw new Error('malformed SubjectPublicKeyInfo algorithm');
  }
  const algOID = readOID(algKids[0].value);
  const bitString = children[1].value;
  if (bitString.length < 1) throw new Error('empty public key BIT STRING');
  const keyBytes = bitString.subarray(1);

  if (algOID === '1.2.840.113549.1.1.1') {
    const rsaSeq = readTLV(keyBytes, 0, keyBytes.length, spkiNode.depth + 1);
    if (rsaSeq.tag !== 0x30) throw new Error('malformed RSA public key');
    const rsaKids = readChildren(keyBytes, rsaSeq);
    if (rsaKids.length < 2 || rsaKids[0].tag !== 0x02) throw new Error('malformed RSA modulus');
    const mod = rsaKids[0].value;
    let start = 0;
    while (start < mod.length && mod[start] === 0) start++;
    const bits = start < mod.length
      ? (mod.length - start - 1) * 8 + (32 - Math.clz32(mod[start]))
      : 0;
    return { algorithm: 'RSA', bits, detail: `RSA (${bits} bits)` };
  }
  if (algOID === '1.2.840.10045.2.1') {
    const curveOID = algKids.length >= 2 && algKids[1].tag === 0x06 ? readOID(algKids[1].value) : '';
    const curve = EC_CURVE_OIDS[curveOID];
    if (curve) {
      return { algorithm: 'ECDSA', bits: curve.bits, detail: `ECDSA ${curve.name} (${curve.bits} bits)` };
    }
    return { algorithm: 'ECDSA', bits: 0, detail: `ECDSA (${curveOID || 'unknown curve'})` };
  }
  if (algOID === '1.3.101.112') {
    return { algorithm: 'Ed25519', bits: 256, detail: 'Ed25519 (256 bits)' };
  }
  return { algorithm: algOID, bits: 0, detail: algOID };
}

function parseExtensions(bytes, extContainer) {
  const result = {
    sans: [],
    keyUsage: [],
    extKeyUsage: [],
    basicConstraints: { present: false, isCA: false, hasMaxPathLen: false, maxPathLen: 0 },
  };
  const wrapper = readChildren(bytes, extContainer);
  if (wrapper.length !== 1 || wrapper[0].tag !== 0x30) {
    throw new Error('malformed certificate extensions');
  }
  const dnsNames = [];
  const ipAddrs = [];
  const emails = [];
  const uris = [];

  for (const ext of readChildren(bytes, wrapper[0])) {
    if (ext.tag !== 0x30) throw new Error('malformed extension entry');
    const fields = readChildren(bytes, ext);
    if (fields.length < 2 || fields[0].tag !== 0x06) throw new Error('malformed extension OID');
    const oid = readOID(fields[0].value);
    const valNode = fields[fields.length - 1];
    if (valNode.tag !== 0x04) throw new Error('malformed extension value');
    const valBytes = valNode.value;

    if (oid === '2.5.29.15') {
      // KeyUsage: BIT STRING
      const bs = readTLV(valBytes, 0, valBytes.length, ext.depth + 1);
      if (bs.tag === 0x03 && bs.value.length >= 1) {
        const unused = bs.value[0];
        const data = bs.value.subarray(1);
        const totalBits = Math.max(0, data.length * 8 - unused);
        for (let bit = 0; bit < KEY_USAGE_NAMES.length && bit < totalBits; bit++) {
          const byteIdx = Math.floor(bit / 8);
          const bitMask = 0x80 >>> (bit % 8);
          if ((data[byteIdx] & bitMask) !== 0) {
            result.keyUsage.push(KEY_USAGE_NAMES[bit]);
          }
        }
      }
    } else if (oid === '2.5.29.19') {
      // BasicConstraints: SEQUENCE { cA BOOLEAN OPTIONAL, pathLenConstraint INTEGER OPTIONAL }
      const seq = readTLV(valBytes, 0, valBytes.length, ext.depth + 1);
      if (seq.tag === 0x30) {
        result.basicConstraints.present = true;
        for (const item of readChildren(valBytes, seq)) {
          if (item.tag === 0x01 && item.value.length === 1) {
            result.basicConstraints.isCA = item.value[0] !== 0;
          } else if (item.tag === 0x02) {
            result.basicConstraints.hasMaxPathLen = true;
            result.basicConstraints.maxPathLen = readInteger(item);
          }
        }
      }
    } else if (oid === '2.5.29.17') {
      // SubjectAltName: SEQUENCE OF GeneralName
      const seq = readTLV(valBytes, 0, valBytes.length, ext.depth + 1);
      if (seq.tag === 0x30) {
        for (const gn of readChildren(valBytes, seq)) {
          if (gn.tag === 0x82) dnsNames.push({ type: 'DNS', value: utf8Decoder.decode(gn.value) });
          else if (gn.tag === 0x81) emails.push({ type: 'Email', value: utf8Decoder.decode(gn.value) });
          else if (gn.tag === 0x86) uris.push({ type: 'URI', value: utf8Decoder.decode(gn.value) });
          else if (gn.tag === 0x87) {
            if (gn.value.length === 4) ipAddrs.push({ type: 'IP', value: formatIPv4(gn.value) });
            else if (gn.value.length === 16) ipAddrs.push({ type: 'IP', value: formatIPv6(gn.value) });
          }
        }
      }
    } else if (oid === '2.5.29.37') {
      // ExtKeyUsage: SEQUENCE OF KeyPurposeId (OID)
      const seq = readTLV(valBytes, 0, valBytes.length, ext.depth + 1);
      if (seq.tag === 0x30) {
        for (const item of readChildren(valBytes, seq)) {
          if (item.tag === 0x06) {
            const ekuOid = readOID(item.value);
            result.extKeyUsage.push(EXT_KEY_USAGE_OIDS[ekuOid] ?? ekuOid);
          }
        }
      }
    }
  }

  result.sans = [...dnsNames, ...ipAddrs, ...emails, ...uris];
  return result;
}

function formatDuration(seconds) {
  const s = Math.abs(seconds);
  if (s < 60) return s === 1 ? '1 second' : `${s} seconds`;
  if (s < 3600) {
    const m = Math.floor(s / 60);
    return m === 1 ? '1 minute' : `${m} minutes`;
  }
  if (s < 86400) {
    const h = Math.floor(s / 3600);
    return h === 1 ? '1 hour' : `${h} hours`;
  }
  const d = Math.floor(s / 86400);
  return d === 1 ? '1 day' : `${d} days`;
}

export function classifyValidity(notBeforeUnix, notAfterUnix, nowUnix) {
  if (nowUnix < notBeforeUnix) {
    return { state: 'not-yet-valid', detail: `Not valid for ${formatDuration(notBeforeUnix - nowUnix)}` };
  }
  if (nowUnix > notAfterUnix) {
    return { state: 'expired', detail: `Expired ${formatDuration(nowUnix - notAfterUnix)} ago` };
  }
  const rem = notAfterUnix - nowUnix;
  if (rem <= 30 * 86400) {
    return { state: 'expiring', detail: `Expires in ${formatDuration(rem)}` };
  }
  return { state: 'valid', detail: `Expires in ${formatDuration(rem)}` };
}

async function parseDERCert(der, nowUnix) {
  const root = readTLV(der, 0, der.length, 0);
  if (root.tag !== 0x30) throw new Error('expected top-level X.509 Certificate SEQUENCE');
  if (root.end !== der.length) throw new Error('trailing bytes after DER certificate');

  const top = readChildren(der, root);
  if (top.length !== 3 || top[0].tag !== 0x30 || top[1].tag !== 0x30 || top[2].tag !== 0x03) {
    throw new Error('malformed X.509 certificate structure');
  }

  const tbs = readChildren(der, top[0]);
  let idx = 0;
  let version = 1;
  if (idx < tbs.length && tbs[idx].tag === 0xa0) {
    const vKids = readChildren(der, tbs[idx]);
    if (vKids.length !== 1 || vKids[0].tag !== 0x02) throw new Error('malformed certificate version');
    version = readInteger(vKids[0]) + 1;
    idx++;
  }
  if (idx + 6 > tbs.length) throw new Error('truncated TBSCertificate fields');

  const serialNumber = formatSerial(tbs[idx++]);
  idx++; // inner signature algorithm
  const issuerNode = tbs[idx++];
  const validityNode = tbs[idx++];
  const subjectNode = tbs[idx++];
  const spkiNode = tbs[idx++];

  const issuer = parseName(der, issuerNode);
  const subject = parseName(der, subjectNode);
  const isSelfSigned = bytesEqual(subjectNode.raw, issuerNode.raw);

  if (validityNode.tag !== 0x30) throw new Error('expected Validity SEQUENCE');
  const valTimes = readChildren(der, validityNode);
  if (valTimes.length !== 2) throw new Error('malformed Validity SEQUENCE');
  const notBefore = parseASN1Time(valTimes[0]);
  const notAfter = parseASN1Time(valTimes[1]);
  const validity = classifyValidity(notBefore.unix, notAfter.unix, nowUnix);

  const pubKey = parsePublicKey(der, spkiNode);

  const sigAlgKids = readChildren(der, top[1]);
  if (sigAlgKids.length < 1 || sigAlgKids[0].tag !== 0x06) {
    throw new Error('malformed signature algorithm');
  }
  const sigAlgOID = readOID(sigAlgKids[0].value);
  const signatureAlgorithm = SIG_ALG_OIDS[sigAlgOID] ?? sigAlgOID;

  let ext = {
    sans: [],
    keyUsage: [],
    extKeyUsage: [],
    basicConstraints: { present: false, isCA: false, hasMaxPathLen: false, maxPathLen: 0 },
  };
  for (; idx < tbs.length; idx++) {
    if (tbs[idx].tag === 0xa3) {
      ext = parseExtensions(der, tbs[idx]);
    }
  }

  const [sha256Buf, sha1Buf] = await Promise.all([
    crypto.subtle.digest('SHA-256', root.raw),
    crypto.subtle.digest('SHA-1', root.raw),
  ]);

  return {
    version,
    serialNumber,
    subject: subject.formatted,
    issuer: issuer.formatted,
    commonName: subject.commonName,
    isSelfSigned,
    notBefore: notBefore.iso,
    notAfter: notAfter.iso,
    notBeforeUnix: notBefore.unix,
    notAfterUnix: notAfter.unix,
    validityState: validity.state,
    validityDetail: validity.detail,
    publicKeyAlgorithm: pubKey.algorithm,
    publicKeyBits: pubKey.bits,
    publicKeyDetail: pubKey.detail,
    signatureAlgorithm,
    sans: ext.sans,
    keyUsage: ext.keyUsage,
    extKeyUsage: ext.extKeyUsage,
    basicConstraints: ext.basicConstraints,
    fingerprintSHA256: colonHex(new Uint8Array(sha256Buf)),
    fingerprintSHA1: colonHex(new Uint8Array(sha1Buf)),
  };
}

export async function parseCertificates(input, nowUnix = Math.floor(Date.now() / 1000)) {
  const bytes = input instanceof Uint8Array ? input : new TextEncoder().encode(String(input ?? ''));
  if (bytes.length > MAX_INPUT_BYTES) {
    throw new Error(`input exceeds maximum size of ${MAX_INPUT_BYTES} bytes`);
  }

  // Detect whether input is PEM text or binary DER.
  let firstNonWs = 0;
  while (firstNonWs < bytes.length && (bytes[firstNonWs] === 0x20 || bytes[firstNonWs] === 0x09 || bytes[firstNonWs] === 0x0a || bytes[firstNonWs] === 0x0d)) {
    firstNonWs++;
  }
  if (firstNonWs >= bytes.length) {
    throw new Error('certificate input is empty');
  }

  if (bytes[firstNonWs] === 0x30) {
    try {
      const cert = await parseDERCert(bytes, nowUnix);
      return [cert];
    } catch (err) {
      throw new Error(`malformed DER certificate: ${err.message}`);
    }
  }

  const text = utf8Decoder.decode(bytes);
  if (!text.includes('-----BEGIN ')) {
    throw new Error('input is neither PEM text nor a DER-encoded X.509 certificate');
  }
  const upper = text.toUpperCase();
  if (upper.includes('PRIVATE KEY-----')) {
    throw new Error('this looks like a private key, not a certificate — never share private keys; paste a public certificate instead');
  }
  if (upper.includes('CERTIFICATE REQUEST-----')) {
    throw new Error('this is a certificate signing request (CSR), not a signed certificate');
  }

  // One linear pass over the text: find each BEGIN line, then the END line
  // that closes it. (A regular expression with a lazy body and a back
  // reference goes quadratic on thousands of BEGIN lines without an END.)
  const certs = [];
  let lastEnd = 0;
  let pos = 0;
  const unclosed = new Set(); // labels already known to have no END line after some point
  for (;;) {
    const begin = text.indexOf('-----BEGIN ', pos);
    if (begin < 0) break;
    pos = begin + 1;
    const labelStart = begin + '-----BEGIN '.length;
    const labelEnd = text.indexOf('-----', labelStart);
    if (labelEnd < 0) break;
    const rawLabel = text.slice(labelStart, labelEnd);
    if (!/^[A-Z0-9 ]+$/.test(rawLabel) || unclosed.has(rawLabel)) continue;
    let bodyStart = labelEnd + 5;
    if (text[bodyStart] === '\r') bodyStart++;
    if (text[bodyStart] !== '\n') continue;
    bodyStart++;
    const endLine = `\n-----END ${rawLabel}-----`;
    const endAt = text.indexOf(endLine, bodyStart);
    if (endAt < 0) {
      unclosed.add(rawLabel);
      continue;
    }
    const body = text.slice(bodyStart, endAt > bodyStart && text[endAt - 1] === '\r' ? endAt - 1 : endAt);
    lastEnd = endAt + endLine.length;
    pos = lastEnd;

    const label = rawLabel.trim().toUpperCase();
    if (label.includes('PRIVATE KEY')) {
      throw new Error('this looks like a private key, not a certificate — never share private keys; paste a public certificate instead');
    }
    if (label !== 'CERTIFICATE' && label !== 'X509 CERTIFICATE' && label !== 'TRUSTED CERTIFICATE') {
      throw new Error(`unsupported PEM block type "${rawLabel.trim()}" (expected CERTIFICATE)`);
    }
    if (certs.length >= MAX_CHAIN_LEN) {
      throw new Error(`certificate chain exceeds maximum of ${MAX_CHAIN_LEN} certificates`);
    }
    let der;
    try {
      der = decodeBase64Strict(body);
    } catch (err) {
      throw new Error(`certificate #${certs.length + 1}: ${err.message}`);
    }
    try {
      certs.push(await parseDERCert(der, nowUnix));
    } catch (err) {
      throw new Error(`certificate #${certs.length + 1}: ${err.message}`);
    }
  }
  if (certs.length === 0) {
    throw new Error('malformed PEM block: missing or corrupted -----BEGIN/END CERTIFICATE-----');
  }
  if (text.slice(lastEnd).includes('-----BEGIN ')) {
    throw new Error('malformed PEM block in certificate chain');
  }
  return certs;
}

export function init(lu) {
  const { $, el, setStatus, bindDropzone, readFile, errorText } = lu;

  const dropEl = $('#cert-drop');
  const fileEl = $('#cert-file');
  const inputEl = $('#cert-input');
  const sampleBtn = $('#cert-sample');
  const clearBtn = $('#cert-clear');
  const statusEl = $('#cert-status');
  const outputEl = $('#cert-output');
  const chainNavEl = $('#cert-chain-nav');
  const validityPillEl = $('#cert-validity-pill');
  const caPillEl = $('#cert-ca-pill');
  const keyPillEl = $('#cert-key-pill');
  const selfSignedPillEl = $('#cert-selfsigned-pill');
  const detailsBodyEl = $('#cert-details-body');
  const sansEl = $('#cert-sans');
  const usagesEl = $('#cert-usages');
  const fpSha256El = $('#cert-fp-sha256');
  const fpSha1El = $('#cert-fp-sha1');

  let decodedChain = [];
  let selectedIndex = 0;
  let decodeSeq = 0;

  function renderSelected() {
    const cert = decodedChain[selectedIndex];
    if (!cert) {
      outputEl.hidden = true;
      return;
    }
    outputEl.hidden = false;

    if (decodedChain.length > 1) {
      chainNavEl.hidden = false;
      chainNavEl.replaceChildren(
        ...decodedChain.map((c, idx) => {
          const role = c.basicConstraints.isCA ? 'CA' : idx === 0 ? 'Leaf' : 'Cert';
          const label = `#${idx + 1} · ${role}${c.commonName ? ` (${c.commonName})` : ''}`;
          return el('button', {
            type: 'button',
            class: 'btn btn-secondary',
            'aria-pressed': String(idx === selectedIndex),
            text: label,
            on: {
              click: () => {
                selectedIndex = idx;
                renderSelected();
              },
            },
          });
        }),
      );
    } else {
      chainNavEl.hidden = true;
      chainNavEl.replaceChildren();
    }

    const pillStateMap = {
      valid: 'ok',
      expiring: 'warn',
      expired: 'error',
      'not-yet-valid': 'warn',
    };
    validityPillEl.dataset.state = pillStateMap[cert.validityState] ?? 'info';
    validityPillEl.textContent = cert.validityDetail;

    caPillEl.dataset.state = cert.basicConstraints.isCA ? 'warn' : 'info';
    caPillEl.textContent = cert.basicConstraints.present
      ? `CA: ${cert.basicConstraints.isCA ? 'true' : 'false'}${cert.basicConstraints.hasMaxPathLen ? ` (max path ${cert.basicConstraints.maxPathLen})` : ''}`
      : 'CA: false (not present)';

    keyPillEl.dataset.state = 'info';
    keyPillEl.textContent = cert.publicKeyDetail;

    selfSignedPillEl.hidden = !cert.isSelfSigned;
    if (cert.isSelfSigned) {
      selfSignedPillEl.textContent = 'Self-signed';
    }

    const bcText = cert.basicConstraints.present
      ? `CA: ${cert.basicConstraints.isCA ? 'true' : 'false'}${cert.basicConstraints.hasMaxPathLen ? `, Max Path Length: ${cert.basicConstraints.maxPathLen}` : ''}`
      : 'Not present (end-entity)';

    const rows = [
      ['Subject', cert.subject],
      ['Issuer', cert.issuer],
      ['Serial Number', cert.serialNumber],
      ['Version', `v${cert.version} (${cert.version - 1})`],
      ['Not Before', cert.notBefore],
      ['Not After', `${cert.notAfter} (${cert.validityDetail})`],
      ['Public Key', cert.publicKeyDetail],
      ['Signature Algorithm', cert.signatureAlgorithm],
      ['Basic Constraints', bcText],
    ];
    detailsBodyEl.replaceChildren(
      ...rows.map(([field, val]) => el('tr', {}, el('th', { scope: 'row', text: field }), el('td', { class: 'mono', text: val }))),
    );

    if (cert.sans.length > 0) {
      sansEl.replaceChildren(
        ...cert.sans.map((san) => el('span', { class: 'cert-tag mono', text: `${san.type}: ${san.value}` })),
      );
    } else {
      sansEl.replaceChildren(el('span', { class: 'hint', text: 'None' }));
    }

    const usageChips = [
      ...cert.keyUsage.map((u) => `Key Usage: ${u}`),
      ...cert.extKeyUsage.map((u) => `EKU: ${u}`),
    ];
    if (usageChips.length > 0) {
      usagesEl.replaceChildren(...usageChips.map((u) => el('span', { class: 'cert-tag', text: u })));
    } else {
      usagesEl.replaceChildren(el('span', { class: 'hint', text: 'None' }));
    }

    fpSha256El.textContent = cert.fingerprintSHA256;
    fpSha1El.textContent = cert.fingerprintSHA1;
  }

  async function decodeBytes(rawInput, sourceName = '') {
    const seq = ++decodeSeq;
    try {
      const certs = await parseCertificates(rawInput);
      if (seq !== decodeSeq) return;
      decodedChain = certs;
      selectedIndex = 0;
      renderSelected();
      const countText = certs.length === 1
        ? `Decoded 1 certificate${certs[0].commonName ? ` (${certs[0].commonName})` : ''}`
        : `Decoded certificate chain (${certs.length} certificates)`;
      const suffix = sourceName ? ` from ${sourceName}.` : '.';
      const anyExpired = certs.some((c) => c.validityState === 'expired');
      setStatus(statusEl, countText + suffix, anyExpired ? 'warn' : 'ok');
    } catch (err) {
      if (seq !== decodeSeq) return;
      decodedChain = [];
      outputEl.hidden = true;
      setStatus(statusEl, errorText(err), 'error');
    }
  }

  inputEl.addEventListener('input', () => {
    if (!inputEl.value.trim()) {
      decodeSeq++;
      decodedChain = [];
      outputEl.hidden = true;
      setStatus(statusEl, '');
      return;
    }
    decodeBytes(inputEl.value);
  });

  bindDropzone(dropEl, fileEl, async (files) => {
    const file = files[0];
    if (!file) return;
    try {
      const bytes = await readFile(file, MAX_INPUT_BYTES);
      // If it looks like PEM text, populate the textarea too so the user can inspect/edit it.
      const head = utf8Decoder.decode(bytes.subarray(0, Math.min(bytes.length, 64)));
      if (head.includes('-----BEGIN ')) {
        inputEl.value = utf8Decoder.decode(bytes);
      } else {
        inputEl.value = '';
      }
      await decodeBytes(bytes, file.name);
    } catch (err) {
      decodedChain = [];
      outputEl.hidden = true;
      setStatus(statusEl, errorText(err), 'error');
    }
  });

  sampleBtn.addEventListener('click', () => {
    inputEl.value = SAMPLE_CERT_PEM;
    decodeBytes(SAMPLE_CERT_PEM);
  });

  clearBtn.addEventListener('click', () => {
    decodeSeq++;
    inputEl.value = '';
    decodedChain = [];
    outputEl.hidden = true;
    setStatus(statusEl, '');
  });
}

export const mcp = {
  decode: async ({ pem = '', input_base64 = '' } = {}) => {
    let input;
    if (pem) input = pem;
    else if (input_base64) {
      const bin = atob(input_base64.trim());
      input = Uint8Array.from(bin, (c) => c.charCodeAt(0));
    } else throw new Error('provide pem or input_base64');
    const certificates = await parseCertificates(input);
    return { count: certificates.length, certificates };
  },
};
