// Image Compressor v2.
//
// Standard browser-native codecs (JPEG, WebP, AVIF-in, SVG rasterization, and
// runtime-detected native AVIF-out) run directly via canvas/createImageBitmap
// without downloading WebAssembly. Animated/static GIF optimization, lossy
// RGBA palette-quantized PNG, TIFF, BMP and ICO lazy-load the pure-Go TinyGo
// module (image-compressor.wasm) in a Web Worker.

export const MAX_FILE_BYTES = 64 * 1024 * 1024;
export const MAX_PIXELS = 64_000_000;
export const DEFAULT_QUALITY = 82;
const BATCH_PREVIEW_LIMIT = 10;

export const FORMATS = {
  webp: { id: 'webp', label: 'WebP', mime: 'image/webp', extension: 'webp', lossy: true, engine: 'canvas' },
  jpeg: { id: 'jpeg', label: 'JPEG', mime: 'image/jpeg', extension: 'jpg', lossy: true, engine: 'canvas' },
  png:  { id: 'png',  label: 'PNG',  mime: 'image/png',  extension: 'png',  lossy: true, engine: 'wasm' },
  gif:  { id: 'gif',  label: 'GIF',  mime: 'image/gif',  extension: 'gif',  lossy: true, engine: 'wasm' },
  ico:  { id: 'ico',  label: 'ICO',  mime: 'image/x-icon', extension: 'ico', lossy: true, engine: 'wasm' },
  bmp:  { id: 'bmp',  label: 'BMP',  mime: 'image/bmp',  extension: 'bmp',  lossy: false, engine: 'wasm' },
  avif: { id: 'avif', label: 'AVIF', mime: 'image/avif', extension: 'avif', lossy: true, engine: 'canvas' },
};

const INPUT_LABELS = {
  jpeg: 'JPEG',
  png: 'PNG',
  webp: 'WebP',
  gif: 'GIF',
  avif: 'AVIF',
  bmp: 'BMP',
  tiff: 'TIFF',
  ico: 'ICO',
  svg: 'SVG',
};

// fitDimensions scales width×height down, keeping the proportions, to fit
// within maxWidth×maxHeight. A bound of zero is ignored and nothing is ever
// enlarged. Matches pkg/tools/imagecompress.FitDimensions.
export function fitDimensions(width, height, maxWidth, maxHeight) {
  let scale = 1;
  if (maxWidth > 0 && width > maxWidth) scale = Math.min(scale, maxWidth / width);
  if (maxHeight > 0 && height > maxHeight) scale = Math.min(scale, maxHeight / height);
  if (scale >= 1) return [width, height];
  let w = Math.min(Math.max(1, Math.floor(width * scale + 0.5)), width);
  let h = Math.min(Math.max(1, Math.floor(height * scale + 0.5)), height);
  if (maxWidth > 0) w = Math.min(w, maxWidth);
  if (maxHeight > 0) h = Math.min(h, maxHeight);
  return [w, h];
}

function paletteColorsForQuality(quality) {
  if (quality >= 90) return 256;
  if (quality >= 75) return 128 + Math.trunc(((quality - 75) * 128) / 15);
  if (quality >= 50) return 64 + Math.trunc(((quality - 50) * 64) / 25);
  if (quality >= 25) return 32 + Math.trunc(((quality - 25) * 32) / 25);
  if (quality >= 1) return 16 + Math.trunc(((quality - 1) * 16) / 24);
  return 16;
}

// pngColorsForQuality mirrors pkg/tools/imagecompress.PNGColorsForQuality.
// Returns 0 for lossless (quality >= 100).
export function pngColorsForQuality(quality) {
  const q = quality <= 0 ? DEFAULT_QUALITY : quality;
  if (q >= 100) return 0;
  return paletteColorsForQuality(q);
}

// gifColorsForQuality mirrors pkg/tools/imagecompress.GIFColorsForQuality.
export function gifColorsForQuality(quality) {
  const q = quality <= 0 ? DEFAULT_QUALITY : quality;
  return paletteColorsForQuality(Math.min(q, 100));
}

// extensionFor names a file after what was actually produced.
export function extensionFor(mime) {
  return Object.values(FORMATS).find((format) => format.mime === mime)?.extension ?? 'png';
}

export function outputName(name, mime) {
  const dot = name.lastIndexOf('.');
  return `${dot > 0 ? name.slice(0, dot) : name}-compressed.${extensionFor(mime)}`;
}

// changeText says how the new size compares with the old one.
export function changeText(originalSize, newSize) {
  if (newSize === originalSize || !originalSize) return 'the same size';
  const percent = Math.round((Math.abs(originalSize - newSize) / originalSize) * 100);
  return `${percent < 1 ? 'less than 1' : percent}% ${newSize < originalSize ? 'smaller' : 'larger'}`;
}

export function shortSavings(originalSize, newSize) {
  if (newSize === originalSize || !originalSize) return '0%';
  const percent = Math.round((Math.abs(originalSize - newSize) / originalSize) * 100);
  const label = percent < 1 ? '<1' : String(percent);
  return newSize < originalSize ? `−${label}%` : `+${label}%`;
}

// detectInputFormat sniffs the file header first, falling back to MIME/extension
// for text-based SVG and ISO-BMFF AVIF containers.
export function detectInputFormat(bytes, file = { name: '', type: '' }) {
  if (bytes.length >= 8
    && bytes[0] === 0x89 && bytes[1] === 0x50 && bytes[2] === 0x4e && bytes[3] === 0x47
    && bytes[4] === 0x0d && bytes[5] === 0x0a && bytes[6] === 0x1a && bytes[7] === 0x0a) {
    return 'png';
  }
  if (bytes.length >= 3 && bytes[0] === 0xff && bytes[1] === 0xd8 && bytes[2] === 0xff) {
    return 'jpeg';
  }
  if (bytes.length >= 6
    && bytes[0] === 0x47 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x38
    && (bytes[4] === 0x37 || bytes[4] === 0x39) && bytes[5] === 0x61) {
    return 'gif';
  }
  if (bytes.length >= 12
    && bytes[0] === 0x52 && bytes[1] === 0x49 && bytes[2] === 0x46 && bytes[3] === 0x46
    && bytes[8] === 0x57 && bytes[9] === 0x45 && bytes[10] === 0x42 && bytes[11] === 0x50) {
    return 'webp';
  }
  if (bytes.length >= 26 && bytes[0] === 0x42 && bytes[1] === 0x4d) {
    return 'bmp';
  }
  if (bytes.length >= 4
    && ((bytes[0] === 0x49 && bytes[1] === 0x49 && bytes[2] === 42 && bytes[3] === 0)
      || (bytes[0] === 0x4d && bytes[1] === 0x4d && bytes[2] === 0 && bytes[3] === 42))) {
    return 'tiff';
  }
  if (bytes.length >= 22 && bytes[0] === 0 && bytes[1] === 0 && bytes[2] === 1 && bytes[3] === 0
    && (bytes[4] | (bytes[5] << 8)) > 0) {
    return 'ico';
  }
  if (bytes.length >= 12 && bytes[4] === 0x66 && bytes[5] === 0x74 && bytes[6] === 0x79 && bytes[7] === 0x70) {
    const brand = String.fromCharCode(bytes[8], bytes[9], bytes[10], bytes[11]);
    if (brand === 'avif' || brand === 'avis') return 'avif';
  }
  const mime = (file.type || '').toLowerCase();
  const ext = (file.name || '').toLowerCase().split('.').pop();
  if (mime === 'image/svg+xml' || ext === 'svg') return 'svg';
  if (mime === 'image/avif' || ext === 'avif') return 'avif';
  if (bytes.length > 4) {
    const head = new TextDecoder().decode(bytes.subarray(0, Math.min(256, bytes.length))).trimStart();
    if (head.startsWith('<svg') || (head.startsWith('<?xml') && head.includes('<svg'))) return 'svg';
  }
  return '';
}

export function resolveTargetFormat(inputFormat, requested, avifSupported = false) {
  if (requested && requested !== 'auto') return FORMATS[requested] ?? FORMATS.png;
  switch (inputFormat) {
    case 'jpeg': return FORMATS.jpeg;
    case 'webp': return FORMATS.webp;
    case 'gif':  return FORMATS.gif;
    case 'ico':  return FORMATS.ico;
    case 'bmp':  return FORMATS.bmp;
    case 'avif': return avifSupported ? FORMATS.avif : FORMATS.webp;
    case 'png':
    case 'tiff':
    case 'svg':
    default:     return FORMATS.png;
  }
}

// --- Zero-dependency store-mode ZIP builder ---------------------------------

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = i;
    for (let k = 0; k < 8; k++) c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
    table[i] = c >>> 0;
  }
  return table;
})();

function crc32(bytes) {
  let c = 0xffffffff;
  for (let i = 0; i < bytes.length; i++) {
    c = CRC_TABLE[(c ^ bytes[i]) & 0xff] ^ (c >>> 8);
  }
  return (c ^ 0xffffffff) >>> 0;
}

function uniqueZipName(name, used) {
  const clean = name.replace(/[\\/]/g, '_');
  if (!used.has(clean)) {
    used.add(clean);
    return clean;
  }
  const dot = clean.lastIndexOf('.');
  const stem = dot > 0 ? clean.slice(0, dot) : clean;
  const ext = dot > 0 ? clean.slice(dot) : '';
  for (let n = 2; ; n++) {
    const candidate = `${stem} (${n})${ext}`;
    if (!used.has(candidate)) {
      used.add(candidate);
      return candidate;
    }
  }
}

// buildStoreZip packs [{ name, data: Uint8Array }] into a standard uncompressed
// (store-mode) ZIP archive with UTF-8 filenames and IEEE CRC-32 checksums.
export function buildStoreZip(entries) {
  const encoder = new TextEncoder();
  const used = new Set();
  const now = new Date();
  const dosTime = ((now.getHours() & 0x1f) << 11) | ((now.getMinutes() & 0x3f) << 5) | ((now.getSeconds() >> 1) & 0x1f);
  const dosDate = (((Math.max(1980, now.getFullYear()) - 1980) & 0x7f) << 9) | (((now.getMonth() + 1) & 0x0f) << 5) | (now.getDate() & 0x1f);

  const prepared = entries.map((entry) => {
    const nameBytes = encoder.encode(uniqueZipName(entry.name, used));
    const data = entry.data instanceof Uint8Array ? entry.data : new Uint8Array(entry.data);
    return { nameBytes, data, crc: crc32(data) };
  });

  let localTotal = 0;
  let centralTotal = 0;
  for (const item of prepared) {
    localTotal += 30 + item.nameBytes.length + item.data.length;
    centralTotal += 46 + item.nameBytes.length;
  }

  const out = new Uint8Array(localTotal + centralTotal + 22);
  const view = new DataView(out.buffer);
  let offset = 0;
  const offsets = [];

  for (const item of prepared) {
    offsets.push(offset);
    view.setUint32(offset, 0x04034b50, true);
    view.setUint16(offset + 4, 20, true);        // version needed
    view.setUint16(offset + 6, 0x0800, true);    // UTF-8 flag
    view.setUint16(offset + 8, 0, true);         // method 0 (store)
    view.setUint16(offset + 10, dosTime, true);
    view.setUint16(offset + 12, dosDate, true);
    view.setUint32(offset + 14, item.crc, true);
    view.setUint32(offset + 18, item.data.length, true);
    view.setUint32(offset + 22, item.data.length, true);
    view.setUint16(offset + 26, item.nameBytes.length, true);
    view.setUint16(offset + 28, 0, true);
    out.set(item.nameBytes, offset + 30);
    offset += 30 + item.nameBytes.length;
    out.set(item.data, offset);
    offset += item.data.length;
  }

  const centralStart = offset;
  for (let i = 0; i < prepared.length; i++) {
    const item = prepared[i];
    view.setUint32(offset, 0x02014b50, true);
    view.setUint16(offset + 4, 20, true);
    view.setUint16(offset + 6, 20, true);
    view.setUint16(offset + 8, 0x0800, true);
    view.setUint16(offset + 10, 0, true);
    view.setUint16(offset + 12, dosTime, true);
    view.setUint16(offset + 14, dosDate, true);
    view.setUint32(offset + 16, item.crc, true);
    view.setUint32(offset + 20, item.data.length, true);
    view.setUint32(offset + 24, item.data.length, true);
    view.setUint16(offset + 28, item.nameBytes.length, true);
    view.setUint16(offset + 30, 0, true);
    view.setUint16(offset + 32, 0, true);
    view.setUint16(offset + 34, 0, true);
    view.setUint16(offset + 36, 0, true);
    view.setUint32(offset + 38, 0, true);
    view.setUint32(offset + 42, offsets[i], true);
    out.set(item.nameBytes, offset + 46);
    offset += 46 + item.nameBytes.length;
  }

  view.setUint32(offset, 0x06054b50, true);
  view.setUint16(offset + 4, 0, true);
  view.setUint16(offset + 6, 0, true);
  view.setUint16(offset + 8, prepared.length, true);
  view.setUint16(offset + 10, prepared.length, true);
  view.setUint32(offset + 12, centralTotal, true);
  view.setUint32(offset + 16, centralStart, true);
  view.setUint16(offset + 20, 0, true);
  return out;
}

// --- Browser canvas & WASM compression pipelines ----------------------------

function readBound(input) {
  const value = Number.parseInt(input.value, 10);
  return Number.isFinite(value) && value > 0 ? value : 0;
}

function probe(url) {
  return new Promise((resolve, reject) => {
    const image = new Image();
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error('This file is not an image your browser can read.'));
    image.src = url;
  });
}

function detectAvifEncode() {
  return new Promise((resolve) => {
    const canvas = document.createElement('canvas');
    canvas.width = 2;
    canvas.height = 2;
    const ctx = canvas.getContext('2d');
    if (!ctx) {
      resolve(false);
      return;
    }
    ctx.fillStyle = '#000';
    ctx.fillRect(0, 0, 2, 2);
    canvas.toBlob((blob) => {
      canvas.width = 0;
      canvas.height = 0;
      resolve(Boolean(blob && blob.type === 'image/avif' && blob.size > 0));
    }, 'image/avif', 0.8);
  });
}

function canvasToBlob(canvas, mime, quality) {
  return new Promise((resolve) => {
    canvas.toBlob(resolve, mime, quality);
  });
}

async function rgbaToBlob(rgba, width, height, mime, quality) {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  try {
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('Your browser could not prepare a canvas of this size.');
    if (mime === FORMATS.jpeg.mime) {
      const tmp = document.createElement('canvas');
      tmp.width = width;
      tmp.height = height;
      try {
        tmp.getContext('2d').putImageData(new ImageData(new Uint8ClampedArray(rgba.buffer, rgba.byteOffset, rgba.byteLength), width, height), 0, 0);
        ctx.fillStyle = '#fff';
        ctx.fillRect(0, 0, width, height);
        ctx.drawImage(tmp, 0, 0);
      } finally {
        tmp.width = 0;
        tmp.height = 0;
      }
    } else {
      ctx.putImageData(new ImageData(new Uint8ClampedArray(rgba.buffer, rgba.byteOffset, rgba.byteLength), width, height), 0, 0);
    }
    const blob = await canvasToBlob(canvas, mime, quality);
    if (!blob) throw new Error('Your browser could not encode this image. Try a smaller size.');
    return blob;
  } finally {
    canvas.width = 0;
    canvas.height = 0;
  }
}

async function decodeToCanvas(file, inputFormat, { maxWidth, maxHeight }) {
  const url = URL.createObjectURL(file);
  const canvas = document.createElement('canvas');
  let bitmap = null;
  try {
    const image = await probe(url);
    let width = image.naturalWidth;
    let height = image.naturalHeight;
    if (inputFormat === 'svg' && (!width || !height)) {
      width = maxWidth || 512;
      height = maxHeight || 512;
    }
    if (!width || !height) throw new Error('This image has no size.');
    if (width > MAX_PIXELS / height) {
      throw new Error(`The image is ${width}×${height} pixels; the limit is ${MAX_PIXELS / 1_000_000} megapixels.`);
    }
    if (inputFormat !== 'svg' && globalThis.createImageBitmap) {
      bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' }).catch(() => null);
    }
    const source = bitmap ?? image;
    const sourceWidth = bitmap ? bitmap.width : width;
    const sourceHeight = bitmap ? bitmap.height : height;
    const [targetW, targetH] = fitDimensions(sourceWidth, sourceHeight, maxWidth, maxHeight);
    canvas.width = targetW;
    canvas.height = targetH;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('Your browser could not prepare a canvas of this size.');
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(source, 0, 0, targetW, targetH);
    const imageData = ctx.getImageData(0, 0, targetW, targetH);
    return {
      rgba: new Uint8Array(imageData.data.buffer),
      width: targetW,
      height: targetH,
      origWidth: sourceWidth,
      origHeight: sourceHeight,
    };
  } finally {
    bitmap?.close();
    URL.revokeObjectURL(url);
    canvas.width = 0;
    canvas.height = 0;
  }
}

async function compressCanvas(file, inputFormat, format, { quality, maxWidth, maxHeight }) {
  const url = URL.createObjectURL(file);
  const canvas = document.createElement('canvas');
  let bitmap = null;
  try {
    const image = await probe(url);
    let width = image.naturalWidth;
    let height = image.naturalHeight;
    if (inputFormat === 'svg' && (!width || !height)) {
      width = maxWidth || 512;
      height = maxHeight || 512;
    }
    if (!width || !height) throw new Error('This image has no size.');
    if (width > MAX_PIXELS / height) {
      throw new Error(`The image is ${width}×${height} pixels; the limit is ${MAX_PIXELS / 1_000_000} megapixels.`);
    }
    if (inputFormat !== 'svg' && globalThis.createImageBitmap) {
      bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' }).catch(() => null);
    }
    const source = bitmap ?? image;
    const sourceWidth = bitmap ? bitmap.width : width;
    const sourceHeight = bitmap ? bitmap.height : height;
    const [targetW, targetH] = fitDimensions(sourceWidth, sourceHeight, maxWidth, maxHeight);
    canvas.width = targetW;
    canvas.height = targetH;

    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error('Your browser could not prepare a canvas of this size.');
    if (format.mime === FORMATS.jpeg.mime) {
      ctx.fillStyle = '#fff';
      ctx.fillRect(0, 0, targetW, targetH);
    }
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(source, 0, 0, targetW, targetH);

    const blob = await canvasToBlob(canvas, format.mime, format.lossy ? quality / 100 : undefined);
    if (!blob) throw new Error('Your browser could not encode this image. Try a smaller size.');
    return {
      blob,
      mime: blob.type || format.mime,
      formatId: Object.values(FORMATS).find((f) => f.mime === (blob.type || format.mime))?.id ?? format.id,
      width: targetW,
      height: targetH,
      origWidth: sourceWidth,
      origHeight: sourceHeight,
      frames: 1,
      colors: 0,
      beforeBlob: file,
      fallback: blob.type !== format.mime,
    };
  } finally {
    bitmap?.close();
    URL.revokeObjectURL(url);
    canvas.width = 0;
    canvas.height = 0;
  }
}

async function compressOne(lu, file, { requestedFormat, quality, maxWidth, maxHeight, icoSize, avifSupported }) {
  if (file.size > MAX_FILE_BYTES) {
    throw new Error(`The image is larger than ${MAX_FILE_BYTES / 1024 / 1024} MiB.`);
  }
  const raw = new Uint8Array(await file.arrayBuffer());
  const inputFormat = detectInputFormat(raw, file);
  const target = resolveTargetFormat(inputFormat, requestedFormat, avifSupported);

  let effMaxW = maxWidth;
  let effMaxH = maxHeight;
  if (target.id === 'ico' && effMaxW === 0 && effMaxH === 0 && icoSize > 0) {
    effMaxW = icoSize;
    effMaxH = icoSize;
  }

  // Browser-native output path (WebP, JPEG, native AVIF).
  if (target.engine === 'canvas') {
    if (inputFormat === 'tiff') {
      // Chromium cannot natively display or decode TIFF: decode in TinyGo WASM
      // once, produce a previewable PNG Before-blob and encode via canvas.
      const copy = raw.slice();
      const decoded = await lu.callWasm('image-compressor', 'decode', [copy, effMaxW, effMaxH], { transfer: [copy.buffer] });
      const blob = await rgbaToBlob(decoded.rgba, decoded.width, decoded.height, target.mime, target.lossy ? quality / 100 : undefined);
      const beforeBlob = await rgbaToBlob(decoded.rgba, decoded.width, decoded.height, FORMATS.png.mime, undefined);
      return {
        blob,
        mime: blob.type || target.mime,
        formatId: Object.values(FORMATS).find((f) => f.mime === (blob.type || target.mime))?.id ?? target.id,
        inputFormat: decoded.format || 'tiff',
        width: decoded.width,
        height: decoded.height,
        origWidth: decoded.origWidth,
        origHeight: decoded.origHeight,
        frames: decoded.frames || 1,
        colors: 0,
        beforeBlob,
        fallback: blob.type !== target.mime,
      };
    }
    try {
      const done = await compressCanvas(file, inputFormat, target, { quality, maxWidth: effMaxW, maxHeight: effMaxH });
      return { ...done, inputFormat: inputFormat || 'image' };
    } catch (canvasErr) {
      // Fallback for BMP/ICO variants the browser canvas could not probe.
      if (inputFormat === 'ico' || inputFormat === 'bmp') {
        const copy = raw.slice();
        const decoded = await lu.callWasm('image-compressor', 'decode', [copy, effMaxW, effMaxH], { transfer: [copy.buffer] });
        const blob = await rgbaToBlob(decoded.rgba, decoded.width, decoded.height, target.mime, target.lossy ? quality / 100 : undefined);
        const beforeBlob = await rgbaToBlob(decoded.rgba, decoded.width, decoded.height, FORMATS.png.mime, undefined);
        return {
          blob,
          mime: blob.type || target.mime,
          formatId: Object.values(FORMATS).find((f) => f.mime === (blob.type || target.mime))?.id ?? target.id,
          inputFormat: decoded.format || inputFormat,
          width: decoded.width,
          height: decoded.height,
          origWidth: decoded.origWidth,
          origHeight: decoded.origHeight,
          frames: decoded.frames || 1,
          colors: 0,
          beforeBlob,
          fallback: blob.type !== target.mime,
        };
      }
      throw canvasErr;
    }
  }

  // Pure-Go TinyGo WASM output path (quantized/lossless PNG, animated/static GIF, ICO, BMP).
  const goReadable = ['jpeg', 'png', 'gif', 'webp', 'bmp', 'tiff', 'ico'].includes(inputFormat);

  let beforeBlob = file;
  if (inputFormat === 'tiff') {
    const previewBytes = raw.slice();
    const decoded = await lu.callWasm('image-compressor', 'decode', [previewBytes, 1600, 1600], { transfer: [previewBytes.buffer] });
    beforeBlob = await rgbaToBlob(decoded.rgba, decoded.width, decoded.height, FORMATS.png.mime, undefined);
  }

  if (goReadable) {
    try {
      const payload = raw.slice();
      const res = await lu.callWasm(
        'image-compressor',
        'compress',
        [payload, target.id, quality, effMaxW, effMaxH],
        { transfer: [payload.buffer] },
      );
      const blob = new Blob([res.data], { type: res.mime });
      return {
        blob,
        mime: res.mime,
        formatId: res.format,
        inputFormat,
        width: res.width,
        height: res.height,
        origWidth: res.origWidth,
        origHeight: res.origHeight,
        frames: res.frames || 1,
        colors: res.colors || 0,
        beforeBlob,
        fallback: false,
      };
    } catch (wasmErr) {
      // Animated/extended WebP fallback: decode frame via browser canvas and
      // hand pixels to Go encodeRGBA.
      if (inputFormat !== 'webp') throw wasmErr;
    }
  }

  // Browser-decoded input (AVIF, SVG, or fallback WebP) -> TinyGo encodeRGBA.
  const decoded = await decodeToCanvas(file, inputFormat, { maxWidth: effMaxW, maxHeight: effMaxH });
  const rgba = decoded.rgba;
  const res = await lu.callWasm(
    'image-compressor',
    'encodeRGBA',
    [rgba, decoded.width, decoded.height, target.id, quality, target.id === 'ico' ? effMaxW : 0, target.id === 'ico' ? effMaxH : 0],
    { transfer: [rgba.buffer] },
  );
  const blob = new Blob([res.data], { type: res.mime });
  return {
    blob,
    mime: res.mime,
    formatId: res.format,
    inputFormat: inputFormat || 'image',
    width: res.width,
    height: res.height,
    origWidth: decoded.origWidth,
    origHeight: decoded.origHeight,
    frames: res.frames || 1,
    colors: res.colors || 0,
    beforeBlob,
    fallback: false,
  };
}

// --- UI wiring --------------------------------------------------------------

export function init(lu) {
  const { $, el } = lu;
  const zone = $('#ic-drop');
  const fileInput = $('#ic-file');
  const clearBtn = $('#ic-clear');
  const formatSelect = $('#ic-format');
  const qualityInput = $('#ic-quality');
  const qualityValue = $('#ic-quality-value');
  const qualityHint = $('#ic-quality-hint');
  const icoField = $('#ic-ico-field');
  const icoSizeSelect = $('#ic-ico-size');
  const maxWidthInput = $('#ic-max-width');
  const maxHeightInput = $('#ic-max-height');
  const status = $('#ic-status');

  const batchBox = $('#ic-batch');
  const batchTitle = $('#ic-batch-title');
  const batchSummary = $('#ic-batch-summary');
  const queueBody = $('#ic-queue');
  const batchPager = $('#ic-batch-pager');
  const batchMore = $('#ic-batch-more');
  const batchToggle = $('#ic-batch-toggle');
  const downloadZipBtn = $('#ic-download-zip');

  const resultBox = $('#ic-result');
  const resultName = $('#ic-result-name');
  const resultMeta = $('#ic-result-meta');
  const stats = $('#ic-stats');
  const beforeImg = $('#ic-before');
  const beforeMeta = $('#ic-before-meta');
  const previewImg = $('#ic-preview');
  const afterMeta = $('#ic-after-meta');
  const downloadBtn = $('#ic-download');

  const modal = $('#ic-modal');
  const modalName = $('#ic-modal-name');
  const modalMeta = $('#ic-modal-meta');
  const modalStats = $('#ic-modal-stats');
  const modalBeforeImg = $('#ic-modal-before');
  const modalBeforeMeta = $('#ic-modal-before-meta');
  const modalPreviewImg = $('#ic-modal-preview');
  const modalAfterMeta = $('#ic-modal-after-meta');
  const modalDownloadBtn = $('#ic-modal-download');
  const modalCloseBtn = $('#ic-modal-close');

  const optionControls = [formatSelect, qualityInput, icoSizeSelect, maxWidthInput, maxHeightInput];

  let files = [];
  let items = []; // [{ file, ok, error, name, blob, beforeBlob, mime, formatId, inputFormat, width, height, origWidth, origHeight, frames, colors, fallback }]
  let activeIndex = -1;
  let showAllRows = false;
  let working = false;
  let again = false;
  let avifSupported = false;
  let singleUrls = [];
  let modalUrls = [];

  const revokeUrls = (list, imgA, imgB) => {
    for (const url of list) URL.revokeObjectURL(url);
    list.length = 0;
    imgA.removeAttribute('src');
    imgB.removeAttribute('src');
  };

  const syncControls = () => {
    const fmt = formatSelect.value;
    const q = Number(qualityInput.value);
    icoField.hidden = fmt !== 'ico';

    if (fmt === 'bmp') {
      qualityInput.disabled = true;
      qualityValue.textContent = 'n/a';
      qualityHint.textContent = 'BMP is uncompressed; quality does not apply.';
      return;
    }

    qualityInput.disabled = false;
    if (fmt === 'png') {
      const colors = pngColorsForQuality(q);
      qualityValue.textContent = colors === 0 ? '100 · lossless' : `${q} · ${colors} colors`;
      qualityHint.textContent = colors === 0
        ? '100% writes lossless PNG with maximum deflate compression.'
        : `Palette-quantized RGBA PNG (up to ${colors} colors, full 8-bit transparency kept). Set 100 for lossless.`;
    } else if (fmt === 'gif') {
      const colors = gifColorsForQuality(q);
      qualityValue.textContent = `${q} · ${colors} colors`;
      qualityHint.textContent = `Optimizes animated and static GIFs with a ${colors}-color global palette and delta frame cropping.`;
    } else if (fmt === 'ico') {
      const colors = pngColorsForQuality(q);
      qualityValue.textContent = colors === 0 ? '100 · lossless' : `${q} · ${colors} colors`;
      qualityHint.textContent = 'Square PNG-in-ICO favicon (up to 256×256 px). Quality 1–99 quantizes; 100 is lossless.';
    } else if (fmt === 'jpeg') {
      qualityValue.textContent = String(q);
      qualityHint.textContent = 'Controls JPEG lossy compression. Transparent areas turn white.';
    } else if (fmt === 'webp') {
      qualityValue.textContent = String(q);
      qualityHint.textContent = 'Controls WebP lossy compression while keeping transparency.';
    } else if (fmt === 'avif') {
      qualityValue.textContent = String(q);
      qualityHint.textContent = 'Controls browser-native AVIF compression.';
    } else {
      const colors = pngColorsForQuality(q);
      qualityValue.textContent = String(q);
      qualityHint.textContent = colors === 0
        ? 'Keeps each image format. PNG is lossless at 100%; GIFs keep animation.'
        : `Keeps each image format. PNG uses up to ${colors} RGBA colors (100% = lossless); GIFs keep animation.`;
    }
  };

  const populateCompare = (item, targets, urlList) => {
    revokeUrls(urlList, targets.beforeImg, targets.previewImg);
    const beforeUrl = URL.createObjectURL(item.beforeBlob);
    const afterUrl = URL.createObjectURL(item.blob);
    urlList.push(beforeUrl, afterUrl);
    targets.beforeImg.src = beforeUrl;
    targets.previewImg.src = afterUrl;

    const inLabel = INPUT_LABELS[item.inputFormat] || 'Image';
    const outLabel = FORMATS[item.formatId]?.label || item.formatId.toUpperCase();
    const resized = item.width !== item.origWidth || item.height !== item.origHeight;
    const details = [
      resized ? `${item.origWidth}×${item.origHeight} → ${item.width}×${item.height}` : `${item.width}×${item.height}`,
      item.frames > 1 ? `${item.frames} frames` : '',
      item.colors > 0 ? `${item.colors} colors` : (item.formatId === 'png' ? 'lossless' : ''),
    ].filter(Boolean).join(' · ');

    targets.name.textContent = item.file.name;
    targets.meta.textContent = `${inLabel} → ${outLabel} · ${details}`;
    targets.beforeMeta.textContent = `${inLabel} · ${lu.formatBytes(item.file.size)}`;
    targets.afterMeta.textContent = `${outLabel} · ${lu.formatBytes(item.blob.size)}`;

    const larger = item.blob.size > item.file.size;
    const stat = (term, value, trend) => el('div', { class: 'stat', data: trend ? { trend } : {} },
      el('dt', { text: term }), el('dd', { text: value }));
    targets.stats.replaceChildren(
      stat('Original', lu.formatBytes(item.file.size)),
      stat('Result', lu.formatBytes(item.blob.size)),
      stat('Savings', changeText(item.file.size, item.blob.size), larger ? 'up' : 'down'),
      stat('Details', details),
    );
  };

  const singleTargets = {
    name: resultName,
    meta: resultMeta,
    stats,
    beforeImg,
    beforeMeta,
    previewImg,
    afterMeta,
  };

  const modalTargets = {
    name: modalName,
    meta: modalMeta,
    stats: modalStats,
    beforeImg: modalBeforeImg,
    beforeMeta: modalBeforeMeta,
    previewImg: modalPreviewImg,
    afterMeta: modalAfterMeta,
  };

  const syncActiveRow = () => {
    for (const row of queueBody.querySelectorAll('tr')) {
      row.dataset.active = String(modal.open && Number(row.dataset.index) === activeIndex);
    }
  };

  const openModalPreview = (index) => {
    const item = items[index];
    if (!item || !item.ok) return;
    activeIndex = index;
    populateCompare(item, modalTargets, modalUrls);
    if (!modal.open) modal.showModal();
    syncActiveRow();
  };

  const closeModal = () => {
    if (modal.open) modal.close();
  };

  modal.addEventListener('close', () => {
    revokeUrls(modalUrls, modalBeforeImg, modalPreviewImg);
    activeIndex = -1;
    syncActiveRow();
  });

  // Clicking the modal backdrop closes the hovering dialog cleanly.
  modal.addEventListener('click', (event) => {
    if (event.target === modal) modal.close();
  });

  const renderBatch = () => {
    if (items.length < 2) {
      batchBox.hidden = true;
      queueBody.replaceChildren();
      return;
    }

    const okItems = items.filter((item) => item.ok);
    const origTotal = okItems.reduce((sum, item) => sum + item.file.size, 0);
    const outTotal = okItems.reduce((sum, item) => sum + item.blob.size, 0);
    batchTitle.textContent = `${okItems.length} of ${items.length} images ready`;
    batchSummary.textContent = okItems.length
      ? `${lu.formatBytes(origTotal)} → ${lu.formatBytes(outTotal)} · ${changeText(origTotal, outTotal)}`
      : 'No images could be compressed.';
    downloadZipBtn.disabled = okItems.length === 0;

    const visibleCount = showAllRows ? items.length : Math.min(items.length, BATCH_PREVIEW_LIMIT);
    const rows = [];
    for (let i = 0; i < visibleCount; i++) {
      const item = items[i];
      if (!item.ok) {
        rows.push(el('tr', { class: 'batch-row', data: { index: String(i) } },
          el('td', { class: 'mono', text: item.file.name }),
          el('td', {}, el('span', { class: 'entry-tag', text: 'Error' })),
          el('td', { class: 'num', text: lu.formatBytes(item.file.size) }),
          el('td', { class: 'batch-savings', data: { trend: 'up' }, text: item.error }),
          el('td', { class: 'cell-action' }),
        ));
        continue;
      }
      const outLabel = FORMATS[item.formatId]?.label || item.formatId.toUpperCase();
      const formatTag = item.frames > 1 ? `${outLabel} · ${item.frames}f` : outLabel;
      const larger = item.blob.size > item.file.size;
      const tr = el('tr', {
        class: 'batch-row',
        data: { index: String(i), active: String(modal.open && i === activeIndex) },
        on: {
          click: (event) => {
            if (event.target.closest('button')) return;
            openModalPreview(i);
          },
        },
      },
        el('td', { class: 'mono', text: item.file.name }),
        el('td', {}, el('span', { class: 'entry-tag', text: formatTag })),
        el('td', { class: 'num', text: `${lu.formatBytes(item.file.size)} → ${lu.formatBytes(item.blob.size)}` }),
        el('td', { class: 'num batch-savings', data: { trend: larger ? 'up' : 'down' }, text: shortSavings(item.file.size, item.blob.size) }),
        el('td', { class: 'cell-action' },
          el('div', { class: 'cell-actions' },
            el('button', {
              type: 'button',
              class: 'btn btn-quiet',
              'aria-label': `Preview ${item.file.name}`,
              text: 'Preview',
              on: { click: () => openModalPreview(i) },
            }),
            el('button', {
              type: 'button',
              class: 'btn btn-quiet',
              'aria-label': `Download ${item.file.name}`,
              text: 'Download',
              on: { click: () => lu.triggerDownload(item.name, item.blob) },
            }),
          ),
        ),
      );
      rows.push(tr);
    }
    queueBody.replaceChildren(...rows);

    if (items.length > BATCH_PREVIEW_LIMIT) {
      batchPager.hidden = false;
      batchMore.textContent = `Showing ${visibleCount} of ${items.length} images`;
      batchToggle.textContent = showAllRows ? `Show top ${BATCH_PREVIEW_LIMIT}` : `Show all ${items.length}`;
    } else {
      batchPager.hidden = true;
    }
    batchBox.hidden = false;
  };

  const resetAll = () => {
    files = [];
    items = [];
    activeIndex = -1;
    showAllRows = false;
    closeModal();
    revokeUrls(singleUrls, beforeImg, previewImg);
    revokeUrls(modalUrls, modalBeforeImg, modalPreviewImg);
    batchBox.hidden = true;
    resultBox.hidden = true;
    clearBtn.hidden = true;
    const strip = $('.dropzone-file', zone);
    if (strip) {
      strip.replaceChildren();
      strip.hidden = true;
    }
    lu.setStatus(status, '');
  };

  const run = async () => {
    if (!files.length) return;
    if (working) {
      again = true;
      return;
    }
    working = true;
    clearBtn.hidden = false;
    const batch = files.slice();
    const opts = {
      requestedFormat: formatSelect.value,
      quality: Number(qualityInput.value),
      maxWidth: readBound(maxWidthInput),
      maxHeight: readBound(maxHeightInput),
      icoSize: Number(icoSizeSelect.value) || 256,
      avifSupported,
    };

    lu.setStatus(status, batch.length === 1 ? `Compressing ${batch[0].name}…` : `Compressing ${batch.length} images…`);
    try {
      const nextItems = await lu.busy([zone, clearBtn], async () => {
        const results = [];
        for (let i = 0; i < batch.length; i++) {
          const source = batch[i];
          if (batch.length > 1) {
            lu.setStatus(status, `Compressing ${i + 1} of ${batch.length}: ${source.name}…`);
          }
          try {
            const done = await compressOne(lu, source, opts);
            results.push({
              file: source,
              ok: true,
              name: outputName(source.name, done.mime),
              ...done,
            });
          } catch (err) {
            results.push({
              file: source,
              ok: false,
              error: lu.errorText(err),
            });
          }
        }
        return results;
      });

      items = nextItems;
      if (items.length === 1) {
        const single = items[0];
        batchBox.hidden = true;
        closeModal();
        if (!single.ok) {
          revokeUrls(singleUrls, beforeImg, previewImg);
          activeIndex = -1;
          resultBox.hidden = true;
          lu.setStatus(status, single.error, 'error');
        } else {
          activeIndex = 0;
          populateCompare(single, singleTargets, singleUrls);
          resultBox.hidden = false;
          const larger = single.blob.size > single.file.size;
          const notices = [
            single.fallback ? 'Your browser cannot write that format, so the image was saved as PNG.' : '',
            larger ? 'The result is larger than the original: try a lower quality, a smaller size or another format.' : '',
          ].filter(Boolean);
          lu.setStatus(status, notices.join(' '), notices.length ? 'warn' : 'info');
        }
      } else {
        revokeUrls(singleUrls, beforeImg, previewImg);
        resultBox.hidden = true;
        const okItems = items.filter((item) => item.ok);
        const failed = items.length - okItems.length;
        renderBatch();
        if (modal.open) {
          if (activeIndex >= 0 && activeIndex < items.length && items[activeIndex].ok) {
            populateCompare(items[activeIndex], modalTargets, modalUrls);
            syncActiveRow();
          } else {
            closeModal();
          }
        }
        if (okItems.length === 0) {
          lu.setStatus(status, `None of the ${items.length} files could be compressed.`, 'error');
        } else {
          const origTotal = okItems.reduce((sum, item) => sum + item.file.size, 0);
          const outTotal = okItems.reduce((sum, item) => sum + item.blob.size, 0);
          const notices = [
            failed ? `${failed} of ${items.length} files could not be compressed.` : '',
            outTotal > origTotal ? 'Total size is larger than the originals: try a lower quality, a smaller size or another format.' : '',
          ].filter(Boolean);
          lu.setStatus(status, notices.join(' '), notices.length ? 'warn' : 'info');
        }
      }
    } catch (err) {
      closeModal();
      revokeUrls(singleUrls, beforeImg, previewImg);
      resultBox.hidden = true;
      batchBox.hidden = true;
      lu.setStatus(status, lu.errorText(err), 'error');
    } finally {
      working = false;
      if (again) {
        again = false;
        run();
      }
    }
  };

  // Runtime feature-detect native browser AVIF encoding (no C-WASM shipped).
  detectAvifEncode().then((supported) => {
    avifSupported = supported;
    if (supported && !formatSelect.querySelector('option[value="avif"]')) {
      formatSelect.append(el('option', { value: 'avif', text: 'AVIF (browser native)' }));
    }
  });

  syncControls();
  qualityInput.addEventListener('input', syncControls);
  formatSelect.addEventListener('change', syncControls);
  for (const control of optionControls) control.addEventListener('change', run);

  lu.bindDropzone(zone, fileInput, (chosen) => {
    files = chosen;
    activeIndex = -1;
    showAllRows = false;
    closeModal();
    run();
  });

  clearBtn.addEventListener('click', resetAll);
  modalCloseBtn.addEventListener('click', closeModal);
  batchToggle.addEventListener('click', () => {
    showAllRows = !showAllRows;
    renderBatch();
  });
  downloadBtn.addEventListener('click', () => {
    const item = items[0];
    if (item?.ok) lu.triggerDownload(item.name, item.blob);
  });
  modalDownloadBtn.addEventListener('click', () => {
    const item = items[activeIndex];
    if (item?.ok) lu.triggerDownload(item.name, item.blob);
  });
  downloadZipBtn.addEventListener('click', async () => {
    const okItems = items.filter((item) => item.ok);
    if (!okItems.length) return;
    await lu.busy([downloadZipBtn], async () => {
      const entries = [];
      for (const item of okItems) {
        entries.push({ name: item.name, data: new Uint8Array(await item.blob.arrayBuffer()) });
      }
      const zipBytes = buildStoreZip(entries);
      lu.triggerDownload('compressed-images.zip', new Blob([zipBytes], { type: 'application/zip' }));
    });
  });
}
