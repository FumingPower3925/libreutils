// Markdown Table Generator.
//
// Browser twin of pkg/tools/mdtable: identical CSV/TSV/Markdown table parser,
// pipe and newline escaping, pretty/compact Markdown formatting, HTML <table>
// generation, RFC 4180 CSV export and built-in presets.

export const LIMITS = {
  maxRows: 200,
  maxCols: 30,
};

export const EXPORT_FORMATS = [
  { id: 'markdown-pretty', label: 'Pretty Markdown' },
  { id: 'markdown-compact', label: 'Compact Markdown' },
  { id: 'html', label: 'HTML <table>' },
  { id: 'csv', label: 'CSV' },
];

export const IMPORT_FORMATS = [
  { id: 'auto', label: 'Auto-detect' },
  { id: 'markdown', label: 'Markdown Table' },
  { id: 'csv', label: 'CSV' },
  { id: 'tsv', label: 'TSV' },
];

export const ALIGNMENTS = [
  { id: 'left', label: 'Left' },
  { id: 'center', label: 'Center' },
  { id: 'right', label: 'Right' },
];

export const PRESETS = [
  {
    id: 'api',
    label: 'API Endpoints',
    table: {
      headers: ['Method', 'Path', 'Auth', 'Description'],
      alignments: ['center', 'left', 'center', 'left'],
      rows: [
        ['GET', '/v1/projects', 'Bearer', 'List active projects'],
        ['POST', '/v1/projects', 'Bearer', 'Create a new project'],
        ['DELETE', '/v1/projects/{id}', 'Admin', 'Archive a project permanently'],
      ],
    },
  },
  {
    id: 'comparison',
    label: 'Comparison Matrix',
    table: {
      headers: ['Feature', 'Local', 'Self-Hosted', 'Cloud'],
      alignments: ['left', 'center', 'center', 'center'],
      rows: [
        ['Offline Mode', 'Yes', 'Yes', 'No'],
        ['Zero Telemetry', 'Yes', 'Yes', 'Optional'],
        ['Custom Domain', 'No', 'Yes', 'Yes'],
        ['Monthly Cost', '$0', 'Server only', 'Per seat'],
      ],
    },
  },
  {
    id: 'release',
    label: 'Release Matrix',
    table: {
      headers: ['Version', 'Date', 'Status', 'Notes'],
      alignments: ['left', 'center', 'center', 'left'],
      rows: [
        ['v0.6.0', '2027-01-01', 'Current', 'Final Wave 3 text utilities'],
        ['v0.5.0', '2026-12-15', 'Supported', 'URL parser & JWT signer'],
        ['v0.4.0', '2026-11-20', 'Archived', 'Initial offline PWA launch'],
      ],
    },
  },
];

const runeLen = (s) => Array.from(s).length;

function escapeMarkdownCell(s) {
  return String(s ?? '')
    .replaceAll('\r\n', '\n')
    .replaceAll('\r', '\n')
    .replaceAll('\n', '<br>')
    .replaceAll('|', '\\|')
    .trim();
}

function escapeHTMLCell(s) {
  return String(s ?? '')
    .replaceAll('\r\n', '\n')
    .replaceAll('\r', '\n')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll('\n', '<br>');
}

function escapeCSVField(s) {
  const clean = String(s ?? '').replaceAll('\r\n', '\n');
  if (/[,"\n\r]/.test(clean)) return '"' + clean.replaceAll('"', '""') + '"';
  return clean;
}

function exportMarkdown(headers, aligns, rows, pretty) {
  const cols = headers.length;
  const escHeaders = headers.map(escapeMarkdownCell);
  const escRows = rows.map((row) => row.map(escapeMarkdownCell));

  if (!pretty) {
    const lines = [`| ${escHeaders.join(' | ')} |`];
    const seps = aligns.map((a) => (a === 'center' ? ':---:' : a === 'right' ? '---:' : '---'));
    lines.push(`| ${seps.join(' | ')} |`);
    for (const row of escRows) lines.push(`| ${row.join(' | ')} |`);
    return lines.join('\n');
  }

  const widths = [];
  for (let c = 0; c < cols; c++) {
    const minW = aligns[c] === 'center' ? 5 : aligns[c] === 'right' ? 4 : 3;
    let w = Math.max(runeLen(escHeaders[c]), minW);
    for (const row of escRows) {
      const cw = runeLen(row[c]);
      if (cw > w) w = cw;
    }
    widths.push(w);
  }

  const padCell = (cell, width, align) => {
    const gap = width - runeLen(cell);
    if (gap <= 0) return cell;
    if (align === 'center') {
      const left = Math.floor(gap / 2);
      return ' '.repeat(left) + cell + ' '.repeat(gap - left);
    }
    if (align === 'right') return ' '.repeat(gap) + cell;
    return cell + ' '.repeat(gap);
  };

  const headParts = escHeaders.map((h, c) => padCell(h, widths[c], aligns[c]));
  const sepParts = aligns.map((a, c) => {
    if (a === 'center') return ':' + '-'.repeat(widths[c] - 2) + ':';
    if (a === 'right') return '-'.repeat(widths[c] - 1) + ':';
    return '-'.repeat(widths[c]);
  });

  const lines = [`| ${headParts.join(' | ')} |`, `| ${sepParts.join(' | ')} |`];
  for (const row of escRows) {
    const parts = row.map((cell, c) => padCell(cell, widths[c], aligns[c]));
    lines.push(`| ${parts.join(' | ')} |`);
  }
  return lines.join('\n');
}

function exportHTML(headers, aligns, rows) {
  let out = '<table>\n  <thead>\n    <tr>\n';
  for (let c = 0; c < headers.length; c++) {
    const attr = aligns[c] === 'center' || aligns[c] === 'right' ? ` align="${aligns[c]}"` : '';
    out += `      <th${attr}>${escapeHTMLCell(headers[c])}</th>\n`;
  }
  out += '    </tr>\n  </thead>\n  <tbody>\n';
  for (const row of rows) {
    out += '    <tr>\n';
    for (let c = 0; c < row.length; c++) {
      const attr = aligns[c] === 'center' || aligns[c] === 'right' ? ` align="${aligns[c]}"` : '';
      out += `      <td${attr}>${escapeHTMLCell(row[c])}</td>\n`;
    }
    out += '    </tr>\n';
  }
  out += '  </tbody>\n</table>';
  return out;
}

function exportCSV(headers, rows) {
  const lines = [headers.map(escapeCSVField).join(',')];
  for (const row of rows) lines.push(row.map(escapeCSVField).join(','));
  return lines.join('\n');
}

export function exportTable(tbl, format = 'markdown-pretty') {
  const fmt = format || 'markdown-pretty';
  const headers = Array.isArray(tbl?.headers) ? tbl.headers : [];
  const rawRows = Array.isArray(tbl?.rows) ? tbl.rows : [];
  const rawAligns = Array.isArray(tbl?.alignments) ? tbl.alignments : [];
  const cols = headers.length;
  if (cols === 0) throw new Error('table must have at least one column');
  if (cols > LIMITS.maxCols) throw new Error(`table exceeds the ${LIMITS.maxCols} column limit`);
  if (rawRows.length > LIMITS.maxRows) throw new Error(`table exceeds the ${LIMITS.maxRows} row limit`);

  const aligns = [];
  for (let c = 0; c < cols; c++) {
    const a = rawAligns[c] || 'left';
    if (a !== 'left' && a !== 'center' && a !== 'right') {
      throw new Error(`unknown alignment "${a}" at column ${c + 1}`);
    }
    aligns.push(a);
  }

  const normRows = rawRows.map((row) => {
    const out = [];
    for (let c = 0; c < cols; c++) out.push(c < row.length ? String(row[c] ?? '') : '');
    return out;
  });

  if (fmt === 'markdown-pretty') return exportMarkdown(headers, aligns, normRows, true);
  if (fmt === 'markdown-compact') return exportMarkdown(headers, aligns, normRows, false);
  if (fmt === 'html') return exportHTML(headers, aligns, normRows);
  if (fmt === 'csv') return exportCSV(headers, normRows);
  throw new Error(`unknown export format "${fmt}"`);
}

function nonEmptyLines(s) {
  return s.split('\n').filter((line) => line.trim() !== '');
}

function splitMarkdownRow(line) {
  const s = line.trim();
  if (!s.includes('|')) return null;
  const cells = [];
  let cur = '';
  let escaped = false;
  for (let i = 0; i < s.length; i++) {
    const ch = s[i];
    if (escaped) {
      if (ch === '|') cur += '|';
      else cur += '\\' + ch;
      escaped = false;
      continue;
    }
    if (ch === '\\') {
      escaped = true;
      continue;
    }
    if (ch === '|') {
      cells.push(cur);
      cur = '';
      continue;
    }
    cur += ch;
  }
  if (escaped) cur += '\\';
  cells.push(cur);

  if (cells.length > 0 && cells[0].trim() === '' && s.startsWith('|')) cells.shift();
  if (cells.length > 0 && cells[cells.length - 1].trim() === '' && s.endsWith('|') && !s.endsWith('\\|')) {
    cells.pop();
  }
  return cells.length > 0 ? cells : null;
}

function isSeparatorCell(c) {
  if (c === '') return false;
  let start = 0;
  let end = c.length;
  if (c[0] === ':') start++;
  if (end > start && c[end - 1] === ':') end--;
  const dashes = c.slice(start, end);
  return dashes.length >= 1 && /^-+$/.test(dashes);
}

function isMarkdownSeparator(line) {
  const cells = splitMarkdownRow(line);
  if (!cells || cells.length === 0) return false;
  return cells.every((cell) => isSeparatorCell(cell.trim()));
}

function parseAlignment(cell) {
  const c = cell.trim();
  const left = c.startsWith(':');
  const right = c.endsWith(':');
  if (left && right) return 'center';
  if (right) return 'right';
  return 'left';
}

function unescapeMarkdownCell(raw) {
  return raw
    .trim()
    .replaceAll('<br />', '\n')
    .replaceAll('<br/>', '\n')
    .replaceAll('<br>', '\n')
    .replaceAll('<BR>', '\n');
}

function detectFormat(trimmed) {
  const lines = nonEmptyLines(trimmed);
  if (lines.length >= 2 && isMarkdownSeparator(lines[1])) return 'markdown';
  const first = lines[0];
  const tabs = (first.match(/\t/g) || []).length;
  const commas = (first.match(/,/g) || []).length;
  if (tabs > 0 && tabs >= commas) return 'tsv';
  return 'csv';
}

function parseMarkdown(trimmed) {
  const lines = nonEmptyLines(trimmed);
  if (lines.length < 2) {
    throw new Error('malformed Markdown table: need at least a header row and a separator row');
  }
  const headerCells = splitMarkdownRow(lines[0]);
  if (!headerCells || headerCells.length === 0) {
    throw new Error('malformed Markdown table: header row must use pipe separators');
  }
  const sepCells = splitMarkdownRow(lines[1]);
  if (!sepCells || sepCells.length === 0 || !isMarkdownSeparator(lines[1])) {
    throw new Error('malformed Markdown table: second line must be a valid separator row (e.g. | --- | --- |)');
  }

  const cols = headerCells.length;
  const headers = headerCells.map(unescapeMarkdownCell);
  const alignments = Array.from({ length: cols }, (_, c) => (c < sepCells.length ? parseAlignment(sepCells[c]) : 'left'));
  const rows = [];
  for (let i = 2; i < lines.length; i++) {
    const cells = splitMarkdownRow(lines[i]);
    if (!cells) throw new Error(`malformed Markdown table at line ${i + 1}: missing pipe separators`);
    const row = Array.from({ length: cols }, (_, c) => (c < cells.length ? unescapeMarkdownCell(cells[c]) : ''));
    rows.push(row);
  }
  return { headers, alignments, rows };
}

function parseDelimited(input, sep, label) {
  const records = [];
  let row = [];
  let field = '';
  let inQuotes = false;
  let fieldStart = true;
  let afterClose = false;

  let i = 0;
  const n = input.length;
  while (i < n) {
    const ch = input[i];
    if (inQuotes) {
      if (ch === '"') {
        if (i + 1 < n && input[i + 1] === '"') {
          field += '"';
          i += 2;
          continue;
        }
        inQuotes = false;
        afterClose = true;
        i++;
        continue;
      }
      field += ch;
      i++;
      continue;
    }

    if (afterClose) {
      if (ch === sep) {
        row.push(field);
        field = '';
        fieldStart = true;
        afterClose = false;
        i++;
        continue;
      }
      if (ch === '\n') {
        row.push(field);
        field = '';
        records.push(row);
        row = [];
        fieldStart = true;
        afterClose = false;
        i++;
        continue;
      }
      if ((ch === ' ' || ch === '\t') && ch !== sep) {
        i++;
        continue;
      }
      throw new Error(`malformed ${label}: unexpected character "${ch}" after closing quote`);
    }

    if (fieldStart && ch === '"') {
      inQuotes = true;
      fieldStart = false;
      i++;
      continue;
    }
    if (ch === sep) {
      row.push(field);
      field = '';
      fieldStart = true;
      i++;
      continue;
    }
    if (ch === '\n') {
      row.push(field);
      field = '';
      records.push(row);
      row = [];
      fieldStart = true;
      i++;
      continue;
    }
    field += ch;
    fieldStart = false;
    i++;
  }

  if (inQuotes) throw new Error(`malformed ${label}: unclosed quoted field`);
  if (row.length > 0 || field.length > 0 || afterClose) {
    row.push(field);
    records.push(row);
  }

  const clean = records.filter((r) => !(r.length === 1 && r[0].trim() === ''));
  if (clean.length === 0) throw new Error(`malformed ${label}: no rows found`);

  let maxCols = 0;
  for (const r of clean) {
    if (r.length > maxCols) maxCols = r.length;
  }
  if (maxCols < 2 && clean.length < 2) {
    throw new Error(`input does not look like a ${label} table: need at least two columns or two rows`);
  }

  const headers = Array.from({ length: maxCols }, (_, c) => (c < clean[0].length ? clean[0][c].trim() : ''));
  const alignments = Array.from({ length: maxCols }, () => 'left');
  const rows = [];
  for (let r = 1; r < clean.length; r++) {
    rows.push(Array.from({ length: maxCols }, (_, c) => (c < clean[r].length ? clean[r][c].trim() : '')));
  }
  return { headers, alignments, rows };
}

export function importTable(input, format = 'auto') {
  const fmt = format || 'auto';
  if (fmt !== 'auto' && fmt !== 'markdown' && fmt !== 'csv' && fmt !== 'tsv') {
    throw new Error(`unknown import format "${fmt}"`);
  }
  const normalized = String(input ?? '').replaceAll('\r\n', '\n').replaceAll('\r', '\n');
  const trimmed = normalized.trim();
  if (trimmed === '') throw new Error('paste a CSV, TSV, or Markdown table to import');

  const detected = fmt === 'auto' ? detectFormat(trimmed) : fmt;
  let table;
  if (detected === 'markdown') table = parseMarkdown(trimmed);
  else if (detected === 'tsv') table = parseDelimited(trimmed, '\t', 'TSV');
  else table = parseDelimited(trimmed, ',', 'CSV');

  if (table.headers.length > LIMITS.maxCols) {
    throw new Error(`imported table has ${table.headers.length} columns, exceeding the ${LIMITS.maxCols} column limit`);
  }
  if (table.rows.length > LIMITS.maxRows) {
    throw new Error(`imported table has ${table.rows.length} rows, exceeding the ${LIMITS.maxRows} row limit`);
  }

  return {
    table,
    detected,
    rows: table.rows.length,
    cols: table.headers.length,
  };
}

// --- Browser UI wiring -------------------------------------------------------

function cloneTable(tbl) {
  return {
    headers: [...tbl.headers],
    alignments: [...tbl.alignments],
    rows: tbl.rows.map((r) => [...r]),
  };
}

const SAMPLE_IMPORT_MD = [
  '| Service | Port | Protocol | Notes |',
  '| :--- | :---: | :---: | :--- |',
  '| Gateway | 443 | HTTPS | TLS 1.3 \\| HTTP/3 |',
  '| Worker | 8080 | gRPC | Internal only |',
].join('\n');

const SAMPLE_IMPORT_CSV = [
  'Package,Language,License,Status',
  'asciiart,Go,"AGPL-3.0",Ready',
  'mdtable,Go,"AGPL-3.0",Ready',
  'loremgen,Go,"AGPL-3.0",Ready',
].join('\n');

const ALIGN_CYCLE = { left: 'center', center: 'right', right: 'left' };
const ALIGN_GLYPH = { left: 'Left', center: 'Center', right: 'Right' };

export function init(lu) {
  const { $, $$, el } = lu;

  lu.bindTabs($('.tab-group'));

  const gridHead = $('#mt-grid-head');
  const gridBody = $('#mt-grid-body');
  const exportFormat = $('#mt-export-format');
  const outputEl = $('#mt-output');
  const outputMeta = $('#mt-output-meta');
  const statusEl = $('#mt-status');

  const importFormat = $('#mt-import-format');
  const importInput = $('#mt-import-input');
  const importStatus = $('#mt-import-status');

  let state = cloneTable(PRESETS[0].table);

  const renderOutput = () => {
    try {
      const text = exportTable(state, exportFormat.value);
      outputEl.textContent = text;
      outputMeta.textContent = `${state.headers.length} columns × ${state.rows.length} rows`;
    } catch (err) {
      outputEl.textContent = '';
      outputMeta.textContent = '–';
      lu.setStatus(statusEl, lu.errorText(err), 'error');
    }
  };

  const renderGrid = () => {
    const headRow = el('tr');
    for (let c = 0; c < state.headers.length; c++) {
      const colIdx = c;
      const headInput = el('textarea', {
        class: 'mt-cell-input mt-head-input mono',
        rows: '1',
        'aria-label': `Header column ${colIdx + 1}`,
        spellcheck: 'false',
      });
      headInput.value = state.headers[colIdx];
      headInput.addEventListener('input', () => {
        state.headers[colIdx] = headInput.value;
        renderOutput();
      });

      const alignBtn = el('button', {
        type: 'button',
        class: 'btn btn-quiet mt-align-btn',
        'aria-label': `Column ${colIdx + 1} alignment: ${ALIGN_GLYPH[state.alignments[colIdx]]}`,
        text: ALIGN_GLYPH[state.alignments[colIdx]],
        data: { colAlign: String(colIdx) },
        on: {
          click: () => {
            const next = ALIGN_CYCLE[state.alignments[colIdx]] || 'left';
            state.alignments[colIdx] = next;
            alignBtn.textContent = ALIGN_GLYPH[next];
            alignBtn.setAttribute('aria-label', `Column ${colIdx + 1} alignment: ${ALIGN_GLYPH[next]}`);
            renderOutput();
          },
        },
      });

      const delColBtn = el('button', {
        type: 'button',
        class: 'btn btn-quiet mt-del-btn',
        'aria-label': `Remove column ${colIdx + 1}`,
        text: '×',
        disabled: state.headers.length <= 1,
        on: {
          click: () => {
            if (state.headers.length <= 1) return;
            state.headers.splice(colIdx, 1);
            state.alignments.splice(colIdx, 1);
            for (const row of state.rows) row.splice(colIdx, 1);
            renderGrid();
            renderOutput();
          },
        },
      });

      const controls = el('div', { class: 'mt-col-controls' }, alignBtn, delColBtn);
      headRow.append(el('th', { scope: 'col', class: 'mt-th' }, headInput, controls));
    }
    headRow.append(el('th', { scope: 'col', class: 'mt-th mt-row-action-col', text: 'Row' }));
    gridHead.replaceChildren(headRow);

    const bodyRows = state.rows.map((row, rIdx) => {
      const tr = el('tr');
      for (let c = 0; c < state.headers.length; c++) {
        const colIdx = c;
        const input = el('textarea', {
          class: 'mt-cell-input mono',
          rows: '1',
          'aria-label': `Row ${rIdx + 1}, Column ${colIdx + 1}`,
          spellcheck: 'false',
        });
        input.value = row[colIdx] ?? '';
        input.addEventListener('input', () => {
          state.rows[rIdx][colIdx] = input.value;
          renderOutput();
        });
        tr.append(el('td', { class: 'mt-td' }, input));
      }
      const delRowBtn = el('button', {
        type: 'button',
        class: 'btn btn-quiet mt-del-btn',
        'aria-label': `Remove row ${rIdx + 1}`,
        text: '×',
        on: {
          click: () => {
            state.rows.splice(rIdx, 1);
            renderGrid();
            renderOutput();
          },
        },
      });
      tr.append(el('td', { class: 'mt-td mt-row-action-col' }, delRowBtn));
      return tr;
    });
    gridBody.replaceChildren(...bodyRows);
  };

  $('#mt-add-row').addEventListener('click', () => {
    if (state.rows.length >= LIMITS.maxRows) {
      lu.setStatus(statusEl, `Table is at the ${LIMITS.maxRows} row limit.`, 'error');
      return;
    }
    state.rows.push(Array.from({ length: state.headers.length }, () => ''));
    lu.setStatus(statusEl, '', 'info');
    renderGrid();
    renderOutput();
  });

  $('#mt-del-row').addEventListener('click', () => {
    if (state.rows.length === 0) {
      lu.setStatus(statusEl, 'There are no data rows left to remove.', 'error');
      return;
    }
    state.rows.pop();
    lu.setStatus(statusEl, '', 'info');
    renderGrid();
    renderOutput();
  });

  $('#mt-add-col').addEventListener('click', () => {
    if (state.headers.length >= LIMITS.maxCols) {
      lu.setStatus(statusEl, `Table is at the ${LIMITS.maxCols} column limit.`, 'error');
      return;
    }
    state.headers.push(`Column ${state.headers.length + 1}`);
    state.alignments.push('left');
    for (const row of state.rows) row.push('');
    lu.setStatus(statusEl, '', 'info');
    renderGrid();
    renderOutput();
  });

  $('#mt-del-col').addEventListener('click', () => {
    if (state.headers.length <= 1) {
      lu.setStatus(statusEl, 'A table must keep at least one column.', 'error');
      return;
    }
    state.headers.pop();
    state.alignments.pop();
    for (const row of state.rows) row.pop();
    lu.setStatus(statusEl, '', 'info');
    renderGrid();
    renderOutput();
  });

  $('#mt-clear').addEventListener('click', () => {
    state.rows = state.rows.map((r) => r.map(() => ''));
    lu.setStatus(statusEl, 'Cleared all body cells.', 'info');
    renderGrid();
    renderOutput();
  });

  for (const btn of $$('[data-mt-preset]')) {
    btn.addEventListener('click', () => {
      const found = PRESETS.find((p) => p.id === btn.dataset.mtPreset);
      if (!found) return;
      state = cloneTable(found.table);
      lu.setStatus(statusEl, `Loaded ${found.label} preset.`, 'ok');
      renderGrid();
      renderOutput();
    });
  }

  exportFormat.addEventListener('change', renderOutput);

  $('#mt-download').addEventListener('click', () => {
    if (!outputEl.textContent) {
      lu.setStatus(statusEl, 'Nothing to download yet.', 'error');
      return;
    }
    const fmt = exportFormat.value;
    const ext = fmt === 'html' ? 'html' : fmt === 'csv' ? 'csv' : 'md';
    const mime = fmt === 'html' ? 'text/html;charset=utf-8' : fmt === 'csv' ? 'text/csv;charset=utf-8' : 'text/markdown;charset=utf-8';
    lu.triggerDownload(`table.${ext}`, outputEl.textContent + '\n', mime);
  });

  // Import tab
  $('#mt-import-sample-md').addEventListener('click', () => {
    importInput.value = SAMPLE_IMPORT_MD;
    lu.setStatus(importStatus, '', 'info');
  });
  $('#mt-import-sample-csv').addEventListener('click', () => {
    importInput.value = SAMPLE_IMPORT_CSV;
    lu.setStatus(importStatus, '', 'info');
  });
  $('#mt-import-clear').addEventListener('click', () => {
    importInput.value = '';
    lu.setStatus(importStatus, '', 'info');
    importInput.focus();
  });
  $('#mt-import-run').addEventListener('click', () => {
    try {
      const res = importTable(importInput.value, importFormat.value);
      state = cloneTable(res.table);
      lu.setStatus(importStatus, '', 'info');
      renderGrid();
      renderOutput();
      $('#mt-tab-editor-tab').click();
      lu.setStatus(statusEl, `Imported ${res.rows} ${res.rows === 1 ? 'row' : 'rows'} and ${res.cols} ${res.cols === 1 ? 'column' : 'columns'} from ${res.detected.toUpperCase()}.`, 'ok');
    } catch (err) {
      lu.setStatus(importStatus, lu.errorText(err), 'error');
    }
  });

  renderGrid();
  renderOutput();
}

export const mcp = {
  convert: ({ text, from = 'csv', to = 'markdown-pretty', alignments = [] } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    const imp = importTable(text, from || 'csv');
    const tbl = { ...imp.table };
    if (Array.isArray(alignments) && alignments.length) tbl.alignments = alignments;
    let target = String(to || 'markdown-pretty').toLowerCase();
    if (target === 'markdown') target = 'markdown-pretty';
    else if (target === 'compact') target = 'markdown-compact';
    return { detected: imp.detected, rows: imp.rows, cols: imp.cols, output: exportTable(tbl, target) };
  },
};
