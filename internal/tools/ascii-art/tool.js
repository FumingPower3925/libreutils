// ASCII Art & Box Drawing Generator.
//
// Browser twin of pkg/tools/asciiart: identical banner font bitmaps, slant
// glyphs, ANSI-shadow double-line derivation, comment wrapping, Unicode/ASCII
// box drawing and indented-text directory tree conversion.

export const LIMITS = {
  maxBannerLen: 200,
  maxBoxLines: 500,
  maxTreeLines: 500,
  minPadding: 0,
  maxPadding: 6,
  maxVPadding: 3,
};

export const FONTS = [
  { id: 'standard', label: 'Standard / Block' },
  { id: 'slant', label: 'Slim / Slant' },
  { id: 'double', label: 'Double / Box' },
];

export const COMMENT_STYLES = [
  { id: 'none', label: 'None' },
  { id: 'slash', label: '// Line comment' },
  { id: 'hash', label: '# Hash comment' },
  { id: 'block', label: '/* Block comment */' },
];

export const BOX_STYLES = [
  { id: 'single', label: 'Single ┌─┐' },
  { id: 'double', label: 'Double ╔═╗' },
  { id: 'rounded', label: 'Rounded ╭─╮' },
  { id: 'heavy', label: 'Heavy ┏━┓' },
  { id: 'ascii', label: 'ASCII +-+' },
];

export const ALIGNMENTS = [
  { id: 'left', label: 'Left' },
  { id: 'center', label: 'Center' },
  { id: 'right', label: 'Right' },
];

export const TREE_STYLES = [
  { id: 'unicode', label: 'Unicode ├── / └──' },
  { id: 'ascii', label: 'ASCII |-- / \\--' },
];

const STANDARD_GLYPHS = {
  ' ': ['   ', '   ', '   ', '   ', '   '],
  A: [' ### ', '#   #', '#####', '#   #', '#   #'],
  B: ['#### ', '#   #', '#### ', '#   #', '#### '],
  C: [' ####', '#    ', '#    ', '#    ', ' ####'],
  D: ['#### ', '#   #', '#   #', '#   #', '#### '],
  E: ['#####', '#    ', '#### ', '#    ', '#####'],
  F: ['#####', '#    ', '#### ', '#    ', '#    '],
  G: [' ####', '#    ', '#  ##', '#   #', ' ####'],
  H: ['#   #', '#   #', '#####', '#   #', '#   #'],
  I: ['###', ' # ', ' # ', ' # ', '###'],
  J: ['  ###', '   # ', '   # ', '#  # ', ' ##  '],
  K: ['#   #', '#  # ', '###  ', '#  # ', '#   #'],
  L: ['#    ', '#    ', '#    ', '#    ', '#####'],
  M: ['#   #', '## ##', '# # #', '#   #', '#   #'],
  N: ['#   #', '##  #', '# # #', '#  ##', '#   #'],
  O: [' ### ', '#   #', '#   #', '#   #', ' ### '],
  P: ['#### ', '#   #', '#### ', '#    ', '#    '],
  Q: [' ### ', '#   #', '# # #', '#  # ', ' ## #'],
  R: ['#### ', '#   #', '#### ', '#  # ', '#   #'],
  S: [' ####', '#    ', ' ### ', '    #', '#### '],
  T: ['#####', '  #  ', '  #  ', '  #  ', '  #  '],
  U: ['#   #', '#   #', '#   #', '#   #', ' ### '],
  V: ['#   #', '#   #', '#   #', ' # # ', '  #  '],
  W: ['#   #', '#   #', '# # #', '## ##', '#   #'],
  X: ['#   #', ' # # ', '  #  ', ' # # ', '#   #'],
  Y: ['#   #', ' # # ', '  #  ', '  #  ', '  #  '],
  Z: ['#####', '   # ', '  #  ', ' #   ', '#####'],
  0: [' ### ', '#  ##', '# # #', '##  #', ' ### '],
  1: [' ## ', '# # ', '  # ', '  # ', '####'],
  2: [' ### ', '#   #', '  ## ', ' #   ', '#####'],
  3: ['#### ', '    #', ' ### ', '    #', '#### '],
  4: ['#   #', '#   #', '#####', '    #', '    #'],
  5: ['#####', '#    ', '#### ', '    #', '#### '],
  6: [' ### ', '#    ', '#### ', '#   #', ' ### '],
  7: ['#####', '    #', '   # ', '  #  ', '  #  '],
  8: [' ### ', '#   #', ' ### ', '#   #', ' ### '],
  9: [' ### ', '#   #', ' ####', '    #', ' ### '],
  '!': ['#', '#', '#', ' ', '#'],
  '"': ['# #', '# #', '   ', '   ', '   '],
  '#': [' # # ', '#####', ' # # ', '#####', ' # # '],
  $: [' ####', '# #  ', ' ### ', '  # #', '#### '],
  '%': ['##  #', '## # ', '  #  ', ' # ##', '#  ##'],
  '&': [' ##  ', '#  # ', ' ## #', '#  # ', ' ## #'],
  '\'': ['#', '#', ' ', ' ', ' '],
  '(': ['  #', ' # ', ' # ', ' # ', '  #'],
  ')': ['#  ', ' # ', ' # ', ' # ', '#  '],
  '*': ['     ', '# # #', ' ### ', '# # #', '     '],
  '+': ['     ', '  #  ', '#####', '  #  ', '     '],
  ',': ['  ', '  ', '  ', ' #', '# '],
  '-': ['    ', '    ', '####', '    ', '    '],
  '.': [' ', ' ', ' ', ' ', '#'],
  '/': ['    #', '   # ', '  #  ', ' #   ', '#    '],
  ':': [' ', '#', ' ', '#', ' '],
  ';': ['  ', ' #', '  ', ' #', '# '],
  '<': ['   #', '  # ', ' #  ', '  # ', '   #'],
  '=': ['    ', '####', '    ', '####', '    '],
  '>': ['#   ', ' #  ', '  # ', ' #  ', '#   '],
  '?': [' ### ', '#   #', '  ## ', '     ', '  #  '],
  '@': [' ### ', '#   #', '# ###', '#    ', ' ####'],
  '[': ['###', '#  ', '#  ', '#  ', '###'],
  '\\': ['#    ', ' #   ', '  #  ', '   # ', '    #'],
  ']': ['###', '  #', '  #', '  #', '###'],
  '^': ['  #  ', ' # # ', '#   #', '     ', '     '],
  _: ['     ', '     ', '     ', '     ', '#####'],
  '`': ['# ', ' #', '  ', '  ', '  '],
  '{': ['  ##', ' #  ', '##  ', ' #  ', '  ##'],
  '|': ['#', '#', '#', '#', '#'],
  '}': ['##  ', '  # ', '  ##', '  # ', '##  '],
  '~': ['     ', ' ## #', '#  # ', '     ', '     '],
};

const SLANT_GLYPHS = {
  ' ': ['   ', '   ', '   ', '   ', '   '],
  A: [' ___ ', '/ _ \\', '/ __/', '/ / /', '/_/  '],
  B: [' ___ ', '/ _ )', '/ _  ', '/ _ )', '/___/'],
  C: [' ___ ', '/ __/', '/ /  ', '/ /__', '\\___/'],
  D: [' ___ ', '/ _ \\', '/ // ', '/ // ', '/___/'],
  E: [' ___ ', '/ __/', '/ _/ ', '/ /__', '/___/'],
  F: [' ___ ', '/ __/', '/ _/ ', '/ /  ', '/_/  '],
  G: [' ___ ', '/ __/', '/ (_ ', '/ /_/', '\\___/'],
  H: [' __ __', '/ // /', '/ _  /', '/ // /', '/_//_/'],
  I: [' ___', '/_ /', ' / /', '_/ /', '/__/'],
  J: ['   __', '  / /', ' / / ', '/ /_/', '\\___/'],
  K: [' __ __', '/ //_/', '/ ,<  ', '/ /| |', '/_/|_|'],
  L: [' __  ', '/ /  ', '/ /  ', '/ /__', '/___/'],
  M: [' __  __', '/  |/  ', '/ /|_/ ', '/ / / /', '/_/ /_/'],
  N: [' __  __', '/  |/ /', '/ /|  /', '/ / / /', '/_/ /_/'],
  O: [' ___ ', '/ _ \\', '/ // ', '/ // ', '\\___/'],
  P: [' ___ ', '/ _ \\', '/ __/', '/ /  ', '/_/  '],
  Q: [' ___ ', '/ _ \\', '/ // ', '/ /_\\', '\\__\\\\'],
  R: [' ___  ', '/ _ \\ ', '/ , _/', '/ /| |', '/_/|_|'],
  S: [' ___ ', '/ __/', '\\__ \\', '___/ ', '/___/'],
  T: [' ____', '/_  /', ' / / ', ' / / ', ' /_/ '],
  U: [' __ __', '/ // /', '/ // /', '/ // /', '\\___/ '],
  V: [' __ __', '/ // /', '/ // /', '| |/ /', '|___/ '],
  W: [' __    __', '/ / /\\/ /', '/ // // /', '| |/ |/ /', '|__/|__/ '],
  X: [' __ __', '| |/_/', ' >  < ', '/_/| |', '   |_|'],
  Y: [' __ __', '| // /', '\\   / ', ' / /  ', ' /_/  '],
  Z: [' ____', '/_  /', ' / / ', '/ /__', '/___/'],
  0: [' ___ ', '/ _ \\', '/ // ', '/ // ', '\\___/'],
  1: ['  __', ' / /', ' / /', ' / /', '/_/_'],
  2: [' ___ ', '/_  \\', ' / _/', '/ /__', '/___/'],
  3: [' ___ ', '/_  /', ' /_ <', '__/ /', '/___/'],
  4: [' __ __', '/ // /', '/ // /', '/_  _/', ' /_/  '],
  5: [' ___ ', '/ __/', '/__ \\', '__/ /', '/___/'],
  6: [' ___ ', '/ __/', '/ _ \\', '/ // ', '\\___/'],
  7: [' ____', '/_  /', ' / / ', '/ /  ', '/_/  '],
  8: [' ___ ', '( _ )', '/ _ \\', '/ // ', '\\___/'],
  9: [' ___ ', '/ _ \\', '\\_, /', ' / / ', '/_/  '],
  '!': [' __', '/ /', '/ /', '/_/', '(_)'],
  '"': [' _ _', '////', '    ', '    ', '    '],
  '#': ['  _  _', '_/_/_/', ' / /  ', '_/_/_/', ' / /  '],
  $: ['  __ ', ' /__/', '/__ \\', '__/ /', ' /_/ '],
  '%': [' _  /', '(_)/ ', '  /  ', ' / _ ', '/ (_)'],
  '&': [' __  ', '/ _\\ ', '/ _ \\', '/ //\\', '\\__/\\'],
  '\'': [' _', '//', '  ', '  ', '  '],
  '(': ['  _', ' / ', '/  ', '\\  ', ' \\_'],
  ')': ['_  ', ' \\ ', '  \\', '  /', '_/ '],
  '*': ['     ', '\\ | /', '- * -', '/ | \\', '     '],
  '+': ['    ', '  / ', '--- ', ' /  ', '    '],
  ',': ['  ', '  ', '  ', ' _', '//'],
  '-': ['    ', '    ', '___ ', '    ', '    '],
  '.': ['  ', '  ', '  ', '  ', '()'],
  '/': ['    /', '   / ', '  /  ', ' /   ', '/    '],
  ':': ['  ', '()', '  ', '()', '  '],
  ';': ['  ', '()', '  ', ' _', '//'],
  '<': ['   /', '  / ', ' <  ', '  \\ ', '   \\'],
  '=': ['    ', '___ ', '    ', '___ ', '    '],
  '>': ['\\   ', ' \\  ', '  > ', ' /  ', '/   '],
  '?': [' ___ ', '/_  \\', ' / _/', ' /_/ ', ' (_) '],
  '@': [' ___ ', '/ _ \\', '/ // ', '/ /__', '\\___/'],
  '[': [' __', '/ /', '/ /', '/ /', '/_/'],
  '\\': ['\\    ', ' \\   ', '  \\  ', '   \\ ', '    \\'],
  ']': ['__ ', '/ /', '/ /', '/ /', '/_/'],
  '^': [' /\\ ', '/  \\', '    ', '    ', '    '],
  _: ['     ', '     ', '     ', '     ', '_____'],
  '`': ['_ ', '\\\\', '  ', '  ', '  '],
  '{': ['  __', ' /  ', '<   ', ' /  ', ' \\__'],
  '|': ['/', '/', '/', '/', '/'],
  '}': ['__  ', '  \\ ', '   >', '  / ', '__/ '],
  '~': ['     ', ' /\\/\\', '/    ', '     ', '     '],
};

const BOX_CHARSET = {
  single: { tl: '┌', t: '─', tr: '┐', l: '│', r: '│', bl: '└', b: '─', br: '┘' },
  double: { tl: '╔', t: '═', tr: '╗', l: '║', r: '║', bl: '╚', b: '═', br: '╝' },
  rounded: { tl: '╭', t: '─', tr: '╮', l: '│', r: '│', bl: '╰', b: '─', br: '╯' },
  heavy: { tl: '┏', t: '━', tr: '┓', l: '┃', r: '┃', bl: '┗', b: '━', br: '┛' },
  ascii: { tl: '+', t: '-', tr: '+', l: '|', r: '|', bl: '+', b: '-', br: '+' },
};

const runeLen = (s) => Array.from(s).length;
const trimRightSpaces = (s) => s.replace(/ +$/, '');

function mapBannerChar(ch) {
  const cp = ch.codePointAt(0);
  if (cp >= 97 && cp <= 122) return String.fromCharCode(cp - 32);
  if (cp >= 0x20 && cp <= 0x7e) return ch;
  return '';
}

function renderStandardLine(glyphs) {
  const rows = ['', '', '', '', ''];
  for (let i = 0; i < glyphs.length; i++) {
    const g = STANDARD_GLYPHS[glyphs[i]];
    for (let r = 0; r < 5; r++) {
      if (i > 0) rows[r] += ' ';
      rows[r] += g[r];
    }
  }
  return rows.map(trimRightSpaces);
}

function renderSlantLine(glyphs) {
  const rows = Array.from({ length: 5 }, (_, r) => ' '.repeat(4 - r));
  for (let i = 0; i < glyphs.length; i++) {
    const g = SLANT_GLYPHS[glyphs[i]];
    for (let r = 0; r < 5; r++) {
      if (i > 0) rows[r] += ' ';
      rows[r] += g[r];
    }
  }
  return rows.map(trimRightSpaces);
}

function renderDoubleLine(glyphs) {
  const grid = [[], [], [], [], []];
  for (let i = 0; i < glyphs.length; i++) {
    const g = STANDARD_GLYPHS[glyphs[i]];
    if (i > 0) {
      for (let r = 0; r < 5; r++) grid[r].push(false, false);
    }
    for (let r = 0; r < 5; r++) {
      for (let c = 0; c < g[r].length; c++) grid[r].push(g[r][c] === '#');
    }
  }
  const width = grid[0].length;
  const lit = (r, c) => r >= 0 && r < 5 && c >= 0 && c < width && grid[r][c];
  const out = [];
  for (let r = 0; r < 6; r++) {
    let row = '';
    for (let c = 0; c < width + 1; c++) {
      if (lit(r, c)) {
        row += '█';
        continue;
      }
      const left = lit(r, c - 1);
      const up = lit(r - 1, c);
      const upLeft = lit(r - 1, c - 1);
      if (left && up) row += '╔';
      else if (left && !upLeft) row += '╗';
      else if (left && upLeft) row += '║';
      else if (up && !upLeft) row += '╚';
      else if (up && upLeft) row += '═';
      else if (upLeft) row += '╝';
      else row += ' ';
    }
    out.push(trimRightSpaces(row));
  }
  return out;
}

function wrapComment(text, style) {
  const lines = text.split('\n');
  if (style === 'none') return text;
  if (style === 'slash') return lines.map((l) => (l === '' ? '//' : '// ' + l)).join('\n');
  if (style === 'hash') return lines.map((l) => (l === '' ? '#' : '# ' + l)).join('\n');
  if (style === 'block') {
    const out = ['/*'];
    for (const l of lines) {
      const safe = l.replaceAll('*/', '* /');
      out.push(safe === '' ? ' *' : ' * ' + safe);
    }
    out.push(' */');
    return out.join('\n');
  }
  return text;
}

export function renderBanner(text, opts = {}) {
  const font = opts.font || 'standard';
  const comment = opts.comment || 'none';
  if (font !== 'standard' && font !== 'slant' && font !== 'double') {
    throw new Error(`unknown banner font "${font}"`);
  }
  if (comment !== 'none' && comment !== 'slash' && comment !== 'hash' && comment !== 'block') {
    throw new Error(`unknown comment style "${comment}"`);
  }

  const normalized = String(text ?? '').replaceAll('\r\n', '\n').replaceAll('\r', '\n');
  if (normalized.trim() === '') throw new Error('enter some text to render a banner');
  if (runeLen(normalized) > LIMITS.maxBannerLen) {
    throw new Error(`banner text exceeds the ${LIMITS.maxBannerLen} character limit`);
  }

  const replaced = [];
  const seen = new Set();
  const blocks = [];

  for (const line of normalized.split('\n')) {
    const expanded = line.replaceAll('\t', '  ');
    if (expanded.trim() === '') {
      if (blocks.length > 0) blocks.push('');
      continue;
    }
    const glyphs = [];
    for (const ch of expanded) {
      let mapped = mapBannerChar(ch);
      if (mapped === '') {
        if (!seen.has(ch)) {
          seen.add(ch);
          replaced.push(ch);
        }
        mapped = '?';
      }
      glyphs.push(mapped);
    }
    let blockLines;
    if (font === 'standard') blockLines = renderStandardLine(glyphs);
    else if (font === 'slant') blockLines = renderSlantLine(glyphs);
    else blockLines = renderDoubleLine(glyphs);
    blocks.push(blockLines.join('\n'));
  }

  while (blocks.length > 0 && blocks[blocks.length - 1] === '') blocks.pop();
  if (blocks.length === 0) throw new Error('enter some text to render a banner');

  const raw = blocks.join('\n\n');
  const wrapped = wrapComment(raw, comment);
  const outLines = wrapped.split('\n');
  let maxW = 0;
  for (const l of outLines) {
    const w = runeLen(l);
    if (w > maxW) maxW = w;
  }

  let warning = '';
  if (replaced.length > 0) {
    const noun = replaced.length > 1 ? 'characters' : 'character';
    warning = `Replaced ${replaced.length} unsupported non-ASCII ${noun} with "?" (${replaced.join(', ')}).`;
  }

  return {
    output: wrapped,
    lines: outLines.length,
    width: maxW,
    replaced: replaced.length ? replaced : null,
    warning,
  };
}

export function renderBox(text, opts = {}) {
  const style = opts.style || 'single';
  const align = opts.align || 'left';
  const padding = opts.padding ?? 0;
  const vPadding = opts.vPadding ?? 0;
  const chars = BOX_CHARSET[style];
  if (!chars) throw new Error(`unknown box style "${style}"`);
  if (align !== 'left' && align !== 'center' && align !== 'right') {
    throw new Error(`unknown alignment "${align}"`);
  }
  if (!Number.isInteger(padding) || padding < LIMITS.minPadding || padding > LIMITS.maxPadding) {
    throw new Error(`horizontal padding must be between ${LIMITS.minPadding} and ${LIMITS.maxPadding}`);
  }
  if (!Number.isInteger(vPadding) || vPadding < 0 || vPadding > LIMITS.maxVPadding) {
    throw new Error(`vertical padding must be between 0 and ${LIMITS.maxVPadding}`);
  }

  const normalized = String(text ?? '').replaceAll('\r\n', '\n').replaceAll('\r', '\n');
  if (normalized.trim() === '') throw new Error('enter text to wrap in a box');

  const rawLines = normalized.split('\n');
  if (rawLines.length > LIMITS.maxBoxLines) {
    throw new Error(`box input exceeds the ${LIMITS.maxBoxLines} line limit`);
  }

  let maxContent = 0;
  const contentLines = rawLines.map((line) => {
    const expanded = line.replaceAll('\t', '  ');
    const w = runeLen(expanded);
    if (w > maxContent) maxContent = w;
    return expanded;
  });

  let innerWidth = maxContent + 2 * padding;
  const title = String(opts.title ?? '').replaceAll('\r', ' ').replaceAll('\n', ' ').trim();
  if (title !== '') {
    const minForTitle = runeLen(title) + 4;
    if (innerWidth < minForTitle) innerWidth = minForTitle;
  }

  let topBorder;
  if (title === '') {
    topBorder = chars.tl + chars.t.repeat(innerWidth) + chars.tr;
  } else {
    const rest = innerWidth - runeLen(title) - 3;
    topBorder = `${chars.tl}${chars.t} ${title} ${chars.t.repeat(rest)}${chars.tr}`;
  }
  const bottomBorder = chars.bl + chars.b.repeat(innerWidth) + chars.br;
  const emptyRow = chars.l + ' '.repeat(innerWidth) + chars.r;

  const outLines = [topBorder];
  for (let i = 0; i < vPadding; i++) outLines.push(emptyRow);

  const usableWidth = innerWidth - 2 * padding;
  const padSide = ' '.repeat(padding);
  for (const line of contentLines) {
    const gap = usableWidth - runeLen(line);
    let aligned;
    if (align === 'center') {
      const leftGap = Math.floor(gap / 2);
      const rightGap = gap - leftGap;
      aligned = ' '.repeat(leftGap) + line + ' '.repeat(rightGap);
    } else if (align === 'right') {
      aligned = ' '.repeat(gap) + line;
    } else {
      aligned = line + ' '.repeat(gap);
    }
    outLines.push(`${chars.l}${padSide}${aligned}${padSide}${chars.r}`);
  }

  for (let i = 0; i < vPadding; i++) outLines.push(emptyRow);
  outLines.push(bottomBorder);

  return {
    output: outLines.join('\n'),
    lines: outLines.length,
    width: innerWidth + 2,
  };
}

function measureIndent(line) {
  let cols = 0;
  for (const ch of line) {
    if (ch === ' ') cols += 1;
    else if (ch === '\t') cols += 2;
    else break;
  }
  return cols;
}

export function renderTree(text, opts = {}) {
  const style = opts.style || 'unicode';
  let branchMid;
  let branchLast;
  let pipeVert;
  const pipeEmpty = '    ';
  if (style === 'unicode') {
    branchMid = '├── ';
    branchLast = '└── ';
    pipeVert = '│   ';
  } else if (style === 'ascii') {
    branchMid = '|-- ';
    branchLast = '\\-- ';
    pipeVert = '|   ';
  } else {
    throw new Error(`unknown tree style "${style}"`);
  }

  const normalized = String(text ?? '').replaceAll('\r\n', '\n').replaceAll('\r', '\n');
  const items = [];
  for (const raw of normalized.split('\n')) {
    if (raw.trim() === '') continue;
    items.push({ indent: measureIndent(raw), label: raw.trim() });
  }
  if (items.length === 0) throw new Error('enter indented lines to build a directory tree');
  if (items.length > LIMITS.maxTreeLines) {
    throw new Error(`tree input exceeds the ${LIMITS.maxTreeLines} line limit`);
  }

  const roots = [];
  const stack = [];
  let warning = '';
  let maxDepth = 1;

  for (const it of items) {
    const node = { label: it.label, children: [] };
    while (stack.length > 0 && it.indent <= stack[stack.length - 1].indent) stack.pop();
    if (stack.length === 0) {
      if (it.indent > 0 && roots.length === 0 && warning === '') {
        warning = 'First line was indented; treated as root level.';
      }
      roots.push(node);
    } else {
      stack[stack.length - 1].node.children.push(node);
    }
    stack.push({ indent: it.indent, node });
    if (stack.length > maxDepth) maxDepth = stack.length;
  }

  const lines = [];
  const walk = (nodes, prefix, isRoot) => {
    for (let i = 0; i < nodes.length; i++) {
      const n = nodes[i];
      const last = i === nodes.length - 1;
      if (isRoot && roots.length === 1) {
        lines.push(n.label);
        walk(n.children, '', false);
        continue;
      }
      if (last) {
        lines.push(prefix + branchLast + n.label);
        walk(n.children, prefix + pipeEmpty, false);
      } else {
        lines.push(prefix + branchMid + n.label);
        walk(n.children, prefix + pipeVert, false);
      }
    }
  };
  walk(roots, '', true);

  return {
    output: lines.join('\n'),
    nodes: items.length,
    depth: maxDepth,
    warning,
  };
}

// --- Browser UI wiring -------------------------------------------------------

const SAMPLE_BANNER = 'LIBRE\n2027!';
const SAMPLE_BOX = 'LibreUtils v0.6.0\nOffline, local-first tools\nZero external requests';
const SAMPLE_TREE = [
  'libreutils/',
  '  cmd/',
  '    build/',
  '      main.go',
  '  pkg/',
  '    tools/',
  '      asciiart/',
  '      mdtable/',
  '      loremgen/',
  '  README.md',
].join('\n');

export function init(lu) {
  const { $, $$ } = lu;

  lu.bindTabs($('.tab-group'));

  // Banner tab
  const bannerInput = $('#aa-banner-input');
  const fontSelect = $('#aa-font');
  const commentSelect = $('#aa-comment');
  const bannerOutput = $('#aa-banner-output');
  const bannerMeta = $('#aa-banner-meta');
  const bannerStatus = $('#aa-banner-status');

  const updateBanner = () => {
    try {
      const res = renderBanner(bannerInput.value, {
        font: fontSelect.value,
        comment: commentSelect.value,
      });
      bannerOutput.textContent = res.output;
      bannerMeta.textContent = `${res.lines} lines · ${res.width} cols`;
      if (res.warning) {
        lu.setStatus(bannerStatus, res.warning, 'warn');
      } else {
        lu.setStatus(bannerStatus, '', 'info');
      }
    } catch (err) {
      bannerOutput.textContent = '';
      bannerMeta.textContent = '–';
      lu.setStatus(bannerStatus, lu.errorText(err), 'error');
    }
  };

  bannerInput.addEventListener('input', updateBanner);
  fontSelect.addEventListener('change', updateBanner);
  commentSelect.addEventListener('change', updateBanner);
  $('#aa-banner-sample').addEventListener('click', () => {
    bannerInput.value = SAMPLE_BANNER;
    updateBanner();
  });
  $('#aa-banner-clear').addEventListener('click', () => {
    bannerInput.value = '';
    updateBanner();
    bannerInput.focus();
  });
  $('#aa-banner-download').addEventListener('click', () => {
    if (!bannerOutput.textContent) {
      lu.setStatus(bannerStatus, 'Nothing to download yet.', 'error');
      return;
    }
    lu.triggerDownload('ascii-banner.txt', bannerOutput.textContent + '\n', 'text/plain;charset=utf-8');
  });

  // Box Drawing & Tree tab
  let subMode = 'box';
  const modeButtons = $$('[data-aa-mode]');
  const boxInput = $('#aa-box-input');
  const boxInputLabel = $('#aa-box-input-label');
  const boxOutput = $('#aa-box-output');
  const boxMeta = $('#aa-box-meta');
  const boxStatus = $('#aa-box-status');
  const boxSettings = $('#aa-box-settings');
  const treeSettings = $('#aa-tree-settings');
  const boxStyle = $('#aa-box-style');
  const boxAlign = $('#aa-box-align');
  const boxTitle = $('#aa-box-title');
  const boxPad = $('#aa-box-pad');
  const boxVPad = $('#aa-box-vpad');
  const treeStyle = $('#aa-tree-style');

  const savedInputs = { box: SAMPLE_BOX, tree: SAMPLE_TREE };

  const updateBoxTree = () => {
    try {
      if (subMode === 'box') {
        const padVal = Number.parseInt(boxPad.value, 10);
        const vPadVal = Number.parseInt(boxVPad.value, 10);
        const res = renderBox(boxInput.value, {
          style: boxStyle.value,
          align: boxAlign.value,
          title: boxTitle.value,
          padding: Number.isNaN(padVal) ? -1 : padVal,
          vPadding: Number.isNaN(vPadVal) ? -1 : vPadVal,
        });
        boxOutput.textContent = res.output;
        boxMeta.textContent = `${res.lines} lines · ${res.width} cols`;
        lu.setStatus(boxStatus, '', 'info');
      } else {
        const res = renderTree(boxInput.value, { style: treeStyle.value });
        boxOutput.textContent = res.output;
        boxMeta.textContent = `${res.nodes} nodes · depth ${res.depth}`;
        if (res.warning) lu.setStatus(boxStatus, res.warning, 'warn');
        else lu.setStatus(boxStatus, '', 'info');
      }
    } catch (err) {
      boxOutput.textContent = '';
      boxMeta.textContent = '–';
      lu.setStatus(boxStatus, lu.errorText(err), 'error');
    }
  };

  const setSubMode = (next) => {
    if (next === subMode) return;
    savedInputs[subMode] = boxInput.value;
    subMode = next;
    for (const btn of modeButtons) {
      btn.setAttribute('aria-pressed', String(btn.dataset.aaMode === subMode));
    }
    boxSettings.hidden = subMode !== 'box';
    treeSettings.hidden = subMode !== 'tree';
    boxInputLabel.textContent = subMode === 'box' ? 'Text to frame' : 'Indented outline';
    boxInput.value = savedInputs[subMode];
    updateBoxTree();
  };

  $('#aa-mode-box').addEventListener('click', () => setSubMode('box'));
  $('#aa-mode-tree').addEventListener('click', () => setSubMode('tree'));

  boxInput.addEventListener('input', updateBoxTree);
  boxStyle.addEventListener('change', updateBoxTree);
  boxAlign.addEventListener('change', updateBoxTree);
  boxTitle.addEventListener('input', updateBoxTree);
  boxPad.addEventListener('input', updateBoxTree);
  boxVPad.addEventListener('input', updateBoxTree);
  treeStyle.addEventListener('change', updateBoxTree);

  $('#aa-box-sample').addEventListener('click', () => {
    boxInput.value = subMode === 'box' ? SAMPLE_BOX : SAMPLE_TREE;
    updateBoxTree();
  });
  $('#aa-box-clear').addEventListener('click', () => {
    boxInput.value = '';
    updateBoxTree();
    boxInput.focus();
  });
  $('#aa-box-download').addEventListener('click', () => {
    if (!boxOutput.textContent) {
      lu.setStatus(boxStatus, 'Nothing to download yet.', 'error');
      return;
    }
    const name = subMode === 'box' ? 'ascii-box.txt' : 'directory-tree.txt';
    lu.triggerDownload(name, boxOutput.textContent + '\n', 'text/plain;charset=utf-8');
  });

  updateBanner();
  updateBoxTree();
}

export const mcp = {
  banner: ({ text, font = '', comment = '' } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    return renderBanner(text, { font, comment });
  },
  box: ({ text = '', style = '', padding = 0, v_padding = 0, align = '', title = '' } = {}) =>
    renderBox(String(text), { style, padding: Number(padding) || 0, vPadding: Number(v_padding) || 0, align, title }),
  tree: ({ text, style = '' } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    return renderTree(text, { style });
  },
};
