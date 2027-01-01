// Number Base Converter and Bit Visualizer.
//
// This is the browser twin of the Go package pkg/tools/numbase: the same
// reading of a number in any base from 2 to 36 with BigInt, the same text for
// the same mistakes, and the same two's complement layout, shifts and
// rotates. The tests hold the two to each other.

export const MAX_DIGITS = 4096;
export const WIDTHS = [8, 16, 32, 64];
export const OPERATIONS = ['shl', 'shr', 'sar', 'rol', 'ror', 'not'];

export function checkBase(base) {
  if (!Number.isInteger(base) || base < 2 || base > 36) {
    throw new Error(`base ${base} is out of range: choose a base from 2 to 36`);
  }
}

export function allowed(base) {
  if (base <= 2) return '0 and 1';
  if (base <= 10) return `0-${base - 1}`;
  if (base === 11) return '0-9 and A';
  return `0-9, A-${String.fromCharCode(65 + base - 11)}`;
}

function digitValue(ch) {
  const c = ch.codePointAt(0);
  if (c >= 48 && c <= 57) return c - 48;
  if (c >= 97 && c <= 122) return c - 97 + 10;
  if (c >= 65 && c <= 90) return c - 65 + 10;
  return -1;
}

const isSpace = (ch) => ch === ' ' || ch === '\t' || ch === '\n' || ch === '\r';

function trimSpace(chars) {
  let start = 0;
  let end = chars.length;
  while (start < end && isSpace(chars[start])) start++;
  while (end > start && isSpace(chars[end - 1])) end--;
  return chars.slice(start, end);
}

const PREFIX = { 16: 'x', 8: 'o', 2: 'b' };

// parse reads a whole number written in base as a BigInt, and throws an Error
// that names the first character that is not a digit of the base.
export function parse(text, base) {
  checkBase(base);
  const chars = trimSpace(Array.from(text));
  if (chars.length === 0) throw new Error('enter a number');
  let at = 0;
  let negative = false;
  if (chars[0] === '-' || chars[0] === '+') {
    negative = chars[0] === '-';
    at = 1;
  }
  const prefix = PREFIX[base];
  if (chars.length - at >= 2 && chars[at] === '0' && prefix && chars[at + 1].toLowerCase() === prefix) at += 2;
  const radix = BigInt(base);
  let count = 0;
  let n = 0n;
  for (let i = at; i < chars.length; i++) {
    const ch = chars[i];
    if (ch === '_' || isSpace(ch)) continue;
    const v = digitValue(ch);
    if (v < 0 || v >= base) {
      throw new Error(`"${ch}" is not a valid digit in base ${base} (allowed: ${allowed(base)}), at position ${i + 1}`);
    }
    count++;
    if (count > MAX_DIGITS) throw new Error(`too many digits: the limit is ${MAX_DIGITS}`);
    n = n * radix + BigInt(v);
  }
  if (count === 0) throw new Error('there are no digits to convert');
  return negative ? -n : n;
}

// format writes n in base with upper-case letters.
export function format(n, base) {
  return n.toString(base).toUpperCase();
}

// group splits the digits of s into groups of size, counted from the right.
export function group(s, size) {
  const sign = s.startsWith('-') ? '-' : '';
  const digits = sign ? s.slice(1) : s;
  if (size < 1 || digits.length <= size) return sign + digits;
  const parts = [];
  for (let end = digits.length; end > 0; end -= size) parts.unshift(digits.slice(Math.max(0, end - size), end));
  return sign + parts.join(' ');
}

export function checkWidth(width) {
  if (!WIDTHS.includes(width)) throw new Error(`width ${width} is not supported: choose 8, 16, 32 or 64`);
}

const modulus = (width) => 1n << BigInt(width);
const pattern = (n, width) => ((n % modulus(width)) + modulus(width)) % modulus(width);

// describe lays n out in a register of width bits.
export function describe(n, width) {
  checkWidth(width);
  const p = pattern(n, width);
  const half = modulus(width) >> 1n;
  const signed = p >= half ? p - modulus(width) : p;
  const hex = p.toString(16).toUpperCase().padStart(width / 4, '0');
  const bigEndian = [];
  for (let i = 0; i < hex.length; i += 2) bigEndian.push(hex.slice(i, i + 2));
  return {
    width,
    bits: p.toString(2).padStart(width, '0'),
    unsigned: p.toString(),
    signed: signed.toString(),
    overflow: n < -half || n > modulus(width) - 1n,
    bigEndian,
    littleEndian: [...bigEndian].reverse(),
  };
}

// apply shifts, rotates or inverts the register holding n and returns the new
// content as an unsigned BigInt.
export function apply(n, width, op, amount) {
  checkWidth(width);
  if (!OPERATIONS.includes(op)) throw new Error(`unknown operation "${op}"`);
  if (!Number.isInteger(amount) || amount < 0 || amount > width) {
    throw new Error(`shift amount ${amount} is out of range: use 0 to ${width} for a ${width}-bit value`);
  }
  const p = pattern(n, width);
  const mask = modulus(width) - 1n;
  const s = BigInt(amount);
  switch (op) {
    case 'shl':
      return (p << s) & mask;
    case 'shr':
      return p >> s;
    case 'sar':
      return pattern(BigInt(describe(n, width).signed) >> s, width);
    case 'rol':
    case 'ror': {
      let k = amount % width;
      if (op === 'ror') k = (width - k) % width;
      return ((p << BigInt(k)) | (p >> BigInt(width - k))) & mask;
    }
    default:
      return p ^ mask;
  }
}

// --- The page ---------------------------------------------------------------------

const SAMPLES = {
  byte: '255',
  magic: '0xDEADBEEF',
  u64: '18446744073709551615',
  u128: '340282366920938463463374607431768211455',
  negative: '-1',
};

const FIELDS = [
  ['#nb-bin', 2],
  ['#nb-oct', 8],
  ['#nb-dec', 10],
  ['#nb-hex', 16],
];

const OP_NAMES = { shl: 'Shifted left', shr: 'Shifted right', sar: 'Shifted right with sign', rol: 'Rotated left', ror: 'Rotated right', not: 'Inverted' };

export function init(lu) {
  const { $, el } = lu;

  const fields = FIELDS.map(([selector, base]) => ({ input: $(selector), base }));
  const customInput = $('#nb-custom');
  const customBase = $('#nb-base');
  const groupBox = $('#nb-group');
  const status = $('#nb-status');
  const widthSelect = $('#nb-width');
  const bitsBox = $('#nb-bits');
  const amountInput = $('#nb-amount');
  const note = $('#nb-note');
  const outputs = {
    unsigned: $('#nb-unsigned'),
    signed: $('#nb-signed'),
    big: $('#nb-be'),
    little: $('#nb-le'),
  };

  // value is the number being shown, or null before there is one.
  let value = null;

  const width = () => Number(widthSelect.value);

  const baseOfCustom = () => {
    const text = customBase.value.trim();
    // Say what is wrong in words: the raw text may be empty or not a number
    // at all, and a message about "base NaN" would tell the reader nothing.
    if (!/^-?\d{1,9}$/.test(text)) throw new Error('Enter a whole number base from 2 to 36.');
    const base = Number(text);
    checkBase(base);
    return base;
  };

  const writeFields = (except = null) => {
    const spaced = groupBox.checked;
    for (const { input, base } of fields) {
      if (input === except) continue;
      let text = value === null ? '' : format(value, base);
      if (spaced && (base === 2 || base === 16)) text = group(text, 4);
      input.value = text;
      input.removeAttribute('aria-invalid');
    }
    if (customInput !== except) {
      let text = '';
      try {
        text = value === null ? '' : format(value, baseOfCustom());
      } catch {
        text = '';
      }
      customInput.value = text;
      customInput.removeAttribute('aria-invalid');
    }
  };

  const renderBits = () => {
    if (value === null) {
      bitsBox.replaceChildren();
      for (const output of Object.values(outputs)) output.textContent = '';
      note.hidden = true;
      return;
    }
    const layout = describe(value, width());
    const bytes = [];
    for (let b = 0; b < layout.bits.length; b += 8) {
      const cells = [];
      for (let i = b; i < b + 8; i++) {
        const index = layout.width - 1 - i;
        const on = layout.bits[i] === '1';
        cells.push(el('button', {
          type: 'button',
          class: 'nb-bit',
          text: layout.bits[i],
          'aria-pressed': on ? 'true' : 'false',
          'aria-label': `Bit ${index}`,
          data: { bit: String(index) },
        }));
      }
      bytes.push(el('div', { class: 'nb-byte', role: 'group', 'aria-label': `Byte ${layout.width / 8 - b / 8}` }, cells));
    }
    bitsBox.replaceChildren(...bytes);
    outputs.unsigned.textContent = layout.unsigned;
    outputs.signed.textContent = layout.signed;
    outputs.big.textContent = layout.bigEndian.join(' ');
    outputs.little.textContent = layout.littleEndian.join(' ');
    note.hidden = !layout.overflow;
    note.textContent = layout.overflow ? `${format(value, 10)} does not fit in ${layout.width} bits, so only its low ${layout.width} bits are shown.` : '';
  };

  const render = (except = null) => {
    writeFields(except);
    renderBits();
  };

  // readField takes the value from the field being typed in.
  const readField = (input, base) => {
    if (input.value.trim() === '') {
      value = null;
      lu.setStatus(status);
      input.removeAttribute('aria-invalid');
      render(input);
      return;
    }
    try {
      value = parse(input.value, typeof base === 'function' ? base() : base);
    } catch (err) {
      input.setAttribute('aria-invalid', 'true');
      lu.setStatus(status, lu.errorText(err), 'error');
      return;
    }
    lu.setStatus(status);
    for (const field of fields) field.input.removeAttribute('aria-invalid');
    customInput.removeAttribute('aria-invalid');
    render(input);
  };

  for (const { input, base } of fields) input.addEventListener('input', () => readField(input, base));
  customInput.addEventListener('input', () => readField(customInput, baseOfCustom));
  customBase.addEventListener('input', () => {
    try {
      baseOfCustom();
    } catch (err) {
      customBase.setAttribute('aria-invalid', 'true');
      lu.setStatus(status, lu.errorText(err), 'error');
      return;
    }
    customBase.removeAttribute('aria-invalid');
    lu.setStatus(status);
    writeFields();
  });
  groupBox.addEventListener('change', () => writeFields());
  widthSelect.addEventListener('change', renderBits);

  for (const button of lu.$$('[data-sample]')) {
    button.addEventListener('click', () => {
      const text = SAMPLES[button.dataset.sample];
      const base = text.startsWith('0x') ? 16 : 10;
      value = parse(text, base);
      lu.setStatus(status);
      render();
    });
  }
  $('#nb-clear').addEventListener('click', () => {
    value = null;
    lu.setStatus(status);
    render();
    fields[2].input.focus();
  });

  // A bit cell flips its bit; the register then holds the unsigned pattern.
  bitsBox.addEventListener('click', (event) => {
    const cell = event.target.closest('.nb-bit');
    if (!cell || value === null) return;
    const w = width();
    const p = ((value % (1n << BigInt(w))) + (1n << BigInt(w))) % (1n << BigInt(w));
    value = p ^ (1n << BigInt(cell.dataset.bit));
    lu.setStatus(status);
    render();
    bitsBox.querySelector(`[data-bit="${cell.dataset.bit}"]`)?.focus();
  });

  for (const button of lu.$$('[data-op]')) {
    button.addEventListener('click', () => {
      if (value === null) {
        lu.setStatus(status, 'Enter a number first.', 'error');
        return;
      }
      const op = button.dataset.op;
      try {
        const text = amountInput.value.trim();
        if (op !== 'not' && !/^\d{1,9}$/.test(text)) throw new Error(`Enter a whole number of bits from 0 to ${width()}.`);
        const amount = op === 'not' ? 0 : Number(text);
        value = apply(value, width(), op, amount);
      } catch (err) {
        lu.setStatus(status, lu.errorText(err), 'error');
        return;
      }
      lu.setStatus(status, `${OP_NAMES[op]}${op === 'not' ? '' : ` by ${amountInput.value.trim()}`}: the register now holds ${format(value, 16)} in hexadecimal.`, 'info');
      render();
    });
  }
}

export const mcp = {
  convert: ({ value, from_base, to_bases = [2, 8, 10, 16], width = 0 } = {}) => {
    const n = parse(String(value), Number(from_base));
    const conversions = {};
    for (const b of (to_bases?.length ? to_bases : [2, 8, 10, 16])) {
      checkBase(b);
      conversions[`base_${b}`] = format(n, b);
    }
    const out = { from_base: Number(from_base), conversions };
    if (width) out.layout = describe(n, Number(width));
    return out;
  },
  bitwise: ({ value, from_base, width, bitwise_op, amount = 0 } = {}) => {
    const n = parse(String(value), Number(from_base));
    const res = apply(n, Number(width), bitwise_op, Number(amount) || 0);
    return { decimal: format(res, 10), hex: format(res, 16), binary: format(res, 2), layout: describe(res, Number(width)) };
  },
};
