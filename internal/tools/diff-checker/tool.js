// Diff Checker.
//
// Browser twin of pkg/tools/diffcheck: Myers linear-space O(ND) line diff,
// intra-line word/character highlight spans, and standard unified .patch
// generation. Kept in lockstep with the Go package by testdata/parity.mjs.

export const DEFAULT_CONTEXT_LINES = 3;
const MAX_INLINE_TOKENS = 2048;
const MAX_FILE_BYTES = 5 * 1024 * 1024;

// splitLines normalizes CRLF and lone CR line endings to LF and strips a
// single trailing newline, matching diffcheck.SplitLines.
export function splitLines(text) {
  if (text === '') return [];
  let normalized = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n');
  if (normalized.endsWith('\n')) normalized = normalized.slice(0, -1);
  return normalized.split('\n');
}

function collapseSpaces(line) {
  let out = '';
  let inSpace = false;
  let started = false;
  for (let i = 0; i < line.length; i++) {
    const ch = line.charCodeAt(i);
    if (ch === 32 || ch === 9 || ch === 12 || ch === 11 || ch === 13) {
      if (started) inSpace = true;
      continue;
    }
    if (inSpace) {
      out += ' ';
      inSpace = false;
    }
    out += line[i];
    started = true;
  }
  return out;
}

function normalizeLine(line, opts) {
  let s = line;
  if (opts.ignoreWhitespace) s = collapseSpaces(s);
  if (opts.ignoreCase) s = s.toLowerCase();
  return s;
}

// --- Myers O(ND) linear-space shortest edit script ---------------------------

function myersDiff(a, b) {
  const ops = [];
  diffRange(a, 0, a.length, b, 0, b.length, ops);
  normalizeChangeBlocks(ops);
  return ops;
}

function diffRange(a, aOff, n, b, bOff, m, out) {
  let prefix = 0;
  while (prefix < n && prefix < m && a[aOff + prefix] === b[bOff + prefix]) {
    out.push({ kind: 'equal', oldIdx: aOff + prefix, newIdx: bOff + prefix });
    prefix++;
  }
  aOff += prefix;
  bOff += prefix;
  n -= prefix;
  m -= prefix;

  let suffix = 0;
  while (suffix < n && suffix < m && a[aOff + n - 1 - suffix] === b[bOff + m - 1 - suffix]) {
    suffix++;
  }
  n -= suffix;
  m -= suffix;

  if (n === 0) {
    for (let j = 0; j < m; j++) {
      out.push({ kind: 'insert', oldIdx: -1, newIdx: bOff + j });
    }
  } else if (m === 0) {
    for (let i = 0; i < n; i++) {
      out.push({ kind: 'delete', oldIdx: aOff + i, newIdx: -1 });
    }
  } else {
    const [sx, sy, ex, ey] = findMiddleSnake(a, aOff, n, b, bOff, m);
    diffRange(a, aOff, sx, b, bOff, sy, out);
    for (let k = 0; k < ex - sx; k++) {
      out.push({ kind: 'equal', oldIdx: aOff + sx + k, newIdx: bOff + sy + k });
    }
    diffRange(a, aOff + ex, n - ex, b, bOff + ey, m - ey, out);
  }

  for (let k = 0; k < suffix; k++) {
    out.push({ kind: 'equal', oldIdx: aOff + n + k, newIdx: bOff + m + k });
  }
}

function findMiddleSnake(a, aOff, n, b, bOff, m) {
  const delta = n - m;
  const odd = (delta & 1) !== 0;
  const maxD = (n + m + 1) >> 1;
  const offset = maxD;
  const size = 2 * maxD + 1;

  const vf = new Int32Array(size).fill(-1);
  const vb = new Int32Array(size).fill(-1);

  for (let d = 0; d <= maxD; d++) {
    for (let k = -d; k <= d; k += 2) {
      let x;
      if (d === 0) {
        x = 0;
      } else {
        let xDown = -1;
        if (k < d && vf[offset + k + 1] >= 0) {
          const cand = vf[offset + k + 1];
          if (cand - k <= m) xDown = cand;
        }
        let xRight = -1;
        if (k > -d && vf[offset + k - 1] >= 0) {
          const cand = vf[offset + k - 1] + 1;
          if (cand <= n) xRight = cand;
        }
        if (xDown < 0 && xRight < 0) {
          vf[offset + k] = -1;
          continue;
        }
        x = xRight >= 0 && (xDown < 0 || xRight > xDown) ? xRight : xDown;
      }
      let y = x - k;
      const startX = x;
      const startY = y;
      while (x < n && y < m && a[aOff + x] === b[bOff + y]) {
        x++;
        y++;
      }
      vf[offset + k] = x;
      if (odd) {
        const c = delta - k;
        if (c >= -(d - 1) && c <= d - 1) {
          const bx = vb[offset + c];
          if (bx >= 0 && x + bx >= n) {
            return [startX, startY, x, y];
          }
        }
      }
    }

    for (let c = -d; c <= d; c += 2) {
      let bx;
      if (d === 0) {
        bx = 0;
      } else {
        let bxDown = -1;
        if (c < d && vb[offset + c + 1] >= 0) {
          const cand = vb[offset + c + 1];
          if (cand - c <= m) bxDown = cand;
        }
        let bxRight = -1;
        if (c > -d && vb[offset + c - 1] >= 0) {
          const cand = vb[offset + c - 1] + 1;
          if (cand <= n) bxRight = cand;
        }
        if (bxDown < 0 && bxRight < 0) {
          vb[offset + c] = -1;
          continue;
        }
        bx = bxRight >= 0 && (bxDown < 0 || bxRight > bxDown) ? bxRight : bxDown;
      }
      let by = bx - c;
      const startBX = bx;
      const startBY = by;
      while (bx < n && by < m && a[aOff + n - 1 - bx] === b[bOff + m - 1 - by]) {
        bx++;
        by++;
      }
      vb[offset + c] = bx;
      if (!odd) {
        const k = delta - c;
        if (k >= -d && k <= d) {
          const fx = vf[offset + k];
          if (fx >= 0 && fx + bx >= n) {
            return [n - bx, m - by, n - startBX, m - startBY];
          }
        }
      }
    }
  }
  return [0, 0, 0, 0];
}

function normalizeChangeBlocks(ops) {
  let i = 0;
  while (i < ops.length) {
    if (ops[i].kind === 'equal') {
      i++;
      continue;
    }
    const start = i;
    const dels = [];
    const ins = [];
    while (i < ops.length && ops[i].kind !== 'equal') {
      if (ops[i].kind === 'delete') dels.push(ops[i]);
      else ins.push(ops[i]);
      i++;
    }
    let pos = start;
    for (const op of dels) ops[pos++] = op;
    for (const op of ins) ops[pos++] = op;
  }
}

// --- Intra-line word & character diff ----------------------------------------

function classifyCodePoint(cp) {
  if (cp === 32 || cp === 9) return 2; // space
  if ((cp >= 97 && cp <= 122) || (cp >= 65 && cp <= 90) || (cp >= 48 && cp <= 57) || cp === 95) return 1; // word
  if (cp >= 0xC0 && cp <= 0x024F && cp !== 0xD7 && cp !== 0xF7) return 1; // Latin extended word
  return 0; // single
}

function tokenizeLine(line) {
  if (line === '') return [];
  const tokens = [];
  let start = 0;
  let prevClass = -1;
  for (let i = 0; i < line.length;) {
    const cp = line.codePointAt(i);
    const step = cp > 0xFFFF ? 2 : 1;
    const cls = classifyCodePoint(cp);
    if (prevClass === -1) {
      prevClass = cls;
    } else if (cls === 0 || prevClass === 0 || cls !== prevClass) {
      tokens.push(line.slice(start, i));
      start = i;
      prevClass = cls;
    }
    i += step;
  }
  tokens.push(line.slice(start));
  return tokens;
}

function isAllSpaces(s) {
  if (s === '') return false;
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c !== 32 && c !== 9) return false;
  }
  return true;
}

function normalizeToken(tok, opts) {
  let s = tok;
  if (opts.ignoreWhitespace && isAllSpaces(s)) s = ' ';
  if (opts.ignoreCase) s = s.toLowerCase();
  return s;
}

function appendSpan(spans, text, changed) {
  if (text === '') return;
  if (spans.length > 0 && spans[spans.length - 1].changed === changed) {
    spans[spans.length - 1].text += text;
  } else {
    spans.push({ text, changed });
  }
}

function refineTokenPair(oldTok, newTok, opts) {
  const oldRunes = Array.from(oldTok);
  const newRunes = Array.from(newTok);
  const minLen = Math.min(oldRunes.length, newRunes.length);
  if (minLen < 4) return null;

  const eq = (a, b) => (a === b) || (Boolean(opts.ignoreCase) && a.toLowerCase() === b.toLowerCase());

  let prefix = 0;
  while (prefix < minLen && eq(oldRunes[prefix], newRunes[prefix])) prefix++;
  let suffix = 0;
  while (suffix < minLen - prefix && eq(oldRunes[oldRunes.length - 1 - suffix], newRunes[newRunes.length - 1 - suffix])) {
    suffix++;
  }
  const common = prefix + suffix;
  if (common < 2 || common * 2 < minLen) return null;

  const os = [];
  const ns = [];
  if (prefix > 0) {
    os.push({ text: oldRunes.slice(0, prefix).join(''), changed: false });
    ns.push({ text: newRunes.slice(0, prefix).join(''), changed: false });
  }
  if (oldRunes.length - suffix > prefix) {
    os.push({ text: oldRunes.slice(prefix, oldRunes.length - suffix).join(''), changed: true });
  }
  if (newRunes.length - suffix > prefix) {
    ns.push({ text: newRunes.slice(prefix, newRunes.length - suffix).join(''), changed: true });
  }
  if (suffix > 0) {
    os.push({ text: oldRunes.slice(oldRunes.length - suffix).join(''), changed: false });
    ns.push({ text: newRunes.slice(newRunes.length - suffix).join(''), changed: false });
  }
  return [os, ns];
}

function hasUsefulSimilarity(oldSpans, newSpans) {
  const countNonSpace = (spans) => {
    let same = 0;
    let total = 0;
    for (const s of spans) {
      for (const ch of s.text) {
        if (ch === ' ' || ch === '\t') continue;
        total++;
        if (!s.changed) same++;
      }
    }
    return [same, total];
  };
  const [oldSame, oldTotal] = countNonSpace(oldSpans);
  const [newSame, newTotal] = countNonSpace(newSpans);
  const maxTotal = Math.max(oldTotal, newTotal);
  if (maxTotal <= 4) return true;
  const same = Math.min(oldSame, newSame);
  return same * 4 >= maxTotal;
}

export function diffInline(oldLine, newLine, opts = {}) {
  if (oldLine === '' && newLine === '') return [[], []];
  if (oldLine === '') return [[], [{ text: newLine, changed: true }]];
  if (newLine === '') return [[{ text: oldLine, changed: true }], []];

  const oldToks = tokenizeLine(oldLine);
  const newToks = tokenizeLine(newLine);
  if (oldToks.length > MAX_INLINE_TOKENS || newToks.length > MAX_INLINE_TOKENS) {
    return [[{ text: oldLine, changed: false }], [{ text: newLine, changed: false }]];
  }

  const oldKeys = oldToks.map((t) => normalizeToken(t, opts));
  const newKeys = newToks.map((t) => normalizeToken(t, opts));
  const ops = myersDiff(oldKeys, newKeys);

  const oldSpans = [];
  const newSpans = [];
  let i = 0;
  while (i < ops.length) {
    if (ops[i].kind === 'equal') {
      appendSpan(oldSpans, oldToks[ops[i].oldIdx], false);
      appendSpan(newSpans, newToks[ops[i].newIdx], false);
      i++;
      continue;
    }
    const dels = [];
    const ins = [];
    while (i < ops.length && ops[i].kind !== 'equal') {
      if (ops[i].kind === 'delete') dels.push(ops[i]);
      else ins.push(ops[i]);
      i++;
    }
    if (dels.length === 1 && ins.length === 1) {
      const refined = refineTokenPair(oldToks[dels[0].oldIdx], newToks[ins[0].newIdx], opts);
      if (refined) {
        for (const s of refined[0]) appendSpan(oldSpans, s.text, s.changed);
        for (const s of refined[1]) appendSpan(newSpans, s.text, s.changed);
        continue;
      }
    }
    for (const d of dels) appendSpan(oldSpans, oldToks[d.oldIdx], true);
    for (const item of ins) appendSpan(newSpans, newToks[item.newIdx], true);
  }

  if (!hasUsefulSimilarity(oldSpans, newSpans)) {
    return [[{ text: oldLine, changed: false }], [{ text: newLine, changed: false }]];
  }
  return [oldSpans, newSpans];
}

// --- Compare & views ---------------------------------------------------------

export function compare(original, modified, opts = {}) {
  const oldLines = splitLines(original);
  const newLines = splitLines(modified);
  const oldKeys = oldLines.map((line) => normalizeLine(line, opts));
  const newKeys = newLines.map((line) => normalizeLine(line, opts));

  const rawOps = myersDiff(oldKeys, newKeys);
  const ops = [];
  const stats = { added: 0, removed: 0, unchanged: 0, identical: false };

  for (const op of rawOps) {
    if (op.kind === 'equal') {
      stats.unchanged++;
      ops.push({ kind: 'equal', oldLine: op.oldIdx + 1, newLine: op.newIdx + 1, text: newLines[op.newIdx] });
    } else if (op.kind === 'delete') {
      stats.removed++;
      ops.push({ kind: 'delete', oldLine: op.oldIdx + 1, newLine: 0, text: oldLines[op.oldIdx] });
    } else {
      stats.added++;
      ops.push({ kind: 'insert', oldLine: 0, newLine: op.newIdx + 1, text: newLines[op.newIdx] });
    }
  }
  stats.identical = stats.added === 0 && stats.removed === 0;

  const side = [];
  const unified = [];
  let i = 0;
  while (i < ops.length) {
    if (ops[i].kind === 'equal') {
      const op = ops[i];
      const oldText = oldLines[op.oldLine - 1];
      const newText = newLines[op.newLine - 1];
      side.push({
        oldLine: op.oldLine, newLine: op.newLine,
        oldKind: 'equal', newKind: 'equal',
        oldText, newText,
      });
      unified.push({ kind: 'equal', oldLine: op.oldLine, newLine: op.newLine, text: newText });
      i++;
      continue;
    }

    const dels = [];
    const ins = [];
    while (i < ops.length && ops[i].kind !== 'equal') {
      if (ops[i].kind === 'delete') dels.push(ops[i]);
      else ins.push(ops[i]);
      i++;
    }

    const paired = Math.min(dels.length, ins.length);
    const delSpans = new Array(dels.length);
    const insSpans = new Array(ins.length);
    for (let k = 0; k < paired; k++) {
      [delSpans[k], insSpans[k]] = diffInline(dels[k].text, ins[k].text, opts);
    }

    const rows = Math.max(dels.length, ins.length);
    for (let k = 0; k < rows; k++) {
      const row = {
        oldLine: 0, newLine: 0,
        oldKind: '', newKind: '',
        oldText: '', newText: '',
      };
      if (k < dels.length) {
        row.oldLine = dels[k].oldLine;
        row.oldKind = 'delete';
        row.oldText = dels[k].text;
        if (delSpans[k]?.length) row.oldSpans = delSpans[k];
      }
      if (k < ins.length) {
        row.newLine = ins[k].newLine;
        row.newKind = 'insert';
        row.newText = ins[k].text;
        if (insSpans[k]?.length) row.newSpans = insSpans[k];
      }
      side.push(row);
    }

    for (let k = 0; k < dels.length; k++) {
      const entry = { kind: 'delete', oldLine: dels[k].oldLine, newLine: 0, text: dels[k].text };
      if (delSpans[k]?.length) entry.spans = delSpans[k];
      unified.push(entry);
    }
    for (let k = 0; k < ins.length; k++) {
      const entry = { kind: 'insert', oldLine: 0, newLine: ins[k].newLine, text: ins[k].text };
      if (insSpans[k]?.length) entry.spans = insSpans[k];
      unified.push(entry);
    }
  }

  return { ops, side, unified, stats };
}

// --- Unified .patch generator ------------------------------------------------

function precedingLine(ops, before, field) {
  for (let i = before - 1; i >= 0; i--) {
    if (ops[i][field] > 0) return ops[i][field];
  }
  return 0;
}

export function hunks(ops, contextLines = DEFAULT_CONTEXT_LINES) {
  const ctx = contextLines < 0 ? DEFAULT_CONTEXT_LINES : contextLines;
  const changed = [];
  for (let i = 0; i < ops.length; i++) {
    if (ops[i].kind !== 'equal') changed.push(i);
  }
  if (changed.length === 0) return [];

  const ranges = [];
  for (const idx of changed) {
    const lo = Math.max(0, idx - ctx);
    const hi = Math.min(ops.length - 1, idx + ctx);
    if (ranges.length > 0 && lo <= ranges[ranges.length - 1].hi + 1) {
      ranges[ranges.length - 1].hi = hi;
    } else {
      ranges.push({ lo, hi });
    }
  }

  return ranges.map((r) => {
    const lines = ops.slice(r.lo, r.hi + 1);
    let oldCount = 0;
    let newCount = 0;
    let oldStart = 0;
    let newStart = 0;
    for (const op of lines) {
      if (op.kind !== 'insert') {
        if (oldStart === 0) oldStart = op.oldLine;
        oldCount++;
      }
      if (op.kind !== 'delete') {
        if (newStart === 0) newStart = op.newLine;
        newCount++;
      }
    }
    if (oldCount === 0) oldStart = precedingLine(ops, r.lo, 'oldLine');
    if (newCount === 0) newStart = precedingLine(ops, r.lo, 'newLine');
    return { oldStart, oldCount, newStart, newCount, lines };
  });
}

function formatRange(start, count) {
  return count === 1 ? String(start) : `${start},${count}`;
}

export function hunkHeader(h) {
  return `@@ -${formatRange(h.oldStart, h.oldCount)} +${formatRange(h.newStart, h.newCount)} @@`;
}

function sanitizeHeaderName(name, fallback) {
  const cleaned = String(name ?? '').replace(/[\r\n]/g, '').replace(/\t/g, ' ').trim();
  return cleaned || fallback;
}

export function formatUnifiedPatch(original, modified, oldName = 'original', newName = 'modified', opts = {}) {
  const res = compare(original, modified, opts);
  const ctx = opts.contextLines > 0 ? opts.contextLines : DEFAULT_CONTEXT_LINES;
  const list = hunks(res.ops, ctx);
  if (list.length === 0) return '';

  const from = sanitizeHeaderName(oldName, 'original');
  const to = sanitizeHeaderName(newName, 'modified');
  const out = [`--- a/${from}`, `+++ b/${to}`];
  for (const h of list) {
    out.push(hunkHeader(h));
    for (const op of h.lines) {
      const prefix = op.kind === 'equal' ? ' ' : (op.kind === 'delete' ? '-' : '+');
      out.push(prefix + op.text);
    }
  }
  return `${out.join('\n')}\n`;
}

// --- Sample texts ------------------------------------------------------------

const SAMPLE_ORIGINAL = `server:
  host: 127.0.0.1
  port: 8080
  read_timeout: 15s
  write_timeout: 15s

tls:
  enabled: false
  min_version: "1.2"

logging:
  level: info
  format: text
  output: stdout

cache:
  driver: memory
  max_entries: 1000
  endpoint: v1_prod_east
  ttl: 300s
`;

const SAMPLE_MODIFIED = `server:
  host: 0.0.0.0
  port: 8443
  read_timeout: 30s
  write_timeout: 15s
  idle_timeout: 60s

tls:
  enabled: true
  min_version: "1.3"

logging:
  level: info
  format: text
  output: stdout

cache:
  driver: memory
  max_entries: 4096
  endpoint: v1_prod_west
  ttl: 300s
`;

// --- Browser UI --------------------------------------------------------------

function lineMeta(text) {
  const n = splitLines(text).length;
  return `${n} ${n === 1 ? 'line' : 'lines'}`;
}

function buildDisplayBlocks(rows, isEqualRow, showUnchanged, expandedGaps) {
  if (showUnchanged) {
    return [{ kind: 'rows', start: 0, end: rows.length }];
  }

  const keep = new Uint8Array(rows.length);
  for (let i = 0; i < rows.length; i++) {
    if (!isEqualRow(rows[i])) {
      const lo = Math.max(0, i - DEFAULT_CONTEXT_LINES);
      const hi = Math.min(rows.length - 1, i + DEFAULT_CONTEXT_LINES);
      for (let j = lo; j <= hi; j++) keep[j] = 1;
    }
  }

  const blocks = [];
  let i = 0;
  while (i < rows.length) {
    if (keep[i]) {
      const start = i;
      while (i < rows.length && keep[i]) i++;
      blocks.push({ kind: 'rows', start, end: i });
    } else {
      const start = i;
      while (i < rows.length && !keep[i]) i++;
      const key = `${start}:${i}`;
      if (expandedGaps.has(key)) {
        blocks.push({ kind: 'rows', start, end: i });
      } else {
        blocks.push({ kind: 'gap', key, start, end: i, count: i - start });
      }
    }
  }
  return blocks;
}

function renderCodeContent(el, text, spans, isAdd) {
  if (!spans || spans.length === 0) {
    return [document.createTextNode(text === '' ? '\u00A0' : text)];
  }
  const nodes = [];
  for (const span of spans) {
    if (span.changed) {
      nodes.push(isAdd
        ? el('mark', { class: 'diff-mark-add', text: span.text })
        : el('mark', { class: 'diff-mark-del', text: span.text }));
    } else {
      nodes.push(document.createTextNode(span.text));
    }
  }
  return nodes;
}

const SPLIT_LEFT_NUM = {
  delete: { class: 'diff-num diff-del' },
  equal: { class: 'diff-num diff-eq' },
  empty: { class: 'diff-num diff-empty' },
};

const SPLIT_LEFT_CODE = {
  delete: { class: 'diff-code diff-del' },
  equal: { class: 'diff-code diff-eq' },
  empty: { class: 'diff-code diff-empty' },
};

const SPLIT_RIGHT_NUM = {
  insert: { class: 'diff-num diff-add' },
  equal: { class: 'diff-num diff-eq' },
  empty: { class: 'diff-num diff-empty' },
};

const SPLIT_RIGHT_CODE = {
  insert: { class: 'diff-code diff-add' },
  equal: { class: 'diff-code diff-eq' },
  empty: { class: 'diff-code diff-empty' },
};

const UNIFIED_ROW = {
  insert: {
    tr: { class: 'diff-add' },
    num: { class: 'diff-num diff-add' },
    sign: { class: 'diff-sign diff-add' },
    code: { class: 'diff-code diff-add' },
  },
  delete: {
    tr: { class: 'diff-del' },
    num: { class: 'diff-num diff-del' },
    sign: { class: 'diff-sign diff-del' },
    code: { class: 'diff-code diff-del' },
  },
  equal: {
    tr: { class: 'diff-eq' },
    num: { class: 'diff-num diff-eq' },
    sign: { class: 'diff-sign diff-eq' },
    code: { class: 'diff-code diff-eq' },
  },
};

function renderExpandRow(el, colSpan, block, onExpand) {
  const label = block.count === 1 ? '1 unchanged line hidden' : `${block.count} unchanged lines hidden`;
  return el('tr', { class: 'diff-hunk-row' },
    el('td', { colspan: String(colSpan) },
      el('button', {
        type: 'button',
        class: 'diff-expand-btn',
        text: `··· ${label} — Show ···`,
        on: { click: () => onExpand(block.key) },
      }),
    ),
  );
}

export function init(lu) {
  const { $, el } = lu;

  const originalInput = $('#dc-original');
  const modifiedInput = $('#dc-modified');
  const originalPane = $('#dc-original-pane');
  const modifiedPane = $('#dc-modified-pane');
  const originalMeta = $('#dc-original-meta');
  const modifiedMeta = $('#dc-modified-meta');
  const originalFileTag = $('#dc-original-file-tag');
  const modifiedFileTag = $('#dc-modified-file-tag');
  const originalFileInput = $('#dc-original-file');
  const modifiedFileInput = $('#dc-modified-file');
  const originalLoadBtn = $('#dc-original-load');
  const modifiedLoadBtn = $('#dc-modified-load');

  const splitBtn = $('#dc-view-split');
  const unifiedBtn = $('#dc-view-unified');
  const swapBtn = $('#dc-swap');
  const sampleBtn = $('#dc-sample');
  const clearBtn = $('#dc-clear');

  const ignoreWsBox = $('#dc-ignore-ws');
  const ignoreCaseBox = $('#dc-ignore-case');
  const showUnchangedBox = $('#dc-show-unchanged');

  const summary = $('#dc-summary');
  const copyPatchBtn = $('#dc-copy-patch');
  const downloadPatchBtn = $('#dc-download-patch');
  const output = $('#dc-output');
  const status = $('#dc-status');

  let viewMode = 'split';
  let originalName = '';
  let modifiedName = '';
  let currentPatch = '';
  const expandedGaps = new Set();
  let debounceTimer = 0;

  const syncFileTags = () => {
    originalFileTag.textContent = originalName;
    originalFileTag.hidden = originalName === '';
    modifiedFileTag.textContent = modifiedName;
    modifiedFileTag.hidden = modifiedName === '';
  };

  const syncMeta = () => {
    originalMeta.textContent = lineMeta(originalInput.value);
    modifiedMeta.textContent = lineMeta(modifiedInput.value);
  };

  const currentOptions = () => ({
    ignoreWhitespace: ignoreWsBox.checked,
    ignoreCase: ignoreCaseBox.checked,
    contextLines: DEFAULT_CONTEXT_LINES,
  });

  const renderSummary = (orig, mod, stats) => {
    if (orig === '' && mod === '') {
      summary.replaceChildren(el('span', { class: 'diff-stat-eq', text: 'Waiting for input' }));
      return;
    }
    if (stats.identical) {
      summary.replaceChildren(
        el('span', { class: 'diff-stat-same', text: 'Identical' }),
        el('span', { class: 'diff-stat-eq', text: `${stats.unchanged} unchanged` }),
      );
      return;
    }
    summary.replaceChildren(
      el('span', { class: 'diff-stat-add', text: `+${stats.added} added` }),
      el('span', { class: 'diff-stat-del', text: `-${stats.removed} removed` }),
      el('span', { class: 'diff-stat-eq', text: `${stats.unchanged} unchanged` }),
    );
  };

  const renderSplit = (rows, showUnchanged) => {
    const blocks = buildDisplayBlocks(
      rows,
      (row) => row.oldKind === 'equal' && row.newKind === 'equal',
      showUnchanged,
      expandedGaps,
    );
    const tbody = el('tbody');
    const expand = (key) => {
      expandedGaps.add(key);
      render(false);
    };

    for (const block of blocks) {
      if (block.kind === 'gap') {
        tbody.append(renderExpandRow(el, 4, block, expand));
        continue;
      }
      for (let i = block.start; i < block.end; i++) {
        const row = rows[i];
        const leftKey = row.oldKind || 'empty';
        const rightKey = row.newKind || 'empty';

        const leftNodes = row.oldKind === ''
          ? [document.createTextNode('\u00A0')]
          : renderCodeContent(el, row.oldText, row.oldSpans, false);
        const rightNodes = row.newKind === ''
          ? [document.createTextNode('\u00A0')]
          : renderCodeContent(el, row.newText, row.newSpans, true);

        tbody.append(el('tr', {},
          el('td', { ...SPLIT_LEFT_NUM[leftKey], text: row.oldLine > 0 ? String(row.oldLine) : '' }),
          el('td', SPLIT_LEFT_CODE[leftKey], ...leftNodes),
          el('td', { ...SPLIT_RIGHT_NUM[rightKey], text: row.newLine > 0 ? String(row.newLine) : '' }),
          el('td', SPLIT_RIGHT_CODE[rightKey], ...rightNodes),
        ));
      }
    }

    const colgroup = el('colgroup', {},
      el('col', { class: 'diff-col-num' }),
      el('col', { class: 'diff-col-code' }),
      el('col', { class: 'diff-col-num' }),
      el('col', { class: 'diff-col-code' }),
    );
    return el('table', { class: 'diff-table diff-split' }, colgroup, tbody);
  };

  const renderUnified = (rows, showUnchanged) => {
    const blocks = buildDisplayBlocks(
      rows,
      (row) => row.kind === 'equal',
      showUnchanged,
      expandedGaps,
    );
    const tbody = el('tbody');
    const expand = (key) => {
      expandedGaps.add(key);
      render(false);
    };

    for (const block of blocks) {
      if (block.kind === 'gap') {
        tbody.append(renderExpandRow(el, 4, block, expand));
        continue;
      }
      for (let i = block.start; i < block.end; i++) {
        const row = rows[i];
        const rowClasses = UNIFIED_ROW[row.kind];
        const sign = row.kind === 'insert' ? '+' : (row.kind === 'delete' ? '-' : ' ');
        const codeNodes = renderCodeContent(el, row.text, row.spans, row.kind === 'insert');

        tbody.append(el('tr', rowClasses.tr,
          el('td', { ...rowClasses.num, text: row.oldLine > 0 ? String(row.oldLine) : '' }),
          el('td', { ...rowClasses.num, text: row.newLine > 0 ? String(row.newLine) : '' }),
          el('td', { ...rowClasses.sign, text: sign }),
          el('td', rowClasses.code, ...codeNodes),
        ));
      }
    }

    const colgroup = el('colgroup', {},
      el('col', { class: 'diff-col-num' }),
      el('col', { class: 'diff-col-num' }),
      el('col', { class: 'diff-col-sign' }),
      el('col', { class: 'diff-col-unified-code' }),
    );
    return el('table', { class: 'diff-table diff-unified' }, colgroup, tbody);
  };

  const render = (resetGaps = true) => {
    if (resetGaps) expandedGaps.clear();
    syncMeta();
    syncFileTags();

    const orig = originalInput.value;
    const mod = modifiedInput.value;
    const opts = currentOptions();
    const result = compare(orig, mod, opts);

    renderSummary(orig, mod, result.stats);

    if (orig === '' && mod === '') {
      currentPatch = '';
      copyPatchBtn.disabled = true;
      downloadPatchBtn.disabled = true;
      output.replaceChildren(
        el('p', { class: 'diff-empty-state', text: 'Enter or drop text on both sides to compare.' }),
      );
      return;
    }

    if (result.stats.identical) {
      currentPatch = '';
      copyPatchBtn.disabled = true;
      downloadPatchBtn.disabled = true;
      output.replaceChildren(
        el('p', { class: 'diff-empty-state', text: 'No differences found. Both inputs are identical.' }),
      );
      return;
    }

    currentPatch = formatUnifiedPatch(orig, mod, originalName || 'original', modifiedName || 'modified', opts);
    copyPatchBtn.disabled = currentPatch === '';
    downloadPatchBtn.disabled = currentPatch === '';

    const table = viewMode === 'split'
      ? renderSplit(result.side, showUnchangedBox.checked)
      : renderUnified(result.unified, showUnchangedBox.checked);
    output.replaceChildren(table);
  };

  const scheduleRender = () => {
    clearTimeout(debounceTimer);
    const totalLen = originalInput.value.length + modifiedInput.value.length;
    if (totalLen < 10_000) {
      render(true);
      return;
    }
    debounceTimer = setTimeout(() => render(true), 60);
  };

  const setViewMode = (mode) => {
    viewMode = mode;
    splitBtn.setAttribute('aria-pressed', String(mode === 'split'));
    unifiedBtn.setAttribute('aria-pressed', String(mode === 'unified'));
    render(false);
  };

  const loadFileInto = async (file, side) => {
    try {
      const bytes = await lu.readFile(file, MAX_FILE_BYTES);
      const sampleLen = Math.min(bytes.length, 8192);
      for (let i = 0; i < sampleLen; i++) {
        if (bytes[i] === 0) {
          throw new Error(`${file.name} appears to be a binary file. Diff Checker compares text files.`);
        }
      }
      const text = new TextDecoder('utf-8', { fatal: false }).decode(bytes);
      if (side === 'original') {
        originalInput.value = text;
        originalName = file.name;
      } else {
        modifiedInput.value = text;
        modifiedName = file.name;
      }
      lu.setStatus(status, `Loaded ${file.name} (${lu.formatBytes(file.size)}).`, 'ok');
      render(true);
    } catch (err) {
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  };

  const bindFilePane = (pane, fileInput, loadBtn, side) => {
    loadBtn.addEventListener('click', () => fileInput.click());
    fileInput.addEventListener('change', () => {
      const file = fileInput.files?.[0];
      fileInput.value = '';
      if (file) loadFileInto(file, side);
    });

    let depth = 0;
    const leave = () => {
      depth = 0;
      pane.classList.remove('dragover');
    };
    pane.addEventListener('dragenter', (event) => {
      if (!event.dataTransfer?.types?.includes('Files')) return;
      event.preventDefault();
      depth++;
      pane.classList.add('dragover');
    });
    pane.addEventListener('dragover', (event) => {
      if (!event.dataTransfer?.types?.includes('Files')) return;
      event.preventDefault();
    });
    pane.addEventListener('dragleave', () => {
      if (--depth <= 0) leave();
    });
    pane.addEventListener('drop', (event) => {
      const file = event.dataTransfer?.files?.[0];
      if (!file) return;
      event.preventDefault();
      leave();
      loadFileInto(file, side);
    });
  };

  bindFilePane(originalPane, originalFileInput, originalLoadBtn, 'original');
  bindFilePane(modifiedPane, modifiedFileInput, modifiedLoadBtn, 'modified');

  originalInput.addEventListener('input', () => {
    lu.setStatus(status, '');
    scheduleRender();
  });
  modifiedInput.addEventListener('input', () => {
    lu.setStatus(status, '');
    scheduleRender();
  });

  splitBtn.addEventListener('click', () => setViewMode('split'));
  unifiedBtn.addEventListener('click', () => setViewMode('unified'));

  ignoreWsBox.addEventListener('change', () => render(true));
  ignoreCaseBox.addEventListener('change', () => render(true));
  showUnchangedBox.addEventListener('change', () => render(true));

  swapBtn.addEventListener('click', () => {
    [originalInput.value, modifiedInput.value] = [modifiedInput.value, originalInput.value];
    [originalName, modifiedName] = [modifiedName, originalName];
    lu.setStatus(status, '');
    render(true);
  });

  sampleBtn.addEventListener('click', () => {
    originalInput.value = SAMPLE_ORIGINAL;
    modifiedInput.value = SAMPLE_MODIFIED;
    originalName = 'config.old.yaml';
    modifiedName = 'config.new.yaml';
    lu.setStatus(status, 'Loaded sample configuration.', 'ok');
    render(true);
  });

  clearBtn.addEventListener('click', () => {
    originalInput.value = '';
    modifiedInput.value = '';
    originalName = '';
    modifiedName = '';
    lu.setStatus(status, '');
    render(true);
    originalInput.focus();
  });

  copyPatchBtn.addEventListener('click', () => {
    if (!currentPatch) return;
    lu.copyText(currentPatch, copyPatchBtn);
  });

  downloadPatchBtn.addEventListener('click', () => {
    if (!currentPatch) return;
    lu.triggerDownload('changes.patch', currentPatch, 'text/x-diff;charset=utf-8');
    lu.setStatus(status, 'Downloaded changes.patch.', 'ok');
  });

  render(true);
}

export const mcp = {
  compare: ({ original = '', modified = '', ignore_whitespace = false, ignore_case = false, context_lines = DEFAULT_CONTEXT_LINES } = {}) =>
    compare(original, modified, { ignoreWhitespace: Boolean(ignore_whitespace), ignoreCase: Boolean(ignore_case), contextLines: context_lines }),
  unified_patch: ({ original = '', modified = '', old_name = 'a/original', new_name = 'b/modified', ignore_whitespace = false, ignore_case = false, context_lines = DEFAULT_CONTEXT_LINES } = {}) => ({
    patch: formatUnifiedPatch(original, modified, old_name, new_name, { ignoreWhitespace: Boolean(ignore_whitespace), ignoreCase: Boolean(ignore_case), contextLines: context_lines }),
  }),
};
