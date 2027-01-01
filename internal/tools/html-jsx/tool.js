// HTML <-> JSX Converter: browser engine (mirrors pkg/tools/htmljsx) and UI.

export const MAX_INPUT_BYTES = 1 << 20;
export const DIR_HTML_TO_JSX = 'html-to-jsx';
export const DIR_JSX_TO_HTML = 'jsx-to-html';

export const SAMPLE_HTML = `<!-- Profile card -->
<div class="card" tabindex="0" data-testid="profile-card" aria-label="User card" style="color: #141517; margin-top: 8px; padding: 16px">
  <label for="username" class="label">Username</label>
  <input id="username" type="text" maxlength="32" readonly autocomplete="off">
  <br>
  <svg viewbox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
    <path d="M5 12h14"></path>
  </svg>
  <img src="/avatar.png" alt="Avatar">
</div>`;

export const SAMPLE_JSX = `{/* Profile card */}
<div className="card" tabIndex="0" data-testid="profile-card" aria-label="User card" style={{ color: "#141517", marginTop: "8px", padding: "16px" }}>
  <label htmlFor="username" className="label">Username</label>
  <input id="username" type="text" maxLength="32" readOnly autoComplete="off" />
  <br />
  <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
    <path d="M5 12h14"></path>
  </svg>
  <img src="/avatar.png" alt="Avatar" />
</div>`;

export class MarkupSyntaxError extends Error {
  constructor(detail, offset = 0, line = 0, column = 0) {
    super(line > 0 && column > 0 ? `${detail} (line ${line}, column ${column})` : detail);
    this.name = 'MarkupSyntaxError';
    this.detail = detail;
    this.offset = offset;
    this.line = line;
    this.column = column;
  }
}

const encoder = new TextEncoder();
const utf8Len = (s) => encoder.encode(s).length;

const VOID_ELEMENTS = new Set([
  'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input',
  'link', 'meta', 'param', 'source', 'track', 'wbr',
]);

const HTML_TO_JSX_ATTR = Object.fromEntries([
  ['class', 'className'],
  ['for', 'htmlFor'],
  ['tabindex', 'tabIndex'],
  ['readonly', 'readOnly'],
  ['maxlength', 'maxLength'],
  ['minlength', 'minLength'],
  ['colspan', 'colSpan'],
  ['rowspan', 'rowSpan'],
  ['cellpadding', 'cellPadding'],
  ['cellspacing', 'cellSpacing'],
  ['autocomplete', 'autoComplete'],
  ['autofocus', 'autoFocus'],
  ['autoplay', 'autoPlay'],
  ['contenteditable', 'contentEditable'],
  ['crossorigin', 'crossOrigin'],
  ['datetime', 'dateTime'],
  ['enctype', 'encType'],
  ['formaction', 'formAction'],
  ['frameborder', 'frameBorder'],
  ['hreflang', 'hrefLang'],
  ['novalidate', 'noValidate'],
  ['spellcheck', 'spellCheck'],
  ['src' + 'doc', 'srcDoc'],
  ['srcset', 'srcSet'],
  ['usemap', 'useMap'],
  ['accesskey', 'accessKey'],
  ['allowfullscreen', 'allowFullScreen'],
  ['inputmode', 'inputMode'],
  ['referrerpolicy', 'referrerPolicy'],
  ['enterkeyhint', 'enterKeyHint'],
  ['popovertarget', 'popoverTarget'],
  ['onclick', 'onClick'],
  ['onchange', 'onChange'],
  ['oninput', 'onInput'],
  ['onsubmit', 'onSubmit'],
  ['onkeydown', 'onKeyDown'],
  ['onkeyup', 'onKeyUp'],
  ['onfocus', 'onFocus'],
  ['onblur', 'onBlur'],
  ['onmouseenter', 'onMouseEnter'],
  ['onmouseleave', 'onMouseLeave'],
  ['stroke-width', 'strokeWidth'],
  ['stroke-linecap', 'strokeLinecap'],
  ['stroke-linejoin', 'strokeLinejoin'],
  ['stroke-dasharray', 'strokeDasharray'],
  ['stroke-dashoffset', 'strokeDashoffset'],
  ['stroke-opacity', 'strokeOpacity'],
  ['stroke-miterlimit', 'strokeMiterlimit'],
  ['fill-rule', 'fillRule'],
  ['fill-opacity', 'fillOpacity'],
  ['clip-path', 'clipPath'],
  ['clip-rule', 'clipRule'],
  ['viewbox', 'viewBox'],
  ['preserveaspectratio', 'preserveAspectRatio'],
  ['font-size', 'fontSize'],
  ['font-family', 'fontFamily'],
  ['font-weight', 'fontWeight'],
  ['text-anchor', 'textAnchor'],
  ['dominant-baseline', 'dominantBaseline'],
  ['stop-color', 'stopColor'],
  ['stop-opacity', 'stopOpacity'],
  ['xmlns:xlink', 'xmlnsXlink'],
  ['xlink:href', 'xlinkHref'],
]);

const JSX_TO_HTML_ATTR = Object.fromEntries(
  Object.entries(HTML_TO_JSX_ATTR).map(([k, v]) => [v, k]),
);
JSX_TO_HTML_ATTR.viewBox = 'viewBox';
JSX_TO_HTML_ATTR.preserveAspectRatio = 'preserveAspectRatio';

const UNITLESS_CSS_PROPS = new Set([
  'zIndex', 'opacity', 'lineHeight', 'fontWeight', 'flex', 'flexGrow', 'flexShrink',
  'order', 'scale', 'zoom', 'columns', 'columnCount', 'fillOpacity', 'strokeOpacity', 'stopOpacity',
]);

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

// Answers lineColAt for offsets that mostly grow, by continuing from the last
// answer instead of counting from the start each time, so converting a
// document with many tags costs O(length), not O(length * tags).
function makeLineTracker(s) {
  let off = 0;
  let line = 1;
  let col = 1;
  return (offset) => {
    if (offset < off) {
      off = 0;
      line = 1;
      col = 1;
    }
    for (; off < offset && off < s.length; off++) {
      if (s.charCodeAt(off) === 10) {
        line++;
        col = 1;
      } else {
        col++;
      }
    }
    return [line, col];
  };
}

function isSpace(c) {
  return c === 32 || c === 9 || c === 10 || c === 13 || c === 12;
}

function isAlpha(c) {
  return (c >= 97 && c <= 122) || (c >= 65 && c <= 90);
}

function isDigit(c) {
  return c >= 48 && c <= 57;
}

function mapAttrToJSX(name) {
  const lower = name.toLowerCase();
  if (lower.startsWith('data-') || lower.startsWith('aria-')) return [name, false];
  if (Object.hasOwn(HTML_TO_JSX_ATTR, lower)) {
    const mapped = HTML_TO_JSX_ATTR[lower];
    return [mapped, mapped !== name];
  }
  return [name, false];
}

function mapAttrToHTML(name) {
  const lower = name.toLowerCase();
  if (lower.startsWith('data-') || lower.startsWith('aria-')) return [name, false];
  if (Object.hasOwn(JSX_TO_HTML_ATTR, name)) {
    const mapped = JSX_TO_HTML_ATTR[name];
    return [mapped, mapped !== name];
  }
  return [name, false];
}

function cssPropToCamel(prop) {
  prop = prop.trim();
  if (prop.startsWith('--')) return prop;
  const lower = prop.toLowerCase();
  const parts = lower.split('-');
  let out = '';
  let first = true;
  const msPrefix = lower.startsWith('-ms-');
  for (let idx = 0; idx < parts.length; idx++) {
    const p = parts[idx];
    if (!p) continue;
    if (first) {
      first = false;
      if (lower.startsWith('-') && !msPrefix && idx === 1) {
        out += p[0].toUpperCase() + p.slice(1);
      } else {
        out += p;
      }
      continue;
    }
    out += p[0].toUpperCase() + p.slice(1);
  }
  return out;
}

function camelToCSSProp(prop) {
  if (prop.startsWith('--')) return prop;
  let out = '';
  for (let i = 0; i < prop.length; i++) {
    const c = prop.charCodeAt(i);
    if (c >= 65 && c <= 90) {
      if (i > 0 || prop.startsWith('Webkit') || prop.startsWith('Moz') || prop.startsWith('O')) {
        out += '-';
      }
      out += String.fromCharCode(c + 32);
    } else {
      out += prop[i];
    }
  }
  if (prop.startsWith('ms') && prop.length > 2 && prop.charCodeAt(2) >= 65 && prop.charCodeAt(2) <= 90) {
    return '-' + out;
  }
  return out;
}

function isValidJSIdent(s) {
  if (!s) return false;
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (i === 0) {
      if (!isAlpha(c) && c !== 95 && c !== 36) return false;
    } else if (!isAlpha(c) && !isDigit(c) && c !== 95 && c !== 36) {
      return false;
    }
  }
  return true;
}

function styleStringToJSX(styleStr) {
  const decls = [];
  let cur = '';
  let inQuote = '';
  let paren = 0;
  for (let i = 0; i < styleStr.length; i++) {
    const ch = styleStr[i];
    if (inQuote) {
      cur += ch;
      if (ch === inQuote) inQuote = '';
      continue;
    }
    if (ch === '"' || ch === "'") {
      inQuote = ch;
      cur += ch;
      continue;
    }
    if (ch === '(') {
      paren++;
      cur += ch;
      continue;
    }
    if (ch === ')' && paren > 0) {
      paren--;
      cur += ch;
      continue;
    }
    if (ch === ';' && paren === 0) {
      decls.push(cur);
      cur = '';
      continue;
    }
    cur += ch;
  }
  if (cur) decls.push(cur);

  const entries = [];
  for (const decl of decls) {
    const trimmed = decl.trim();
    if (!trimmed) continue;
    const colon = trimmed.indexOf(':');
    if (colon < 0) continue;
    const rawProp = trimmed.slice(0, colon).trim();
    const rawVal = trimmed.slice(colon + 1).trim();
    if (!rawProp || !rawVal) continue;
    let key = cssPropToCamel(rawProp);
    if (!isValidJSIdent(key)) key = JSON.stringify(key);
    entries.push(`${key}: ${JSON.stringify(rawVal)}`);
  }
  if (entries.length === 0) return '{{}}';
  return `{{ ${entries.join(', ')} }}`;
}

function unescapeJSString(s) {
  let out = '';
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '\\' && i + 1 < s.length) {
      i++;
      if (s[i] === 'n') out += '\n';
      else if (s[i] === 't') out += '\t';
      else if (s[i] === 'r') out += '\r';
      else out += s[i];
      continue;
    }
    out += s[i];
  }
  return out;
}

function parseJSXStyleObject(expr, baseOff, fullInput) {
  const inner = expr.trim();
  if (!inner.startsWith('{') || !inner.endsWith('}')) {
    const [line, col] = lineColAt(fullInput, baseOff);
    throw new MarkupSyntaxError('malformed JSX style object; expected style={{ ... }}', baseOff, line, col);
  }
  const body = inner.slice(1, -1).trim();
  if (!body) return '';

  const items = [];
  let cur = '';
  let inQuote = '';
  let depth = 0;
  for (let i = 0; i < body.length; i++) {
    const ch = body[i];
    if (inQuote) {
      cur += ch;
      if (ch === '\\' && i + 1 < body.length) {
        i++;
        cur += body[i];
        continue;
      }
      if (ch === inQuote) inQuote = '';
      continue;
    }
    if (ch === '"' || ch === "'") {
      inQuote = ch;
      cur += ch;
      continue;
    }
    if (ch === '(' || ch === '{' || ch === '[') {
      depth++;
      cur += ch;
      continue;
    }
    if ((ch === ')' || ch === '}' || ch === ']') && depth > 0) {
      depth--;
      cur += ch;
      continue;
    }
    if (ch === ',' && depth === 0) {
      items.push(cur);
      cur = '';
      continue;
    }
    cur += ch;
  }
  if (inQuote) {
    const [line, col] = lineColAt(fullInput, baseOff);
    throw new MarkupSyntaxError('unclosed string in JSX style object', baseOff, line, col);
  }
  if (cur) items.push(cur);

  const decls = [];
  for (const item of items) {
    const t = item.trim();
    if (!t) continue;
    let colon = -1;
    let q = '';
    for (let i = 0; i < t.length; i++) {
      const ch = t[i];
      if (q) {
        if (ch === '\\' && i + 1 < t.length) {
          i++;
          continue;
        }
        if (ch === q) q = '';
        continue;
      }
      if (ch === '"' || ch === "'") {
        q = ch;
        continue;
      }
      if (ch === ':') {
        colon = i;
        break;
      }
    }
    if (colon < 0) {
      const [line, col] = lineColAt(fullInput, baseOff);
      throw new MarkupSyntaxError('malformed property in JSX style object', baseOff, line, col);
    }
    let rawKey = t.slice(0, colon).trim();
    const rawVal = t.slice(colon + 1).trim();
    if (rawKey.length >= 2 && ((rawKey.startsWith('"') && rawKey.endsWith('"')) || (rawKey.startsWith("'") && rawKey.endsWith("'")))) {
      rawKey = rawKey.slice(1, -1);
    }
    const cssProp = camelToCSSProp(rawKey);
    let cssVal = rawVal;
    if (rawVal.length >= 2 && ((rawVal.startsWith('"') && rawVal.endsWith('"')) || (rawVal.startsWith("'") && rawVal.endsWith("'")))) {
      cssVal = unescapeJSString(rawVal.slice(1, -1));
    } else if (/^-?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$/.test(rawVal)) {
      cssVal = (rawVal === '0' || UNITLESS_CSS_PROPS.has(rawKey)) ? rawVal : `${rawVal}px`;
    }
    decls.push(`${cssProp}: ${cssVal}`);
  }
  return decls.join('; ');
}

function scanBalancedBrace(input, start, limit) {
  let depth = 0;
  let i = start;
  while (i < limit) {
    const ch = input[i];
    if (ch === '"' || ch === "'" || ch === '`') {
      const q = ch;
      const qOff = i;
      i++;
      let closed = false;
      while (i < limit) {
        if (input[i] === '\\' && i + 1 < limit) {
          i += 2;
          continue;
        }
        if (input[i] === q) {
          i++;
          closed = true;
          break;
        }
        i++;
      }
      if (!closed) {
        const [line, col] = lineColAt(input, qOff);
        throw new MarkupSyntaxError('unclosed string inside JSX expression', qOff, line, col);
      }
      continue;
    }
    if (ch === '{') depth++;
    else if (ch === '}') {
      depth--;
      if (depth === 0) return i + 1;
    }
    i++;
  }
  const [line, col] = lineColAt(input, start);
  throw new MarkupSyntaxError("unclosed JSX expression '{'", start, line, col);
}

function findTagEnd(input, start, allowJSXBraces) {
  const n = input.length;
  let i = start + 1;
  while (i < n) {
    const ch = input[i];
    if (ch === '"' || ch === "'") {
      const q = ch;
      const qOff = i;
      i++;
      let closed = false;
      while (i < n) {
        if (input[i] === q) {
          i++;
          closed = true;
          break;
        }
        i++;
      }
      if (!closed) {
        const [line, col] = lineColAt(input, qOff);
        throw new MarkupSyntaxError('unclosed attribute quote', qOff, line, col);
      }
      continue;
    }
    if (allowJSXBraces && ch === '{') {
      i = scanBalancedBrace(input, i, n);
      continue;
    }
    if (ch === '>') return i;
    i++;
  }
  const [line, col] = lineColAt(input, start);
  throw new MarkupSyntaxError("unclosed tag '<'", start, line, col);
}

function parseAttrs(input, start, end) {
  const attrs = [];
  let i = start;
  while (i < end) {
    while (i < end && isSpace(input.charCodeAt(i))) i++;
    if (i >= end) break;
    if (input[i] === '/' && i + 1 === end) break;
    if (input[i] === '{') {
      const exprEnd = scanBalancedBrace(input, i, end);
      attrs.push({ name: input.slice(i, exprEnd), hasValue: false, isJSXExpr: false, quote: '', value: '', offset: i });
      i = exprEnd;
      continue;
    }
    const nameStart = i;
    while (i < end && !isSpace(input.charCodeAt(i)) && input[i] !== '=' && input[i] !== '/' && input[i] !== '>') i++;
    const name = input.slice(nameStart, i);
    if (!name) {
      const [line, col] = lineColAt(input, i);
      throw new MarkupSyntaxError('malformed attribute in tag', i, line, col);
    }
    while (i < end && isSpace(input.charCodeAt(i))) i++;
    if (i >= end || input[i] !== '=') {
      attrs.push({ name, hasValue: false, isJSXExpr: false, quote: '', value: '', offset: nameStart });
      continue;
    }
    i++;
    while (i < end && isSpace(input.charCodeAt(i))) i++;
    if (i >= end) {
      const [line, col] = lineColAt(input, nameStart);
      throw new MarkupSyntaxError(`missing value for attribute "${name}"`, nameStart, line, col);
    }
    if (input[i] === '"' || input[i] === "'") {
      const q = input[i];
      const qOff = i;
      i++;
      const valStart = i;
      let closed = false;
      while (i < end) {
        if (input[i] === q) {
          closed = true;
          break;
        }
        i++;
      }
      if (!closed) {
        const [line, col] = lineColAt(input, qOff);
        throw new MarkupSyntaxError('unclosed attribute quote', qOff, line, col);
      }
      const value = input.slice(valStart, i);
      i++;
      attrs.push({ name, hasValue: true, isJSXExpr: false, quote: q, value, offset: nameStart });
      continue;
    }
    if (input[i] === '{') {
      const exprEnd = scanBalancedBrace(input, i, end);
      attrs.push({ name, hasValue: true, isJSXExpr: true, quote: '', value: input.slice(i + 1, exprEnd - 1), offset: nameStart });
      i = exprEnd;
      continue;
    }
    const valStart = i;
    while (i < end && !isSpace(input.charCodeAt(i)) && input[i] !== '>') i++;
    attrs.push({ name, hasValue: true, isJSXExpr: false, quote: '"', value: input.slice(valStart, i), offset: nameStart });
  }
  return attrs;
}

function sanitizeComponentName(name) {
  const trimmed = String(name || '').trim();
  let res = '';
  for (let i = 0; i < trimmed.length; i++) {
    const c = trimmed.charCodeAt(i);
    if (isAlpha(c) || c === 95 || (res.length > 0 && isDigit(c))) res += trimmed[i];
  }
  if (!res) return 'Component';
  if (res.charCodeAt(0) >= 97 && res.charCodeAt(0) <= 122) {
    res = res[0].toUpperCase() + res.slice(1);
  }
  return res;
}

function indentBlock(s, prefix) {
  return s.split('\n').map((l) => (l !== '' ? prefix + l : '')).join('\n');
}

function convertHTMLToJSX(input, wrap, componentName) {
  let out = '';
  const stack = [];
  let rootElements = 0;
  let attrsConverted = 0;
  let stylesParsed = 0;
  let commentsMapped = 0;

  const n = input.length;
  let i = 0;
  const lineAt = makeLineTracker(input);
  while (i < n) {
    if (input[i] !== '<') {
      const start = i;
      while (i < n && input[i] !== '<') i++;
      out += input.slice(start, i);
      continue;
    }

    const start = i;
    const [startLine, startCol] = lineAt(start);

    if (input.startsWith('<!--', i)) {
      const end = input.indexOf('-->', i + 4);
      if (end < 0) throw new MarkupSyntaxError('unclosed HTML comment', start, startLine, startCol);
      const body = input.slice(i + 4, end).trim();
      out += `{/* ${body} */}`;
      commentsMapped++;
      i = end + 3;
      continue;
    }

    if (i + 2 < n && input[i + 1] === '!') {
      const end = input.indexOf('>', i);
      if (end < 0) throw new MarkupSyntaxError('unclosed HTML declaration', start, startLine, startCol);
      i = end + 1;
      continue;
    }

    if (i + 1 < n && input[i + 1] === '/') {
      const end = findTagEnd(input, i, false);
      const tagName = input.slice(i + 2, end).trim();
      if (!tagName) throw new MarkupSyntaxError('malformed closing tag', start, startLine, startCol);
      if (stack.length === 0) throw new MarkupSyntaxError(`unexpected closing tag </${tagName}>`, start, startLine, startCol);
      const top = stack[stack.length - 1];
      if (top.name.toLowerCase() !== tagName.toLowerCase()) {
        throw new MarkupSyntaxError(`mismatched closing tag </${tagName}>, expected </${top.name}>`, start, startLine, startCol);
      }
      stack.pop();
      out += `</${top.name}>`;
      i = end + 1;
      continue;
    }

    const end = findTagEnd(input, i, false);
    let j = i + 1;
    if (j >= end || !isAlpha(input.charCodeAt(j))) {
      throw new MarkupSyntaxError('malformed opening tag', start, startLine, startCol);
    }
    const nameStart = j;
    while (j < end && !isSpace(input.charCodeAt(j)) && input[j] !== '/') j++;
    const tagName = input.slice(nameStart, j);
    const lowerTag = tagName.toLowerCase();

    let attrEnd = end;
    let explicitSelfClose = false;
    let k = end - 1;
    while (k > j && isSpace(input.charCodeAt(k))) k--;
    if (k >= j && input[k] === '/') {
      explicitSelfClose = true;
      attrEnd = k;
    }

    const attrs = parseAttrs(input, j, attrEnd);
    if (stack.length === 0) rootElements++;

    out += `<${tagName}`;
    for (const a of attrs) {
      out += ' ';
      if (a.name.toLowerCase() === 'style' && a.hasValue) {
        out += `style=${styleStringToJSX(a.value)}`;
        stylesParsed++;
        continue;
      }
      const [mapped, changed] = mapAttrToJSX(a.name);
      if (changed) attrsConverted++;
      out += mapped;
      if (a.hasValue) {
        const q = a.quote || '"';
        out += `=${q}${a.value}${q}`;
      }
    }

    const isVoid = VOID_ELEMENTS.has(lowerTag);
    if (explicitSelfClose || isVoid) {
      out += ' />';
    } else {
      out += '>';
      stack.push({ name: tagName, offset: start, line: startLine, col: startCol });
    }
    i = end + 1;
  }

  if (stack.length > 0) {
    const open = stack[stack.length - 1];
    throw new MarkupSyntaxError(`unclosed tag <${open.name}>`, open.offset, open.line, open.col);
  }

  let resText = out.trim();
  if (wrap && resText) {
    const name = sanitizeComponentName(componentName);
    let body = resText;
    if (rootElements > 1) body = `<>\n${indentBlock(body, '  ')}\n</>`;
    resText = `export default function ${name}() {\n  return (\n${indentBlock(body, '    ')}\n  );\n}`;
  }

  return {
    output: resText,
    direction: DIR_HTML_TO_JSX,
    attrsConverted,
    stylesParsed,
    commentsMapped,
  };
}

function convertJSXToHTML(input) {
  let out = '';
  const stack = [];
  let attrsConverted = 0;
  let stylesParsed = 0;
  let commentsMapped = 0;

  const n = input.length;
  let i = 0;
  const lineAt = makeLineTracker(input);
  while (i < n) {
    if (input[i] === '{') {
      let j = i + 1;
      while (j < n && isSpace(input.charCodeAt(j))) j++;
      if (j + 1 < n && input[j] === '/' && input[j + 1] === '*') {
        const endComment = input.indexOf('*/', j + 2);
        if (endComment < 0) {
          const [line, col] = lineColAt(input, i);
          throw new MarkupSyntaxError('unclosed JSX comment', i, line, col);
        }
        let after = endComment + 2;
        while (after < n && isSpace(input.charCodeAt(after))) after++;
        if (after >= n || input[after] !== '}') {
          const [line, col] = lineColAt(input, i);
          throw new MarkupSyntaxError("unclosed JSX comment '}'", i, line, col);
        }
        const body = input.slice(j + 2, endComment).trim();
        out += `<!-- ${body} -->`;
        commentsMapped++;
        i = after + 1;
        continue;
      }
    }

    if (input[i] !== '<') {
      out += input[i];
      i++;
      continue;
    }

    const start = i;
    const [startLine, startCol] = lineAt(start);

    if (i + 1 < n && input[i + 1] === '>') {
      stack.push({ name: '', offset: start, line: startLine, col: startCol });
      i += 2;
      continue;
    }
    if (input.startsWith('</>', i)) {
      if (stack.length === 0 || stack[stack.length - 1].name !== '') {
        throw new MarkupSyntaxError('unexpected closing fragment </>', start, startLine, startCol);
      }
      stack.pop();
      i += 3;
      continue;
    }

    if (input.startsWith('<!--', i)) {
      const end = input.indexOf('-->', i + 4);
      if (end < 0) throw new MarkupSyntaxError('unclosed HTML comment', start, startLine, startCol);
      out += input.slice(start, end + 3);
      i = end + 3;
      continue;
    }

    if (i + 1 < n && input[i + 1] === '/') {
      const end = findTagEnd(input, i, false);
      const tagName = input.slice(i + 2, end).trim();
      if (!tagName) throw new MarkupSyntaxError('malformed closing tag', start, startLine, startCol);
      if (stack.length === 0) throw new MarkupSyntaxError(`unexpected closing tag </${tagName}>`, start, startLine, startCol);
      const top = stack[stack.length - 1];
      if (top.name !== tagName) {
        throw new MarkupSyntaxError(`mismatched closing tag </${tagName}>, expected </${top.name}>`, start, startLine, startCol);
      }
      stack.pop();
      out += `</${tagName}>`;
      i = end + 1;
      continue;
    }

    const end = findTagEnd(input, i, true);
    let j = i + 1;
    if (j >= end || !isAlpha(input.charCodeAt(j))) {
      throw new MarkupSyntaxError('malformed opening tag', start, startLine, startCol);
    }
    const nameStart = j;
    while (j < end && !isSpace(input.charCodeAt(j)) && input[j] !== '/') j++;
    const tagName = input.slice(nameStart, j);
    const lowerTag = tagName.toLowerCase();

    let attrEnd = end;
    let explicitSelfClose = false;
    let k = end - 1;
    while (k > j && isSpace(input.charCodeAt(k))) k--;
    if (k >= j && input[k] === '/') {
      explicitSelfClose = true;
      attrEnd = k;
    }

    const attrs = parseAttrs(input, j, attrEnd);
    out += `<${tagName}`;
    for (const a of attrs) {
      out += ' ';
      if (a.name === 'style' && a.hasValue && a.isJSXExpr) {
        const cssStr = parseJSXStyleObject(a.value, a.offset, input);
        out += `style="${cssStr.replaceAll('"', '&quot;')}"`;
        stylesParsed++;
        continue;
      }
      const [mapped, changed] = mapAttrToHTML(a.name);
      if (changed) attrsConverted++;
      out += mapped;
      if (a.hasValue) {
        if (a.isJSXExpr) {
          const tv = a.value.trim();
          if (tv === 'true') continue;
          if (tv.length >= 2 && ((tv.startsWith('"') && tv.endsWith('"')) || (tv.startsWith("'") && tv.endsWith("'")))) {
            out += `="${unescapeJSString(tv.slice(1, -1))}"`;
          } else {
            out += `="${tv}"`;
          }
        } else {
          const q = a.quote || '"';
          out += `=${q}${a.value}${q}`;
        }
      }
    }

    const isVoid = VOID_ELEMENTS.has(lowerTag);
    if (explicitSelfClose) {
      out += isVoid ? '>' : `></${tagName}>`;
    } else {
      out += '>';
      if (!isVoid) stack.push({ name: tagName, offset: start, line: startLine, col: startCol });
    }
    i = end + 1;
  }

  if (stack.length > 0) {
    const open = stack[stack.length - 1];
    const label = open.name ? `<${open.name}>` : '<>';
    throw new MarkupSyntaxError(`unclosed tag ${label}`, open.offset, open.line, open.col);
  }

  return {
    output: out.trim(),
    direction: DIR_JSX_TO_HTML,
    attrsConverted,
    stylesParsed,
    commentsMapped,
  };
}

export function convertMarkup(input, opts = {}) {
  if (utf8Len(input) > MAX_INPUT_BYTES) {
    throw new MarkupSyntaxError(`input exceeds ${MAX_INPUT_BYTES} bytes`);
  }
  const direction = opts.direction === DIR_JSX_TO_HTML ? DIR_JSX_TO_HTML : DIR_HTML_TO_JSX;
  if (direction === DIR_JSX_TO_HTML) return convertJSXToHTML(input);
  return convertHTMLToJSX(input, Boolean(opts.wrapComponent), opts.componentName || 'Component');
}

export function init(lu) {
  const dirEl = lu.$('#hj-direction');
  const wrapEl = lu.$('#hj-wrap');
  const compNameEl = lu.$('#hj-component-name');
  const swapBtn = lu.$('#hj-swap');
  const sampleBtn = lu.$('#hj-sample');
  const clearBtn = lu.$('#hj-clear');
  const inputEl = lu.$('#hj-input');
  const outputEl = lu.$('#hj-output');
  const inputLabel = lu.$('#hj-input-label');
  const outputLabel = lu.$('#hj-output-label');
  const inputSizeEl = lu.$('#hj-input-size');
  const outputSizeEl = lu.$('#hj-output-size');
  const statusEl = lu.$('#hj-status');

  const update = () => {
    const toJSX = dirEl.value === DIR_HTML_TO_JSX;
    inputLabel.textContent = toJSX ? 'HTML input' : 'JSX input';
    outputLabel.textContent = toJSX ? 'JSX output' : 'HTML output';
    wrapEl.disabled = !toJSX;
    compNameEl.disabled = !toJSX || !wrapEl.checked;

    const raw = inputEl.value;
    inputSizeEl.textContent = lu.formatBytes(utf8Len(raw));
    if (!raw.trim()) {
      outputEl.value = '';
      outputSizeEl.textContent = '0 B';
      lu.setStatus(statusEl, '', 'info');
      return;
    }

    try {
      const res = convertMarkup(raw, {
        direction: dirEl.value,
        wrapComponent: wrapEl.checked,
        componentName: compNameEl.value,
      });
      outputEl.value = res.output;
      outputSizeEl.textContent = lu.formatBytes(utf8Len(res.output));
      const label = toJSX ? 'HTML to JSX' : 'JSX to HTML';
      lu.setStatus(
        statusEl,
        `Converted ${label} (${res.attrsConverted} attributes, ${res.stylesParsed} styles, ${res.commentsMapped} comments).`,
        'ok',
      );
    } catch (err) {
      outputEl.value = '';
      outputSizeEl.textContent = '0 B';
      lu.setStatus(statusEl, lu.errorText(err), 'error');
    }
  };

  dirEl.addEventListener('change', update);
  wrapEl.addEventListener('change', update);
  compNameEl.addEventListener('input', update);
  inputEl.addEventListener('input', update);

  swapBtn.addEventListener('click', () => {
    const prevOut = outputEl.value;
    dirEl.value = dirEl.value === DIR_HTML_TO_JSX ? DIR_JSX_TO_HTML : DIR_HTML_TO_JSX;
    if (prevOut.trim()) inputEl.value = prevOut;
    update();
  });

  sampleBtn.addEventListener('click', () => {
    inputEl.value = dirEl.value === DIR_JSX_TO_HTML ? SAMPLE_JSX : SAMPLE_HTML;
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
  convert: ({ text, direction = DIR_HTML_TO_JSX, wrap_component = false, component_name = '' } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    return convertMarkup(text, { direction, wrapComponent: Boolean(wrap_component), componentName: component_name });
  },
};
