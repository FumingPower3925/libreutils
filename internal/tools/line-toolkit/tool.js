// Line-Based Text Toolkit: pure-JS twin of pkg/tools/linetool plus DOM wiring.

export const SAMPLE_TEXT = [
  '  server-10.example.com  ',
  'server-2.example.com',
  'server-1.example.com',
  '',
  'SERVER-2.example.com',
  'server-10.example.com',
  'cache-3.example.com',
  '   ',
  'server-2.example.com',
  'worker-12.example.com',
  'worker-4.example.com',
].join('\n');

const VALID_TRIM = new Set(['none', 'both', 'leading', 'trailing']);
const VALID_FILTER = new Set(['none', 'keep', 'remove']);
const VALID_SORT = new Set(['none', 'asc', 'desc', 'natural-asc', 'natural-desc', 'length-asc', 'length-desc', 'reverse']);
const VALID_DEDUP = new Set(['none', 'unique-first', 'duplicates-only', 'unique-only', 'frequency']);
const VALID_NUMBER = new Set(['none', 'dot', 'colon', 'tab', 'padded']);

function isLineSpace(cp) {
  switch (cp) {
    case 0x20:
    case 0x09:
    case 0x0b:
    case 0x0c:
    case 0x0d:
    case 0xa0:
    case 0x1680:
    case 0x2028:
    case 0x2029:
    case 0x202f:
    case 0x205f:
    case 0x3000:
    case 0xfeff:
      return true;
    default:
      return cp >= 0x2000 && cp <= 0x200a;
  }
}

function trimLine(line, mode) {
  if (mode === 'none' || line.length === 0) return line;
  const cps = Array.from(line);
  let start = 0;
  let end = cps.length;
  if (mode === 'both' || mode === 'leading') {
    while (start < end && isLineSpace(cps[start].codePointAt(0))) start++;
  }
  if (mode === 'both' || mode === 'trailing') {
    while (end > start && isLineSpace(cps[end - 1].codePointAt(0))) end--;
  }
  return cps.slice(start, end).join('');
}

function isBlank(line) {
  for (const ch of line) {
    if (!isLineSpace(ch.codePointAt(0))) return false;
  }
  return true;
}

// Simple 1-to-1 Unicode lowercasing matching Go's strings.Map(unicode.ToLower, s).
function foldLower(s) {
  let out = '';
  for (const ch of s) {
    const cp = ch.codePointAt(0);
    if (cp === 0x0130) {
      out += 'i';
    } else if (cp === 0x03a3) {
      out += '\u03c3';
    } else {
      const lower = ch.toLowerCase();
      // Keep simple 1-to-1 mapping for any multi-char decomposition.
      out += lower.length === 1 || Array.from(lower).length === 1 ? lower : ch;
    }
  }
  return out;
}

function splitInputLines(input) {
  if (input === '') return [];
  let normalized = input.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  if (normalized.endsWith('\n')) normalized = normalized.slice(0, -1);
  return normalized.split('\n');
}

function runeCount(s) {
  let n = 0;
  for (const _ of s) n++;
  return n;
}

// Unicode code-point comparison matching Go's strings.Compare (UTF-8 byte order).
function compareCodePoints(a, b) {
  let ia = 0;
  let ib = 0;
  while (ia < a.length && ib < b.length) {
    const ca = a.codePointAt(ia);
    const cb = b.codePointAt(ib);
    if (ca !== cb) return ca < cb ? -1 : 1;
    ia += ca > 0xffff ? 2 : 1;
    ib += cb > 0xffff ? 2 : 1;
  }
  if (ia < a.length) return 1;
  if (ib < b.length) return -1;
  return 0;
}

function isASCIIDigit(code) {
  return code >= 0x30 && code <= 0x39;
}

function compareDigitRuns(a, b) {
  let sa = a.replace(/^0+/, '');
  let sb = b.replace(/^0+/, '');
  if (sa.length !== sb.length) return sa.length < sb.length ? -1 : 1;
  if (sa !== sb) return sa < sb ? -1 : 1;
  if (a.length !== b.length) return a.length < b.length ? -1 : 1;
  return 0;
}

export function compareNatural(a, b) {
  let ia = 0;
  let ib = 0;
  while (ia < a.length && ib < b.length) {
    const da = isASCIIDigit(a.charCodeAt(ia));
    const db = isASCIIDigit(b.charCodeAt(ib));
    if (da && db) {
      let ja = ia;
      while (ja < a.length && isASCIIDigit(a.charCodeAt(ja))) ja++;
      let jb = ib;
      while (jb < b.length && isASCIIDigit(b.charCodeAt(jb))) jb++;
      const cmp = compareDigitRuns(a.slice(ia, ja), b.slice(ib, jb));
      if (cmp !== 0) return cmp;
      ia = ja;
      ib = jb;
      continue;
    }
    const ca = a.codePointAt(ia);
    const cb = b.codePointAt(ib);
    if (ca !== cb) return ca < cb ? -1 : 1;
    ia += ca > 0xffff ? 2 : 1;
    ib += cb > 0xffff ? 2 : 1;
  }
  if (ia < a.length) return 1;
  if (ib < b.length) return -1;
  return 0;
}

function sortLines(lines, mode, ignoreCase) {
  if (mode === 'none' || lines.length < 2) return lines;
  const out = lines.slice();
  if (mode === 'reverse') {
    out.reverse();
    return out;
  }
  const key = (s) => (ignoreCase ? foldLower(s) : s);
  out.sort((a, b) => {
    switch (mode) {
      case 'asc':
        return compareCodePoints(key(a), key(b));
      case 'desc':
        return compareCodePoints(key(b), key(a));
      case 'natural-asc':
        return compareNatural(key(a), key(b));
      case 'natural-desc':
        return compareNatural(key(b), key(a));
      case 'length-asc': {
        const la = runeCount(a);
        const lb = runeCount(b);
        return la !== lb ? la - lb : compareCodePoints(key(a), key(b));
      }
      case 'length-desc': {
        const la = runeCount(a);
        const lb = runeCount(b);
        return la !== lb ? lb - la : compareCodePoints(key(a), key(b));
      }
      default:
        return 0;
    }
  });
  return out;
}

function dedupLines(lines, mode, ignoreCase) {
  if (mode === 'none' || lines.length === 0) return lines;
  const index = new Map();
  const entries = [];
  for (const line of lines) {
    const k = ignoreCase ? foldLower(line) : line;
    const pos = index.get(k);
    if (pos !== undefined) {
      entries[pos].count++;
    } else {
      index.set(k, entries.length);
      entries.push({ first: line, count: 1 });
    }
  }
  switch (mode) {
    case 'unique-first':
      return entries.map((e) => e.first);
    case 'duplicates-only':
      return entries.filter((e) => e.count > 1).map((e) => e.first);
    case 'unique-only':
      return entries.filter((e) => e.count === 1).map((e) => e.first);
    case 'frequency': {
      entries.sort((a, b) => b.count - a.count);
      const width = String(entries[0].count).length;
      return entries.map((e) => String(e.count).padStart(width, ' ') + '  ' + e.first);
    }
    default:
      return lines;
  }
}

function numberLines(lines, mode, start) {
  let maxWidth = 2;
  if (mode === 'padded') {
    const firstW = String(start).length;
    const lastW = String(start + lines.length - 1).length;
    maxWidth = Math.max(maxWidth, firstW, lastW);
  }
  return lines.map((line, i) => {
    const n = start + i;
    const s = String(n);
    switch (mode) {
      case 'dot':
        return `${s}. ${line}`;
      case 'colon':
        return `${s}: ${line}`;
      case 'tab':
        return `${s}\t${line}`;
      case 'padded':
        if (n < 0) {
          const digits = s.slice(1);
          const pad = s.length < maxWidth ? '0'.repeat(maxWidth - s.length) : '';
          return `-${pad}${digits}  ${line}`;
        }
        return `${s.padStart(maxWidth, '0')}  ${line}`;
      default:
        return line;
    }
  });
}

export function transform(input, rawOpts = {}) {
  const opts = {
    splitDelimiter: rawOpts.splitDelimiter ?? '',
    trim: rawOpts.trim || 'none',
    removeBlank: Boolean(rawOpts.removeBlank),
    filterMode: rawOpts.filterMode || 'none',
    filterPattern: rawOpts.filterPattern ?? '',
    filterRegex: Boolean(rawOpts.filterRegex),
    filterIgnoreCase: Boolean(rawOpts.filterIgnoreCase),
    sort: rawOpts.sort || 'none',
    dedup: rawOpts.dedup || 'none',
    ignoreCase: Boolean(rawOpts.ignoreCase),
    prefix: rawOpts.prefix ?? '',
    suffix: rawOpts.suffix ?? '',
    numberMode: rawOpts.numberMode || 'none',
    numberStart: Number.isFinite(rawOpts.numberStart) ? Math.trunc(rawOpts.numberStart) : 0,
    joinLines: Boolean(rawOpts.joinLines),
    joinDelimiter: rawOpts.joinDelimiter ?? '',
  };

  let filterRe = null;
  if ((opts.filterMode === 'keep' || opts.filterMode === 'remove') && opts.filterPattern !== '' && opts.filterRegex) {
    try {
      filterRe = new RegExp(opts.filterPattern, opts.filterIgnoreCase ? 'i' : '');
    } catch (err) {
      throw new Error(`invalid filter regex: ${err.message}`);
    }
  }

  if (!VALID_TRIM.has(opts.trim)) throw new Error(`unknown trim mode: ${opts.trim}`);
  if (!VALID_FILTER.has(opts.filterMode)) throw new Error(`unknown filter mode: ${opts.filterMode}`);
  if (!VALID_SORT.has(opts.sort)) throw new Error(`unknown sort mode: ${opts.sort}`);
  if (!VALID_DEDUP.has(opts.dedup)) throw new Error(`unknown deduplicate mode: ${opts.dedup}`);
  if (!VALID_NUMBER.has(opts.numberMode)) throw new Error(`unknown number mode: ${opts.numberMode}`);

  const inputChars = runeCount(input);
  if (input === '') {
    return {
      output: '',
      lines: [],
      stats: {
        inputLines: 0,
        outputLines: 0,
        lineDelta: 0,
        uniqueLines: 0,
        blankLines: 0,
        inputChars,
        outputChars: 0,
      },
    };
  }

  let lines = splitInputLines(input);
  const inputLines = lines.length;

  // 1. Split
  if (opts.splitDelimiter !== '') {
    const expanded = [];
    for (const line of lines) {
      for (const part of line.split(opts.splitDelimiter)) expanded.push(part);
    }
    lines = expanded;
  }

  // 2. Trim & blank removal
  if (opts.trim !== 'none' || opts.removeBlank) {
    const kept = [];
    for (const raw of lines) {
      const line = trimLine(raw, opts.trim);
      if (opts.removeBlank && isBlank(line)) continue;
      kept.push(line);
    }
    lines = kept;
  }

  // 3. Filter
  if ((opts.filterMode === 'keep' || opts.filterMode === 'remove') && opts.filterPattern !== '') {
    const kept = [];
    const needle = !opts.filterRegex && opts.filterIgnoreCase ? foldLower(opts.filterPattern) : opts.filterPattern;
    for (const line of lines) {
      let matched = false;
      if (opts.filterRegex) {
        matched = filterRe.test(line);
      } else if (opts.filterIgnoreCase) {
        matched = foldLower(line).includes(needle);
      } else {
        matched = line.includes(needle);
      }
      if ((opts.filterMode === 'keep' && matched) || (opts.filterMode === 'remove' && !matched)) {
        kept.push(line);
      }
    }
    lines = kept;
  }

  // 4. Sort
  lines = sortLines(lines, opts.sort, opts.ignoreCase);

  // 5. Deduplicate / Frequency
  lines = dedupLines(lines, opts.dedup, opts.ignoreCase);

  // 6. Wrap & Number
  if (opts.prefix !== '' || opts.suffix !== '') {
    lines = lines.map((line) => opts.prefix + line + opts.suffix);
  }
  if (opts.numberMode !== 'none' && lines.length > 0) {
    lines = numberLines(lines, opts.numberMode, opts.numberStart);
  }

  // 7. Join
  const output = opts.joinLines ? lines.join(opts.joinDelimiter) : lines.join('\n');

  const uniqueSet = new Set(lines);
  let blankLines = 0;
  for (const line of lines) {
    if (isBlank(line)) blankLines++;
  }
  const outputLines = opts.joinLines && lines.length > 0 ? splitInputLines(output).length : lines.length;

  return {
    output,
    lines,
    stats: {
      inputLines,
      outputLines,
      lineDelta: outputLines - inputLines,
      uniqueLines: uniqueSet.size,
      blankLines,
      inputChars,
      outputChars: runeCount(output),
    },
  };
}

export function init(lu) {
  const { $, $$, setStatus, errorText } = lu;

  const inputEl = $('#lt-input');
  const outputEl = $('#lt-output');
  const statusEl = $('#lt-status');
  const statInEl = $('#lt-stat-in');
  const statOutEl = $('#lt-stat-out');
  const statDeltaEl = $('#lt-stat-delta');
  const statUniqueEl = $('#lt-stat-unique');

  const sortEl = $('#lt-sort');
  const dedupEl = $('#lt-dedup');
  const ignoreCaseEl = $('#lt-ignore-case');
  const trimEl = $('#lt-trim');
  const removeBlankEl = $('#lt-remove-blank');
  const filterModeEl = $('#lt-filter-mode');
  const filterPatternEl = $('#lt-filter-pattern');
  const filterRegexEl = $('#lt-filter-regex');
  const filterCaseEl = $('#lt-filter-case');
  const splitEl = $('#lt-split');
  const prefixEl = $('#lt-prefix');
  const suffixEl = $('#lt-suffix');
  const numberModeEl = $('#lt-number-mode');
  const numberStartEl = $('#lt-number-start');
  const joinEl = $('#lt-join');
  const joinDelimEl = $('#lt-join-delim');

  const readOptions = () => {
    const startRaw = Number.parseInt(numberStartEl.value, 10);
    return {
      splitDelimiter: splitEl.value,
      trim: trimEl.value,
      removeBlank: removeBlankEl.checked,
      filterMode: filterModeEl.value,
      filterPattern: filterPatternEl.value,
      filterRegex: filterRegexEl.checked,
      filterIgnoreCase: filterCaseEl.checked,
      sort: sortEl.value,
      dedup: dedupEl.value,
      ignoreCase: ignoreCaseEl.checked,
      prefix: prefixEl.value,
      suffix: suffixEl.value,
      numberMode: numberModeEl.value,
      numberStart: Number.isNaN(startRaw) ? 1 : startRaw,
      joinLines: joinEl.checked,
      joinDelimiter: joinDelimEl.value,
    };
  };

  const resetControls = () => {
    sortEl.value = 'none';
    dedupEl.value = 'none';
    ignoreCaseEl.checked = false;
    trimEl.value = 'none';
    removeBlankEl.checked = false;
    filterModeEl.value = 'none';
    filterPatternEl.value = '';
    filterRegexEl.checked = false;
    filterCaseEl.checked = false;
    splitEl.value = '';
    prefixEl.value = '';
    suffixEl.value = '';
    numberModeEl.value = 'none';
    numberStartEl.value = '1';
    joinEl.checked = false;
    joinDelimEl.value = ', ';
  };

  const update = () => {
    joinDelimEl.disabled = !joinEl.checked;
    const opts = readOptions();
    try {
      const res = transform(inputEl.value, opts);
      outputEl.value = res.output;
      statInEl.textContent = String(res.stats.inputLines);
      statOutEl.textContent = String(res.stats.outputLines);
      const delta = res.stats.lineDelta;
      statDeltaEl.textContent = delta > 0 ? `+${delta}` : String(delta);
      statUniqueEl.textContent = String(res.stats.uniqueLines);
      if (inputEl.value === '') {
        setStatus(statusEl, '', 'info');
      } else {
        const lineWord = res.stats.outputLines === 1 ? 'line' : 'lines';
        setStatus(statusEl, `${res.stats.inputLines} input to ${res.stats.outputLines} output ${lineWord}.`, 'ok');
      }
    } catch (err) {
      outputEl.value = '';
      setStatus(statusEl, errorText(err), 'error');
    }
  };

  for (const control of [
    inputEl, sortEl, dedupEl, ignoreCaseEl, trimEl, removeBlankEl,
    filterModeEl, filterPatternEl, filterRegexEl, filterCaseEl,
    splitEl, prefixEl, suffixEl, numberModeEl, numberStartEl, joinEl, joinDelimEl,
  ]) {
    control.addEventListener('input', update);
    control.addEventListener('change', update);
  }

  $('#lt-sample').addEventListener('click', () => {
    inputEl.value = SAMPLE_TEXT;
    update();
  });

  $('#lt-use-output').addEventListener('click', () => {
    if (!outputEl.value) {
      setStatus(statusEl, 'There is no output to move to the input yet.', 'warn');
      return;
    }
    inputEl.value = outputEl.value;
    resetControls();
    update();
    setStatus(statusEl, 'Moved output into input and reset options for the next pass.', 'ok');
  });

  $('#lt-reset').addEventListener('click', () => {
    resetControls();
    update();
  });

  $('#lt-clear').addEventListener('click', () => {
    inputEl.value = '';
    resetControls();
    update();
  });

  for (const button of $$('[data-preset]')) {
    button.addEventListener('click', () => {
      resetControls();
      switch (button.dataset.preset) {
        case 'sort-dedup':
          trimEl.value = 'both';
          removeBlankEl.checked = true;
          sortEl.value = 'natural-asc';
          dedupEl.value = 'unique-first';
          ignoreCaseEl.checked = true;
          break;
        case 'frequency':
          trimEl.value = 'both';
          removeBlankEl.checked = true;
          dedupEl.value = 'frequency';
          ignoreCaseEl.checked = true;
          break;
        case 'clean-lines':
          trimEl.value = 'both';
          removeBlankEl.checked = true;
          break;
        case 'number-lines':
          numberModeEl.value = 'dot';
          numberStartEl.value = '1';
          break;
      }
      if (!inputEl.value) inputEl.value = SAMPLE_TEXT;
      update();
    });
  }

  update();
}

export const mcp = {
  transform: ({
    text = '', split_delimiter = '', trim = 'none', remove_blank = false,
    filter_mode = 'none', filter_pattern = '', filter_regex = false, filter_ignore_case = false,
    sort = 'none', dedup = 'none', ignore_case = false, prefix = '', suffix = '',
    number_mode = 'none', number_start = 1, join_lines = false, join_delimiter = '',
  } = {}) => transform(String(text), {
    splitDelimiter: split_delimiter, trim, removeBlank: Boolean(remove_blank),
    filterMode: filter_mode, filterPattern: filter_pattern, filterRegex: Boolean(filter_regex), filterIgnoreCase: Boolean(filter_ignore_case),
    sort, dedup, ignoreCase: Boolean(ignore_case), prefix, suffix,
    numberMode: number_mode, numberStart: Number(number_start) || 1, joinLines: Boolean(join_lines), joinDelimiter: join_delimiter,
  }),
};
