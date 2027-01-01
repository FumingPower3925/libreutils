// Aspect Ratio Calculator.
//
// This is the browser twin of the Go package pkg/tools/aspectratio: the same
// reading of a width and a height, the same errors for the same bad input,
// the same simplified ratio and the same proportional resize. The tests hold
// the two to each other. The drawing of the frame is the only part that
// exists here alone.

export const MAX_DIMENSION = 1_000_000;

export const PRESETS = [
  { key: '16-9', label: '16:9 HD / 4K', width: 1920, height: 1080 },
  { key: '9-16', label: '9:16 Vertical', width: 1080, height: 1920 },
  { key: '4-3', label: '4:3', width: 1024, height: 768 },
  { key: '1-1', label: '1:1 Square', width: 1080, height: 1080 },
  { key: '4-5', label: '4:5 Portrait', width: 1080, height: 1350 },
  { key: '21-9', label: '21:9 Ultrawide', width: 2560, height: 1080 },
  { key: '3-2', label: '3:2 Photo', width: 1800, height: 1200 },
  { key: 'a4', label: 'A4 Paper', width: 2480, height: 3508 },
];

const STANDARDS = [
  ['16:9', 'Widescreen video (HD, 4K)', 16 / 9],
  ['9:16', 'Vertical video', 9 / 16],
  ['4:3', 'Classic screen and photo', 4 / 3],
  ['3:4', 'Portrait 4:3', 3 / 4],
  ['1:1', 'Square', 1],
  ['4:5', 'Portrait post', 4 / 5],
  ['5:4', 'Large-format photo', 5 / 4],
  ['21:9', 'Ultrawide', 21 / 9],
  ['3:2', '35 mm photo', 3 / 2],
  ['2:3', 'Portrait photo', 2 / 3],
  ['16:10', 'Laptop screen', 16 / 10],
  ['2:1', 'Wide banner', 2],
  ['1.414:1', 'ISO paper (A4), landscape', 1.4142135623730951],
  ['1:1.414', 'ISO paper (A4), portrait', 0.7071067811865476],
];

export const TOLERANCE = 0.02;

const WHOLE = /^[+-]?[0-9]+$/;
const DECIMAL = /^[+-]?(?:[0-9]+\.[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$|^[+-]?[0-9]+[eE][+-]?[0-9]+$/;

// parseDimension reads a width or a height. What is the word the error uses
// for it, such as "width".
export function parseDimension(what, text) {
  const s = text.replace(/^[ \t\r\n]+|[ \t\r\n]+$/g, '');
  if (s === '') throw new Error(`enter the ${what}`);
  if (DECIMAL.test(s)) throw new Error(`the ${what} must be a whole number of pixels`);
  if (!WHOLE.test(s)) throw new Error(`the ${what} "${s}" is not a number`);
  let digits = s.replace(/^[+-]+/, '');
  if (s.startsWith('-') && digits.replace(/^0+|0+$/g, '') !== '') throw new Error(`the ${what} must be greater than zero`);
  digits = digits.replace(/^0+/, '');
  if (digits === '') throw new Error(`the ${what} must be greater than zero`);
  if (digits.length > 9 || Number(digits) > MAX_DIMENSION) throw new Error(`the ${what} must be at most ${MAX_DIMENSION}`);
  return Number(digits);
}

function checkPair(w, h) {
  if (!(w >= 1 && w <= MAX_DIMENSION)) throw new Error(`the width must be between 1 and ${MAX_DIMENSION}`);
  if (!(h >= 1 && h <= MAX_DIMENSION)) throw new Error(`the height must be between 1 and ${MAX_DIMENSION}`);
}

export function gcd(a, b) {
  while (b !== 0) [a, b] = [b, a % b];
  return a;
}

// round rounds half away from zero to the given number of decimals.
export function round(v, decimals) {
  const p = 10 ** decimals;
  let r = Math.floor(Math.abs(v) * p + 0.5) / p;
  if (v < 0) r = -r;
  return r === 0 ? 0 : r;
}

export function analyze(w, h) {
  checkPair(w, h);
  const divisor = gcd(w, h);
  const info = { width: w, height: h, gcd: divisor, ratioW: w / divisor, ratioH: h / divisor };
  info.ratio = `${info.ratioW}:${info.ratioH}`;
  const value = w / h;
  info.decimal = round(value, 3);
  info.decimalText = String(info.decimal);
  info.megapixels = round((w * h) / 1e6, 3);
  info.megapixelsText = info.megapixels === 0 ? '< 0.001' : String(info.megapixels);
  info.orientation = w > h ? 'Landscape' : w < h ? 'Portrait' : 'Square';
  info.css = `aspect-ratio: ${info.ratioW} / ${info.ratioH};`;
  info.closest = { ratio: '', name: '', exact: false };
  let best = Infinity;
  for (const [ratio, name, standard] of STANDARDS) {
    const d = Math.abs(value - standard) / standard;
    if (d <= TOLERANCE && d < best) {
      best = d;
      info.closest = { ratio, name, exact: ratio === info.ratio };
    }
  }
  return info;
}

function scale(other, of, to) {
  const num = to * other;
  const top = 2 * num + of;
  const bottom = 2 * of;
  let q = (top - (top % bottom)) / bottom;
  if (q < 1) q = 1;
  return { value: q, exact: num % of === 0 };
}

// heightFor is the height that keeps the ratio of w by h at a new width.
export function heightFor(w, h, newWidth) {
  checkPair(w, h);
  if (!(newWidth >= 1 && newWidth <= MAX_DIMENSION)) throw new Error(`the width must be between 1 and ${MAX_DIMENSION}`);
  return scale(h, w, newWidth);
}

// widthFor is the width that keeps the ratio of w by h at a new height.
export function widthFor(w, h, newHeight) {
  checkPair(w, h);
  if (!(newHeight >= 1 && newHeight <= MAX_DIMENSION)) throw new Error(`the height must be between 1 and ${MAX_DIMENSION}`);
  return scale(w, h, newHeight);
}

// frameBox is the largest box of the ratio w by h that fits a canvas with a
// margin, centred in it.
export function frameBox(canvasW, canvasH, w, h, margin) {
  const factor = Math.min((canvasW - 2 * margin) / w, (canvasH - 2 * margin) / h);
  const width = Math.max(1, Math.round(w * factor));
  const height = Math.max(1, Math.round(h * factor));
  return { x: Math.round((canvasW - width) / 2), y: Math.round((canvasH - height) / 2), width, height };
}

const errorMessage = (err) => {
  const text = String(err.message);
  return text.charAt(0).toUpperCase() + text.slice(1) + '.';
};

export function init(lu) {
  const { $ } = lu;

  const widthField = $('#ar-width');
  const heightField = $('#ar-height');
  const status = $('#ar-status');
  const canvas = $('#ar-canvas');
  const cssField = $('#ar-css');
  const newWidth = $('#ar-new-width');
  const newHeight = $('#ar-new-height');
  const resizeStatus = $('#ar-resize-status');
  const resizeHint = $('#ar-resize-hint');
  const facts = {
    ratio: $('#ar-ratio'),
    decimal: $('#ar-decimal'),
    megapixels: $('#ar-megapixels'),
    orientation: $('#ar-orientation'),
    gcd: $('#ar-gcd'),
    closest: $('#ar-closest'),
  };
  const HINT = resizeHint.textContent;

  let info = null;
  let edited = null; // which resize field was typed in last

  const draw = () => {
    const ctx = canvas.getContext('2d');
    ctx.clearRect(0, 0, canvas.width, canvas.height);
    if (!info) return;
    // The colour of the text is the colour of the drawing, in either theme.
    const ink = getComputedStyle(canvas).color;
    const box = frameBox(canvas.width, canvas.height, info.width, info.height, 16);
    ctx.globalAlpha = 0.08;
    ctx.fillStyle = ink;
    ctx.fillRect(box.x, box.y, box.width, box.height);
    ctx.globalAlpha = 1;
    ctx.strokeStyle = ink;
    ctx.lineWidth = 2;
    ctx.strokeRect(box.x + 1, box.y + 1, box.width - 2, box.height - 2);
    ctx.globalAlpha = 0.35;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.moveTo(box.x, box.y);
    ctx.lineTo(box.x + box.width, box.y + box.height);
    ctx.moveTo(box.x + box.width, box.y);
    ctx.lineTo(box.x, box.y + box.height);
    ctx.stroke();
    ctx.globalAlpha = 1;
    ctx.fillStyle = ink;
    ctx.font = '600 18px ui-monospace, Menlo, Consolas, monospace';
    ctx.textAlign = 'center';
    ctx.textBaseline = 'middle';
    const label = `${info.width} × ${info.height}`;
    const room = box.width - 12;
    if (ctx.measureText(label).width <= room) ctx.fillText(label, box.x + box.width / 2, box.y + box.height / 2);
  };

  const showFacts = () => {
    facts.ratio.textContent = info ? info.ratio : '–';
    facts.decimal.textContent = info ? info.decimalText : '–';
    facts.megapixels.textContent = info ? `${info.megapixelsText} MP` : '–';
    facts.orientation.textContent = info ? info.orientation : '–';
    facts.gcd.textContent = info ? String(info.gcd) : '–';
    facts.closest.textContent = !info ? '–' : info.closest.ratio === '' ? 'None within 2%' : `${info.closest.ratio} ${info.closest.name}${info.closest.exact ? '' : ' (close)'}`;
    cssField.value = info ? info.css : '';
    canvas.setAttribute('aria-label', info ? `A ${info.orientation.toLowerCase()} frame, ${info.ratio}` : 'The shape of the frame');
  };

  const resize = () => {
    lu.setStatus(resizeStatus);
    resizeHint.textContent = HINT;
    if (!info || edited === null) return;
    const source = edited === 'width' ? newWidth : newHeight;
    const target = edited === 'width' ? newHeight : newWidth;
    if (source.value.trim() === '') {
      target.value = '';
      return;
    }
    try {
      const n = parseDimension(edited, source.value);
      const scaled = edited === 'width' ? heightFor(info.width, info.height, n) : widthFor(info.width, info.height, n);
      target.value = String(scaled.value);
      resizeHint.textContent = scaled.exact ? `Keeps ${info.ratio} exactly.` : `Keeps ${info.ratio}, rounded to the nearest pixel.`;
    } catch (err) {
      target.value = '';
      lu.setStatus(resizeStatus, errorMessage(err), 'error');
    }
  };

  const update = () => {
    try {
      info = analyze(parseDimension('width', widthField.value), parseDimension('height', heightField.value));
      lu.setStatus(status);
    } catch (err) {
      info = null;
      lu.setStatus(status, errorMessage(err), 'error');
    }
    showFacts();
    draw();
    resize();
  };

  for (const field of [widthField, heightField]) field.addEventListener('input', update);
  newWidth.addEventListener('input', () => {
    edited = 'width';
    resize();
  });
  newHeight.addEventListener('input', () => {
    edited = 'height';
    resize();
  });
  for (const button of document.querySelectorAll('[data-preset]')) {
    button.addEventListener('click', () => {
      const preset = PRESETS.find((p) => p.key === button.dataset.preset);
      widthField.value = String(preset.width);
      heightField.value = String(preset.height);
      update();
    });
  }
  $('#ar-swap').addEventListener('click', () => {
    [widthField.value, heightField.value] = [heightField.value, widthField.value];
    update();
  });
  // The drawing takes the colour of the theme, so it follows a change of it.
  new MutationObserver(draw).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
  matchMedia('(prefers-color-scheme: dark)').addEventListener('change', draw);
  update();
}

export const mcp = {
  analyze: ({ width, height } = {}) => analyze(width, height),
  scale: ({ width, height, new_width = 0, new_height = 0 } = {}) => {
    if (Boolean(new_width > 0) === Boolean(new_height > 0)) throw new Error('provide exactly one of new_width or new_height');
    return new_width > 0 ? heightFor(width, height, new_width) : widthFor(width, height, new_height);
  },
};
