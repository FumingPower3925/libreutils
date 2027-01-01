// Glob Pattern & .gitignore Tester: mirrors pkg/tools/globtool and UI.

export const MAX_INPUT_BYTES = 1 << 20;
export const MAX_BRACE_EXPANSIONS = 256;
export const MAX_BRACE_DEPTH = 8;

export const MODE_GLOB = 'glob';
export const MODE_GITIGNORE = 'gitignore';

export const STATUS_MATCHED = 'matched';
export const STATUS_IGNORED = 'ignored';
export const STATUS_REINCLUDED = 'reincluded';
export const STATUS_UNMATCHED = 'unmatched';

export const PRESETS = [
  {
    id: 'go-repo',
    label: 'Go repo',
    mode: MODE_GLOB,
    patterns: '**/*.go\n!**/*_test.go',
    paths: [
      'cmd/build/main.go',
      'pkg/tools/globtool/globtool.go',
      'pkg/tools/globtool/globtool_test.go',
      'internal/site/styles.css',
      'README.md',
      'go.mod',
    ].join('\n'),
  },
  {
    id: 'node-web',
    label: 'Node / Web repo',
    mode: MODE_GLOB,
    patterns: '{src,packages}/**/*.{ts,tsx,css}\n!**/fixtures/**',
    paths: [
      'src/index.ts',
      'src/components/Button.tsx',
      'src/styles/theme.css',
      'packages/ui/card.ts',
      'src/fixtures/mock.ts',
      'dist/bundle.js',
      'package.json',
    ].join('\n'),
  },
  {
    id: 'gitignore',
    label: '.gitignore',
    mode: MODE_GITIGNORE,
    patterns: [
      '# Build outputs and logs',
      'dist/',
      '*.log',
      '!important.log',
      '/local.env',
      '**/tmp/**',
    ].join('\n'),
    paths: [
      'dist/index.html',
      'dist/',
      'server.log',
      'logs/debug.log',
      'important.log',
      'local.env',
      'config/local.env',
      'cache/tmp/session.dat',
      'src/app.go',
    ].join('\n'),
  },
];

export class GlobSyntaxError extends Error {
  constructor(detail, line = 0, column = 0) {
    super(line > 0 && column > 0 ? `${detail} (line ${line}, column ${column})` : detail);
    this.name = 'GlobSyntaxError';
    this.detail = detail;
    this.line = line;
    this.column = column;
  }
}

const TOK_LIT = 0;
const TOK_ANY_CHAR = 1;
const TOK_STAR = 2;
const TOK_GLOBSTAR = 3;
const TOK_CLASS = 4;

const encoder = new TextEncoder();
const utf8Len = (s) => encoder.encode(s).length;

function trimTrailingUnescapedSpaces(s) {
  let end = s.length;
  while (end > 0 && s[end - 1] === ' ') {
    let bs = 0;
    for (let k = end - 2; k >= 0 && s[k] === '\\'; k--) bs++;
    if (bs % 2 === 1) break;
    end--;
  }
  return s.slice(0, end);
}

function expandBraces(pat, lineNo, depth) {
  if (depth > MAX_BRACE_DEPTH) {
    throw new GlobSyntaxError(`brace nesting exceeds maximum depth ${MAX_BRACE_DEPTH}`, lineNo, 1);
  }
  let openIdx = -1;
  let inClass = false;
  for (let i = 0; i < pat.length; i++) {
    if (pat[i] === '\\' && i + 1 < pat.length) {
      i++;
      continue;
    }
    if (inClass) {
      if (pat[i] === ']') inClass = false;
      continue;
    }
    if (pat[i] === '[') {
      inClass = true;
      continue;
    }
    if (pat[i] === '{') {
      openIdx = i;
      break;
    }
    if (pat[i] === '}') {
      throw new GlobSyntaxError("unexpected closing brace '}'", lineNo, i + 1);
    }
  }
  if (openIdx < 0) return [pat];

  let braceDepth = 0;
  let closeIdx = -1;
  const splits = [];
  inClass = false;
  for (let i = openIdx; i < pat.length; i++) {
    if (pat[i] === '\\' && i + 1 < pat.length) {
      i++;
      continue;
    }
    if (inClass) {
      if (pat[i] === ']') inClass = false;
      continue;
    }
    if (pat[i] === '[') {
      inClass = true;
      continue;
    }
    if (pat[i] === '{') braceDepth++;
    else if (pat[i] === '}') {
      braceDepth--;
      if (braceDepth === 0) {
        closeIdx = i;
        break;
      }
    } else if (pat[i] === ',' && braceDepth === 1) {
      splits.push(i);
    }
  }
  if (closeIdx < 0) throw new GlobSyntaxError("unclosed brace '{'", lineNo, openIdx + 1);

  const prefix = pat.slice(0, openIdx);
  const suffix = pat.slice(closeIdx + 1);
  const alts = [];
  let start = openIdx + 1;
  for (const sp of splits) {
    alts.push(pat.slice(start, sp));
    start = sp + 1;
  }
  alts.push(pat.slice(start, closeIdx));

  const suffixExpanded = expandBraces(suffix, lineNo, depth);
  const results = [];
  for (const alt of alts) {
    const altExpanded = expandBraces(alt, lineNo, depth + 1);
    for (const a of altExpanded) {
      for (const s of suffixExpanded) {
        results.push(prefix + a + s);
        if (results.length > MAX_BRACE_EXPANSIONS) {
          throw new GlobSyntaxError(`brace expansion exceeds limit of ${MAX_BRACE_EXPANSIONS} patterns`, lineNo, openIdx + 1);
        }
      }
    }
  }
  return results;
}

function foldCodePoint(cp, caseInsensitive) {
  if (!caseInsensitive) return cp;
  if (cp >= 65 && cp <= 90) return cp + 32;
  return cp;
}

function toCodePoints(str, caseInsensitive) {
  const out = [];
  for (const ch of str) out.push(foldCodePoint(ch.codePointAt(0), caseInsensitive));
  return out;
}

function compileGlob(pat, lineNo, caseInsensitive) {
  const runes = Array.from(pat).map((ch) => ch.codePointAt(0));
  const n = runes.length;
  const toks = [];
  let i = 0;

  while (i < n) {
    const r = runes[i];
    if (r === 92) { // '\'
      if (i + 1 >= n) throw new GlobSyntaxError("trailing escape backslash '\\'", lineNo, i + 1);
      toks.push({ kind: TOK_LIT, ch: foldCodePoint(runes[i + 1], caseInsensitive) });
      i += 2;
      continue;
    }
    if (r === 63) { // '?'
      toks.push({ kind: TOK_ANY_CHAR });
      i++;
      continue;
    }
    if (r === 42) { // '*'
      if (i + 1 < n && runes[i + 1] === 42) {
        while (i < n && runes[i] === 42) i++;
        if (toks.length === 0 || toks[toks.length - 1].kind !== TOK_GLOBSTAR) {
          toks.push({ kind: TOK_GLOBSTAR });
        }
        continue;
      }
      toks.push({ kind: TOK_STAR });
      i++;
      continue;
    }
    if (r === 91) { // '['
      const startCol = i + 1;
      i++;
      if (i >= n) throw new GlobSyntaxError("unclosed character class '['", lineNo, startCol);
      let negated = false;
      if (runes[i] === 33 || runes[i] === 94) { // '!' or '^'
        negated = true;
        i++;
      }
      const ranges = [];
      let closed = false;
      while (i < n) {
        if (runes[i] === 93 && ranges.length > 0) {
          i++;
          closed = true;
          break;
        }
        let lo = runes[i];
        if (lo === 92 && i + 1 < n) {
          i++;
          lo = runes[i];
        }
        if (i + 2 < n && runes[i + 1] === 45 && runes[i + 2] !== 93) {
          let hi = runes[i + 2];
          let step = 3;
          if (hi === 92 && i + 3 < n) {
            hi = runes[i + 3];
            step = 4;
          }
          const loF = foldCodePoint(lo, caseInsensitive);
          const hiF = foldCodePoint(hi, caseInsensitive);
          if (loF > hiF) {
            throw new GlobSyntaxError(`invalid character range '${String.fromCodePoint(lo)}-${String.fromCodePoint(hi)}'`, lineNo, startCol);
          }
          ranges.push({ lo: loF, hi: hiF });
          i += step;
          continue;
        }
        const loF = foldCodePoint(lo, caseInsensitive);
        ranges.push({ lo: loF, hi: loF });
        i++;
      }
      if (!closed) throw new GlobSyntaxError("unclosed character class '['", lineNo, startCol);
      toks.push({ kind: TOK_CLASS, negated, ranges });
      continue;
    }
    toks.push({ kind: TOK_LIT, ch: foldCodePoint(r, caseInsensitive) });
    i++;
  }
  return toks;
}

function parseRules(patternText, mode, caseInsensitive) {
  const rules = [];
  const lines = patternText.split('\n');
  for (let idx = 0; idx < lines.length; idx++) {
    const lineNo = idx + 1;
    let line = lines[idx].replace(/\r+$/, '');
    if (mode === MODE_GITIGNORE) {
      line = trimTrailingUnescapedSpaces(line);
      if (!line || line.startsWith('#')) continue;
    } else {
      line = line.trim();
      if (!line) continue;
    }

    const raw = line;
    let pat = line;
    let negated = false;
    if (pat.startsWith('!')) {
      negated = true;
      pat = pat.slice(1);
    } else if (pat.startsWith('\\!') || pat.startsWith('\\#')) {
      pat = pat.slice(1);
    }

    let dirOnly = false;
    let anchored = mode === MODE_GLOB;
    if (mode === MODE_GITIGNORE) {
      if (pat.endsWith('/')) {
        dirOnly = true;
        pat = pat.slice(0, -1);
      }
      if (pat.startsWith('/')) {
        anchored = true;
        pat = pat.slice(1);
      } else if (pat.includes('/')) {
        anchored = true;
      }
    }

    if (!pat) throw new GlobSyntaxError('empty pattern', lineNo, 1);

    const expandedStrs = expandBraces(pat, lineNo, 0);
    const expanded = expandedStrs.map((exp) => compileGlob(exp, lineNo, caseInsensitive));
    rules.push({ line: lineNo, raw, negated, dirOnly, anchored, expanded });
  }
  return rules;
}

function matchClass(tok, cp) {
  if (cp === 47) return false;
  let found = false;
  for (const rg of tok.ranges) {
    if (cp >= rg.lo && cp <= rg.hi) {
      found = true;
      break;
    }
  }
  return tok.negated ? !found : found;
}

function matchTokens(toks, path) {
  const tn = toks.length;
  const pn = path.length;
  const memo = new Uint8Array((tn + 1) * (pn + 1));

  const dp = (ti, pi) => {
    const idx = ti * (pn + 1) + pi;
    if (memo[idx] !== 0) return memo[idx] === 2;
    let ok = false;
    if (ti === tn) {
      ok = pi === pn;
    } else if (toks[ti].kind === TOK_GLOBSTAR) {
      if (ti + 1 < tn && toks[ti + 1].kind === TOK_LIT && toks[ti + 1].ch === 47 && dp(ti + 2, pi)) {
        ok = true;
      } else if (dp(ti + 1, pi)) {
        ok = true;
      } else if (pi < pn && dp(ti, pi + 1)) {
        ok = true;
      }
    } else if (toks[ti].kind === TOK_STAR) {
      if (dp(ti + 1, pi)) ok = true;
      else if (pi < pn && path[pi] !== 47 && dp(ti, pi + 1)) ok = true;
    } else if (toks[ti].kind === TOK_ANY_CHAR) {
      ok = pi < pn && path[pi] !== 47 && dp(ti + 1, pi + 1);
    } else if (toks[ti].kind === TOK_CLASS) {
      ok = pi < pn && matchClass(toks[ti], path[pi]) && dp(ti + 1, pi + 1);
    } else if (toks[ti].kind === TOK_LIT) {
      ok = pi < pn && path[pi] === toks[ti].ch && dp(ti + 1, pi + 1);
    }
    memo[idx] = ok ? 2 : 1;
    return ok;
  };
  return dp(0, 0);
}

function matchRuleSingle(r, candidate, caseInsensitive) {
  const target = toCodePoints(candidate, caseInsensitive);
  for (const toks of r.expanded) {
    if (matchTokens(toks, target)) return true;
  }
  return false;
}

function ruleMatchesPath(r, rawPath, mode, caseInsensitive) {
  const p = rawPath.startsWith('./') ? rawPath.slice(2) : rawPath;
  const isDir = p.endsWith('/');
  const clean = isDir ? p.slice(0, -1) : p;
  if (!clean) return false;

  if (mode === MODE_GLOB) {
    return matchRuleSingle(r, clean, caseInsensitive) || (isDir && matchRuleSingle(r, p, caseInsensitive));
  }

  const matchTarget = (target) => {
    if (r.anchored) return matchRuleSingle(r, target, caseInsensitive);
    if (matchRuleSingle(r, target, caseInsensitive)) return true;
    const slash = target.lastIndexOf('/');
    if (slash >= 0) return matchRuleSingle(r, target.slice(slash + 1), caseInsensitive);
    return false;
  };

  if (r.dirOnly) {
    if (isDir && matchTarget(clean)) return true;
    const parts = clean.split('/');
    for (let k = 1; k < parts.length; k++) {
      if (matchTarget(parts.slice(0, k).join('/'))) return true;
    }
    return false;
  }

  if (matchTarget(clean)) return true;
  if (!r.negated) {
    const parts = clean.split('/');
    for (let k = 1; k < parts.length; k++) {
      if (matchTarget(parts.slice(0, k).join('/'))) return true;
    }
  }
  return false;
}

function evalPath(rawPath, rules, mode, caseInsensitive) {
  if (mode === MODE_GITIGNORE) {
    let ignored = false;
    let everIgnored = false;
    let ruleIndex = 0;
    let ruleText = '';
    for (const r of rules) {
      if (!ruleMatchesPath(r, rawPath, mode, caseInsensitive)) continue;
      if (r.negated) {
        if (ignored) {
          ignored = false;
          ruleIndex = r.line;
          ruleText = r.raw;
        }
      } else {
        ignored = true;
        everIgnored = true;
        ruleIndex = r.line;
        ruleText = r.raw;
      }
    }
    if (ignored) {
      return {
        path: rawPath,
        status: STATUS_IGNORED,
        matched: true,
        ruleIndex,
        ruleText,
        explanation: `Ignored by rule #${ruleIndex} (${ruleText})`,
      };
    }
    if (everIgnored && ruleIndex > 0) {
      return {
        path: rawPath,
        status: STATUS_REINCLUDED,
        matched: false,
        ruleIndex,
        ruleText,
        explanation: `Re-included by rule #${ruleIndex} (${ruleText})`,
      };
    }
    return { path: rawPath, status: STATUS_UNMATCHED, matched: false, ruleIndex: 0, explanation: 'Not ignored' };
  }

  let matched = false;
  let excluded = false;
  let ruleIndex = 0;
  let ruleText = '';
  for (const r of rules) {
    if (!ruleMatchesPath(r, rawPath, mode, caseInsensitive)) continue;
    if (r.negated) {
      if (matched) {
        matched = false;
        excluded = true;
        ruleIndex = r.line;
        ruleText = r.raw;
      }
    } else {
      matched = true;
      excluded = false;
      ruleIndex = r.line;
      ruleText = r.raw;
    }
  }
  if (matched) {
    return {
      path: rawPath,
      status: STATUS_MATCHED,
      matched: true,
      ruleIndex,
      ruleText,
      explanation: `Matched by pattern #${ruleIndex} (${ruleText})`,
    };
  }
  if (excluded && ruleIndex > 0) {
    return {
      path: rawPath,
      status: STATUS_IGNORED,
      matched: false,
      ruleIndex,
      ruleText,
      explanation: `Excluded by negation #${ruleIndex} (${ruleText})`,
    };
  }
  return { path: rawPath, status: STATUS_UNMATCHED, matched: false, ruleIndex: 0, explanation: 'No match' };
}

export function evaluateGlob(patternText, pathText, opts = {}) {
  if (utf8Len(patternText) > MAX_INPUT_BYTES || utf8Len(pathText) > MAX_INPUT_BYTES) {
    throw new GlobSyntaxError(`input exceeds ${MAX_INPUT_BYTES} bytes`);
  }
  const mode = opts.mode === MODE_GITIGNORE ? MODE_GITIGNORE : MODE_GLOB;
  const caseInsensitive = Boolean(opts.caseInsensitive);
  const rules = parseRules(patternText, mode, caseInsensitive);

  const paths = [];
  for (const rawLine of pathText.split('\n')) {
    const p = rawLine.replace(/\r+$/, '').trim();
    if (p) paths.push(p);
  }

  const summary = { total: paths.length, matched: 0, ignored: 0, reincluded: 0, unmatched: 0 };
  const results = paths.map((p) => {
    const pr = evalPath(p, rules, mode, caseInsensitive);
    if (pr.status === STATUS_MATCHED) summary.matched++;
    else if (pr.status === STATUS_IGNORED) summary.ignored++;
    else if (pr.status === STATUS_REINCLUDED) summary.reincluded++;
    else summary.unmatched++;
    return pr;
  });

  return { mode, ruleCount: rules.length, summary, results };
}

function statusBadgeInfo(status, mode) {
  if (status === STATUS_MATCHED) return { label: 'Matched', class: 'gt-badge gt-badge-matched' };
  if (status === STATUS_REINCLUDED) return { label: 'Re-included', class: 'gt-badge gt-badge-reincluded' };
  if (status === STATUS_IGNORED) return { label: mode === MODE_GITIGNORE ? 'Ignored' : 'Excluded', class: 'gt-badge gt-badge-ignored' };
  return { label: mode === MODE_GITIGNORE ? 'Tracked' : 'Unmatched', class: 'gt-badge gt-badge-unmatched' };
}

export function init(lu) {
  const modeEl = lu.$('#gt-mode');
  const noCaseEl = lu.$('#gt-nocase');
  const presetBtns = lu.$$('[data-preset]');
  const clearBtn = lu.$('#gt-clear');
  const patternsEl = lu.$('#gt-patterns');
  const patternsLabel = lu.$('#gt-patterns-label');
  const pathsEl = lu.$('#gt-paths');
  const statusEl = lu.$('#gt-status');
  const totalEl = lu.$('#gt-stat-total');
  const matchedEl = lu.$('#gt-stat-matched');
  const ignoredEl = lu.$('#gt-stat-ignored');
  const reincludedEl = lu.$('#gt-stat-reincluded');
  const unmatchedEl = lu.$('#gt-stat-unmatched');
  const resultsBody = lu.$('#gt-results');

  const renderEmpty = (text) => {
    resultsBody.replaceChildren(
      lu.el('tr', {}, lu.el('td', { colspan: '3', class: 'gt-empty', text })),
    );
  };

  const update = () => {
    const isGitignore = modeEl.value === MODE_GITIGNORE;
    patternsLabel.textContent = isGitignore ? '.gitignore rules (evaluated in order)' : 'Glob patterns (one per line)';

    if (!patternsEl.value.trim() && !pathsEl.value.trim()) {
      totalEl.textContent = '0';
      matchedEl.textContent = '0';
      ignoredEl.textContent = '0';
      reincludedEl.textContent = '0';
      unmatchedEl.textContent = '0';
      renderEmpty('Enter patterns and file paths, or choose a preset.');
      lu.setStatus(statusEl, '', 'info');
      return;
    }

    try {
      const res = evaluateGlob(patternsEl.value, pathsEl.value, {
        mode: modeEl.value,
        caseInsensitive: noCaseEl.checked,
      });
      totalEl.textContent = String(res.summary.total);
      matchedEl.textContent = String(res.summary.matched);
      ignoredEl.textContent = String(res.summary.ignored);
      reincludedEl.textContent = String(res.summary.reincluded);
      unmatchedEl.textContent = String(res.summary.unmatched);

      if (res.results.length === 0) {
        renderEmpty('No file paths to test yet.');
      } else {
        const rows = res.results.map((item) => {
          const badge = statusBadgeInfo(item.status, res.mode);
          return lu.el('tr', {},
            lu.el('td', { class: 'mono', text: item.path }),
            lu.el('td', {}, lu.el('span', { class: badge.class, text: badge.label })),
            lu.el('td', { class: 'gt-explain', text: item.explanation }),
          );
        });
        resultsBody.replaceChildren(...rows);
      }

      if (isGitignore) {
        lu.setStatus(
          statusEl,
          `Evaluated ${res.ruleCount} rules against ${res.summary.total} paths: ${res.summary.ignored} ignored, ${res.summary.reincluded} re-included.`,
          'ok',
        );
      } else {
        lu.setStatus(
          statusEl,
          `Evaluated ${res.ruleCount} patterns against ${res.summary.total} paths: ${res.summary.matched} matched, ${res.summary.unmatched + res.summary.ignored} not matched.`,
          'ok',
        );
      }
    } catch (err) {
      totalEl.textContent = '0';
      matchedEl.textContent = '0';
      ignoredEl.textContent = '0';
      reincludedEl.textContent = '0';
      unmatchedEl.textContent = '0';
      renderEmpty('Fix the pattern syntax error to view matches.');
      lu.setStatus(statusEl, lu.errorText(err), 'error');
    }
  };

  modeEl.addEventListener('change', update);
  noCaseEl.addEventListener('change', update);
  patternsEl.addEventListener('input', update);
  pathsEl.addEventListener('input', update);

  for (const btn of presetBtns) {
    btn.addEventListener('click', () => {
      const preset = PRESETS.find((p) => p.id === btn.dataset.preset);
      if (!preset) return;
      modeEl.value = preset.mode;
      patternsEl.value = preset.patterns;
      pathsEl.value = preset.paths;
      update();
    });
  }

  clearBtn.addEventListener('click', () => {
    patternsEl.value = '';
    pathsEl.value = '';
    update();
    patternsEl.focus();
  });

  update();
}
