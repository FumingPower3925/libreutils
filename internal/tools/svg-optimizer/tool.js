// SVG Optimizer & Recolor: safe XML/SVG parser, optimizer, and color remapper.
// Browser twin of pkg/tools/svgopt.

const MAX_INPUT_BYTES = 5 * 1024 * 1024;
const MAX_NEST_DEPTH = 256;

const EDITOR_PREFIXES = ['inkscape:', 'sodipodi:', 'sketch:', 'figma:', 'i:', 'dc:', 'cc:', 'rdf:', 'illustrator:'];
const EDITOR_XMLNS = new Set([
  'xmlns:inkscape', 'xmlns:sodipodi', 'xmlns:sketch', 'xmlns:dc', 'xmlns:cc',
  'xmlns:rdf', 'xmlns:i', 'xmlns:figma', 'xmlns:illustrator',
]);
const NUMERIC_ATTRS = new Set([
  'x', 'y', 'x1', 'y1', 'x2', 'y2', 'cx', 'cy', 'r', 'rx', 'ry',
  'width', 'height', 'stroke-width', 'stroke-miterlimit',
  'opacity', 'fill-opacity', 'stroke-opacity',
  'viewbox', 'points', 'd', 'transform',
]);
const COLOR_ATTRS = new Set(['fill', 'stroke', 'stop-color']);

const SAMPLE_SVG = `<?xml version="1.0" encoding="UTF-8"?>
<!-- Exported from Vector Studio -->
<svg xmlns="http://www.w3.org/2000/svg"
     xmlns:inkscape="http://www.inkscape.org/namespaces/inkscape"
     xmlns:sodipodi="http://sodipodi.sourceforge.net/DTD/sodipodi-0.dtd"
     width="128" height="128" viewBox="0 0 128.0000 128.0000"
     inkscape:version="1.3">
  <metadata>
    <rdf:RDF><cc:Work/></rdf:RDF>
  </metadata>
  <defs></defs>
  <g></g>
  <g id="badge">
    <rect x="8.0000" y="8.0000" width="112.0000" height="112.0000" rx="20.0000" fill="#c84326"/>
    <path d="M 38.0000 32.5000 L 38.0000 94.0000 L 86.2500 94.0000" fill="none" stroke="#ffffff" stroke-width="12.0000" stroke-linecap="round" stroke-linejoin="round"/>
    <circle cx="92.0000" cy="36.0000" r="9.5000" fill="#f8ecd2"/>
  </g>
</svg>`;

export function defaultOptions() {
  return {
    removeXMLDecl: true,
    removeComments: true,
    removeMetadata: true,
    removeEmptyContainers: true,
    collapseWhitespace: true,
    removeDimensions: false,
    precision: 2,
    recolorMap: {},
    useCurrentColor: false,
  };
}

function localName(name) {
  const idx = name.indexOf(':');
  return idx >= 0 ? name.slice(idx + 1) : name;
}

function findDoctypeEnd(s) {
  let inBracket = false;
  let quote = '';
  for (let i = 0; i < s.length; i++) {
    const ch = s[i];
    if (quote) {
      if (ch === quote) quote = '';
      continue;
    }
    if (ch === '"' || ch === "'") quote = ch;
    else if (ch === '[') inBracket = true;
    else if (ch === ']') inBracket = false;
    else if (ch === '>' && !inBracket) return i;
  }
  return -1;
}

class SVGParser {
  constructor(src) {
    this.src = src;
    this.pos = 0;
  }

  skipSpace() {
    while (this.pos < this.src.length) {
      const ch = this.src[this.pos];
      if (ch === ' ' || ch === '\t' || ch === '\r' || ch === '\n') this.pos++;
      else break;
    }
  }

  readName() {
    const start = this.pos;
    while (this.pos < this.src.length) {
      const code = this.src.charCodeAt(this.pos);
      const isAlpha = (code >= 97 && code <= 122) || (code >= 65 && code <= 90);
      const isDigit = code >= 48 && code <= 57 && this.pos > start;
      const isSym = code === 95 || code === 45 || code === 58 || code === 46; // _ - : .
      if (isAlpha || isDigit || isSym) this.pos++;
      else break;
    }
    if (this.pos === start) throw new Error('empty name');
    return this.src.slice(start, this.pos);
  }

  parseNodes(depth, parentTag) {
    if (depth > MAX_NEST_DEPTH) throw new Error('SVG nesting depth exceeds limit');
    const nodes = [];
    while (this.pos < this.src.length) {
      const lt = this.src.indexOf('<', this.pos);
      if (lt < 0) {
        const text = this.src.slice(this.pos);
        this.pos = this.src.length;
        if (!parentTag && text.trim() !== '') throw new Error('unexpected text outside root <svg> element');
        if (text !== '') nodes.push({ kind: 'text', text });
        break;
      }
      if (lt > this.pos) {
        const text = this.src.slice(this.pos, lt);
        this.pos = lt;
        if (!parentTag && text.trim() !== '') throw new Error('unexpected text outside root <svg> element');
        nodes.push({ kind: 'text', text });
      }
      const rem = this.src.slice(this.pos);
      if (rem.startsWith('<!--')) {
        const end = rem.indexOf('-->', 4);
        if (end < 0) throw new Error('unclosed XML comment');
        const comment = rem.slice(0, end + 3);
        this.pos += comment.length;
        nodes.push({ kind: 'comment', text: comment });
      } else if (rem.startsWith('<![CDATA[')) {
        const end = rem.indexOf(']]>', 9);
        if (end < 0) throw new Error('unclosed CDATA section');
        const cdata = rem.slice(0, end + 3);
        this.pos += cdata.length;
        nodes.push({ kind: 'cdata', text: cdata });
      } else if (rem.startsWith('<?')) {
        const end = rem.indexOf('?>', 2);
        if (end < 0) throw new Error('unclosed XML processing instruction');
        const pi = rem.slice(0, end + 2);
        this.pos += pi.length;
        nodes.push({ kind: 'pi', text: pi });
      } else if (rem.startsWith('<!DOCTYPE') || rem.startsWith('<!doctype')) {
        const end = findDoctypeEnd(rem);
        if (end < 0) throw new Error('unclosed DOCTYPE declaration');
        this.pos += end + 1;
      } else if (rem.startsWith('</')) {
        this.pos += 2;
        let endName;
        try {
          endName = this.readName();
        } catch {
          throw new Error('invalid closing tag name');
        }
        this.skipSpace();
        if (this.pos >= this.src.length || this.src[this.pos] !== '>') {
          throw new Error(`malformed closing tag </${endName}>`);
        }
        this.pos++;
        if (!parentTag) throw new Error(`unexpected closing tag </${endName}>`);
        if (endName !== parentTag) throw new Error(`mismatched closing tag </${endName}> for <${parentTag}>`);
        return nodes;
      } else {
        nodes.push(this.parseElement(depth));
      }
    }
    if (parentTag) throw new Error(`unclosed tag <${parentTag}>`);
    return nodes;
  }

  parseElement(depth) {
    this.pos++; // '<'
    let name;
    try {
      name = this.readName();
    } catch {
      throw new Error('invalid XML tag name');
    }
    const attrs = [];
    const seen = new Set();
    let selfClosing = false;
    while (true) {
      this.skipSpace();
      if (this.pos >= this.src.length) throw new Error(`unclosed start tag <${name}>`);
      if (this.src.startsWith('/>', this.pos)) {
        this.pos += 2;
        selfClosing = true;
        break;
      }
      if (this.src[this.pos] === '>') {
        this.pos++;
        break;
      }
      let aName;
      try {
        aName = this.readName();
      } catch {
        throw new Error(`invalid attribute in <${name}>`);
      }
      this.skipSpace();
      if (this.pos >= this.src.length || this.src[this.pos] !== '=') {
        throw new Error(`missing '=' after attribute "${aName}" in <${name}>`);
      }
      this.pos++;
      this.skipSpace();
      if (this.pos >= this.src.length || (this.src[this.pos] !== '"' && this.src[this.pos] !== "'")) {
        throw new Error(`attribute "${aName}" in <${name}> must be quoted`);
      }
      const quote = this.src[this.pos++];
      const start = this.pos;
      while (this.pos < this.src.length && this.src[this.pos] !== quote) this.pos++;
      if (this.pos >= this.src.length) throw new Error(`unclosed quote for attribute "${aName}" in <${name}>`);
      const value = this.src.slice(start, this.pos);
      this.pos++;
      if (!seen.has(aName)) {
        seen.add(aName);
        attrs.push({ name: aName, value });
      }
    }
    const elem = { kind: 'element', name, attrs, children: [] };
    if (!selfClosing) {
      elem.children = this.parseNodes(depth + 1, name);
    }
    return elem;
  }
}

function parseSVG(input) {
  const p = new SVGParser(input);
  const nodes = p.parseNodes(0, '');
  let root = null;
  let elemCount = 0;
  for (const n of nodes) {
    if (n.kind === 'element') {
      elemCount++;
      root = n;
    }
  }
  if (elemCount === 0 || !root) throw new Error('no root <svg> element found');
  if (elemCount > 1) throw new Error('SVG document must have a single root element');
  if (localName(root.name).toLowerCase() !== 'svg') {
    throw new Error(`root element is <${root.name}>, expected <svg>`);
  }
  return { nodes, root };
}

function isEditorName(name) {
  const lower = name.toLowerCase();
  return EDITOR_PREFIXES.some((p) => lower.startsWith(p));
}

function stripMetadata(n) {
  if (n.kind !== 'element') return;
  n.attrs = n.attrs.filter((a) => {
    const lower = a.name.toLowerCase();
    return !isEditorName(lower) && !EDITOR_XMLNS.has(lower) && lower !== 'data-name' && lower !== 'xml:space';
  });
  const kept = [];
  for (const c of n.children) {
    if (c.kind === 'element') {
      const lower = c.name.toLowerCase();
      if (lower === 'metadata' || isEditorName(lower)) continue;
      stripMetadata(c);
    }
    kept.push(c);
  }
  n.children = kept;
}

function isDigit(code) {
  return code >= 48 && code <= 57;
}

function roundHalfAwayFromZero(v) {
  return v < 0 ? -Math.round(-v) : Math.round(v);
}

function formatFixedTrimmed(v, prec) {
  const pow = Math.pow(10, prec);
  const r = roundHalfAwayFromZero(v * pow) / pow;
  if (r === 0) return '0';
  let s = r.toFixed(prec);
  if (prec > 0 && s.includes('.')) {
    s = s.replace(/0+$/, '').replace(/\.$/, '');
  }
  return s === '-0' ? '0' : s;
}

function trimDecimalsInString(s, prec) {
  let out = '';
  let i = 0;
  while (i < s.length) {
    const ch = s[i];
    const nextCode = i + 1 < s.length ? s.charCodeAt(i + 1) : -1;
    const isSign = (ch === '-' || ch === '+') && (isDigit(nextCode) || s[i + 1] === '.');
    if (isDigit(s.charCodeAt(i)) || isSign || (ch === '.' && isDigit(nextCode))) {
      const start = i;
      if (ch === '-' || ch === '+') i++;
      while (i < s.length && isDigit(s.charCodeAt(i))) i++;
      let hasDot = false;
      if (i < s.length && s[i] === '.') {
        hasDot = true;
        i++;
        while (i < s.length && isDigit(s.charCodeAt(i))) i++;
      }
      let hasExp = false;
      if (i < s.length && (s[i] === 'e' || s[i] === 'E')) {
        let j = i + 1;
        if (j < s.length && (s[j] === '+' || s[j] === '-')) j++;
        if (j < s.length && isDigit(s.charCodeAt(j))) {
          hasExp = true;
          i = j;
          while (i < s.length && isDigit(s.charCodeAt(i))) i++;
        }
      }
      const tok = s.slice(start, i);
      if (hasDot && !hasExp) {
        const v = Number(tok);
        if (Number.isFinite(v)) {
          out += formatFixedTrimmed(v, prec);
          continue;
        }
      }
      out += tok;
      continue;
    }
    out += ch;
    i++;
  }
  return out;
}

function trimNumbers(n, prec) {
  if (n.kind !== 'element') return;
  for (const a of n.attrs) {
    if (NUMERIC_ATTRS.has(a.name.toLowerCase())) {
      a.value = trimDecimalsInString(a.value, prec);
    }
  }
  for (const c of n.children) trimNumbers(c, prec);
}

function removeRootDimensions(root) {
  const hasViewBox = root.attrs.some((a) => a.name.toLowerCase() === 'viewbox' && a.value.trim() !== '');
  if (!hasViewBox) return;
  root.attrs = root.attrs.filter((a) => {
    const l = a.name.toLowerCase();
    return l !== 'width' && l !== 'height';
  });
}

function pruneEmptyContainers(n) {
  if (n.kind !== 'element') return false;
  n.children = n.children.filter((c) => (c.kind === 'element' ? !pruneEmptyContainers(c) : true));
  const lower = localName(n.name).toLowerCase();
  if (lower !== 'defs' && lower !== 'g') return false;
  for (const c of n.children) {
    if (c.kind === 'element' || c.kind === 'cdata') return false;
    if (c.kind === 'text' && c.text.trim() !== '') return false;
  }
  if (lower === 'defs') return true;
  return !n.attrs.some((a) => a.name.toLowerCase() === 'id');
}

function normalizeSVGColor(raw) {
  const s = String(raw ?? '').trim().toLowerCase();
  if (!s || s === 'none' || s === 'transparent' || s === 'inherit' || s === 'currentcolor' || s.startsWith('url(')) {
    return null;
  }
  if (s.startsWith('#')) {
    const h = s.slice(1);
    if (/^[0-9a-f]{3}$/.test(h)) return `#${h[0]}${h[0]}${h[1]}${h[1]}${h[2]}${h[2]}`;
    if (/^[0-9a-f]{6}$/.test(h)) return `#${h}`;
    return null;
  }
  if (/^[a-z]+$/.test(s)) return s;
  if (s.startsWith('rgb(') && s.endsWith(')')) return s;
  return null;
}

function collectColors(root) {
  const set = new Set();
  const walk = (n) => {
    if (n.kind !== 'element') return;
    for (const a of n.attrs) {
      if (COLOR_ATTRS.has(a.name.toLowerCase())) {
        const norm = normalizeSVGColor(a.value);
        if (norm) set.add(norm);
      }
    }
    for (const c of n.children) walk(c);
  };
  walk(root);
  return Array.from(set).sort();
}

function applyRecolor(root, recolorMap, useCurrentColor) {
  const normMap = new Map();
  if (recolorMap) {
    for (const [k, v] of Object.entries(recolorMap)) {
      const nk = normalizeSVGColor(k);
      if (nk) normMap.set(nk, String(v ?? '').trim());
    }
  }
  const walk = (n) => {
    if (n.kind !== 'element') return;
    for (const a of n.attrs) {
      if (!COLOR_ATTRS.has(a.name.toLowerCase())) continue;
      const norm = normalizeSVGColor(a.value);
      if (!norm) continue;
      if (useCurrentColor) {
        a.value = 'currentColor';
      } else {
        const repl = normMap.get(norm);
        if (repl) a.value = repl;
      }
    }
    for (const c of n.children) walk(c);
  };
  walk(root);
}

function escapeAttr(s) {
  return s.replaceAll('"', '&quot;');
}

function collapseSpaces(s) {
  const parts = s.trim().split(/\s+/).filter(Boolean);
  return parts.join(' ');
}

function writeNode(n, opts, isTop) {
  if (n.kind === 'pi') {
    if (opts.removeXMLDecl && n.text.toLowerCase().startsWith('<?xml')) return '';
    return opts.collapseWhitespace ? n.text : `${n.text}\n`;
  }
  if (n.kind === 'comment') return opts.removeComments ? '' : n.text;
  if (n.kind === 'cdata') return n.text;
  if (n.kind === 'text') {
    if (isTop) return '';
    return opts.collapseWhitespace ? collapseSpaces(n.text) : n.text;
  }
  let out = `<${n.name}`;
  for (const a of n.attrs) {
    out += ` ${a.name}="${escapeAttr(a.value)}"`;
  }
  const hasVisibleChild = n.children.some((c) => {
    if (c.kind === 'comment' && opts.removeComments) return false;
    if (c.kind === 'text' && opts.collapseWhitespace && c.text.trim() === '') return false;
    return true;
  });
  if (!hasVisibleChild) return `${out}/>`;
  out += '>';
  const ln = localName(n.name).toLowerCase();
  const preserveText = ln === 'text' || ln === 'tspan';
  for (const c of n.children) {
    if (preserveText && c.kind === 'text') out += c.text;
    else out += writeNode(c, opts, false);
  }
  return `${out}</${n.name}>`;
}

const utf8Encoder = new TextEncoder();

export function optimizeSVG(input, options = {}) {
  const src = String(input ?? '');
  const beforeBytes = utf8Encoder.encode(src).length;
  if (beforeBytes > MAX_INPUT_BYTES) throw new Error(`SVG exceeds maximum size of ${MAX_INPUT_BYTES} bytes`);
  if (!src.trim()) throw new Error('SVG input is empty');
  const opts = { ...defaultOptions(), ...options };
  const { nodes, root } = parseSVG(src);
  const colors = collectColors(root);

  if (opts.removeMetadata) stripMetadata(root);
  if (opts.precision >= 0) trimNumbers(root, Math.min(opts.precision, 6));
  if (opts.removeDimensions) removeRootDimensions(root);
  if (opts.useCurrentColor || (opts.recolorMap && Object.keys(opts.recolorMap).length > 0)) {
    applyRecolor(root, opts.recolorMap, opts.useCurrentColor);
  }
  if (opts.removeEmptyContainers) pruneEmptyContainers(root);

  const output = nodes.map((n) => writeNode(n, opts, true)).join('').trim();
  const afterBytes = utf8Encoder.encode(output).length;
  const savedBytes = beforeBytes - afterBytes;
  const savedPercent = beforeBytes > 0 ? roundHalfAwayFromZero((savedBytes / beforeBytes) * 1000) / 10 : 0;

  return { output, beforeBytes, afterBytes, savedBytes, savedPercent, colors };
}

export function extractColors(input) {
  const src = String(input ?? '');
  const bytes = utf8Encoder.encode(src).length;
  if (bytes > MAX_INPUT_BYTES) throw new Error(`SVG exceeds maximum size of ${MAX_INPUT_BYTES} bytes`);
  if (!src.trim()) throw new Error('SVG input is empty');
  const { root } = parseSVG(src);
  return collectColors(root);
}

// --- UI controller ----------------------------------------------------------

function makeColorSwatch(lu, color) {
  const canvas = lu.el('canvas', { class: 'svg-swatch-canvas', width: '24', height: '24', 'aria-hidden': 'true' });
  const ctx = canvas.getContext('2d');
  if (ctx) {
    ctx.fillStyle = color;
    ctx.fillRect(0, 0, 24, 24);
  }
  return canvas;
}

export function init(lu) {
  const { $, el, formatBytes, setStatus, errorText, bindDropzone, triggerDownload, readFile } = lu;

  const dropzone = $('#svg-dropzone');
  const fileInput = $('#svg-file');
  const inputArea = $('#svg-input');
  const sampleBtn = $('#svg-sample');
  const clearBtn = $('#svg-clear');
  const statusArea = $('#svg-status');
  const statsBar = $('#svg-stats');
  const beforeEl = $('#svg-before');
  const afterEl = $('#svg-after');
  const savedEl = $('#svg-saved');
  const previewImg = $('#svg-preview-img');
  const previewEmpty = $('#svg-preview-empty');
  const currentColorCheck = $('#svg-current-color');
  const colorsList = $('#svg-colors-list');
  const colorsEmpty = $('#svg-colors-empty');
  const recolorReset = $('#svg-recolor-reset');
  const outputArea = $('#svg-output');
  const downloadBtn = $('#svg-download');

  const optXML = $('#svg-opt-xml');
  const optComments = $('#svg-opt-comments');
  const optMeta = $('#svg-opt-meta');
  const optEmpty = $('#svg-opt-empty');
  const optWS = $('#svg-opt-ws');
  const optDims = $('#svg-opt-dims');
  const optPrec = $('#svg-opt-prec');

  let previewURL = null;
  let recolorMap = {};
  let detectedColorsKey = '';
  let sourceName = 'optimized.svg';

  function revokePreview() {
    if (previewURL) {
      URL.revokeObjectURL(previewURL);
      previewURL = null;
    }
    previewImg.removeAttribute('src');
    previewImg.hidden = true;
    previewEmpty.hidden = false;
  }

  function showPreview(svgMarkup) {
    if (previewURL) URL.revokeObjectURL(previewURL);
    previewURL = URL.createObjectURL(new Blob([svgMarkup], { type: 'image/svg+xml' }));
    previewImg.src = previewURL;
    previewImg.hidden = false;
    previewEmpty.hidden = true;
  }

  function renderColorControls(colors) {
    const key = colors.join('|');
    if (key === detectedColorsKey) return;
    detectedColorsKey = key;
    recolorMap = {};
    if (colors.length === 0) {
      colorsList.replaceChildren();
      colorsEmpty.hidden = false;
      recolorReset.disabled = true;
      return;
    }
    colorsEmpty.hidden = true;
    recolorReset.disabled = false;
    colorsList.replaceChildren(...colors.map((orig) => {
      const hexDefault = /^#[0-9a-f]{6}$/i.test(orig) ? orig : '#000000';
      const swatch = makeColorSwatch(lu, orig);
      const picker = el('input', {
        type: 'color',
        class: 'svg-color-picker',
        value: hexDefault,
        'aria-label': `Replace ${orig}`,
      });
      const text = el('input', {
        type: 'text',
        class: 'mono svg-color-input',
        value: orig,
        'aria-label': `Replacement value for ${orig}`,
      });
      const updateSwatch = (val) => {
        const ctx = swatch.getContext('2d');
        if (ctx) {
          ctx.clearRect(0, 0, 24, 24);
          ctx.fillStyle = /^#[0-9a-f]{3,6}$/i.test(val) || /^[a-z]+$/i.test(val) ? val : orig;
          ctx.fillRect(0, 0, 24, 24);
        }
      };
      picker.addEventListener('input', () => {
        text.value = picker.value;
        recolorMap[orig] = picker.value;
        currentColorCheck.checked = false;
        updateSwatch(picker.value);
        runOptimize();
      });
      text.addEventListener('input', () => {
        const v = text.value.trim();
        if (v && v !== orig) recolorMap[orig] = v;
        else delete recolorMap[orig];
        if (/^#[0-9a-f]{6}$/i.test(v)) picker.value = v;
        currentColorCheck.checked = false;
        updateSwatch(v || orig);
        runOptimize();
      });
      return el('div', { class: 'svg-color-row' },
        swatch,
        el('span', { class: 'svg-color-orig mono', text: orig }),
        picker,
        text,
      );
    }));
  }

  function runOptimize() {
    const raw = inputArea.value;
    if (!raw.trim()) {
      outputArea.value = '';
      statsBar.hidden = true;
      downloadBtn.disabled = true;
      detectedColorsKey = '';
      recolorMap = {};
      colorsList.replaceChildren();
      colorsEmpty.hidden = false;
      recolorReset.disabled = true;
      revokePreview();
      setStatus(statusArea, '', 'info');
      return;
    }
    try {
      const res = optimizeSVG(raw, {
        removeXMLDecl: optXML.checked,
        removeComments: optComments.checked,
        removeMetadata: optMeta.checked,
        removeEmptyContainers: optEmpty.checked,
        collapseWhitespace: optWS.checked,
        removeDimensions: optDims.checked,
        precision: Number(optPrec.value),
        recolorMap,
        useCurrentColor: currentColorCheck.checked,
      });
      renderColorControls(res.colors);
      outputArea.value = res.output;
      beforeEl.textContent = `Before: ${formatBytes(res.beforeBytes)}`;
      afterEl.textContent = `After: ${formatBytes(res.afterBytes)}`;
      savedEl.textContent = res.savedBytes >= 0
        ? `Saved: ${formatBytes(res.savedBytes)} (${res.savedPercent.toFixed(1)}%)`
        : `Delta: +${formatBytes(-res.savedBytes)}`;
      statsBar.hidden = false;
      downloadBtn.disabled = false;
      showPreview(res.output);
      setStatus(statusArea, `Optimized SVG (${res.savedPercent.toFixed(1)}% saved).`, 'ok');
    } catch (err) {
      outputArea.value = '';
      statsBar.hidden = true;
      downloadBtn.disabled = true;
      revokePreview();
      setStatus(statusArea, errorText(err), 'error');
    }
  }

  inputArea.addEventListener('input', runOptimize);
  for (const ctrl of [optXML, optComments, optMeta, optEmpty, optWS, optDims, optPrec, currentColorCheck]) {
    ctrl.addEventListener('change', runOptimize);
  }
  sampleBtn.addEventListener('click', () => {
    sourceName = 'sample-badge.svg';
    detectedColorsKey = '';
    recolorMap = {};
    currentColorCheck.checked = false;
    inputArea.value = SAMPLE_SVG;
    runOptimize();
  });
  clearBtn.addEventListener('click', () => {
    inputArea.value = '';
    currentColorCheck.checked = false;
    const strip = $('.dropzone-file', dropzone);
    if (strip) strip.hidden = true;
    runOptimize();
  });
  recolorReset.addEventListener('click', () => {
    currentColorCheck.checked = false;
    detectedColorsKey = '';
    recolorMap = {};
    runOptimize();
  });
  downloadBtn.addEventListener('click', () => {
    if (!outputArea.value) return;
    triggerDownload(sourceName, outputArea.value, 'image/svg+xml');
  });

  bindDropzone(dropzone, fileInput, async (files) => {
    if (!files.length) return;
    const file = files[0];
    try {
      const bytes = await readFile(file, MAX_INPUT_BYTES);
      const text = new TextDecoder('utf-8').decode(bytes);
      sourceName = file.name.toLowerCase().endsWith('.svg') ? file.name.replace(/\.svg$/i, '.min.svg') : 'optimized.svg';
      detectedColorsKey = '';
      recolorMap = {};
      inputArea.value = text;
      runOptimize();
    } catch (err) {
      setStatus(statusArea, errorText(err), 'error');
    }
  });
}

export const mcp = {
  optimize: (args = {}) => {
    if (typeof args.svg !== 'string' || !args.svg.trim()) throw new Error('svg is required');
    const opts = defaultOptions();
    if (args.remove_xml_decl !== undefined) opts.removeXMLDecl = Boolean(args.remove_xml_decl);
    if (args.remove_comments !== undefined) opts.removeComments = Boolean(args.remove_comments);
    if (args.remove_metadata !== undefined) opts.removeMetadata = Boolean(args.remove_metadata);
    if (args.remove_empty_containers !== undefined) opts.removeEmptyContainers = Boolean(args.remove_empty_containers);
    if (args.collapse_whitespace !== undefined) opts.collapseWhitespace = Boolean(args.collapse_whitespace);
    if (args.remove_dimensions !== undefined) opts.removeDimensions = Boolean(args.remove_dimensions);
    if (args.precision !== undefined) opts.precision = Number(args.precision);
    if (args.recolor_map) opts.recolorMap = args.recolor_map;
    if (args.use_current_color !== undefined) opts.useCurrentColor = Boolean(args.use_current_color);
    return optimizeSVG(args.svg, opts);
  },
  extract_colors: ({ svg } = {}) => {
    if (typeof svg !== 'string' || !svg.trim()) throw new Error('svg is required');
    return { colors: extractColors(svg) };
  },
};
