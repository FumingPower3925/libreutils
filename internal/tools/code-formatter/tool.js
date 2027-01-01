// JavaScript / CSS / HTML Minifier & Beautifier: mirrors pkg/tools/codefmt.

export const MAX_INPUT_BYTES = 1 << 20;
// How deeply template literals may nest inside the ${...} of one another.
export const MAX_TEMPLATE_DEPTH = 64;

export const SAMPLES = {
  html: `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>Demo</title><style>.card{width:calc(100% - 2rem);padding:1rem;}</style></head><body><!-- hero --><main class="card"><h1>Hello</h1><p>Keep <strong>inline</strong> spacing.</p><pre>  line 1\n    line 2  </pre></main><script>const msg=\`hi \${1 + 2}\`;const re=/[a-z]+\\/test/gi;console.log(msg,re);</script></body></html>`,
  css: `/* Layout grid */\n.layout { display: grid; width: calc(100% - 2rem); gap: calc(0.5rem + 4px); background: url(https://example.invalid/bg.svg); }\n@media (min-width: 48rem) { .layout { grid-template-columns: 1fr 2fr; } .layout a:hover { text-decoration: underline; } }`,
  js: `// Filter items safely\nexport function filterItems(items, query) {\n  const pattern = /^[a-z0-9_/-]+$/i;\n  /* ignore blanks */\n  return items.filter((item) => {\n    const label = \`\${item.id}: \${item.name}\`;\n    return pattern.test(item.slug) && label.toLowerCase().includes(query.toLowerCase());\n  });\n}`,
};

export class CodeSyntaxError extends Error {
  constructor(detail, offset = 0, line = 0, column = 0) {
    super(line > 0 && column > 0 ? `${detail} (line ${line}, column ${column})` : detail);
    this.name = 'CodeSyntaxError';
    this.detail = detail;
    this.offset = offset;
    this.line = line;
    this.column = column;
  }
}

const encoder = new TextEncoder();
const utf8Len = (s) => encoder.encode(s).length;

function isSpace(c) {
  return c === 32 || c === 9 || c === 10 || c === 13 || c === 12;
}

function isAlpha(c) {
  return (c >= 97 && c <= 122) || (c >= 65 && c <= 90);
}

function isDigit(c) {
  return c >= 48 && c <= 57;
}

function lineColAt(s, offset) {
  let line = 1;
  let col = 1;
  for (let i = 0; i < offset && i < s.length; i++) {
    if (s.charCodeAt(i) === 10) {
      line++;
      col = 1;
    } else {
      col++;
    }
  }
  return [line, col];
}

// --- CSS Engine --------------------------------------------------------------

const CSS_COMMENT = 0;
const CSS_STRING = 1;
const CSS_URL = 2;
const CSS_AT_RULE = 3;
const CSS_WORD = 4;
const CSS_PUNCT = 6;
const CSS_OP = 7;
const CSS_SPACE = 8;

const CSS_DELIMS = new Set(['{', '}', '(', ')', '[', ']', ':', ';', ',', '"', "'", '/', '*', '+', '>', '~', '=']);
const MATH_FUNCS = new Set(['calc', 'min', 'max', 'clamp']);

function lexCSS(input) {
  const tokens = [];
  const n = input.length;
  let i = 0;
  let line = 1;
  let col = 1;

  const advance = (count) => {
    for (let k = 0; k < count; k++) {
      if (input.charCodeAt(i) === 10) {
        line++;
        col = 1;
      } else {
        col++;
      }
      i++;
    }
  };

  while (i < n) {
    const c = input.charCodeAt(i);
    const startOff = i;
    const startLine = line;
    const startCol = col;

    if (isSpace(c)) {
      while (i < n && isSpace(input.charCodeAt(i))) advance(1);
      tokens.push({ kind: CSS_SPACE, raw: ' ', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    if (c === 47 && i + 1 < n && input.charCodeAt(i + 1) === 42) {
      advance(2);
      let closed = false;
      while (i < n) {
        if (input.charCodeAt(i) === 42 && i + 1 < n && input.charCodeAt(i + 1) === 47) {
          advance(2);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) throw new CodeSyntaxError('unclosed CSS comment', startOff, startLine, startCol);
      tokens.push({ kind: CSS_COMMENT, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol });
      continue;
    }

    if (c === 34 || c === 39) {
      const q = c;
      advance(1);
      let closed = false;
      while (i < n) {
        if (input.charCodeAt(i) === 92 && i + 1 < n) {
          advance(2);
          continue;
        }
        if (input.charCodeAt(i) === q) {
          advance(1);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) throw new CodeSyntaxError('unclosed CSS string', startOff, startLine, startCol);
      tokens.push({ kind: CSS_STRING, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol });
      continue;
    }

    if ((c === 117 || c === 85) && i + 4 <= n && input.slice(i, i + 4).toLowerCase() === 'url(') {
      advance(4);
      while (i < n && isSpace(input.charCodeAt(i))) advance(1);
      if (i < n && (input.charCodeAt(i) === 34 || input.charCodeAt(i) === 39)) {
        const q = input.charCodeAt(i);
        advance(1);
        let closedQ = false;
        while (i < n) {
          if (input.charCodeAt(i) === 92 && i + 1 < n) {
            advance(2);
            continue;
          }
          if (input.charCodeAt(i) === q) {
            advance(1);
            closedQ = true;
            break;
          }
          advance(1);
        }
        if (!closedQ) throw new CodeSyntaxError('unclosed string inside url()', startOff, startLine, startCol);
        while (i < n && isSpace(input.charCodeAt(i))) advance(1);
        if (i >= n || input.charCodeAt(i) !== 41) throw new CodeSyntaxError('unclosed url()', startOff, startLine, startCol);
        advance(1);
      } else {
        let closed = false;
        while (i < n) {
          if (input.charCodeAt(i) === 92 && i + 1 < n) {
            advance(2);
            continue;
          }
          if (input.charCodeAt(i) === 41) {
            advance(1);
            closed = true;
            break;
          }
          advance(1);
        }
        if (!closed) throw new CodeSyntaxError('unclosed url()', startOff, startLine, startCol);
      }
      tokens.push({ kind: CSS_URL, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol });
      continue;
    }

    if (c === 64 && i + 1 < n && (isAlpha(input.charCodeAt(i + 1)) || input.charCodeAt(i + 1) === 45 || input.charCodeAt(i + 1) === 95)) {
      advance(1);
      while (i < n && (isAlpha(input.charCodeAt(i)) || isDigit(input.charCodeAt(i)) || input.charCodeAt(i) === 45 || input.charCodeAt(i) === 95)) {
        advance(1);
      }
      tokens.push({ kind: CSS_AT_RULE, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol });
      continue;
    }

    const ch = input[i];
    if (ch === '{' || ch === '}' || ch === '(' || ch === ')' || ch === '[' || ch === ']' || ch === ':' || ch === ';' || ch === ',') {
      advance(1);
      tokens.push({ kind: CSS_PUNCT, raw: ch, offset: startOff, line: startLine, col: startCol });
      continue;
    }

    if (ch === '+' || ch === '*' || ch === '/' || ch === '>' || ch === '~' || ch === '=' || ch === '!' || ch === '|' || ch === '^' || ch === '$') {
      advance(1);
      tokens.push({ kind: CSS_OP, raw: ch, offset: startOff, line: startLine, col: startCol });
      continue;
    }

    if (ch === '-') {
      if (i + 1 < n) {
        const nc = input.charCodeAt(i + 1);
        if (nc === 45 || isAlpha(nc) || isDigit(nc) || nc === 46) {
          advance(1);
          while (i < n && !isSpace(input.charCodeAt(i)) && !CSS_DELIMS.has(input[i])) advance(1);
          tokens.push({ kind: CSS_WORD, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol });
          continue;
        }
      }
      advance(1);
      tokens.push({ kind: CSS_OP, raw: '-', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    advance(1);
    while (i < n && !isSpace(input.charCodeAt(i)) && !CSS_DELIMS.has(input[i])) {
      if (input.charCodeAt(i) === 92 && i + 1 < n) {
        advance(2);
        continue;
      }
      advance(1);
    }
    tokens.push({ kind: CSS_WORD, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol });
  }
  return tokens;
}

function validateCSSBalance(tokens) {
  const stack = [];
  const match = { ')': '(', '}': '{', ']': '[' };
  for (const tok of tokens) {
    if (tok.kind !== CSS_PUNCT) continue;
    if (tok.raw === '{' || tok.raw === '(' || tok.raw === '[') {
      stack.push(tok);
    } else if (tok.raw === '}' || tok.raw === ')' || tok.raw === ']') {
      if (stack.length === 0 || stack[stack.length - 1].raw !== match[tok.raw]) {
        throw new CodeSyntaxError(`unexpected '${tok.raw}' in CSS`, tok.offset, tok.line, tok.col);
      }
      stack.pop();
    }
  }
  if (stack.length > 0) {
    const open = stack[stack.length - 1];
    throw new CodeSyntaxError(`unclosed '${open.raw}' in CSS`, open.offset, open.line, open.col);
  }
}

// For every token position: does a '{' come before the next ';' or '}' at
// parenthesis depth 0 when reading on from that token? One backward pass fills
// the whole table, so each lookup is O(1) instead of a scan to the end of the
// rule (which made selector-heavy CSS quadratic).
function cssBlockStarts(tokens) {
  const n = tokens.length;
  const closeOf = new Int32Array(n).fill(-1);
  const open = [];
  for (let k = 0; k < n; k++) {
    const t = tokens[k];
    if (t.kind !== CSS_PUNCT) continue;
    if (t.raw === '(') open.push(k);
    else if (t.raw === ')' && open.length > 0) closeOf[open.pop()] = k;
  }
  const res = new Uint8Array(n + 1);
  for (let k = n - 1; k >= 0; k--) {
    const t = tokens[k];
    res[k] = res[k + 1];
    if (t.kind !== CSS_PUNCT) continue;
    if (t.raw === '(') {
      // Everything up to the matching ')' is inside parentheses; an unmatched
      // '(' swallows the rest of the input.
      res[k] = closeOf[k] >= 0 ? res[closeOf[k] + 1] : 0;
    } else if (t.raw === '{') res[k] = 1;
    else if (t.raw === ';' || t.raw === '}') res[k] = 0;
  }
  return (idx) => idx >= 0 && idx < n + 1 && res[idx] === 1;
}

function minifyCSS(tokens) {
  const clean = [];
  for (const t of tokens) {
    if (t.kind === CSS_COMMENT) continue;
    if (t.kind === CSS_SPACE && clean.length > 0 && clean[clean.length - 1].kind === CSS_SPACE) continue;
    clean.push(t);
  }
  while (clean.length > 0 && clean[0].kind === CSS_SPACE) clean.shift();
  while (clean.length > 0 && clean[clean.length - 1].kind === CSS_SPACE) clean.pop();

  let out = '';
  const mathStack = [];
  const inMath = () => mathStack.some(Boolean);
  const n = clean.length;
  const blockStart = cssBlockStarts(clean);

  for (let i = 0; i < n; i++) {
    const t = clean[i];
    if (t.kind === CSS_PUNCT && t.raw === '(') {
      mathStack.push(i > 0 && clean[i - 1].kind === CSS_WORD && MATH_FUNCS.has(clean[i - 1].raw.toLowerCase()));
      out += '(';
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === ')') {
      if (mathStack.length > 0) mathStack.pop();
      out += ')';
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === ';') {
      let next = i + 1;
      while (next < n && clean[next].kind === CSS_SPACE) next++;
      if (next < n && clean[next].kind === CSS_PUNCT && clean[next].raw === '}') continue;
      out += ';';
      continue;
    }
    if (t.kind === CSS_SPACE) {
      if (i === 0 || i + 1 >= n) continue;
      const prev = clean[i - 1];
      const next = clean[i + 1];
      if (
        inMath() &&
        ((prev.kind === CSS_OP && (prev.raw === '+' || prev.raw === '-' || prev.raw === '*' || prev.raw === '/')) ||
          (next.kind === CSS_OP && (next.raw === '+' || next.raw === '-' || next.raw === '*' || next.raw === '/')))
      ) {
        out += ' ';
        continue;
      }
      if (prev.kind === CSS_PUNCT && (prev.raw === '{' || prev.raw === '}' || prev.raw === ';' || prev.raw === ',' || prev.raw === ':' || prev.raw === '(' || prev.raw === '[')) continue;
      if (next.kind === CSS_PUNCT && (next.raw === '{' || next.raw === '}' || next.raw === ';' || next.raw === ',' || next.raw === ')' || next.raw === ']')) continue;
      if (
        !inMath() &&
        ((prev.kind === CSS_OP && (prev.raw === '>' || prev.raw === '~' || prev.raw === '+')) ||
          (next.kind === CSS_OP && (next.raw === '>' || next.raw === '~' || next.raw === '+')))
      ) continue;
      if (next.kind === CSS_PUNCT && next.raw === ':' && !blockStart(i + 1)) continue;
      out += ' ';
      continue;
    }
    out += t.raw;
  }
  return out;
}

function beautifyCSS(tokens, indentUnit) {
  const blockStart = cssBlockStarts(tokens);
  let out = '';
  let indent = 0;
  let lineStart = true;
  let inDecl = false;
  const mathStack = [];
  const inMath = () => mathStack.some(Boolean);

  const newline = (level) => {
    out = out.replace(/ +$/, '');
    if (out.length > 0) out += '\n';
    out += indentUnit.repeat(level);
    lineStart = true;
  };

  const n = tokens.length;
  for (let i = 0; i < n; i++) {
    const t = tokens[i];
    if (t.kind === CSS_SPACE) {
      if (lineStart || i + 1 >= n) continue;
      const next = tokens[i + 1];
      if (next.kind === CSS_PUNCT && (next.raw === ';' || next.raw === ',' || next.raw === ')' || next.raw === '}' || next.raw === ']')) continue;
      if (out.length > 0) {
        const last = out[out.length - 1];
        if (last !== ' ' && last !== '(' && last !== '[') out += ' ';
      }
      continue;
    }
    if (t.kind === CSS_COMMENT) {
      if (!lineStart) out += ' ';
      out += t.raw;
      lineStart = false;
      newline(indent);
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === '(') {
      mathStack.push(i > 0 && tokens[i - 1].kind === CSS_WORD && MATH_FUNCS.has(tokens[i - 1].raw.toLowerCase()));
      out += '(';
      lineStart = false;
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === ')') {
      if (mathStack.length > 0) mathStack.pop();
      out += ')';
      lineStart = false;
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === '{') {
      if (!lineStart && out.length > 0 && out[out.length - 1] !== ' ') out += ' ';
      out += '{';
      indent++;
      inDecl = false;
      newline(indent);
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === '}') {
      if (indent > 0) indent--;
      inDecl = false;
      newline(indent);
      out += '}';
      lineStart = false;
      let next = i + 1;
      while (next < n && tokens[next].kind === CSS_SPACE) next++;
      if (next < n) {
        if (tokens[next].kind === CSS_PUNCT && tokens[next].raw === '}') {
          // outer closing brace next
        } else if (indent === 0) {
          out += '\n\n';
          lineStart = true;
        } else {
          newline(indent);
        }
      }
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === ';') {
      out += ';';
      inDecl = false;
      let next = i + 1;
      while (next < n && tokens[next].kind === CSS_SPACE) next++;
      if (next < n && !(tokens[next].kind === CSS_PUNCT && tokens[next].raw === '}')) newline(indent);
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === ':') {
      out += ':';
      lineStart = false;
      if (mathStack.length > 0 || (indent > 0 && !blockStart(i + 1))) {
        inDecl = true;
        out += ' ';
      }
      continue;
    }
    if (t.kind === CSS_PUNCT && t.raw === ',') {
      out += ',';
      lineStart = false;
      if (inDecl || mathStack.length > 0) out += ' ';
      else if (blockStart(i + 1)) newline(indent);
      else out += ' ';
      continue;
    }
    if (t.kind === CSS_OP && inMath()) {
      if (out.length > 0) {
        const last = out[out.length - 1];
        if (last !== ' ' && last !== '(') out += ' ';
      }
      out += `${t.raw} `;
      lineStart = false;
      continue;
    }
    out += t.raw;
    lineStart = false;
  }
  return out.replace(/[ \t\n]+$/, '');
}

function processCSS(input, mode, indentUnit) {
  const tokens = lexCSS(input);
  validateCSSBalance(tokens);
  return mode === 'minify' ? minifyCSS(tokens) : beautifyCSS(tokens, indentUnit);
}

// --- JavaScript Engine -------------------------------------------------------

const JS_WORD = 0;
const JS_NUMBER = 1;
const JS_STRING = 2;
const JS_TEMPLATE = 3;
const JS_REGEX = 4;
const JS_LINE_COMMENT = 5;
const JS_BLOCK_COMMENT = 6;
const JS_OP = 7;
const JS_PUNCT = 8;

const JS_REGEX_PREV_KEYWORDS = new Set([
  'return', 'case', 'throw', 'in', 'instanceof', 'typeof', 'void', 'delete',
  'new', 'of', 'await', 'yield', 'do', 'else',
]);

const JS_NON_TERMINATING_KEYWORDS = new Set([
  'const', 'let', 'var', 'function', 'class', 'export', 'default', 'import',
  'from', 'as', 'async', 'await', 'new', 'typeof', 'void', 'delete', 'in',
  'instanceof', 'of', 'case', 'else', 'do', 'try', 'catch', 'finally', 'if',
  'for', 'while', 'switch', 'extends', 'static', 'get', 'set',
]);

const JS_CONTROL_KEYWORDS = new Set(['if', 'for', 'while', 'switch', 'catch', 'with']);

const JS_SPACE_OP_BINARY = new Set([
  '=', '+=', '-=', '*=', '/=', '%=', '==', '!=', '===', '!==', '<', '>',
  '<=', '>=', '&&', '||', '??', '=>', '+', '-', '*', '/', '%', '**',
  '&', '|', '^', '<<', '>>', '>>>', '?',
]);

const JS_MULTI_OPS = [
  '>>>=', '===', '!==', '>>>', '<<=', '>>=', '**=', '&&=', '||=', '??=', '...',
  '=>', '?.', '??', '&&', '||', '==', '!=', '<=', '>=', '++', '--', '**', '<<', '>>',
  '+=', '-=', '*=', '/=', '%=', '&=', '|=', '^=',
];

function canStartRegex(prev) {
  if (!prev) return true;
  if (prev.kind === JS_OP) return prev.raw !== '++' && prev.raw !== '--';
  if (prev.kind === JS_PUNCT) return prev.raw === '(' || prev.raw === '[' || prev.raw === '{' || prev.raw === ',' || prev.raw === ';' || prev.raw === ':';
  if (prev.kind === JS_WORD) return JS_REGEX_PREV_KEYWORDS.has(prev.raw);
  return false;
}

function isJSIdentStart(c) {
  return isAlpha(c) || c === 95 || c === 36 || c >= 0x80;
}

function isJSIdentPart(c) {
  return isJSIdentStart(c) || isDigit(c);
}

function matchJSOp(s, pos) {
  for (const op of JS_MULTI_OPS) {
    if (s.startsWith(op, pos)) return op;
  }
  return s[pos];
}

function lexJS(input) {
  const tokens = [];
  const n = input.length;
  let i = 0;
  let line = 1;
  let col = 1;
  let sawNewline = false;
  let lastSig = null;

  const advance = (count) => {
    for (let k = 0; k < count; k++) {
      if (input.charCodeAt(i) === 10) {
        line++;
        col = 1;
      } else {
        col++;
      }
      i++;
    }
  };

  const scanTemplate = (startOff, startLine, startCol, nest) => {
    if (nest > MAX_TEMPLATE_DEPTH) {
      throw new CodeSyntaxError(`template literals nested deeper than ${MAX_TEMPLATE_DEPTH} levels`, startOff, startLine, startCol);
    }
    advance(1);
    while (i < n) {
      if (input.charCodeAt(i) === 92 && i + 1 < n) {
        advance(2);
        continue;
      }
      if (input.charCodeAt(i) === 96) {
        advance(1);
        return;
      }
      if (input.charCodeAt(i) === 36 && i + 1 < n && input.charCodeAt(i + 1) === 123) {
        advance(2);
        let depth = 1;
        while (i < n && depth > 0) {
          const ch = input.charCodeAt(i);
          if (ch === 92 && i + 1 < n) {
            advance(2);
            continue;
          }
          if (ch === 39 || ch === 34) {
            const q = ch;
            const qOff = i;
            const qLine = line;
            const qCol = col;
            advance(1);
            let closed = false;
            while (i < n) {
              if (input.charCodeAt(i) === 92 && i + 1 < n) {
                advance(2);
                continue;
              }
              if (input.charCodeAt(i) === 10) break;
              if (input.charCodeAt(i) === q) {
                advance(1);
                closed = true;
                break;
              }
              advance(1);
            }
            if (!closed) throw new CodeSyntaxError('unclosed string literal in template expression', qOff, qLine, qCol);
            continue;
          }
          if (ch === 96) {
            scanTemplate(i, line, col, nest + 1);
            continue;
          }
          if (ch === 47 && i + 1 < n && input.charCodeAt(i + 1) === 47) {
            advance(2);
            while (i < n && input.charCodeAt(i) !== 10) advance(1);
            continue;
          }
          if (ch === 47 && i + 1 < n && input.charCodeAt(i + 1) === 42) {
            const cOff = i;
            const cLine = line;
            const cCol = col;
            advance(2);
            let closed = false;
            while (i < n) {
              if (input.charCodeAt(i) === 42 && i + 1 < n && input.charCodeAt(i + 1) === 47) {
                advance(2);
                closed = true;
                break;
              }
              advance(1);
            }
            if (!closed) throw new CodeSyntaxError('unclosed block comment', cOff, cLine, cCol);
            continue;
          }
          if (ch === 123) depth++;
          else if (ch === 125) depth--;
          advance(1);
        }
        if (depth > 0) throw new CodeSyntaxError("unclosed template expression '${'", startOff, startLine, startCol);
        continue;
      }
      advance(1);
    }
    throw new CodeSyntaxError('unclosed template literal', startOff, startLine, startCol);
  };

  while (i < n) {
    const c = input.charCodeAt(i);
    if (isSpace(c)) {
      if (c === 10 || c === 13) sawNewline = true;
      advance(1);
      continue;
    }

    const startOff = i;
    const startLine = line;
    const startCol = col;
    const preNL = sawNewline;
    sawNewline = false;

    if (c === 47 && i + 1 < n && input.charCodeAt(i + 1) === 47) {
      advance(2);
      while (i < n && input.charCodeAt(i) !== 10) advance(1);
      tokens.push({ kind: JS_LINE_COMMENT, raw: input.slice(startOff, i).replace(/\r+$/, ''), offset: startOff, line: startLine, col: startCol, precededByLine: preNL });
      continue;
    }

    if (c === 47 && i + 1 < n && input.charCodeAt(i + 1) === 42) {
      advance(2);
      let closed = false;
      while (i < n) {
        if (input.charCodeAt(i) === 42 && i + 1 < n && input.charCodeAt(i + 1) === 47) {
          advance(2);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) throw new CodeSyntaxError('unclosed JavaScript block comment', startOff, startLine, startCol);
      tokens.push({ kind: JS_BLOCK_COMMENT, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol, precededByLine: preNL });
      continue;
    }

    if (c === 47 && canStartRegex(lastSig)) {
      advance(1);
      let inClass = false;
      let closed = false;
      while (i < n) {
        const ch = input.charCodeAt(i);
        if (ch === 10 || ch === 13) break;
        if (ch === 92 && i + 1 < n && input.charCodeAt(i + 1) !== 10 && input.charCodeAt(i + 1) !== 13) {
          advance(2);
          continue;
        }
        if (ch === 91) {
          inClass = true;
          advance(1);
          continue;
        }
        if (ch === 93) {
          inClass = false;
          advance(1);
          continue;
        }
        if (ch === 47 && !inClass) {
          advance(1);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) throw new CodeSyntaxError('unclosed regular expression literal', startOff, startLine, startCol);
      while (i < n && isAlpha(input.charCodeAt(i))) advance(1);
      const tok = { kind: JS_REGEX, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol, precededByLine: preNL };
      tokens.push(tok);
      lastSig = tok;
      continue;
    }

    if (c === 34 || c === 39) {
      const q = c;
      advance(1);
      let closed = false;
      while (i < n) {
        if (input.charCodeAt(i) === 92 && i + 1 < n) {
          advance(2);
          continue;
        }
        if (input.charCodeAt(i) === 10) break;
        if (input.charCodeAt(i) === q) {
          advance(1);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) throw new CodeSyntaxError('unclosed JavaScript string literal', startOff, startLine, startCol);
      const tok = { kind: JS_STRING, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol, precededByLine: preNL };
      tokens.push(tok);
      lastSig = tok;
      continue;
    }

    if (c === 96) {
      scanTemplate(startOff, startLine, startCol, 0);
      const tok = { kind: JS_TEMPLATE, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol, precededByLine: preNL };
      tokens.push(tok);
      lastSig = tok;
      continue;
    }

    if (isDigit(c) || (c === 46 && i + 1 < n && isDigit(input.charCodeAt(i + 1)))) {
      advance(1);
      while (i < n && (isDigit(input.charCodeAt(i)) || isAlpha(input.charCodeAt(i)) || input.charCodeAt(i) === 95 || input.charCodeAt(i) === 46)) {
        if ((input.charCodeAt(i) === 101 || input.charCodeAt(i) === 69) && i + 1 < n && (input.charCodeAt(i + 1) === 43 || input.charCodeAt(i + 1) === 45)) {
          advance(2);
          continue;
        }
        advance(1);
      }
      const tok = { kind: JS_NUMBER, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol, precededByLine: preNL };
      tokens.push(tok);
      lastSig = tok;
      continue;
    }

    if (isJSIdentStart(c)) {
      advance(1);
      while (i < n && isJSIdentPart(input.charCodeAt(i))) advance(1);
      const tok = { kind: JS_WORD, raw: input.slice(startOff, i), offset: startOff, line: startLine, col: startCol, precededByLine: preNL };
      tokens.push(tok);
      lastSig = tok;
      continue;
    }

    const ch = input[i];
    if (ch === '{' || ch === '}' || ch === '(' || ch === ')' || ch === '[' || ch === ']' || ch === ';' || ch === ',' || ch === ':') {
      advance(1);
      const tok = { kind: JS_PUNCT, raw: ch, offset: startOff, line: startLine, col: startCol, precededByLine: preNL };
      tokens.push(tok);
      lastSig = tok;
      continue;
    }

    const op = matchJSOp(input, i);
    advance(op.length);
    const tok = { kind: op === '.' ? JS_PUNCT : JS_OP, raw: op, offset: startOff, line: startLine, col: startCol, precededByLine: preNL };
    tokens.push(tok);
    lastSig = tok;
  }
  return tokens;
}

function validateJSBalance(tokens) {
  const stack = [];
  const match = { ')': '(', '}': '{', ']': '[' };
  for (const tok of tokens) {
    if (tok.kind !== JS_PUNCT) continue;
    if (tok.raw === '{' || tok.raw === '(' || tok.raw === '[') {
      stack.push(tok);
    } else if (tok.raw === '}' || tok.raw === ')' || tok.raw === ']') {
      if (stack.length === 0 || stack[stack.length - 1].raw !== match[tok.raw]) {
        throw new CodeSyntaxError(`unexpected '${tok.raw}' in JavaScript`, tok.offset, tok.line, tok.col);
      }
      stack.pop();
    }
  }
  if (stack.length > 0) {
    const open = stack[stack.length - 1];
    throw new CodeSyntaxError(`unclosed '${open.raw}' in JavaScript`, open.offset, open.line, open.col);
  }
}

function isJSWordLike(k) {
  return k === JS_WORD || k === JS_NUMBER;
}

function needsJSMinifyNewline(prev, cur) {
  if (!cur.precededByLine) return false;
  if (prev.kind === JS_WORD && (prev.raw === 'return' || prev.raw === 'throw' || prev.raw === 'break' || prev.raw === 'continue' || prev.raw === 'yield')) {
    if (!(cur.kind === JS_PUNCT && (cur.raw === ';' || cur.raw === '}' || cur.raw === ')'))) return true;
  }
  if (
    prev.kind === JS_WORD || prev.kind === JS_NUMBER || prev.kind === JS_STRING || prev.kind === JS_TEMPLATE || prev.kind === JS_REGEX ||
    (prev.kind === JS_PUNCT && (prev.raw === ')' || prev.raw === ']' || prev.raw === '}')) ||
    (prev.kind === JS_OP && (prev.raw === '++' || prev.raw === '--'))
  ) {
    if (cur.kind === JS_WORD && cur.raw !== 'else' && cur.raw !== 'catch' && cur.raw !== 'finally' && cur.raw !== 'while' && cur.raw !== 'in' && cur.raw !== 'instanceof' && cur.raw !== 'of') {
      if (prev.kind === JS_WORD && JS_NON_TERMINATING_KEYWORDS.has(prev.raw)) return false;
      return true;
    }
  }
  return false;
}

function needsJSMinifySpace(prev, cur) {
  if (isJSWordLike(prev.kind) && isJSWordLike(cur.kind)) return true;
  if (prev.kind === JS_WORD && (cur.kind === JS_STRING || cur.kind === JS_TEMPLATE || cur.kind === JS_REGEX)) {
    return ['return', 'throw', 'case', 'in', 'of', 'typeof', 'void', 'delete', 'new', 'from', 'import', 'export', 'default'].includes(prev.raw);
  }
  if ((prev.kind === JS_STRING || prev.kind === JS_TEMPLATE || prev.kind === JS_REGEX) && isJSWordLike(cur.kind)) return true;
  if (prev.kind === JS_OP && cur.kind === JS_OP) {
    const a = prev.raw[prev.raw.length - 1];
    const c = cur.raw[0];
    if ((a === '+' && c === '+') || (a === '-' && c === '-') || (a === '/' && (c === '/' || c === '*'))) return true;
  }
  if (prev.kind === JS_OP && prev.raw === '/' && cur.kind === JS_REGEX) return true;
  return false;
}

function minifyJS(tokens) {
  let out = '';
  let prev = null;
  for (const tok of tokens) {
    if (tok.kind === JS_LINE_COMMENT || tok.kind === JS_BLOCK_COMMENT) continue;
    if (prev !== null) {
      if (needsJSMinifyNewline(prev, tok)) out += '\n';
      else if (needsJSMinifySpace(prev, tok)) out += ' ';
    }
    out += tok.raw;
    prev = tok;
  }
  return out;
}

function isUnaryJS(prev, op) {
  if (op !== '+' && op !== '-' && op !== '!' && op !== '~') return false;
  if (!prev) return true;
  if (prev.kind === JS_OP && prev.raw !== '++' && prev.raw !== '--') return true;
  if (prev.kind === JS_PUNCT && prev.raw !== ')' && prev.raw !== ']' && prev.raw !== '}') return true;
  if (prev.kind === JS_WORD && (JS_REGEX_PREV_KEYWORDS.has(prev.raw) || JS_NON_TERMINATING_KEYWORDS.has(prev.raw))) return true;
  return false;
}

function beautifyJS(tokens, indentUnit) {
  let out = '';
  let indent = 0;
  let parenDepth = 0;
  let lineStart = true;
  let prev = null;

  const newline = (level) => {
    out = out.replace(/ +$/, '');
    if (out.length > 0) out += '\n';
    out += indentUnit.repeat(level);
    lineStart = true;
  };

  const n = tokens.length;
  for (let i = 0; i < n; i++) {
    const tok = tokens[i];
    if (tok.kind === JS_LINE_COMMENT) {
      if (!lineStart) out += ' ';
      out += tok.raw;
      lineStart = false;
      if (i + 1 < n) newline(indent);
      continue;
    }
    if (tok.kind === JS_BLOCK_COMMENT) {
      if (!lineStart) out += ' ';
      out += tok.raw;
      lineStart = false;
      if (i + 1 < n && tokens[i + 1].precededByLine) newline(indent);
      continue;
    }
    if (tok.kind === JS_PUNCT && tok.raw === '(') {
      if (!lineStart && prev !== null && ((prev.kind === JS_WORD && (JS_CONTROL_KEYWORDS.has(prev.raw) || JS_NON_TERMINATING_KEYWORDS.has(prev.raw))) || (prev.kind === JS_OP && JS_SPACE_OP_BINARY.has(prev.raw)))) {
        out += ' ';
      }
      parenDepth++;
      out += '(';
      lineStart = false;
      prev = tok;
      continue;
    }
    if (tok.kind === JS_PUNCT && tok.raw === ')') {
      if (parenDepth > 0) parenDepth--;
      out += ')';
      lineStart = false;
      prev = tok;
      continue;
    }
    if (tok.kind === JS_PUNCT && tok.raw === '{') {
      if (!lineStart && prev !== null && !(prev.kind === JS_PUNCT && (prev.raw === '(' || prev.raw === '['))) out += ' ';
      out += '{';
      lineStart = false;
      prev = tok;
      if (i + 1 < n && tokens[i + 1].kind === JS_PUNCT && tokens[i + 1].raw === '}') continue;
      indent++;
      newline(indent);
      continue;
    }
    if (tok.kind === JS_PUNCT && tok.raw === '}') {
      if (prev !== null && prev.kind === JS_PUNCT && prev.raw === '{') {
        out += '}';
        lineStart = false;
        prev = tok;
        continue;
      }
      if (indent > 0) indent--;
      newline(indent);
      out += '}';
      lineStart = false;
      prev = tok;
      if (i + 1 < n) {
        const nxt = tokens[i + 1];
        if (nxt.kind === JS_PUNCT && (nxt.raw === ';' || nxt.raw === ',' || nxt.raw === ')' || nxt.raw === ']')) {
          // stay inline
        } else if (nxt.kind === JS_WORD && (nxt.raw === 'else' || nxt.raw === 'catch' || nxt.raw === 'finally' || nxt.raw === 'while')) {
          out += ' ';
        } else {
          newline(indent);
        }
      }
      continue;
    }
    if (tok.kind === JS_PUNCT && tok.raw === ';') {
      out += ';';
      lineStart = false;
      prev = tok;
      if (parenDepth > 0) out += ' ';
      else if (i + 1 < n && !(tokens[i + 1].kind === JS_PUNCT && tokens[i + 1].raw === '}')) newline(indent);
      continue;
    }
    if (tok.kind === JS_PUNCT && tok.raw === ',') {
      out += ', ';
      lineStart = false;
      prev = tok;
      continue;
    }
    if (tok.kind === JS_PUNCT && tok.raw === ':') {
      out += ': ';
      lineStart = false;
      prev = tok;
      continue;
    }
    if (tok.kind === JS_PUNCT && (tok.raw === '.' || tok.raw === '[' || tok.raw === ']')) {
      out += tok.raw;
      lineStart = false;
      prev = tok;
      continue;
    }
    if (tok.kind === JS_OP) {
      if (tok.raw === '++' || tok.raw === '--' || tok.raw === '?.' || tok.raw === '...' || isUnaryJS(prev, tok.raw)) {
        if (!lineStart && prev !== null && prev.kind === JS_WORD && (prev.raw === 'return' || prev.raw === 'throw' || prev.raw === 'case' || prev.raw === 'yield')) {
          out += ' ';
        }
        out += tok.raw;
        lineStart = false;
        prev = tok;
        continue;
      }
      if (JS_SPACE_OP_BINARY.has(tok.raw)) {
        if (!lineStart && out.length > 0 && out[out.length - 1] !== ' ') out += ' ';
        out += `${tok.raw} `;
        lineStart = false;
        prev = tok;
        continue;
      }
    }
    if (!lineStart && prev !== null) {
      const lastCh = out.length > 0 ? out[out.length - 1] : '';
      if (
        lastCh !== ' ' && lastCh !== '(' && lastCh !== '[' && lastCh !== '.' &&
        !(prev.kind === JS_OP && (prev.raw === '!' || prev.raw === '~' || prev.raw === '++' || prev.raw === '--' || prev.raw === '?.' || prev.raw === '...' || isUnaryJS(null, prev.raw)))
      ) {
        if (isJSWordLike(prev.kind) || (prev.kind === JS_PUNCT && prev.raw === ')')) out += ' ';
      }
    }
    out += tok.raw;
    lineStart = false;
    prev = tok;
  }
  return out.replace(/[ \t\n]+$/, '');
}

function processJS(input, mode, indentUnit) {
  const tokens = lexJS(input);
  validateJSBalance(tokens);
  return mode === 'minify' ? minifyJS(tokens) : beautifyJS(tokens, indentUnit);
}

// --- HTML Engine -------------------------------------------------------------

const HTML_DOCTYPE = 0;
const HTML_COMMENT = 1;
const HTML_OPEN_TAG = 2;
const HTML_CLOSE_TAG = 3;
const HTML_SELF_CLOSE_TAG = 4;
const HTML_RAW_ELEMENT = 5;
const HTML_TEXT = 6;

const HTML_VOID_TAGS = new Set([
  'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input',
  'link', 'meta', 'param', 'source', 'track', 'wbr',
]);

const HTML_RAW_TAGS = new Set(['pre', 'textarea', 'script', 'style']);

const HTML_INLINE_TAGS = new Set([
  'a', 'abbr', 'b', 'bdi', 'bdo', 'br', 'cite', 'code', 'data', 'dfn', 'em',
  'i', 'kbd', 'mark', 'q', 's', 'samp', 'small', 'span', 'strong', 'sub',
  'sup', 'time', 'u', 'var', 'wbr',
]);

function normalizeTagSpaces(tag) {
  let out = '';
  let inQuote = '';
  let prevSpace = false;
  for (let i = 0; i < tag.length; i++) {
    const ch = tag[i];
    if (inQuote) {
      out += ch;
      if (ch === inQuote) inQuote = '';
      continue;
    }
    if (ch === '"' || ch === "'") {
      inQuote = ch;
      prevSpace = false;
      out += ch;
      continue;
    }
    if (isSpace(tag.charCodeAt(i))) {
      if (!prevSpace) {
        out += ' ';
        prevSpace = true;
      }
      continue;
    }
    if (ch === '>' && prevSpace && out.endsWith(' ')) {
      out = out.slice(0, -1);
    }
    prevSpace = false;
    out += ch;
  }
  return out;
}

function lexHTML(input) {
  const tokens = [];
  const n = input.length;
  let i = 0;

  while (i < n) {
    if (input[i] !== '<') {
      const start = i;
      while (i < n && input[i] !== '<') i++;
      const [line, col] = lineColAt(input, start);
      tokens.push({ kind: HTML_TEXT, tag: '', raw: input.slice(start, i), offset: start, line, col });
      continue;
    }

    const start = i;
    const [startLine, startCol] = lineColAt(input, start);

    if (input.startsWith('<!--', i)) {
      const end = input.indexOf('-->', i + 4);
      if (end < 0) throw new CodeSyntaxError('unclosed HTML comment', start, startLine, startCol);
      i = end + 3;
      tokens.push({ kind: HTML_COMMENT, tag: '', raw: input.slice(start, i), offset: start, line: startLine, col: startCol });
      continue;
    }

    if (i + 2 < n && input[i + 1] === '!') {
      const end = input.indexOf('>', i);
      if (end < 0) throw new CodeSyntaxError('unclosed HTML declaration', start, startLine, startCol);
      i = end + 1;
      tokens.push({ kind: HTML_DOCTYPE, tag: '', raw: input.slice(start, i), offset: start, line: startLine, col: startCol });
      continue;
    }

    if (i + 1 < n && input[i + 1] === '/') {
      let j = i + 2;
      while (j < n && isSpace(input.charCodeAt(j))) j++;
      const nameStart = j;
      while (j < n && !isSpace(input.charCodeAt(j)) && input[j] !== '>') j++;
      const tagName = input.slice(nameStart, j).toLowerCase();
      while (j < n && isSpace(input.charCodeAt(j))) j++;
      if (j >= n || input[j] !== '>' || !tagName) {
        throw new CodeSyntaxError('malformed or unclosed HTML closing tag', start, startLine, startCol);
      }
      i = j + 1;
      tokens.push({ kind: HTML_CLOSE_TAG, tag: tagName, raw: `</${tagName}>`, offset: start, line: startLine, col: startCol });
      continue;
    }

    let j = i + 1;
    if (j >= n || !isAlpha(input.charCodeAt(j))) {
      throw new CodeSyntaxError("unexpected '<' in HTML", start, startLine, startCol);
    }
    const nameStart = j;
    while (j < n && (isAlpha(input.charCodeAt(j)) || isDigit(input.charCodeAt(j)) || input[j] === '-' || input[j] === ':')) j++;
    const tagName = input.slice(nameStart, j).toLowerCase();
    let closed = false;
    while (j < n) {
      if (input[j] === '"' || input[j] === "'") {
        const q = input[j];
        const qOff = j;
        const [qLine, qCol] = lineColAt(input, qOff);
        j++;
        let qClosed = false;
        while (j < n) {
          if (input[j] === q) {
            j++;
            qClosed = true;
            break;
          }
          j++;
        }
        if (!qClosed) throw new CodeSyntaxError('unclosed HTML attribute quote', qOff, qLine, qCol);
        continue;
      }
      if (input[j] === '>') {
        j++;
        closed = true;
        break;
      }
      j++;
    }
    if (!closed) throw new CodeSyntaxError(`unclosed HTML tag <${tagName}>`, start, startLine, startCol);
    const rawTag = input.slice(start, j);
    i = j;

    if (HTML_RAW_TAGS.has(tagName) && !rawTag.slice(0, -1).trim().endsWith('/')) {
      const closeNeedle = `</${tagName}`;
      const lowerRest = input.slice(i).toLowerCase();
      let found = -1;
      let searchFrom = 0;
      while (true) {
        const idx = lowerRest.indexOf(closeNeedle, searchFrom);
        if (idx < 0) break;
        const after = idx + closeNeedle.length;
        let k = after;
        while (k < lowerRest.length && isSpace(lowerRest.charCodeAt(k))) k++;
        if (k < lowerRest.length && lowerRest[k] === '>') {
          found = idx;
          const inner = input.slice(i, i + found);
          i += k + 1;
          tokens.push({
            kind: HTML_RAW_ELEMENT,
            tag: tagName,
            openTag: normalizeTagSpaces(rawTag),
            inner,
            closeTag: `</${tagName}>`,
            offset: start,
            line: startLine,
            col: startCol,
          });
          break;
        }
        searchFrom = after;
      }
      if (found < 0) throw new CodeSyntaxError(`unclosed <${tagName}> element`, start, startLine, startCol);
      continue;
    }

    const isSelfClose = rawTag.slice(0, -1).trim().endsWith('/') || HTML_VOID_TAGS.has(tagName);
    tokens.push({
      kind: isSelfClose ? HTML_SELF_CLOSE_TAG : HTML_OPEN_TAG,
      tag: tagName,
      raw: normalizeTagSpaces(rawTag),
      offset: start,
      line: startLine,
      col: startCol,
    });
  }
  return tokens;
}

function validateHTMLBalance(tokens) {
  const stack = [];
  for (const tok of tokens) {
    if (tok.kind === HTML_OPEN_TAG) {
      stack.push(tok);
    } else if (tok.kind === HTML_CLOSE_TAG) {
      if (stack.length === 0) {
        throw new CodeSyntaxError(`unexpected closing tag </${tok.tag}>`, tok.offset, tok.line, tok.col);
      }
      const top = stack[stack.length - 1];
      if (top.tag !== tok.tag) {
        throw new CodeSyntaxError(`mismatched closing tag </${tok.tag}>, expected </${top.tag}>`, tok.offset, tok.line, tok.col);
      }
      stack.pop();
    }
  }
  if (stack.length > 0) {
    const open = stack[stack.length - 1];
    throw new CodeSyntaxError(`unclosed HTML tag <${open.tag}>`, open.offset, open.line, open.col);
  }
}

function collapseSpaces(s) {
  let out = '';
  let inSp = false;
  for (let i = 0; i < s.length; i++) {
    if (isSpace(s.charCodeAt(i))) {
      if (!inSp) {
        out += ' ';
        inSp = true;
      }
    } else {
      inSp = false;
      out += s[i];
    }
  }
  return out;
}

function isScriptJS(openTag) {
  const lower = openTag.toLowerCase();
  if (!lower.includes('type=')) return true;
  return lower.includes('javascript') || lower.includes('module') || lower.includes('ecmascript');
}

function minifyHTML(tokens) {
  let out = '';
  for (let i = 0; i < tokens.length; i++) {
    const tok = tokens[i];
    if (tok.kind === HTML_COMMENT) continue;
    if (tok.kind === HTML_DOCTYPE || tok.kind === HTML_OPEN_TAG || tok.kind === HTML_CLOSE_TAG || tok.kind === HTML_SELF_CLOSE_TAG) {
      out += tok.raw;
      continue;
    }
    if (tok.kind === HTML_RAW_ELEMENT) {
      let inner = tok.inner;
      if (tok.tag === 'style' && inner.trim() !== '') inner = processCSS(inner, 'minify', '  ');
      else if (tok.tag === 'script' && inner.trim() !== '' && isScriptJS(tok.openTag)) inner = processJS(inner, 'minify', '  ');
      out += tok.openTag + inner + tok.closeTag;
      continue;
    }
    if (tok.kind === HTML_TEXT) {
      let collapsed = collapseSpaces(tok.raw);
      if (collapsed === ' ') {
        const prevInline = i > 0 && ((tokens[i - 1].kind === HTML_CLOSE_TAG || tokens[i - 1].kind === HTML_OPEN_TAG || tokens[i - 1].kind === HTML_SELF_CLOSE_TAG) && HTML_INLINE_TAGS.has(tokens[i - 1].tag));
        const nextInline = i + 1 < tokens.length && ((tokens[i + 1].kind === HTML_OPEN_TAG || tokens[i + 1].kind === HTML_CLOSE_TAG || tokens[i + 1].kind === HTML_SELF_CLOSE_TAG) && HTML_INLINE_TAGS.has(tokens[i + 1].tag));
        if (prevInline || nextInline) out += ' ';
        continue;
      }
      if (collapsed.startsWith(' ') && (i === 0 || !HTML_INLINE_TAGS.has(tokens[i - 1].tag))) collapsed = collapsed.slice(1);
      if (collapsed.endsWith(' ') && (i + 1 >= tokens.length || !HTML_INLINE_TAGS.has(tokens[i + 1].tag))) collapsed = collapsed.slice(0, -1);
      out += collapsed;
    }
  }
  return out;
}

function indentLines(text, prefix) {
  return text.split('\n').map((l) => (l !== '' ? prefix + l : '')).join('\n');
}

function findInlineRunEnd(tokens, openIdx) {
  const openTag = tokens[openIdx].tag;
  let depth = 1;
  for (let k = openIdx + 1; k < tokens.length; k++) {
    const t = tokens[k];
    if (t.kind === HTML_TEXT) continue;
    if (t.kind === HTML_OPEN_TAG) {
      if (!HTML_INLINE_TAGS.has(t.tag)) return -1;
      depth++;
    } else if (t.kind === HTML_SELF_CLOSE_TAG) {
      if (!HTML_INLINE_TAGS.has(t.tag)) return -1;
    } else if (t.kind === HTML_CLOSE_TAG) {
      depth--;
      if (depth === 0) return t.tag === openTag ? k : -1;
      if (!HTML_INLINE_TAGS.has(t.tag)) return -1;
    } else {
      return -1;
    }
  }
  return -1;
}

function beautifyHTML(tokens, indentUnit) {
  const lines = [];
  let indent = 0;
  const pad = (level) => indentUnit.repeat(level);
  const n = tokens.length;

  for (let i = 0; i < n; i++) {
    const tok = tokens[i];
    if (tok.kind === HTML_DOCTYPE || tok.kind === HTML_COMMENT || tok.kind === HTML_SELF_CLOSE_TAG) {
      lines.push(pad(indent) + tok.raw);
      continue;
    }
    if (tok.kind === HTML_RAW_ELEMENT) {
      if (tok.tag === 'pre' || tok.tag === 'textarea') {
        lines.push(pad(indent) + tok.openTag + tok.inner + tok.closeTag);
        continue;
      }
      if (tok.inner.trim() === '') {
        lines.push(pad(indent) + tok.openTag + tok.closeTag);
        continue;
      }
      let inner = tok.inner;
      if (tok.tag === 'style') inner = processCSS(inner, 'beautify', indentUnit);
      else if (tok.tag === 'script' && isScriptJS(tok.openTag)) inner = processJS(inner, 'beautify', indentUnit);
      lines.push(pad(indent) + tok.openTag);
      lines.push(indentLines(inner, pad(indent + 1)));
      lines.push(pad(indent) + tok.closeTag);
      continue;
    }
    if (tok.kind === HTML_OPEN_TAG) {
      if (!HTML_INLINE_TAGS.has(tok.tag)) {
        const closeIdx = findInlineRunEnd(tokens, i);
        if (closeIdx >= 0) {
          let inline = pad(indent) + tok.raw;
          for (let k = i + 1; k < closeIdx; k++) {
            inline += tokens[k].kind === HTML_TEXT ? collapseSpaces(tokens[k].raw) : tokens[k].raw;
          }
          inline += tokens[closeIdx].raw;
          lines.push(inline);
          i = closeIdx;
          continue;
        }
      }
      lines.push(pad(indent) + tok.raw);
      indent++;
      continue;
    }
    if (tok.kind === HTML_CLOSE_TAG) {
      if (indent > 0) indent--;
      lines.push(pad(indent) + tok.raw);
      continue;
    }
    if (tok.kind === HTML_TEXT) {
      const trimmed = collapseSpaces(tok.raw).trim();
      if (trimmed !== '') lines.push(pad(indent) + trimmed);
    }
  }
  return lines.join('\n');
}

function processHTML(input, mode, indentUnit) {
  const tokens = lexHTML(input);
  validateHTMLBalance(tokens);
  return mode === 'minify' ? minifyHTML(tokens) : beautifyHTML(tokens, indentUnit);
}

export function processCode(input, opts = {}) {
  const inputBytes = utf8Len(input);
  if (inputBytes > MAX_INPUT_BYTES) {
    throw new CodeSyntaxError(`input exceeds ${MAX_INPUT_BYTES} bytes`);
  }
  const language = opts.language === 'css' || opts.language === 'js' ? opts.language : 'html';
  const mode = opts.mode === 'minify' ? 'minify' : 'beautify';
  const indentUnit = opts.indent === '4' ? '    ' : '  ';

  let output = '';
  if (language === 'html') output = processHTML(input, mode, indentUnit);
  else if (language === 'css') output = processCSS(input, mode, indentUnit);
  else output = processJS(input, mode, indentUnit);

  const outputBytes = utf8Len(output);
  const deltaBytes = inputBytes - outputBytes;
  const savedPercent = inputBytes > 0 ? Math.round((deltaBytes / inputBytes) * 1000) / 10 : 0;
  return { output, inputBytes, outputBytes, deltaBytes, savedPercent };
}

export function init(lu) {
  const langButtons = lu.$$('[data-lang]');
  const modeEl = lu.$('#cf-mode');
  const indentEl = lu.$('#cf-indent');
  const sampleBtn = lu.$('#cf-sample');
  const clearBtn = lu.$('#cf-clear');
  const inputEl = lu.$('#cf-input');
  const outputEl = lu.$('#cf-output');
  const inputSizeEl = lu.$('#cf-input-size');
  const outputSizeEl = lu.$('#cf-output-size');
  const beforeEl = lu.$('#cf-before');
  const afterEl = lu.$('#cf-after');
  const savedEl = lu.$('#cf-saved');
  const statusEl = lu.$('#cf-status');

  let activeLang = 'html';

  const setLang = (lang) => {
    activeLang = lang;
    for (const btn of langButtons) {
      const selected = btn.dataset.lang === lang;
      btn.setAttribute('aria-pressed', String(selected));
      btn.classList.toggle('btn-primary', selected);
      btn.classList.toggle('btn-secondary', !selected);
    }
    update();
  };

  const update = () => {
    const raw = inputEl.value;
    const inBytes = utf8Len(raw);
    inputSizeEl.textContent = lu.formatBytes(inBytes);
    beforeEl.textContent = lu.formatBytes(inBytes);
    indentEl.disabled = modeEl.value === 'minify';

    if (!raw.trim()) {
      outputEl.value = '';
      outputSizeEl.textContent = '0 B';
      afterEl.textContent = '0 B';
      savedEl.textContent = '0%';
      lu.setStatus(statusEl, '', 'info');
      return;
    }

    try {
      const res = processCode(raw, {
        language: activeLang,
        mode: modeEl.value,
        indent: indentEl.value,
      });
      outputEl.value = res.output;
      outputSizeEl.textContent = lu.formatBytes(res.outputBytes);
      afterEl.textContent = lu.formatBytes(res.outputBytes);
      if (res.savedPercent >= 0) {
        savedEl.textContent = `${res.savedPercent.toFixed(1)}% saved`;
      } else {
        savedEl.textContent = `+${Math.abs(res.savedPercent).toFixed(1)}% larger`;
      }
      const verb = modeEl.value === 'minify' ? 'Minified' : 'Beautified';
      const label = activeLang === 'js' ? 'JavaScript' : activeLang.toUpperCase();
      lu.setStatus(statusEl, `${verb} ${label}: ${lu.formatBytes(res.inputBytes)} to ${lu.formatBytes(res.outputBytes)} (${savedEl.textContent}).`, 'ok');
    } catch (err) {
      outputEl.value = '';
      outputSizeEl.textContent = '0 B';
      afterEl.textContent = '0 B';
      savedEl.textContent = '0%';
      lu.setStatus(statusEl, lu.errorText(err), 'error');
    }
  };

  for (const btn of langButtons) {
    btn.addEventListener('click', () => setLang(btn.dataset.lang));
  }
  modeEl.addEventListener('change', update);
  indentEl.addEventListener('change', update);
  inputEl.addEventListener('input', update);

  sampleBtn.addEventListener('click', () => {
    inputEl.value = SAMPLES[activeLang] || SAMPLES.html;
    update();
  });

  clearBtn.addEventListener('click', () => {
    inputEl.value = '';
    update();
    inputEl.focus();
  });

  update();
}

export const mcp = {
  format: ({ text, language, mode = 'beautify', indent = '2' } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    const lang = String(language || '').toLowerCase();
    if (lang !== 'js' && lang !== 'css' && lang !== 'html') throw new Error(`unsupported language "${language}"`);
    const m = mode === 'format' ? 'beautify' : (mode || 'beautify');
    return processCode(text, { language: lang, mode: m, indent });
  },
};
