// Favicon Generator: builds multi-size PNG-in-ICO binaries, standard ZIP
// bundles, site.webmanifest JSON, and HTML link tags locally on Canvas2D.
// Browser twin of pkg/tools/favicon.

const PNG_SIG = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];
const ICO_HEADER_SIZE = 6;
const ICO_ENTRY_SIZE = 16;
const ICO_MAX_SIDE = 256;

const utf8Encoder = new TextEncoder();

// Standard IEEE CRC-32 lookup table.
const crcTable = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) {
      c = (c & 1) ? (0xedb88320 ^ (c >>> 1)) : (c >>> 1);
    }
    table[n] = c >>> 0;
  }
  return table;
})();

function crc32(bytes) {
  let c = 0xffffffff;
  for (let i = 0; i < bytes.length; i++) {
    c = crcTable[(c ^ bytes[i]) & 0xff] ^ (c >>> 8);
  }
  return (c ^ 0xffffffff) >>> 0;
}

function isValidPNG(bytes) {
  if (!bytes || bytes.length < 24) return false;
  for (let i = 0; i < 8; i++) {
    if (bytes[i] !== PNG_SIG[i]) return false;
  }
  return true;
}

export function buildICO(frames) {
  if (!Array.isArray(frames) || frames.length === 0) {
    throw new Error('at least one ICO frame is required');
  }
  if (frames.length > 16) {
    throw new Error('too many ICO frames');
  }
  const dirSize = ICO_HEADER_SIZE + frames.length * ICO_ENTRY_SIZE;
  let totalSize = dirSize;
  for (let i = 0; i < frames.length; i++) {
    const f = frames[i];
    if (f.width < 1 || f.width > ICO_MAX_SIDE || f.height < 1 || f.height > ICO_MAX_SIDE) {
      throw new Error(`ICO frame ${i} has invalid dimensions ${f.width}x${f.height}`);
    }
    if (!isValidPNG(f.png)) {
      throw new Error(`ICO frame ${i} is not a valid PNG`);
    }
    totalSize += f.png.length;
  }

  const out = new Uint8Array(totalSize);
  const view = new DataView(out.buffer);
  view.setUint16(0, 0, true);
  view.setUint16(2, 1, true);
  view.setUint16(4, frames.length, true);

  let offset = dirSize;
  for (let i = 0; i < frames.length; i++) {
    const f = frames[i];
    const base = ICO_HEADER_SIZE + i * ICO_ENTRY_SIZE;
    out[base] = f.width < ICO_MAX_SIDE ? f.width : 0;
    out[base + 1] = f.height < ICO_MAX_SIDE ? f.height : 0;
    out[base + 2] = 0;
    out[base + 3] = 0;
    view.setUint16(base + 4, 1, true);
    view.setUint16(base + 6, 32, true);
    view.setUint32(base + 8, f.png.length, true);
    view.setUint32(base + 12, offset, true);
    offset += f.png.length;
  }

  let cursor = dirSize;
  for (const f of frames) {
    out.set(f.png, cursor);
    cursor += f.png.length;
  }
  return out;
}

export function buildZip(entries) {
  if (!Array.isArray(entries) || entries.length === 0) {
    throw new Error('at least one ZIP entry is required');
  }
  const seen = new Set();
  for (const e of entries) {
    if (!e.name || e.name.includes('..') || e.name.startsWith('/')) {
      throw new Error(`invalid ZIP entry name "${e.name}"`);
    }
    if (seen.has(e.name)) {
      throw new Error(`duplicate ZIP entry "${e.name}"`);
    }
    seen.add(e.name);
  }

  const dosTime = 0;
  const dosDate = (0 << 9) | (1 << 5) | 1;
  const encoded = entries.map((e) => {
    const nameBytes = utf8Encoder.encode(e.name);
    const data = e.data instanceof Uint8Array ? e.data : new Uint8Array(e.data);
    return { nameBytes, data, crc: crc32(data) };
  });

  let localTotal = 0;
  let cdTotal = 0;
  for (const item of encoded) {
    localTotal += 30 + item.nameBytes.length + item.data.length;
    cdTotal += 46 + item.nameBytes.length;
  }
  const out = new Uint8Array(localTotal + cdTotal + 22);
  const view = new DataView(out.buffer);

  let pos = 0;
  const offsets = [];
  for (const item of encoded) {
    offsets.push(pos);
    view.setUint32(pos, 0x04034b50, true);
    view.setUint16(pos + 4, 20, true);
    view.setUint16(pos + 6, 0x0800, true);
    view.setUint16(pos + 8, 0, true);
    view.setUint16(pos + 10, dosTime, true);
    view.setUint16(pos + 12, dosDate, true);
    view.setUint32(pos + 14, item.crc, true);
    view.setUint32(pos + 18, item.data.length, true);
    view.setUint32(pos + 22, item.data.length, true);
    view.setUint16(pos + 26, item.nameBytes.length, true);
    view.setUint16(pos + 28, 0, true);
    pos += 30;
    out.set(item.nameBytes, pos);
    pos += item.nameBytes.length;
    out.set(item.data, pos);
    pos += item.data.length;
  }

  const cdOffset = pos;
  for (let i = 0; i < encoded.length; i++) {
    const item = encoded[i];
    view.setUint32(pos, 0x02014b50, true);
    view.setUint16(pos + 4, 20, true);
    view.setUint16(pos + 6, 20, true);
    view.setUint16(pos + 8, 0x0800, true);
    view.setUint16(pos + 10, 0, true);
    view.setUint16(pos + 12, dosTime, true);
    view.setUint16(pos + 14, dosDate, true);
    view.setUint32(pos + 16, item.crc, true);
    view.setUint32(pos + 20, item.data.length, true);
    view.setUint32(pos + 24, item.data.length, true);
    view.setUint16(pos + 28, item.nameBytes.length, true);
    view.setUint16(pos + 30, 0, true);
    view.setUint16(pos + 32, 0, true);
    view.setUint16(pos + 34, 0, true);
    view.setUint16(pos + 36, 0, true);
    view.setUint32(pos + 38, 0, true);
    view.setUint32(pos + 42, offsets[i], true);
    pos += 46;
    out.set(item.nameBytes, pos);
    pos += item.nameBytes.length;
  }
  const cdSize = pos - cdOffset;

  view.setUint32(pos, 0x06054b50, true);
  view.setUint16(pos + 4, 0, true);
  view.setUint16(pos + 6, 0, true);
  view.setUint16(pos + 8, encoded.length, true);
  view.setUint16(pos + 10, encoded.length, true);
  view.setUint32(pos + 12, cdSize, true);
  view.setUint32(pos + 16, cdOffset, true);
  view.setUint16(pos + 20, 0, true);

  return out;
}

export function normalizePathPrefix(prefix) {
  let p = String(prefix ?? '').trim();
  if (!p) return '/';
  if (!p.startsWith('/')) p = '/' + p;
  if (!p.endsWith('/')) p += '/';
  return p;
}

export function validHex6(s) {
  return /^#[0-9a-fA-F]{6}$/.test(String(s ?? ''));
}

export function buildManifest(opts = {}) {
  const name = String(opts.name ?? '').trim() || 'My App';
  const shortName = String(opts.shortName ?? '').trim() || name;
  const theme = (String(opts.themeColor ?? '').trim() || '#ffffff').toLowerCase();
  if (!validHex6(theme)) throw new Error('theme color must be a 6-digit hex color like #ffffff');
  const bg = (String(opts.backgroundColor ?? '').trim() || '#ffffff').toLowerCase();
  if (!validHex6(bg)) throw new Error('background color must be a 6-digit hex color like #ffffff');
  const prefix = normalizePathPrefix(opts.pathPrefix);
  const doc = {
    name,
    short_name: shortName,
    icons: [
      { src: `${prefix}android-chrome-192x192.png`, sizes: '192x192', type: 'image/png' },
      { src: `${prefix}android-chrome-512x512.png`, sizes: '512x512', type: 'image/png' },
    ],
    theme_color: theme,
    background_color: bg,
    display: 'standalone',
  };
  return JSON.stringify(doc, null, 2) + '\n';
}

function escapeHTMLAttr(s) {
  return s.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
}

export function htmlTags(pathPrefix, themeColor) {
  const prefix = escapeHTMLAttr(normalizePathPrefix(pathPrefix));
  const rawTheme = String(themeColor ?? '').trim().toLowerCase();
  const theme = validHex6(rawTheme) ? rawTheme : '#ffffff';
  return [
    `<link rel="icon" href="${prefix}favicon.ico" sizes="any">`,
    `<link rel="icon" type="image/png" sizes="32x32" href="${prefix}favicon-32x32.png">`,
    `<link rel="icon" type="image/png" sizes="16x16" href="${prefix}favicon-16x16.png">`,
    `<link rel="apple-touch-icon" sizes="180x180" href="${prefix}apple-touch-icon.png">`,
    `<link rel="manifest" href="${prefix}site.webmanifest">`,
    `<meta name="theme-color" content="${theme}">`,
  ].join('\n');
}

export function validateMonogram(opts) {
  const text = String(opts?.text ?? '').trim();
  if (!text) throw new Error('monogram text cannot be empty');
  if (Array.from(text).length > 4) throw new Error('monogram text must be 4 characters or fewer');
  if (opts.shape !== 'square' && opts.shape !== 'rounded' && opts.shape !== 'circle') {
    throw new Error(`unsupported icon shape "${opts.shape}"`);
  }
  if (!validHex6(opts.background)) throw new Error('background color must be a 6-digit hex color');
  if (!validHex6(opts.foreground)) throw new Error('text color must be a 6-digit hex color');
}

// --- Canvas rendering & UI controller ---------------------------------------

function drawRoundedRectPath(ctx, x, y, w, h, r) {
  const rad = Math.min(r, w / 2, h / 2);
  ctx.beginPath();
  ctx.moveTo(x + rad, y);
  ctx.arcTo(x + w, y, x + w, y + h, rad);
  ctx.arcTo(x + w, y + h, x, y + h, rad);
  ctx.arcTo(x, y + h, x, y, rad);
  ctx.arcTo(x, y, x + w, y, rad);
  ctx.closePath();
}

function renderMonogramCanvas(opts) {
  const size = 512;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');
  ctx.clearRect(0, 0, size, size);

  ctx.save();
  if (opts.shape === 'circle') {
    ctx.beginPath();
    ctx.arc(size / 2, size / 2, size / 2, 0, Math.PI * 2);
    ctx.closePath();
    ctx.clip();
  } else if (opts.shape === 'rounded') {
    drawRoundedRectPath(ctx, 0, 0, size, size, size * 0.22);
    ctx.clip();
  }
  ctx.fillStyle = opts.background;
  ctx.fillRect(0, 0, size, size);

  const chars = Array.from(opts.text.trim());
  const fontSize = chars.length <= 1 ? 310 : chars.length === 2 ? 236 : chars.length === 3 ? 172 : 138;
  ctx.fillStyle = opts.foreground;
  ctx.font = `700 ${fontSize}px Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`;
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillText(opts.text.trim(), size / 2, size / 2 + fontSize * 0.04);
  ctx.restore();
  return canvas;
}

function renderImageSourceCanvas(img) {
  const size = 512;
  const canvas = document.createElement('canvas');
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext('2d');
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = 'high';
  const w = img.naturalWidth || img.width || size;
  const h = img.naturalHeight || img.height || size;
  const scale = Math.min(size / w, size / h);
  const dw = Math.round(w * scale);
  const dh = Math.round(h * scale);
  ctx.drawImage(img, Math.round((size - dw) / 2), Math.round((size - dh) / 2), dw, dh);
  return canvas;
}

async function canvasToPNGBytes(sourceCanvas, size) {
  const c = document.createElement('canvas');
  c.width = size;
  c.height = size;
  const ctx = c.getContext('2d');
  ctx.imageSmoothingEnabled = true;
  ctx.imageSmoothingQuality = 'high';
  ctx.drawImage(sourceCanvas, 0, 0, size, size);
  const blob = await new Promise((resolve, reject) => {
    c.toBlob((b) => (b ? resolve(b) : reject(new Error(`Failed to encode ${size}x${size} PNG.`))), 'image/png');
  });
  return new Uint8Array(await blob.arrayBuffer());
}

function drawTabPreview(canvas, iconCanvas, appName) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const w = canvas.width;
  const h = canvas.height;
  ctx.clearRect(0, 0, w, h);

  const label = (appName || 'My Website').slice(0, 22);
  const drawStrip = (y, dark) => {
    ctx.fillStyle = dark ? '#1e2024' : '#e6e4dc';
    ctx.fillRect(0, y, w, 56);
    // Active tab shape
    ctx.fillStyle = dark ? '#2d3037' : '#ffffff';
    drawRoundedRectPath(ctx, 12, y + 10, 228, 46, 8);
    ctx.fill();
    // Favicon 16x16
    ctx.drawImage(iconCanvas, 26, y + 23, 18, 18);
    ctx.fillStyle = dark ? '#eceae4' : '#141517';
    ctx.font = '500 13px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
    ctx.textAlign = 'left';
    ctx.textBaseline = 'middle';
    ctx.fillText(label, 52, y + 32);
    // Theme tag
    ctx.fillStyle = dark ? '#9d9b94' : '#5c5e64';
    ctx.font = '500 11px ui-monospace, monospace';
    ctx.fillText(dark ? 'DARK' : 'LIGHT', 258, y + 32);
  };
  drawStrip(0, false);
  drawStrip(68, true);
}

function drawHomePreview(canvas, iconCanvas, shortName) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const w = canvas.width;
  const h = canvas.height;
  ctx.clearRect(0, 0, w, h);

  ctx.fillStyle = '#1b1d22';
  drawRoundedRectPath(ctx, 0, 0, w, h, 14);
  ctx.fill();

  const iconSize = 84;
  const ix = (w - iconSize) / 2;
  const iy = 24;
  ctx.save();
  drawRoundedRectPath(ctx, ix, iy, iconSize, iconSize, 18);
  ctx.clip();
  ctx.drawImage(iconCanvas, ix, iy, iconSize, iconSize);
  ctx.restore();

  ctx.fillStyle = '#f2f1ec';
  ctx.font = '500 13px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.textAlign = 'center';
  ctx.textBaseline = 'top';
  ctx.fillText((shortName || 'App').slice(0, 14), w / 2, iy + iconSize + 14);
}

export function init(lu) {
  const { $, $$, el, formatBytes, setStatus, errorText, bindTabs, bindDropzone, triggerDownload } = lu;

  const textInput = $('#fav-text');
  const shapeSelect = $('#fav-shape');
  const bgPicker = $('#fav-bg-picker');
  const bgInput = $('#fav-bg');
  const fgPicker = $('#fav-fg-picker');
  const fgInput = $('#fav-fg');
  const dropzone = $('#fav-dropzone');
  const fileInput = $('#fav-file');
  const uploadClear = $('#fav-upload-clear');

  const appNameInput = $('#fav-app-name');
  const shortNameInput = $('#fav-short-name');
  const prefixInput = $('#fav-prefix');
  const themeColorInput = $('#fav-theme-color');
  const manifestBgInput = $('#fav-manifest-bg');

  const statusArea = $('#fav-status');
  const tabsPreview = $('#fav-preview-tabs');
  const homePreview = $('#fav-preview-home');
  const downloadZipBtn = $('#fav-download-zip');
  const filesBody = $('#fav-files-body');
  const htmlTagsArea = $('#fav-html-tags');

  let activeMode = 'monogram';
  let uploadedCanvas = null;
  let generatedBundle = [];
  let buildSeq = 0;

  bindTabs($('.tab-group'), (panel) => {
    activeMode = panel.id === 'fav-tab-upload' ? 'upload' : 'monogram';
    rebuild();
  });

  async function rebuild() {
    const seq = ++buildSeq;
    downloadZipBtn.disabled = true;
    setStatus(statusArea, 'Building favicon bundle…', 'info');
    try {
      let sourceCanvas;
      if (activeMode === 'upload') {
        if (!uploadedCanvas) {
          generatedBundle = [];
          downloadZipBtn.disabled = true;
          filesBody.replaceChildren();
          htmlTagsArea.value = htmlTags(prefixInput.value, themeColorInput.value);
          setStatus(statusArea, 'Drop a PNG, JPEG, SVG, or WebP image to generate favicons.', 'info');
          return;
        }
        sourceCanvas = uploadedCanvas;
      } else {
        const mono = {
          text: textInput.value,
          shape: shapeSelect.value,
          background: bgInput.value.trim(),
          foreground: fgInput.value.trim(),
        };
        validateMonogram(mono);
        sourceCanvas = renderMonogramCanvas(mono);
      }

      const manifestStr = buildManifest({
        name: appNameInput.value,
        shortName: shortNameInput.value,
        themeColor: themeColorInput.value,
        backgroundColor: manifestBgInput.value,
        pathPrefix: prefixInput.value,
      });
      const tags = htmlTags(prefixInput.value, themeColorInput.value);

      drawTabPreview(tabsPreview, sourceCanvas, appNameInput.value.trim() || 'My Website');
      drawHomePreview(homePreview, sourceCanvas, shortNameInput.value.trim() || appNameInput.value.trim() || 'Site');

      const sizes = [16, 32, 48, 180, 192, 512];
      const pngs = {};
      for (const s of sizes) {
        pngs[s] = await canvasToPNGBytes(sourceCanvas, s);
        if (seq !== buildSeq) return;
      }

      const icoBytes = buildICO([
        { width: 16, height: 16, png: pngs[16] },
        { width: 32, height: 32, png: pngs[32] },
        { width: 48, height: 48, png: pngs[48] },
      ]);
      const manifestBytes = utf8Encoder.encode(manifestStr);

      const files = [
        { name: 'favicon.ico', desc: '16x16, 32x32, 48x48 multi-size ICO', mime: 'image/x-icon', data: icoBytes },
        { name: 'favicon-16x16.png', desc: '16x16 PNG', mime: 'image/png', data: pngs[16] },
        { name: 'favicon-32x32.png', desc: '32x32 PNG', mime: 'image/png', data: pngs[32] },
        { name: 'apple-touch-icon.png', desc: '180x180 PNG', mime: 'image/png', data: pngs[180] },
        { name: 'android-chrome-192x192.png', desc: '192x192 PNG', mime: 'image/png', data: pngs[192] },
        { name: 'android-chrome-512x512.png', desc: '512x512 PNG', mime: 'image/png', data: pngs[512] },
        { name: 'site.webmanifest', desc: 'Web app manifest JSON', mime: 'application/manifest+json', data: manifestBytes },
      ];
      generatedBundle = files;
      htmlTagsArea.value = tags;
      downloadZipBtn.disabled = false;

      filesBody.replaceChildren(...files.map((f) => el('tr', {},
        el('th', { scope: 'row', class: 'mono', text: f.name }),
        el('td', { text: f.desc }),
        el('td', { class: 'num mono', text: formatBytes(f.data.length) }),
        el('td', {}, el('button', {
          type: 'button',
          class: 'btn btn-secondary fav-dl-item',
          text: 'Download',
          on: { click: () => triggerDownload(f.name, f.data, f.mime) },
        })),
      )));

      setStatus(statusArea, `Ready: ${files.length} favicon files generated.`, 'ok');
    } catch (err) {
      generatedBundle = [];
      downloadZipBtn.disabled = true;
      filesBody.replaceChildren();
      setStatus(statusArea, errorText(err), 'error');
    }
  }

  bgPicker.addEventListener('input', () => {
    bgInput.value = bgPicker.value;
    themeColorInput.value = bgPicker.value;
    rebuild();
  });
  fgPicker.addEventListener('input', () => {
    fgInput.value = fgPicker.value;
    rebuild();
  });
  bgInput.addEventListener('input', () => {
    if (validHex6(bgInput.value.trim())) bgPicker.value = bgInput.value.trim();
    rebuild();
  });
  fgInput.addEventListener('input', () => {
    if (validHex6(fgInput.value.trim())) fgPicker.value = fgInput.value.trim();
    rebuild();
  });
  for (const ctrl of [textInput, appNameInput, shortNameInput, prefixInput, themeColorInput, manifestBgInput]) {
    ctrl.addEventListener('input', rebuild);
  }
  shapeSelect.addEventListener('change', rebuild);
  for (const btn of $$('[data-fav-preset]')) {
    btn.addEventListener('click', () => {
      const [bg, fg] = btn.dataset.favPreset.split('|');
      bgInput.value = bg;
      bgPicker.value = bg;
      fgInput.value = fg;
      fgPicker.value = fg;
      themeColorInput.value = bg;
      rebuild();
    });
  }

  bindDropzone(dropzone, fileInput, async (files) => {
    if (!files.length) return;
    const file = files[0];
    if (!file.type.startsWith('image/') && !file.name.toLowerCase().endsWith('.svg')) {
      uploadedCanvas = null;
      uploadClear.disabled = true;
      setStatus(statusArea, `${file.name} is not a supported image file.`, 'error');
      return;
    }
    const url = URL.createObjectURL(file);
    try {
      const img = await new Promise((resolve, reject) => {
        const image = new Image();
        image.onload = () => resolve(image);
        image.onerror = () => reject(new Error(`Could not decode ${file.name} as an image.`));
        image.src = url;
      });
      uploadedCanvas = renderImageSourceCanvas(img);
      uploadClear.disabled = false;
      activeMode = 'upload';
      await rebuild();
    } catch (err) {
      uploadedCanvas = null;
      uploadClear.disabled = true;
      generatedBundle = [];
      downloadZipBtn.disabled = true;
      filesBody.replaceChildren();
      setStatus(statusArea, errorText(err), 'error');
    } finally {
      URL.revokeObjectURL(url);
    }
  });

  uploadClear.addEventListener('click', () => {
    uploadedCanvas = null;
    uploadClear.disabled = true;
    const strip = $('.dropzone-file', dropzone);
    if (strip) strip.hidden = true;
    rebuild();
  });

  downloadZipBtn.addEventListener('click', () => {
    if (!generatedBundle.length) return;
    try {
      const zipBytes = buildZip(generatedBundle.map((f) => ({ name: f.name, data: f.data })));
      triggerDownload('favicon-bundle.zip', zipBytes, 'application/zip');
      setStatus(statusArea, `Downloaded favicon-bundle.zip (${formatBytes(zipBytes.length)}).`, 'ok');
    } catch (err) {
      setStatus(statusArea, errorText(err), 'error');
    }
  });

  rebuild();
}
