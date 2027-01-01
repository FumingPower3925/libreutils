// Batch Image Format Converter: pure-JS twin of pkg/tools/imgconv plus
// browser Canvas2D batch conversion UI. Zero external dependencies.

export const MAX_DIMENSION = 16384;
export const MAX_PIXELS = 64_000_000;
export const MAX_INPUT_BYTES = 64 * 1024 * 1024;
export const MAX_BATCH_FILES = 200;

const PNG_SIG = new Uint8Array([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]);
const textEncoder = new TextEncoder();
const textDecoder = new TextDecoder('utf-8', { fatal: false });

function bytesEqualAt(data, offset, sig) {
  if (data.length < offset + sig.length) return false;
  for (let i = 0; i < sig.length; i++) {
    if (data[offset + i] !== sig[i]) return false;
  }
  return true;
}

function asciiAt(data, offset, len) {
  if (data.length < offset + len) return '';
  let s = '';
  for (let i = 0; i < len; i++) s += String.fromCharCode(data[offset + i]);
  return s;
}

function isAVIFBrand(data) {
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  let boxSize = view.getUint32(0, false);
  if (boxSize < 12 || boxSize > data.length) boxSize = Math.min(data.length, 64);
  const limit = Math.min(boxSize, 64);
  const major = asciiAt(data, 8, 4);
  if (major === 'avif' || major === 'avis') return true;
  for (let off = 16; off + 4 <= limit; off += 4) {
    const brand = asciiAt(data, off, 4);
    if (brand === 'avif' || brand === 'avis') return true;
  }
  return false;
}

function isTagDelim(ch) {
  return ch === ' ' || ch === '\t' || ch === '\n' || ch === '\r' || ch === '>' || ch === '/';
}

function looksLikeSVG(data) {
  let head = data.subarray(0, Math.min(data.length, 1024));
  if (head.length >= 3 && head[0] === 0xEF && head[1] === 0xBB && head[2] === 0xBF) {
    head = head.subarray(3);
  }
  for (let i = 0; i < head.length; i++) {
    if (head[i] === 0) return false;
  }
  const trimmed = textDecoder.decode(head).trim();
  if (!trimmed || trimmed[0] !== '<') return false;
  const lower = trimmed.toLowerCase();
  if (lower.startsWith('<svg') && (lower.length === 4 || isTagDelim(lower[4]))) return true;
  if (lower.startsWith('<?xml') || lower.startsWith('<!--') || lower.startsWith('<!doctype')) {
    const idx = lower.indexOf('<svg');
    if (idx >= 0 && (idx + 4 === lower.length || isTagDelim(lower[idx + 4]))) return true;
  }
  return false;
}

export function sniffFormat(data) {
  if (!data || data.length === 0) return 'unknown';
  if (bytesEqualAt(data, 0, PNG_SIG)) return 'png';
  if (data.length >= 3 && data[0] === 0xFF && data[1] === 0xD8 && data[2] === 0xFF) return 'jpeg';
  if (data.length >= 12 && asciiAt(data, 0, 4) === 'RIFF' && asciiAt(data, 8, 4) === 'WEBP') return 'webp';
  if (data.length >= 6 && (asciiAt(data, 0, 6) === 'GIF87a' || asciiAt(data, 0, 6) === 'GIF89a')) return 'gif';
  if (data.length >= 12 && asciiAt(data, 4, 4) === 'ftyp' && isAVIFBrand(data)) return 'avif';
  if (data.length >= 26 && data[0] === 0x42 && data[1] === 0x4D) {
    const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
    const dibSize = view.getUint32(14, true);
    if ([12, 40, 52, 56, 108, 124].includes(dibSize)) return 'bmp';
  }
  if (data.length >= 22 && data[0] === 0 && data[1] === 0 && data[2] === 1 && data[3] === 0) {
    const count = data[4] | (data[5] << 8);
    if (count > 0) return 'ico';
  }
  if (looksLikeSVG(data)) return 'svg';
  return 'unknown';
}

export function formatMIME(fmt) {
  const map = {
    png: 'image/png',
    jpeg: 'image/jpeg',
    webp: 'image/webp',
    avif: 'image/avif',
    gif: 'image/gif',
    bmp: 'image/bmp',
    ico: 'image/x-icon',
    svg: 'image/svg+xml',
  };
  return map[fmt] || '';
}

export function formatExt(fmt) {
  const map = {
    png: 'png',
    jpeg: 'jpg',
    webp: 'webp',
    avif: 'avif',
    gif: 'gif',
    bmp: 'bmp',
    ico: 'ico',
    svg: 'svg',
  };
  return map[fmt] || 'bin';
}

export function formatLabel(fmt) {
  const map = {
    png: 'PNG',
    jpeg: 'JPEG',
    webp: 'WebP',
    avif: 'AVIF',
    gif: 'GIF',
    bmp: 'BMP',
    ico: 'ICO',
    svg: 'SVG',
  };
  return map[fmt] || 'Unknown';
}

export function outputFilename(origName, targetFormat) {
  const norm = String(origName || '').trim().replace(/\\/g, '/');
  const parts = norm.split('/').filter(Boolean);
  let base = parts.length ? parts[parts.length - 1] : 'image';
  if (!base || base === '.') base = 'image';
  const dot = base.lastIndexOf('.');
  const stem = dot > 0 ? base.slice(0, dot) : base;
  return `${stem || 'image'}.${formatExt(targetFormat)}`;
}

export function parseHexColor(s) {
  const trimmed = String(s || '').trim();
  if (!/^#[0-9a-fA-F]{6}$/.test(trimmed)) {
    throw new Error('matte color must be a 6-digit hex color like #ffffff');
  }
  return {
    r: parseInt(trimmed.slice(1, 3), 16),
    g: parseInt(trimmed.slice(3, 5), 16),
    b: parseInt(trimmed.slice(5, 7), 16),
    a: 255,
  };
}

export function formatHexColor(c) {
  const hex = (n) => Math.max(0, Math.min(255, n | 0)).toString(16).padStart(2, '0');
  return `#${hex(c.r)}${hex(c.g)}${hex(c.b)}`;
}

export function calculateResize(srcW, srcH, opts = {}) {
  if (!Number.isInteger(srcW) || !Number.isInteger(srcH) || srcW < 1 || srcH < 1 || srcW > MAX_DIMENSION || srcH > MAX_DIMENSION) {
    throw new Error(`source dimensions ${srcW}x${srcH} must be between 1 and ${MAX_DIMENSION} px`);
  }
  const mode = String(opts.mode || 'none').trim().toLowerCase();
  const width = opts.width ?? 0;
  const height = opts.height ?? 0;
  const lockAspect = Boolean(opts.lockAspect);

  if (!mode || mode === 'none') {
    if (srcW * srcH > MAX_PIXELS) {
      throw new Error(`image exceeds the ${MAX_PIXELS / 1_000_000} megapixel limit`);
    }
    return { width: srcW, height: srcH };
  }
  if (!Number.isInteger(width) || !Number.isInteger(height) || width < 0 || height < 0) {
    throw new Error('resize dimensions must be positive');
  }
  if (width > MAX_DIMENSION || height > MAX_DIMENSION) {
    throw new Error(`resize dimensions cannot exceed ${MAX_DIMENSION} px`);
  }

  let outW;
  let outH;
  if (mode === 'fit' || mode === 'contain') {
    if (width === 0 && height === 0) {
      outW = srcW;
      outH = srcH;
    } else {
      let scale;
      if (width > 0 && height > 0) scale = Math.min(width / srcW, height / srcH);
      else if (width > 0) scale = width / srcW;
      else scale = height / srcH;
      if (mode === 'fit' && scale > 1) scale = 1;
      outW = Math.max(1, Math.round(srcW * scale));
      outH = Math.max(1, Math.round(srcH * scale));
    }
  } else if (mode === 'exact') {
    if (width === 0 && height === 0) {
      throw new Error('enter a target width or height');
    }
    if (lockAspect) {
      if (width > 0) {
        outW = width;
        outH = Math.max(1, Math.round((srcH * width) / srcW));
      } else {
        outH = height;
        outW = Math.max(1, Math.round((srcW * height) / srcH));
      }
    } else {
      outW = width > 0 ? width : srcW;
      outH = height > 0 ? height : srcH;
    }
  } else {
    throw new Error(`unsupported resize mode "${opts.mode}"`);
  }

  if (outW < 1 || outH < 1 || outW > MAX_DIMENSION || outH > MAX_DIMENSION) {
    throw new Error(`target dimensions ${outW}x${outH} must be between 1 and ${MAX_DIMENSION} px`);
  }
  if (outW * outH > MAX_PIXELS) {
    throw new Error(`target dimensions ${outW}x${outH} exceed the ${MAX_PIXELS / 1_000_000} megapixel limit`);
  }
  return { width: outW, height: outH };
}

export function encodeBMP(width, height, rgba, bitsPerPixel = 24, matte = { r: 255, g: 255, b: 255, a: 255 }) {
  if (!Number.isInteger(width) || !Number.isInteger(height) || width < 1 || height < 1 || width > MAX_DIMENSION || height > MAX_DIMENSION) {
    throw new Error(`BMP dimensions ${width}x${height} must be between 1 and ${MAX_DIMENSION} px`);
  }
  if (width * height > MAX_PIXELS) {
    throw new Error(`BMP exceeds the ${MAX_PIXELS / 1_000_000} megapixel limit`);
  }
  if (bitsPerPixel !== 24 && bitsPerPixel !== 32) {
    throw new Error(`unsupported BMP bit depth ${bitsPerPixel} (use 24 or 32)`);
  }
  const wantLen = width * height * 4;
  if (!rgba || rgba.length !== wantLen) {
    throw new Error(`RGBA buffer length ${rgba ? rgba.length : 0} does not match ${width}x${height} (${wantLen} bytes)`);
  }

  const bppBytes = bitsPerPixel / 8;
  const rowStride = (width * bppBytes + 3) & ~3;
  const imgSize = rowStride * height;
  const fileSize = 54 + imgSize;

  const out = new Uint8Array(fileSize);
  const view = new DataView(out.buffer);
  out[0] = 0x42; // 'B'
  out[1] = 0x4D; // 'M'
  view.setUint32(2, fileSize, true);
  view.setUint32(10, 54, true);

  view.setUint32(14, 40, true);
  view.setInt32(18, width, true);
  view.setInt32(22, height, true);
  view.setUint16(26, 1, true);
  view.setUint16(28, bitsPerPixel, true);
  view.setUint32(30, 0, true);
  view.setUint32(34, imgSize, true);
  view.setUint32(38, 2835, true);
  view.setUint32(42, 2835, true);

  for (let y = 0; y < height; y++) {
    const srcRow = (height - 1 - y) * width * 4;
    const dstRow = 54 + y * rowStride;
    if (bitsPerPixel === 32) {
      for (let x = 0; x < width; x++) {
        const s = srcRow + x * 4;
        const d = dstRow + x * 4;
        out[d] = rgba[s + 2];
        out[d + 1] = rgba[s + 1];
        out[d + 2] = rgba[s];
        out[d + 3] = rgba[s + 3];
      }
    } else {
      for (let x = 0; x < width; x++) {
        const s = srcRow + x * 4;
        const d = dstRow + x * 3;
        const a = rgba[s + 3];
        if (a === 255) {
          out[d] = rgba[s + 2];
          out[d + 1] = rgba[s + 1];
          out[d + 2] = rgba[s];
        } else if (a === 0) {
          out[d] = matte.b;
          out[d + 1] = matte.g;
          out[d + 2] = matte.r;
        } else {
          const inv = 255 - a;
          out[d] = ((rgba[s + 2] * a + matte.b * inv + 127) / 255) | 0;
          out[d + 1] = ((rgba[s + 1] * a + matte.g * inv + 127) / 255) | 0;
          out[d + 2] = ((rgba[s] * a + matte.r * inv + 127) / 255) | 0;
        }
      }
    }
  }
  return out;
}

export function decodeBMP(data) {
  if (!data || data.length < 54 || data[0] !== 0x42 || data[1] !== 0x4D) {
    throw new Error('not a valid BMP file');
  }
  const view = new DataView(data.buffer, data.byteOffset, data.byteLength);
  const pixelOffset = view.getUint32(10, true);
  const dibSize = view.getUint32(14, true);
  if (dibSize < 40) throw new Error(`unsupported BMP header size ${dibSize}`);
  const rawW = view.getInt32(18, true);
  const rawH = view.getInt32(22, true);
  const planes = view.getUint16(26, true);
  const bpp = view.getUint16(28, true);
  const compression = view.getUint32(30, true);

  if (planes !== 1) throw new Error(`invalid BMP plane count ${planes}`);
  if (bpp !== 24 && bpp !== 32) {
    throw new Error(`unsupported BMP bit depth ${bpp} (only 24-bit and 32-bit are supported)`);
  }
  if (compression !== 0 && !(compression === 3 && bpp === 32)) {
    throw new Error(`unsupported BMP compression method ${compression}`);
  }

  const topDown = rawH < 0;
  const width = rawW;
  const height = topDown ? -rawH : rawH;
  if (width < 1 || height < 1 || width > MAX_DIMENSION || height > MAX_DIMENSION) {
    throw new Error(`BMP dimensions ${width}x${height} must be between 1 and ${MAX_DIMENSION} px`);
  }
  if (width * height > MAX_PIXELS) {
    throw new Error(`BMP exceeds the ${MAX_PIXELS / 1_000_000} megapixel limit`);
  }

  const bppBytes = bpp / 8;
  const rowStride = (width * bppBytes + 3) & ~3;
  if (pixelOffset < 14 + dibSize || pixelOffset > data.length) {
    throw new Error('BMP pixel offset is out of bounds');
  }
  if (pixelOffset + rowStride * height > data.length) {
    throw new Error('BMP pixel data is truncated');
  }

  const rgba = new Uint8Array(width * height * 4);
  for (let y = 0; y < height; y++) {
    const srcY = topDown ? y : (height - 1 - y);
    const srcRow = pixelOffset + srcY * rowStride;
    const dstRow = y * width * 4;
    if (bpp === 32) {
      for (let x = 0; x < width; x++) {
        const s = srcRow + x * 4;
        const d = dstRow + x * 4;
        rgba[d] = data[s + 2];
        rgba[d + 1] = data[s + 1];
        rgba[d + 2] = data[s];
        rgba[d + 3] = data[s + 3];
      }
    } else {
      for (let x = 0; x < width; x++) {
        const s = srcRow + x * 3;
        const d = dstRow + x * 4;
        rgba[d] = data[s + 2];
        rgba[d + 1] = data[s + 1];
        rgba[d + 2] = data[s];
        rgba[d + 3] = 255;
      }
    }
  }
  return { width, height, bitsPerPixel: bpp, rgba };
}

export function buildICO(frames) {
  if (!frames || frames.length === 0) throw new Error('at least one ICO frame is required');
  if (frames.length > 16) throw new Error('too many ICO frames (maximum 16)');

  const dirSize = 6 + frames.length * 16;
  let totalSize = dirSize;
  for (let i = 0; i < frames.length; i++) {
    const f = frames[i];
    if (!Number.isInteger(f.width) || !Number.isInteger(f.height) || f.width < 1 || f.width > 256 || f.height < 1 || f.height > 256) {
      throw new Error(`ICO frame ${i} has invalid dimensions ${f.width}x${f.height}`);
    }
    if (!f.png || f.png.length < 24 || !bytesEqualAt(f.png, 0, PNG_SIG)) {
      throw new Error(`ICO frame ${i} is not a valid PNG`);
    }
    totalSize += f.png.length;
  }

  const out = new Uint8Array(totalSize);
  const view = new DataView(out.buffer);
  view.setUint16(0, 0, true);
  view.setUint16(2, 1, true);
  view.setUint16(4, frames.length, true);

  let dataOff = dirSize;
  for (let i = 0; i < frames.length; i++) {
    const f = frames[i];
    const base = 6 + i * 16;
    out[base] = f.width < 256 ? f.width : 0;
    out[base + 1] = f.height < 256 ? f.height : 0;
    out[base + 2] = 0;
    out[base + 3] = 0;
    view.setUint16(base + 4, 1, true);
    view.setUint16(base + 6, 32, true);
    view.setUint32(base + 8, f.png.length, true);
    view.setUint32(base + 12, dataOff, true);
    out.set(f.png, dataOff);
    dataOff += f.png.length;
  }
  return out;
}

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = i;
    for (let k = 0; k < 8; k++) c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1);
    table[i] = c >>> 0;
  }
  return table;
})();

function crc32(bytes) {
  let c = 0xFFFFFFFF;
  for (let i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xFF] ^ (c >>> 8);
  return (c ^ 0xFFFFFFFF) >>> 0;
}

function assembleZipRecords(prepared) {
  const dosTime = 0;
  const dosDate = (0 << 9) | (1 << 5) | 1;
  let totalLocal = 0;
  let totalCD = 0;
  for (const r of prepared) {
    totalLocal += 30 + r.nameBytes.length + r.payload.length;
    totalCD += 46 + r.nameBytes.length;
  }

  const out = new Uint8Array(totalLocal + totalCD + 22);
  const view = new DataView(out.buffer);
  let pos = 0;
  const offsets = [];

  for (const r of prepared) {
    offsets.push(pos);
    view.setUint32(pos, 0x04034b50, true);
    view.setUint16(pos + 4, 20, true);
    view.setUint16(pos + 6, 0x0800, true);
    view.setUint16(pos + 8, r.method, true);
    view.setUint16(pos + 10, dosTime, true);
    view.setUint16(pos + 12, dosDate, true);
    view.setUint32(pos + 14, r.crc, true);
    view.setUint32(pos + 18, r.payload.length, true);
    view.setUint32(pos + 22, r.rawSize, true);
    view.setUint16(pos + 26, r.nameBytes.length, true);
    view.setUint16(pos + 28, 0, true);
    pos += 30;
    out.set(r.nameBytes, pos);
    pos += r.nameBytes.length;
    out.set(r.payload, pos);
    pos += r.payload.length;
  }

  const cdOffset = pos;
  for (let i = 0; i < prepared.length; i++) {
    const r = prepared[i];
    view.setUint32(pos, 0x02014b50, true);
    view.setUint16(pos + 4, 20, true);
    view.setUint16(pos + 6, 20, true);
    view.setUint16(pos + 8, 0x0800, true);
    view.setUint16(pos + 10, r.method, true);
    view.setUint16(pos + 12, dosTime, true);
    view.setUint16(pos + 14, dosDate, true);
    view.setUint32(pos + 16, r.crc, true);
    view.setUint32(pos + 20, r.payload.length, true);
    view.setUint32(pos + 24, r.rawSize, true);
    view.setUint16(pos + 28, r.nameBytes.length, true);
    view.setUint32(pos + 42, offsets[i], true);
    pos += 46;
    out.set(r.nameBytes, pos);
    pos += r.nameBytes.length;
  }

  const cdSize = pos - cdOffset;
  view.setUint32(pos, 0x06054b50, true);
  view.setUint16(pos + 8, prepared.length, true);
  view.setUint16(pos + 10, prepared.length, true);
  view.setUint32(pos + 12, cdSize, true);
  view.setUint32(pos + 16, cdOffset, true);
  return out;
}

function validateZipEntries(entries) {
  if (!entries || entries.length === 0) throw new Error('at least one ZIP entry is required');
  if (entries.length > MAX_BATCH_FILES) throw new Error(`too many ZIP entries (maximum ${MAX_BATCH_FILES})`);
  const seen = new Set();
  for (const e of entries) {
    if (!e.name || e.name.includes('..') || e.name.startsWith('/') || e.name.includes('\\')) {
      throw new Error(`invalid ZIP entry name "${e.name}"`);
    }
    if (seen.has(e.name)) throw new Error(`duplicate ZIP entry "${e.name}"`);
    seen.add(e.name);
  }
}

export function buildZip(entries) {
  validateZipEntries(entries);
  const prepared = entries.map((e) => ({
    nameBytes: textEncoder.encode(e.name),
    method: 0,
    crc: crc32(e.data),
    rawSize: e.data.length,
    payload: e.data,
  }));
  return assembleZipRecords(prepared);
}

async function deflateRawBytes(data) {
  if (typeof CompressionStream === 'undefined' || data.length === 0) return null;
  try {
    const cs = new CompressionStream('deflate-raw');
    const writer = cs.writable.getWriter();
    writer.write(data);
    writer.close();
    const chunks = [];
    const reader = cs.readable.getReader();
    let total = 0;
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      chunks.push(value);
      total += value.length;
    }
    const out = new Uint8Array(total);
    let off = 0;
    for (const c of chunks) {
      out.set(c, off);
      off += c.length;
    }
    return out;
  } catch {
    return null;
  }
}

export async function buildZipAsync(entries, useDeflate = false) {
  validateZipEntries(entries);
  const prepared = [];
  for (const e of entries) {
    let payload = e.data;
    let method = 0;
    if (useDeflate && e.data.length > 0) {
      const deflated = await deflateRawBytes(e.data);
      if (deflated && deflated.length < e.data.length) {
        payload = deflated;
        method = 8;
      }
    }
    prepared.push({
      nameBytes: textEncoder.encode(e.name),
      method,
      crc: crc32(e.data),
      rawSize: e.data.length,
      payload,
    });
  }
  return assembleZipRecords(prepared);
}

// --- Browser UI & Canvas2D Conversion ----------------------------------------

async function detectAVIFSupport() {
  try {
    const canvas = document.createElement('canvas');
    canvas.width = 2;
    canvas.height = 2;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#c84326';
    ctx.fillRect(0, 0, 2, 2);
    const blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/avif', 0.8));
    return Boolean(blob && blob.type === 'image/avif' && blob.size > 0);
  } catch {
    return false;
  }
}

function canvasToBytes(canvas, mime, quality) {
  return new Promise((resolve, reject) => {
    canvas.toBlob(async (blob) => {
      if (!blob) {
        reject(new Error(`Browser could not encode ${mime}.`));
        return;
      }
      if (mime === 'image/avif' && blob.type !== 'image/avif') {
        reject(new Error('This browser cannot encode AVIF images. Choose WebP, PNG, or JPEG instead.'));
        return;
      }
      resolve(new Uint8Array(await blob.arrayBuffer()));
    }, mime, quality);
  });
}

function decodeViaImageElement(bytes, mime) {
  return new Promise((resolve, reject) => {
    const blob = new Blob([bytes], { type: mime || 'application/octet-stream' });
    const url = URL.createObjectURL(blob);
    const img = new Image();
    img.onload = () => {
      URL.revokeObjectURL(url);
      const w = img.naturalWidth || img.width;
      const h = img.naturalHeight || img.height;
      if (!w || !h) {
        reject(new Error('Image has zero dimensions.'));
        return;
      }
      resolve({ source: img, width: w, height: h });
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error('Image is corrupted or unsupported by this browser.'));
    };
    img.src = url;
  });
}

function rgbaToCanvas(width, height, rgba) {
  const c = document.createElement('canvas');
  c.width = width;
  c.height = height;
  const ctx = c.getContext('2d');
  const imgData = ctx.createImageData(width, height);
  imgData.data.set(rgba);
  ctx.putImageData(imgData, 0, 0);
  return c;
}

async function decodeImageFile(bytes, format) {
  if (format === 'bmp') {
    try {
      const dec = decodeBMP(bytes);
      const canvas = rgbaToCanvas(dec.width, dec.height, dec.rgba);
      return { source: canvas, width: dec.width, height: dec.height };
    } catch {
      return decodeViaImageElement(bytes, 'image/bmp');
    }
  }
  return decodeViaImageElement(bytes, formatMIME(format));
}

function formatDelta(before, after) {
  if (!before || !Number.isFinite(before) || !Number.isFinite(after)) return '0%';
  const diff = after - before;
  const pct = (diff / before) * 100;
  const sign = pct > 0 ? '+' : '';
  return `${sign}${pct.toFixed(1)}%`;
}

function parseOptionalInt(raw) {
  const s = String(raw ?? '').trim();
  if (s === '') return 0;
  if (!/^-?\d+$/.test(s)) return NaN;
  return parseInt(s, 10);
}

function uniqueNames(items) {
  const used = new Map();
  return items.map((item) => {
    const base = item.outName;
    const count = used.get(base) || 0;
    used.set(base, count + 1);
    if (count === 0) return base;
    const dot = base.lastIndexOf('.');
    const stem = dot > 0 ? base.slice(0, dot) : base;
    const ext = dot > 0 ? base.slice(dot) : '';
    return `${stem}-${count + 1}${ext}`;
  });
}

export function init(lu) {
  const { $, el, formatBytes, setStatus, errorText, triggerDownload, bindDropzone, readFile, busy } = lu;

  const drop = $('#iconv-drop');
  const fileInput = $('#iconv-files');
  const statusArea = $('#iconv-status');
  const clearBtn = $('#iconv-clear');
  const queueWrap = $('#iconv-queue-wrap');
  const batchTitle = $('#iconv-batch-title');
  const batchSummary = $('#iconv-batch-summary');
  const tableBody = $('#iconv-table-body');
  const convertBtn = $('#iconv-convert-btn');
  const zipBtn = $('#iconv-download-zip');

  const formatSel = $('#iconv-format');
  const formatNote = $('#iconv-format-note');
  const qualityField = $('#iconv-quality-field');
  const qualityRange = $('#iconv-quality');
  const qualityVal = $('#iconv-quality-value');
  const bmpField = $('#iconv-bmp-field');
  const bmpDepthSel = $('#iconv-bmp-depth');
  const icoField = $('#iconv-ico-field');
  const icoSizesSel = $('#iconv-ico-sizes');
  const matteField = $('#iconv-matte-field');
  const mattePicker = $('#iconv-matte-picker');
  const matteInput = $('#iconv-matte');
  const resizeModeSel = $('#iconv-resize-mode');
  const resizeFields = $('#iconv-resize-fields');
  const widthInput = $('#iconv-width');
  const heightInput = $('#iconv-height');
  const lockAspectBox = $('#iconv-lock-aspect');

  let avifSupported = true;
  let items = [];
  let nextId = 1;

  detectAVIFSupport().then((ok) => {
    avifSupported = ok;
    const opt = formatSel.querySelector('option[value="avif"]');
    if (opt && !ok) opt.textContent = 'AVIF (encoding unsupported in this browser)';
    syncControls();
  });

  function syncControls() {
    const fmt = formatSel.value;
    const isLossy = fmt === 'jpeg' || fmt === 'webp' || fmt === 'avif';
    qualityField.hidden = !isLossy;
    bmpField.hidden = fmt !== 'bmp';
    icoField.hidden = fmt !== 'ico';
    const needsMatte = fmt === 'jpeg' || (fmt === 'bmp' && bmpDepthSel.value === '24');
    matteField.hidden = !needsMatte;
    resizeFields.hidden = resizeModeSel.value === 'none' || fmt === 'ico';

    if (fmt === 'avif' && !avifSupported) {
      formatNote.textContent = 'This browser does not support AVIF canvas encoding. Choose WebP, PNG, or JPEG instead.';
    } else if (fmt === 'ico') {
      formatNote.textContent = 'Builds a PNG-in-ICO bundle (square fitted). EXIF metadata is stripped automatically.';
    } else if (fmt === 'bmp') {
      formatNote.textContent = 'Pure-JS BMP encoder. 24-bit flattens transparency onto the matte color; 32-bit preserves alpha.';
    } else {
      formatNote.textContent = 'Canvas re-encoding automatically strips EXIF and camera metadata.';
    }
  }

  function readSettings() {
    const targetFormat = formatSel.value;
    const quality = Math.max(1, Math.min(100, parseInt(qualityRange.value, 10) || 85));
    const bmpDepth = parseInt(bmpDepthSel.value, 10) === 32 ? 32 : 24;
    const icoMode = icoSizesSel.value;
    const matte = parseHexColor(matteInput.value);

    const mode = targetFormat === 'ico' ? 'none' : resizeModeSel.value;
    let width = 0;
    let height = 0;
    if (mode !== 'none') {
      width = parseOptionalInt(widthInput.value);
      height = parseOptionalInt(heightInput.value);
      if (Number.isNaN(width) || Number.isNaN(height)) {
        throw new Error('Resize width and height must be whole numbers.');
      }
      if (width < 0 || height < 0) {
        throw new Error('Resize dimensions must be positive.');
      }
      if (width > MAX_DIMENSION || height > MAX_DIMENSION) {
        throw new Error(`Resize dimensions cannot exceed ${MAX_DIMENSION} px.`);
      }
      if (mode === 'exact' && width === 0 && height === 0) {
        throw new Error('Enter a target width or height for exact resize.');
      }
    }
    return {
      targetFormat,
      quality,
      bmpDepth,
      icoMode,
      matte,
      resize: { mode, width, height, lockAspect: lockAspectBox.checked },
    };
  }

  function renderQueue() {
    const hasItems = items.length > 0;
    queueWrap.hidden = !hasItems;
    clearBtn.hidden = !hasItems;
    if (!hasItems) {
      tableBody.replaceChildren();
      zipBtn.disabled = true;
      return;
    }

    const doneItems = items.filter((it) => it.outBytes && !it.error);
    const totalBefore = doneItems.reduce((sum, it) => sum + it.bytes.length, 0);
    const totalAfter = doneItems.reduce((sum, it) => sum + it.outBytes.length, 0);

    batchTitle.textContent = `${items.length} ${items.length === 1 ? 'image' : 'images'} queued`;
    if (doneItems.length > 0) {
      batchSummary.textContent = `${doneItems.length}/${items.length} converted · ${formatBytes(totalBefore)} -> ${formatBytes(totalAfter)} (${formatDelta(totalBefore, totalAfter)})`;
    } else {
      const totalRaw = items.reduce((sum, it) => sum + it.bytes.length, 0);
      batchSummary.textContent = `${formatBytes(totalRaw)} total · ready to convert`;
    }
    zipBtn.disabled = doneItems.length === 0;

    const rows = items.map((item) => {
      const srcInfo = `${formatLabel(item.srcFormat)} · ${item.width}x${item.height}`;
      let outInfo = 'Pending';
      let sizeInfo = formatBytes(item.bytes.length);
      if (item.error) {
        outInfo = item.error;
      } else if (item.outBytes) {
        outInfo = `${formatLabel(item.outFormat)} · ${item.outW}x${item.outH}`;
        sizeInfo = `${formatBytes(item.bytes.length)} -> ${formatBytes(item.outBytes.length)} (${formatDelta(item.bytes.length, item.outBytes.length)})`;
      }

      const actions = el('div', { class: 'pdf-file-actions' });
      if (item.outBytes && !item.error) {
        actions.append(
          el('button', {
            type: 'button',
            class: 'btn btn-secondary pdf-mini-btn',
            text: 'Save',
            'aria-label': `Download ${item.outName}`,
            on: { click: () => triggerDownload(item.outName, item.outBytes, formatMIME(item.outFormat)) },
          }),
        );
      }
      actions.append(
        el('button', {
          type: 'button',
          class: 'btn btn-quiet pdf-mini-btn',
          text: 'Remove',
          'aria-label': `Remove ${item.name}`,
          on: {
            click: () => {
              items = items.filter((other) => other.id !== item.id);
              renderQueue();
              if (items.length === 0) setStatus(statusArea, '', 'info');
            },
          },
        }),
      );

      return el('tr', {},
        el('td', { class: 'mono', text: item.outName || item.name }),
        el('td', { text: srcInfo }),
        el('td', { text: outInfo }),
        el('td', { class: 'mono', text: sizeInfo }),
        el('td', {}, actions),
      );
    });
    tableBody.replaceChildren(...rows);
  }

  async function convertOne(item, settings) {
    const fmt = settings.targetFormat;
    if (fmt === 'avif' && !avifSupported) {
      throw new Error('This browser does not support AVIF encoding.');
    }

    if (fmt === 'ico') {
      const sizes = settings.icoMode === 'multi' ? [16, 32, 48, 256] : [parseInt(settings.icoMode, 10) || 256];
      const frames = [];
      for (const side of sizes) {
        const c = document.createElement('canvas');
        c.width = side;
        c.height = side;
        const ctx = c.getContext('2d');
        const scale = Math.min(side / item.width, side / item.height);
        const dw = Math.max(1, Math.round(item.width * scale));
        const dh = Math.max(1, Math.round(item.height * scale));
        const dx = Math.floor((side - dw) / 2);
        const dy = Math.floor((side - dh) / 2);
        ctx.imageSmoothingEnabled = true;
        ctx.imageSmoothingQuality = 'high';
        ctx.drawImage(item.source, dx, dy, dw, dh);
        const pngBytes = await canvasToBytes(c, 'image/png', 1);
        frames.push({ width: side, height: side, png: pngBytes });
      }
      const icoBytes = buildICO(frames);
      const topSide = sizes[sizes.length - 1];
      return { outBytes: icoBytes, outW: topSide, outH: topSide, outFormat: 'ico' };
    }

    const { width: outW, height: outH } = calculateResize(item.width, item.height, settings.resize);
    const canvas = document.createElement('canvas');
    canvas.width = outW;
    canvas.height = outH;
    const ctx = canvas.getContext('2d');
    if (fmt === 'jpeg' || (fmt === 'bmp' && settings.bmpDepth === 24)) {
      ctx.fillStyle = formatHexColor(settings.matte);
      ctx.fillRect(0, 0, outW, outH);
    }
    ctx.imageSmoothingEnabled = true;
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(item.source, 0, 0, outW, outH);

    if (fmt === 'bmp') {
      const imgData = ctx.getImageData(0, 0, outW, outH);
      const bmpBytes = encodeBMP(outW, outH, imgData.data, settings.bmpDepth, settings.matte);
      return { outBytes: bmpBytes, outW, outH, outFormat: 'bmp' };
    }

    const mime = formatMIME(fmt);
    const q = fmt === 'png' ? undefined : settings.quality / 100;
    const outBytes = await canvasToBytes(canvas, mime, q);
    return { outBytes, outW, outH, outFormat: fmt };
  }

  async function runConversion() {
    if (items.length === 0) return;
    let settings;
    try {
      settings = readSettings();
    } catch (err) {
      setStatus(statusArea, errorText(err), 'error');
      return;
    }

    zipBtn.disabled = true;
    await busy([convertBtn, clearBtn], async () => {
      setStatus(statusArea, `Converting ${items.length} ${items.length === 1 ? 'image' : 'images'}...`, 'info');
      let okCount = 0;
      let errCount = 0;
      let firstErr = '';

      for (const item of items) {
        item.error = '';
        item.outBytes = null;
        item.outFormat = settings.targetFormat;
        item.outName = outputFilename(item.name, settings.targetFormat);
        try {
          const res = await convertOne(item, settings);
          item.outBytes = res.outBytes;
          item.outW = res.outW;
          item.outH = res.outH;
          item.outFormat = res.outFormat;
          okCount++;
        } catch (err) {
          item.error = errorText(err);
          if (!firstErr) firstErr = `${item.name}: ${item.error}`;
          errCount++;
        }
      }

      const names = uniqueNames(items);
      items.forEach((it, idx) => { it.outName = names[idx]; });
      renderQueue();

      if (errCount > 0 && okCount === 0) {
        setStatus(statusArea, firstErr || 'Conversion failed.', 'error');
      } else if (errCount > 0) {
        setStatus(statusArea, `Converted ${okCount} of ${items.length} images. ${firstErr}`, 'error');
      } else {
        setStatus(statusArea, `Converted ${okCount} ${okCount === 1 ? 'image' : 'images'} to ${formatLabel(settings.targetFormat)} (EXIF stripped).`, 'ok');
      }
    });
  }

  async function handleFiles(files) {
    const errors = [];
    let added = 0;

    for (const file of files) {
      if (items.length >= MAX_BATCH_FILES) {
        errors.push(`Maximum of ${MAX_BATCH_FILES} files per batch reached.`);
        break;
      }
      try {
        const bytes = await readFile(file, MAX_INPUT_BYTES);
        const fmt = sniffFormat(bytes);
        if (fmt === 'unknown') {
          errors.push(`${file.name}: unsupported or non-image file.`);
          continue;
        }
        const decoded = await decodeImageFile(bytes, fmt);
        if (decoded.width < 1 || decoded.height < 1 || decoded.width > MAX_DIMENSION || decoded.height > MAX_DIMENSION) {
          errors.push(`${file.name}: dimensions ${decoded.width}x${decoded.height} exceed the ${MAX_DIMENSION} px limit.`);
          continue;
        }
        if (decoded.width * decoded.height > MAX_PIXELS) {
          errors.push(`${file.name}: exceeds the ${MAX_PIXELS / 1_000_000} megapixel limit.`);
          continue;
        }
        items.push({
          id: nextId++,
          name: file.name,
          bytes,
          srcFormat: fmt,
          source: decoded.source,
          width: decoded.width,
          height: decoded.height,
          outBytes: null,
          outFormat: formatSel.value,
          outName: outputFilename(file.name, formatSel.value),
          outW: decoded.width,
          outH: decoded.height,
          error: '',
        });
        added++;
      } catch (err) {
        errors.push(`${file.name}: ${errorText(err)}`);
      }
    }

    renderQueue();
    if (added > 0) {
      await runConversion();
      if (errors.length > 0) {
        setStatus(statusArea, `Added ${added} image(s). Skipped: ${errors[0]}`, 'error');
      }
    } else if (errors.length > 0) {
      setStatus(statusArea, errors[0], 'error');
    }
  }

  bindDropzone(drop, fileInput, (files) => { handleFiles(files); });

  formatSel.addEventListener('change', () => {
    syncControls();
    if (items.length > 0) runConversion();
  });
  bmpDepthSel.addEventListener('change', () => {
    syncControls();
    if (items.length > 0) runConversion();
  });
  icoSizesSel.addEventListener('change', () => {
    if (items.length > 0) runConversion();
  });
  qualityRange.addEventListener('input', () => {
    qualityVal.textContent = qualityRange.value;
  });
  qualityRange.addEventListener('change', () => {
    if (items.length > 0) runConversion();
  });
  mattePicker.addEventListener('input', () => {
    matteInput.value = mattePicker.value;
  });
  mattePicker.addEventListener('change', () => {
    if (items.length > 0) runConversion();
  });
  matteInput.addEventListener('change', () => {
    try {
      const c = parseHexColor(matteInput.value);
      const norm = formatHexColor(c);
      matteInput.value = norm;
      mattePicker.value = norm;
      if (items.length > 0) runConversion();
    } catch (err) {
      setStatus(statusArea, errorText(err), 'error');
    }
  });
  resizeModeSel.addEventListener('change', () => {
    syncControls();
    if (items.length > 0 && resizeModeSel.value === 'none') runConversion();
  });

  convertBtn.addEventListener('click', () => { runConversion(); });

  zipBtn.addEventListener('click', async () => {
    const ready = items.filter((it) => it.outBytes && !it.error);
    if (ready.length === 0) return;
    await busy([zipBtn, convertBtn], async () => {
      try {
        const useDeflate = ready.some((it) => it.outFormat === 'bmp');
        const entries = ready.map((it) => ({ name: it.outName, data: it.outBytes }));
        const zipBytes = await buildZipAsync(entries, useDeflate);
        triggerDownload('converted-images.zip', zipBytes, 'application/zip');
        setStatus(statusArea, `Downloaded converted-images.zip (${ready.length} files, ${formatBytes(zipBytes.length)}).`, 'ok');
      } catch (err) {
        setStatus(statusArea, errorText(err), 'error');
      }
    });
  });

  clearBtn.addEventListener('click', () => {
    items = [];
    renderQueue();
    setStatus(statusArea, '', 'info');
  });

  syncControls();
}
