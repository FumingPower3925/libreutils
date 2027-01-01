// CSS Unit Converter and Fluid clamp() Calculator.
//
// This is the browser twin of the Go package pkg/tools/cssunit: the same
// conversion through the CSS pixel, the same errors for the same bad input
// and the same clamp() rule, digit for digit. The tests hold the two to each
// other.

export const UNITS = ['px', 'rem', 'em', '%', 'pt', 'pc', 'cm', 'mm', 'in', 'vw', 'vh', 'vmin', 'vmax'];

export const DEFAULT_CONTEXT = { rootFont: 16, parentFont: 16, viewportW: 1440, viewportH: 900, dpi: 96 };

const NUMBER = /^[+-]?(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$/;

// parseNumber reads a decimal number. Words such as inf, hexadecimal and
// digit separators are not numbers here.
export function parseNumber(text) {
  const s = text.replace(/^[ \t\r\n]+|[ \t\r\n]+$/g, '');
  if (s === '') throw new Error('enter a number');
  if (!NUMBER.test(s)) throw new Error(`"${s}" is not a number`);
  const v = Number(s);
  if (!Number.isFinite(v)) throw new Error(`"${s}" is too large`);
  return v;
}

const positive = (v) => v > 0 && Number.isFinite(v);

export function validateContext(c) {
  for (const [name, value] of [
    ['root font size', c.rootFont],
    ['parent font size', c.parentFont],
    ['viewport width', c.viewportW],
    ['viewport height', c.viewportH],
    ['DPI', c.dpi],
  ]) {
    if (!positive(value)) throw new Error(`the ${name} must be a number greater than zero`);
  }
}

// pxPer is the number of CSS pixels in one of the unit, for the context.
function pxPer(unit, c) {
  switch (unit) {
    case 'px': return 1;
    case 'rem': return c.rootFont;
    case 'em': return c.parentFont;
    case '%': return c.parentFont / 100;
    case 'in': return c.dpi;
    case 'pt': return c.dpi / 72;
    case 'pc': return c.dpi / 6;
    case 'cm': return c.dpi / 2.54;
    case 'mm': return c.dpi / 25.4;
    case 'vw': return c.viewportW / 100;
    case 'vh': return c.viewportH / 100;
    case 'vmin': return Math.min(c.viewportW, c.viewportH) / 100;
    case 'vmax': return Math.max(c.viewportW, c.viewportH) / 100;
    default: throw new Error(`unknown unit "${unit}"`);
  }
}

export function toPx(value, unit, c) {
  validateContext(c);
  return value * pxPer(unit, c);
}

export function fromPx(px, unit, c) {
  validateContext(c);
  return px / pxPer(unit, c);
}

// round rounds half away from zero to the given number of decimals.
export function round(v, decimals) {
  const p = 10 ** decimals;
  let r = Math.floor(Math.abs(v) * p + 0.5) / p;
  if (v < 0) r = -r;
  return r === 0 ? 0 : r;
}

// formatNumber writes v with at most four decimals and no trailing zeros.
export const formatNumber = (v) => String(round(v, 4));

export function convert(value, from, c) {
  const px = toPx(value, from, c);
  if (!Number.isFinite(px)) throw new Error('the value is too large');
  return {
    px,
    values: UNITS.map((unit) => {
      const v = fromPx(px, unit, c);
      return { unit, value: v, text: formatNumber(v) };
    }),
  };
}

export function validateFluid(f) {
  for (const [name, value] of [
    ['minimum font size', f.minSize],
    ['maximum font size', f.maxSize],
    ['minimum viewport width', f.minViewport],
    ['maximum viewport width', f.maxViewport],
    ['root font size', f.rootFont],
  ]) {
    if (!positive(value)) throw new Error(`the ${name} must be a number greater than zero`);
  }
  if (f.minSize > f.maxSize) throw new Error('the minimum font size cannot be larger than the maximum');
  if (f.minViewport >= f.maxViewport) throw new Error('the minimum viewport width must be smaller than the maximum');
}

// clampRule builds the clamp(min, preferred, max) rule that moves linearly
// from minSize at minViewport to maxSize at maxViewport.
export function clampRule(f) {
  validateFluid(f);
  const slope = (f.maxSize - f.minSize) / (f.maxViewport - f.minViewport);
  const interceptPx = f.minSize - slope * f.minViewport;
  const out = {
    min: round(f.minSize / f.rootFont, 4),
    max: round(f.maxSize / f.rootFont, 4),
    intercept: round(interceptPx / f.rootFont, 4),
    slope: round(slope * 100, 4),
  };
  let preferred;
  if (out.slope === 0) preferred = `${out.intercept}rem`;
  else if (out.intercept === 0) preferred = `${out.slope}vw`;
  else preferred = `${out.intercept}rem + ${out.slope}vw`;
  out.value = `clamp(${out.min}rem, ${preferred}, ${out.max}rem)`;
  out.declaration = `font-size: ${out.value};`;
  return out;
}

// clampAt is the size in pixels the rule gives at a viewport width, rounded
// to two decimals.
export function clampAt(f, viewport) {
  validateFluid(f);
  const slope = (f.maxSize - f.minSize) / (f.maxViewport - f.minViewport);
  const size = f.minSize + slope * (viewport - f.minViewport);
  return round(Math.min(Math.max(size, f.minSize), f.maxSize), 2);
}

const PREVIEW_VIEWPORTS = [320, 480, 768, 1024, 1440, 1920];

const errorMessage = (err) => {
  const text = String(err.message);
  return text.charAt(0).toUpperCase() + text.slice(1) + '.';
};

export function init(lu) {
  const { $, el } = lu;

  const group = $('.tab-group');
  const value = $('#cu-value');
  const unit = $('#cu-unit');
  const status = $('#cu-status');
  const note = $('#cu-note');
  const context = { root: $('#cu-root'), parent: $('#cu-parent'), vw: $('#cu-vw'), vh: $('#cu-vh'), dpi: $('#cu-dpi') };
  const clampFields = { min: $('#cu-cmin'), max: $('#cu-cmax'), vmin: $('#cu-cvmin'), vmax: $('#cu-cvmax') };
  const clampStatus = $('#cu-clamp-status');
  const clampValue = $('#cu-clamp-value');
  const clampRuleField = $('#cu-clamp-rule');
  const clampBody = $('#cu-clamp-body');
  const cells = new Map(UNITS.map((name) => [name, $(`#cu-out-${name === '%' ? 'percent' : name}`)]));
  const DEFAULTS = Object.fromEntries(Object.entries(context).map(([key, input]) => [key, input.value]));

  lu.bindTabs(group);

  const readContext = () => {
    const read = (name, input) => {
      try {
        return parseNumber(input.value);
      } catch (err) {
        throw new Error(`${name}: ${err.message}`);
      }
    };
    const c = {
      rootFont: read('root font size', context.root),
      parentFont: read('parent font size', context.parent),
      viewportW: read('viewport width', context.vw),
      viewportH: read('viewport height', context.vh),
      dpi: read('DPI', context.dpi),
    };
    validateContext(c);
    return c;
  };

  const clearResults = () => {
    for (const cell of cells.values()) cell.textContent = '–';
    for (const row of $('#cu-results').children) row.dataset.source = 'false';
  };

  const renderConvert = () => {
    let result;
    try {
      const c = readContext();
      result = convert(parseNumber(value.value), unit.value, c);
    } catch (err) {
      clearResults();
      note.textContent = '';
      lu.setStatus(status, errorMessage(err), 'error');
      return;
    }
    lu.setStatus(status);
    for (const { unit: name, text } of result.values) cells.get(name).textContent = text;
    for (const row of $('#cu-results').children) row.dataset.source = String(row.dataset.unit === unit.value);
    note.textContent = `${formatNumber(parseNumber(value.value))}${unit.value} is ${formatNumber(result.px)}px.`;
  };

  const renderClamp = () => {
    let rule;
    let fluid;
    try {
      const read = (name, input) => {
        try {
          return parseNumber(input.value);
        } catch (err) {
          throw new Error(`${name}: ${err.message}`);
        }
      };
      fluid = {
        minSize: read('minimum font size', clampFields.min),
        maxSize: read('maximum font size', clampFields.max),
        minViewport: read('minimum viewport width', clampFields.vmin),
        maxViewport: read('maximum viewport width', clampFields.vmax),
        rootFont: read('root font size', context.root),
      };
      rule = clampRule(fluid);
    } catch (err) {
      clampValue.value = '';
      clampRuleField.value = '';
      clampBody.replaceChildren();
      lu.setStatus(clampStatus, errorMessage(err), 'error');
      return;
    }
    lu.setStatus(clampStatus);
    clampValue.value = rule.value;
    clampRuleField.value = rule.declaration;
    clampBody.replaceChildren(...PREVIEW_VIEWPORTS.map((viewport) => el('tr', {},
      el('th', { scope: 'row', class: 'mono', text: `${viewport}px` }),
      el('td', { class: 'mono', text: `${formatNumber(clampAt(fluid, viewport))}px` }),
    )));
  };

  const renderAll = () => {
    renderConvert();
    renderClamp();
  };

  for (const input of [value, unit, ...Object.values(context), ...Object.values(clampFields)]) {
    input.addEventListener('input', renderAll);
    input.addEventListener('change', renderAll);
  }
  $('#cu-reset').addEventListener('click', () => {
    for (const [key, input] of Object.entries(context)) input.value = DEFAULTS[key];
    renderAll();
  });
  renderAll();
}

export const mcp = {
  convert: ({ value, from, root_font, parent_font, viewport_w, viewport_h, dpi } = {}) => {
    if (typeof value !== 'number') throw new Error('value is required');
    const ctx = {
      rootFont: root_font || DEFAULT_CONTEXT.rootFont,
      parentFont: parent_font || DEFAULT_CONTEXT.parentFont,
      viewportW: viewport_w || DEFAULT_CONTEXT.viewportW,
      viewportH: viewport_h || DEFAULT_CONTEXT.viewportH,
      dpi: dpi || DEFAULT_CONTEXT.dpi,
    };
    return convert(value, from, ctx);
  },
  clamp: ({ min_size, max_size, min_viewport, max_viewport, root_font, sample_viewport } = {}) => {
    const fluid = { minSize: min_size, maxSize: max_size, minViewport: min_viewport, maxViewport: max_viewport, rootFont: root_font || DEFAULT_CONTEXT.rootFont };
    const out = { clamp: clampRule(fluid) };
    if (sample_viewport !== undefined) {
      out.sample_viewport_px = sample_viewport;
      out.computed_px = clampAt(fluid, sample_viewport);
    }
    return out;
  },
};
