// .env File Comparator: pure-JS twin of pkg/tools/envcmp. Parses two .env
// documents locally, detects malformed lines and duplicate keys, compares keys
// with optional secret masking, and exports missing keys as a .env template.

const MAX_FILE_BYTES = 5 * 1024 * 1024;

function isValidKey(key) {
  if (!key || key.length === 0) return false;
  for (let i = 0; i < key.length; i++) {
    const c = key.charCodeAt(i);
    const isLetter = (c >= 65 && c <= 90) || (c >= 97 && c <= 122) || c === 95;
    const isDigit = c >= 48 && c <= 57;
    if (i === 0) {
      if (!isLetter) return false;
    } else if (!isLetter && !isDigit && c !== 46 && c !== 45) {
      return false;
    }
  }
  return true;
}

function trimLeftHoriz(s) {
  let i = 0;
  while (i < s.length && (s[i] === ' ' || s[i] === '\t')) i++;
  return s.slice(i);
}

function trimRightHoriz(s) {
  let end = s.length;
  while (end > 0 && (s[end - 1] === ' ' || s[end - 1] === '\t')) end--;
  return s.slice(0, end);
}

function parseUnquotedValue(s) {
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '#' && (i === 0 || s[i - 1] === ' ' || s[i - 1] === '\t')) {
      return trimRightHoriz(s.slice(0, i));
    }
  }
  return trimRightHoriz(s);
}

function parseQuotedValue(quote, firstRest, lines, startIdx) {
  let out = '';
  let cur = firstRest;
  let idx = startIdx;

  while (true) {
    let escaped = false;
    for (let pos = 0; pos < cur.length; pos++) {
      const c = cur[pos];
      if (quote === '"' && escaped) {
        if (c === 'n') out += '\n';
        else if (c === 'r') out += '\r';
        else if (c === 't') out += '\t';
        else if (c === '"') out += '"';
        else if (c === '\\') out += '\\';
        else if (c === '$') out += '$';
        else out += '\\' + c;
        escaped = false;
        continue;
      }
      if (quote === '"' && c === '\\') {
        escaped = true;
        continue;
      }
      if (c === quote) {
        const after = cur.slice(pos + 1).trim();
        const trailing = after !== '' && !after.startsWith('#') ? after : '';
        return { value: out, endIdx: idx, unclosed: false, trailing };
      }
      out += c;
    }
    if (quote === '"' && escaped) {
      out += '\\';
    }
    if (idx + 1 >= lines.length) {
      return { value: out, endIdx: idx, unclosed: true, trailing: '' };
    }
    out += '\n';
    idx++;
    cur = lines[idx];
  }
}

export function parseEnv(input) {
  const doc = {
    entries: [],
    values: Object.create(null),
    order: [],
    issues: [],
    duplicates: [],
  };

  let normalized = String(input ?? '');
  if (normalized.startsWith('\uFEFF')) normalized = normalized.slice(1);
  normalized = normalized.replace(/\r\n/g, '\n').replace(/\r/g, '\n');

  const lines = normalized.split('\n');
  const seenDup = Object.create(null);

  for (let i = 0; i < lines.length; i++) {
    const lineNo = i + 1;
    const raw = lines[i];
    const trimmed = raw.trim();
    if (trimmed === '' || trimmed.startsWith('#')) continue;

    let work = trimLeftHoriz(raw);
    let exported = false;
    if (work.startsWith('export') && work.length > 6 && (work[6] === ' ' || work[6] === '\t')) {
      exported = true;
      work = trimLeftHoriz(work.slice(6));
    }

    const eqIdx = work.indexOf('=');
    if (eqIdx < 0) {
      doc.issues.push({
        line: lineNo,
        kind: 'malformed',
        message: `Line ${lineNo}: missing '=' separator.`,
      });
      continue;
    }

    const key = work.slice(0, eqIdx).trim();
    if (key === '') {
      doc.issues.push({
        line: lineNo,
        kind: 'empty_key',
        message: `Line ${lineNo}: key name is empty.`,
      });
      continue;
    }
    if (!isValidKey(key)) {
      doc.issues.push({
        line: lineNo,
        kind: 'invalid_key',
        key,
        message: `Line ${lineNo}: key "${key}" contains invalid characters.`,
      });
    }

    const rest = work.slice(eqIdx + 1);
    const valStart = trimLeftHoriz(rest);
    let value = '';
    let quoted = '';

    if (valStart.length > 0 && (valStart[0] === '"' || valStart[0] === "'")) {
      const quote = valStart[0];
      quoted = quote;
      const res = parseQuotedValue(quote, valStart.slice(1), lines, i);
      value = res.value;
      i = res.endIdx;
      if (res.unclosed) {
        doc.issues.push({
          line: lineNo,
          kind: 'unclosed_quote',
          key,
          message: `Line ${lineNo}: unclosed ${quote === '"' ? 'double' : 'single'} quote for key "${key}".`,
        });
      } else if (res.trailing !== '') {
        doc.issues.push({
          line: res.endIdx + 1,
          kind: 'trailing_text',
          key,
          message: `Line ${res.endIdx + 1}: unexpected characters after closing quote for key "${key}".`,
        });
      }
    } else {
      value = parseUnquotedValue(valStart);
    }

    const entry = {
      key,
      value,
      line: lineNo,
      exported,
      ...(quoted ? { quoted } : {}),
    };
    doc.entries.push(entry);

    if (Object.prototype.hasOwnProperty.call(doc.values, key)) {
      const prev = doc.values[key];
      doc.issues.push({
        line: lineNo,
        kind: 'duplicate_key',
        key,
        message: `Line ${lineNo}: duplicate key "${key}" (previously defined on line ${prev.line}).`,
      });
      if (!seenDup[key]) {
        seenDup[key] = true;
        doc.duplicates.push(key);
      }
    } else {
      doc.order.push(key);
    }
    doc.values[key] = entry;
  }

  return doc;
}

export function compareEnv(leftInput, rightInput, opts = {}) {
  const left = parseEnv(leftInput);
  const right = parseEnv(rightInput);

  const keys = [];
  const seen = Object.create(null);
  for (const k of left.order) {
    if (!seen[k]) {
      seen[k] = true;
      keys.push(k);
    }
  }
  for (const k of right.order) {
    if (!seen[k]) {
      seen[k] = true;
      keys.push(k);
    }
  }
  if (opts.sortKeys) {
    keys.sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
  }

  const rows = [];
  const stats = {
    total: 0,
    missing: 0,
    extra: 0,
    changed: 0,
    unchanged: 0,
    leftKeys: left.order.length,
    rightKeys: right.order.length,
    leftIssues: left.issues.length,
    rightIssues: right.issues.length,
    leftDuplicates: left.duplicates.length,
    rightDuplicates: right.duplicates.length,
  };

  for (const key of keys) {
    const hasLeft = Object.prototype.hasOwnProperty.call(left.values, key);
    const hasRight = Object.prototype.hasOwnProperty.call(right.values, key);
    const le = hasLeft ? left.values[key] : null;
    const re = hasRight ? right.values[key] : null;

    let status = 'unchanged';
    if (hasLeft && !hasRight) {
      status = 'missing';
      stats.missing++;
    } else if (!hasLeft && hasRight) {
      status = 'extra';
      stats.extra++;
    } else if (le.value !== re.value) {
      status = 'changed';
      stats.changed++;
    } else {
      stats.unchanged++;
    }

    rows.push({
      key,
      status,
      leftValue: hasLeft ? le.value : '',
      rightValue: hasRight ? re.value : '',
      hasLeft,
      hasRight,
      leftLine: hasLeft ? le.line : 0,
      rightLine: hasRight ? re.line : 0,
    });
  }
  stats.total = rows.length;

  return { left, right, rows, stats };
}

export function maskValue(value) {
  if (!value) return '';
  return '••••••••';
}

function formatEnvValue(val) {
  if (!/[ \t\n\r#"'\\]/.test(val)) return val;
  let out = '"';
  for (let i = 0; i < val.length; i++) {
    const c = val[i];
    if (c === '\n') out += '\\n';
    else if (c === '\r') out += '\\r';
    else if (c === '\t') out += '\\t';
    else if (c === '"') out += '\\"';
    else if (c === '\\') out += '\\\\';
    else out += c;
  }
  return out + '"';
}

export function formatMissingTemplate(cmp, includeValues = false) {
  let out = '';
  let count = 0;
  for (const row of cmp.rows) {
    if (row.status !== 'missing') continue;
    if (count === 0) out += '# Missing keys from right .env file\n';
    count++;
    out += row.key + '=';
    if (includeValues && row.leftValue !== '') {
      out += formatEnvValue(row.leftValue);
    }
    out += '\n';
  }
  return out;
}

const SAMPLE_LEFT = `# .env.example — baseline configuration
APP_ENV=production
APP_URL=https://app.example.com
export PORT=8080
DATABASE_URL="postgres://user:pass@localhost:5432/app"
REDIS_URL=redis://localhost:6379/0
JWT_SECRET=replace-with-strong-secret
SMTP_HOST=smtp.example.com
LOG_LEVEL=info
`;

const SAMPLE_RIGHT = `# .env.local — target environment
APP_ENV=staging
APP_URL=https://staging.example.com
PORT=8080
DATABASE_URL="postgres://stage:s3cr3t@db.internal:5432/stage"
LOG_LEVEL=debug
FEATURE_BETA=true
`;

export function init(lu) {
  const { $, $$, el, setStatus, copyText, triggerDownload, readFile, errorText } = lu;

  const leftArea = $('#ec-left');
  const rightArea = $('#ec-right');
  const leftPane = $('#ec-left-pane');
  const rightPane = $('#ec-right-pane');
  const leftFile = $('#ec-left-file');
  const rightFile = $('#ec-right-file');
  const leftLoad = $('#ec-left-load');
  const rightLoad = $('#ec-right-load');
  const leftTag = $('#ec-left-file-tag');
  const rightTag = $('#ec-right-file-tag');
  const leftMeta = $('#ec-left-meta');
  const rightMeta = $('#ec-right-meta');
  const maskBox = $('#ec-mask');
  const sortBox = $('#ec-sort');
  const exportValsBox = $('#ec-export-values');
  const statusArea = $('#ec-status');
  const issuesPanel = $('#ec-issues-panel');
  const issuesList = $('#ec-issues-list');
  const outputEl = $('#ec-output');
  const copyMissingBtn = $('#ec-copy-missing');
  const downloadMissingBtn = $('#ec-download-missing');
  const filterBtns = $$('[data-env-filter]');

  let activeFilter = 'all';
  let lastComparison = null;

  function makeBadge(status) {
    if (status === 'missing') return el('span', { class: 'ec-badge ec-badge-missing', text: 'Missing' });
    if (status === 'extra') return el('span', { class: 'ec-badge ec-badge-extra', text: 'Extra' });
    if (status === 'changed') return el('span', { class: 'ec-badge ec-badge-changed', text: 'Changed' });
    return el('span', { class: 'ec-badge ec-badge-unchanged', text: 'Unchanged' });
  }

  function makeRow(row, masked) {
    const cells = [
      el('td', { class: 'ec-key-cell' }, el('code', { text: row.key })),
      el('td', { class: 'ec-status-cell' }, makeBadge(row.status)),
      el('td', { class: 'ec-val-cell' }, renderValueCell(row.hasLeft, row.leftValue, masked)),
      el('td', { class: 'ec-val-cell' }, renderValueCell(row.hasRight, row.rightValue, masked)),
    ];
    if (row.status === 'missing') return el('tr', { class: 'ec-row-missing' }, ...cells);
    if (row.status === 'extra') return el('tr', { class: 'ec-row-extra' }, ...cells);
    if (row.status === 'changed') return el('tr', { class: 'ec-row-changed' }, ...cells);
    return el('tr', { class: 'ec-row-unchanged' }, ...cells);
  }

  function renderValueCell(present, value, masked) {
    if (!present) {
      return el('span', { class: 'ec-absent', text: '—' });
    }
    if (value === '') {
      return el('span', { class: 'ec-empty-val', text: '(empty)' });
    }
    if (masked) {
      return el('span', { class: 'ec-masked', text: maskValue(value) });
    }
    return el('span', { class: 'ec-val', text: value });
  }

  function updateFilterLabels(stats) {
    const counts = {
      all: stats.total,
      missing: stats.missing,
      extra: stats.extra,
      changed: stats.changed,
      unchanged: stats.unchanged,
    };
    const names = {
      all: 'All',
      missing: 'Missing',
      extra: 'Extra',
      changed: 'Changed',
      unchanged: 'Unchanged',
    };
    for (const btn of filterBtns) {
      const key = btn.dataset.envFilter;
      btn.textContent = `${names[key]} (${counts[key]})`;
      btn.setAttribute('aria-pressed', String(key === activeFilter));
    }
  }

  function render() {
    const leftText = leftArea.value;
    const rightText = rightArea.value;
    const masked = maskBox.checked;
    const cmp = compareEnv(leftText, rightText, { sortKeys: sortBox.checked });
    lastComparison = cmp;

    leftMeta.textContent = `${cmp.stats.leftKeys} ${cmp.stats.leftKeys === 1 ? 'key' : 'keys'}`;
    rightMeta.textContent = `${cmp.stats.rightKeys} ${cmp.stats.rightKeys === 1 ? 'key' : 'keys'}`;
    updateFilterLabels(cmp.stats);

    const hasMissing = cmp.stats.missing > 0;
    copyMissingBtn.disabled = !hasMissing;
    downloadMissingBtn.disabled = !hasMissing;

    // Diagnostics panel (duplicates & parse errors).
    const allIssues = [
      ...cmp.left.issues.map((iss) => ({ side: 'Left', ...iss })),
      ...cmp.right.issues.map((iss) => ({ side: 'Right', ...iss })),
    ];
    if (allIssues.length > 0) {
      issuesList.replaceChildren(
        ...allIssues.map((iss) => el('li', { class: 'ec-issue-item' },
          el('span', { class: 'ec-issue-side', text: iss.side }),
          el('span', { class: 'ec-issue-msg', text: iss.message }),
        )),
      );
      issuesPanel.hidden = false;
    } else {
      issuesList.replaceChildren();
      issuesPanel.hidden = true;
    }

    if (leftText.trim() === '' && rightText.trim() === '') {
      outputEl.replaceChildren(
        el('p', { class: 'ec-empty-state', text: 'Paste or load two .env files above to compare keys and values locally.' }),
      );
      setStatus(statusArea, '');
      return;
    }

    const filtered = activeFilter === 'all'
      ? cmp.rows
      : cmp.rows.filter((r) => r.status === activeFilter);

    if (filtered.length === 0) {
      outputEl.replaceChildren(
        el('p', { class: 'ec-empty-state', text: activeFilter === 'all' ? 'No keys found in either .env input.' : `No ${activeFilter} keys.` }),
      );
    } else {
      const tbody = el('tbody', {}, ...filtered.map((row) => makeRow(row, masked)));
      const table = el('table', { class: 'data-table ec-table' },
        el('thead', {},
          el('tr', {},
            el('th', { scope: 'col', text: 'Key' }),
            el('th', { scope: 'col', text: 'Status' }),
            el('th', { scope: 'col', text: 'Left value' }),
            el('th', { scope: 'col', text: 'Right value' }),
          ),
        ),
        tbody,
      );
      outputEl.replaceChildren(el('div', { class: 'table-wrap' }, table));
    }

    const totalIssues = cmp.stats.leftIssues + cmp.stats.rightIssues;
    const summary = `${cmp.stats.total} keys: ${cmp.stats.missing} missing, ${cmp.stats.extra} extra, ${cmp.stats.changed} changed, ${cmp.stats.unchanged} unchanged.`;
    if (totalIssues > 0) {
      setStatus(statusArea, `${summary} ${totalIssues} parser ${totalIssues === 1 ? 'warning' : 'warnings'} detected.`, 'warn');
    } else if (cmp.stats.missing === 0 && cmp.stats.extra === 0 && cmp.stats.changed === 0) {
      setStatus(statusArea, `${summary} Both files match.`, 'ok');
    } else {
      setStatus(statusArea, summary, 'info');
    }
  }

  async function loadIntoPane(file, textarea, tagEl) {
    try {
      const bytes = await readFile(file, MAX_FILE_BYTES);
      const text = new TextDecoder('utf-8').decode(bytes);
      textarea.value = text;
      tagEl.textContent = file.name;
      tagEl.hidden = false;
      render();
    } catch (err) {
      setStatus(statusArea, errorText(err), 'error');
    }
  }

  function wirePaneDrop(pane, fileInput, loadBtn, textarea, tagEl) {
    loadBtn.addEventListener('click', () => fileInput.click());
    fileInput.addEventListener('change', () => {
      const f = fileInput.files?.[0];
      fileInput.value = '';
      if (f) loadIntoPane(f, textarea, tagEl);
    });
    let depth = 0;
    pane.addEventListener('dragenter', (e) => {
      e.preventDefault();
      depth++;
      pane.classList.add('dragover');
    });
    pane.addEventListener('dragover', (e) => e.preventDefault());
    pane.addEventListener('dragleave', () => {
      if (--depth <= 0) {
        depth = 0;
        pane.classList.remove('dragover');
      }
    });
    pane.addEventListener('drop', (e) => {
      e.preventDefault();
      depth = 0;
      pane.classList.remove('dragover');
      const f = e.dataTransfer?.files?.[0];
      if (f) loadIntoPane(f, textarea, tagEl);
    });
  }

  wirePaneDrop(leftPane, leftFile, leftLoad, leftArea, leftTag);
  wirePaneDrop(rightPane, rightFile, rightLoad, rightArea, rightTag);

  leftArea.addEventListener('input', render);
  rightArea.addEventListener('input', render);
  maskBox.addEventListener('change', render);
  sortBox.addEventListener('change', render);
  exportValsBox.addEventListener('change', render);

  for (const btn of filterBtns) {
    btn.addEventListener('click', () => {
      activeFilter = btn.dataset.envFilter;
      render();
    });
  }

  $('#ec-sample').addEventListener('click', () => {
    leftArea.value = SAMPLE_LEFT;
    rightArea.value = SAMPLE_RIGHT;
    leftTag.textContent = '.env.example';
    leftTag.hidden = false;
    rightTag.textContent = '.env.local';
    rightTag.hidden = false;
    activeFilter = 'all';
    render();
  });

  $('#ec-swap').addEventListener('click', () => {
    const tmp = leftArea.value;
    leftArea.value = rightArea.value;
    rightArea.value = tmp;
    const tmpTag = leftTag.textContent;
    const tmpHidden = leftTag.hidden;
    leftTag.textContent = rightTag.textContent;
    leftTag.hidden = rightTag.hidden;
    rightTag.textContent = tmpTag;
    rightTag.hidden = tmpHidden;
    render();
  });

  $('#ec-clear').addEventListener('click', () => {
    leftArea.value = '';
    rightArea.value = '';
    leftTag.textContent = '';
    leftTag.hidden = true;
    rightTag.textContent = '';
    rightTag.hidden = true;
    activeFilter = 'all';
    render();
  });

  copyMissingBtn.addEventListener('click', () => {
    if (!lastComparison) return;
    const tmpl = formatMissingTemplate(lastComparison, exportValsBox.checked);
    if (!tmpl) return;
    copyText(tmpl, copyMissingBtn);
  });

  downloadMissingBtn.addEventListener('click', () => {
    if (!lastComparison) return;
    const tmpl = formatMissingTemplate(lastComparison, exportValsBox.checked);
    if (!tmpl) return;
    triggerDownload('missing.env', tmpl, 'text/plain;charset=utf-8');
    setStatus(statusArea, `Downloaded missing.env with ${lastComparison.stats.missing} missing ${lastComparison.stats.missing === 1 ? 'key' : 'keys'}.`, 'ok');
  });

  render();
}

export const mcp = {
  compare: ({ left = '', right = '', sort_keys = false, mask_values = true, include_values = false } = {}) => {
    const cmp = compareEnv(String(left), String(right), { sortKeys: Boolean(sort_keys) });
    const missing_template = formatMissingTemplate(cmp, Boolean(include_values));
    const rows = cmp.rows.map((r) => (mask_values
      ? { ...r, leftValue: r.leftValue ? maskValue(r.leftValue) : r.leftValue, rightValue: r.rightValue ? maskValue(r.rightValue) : r.rightValue }
      : r));
    return { stats: cmp.stats, rows, left_issues: cmp.left.issues, right_issues: cmp.right.issues, missing_template };
  },
};
