// Lorem Ipsum & Placeholder Data Generator.
//
// Browser twin of pkg/tools/loremgen: identical Mulberry32/FNV-1a seeded PRNG,
// classic Lorem Ipsum and Plain English tech/product copy generators, HTML
// wrapping, and zero-inline-style offline SVG placeholder generator + PNG export.

const encoder = new TextEncoder();

export const LIMITS = {
  minCount: 1,
  maxParagraphs: 50,
  maxBullets: 50,
  maxSentences: 500,
  maxWords: 500,
  minDim: 16,
  maxDim: 4096,
  defaultSeed: 'libreutils',
};

export const CORPORA = [
  { id: 'lorem', label: 'Classic Lorem Ipsum' },
  { id: 'english', label: 'Plain English (Tech & Product)' },
];

export const UNITS = [
  { id: 'paragraphs', label: 'Paragraphs' },
  { id: 'sentences', label: 'Sentences' },
  { id: 'words', label: 'Words' },
  { id: 'bullets', label: 'Bullet List' },
];

export const SIZE_PRESETS = [
  { id: 'og', label: '1200×630 OG', width: 1200, height: 630 },
  { id: 'classic', label: '800×600', width: 800, height: 600 },
  { id: 'square', label: '400×400', width: 400, height: 400 },
  { id: 'hd', label: '1920×1080 HD', width: 1920, height: 1080 },
  { id: 'card', label: '640×360 Card', width: 640, height: 360 },
];

export const COLOR_PRESETS = [
  { id: 'slate', label: 'Slate', background: '#334155', foreground: '#f8fafc' },
  { id: 'paper', label: 'Paper', background: '#efeee8', foreground: '#141517' },
  { id: 'midnight', label: 'Midnight', background: '#0f172a', foreground: '#e2e8f0' },
  { id: 'signal', label: 'Signal', background: '#c84326', foreground: '#ffffff' },
  { id: 'forest', label: 'Forest', background: '#14532d', foreground: '#f0fdf4' },
  { id: 'ocean', label: 'Ocean', background: '#0c4a6e', foreground: '#e0f2fe' },
  { id: 'sand', label: 'Sand', background: '#fef3c7', foreground: '#78350f' },
];

const LOREM_WORDS = [
  'lorem', 'ipsum', 'dolor', 'sit', 'amet', 'consectetur', 'adipiscing', 'elit',
  'sed', 'do', 'eiusmod', 'tempor', 'incididunt', 'ut', 'labore', 'et', 'dolore',
  'magna', 'aliqua', 'enim', 'ad', 'minim', 'veniam', 'quis', 'nostrud',
  'exercitation', 'ullamco', 'laboris', 'nisi', 'aliquip', 'ex', 'ea', 'commodo',
  'consequat', 'duis', 'aute', 'irure', 'in', 'reprehenderit', 'voluptate',
  'velit', 'esse', 'cillum', 'fugiat', 'nulla', 'pariatur', 'excepteur', 'sint',
  'occaecat', 'cupidatat', 'non', 'proident', 'sunt', 'culpa', 'qui', 'officia',
  'deserunt', 'mollit', 'anim', 'id', 'est', 'laborum', 'integer', 'vitae',
  'justo', 'eget', 'feugiat', 'pretium', 'nibh', 'nunc', 'pulvinar', 'sapien',
  'ligula', 'ullamcorper', 'malesuada', 'proin', 'libero', 'mattis', 'aliquam',
  'faucibus', 'purus', 'massa', 'tempor', 'nec', 'volutpat', 'maecenas',
  'accumsan', 'lacus', 'vel', 'facilisis', 'porttitor', 'rhoncus', 'scelerisque',
  'viverra', 'mauris', 'turpis', 'cursus', 'euismod', 'elementum', 'curabitur',
  'gravida', 'arcu', 'ac', 'tortor', 'dignissim', 'convallis', 'aenean',
];

const CLASSIC_OPENING = [
  'Lorem', 'ipsum', 'dolor', 'sit', 'amet,', 'consectetur', 'adipiscing', 'elit.',
];

const ENGLISH_SENTENCES = [
  "Local-first workflows keep sensitive documents on the user's device without sacrificing speed.",
  'Clear error messages explain what failed and how to fix the input right away.',
  'Static builds produce byte-identical bundles that cache reliably across edge nodes.',
  'Every panel follows a strict four-pixel spacing grid for legible hierarchy on narrow screens.',
  'Keyboard navigation moves cleanly between tabs, tables, and form controls without trapping focus.',
  'Deterministic seeds make staging snapshots and visual regression tests reproducible across runs.',
  'Offline support relies on a versioned service worker that precaches every page and module.',
  'Minimal payloads shorten time to interactive even on constrained mobile networks.',
  'Structured diagnostics highlight malformed fields before data enters the downstream pipeline.',
  'Inline previews update as you type while heavy transforms remain isolated in background workers.',
  'Semantic HTML landmarks ensure assistive technologies announce headings and live status regions.',
  'Consistent typography pairs crisp sans-serif labels with tabular monospaced readouts.',
  'Compact export formats strip redundant whitespace while pretty modes align columns cleanly.',
  'Zero external dependencies eliminate third-party tracking scripts and unexpected network calls.',
  'Modular engines share identical test vectors between server binaries and browser scripts.',
  'Predictable defaults let newcomers finish common tasks in seconds without reading a manual.',
  'High-contrast palettes preserve readability across both light paper and dark carbon themes.',
  'Bounded parsers validate lengths up front so oversized inputs fail gracefully without crashing.',
  'Single-click copy actions confirm success inline and restore their original labels automatically.',
  'Versioned release notes document breaking changes alongside concrete migration examples.',
];

const ENGLISH_WORDS = [
  'local', 'offline', 'static', 'bundle', 'worker', 'module', 'canvas', 'vector',
  'layout', 'grid', 'panel', 'token', 'theme', 'contrast', 'latency', 'cache',
  'schema', 'parser', 'stream', 'buffer', 'digest', 'cipher', 'header', 'status',
  'export', 'import', 'preset', 'filter', 'search', 'query', 'route', 'endpoint',
  'client', 'server', 'deploy', 'build', 'target', 'metric', 'report', 'sample',
  'matrix', 'column', 'border', 'margin', 'padding', 'render', 'preview', 'output',
  'format', 'encode', 'decode', 'verify', 'signed', 'strict', 'policy', 'origin',
  'device', 'memory', 'thread', 'signal', 'branch', 'commit', 'release', 'stable',
];

export function maxForUnit(unit) {
  if (unit === 'paragraphs') return LIMITS.maxParagraphs;
  if (unit === 'bullets') return LIMITS.maxBullets;
  if (unit === 'sentences') return LIMITS.maxSentences;
  if (unit === 'words') return LIMITS.maxWords;
  return 0;
}

function createRNG(seed) {
  const bytes = encoder.encode(seed);
  let h = 2166136261 >>> 0;
  for (let i = 0; i < bytes.length; i++) {
    h ^= bytes[i];
    h = Math.imul(h, 16777619) >>> 0;
  }
  let state = h === 0 ? 0x6d2b79f5 : h;
  const next = () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1) >>> 0;
    t = (t ^ ((t + Math.imul(t ^ (t >>> 7), t | 61)) >>> 0)) >>> 0;
    return (t ^ (t >>> 14)) >>> 0;
  };
  return { intN: (n) => next() % n };
}

const capitalize = (s) => (s ? s[0].toUpperCase() + s.slice(1) : '');
const runeLen = (s) => Array.from(s).length;

function escapeHTML(s) {
  return String(s)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;');
}

function escapeXML(s) {
  return escapeHTML(s).replaceAll('\'', '&#39;');
}

function nextSentence(rng, corpus) {
  if (corpus === 'english') return ENGLISH_SENTENCES[rng.intN(ENGLISH_SENTENCES.length)];
  const wordCount = 8 + rng.intN(9);
  let commaAt = -1;
  if (wordCount >= 10 && rng.intN(2) === 0) commaAt = 3 + rng.intN(wordCount - 6);
  const words = [];
  for (let i = 0; i < wordCount; i++) {
    let w = LOREM_WORDS[rng.intN(LOREM_WORDS.length)];
    if (i === 0) w = capitalize(w);
    if (i === commaAt) w += ',';
    words.push(w);
  }
  return words.join(' ') + '.';
}

export function generateText(opts = {}) {
  const corpus = opts.corpus || 'lorem';
  const unit = opts.unit || 'paragraphs';
  const count = opts.count;
  const startClassic = Boolean(opts.startClassic);
  const wrapHtml = Boolean(opts.wrapHtml);

  if (corpus !== 'lorem' && corpus !== 'english') throw new Error(`unknown corpus "${corpus}"`);
  const maxCount = maxForUnit(unit);
  if (maxCount === 0) throw new Error(`unknown unit "${unit}"`);
  if (!Number.isInteger(count) || count < LIMITS.minCount || count > maxCount) {
    throw new Error(`count must be between ${LIMITS.minCount} and ${maxCount} for ${unit}`);
  }

  const seed = String(opts.seed ?? '').trim() || LIMITS.defaultSeed;
  const rng = createRNG(`${seed}|${corpus}|${unit}`);

  let plain = '';
  let htmlOut = '';

  if (unit === 'words') {
    const words = [];
    if (corpus === 'lorem' && startClassic) {
      for (let i = 0; i < count && i < CLASSIC_OPENING.length; i++) {
        words.push(CLASSIC_OPENING[i].replace(/[,.]+$/, ''));
      }
    }
    const bank = corpus === 'english' ? ENGLISH_WORDS : LOREM_WORDS;
    while (words.length < count) {
      let w = bank[rng.intN(bank.length)];
      if (words.length === 0) w = capitalize(w);
      words.push(w);
    }
    plain = words.join(' ');
    if (wrapHtml) htmlOut = `<p>${escapeHTML(plain)}</p>`;
  } else if (unit === 'sentences') {
    const sentences = [];
    for (let i = 0; i < count; i++) {
      if (i === 0 && corpus === 'lorem' && startClassic) {
        sentences.push(CLASSIC_OPENING.join(' '));
        continue;
      }
      sentences.push(nextSentence(rng, corpus));
    }
    plain = sentences.join(' ');
    if (wrapHtml) htmlOut = `<p>${escapeHTML(plain)}</p>`;
  } else if (unit === 'paragraphs') {
    const paragraphs = [];
    for (let p = 0; p < count; p++) {
      const sentCount = 3 + rng.intN(3);
      const sents = [];
      for (let s = 0; s < sentCount; s++) {
        if (p === 0 && s === 0 && corpus === 'lorem' && startClassic) {
          sents.push(CLASSIC_OPENING.join(' '));
          continue;
        }
        sents.push(nextSentence(rng, corpus));
      }
      paragraphs.push(sents.join(' '));
    }
    plain = paragraphs.join('\n\n');
    if (wrapHtml) htmlOut = paragraphs.map((p) => `<p>${escapeHTML(p)}</p>`).join('\n');
  } else if (unit === 'bullets') {
    const items = [];
    for (let i = 0; i < count; i++) {
      if (i === 0 && corpus === 'lorem' && startClassic) {
        items.push(CLASSIC_OPENING.join(' '));
        continue;
      }
      items.push(nextSentence(rng, corpus));
    }
    plain = items.map((item) => `- ${item}`).join('\n');
    if (wrapHtml) {
      htmlOut = '<ul>\n' + items.map((item) => `  <li>${escapeHTML(item)}</li>`).join('\n') + '\n</ul>';
    }
  }

  const output = wrapHtml ? htmlOut : plain;
  const wordCount = plain.trim() === '' ? 0 : plain.trim().split(/\s+/).length;

  return {
    output,
    words: wordCount,
    characters: runeLen(output),
    items: count,
    seed,
  };
}

function isHexColor(s) {
  return /^#[0-9a-f]{6}$/.test(s);
}

function utf8ToBase64(str) {
  const bytes = encoder.encode(str);
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin);
}

export function generateSVG(opts = {}) {
  const width = opts.width;
  const height = opts.height;
  if (!Number.isInteger(width) || width < LIMITS.minDim || width > LIMITS.maxDim) {
    throw new Error(`width must be between ${LIMITS.minDim} and ${LIMITS.maxDim} pixels`);
  }
  if (!Number.isInteger(height) || height < LIMITS.minDim || height > LIMITS.maxDim) {
    throw new Error(`height must be between ${LIMITS.minDim} and ${LIMITS.maxDim} pixels`);
  }

  const bg = String(opts.background ?? '').trim().toLowerCase() || '#334155';
  const fg = String(opts.foreground ?? '').trim().toLowerCase() || '#f8fafc';
  if (!isHexColor(bg)) {
    throw new Error(`background color "${opts.background}" must be a 6-digit hex color like #334155`);
  }
  if (!isHexColor(fg)) {
    throw new Error(`foreground color "${opts.foreground}" must be a 6-digit hex color like #f8fafc`);
  }

  const label = String(opts.label ?? '').trim() || `${width} × ${height}`;
  const minSide = Math.min(width, height);
  let fontSize = Math.max(12, Math.min(Math.floor(minSide / 6), 96));
  const labelRunes = runeLen(label);
  if (labelRunes > 0) {
    const maxByWidth = Math.floor((width * 84) / (labelRunes * 62));
    if (maxByWidth < fontSize) fontSize = Math.max(10, maxByWidth);
  }

  const escLabel = escapeXML(label);
  let svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" role="img" aria-label="${escLabel}">`;
  svg += `<rect width="100%" height="100%" fill="${bg}"/>`;

  if (opts.guides) {
    const strokeW = Math.max(1, Math.floor(minSide / 240));
    const inset = Math.max(4, Math.floor(minSide / 24));
    const innerW = width - 2 * inset;
    const innerH = height - 2 * inset;
    if (innerW > 0 && innerH > 0) {
      svg += `<rect x="${inset}" y="${inset}" width="${innerW}" height="${innerH}" fill="none" stroke="${fg}" stroke-opacity="0.24" stroke-width="${strokeW}"/>`;
      svg += `<line x1="${inset}" y1="${inset}" x2="${inset + innerW}" y2="${inset + innerH}" stroke="${fg}" stroke-opacity="0.14" stroke-width="${strokeW}"/>`;
      svg += `<line x1="${inset + innerW}" y1="${inset}" x2="${inset}" y2="${inset + innerH}" stroke="${fg}" stroke-opacity="0.14" stroke-width="${strokeW}"/>`;
    }
  }

  svg += `<text x="50%" y="50%" fill="${fg}" font-family="ui-monospace, SFMono-Regular, Menlo, Consolas, monospace" font-size="${fontSize}" font-weight="600" text-anchor="middle" dominant-baseline="central">${escLabel}</text>`;
  svg += '</svg>';

  const bytes = encoder.encode(svg).length;
  const dataUri = 'data:image/svg+xml;base64,' + utf8ToBase64(svg);

  return {
    svg,
    dataUri,
    label,
    bytes,
  };
}

// --- Browser UI wiring -------------------------------------------------------

function randomSeedString() {
  const arr = new Uint32Array(2);
  crypto.getRandomValues(arr);
  return Array.from(arr, (n) => n.toString(36)).join('-');
}

export function init(lu) {
  const { $, $$ } = lu;

  lu.bindTabs($('.tab-group'));

  // Text tab
  const corpusEl = $('#li-corpus');
  const unitEl = $('#li-unit');
  const countEl = $('#li-count');
  const countRangeEl = $('#li-count-range');
  const seedEl = $('#li-seed');
  const startClassicEl = $('#li-start-classic');
  const wrapHtmlEl = $('#li-wrap-html');
  const textOut = $('#li-text-output');
  const textMeta = $('#li-text-meta');
  const textStatus = $('#li-text-status');
  const textDownloadBtn = $('#li-text-download');
  const countPresetBtns = $$('[data-li-count]');

  let activeRandomSeed = randomSeedString();

  const syncCountUI = () => {
    const maxVal = maxForUnit(unitEl.value);
    countRangeEl.textContent = `1–${maxVal}`;
    const cur = countEl.value.trim();
    for (const btn of countPresetBtns) {
      btn.setAttribute('aria-pressed', String(btn.dataset.liCount === cur));
    }
  };

  const updateText = () => {
    syncCountUI();
    startClassicEl.disabled = corpusEl.value !== 'lorem';
    textDownloadBtn.textContent = wrapHtmlEl.checked ? 'Download .html' : 'Download .txt';

    const rawCount = countEl.value.trim();
    const parsedCount = /^-?\d+$/.test(rawCount) ? Number.parseInt(rawCount, 10) : Number.NaN;
    const explicitSeed = seedEl.value.trim();
    const effectiveSeed = explicitSeed || activeRandomSeed;

    try {
      const res = generateText({
        corpus: corpusEl.value,
        unit: unitEl.value,
        count: parsedCount,
        startClassic: startClassicEl.checked,
        wrapHtml: wrapHtmlEl.checked,
        seed: effectiveSeed,
      });
      textOut.value = res.output;
      textMeta.textContent = `${res.items} ${unitEl.value} · ${res.words} words · ${res.characters} chars`;
      lu.setStatus(textStatus, '', 'info');
    } catch (err) {
      textOut.value = '';
      textMeta.textContent = '–';
      lu.setStatus(textStatus, lu.errorText(err), 'error');
    }
  };

  corpusEl.addEventListener('change', updateText);
  unitEl.addEventListener('change', updateText);
  countEl.addEventListener('input', updateText);
  seedEl.addEventListener('input', updateText);
  startClassicEl.addEventListener('change', updateText);
  wrapHtmlEl.addEventListener('change', updateText);

  for (const btn of countPresetBtns) {
    btn.addEventListener('click', () => {
      countEl.value = btn.dataset.liCount;
      updateText();
    });
  }

  $('#li-seed-clear').addEventListener('click', () => {
    seedEl.value = '';
    activeRandomSeed = randomSeedString();
    updateText();
  });

  $('#li-text-regen').addEventListener('click', () => {
    if (!seedEl.value.trim()) activeRandomSeed = randomSeedString();
    updateText();
  });

  textDownloadBtn.addEventListener('click', () => {
    if (!textOut.value) {
      lu.setStatus(textStatus, 'Nothing to download yet.', 'error');
      return;
    }
    const isHtml = wrapHtmlEl.checked;
    lu.triggerDownload(
      isHtml ? 'placeholder.html' : 'placeholder.txt',
      textOut.value + '\n',
      isHtml ? 'text/html;charset=utf-8' : 'text/plain;charset=utf-8',
    );
  });

  // Image tab
  const imgW = $('#li-img-w');
  const imgH = $('#li-img-h');
  const imgLabel = $('#li-img-label');
  const imgBgPicker = $('#li-img-bg-picker');
  const imgBg = $('#li-img-bg');
  const imgFgPicker = $('#li-img-fg-picker');
  const imgFg = $('#li-img-fg');
  const imgGuides = $('#li-img-guides');
  const imgPreview = $('#li-img-preview');
  const imgUri = $('#li-img-uri');
  const imgMeta = $('#li-img-meta');
  const imgStatus = $('#li-img-status');
  const sizeBtns = $$('[data-li-size]');
  const paletteBtns = $$('[data-li-palette]');

  let currentSVG = null;
  let currentDims = { width: 1200, height: 630 };
  let previewBlobUrl = '';

  const syncImagePresets = () => {
    const dimKey = `${imgW.value.trim()}x${imgH.value.trim()}`;
    for (const btn of sizeBtns) {
      btn.setAttribute('aria-pressed', String(btn.dataset.liSize === dimKey));
    }
    const bgVal = imgBg.value.trim().toLowerCase();
    const fgVal = imgFg.value.trim().toLowerCase();
    for (const btn of paletteBtns) {
      const p = COLOR_PRESETS.find((c) => c.id === btn.dataset.liPalette);
      btn.setAttribute('aria-pressed', String(Boolean(p && p.background === bgVal && p.foreground === fgVal)));
    }
  };

  const updateImage = () => {
    syncImagePresets();
    const rawW = imgW.value.trim();
    const rawH = imgH.value.trim();
    const w = /^-?\d+$/.test(rawW) ? Number.parseInt(rawW, 10) : Number.NaN;
    const h = /^-?\d+$/.test(rawH) ? Number.parseInt(rawH, 10) : Number.NaN;

    try {
      const res = generateSVG({
        width: w,
        height: h,
        label: imgLabel.value,
        background: imgBg.value,
        foreground: imgFg.value,
        guides: imgGuides.checked,
      });
      currentSVG = res;
      currentDims = { width: w, height: h };
      if (previewBlobUrl) URL.revokeObjectURL(previewBlobUrl);
      previewBlobUrl = URL.createObjectURL(new Blob([res.svg], { type: 'image/svg+xml' }));
      imgPreview.src = previewBlobUrl;
      imgPreview.alt = `Placeholder image ${res.label}`;
      imgPreview.hidden = false;
      imgUri.value = res.dataUri;
      imgMeta.textContent = `${w} × ${h} · ${lu.formatBytes(res.bytes)} SVG`;
      lu.setStatus(imgStatus, '', 'info');
    } catch (err) {
      currentSVG = null;
      imgPreview.hidden = true;
      imgUri.value = '';
      imgMeta.textContent = '–';
      lu.setStatus(imgStatus, lu.errorText(err), 'error');
    }
  };

  imgW.addEventListener('input', updateImage);
  imgH.addEventListener('input', updateImage);
  imgLabel.addEventListener('input', updateImage);
  imgGuides.addEventListener('change', updateImage);

  imgBgPicker.addEventListener('input', () => {
    imgBg.value = imgBgPicker.value.toLowerCase();
    updateImage();
  });
  imgBg.addEventListener('input', () => {
    const v = imgBg.value.trim().toLowerCase();
    if (isHexColor(v)) imgBgPicker.value = v;
    updateImage();
  });

  imgFgPicker.addEventListener('input', () => {
    imgFg.value = imgFgPicker.value.toLowerCase();
    updateImage();
  });
  imgFg.addEventListener('input', () => {
    const v = imgFg.value.trim().toLowerCase();
    if (isHexColor(v)) imgFgPicker.value = v;
    updateImage();
  });

  for (const btn of sizeBtns) {
    btn.addEventListener('click', () => {
      const [w, h] = btn.dataset.liSize.split('x');
      imgW.value = w;
      imgH.value = h;
      updateImage();
    });
  }

  for (const btn of paletteBtns) {
    btn.addEventListener('click', () => {
      const p = COLOR_PRESETS.find((c) => c.id === btn.dataset.liPalette);
      if (!p) return;
      imgBg.value = p.background;
      imgBgPicker.value = p.background;
      imgFg.value = p.foreground;
      imgFgPicker.value = p.foreground;
      updateImage();
    });
  }

  $('#li-img-copy-svg').addEventListener('click', (event) => {
    if (!currentSVG) {
      lu.setStatus(imgStatus, 'Fix the image settings before copying SVG.', 'error');
      return;
    }
    lu.copyText(currentSVG.svg, event.currentTarget);
  });

  $('#li-img-dl-svg').addEventListener('click', () => {
    if (!currentSVG) {
      lu.setStatus(imgStatus, 'Fix the image settings before downloading SVG.', 'error');
      return;
    }
    lu.triggerDownload(
      `placeholder-${currentDims.width}x${currentDims.height}.svg`,
      currentSVG.svg,
      'image/svg+xml;charset=utf-8',
    );
  });

  $('#li-img-dl-png').addEventListener('click', async () => {
    if (!currentSVG || !previewBlobUrl) {
      lu.setStatus(imgStatus, 'Fix the image settings before downloading PNG.', 'error');
      return;
    }
    try {
      const img = new Image();
      await new Promise((resolve, reject) => {
        img.onload = resolve;
        img.onerror = () => reject(new Error('Could not rasterize SVG to PNG'));
        img.src = previewBlobUrl;
      });
      const canvas = document.createElement('canvas');
      canvas.width = currentDims.width;
      canvas.height = currentDims.height;
      const ctx = canvas.getContext('2d');
      ctx.drawImage(img, 0, 0, currentDims.width, currentDims.height);
      const blob = await new Promise((resolve, reject) => {
        canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('PNG encoding failed'))), 'image/png');
      });
      lu.triggerDownload(`placeholder-${currentDims.width}x${currentDims.height}.png`, blob, 'image/png');
      lu.setStatus(imgStatus, `Exported ${currentDims.width}×${currentDims.height} PNG (${lu.formatBytes(blob.size)}).`, 'ok');
    } catch (err) {
      lu.setStatus(imgStatus, lu.errorText(err), 'error');
    }
  });

  updateText();
  updateImage();
}

export const mcp = {
  generate_text: ({ corpus = 'lorem', unit = 'paragraphs', count = 3, start_classic = false, wrap_html = false, seed = '' } = {}) =>
    generateText({ corpus, unit, count: Number(count) || 3, startClassic: Boolean(start_classic), wrapHtml: Boolean(wrap_html), seed }),
  generate_svg: ({ width = 640, height = 360, label = '', background = '', foreground = '', guides = false } = {}) =>
    generateSVG({ width: Number(width) || 640, height: Number(height) || 360, label, background, foreground, guides: Boolean(guides) }),
};
