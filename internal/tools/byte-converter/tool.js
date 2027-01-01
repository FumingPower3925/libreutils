// Data Size and Byte Converter.
//
// This is the browser twin of the Go package pkg/tools/datasize: the same
// units, the same exact fractions on BigInt, the same text for the same
// mistakes, the same transfer times. The tests hold the two to each other.

const pow = (base, exp) => BigInt(base) ** BigInt(exp);

export const UNITS = [
  ...['B', 'KB', 'MB', 'GB', 'TB', 'PB'].map((name, level) => ({ name, group: 'si', level, bits: 8n * pow(1000, level) })),
  ...['KiB', 'MiB', 'GiB', 'TiB', 'PiB'].map((name, level) => ({ name, group: 'iec', level: level + 1, bits: 8n * pow(1024, level + 1) })),
  ...['b', 'Kb', 'Mb', 'Gb', 'Tb'].map((name, level) => ({ name, group: 'bit', level, bits: pow(1000, level) })),
];

const UNIT_LIST = 'B, KB, MB, GB, TB, PB, KiB, MiB, GiB, TiB, PiB, b, Kb, Mb, Gb or Tb';
const ALIASES = { kB: 'KB', kb: 'Kb', byte: 'B', bytes: 'B', bit: 'b', bits: 'b' };

export function parseUnit(rawName) {
  const name = Object.hasOwn(ALIASES, rawName) ? ALIASES[rawName] : rawName;
  const unit = UNITS.find((u) => u.name === name);
  if (unit) return unit;
  if (['mb', 'gb', 'tb', 'pb'].includes(name)) {
    const upper = name.toUpperCase();
    throw new Error(`"${name}" is ambiguous: write ${upper} for bytes or ${upper[0]}b for bits`);
  }
  throw new Error(`"${name}" is not a unit: use ${UNIT_LIST}`);
}

// A fraction is { num, den } with BigInt parts; it is never negative.
const frac = (num, den = 1n) => ({ num, den });
const mul = (a, b) => frac(a.num * b.num, a.den * b.den);
const div = (a, b) => frac(a.num * b.den, a.den * b.num);

const trimSpace = (s) => s.replace(/^[ \t\n\r]+|[ \t\n\r]+$/g, '');

// scanNumber splits text into a leading non-negative decimal number and the
// rest, which is trimmed of white space.
function scanNumber(raw, noun = 'size') {
  const text = trimSpace(raw);
  if (text === '') throw new Error('enter a size');
  if (text[0] === '-') throw new Error(`a ${noun} cannot be negative`);
  let end = 0;
  let dots = 0;
  while (end < text.length && ((text[end] >= '0' && text[end] <= '9') || text[end] === '.')) {
    if (text[end] === '.') dots++;
    end++;
  }
  const number = text.slice(0, end);
  if (end === 0 || dots > 1 || !/[0-9]/.test(number)) throw new Error(`"${text}" is not a number`);
  if (end < text.length && (text[end] === ',' || text[end] === '_')) {
    throw new Error(`"${text}" is not a number: write the decimal point as a dot and leave out thousands separators`);
  }
  if (number.length > 100) throw new Error('the number has too many digits');
  const [whole, fraction = ''] = number.split('.');
  return [frac(BigInt(whole + fraction), 10n ** BigInt(fraction.length)), trimSpace(text.slice(end))];
}

// parse reads a size such as "1.5 GB" and returns it in bits.
export function parse(text, fallback = '') {
  let [number, rest] = scanNumber(text);
  if (rest === '') {
    if (fallback === '') throw new Error('add a unit, such as MB, GiB or Mb');
    rest = fallback;
  }
  return mul(number, frac(parseUnit(rest).bits));
}

export const inUnit = (bits, unit) => div(bits, frac(unit.bits));

// floatString writes a fraction with exactly prec digits after the point,
// rounding halves up.
export function floatString(r, prec) {
  const scale = 10n ** BigInt(prec);
  const q = (2n * r.num * scale + r.den) / (2n * r.den);
  const digits = q.toString().padStart(prec + 1, '0');
  return prec === 0 ? digits : `${digits.slice(0, digits.length - prec)}.${digits.slice(digits.length - prec)}`;
}

export function formatFraction(r) {
  if (r.num === 0n) return '0';
  let prec = 6;
  if (r.num / r.den === 0n) {
    let first = 0;
    let scaled = r.num;
    while (scaled < r.den) {
      scaled *= 10n;
      first++;
    }
    prec = first + 5;
  }
  let s = floatString(r, prec);
  if (s.includes('.')) s = s.replace(/0+$/, '').replace(/\.$/, '');
  return s;
}

export function convert(bits) {
  return UNITS.map((u) => ({ unit: u.name, group: u.group, value: formatFraction(inUnit(bits, u)) }));
}

export const bytesOf = (unit) => formatFraction(frac(unit.bits, 8n));

export function gap(level) {
  const r = frac((pow(1024, level) - pow(1000, level)) * 100n, pow(1000, level));
  return floatString(r, 2);
}

// parseRate reads a speed such as "100 Mbps" and returns bits per second.
export function parseRate(text) {
  const [number, rest] = scanNumber(text, 'speed');
  let name = null;
  if (rest.endsWith('ps')) name = rest.slice(0, -2);
  else if (rest.endsWith('/s')) name = rest.slice(0, -2);
  if (name === null || name === '') throw new Error('add a speed unit, such as Mbps, Gbps or MB/s');
  if (name === name.toLowerCase() && name.length === 2 && name[1] === 'b' && 'kmgt'.includes(name[0])) {
    name = `${name[0].toUpperCase()}b`;
  }
  const rate = mul(number, frac(parseUnit(name).bits));
  if (rate.num === 0n) throw new Error('the speed must be greater than zero');
  return rate;
}

export function parseEfficiency(raw) {
  let text = trimSpace(raw);
  if (text.endsWith('%')) text = text.slice(0, -1);
  if (text === '') return frac(100n);
  const fail = () => new Error('the efficiency must be a number above 0 and up to 100 percent');
  let number;
  let rest;
  try {
    [number, rest] = scanNumber(text);
  } catch {
    throw fail();
  }
  if (rest !== '' || number.num === 0n || number.num > 100n * number.den) throw fail();
  return number;
}

export function transferSeconds(bits, bitsPerSecond, efficiency) {
  return div(bits, div(mul(bitsPerSecond, efficiency), frac(100n)));
}

// duration writes seconds in days, hours, minutes and seconds, to the
// millisecond.
export function duration(seconds) {
  if (seconds.num === 0n) return '0 s';
  let total = (2n * seconds.num * 1000n + seconds.den) / (2n * seconds.den);
  if (total === 0n) return 'less than 1 ms';
  if (total < 1000n) return `${total} ms`;
  const parts = [];
  for (const [name, size] of [['d', 86400000n], ['h', 3600000n], ['min', 60000n]]) {
    const q = total / size;
    if (q > 0n) parts.push(`${q} ${name}`);
    total %= size;
  }
  if (total > 0n) {
    const whole = total / 1000n;
    const fraction = total % 1000n;
    parts.push(`${whole}${fraction > 0n ? `.${fraction.toString().padStart(3, '0').replace(/0+$/, '')}` : ''} s`);
  }
  return parts.join(' ');
}

// --- The page ---------------------------------------------------------------------

const SAMPLES = {
  gb: '1 GB',
  gib: '1 GiB',
  cd: '700 MB',
  dvd: '4.7 GB',
  drive: '2 TB',
  movie: '50 GiB',
};

const SPEEDS = ['10 Mbps', '100 Mbps', '1 Gbps', '10 Gbps'];

const LEVEL_NAMES = ['Byte', 'Kilo', 'Mega', 'Giga', 'Tera', 'Peta'];
const SI = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
const IEC = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
const BITS = ['b', 'Kb', 'Mb', 'Gb', 'Tb', null];

export function init(lu) {
  const { $, el } = lu;

  const sizeInput = $('#bc-size');
  const unitSelect = $('#bc-unit');
  const status = $('#bc-status');
  const tableBody = $('#bc-body');
  const tableWrap = tableBody.closest('.table-wrap');
  const gapBody = $('#bc-gap-body');
  const speedInput = $('#bc-speed');
  const efficiencyInput = $('#bc-eff');
  const timeOutput = $('#bc-time');
  const timesBody = $('#bc-times-body');
  const timesWrap = timesBody.closest('.table-wrap');
  const transferStatus = $('#bc-transfer-status');

  // size is the amount in bits, or null while the input holds none.
  let size = null;
  let current = null;

  const unitOfInput = () => {
    const [, rest] = scanNumber(sizeInput.value);
    return rest === '' ? unitSelect.value : rest;
  };

  const renderGap = () => {
    gapBody.replaceChildren(...[1, 2, 3, 4, 5].map((level) => el('tr', {},
      el('th', { scope: 'row', text: LEVEL_NAMES[level] }),
      el('td', { class: 'mono', text: `1 ${SI[level]} = ${formatFraction(frac(parseUnit(SI[level]).bits, 8n))} B` }),
      el('td', { class: 'mono', text: `1 ${IEC[level]} = ${bytesOf(parseUnit(IEC[level]))} B` }),
      el('td', { class: 'mono', text: `+${gap(level)}%` }),
    )));
  };

  const cell = (name) => {
    if (name === null) return el('td', { class: 'mono bc-none', text: '–' });
    const row = size ? formatFraction(inUnit(size, parseUnit(name))) : '';
    return el('td', { class: 'mono', data: { unit: name, current: name === current ? 'true' : 'false' } },
      el('span', { class: 'bc-value', text: row }),
      ' ',
      el('span', { class: 'bc-unit', text: name }),
    );
  };

  const renderTable = () => {
    if (!size) {
      tableBody.replaceChildren();
      tableWrap.hidden = true;
      return;
    }
    tableBody.replaceChildren(...LEVEL_NAMES.map((name, level) => el('tr', {},
      el('th', { scope: 'row', text: name }), cell(SI[level]), cell(IEC[level]), cell(BITS[level]),
    )));
    tableWrap.hidden = false;
  };

  const renderTransfer = () => {
    timeOutput.textContent = '';
    timesBody.replaceChildren();
    timesWrap.hidden = true;
    if (!size) {
      lu.setStatus(transferStatus);
      return;
    }
    let efficiency;
    try {
      efficiency = parseEfficiency(efficiencyInput.value);
    } catch (err) {
      lu.setStatus(transferStatus, lu.errorText(err), 'error');
      return;
    }
    const rows = SPEEDS.map((speed) => el('tr', {},
      el('th', { scope: 'row', class: 'mono', text: speed }),
      el('td', { class: 'mono', text: duration(transferSeconds(size, parseRate(speed), efficiency)) }),
    ));
    timesBody.replaceChildren(...rows);
    timesWrap.hidden = false;
    if (speedInput.value.trim() === '') {
      lu.setStatus(transferStatus);
      return;
    }
    try {
      const rate = parseRate(speedInput.value);
      timeOutput.textContent = duration(transferSeconds(size, rate, efficiency));
      lu.setStatus(transferStatus);
    } catch (err) {
      lu.setStatus(transferStatus, lu.errorText(err), 'error');
    }
  };

  const read = () => {
    if (sizeInput.value.trim() === '') {
      size = null;
      current = null;
      sizeInput.removeAttribute('aria-invalid');
      lu.setStatus(status);
    } else {
      try {
        size = parse(sizeInput.value, unitSelect.value);
        current = parseUnit(unitOfInput()).name;
        sizeInput.removeAttribute('aria-invalid');
        lu.setStatus(status);
      } catch (err) {
        size = null;
        current = null;
        sizeInput.setAttribute('aria-invalid', 'true');
        lu.setStatus(status, lu.errorText(err), 'error');
      }
    }
    renderTable();
    renderTransfer();
  };

  sizeInput.addEventListener('input', read);
  speedInput.addEventListener('input', renderTransfer);
  efficiencyInput.addEventListener('input', renderTransfer);
  // Picking a unit replaces the one typed after the number.
  unitSelect.addEventListener('change', () => {
    const match = /^[ \t\n\r]*([0-9]*\.?[0-9]*)/.exec(sizeInput.value);
    if (match && match[1] !== '') sizeInput.value = match[1];
    read();
  });
  for (const button of lu.$$('[data-sample]')) {
    button.addEventListener('click', () => {
      sizeInput.value = SAMPLES[button.dataset.sample];
      read();
    });
  }
  for (const button of lu.$$('[data-speed]')) {
    button.addEventListener('click', () => {
      speedInput.value = SPEEDS[Number(button.dataset.speed)];
      renderTransfer();
    });
  }
  $('#bc-clear').addEventListener('click', () => {
    sizeInput.value = '';
    read();
    sizeInput.focus();
  });
  $('#bc-copy-all').addEventListener('click', (event) => {
    if (!size) {
      lu.setStatus(status, 'Enter a size first.', 'error');
      return;
    }
    const lines = convert(size).map((row) => `${row.value} ${row.unit}`);
    lu.copyText(lines.join('\n'), event.currentTarget);
  });

  renderGap();
  read();
}

export const mcp = {
  convert: ({ value, fallback_unit = 'B', rate = '', efficiency = '' } = {}) => {
    const bits = parse(value, fallback_unit || 'B');
    const out = { conversions: convert(bits) };
    if (String(rate).trim()) {
      const bps = parseRate(rate);
      const eff = parseEfficiency(String(efficiency || ''));
      const secs = transferSeconds(bits, bps, eff);
      out.transfer_seconds = formatFraction(secs);
      out.transfer_duration = duration(secs);
    }
    return out;
  },
};
