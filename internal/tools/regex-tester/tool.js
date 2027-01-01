// Regex Tester and Explainer.
//
// The deterministic AST parser and plain-English explainer mirror the pure-Go
// package pkg/tools/regextool. Both are verified against each other in
// tool_test.go via testdata/parity.mjs so every node, flag description, and
// syntax error agrees identically.

export const MAX_PATTERN_LENGTH = 4096;
export const MAX_DEPTH = 64;
export const MAX_MATCHES = 500;
export const MAX_QUANTIFIER = 1_000_000;

export const SUPPORTED_FLAGS = [
  { flag: 'g', label: 'Global', description: 'Find all matches rather than stopping after the first' },
  { flag: 'i', label: 'Case-insensitive', description: 'Match uppercase and lowercase letters identically' },
  { flag: 'm', label: 'Multiline', description: 'Let ^ and $ match the start and end of each line' },
  { flag: 's', label: 'DotAll', description: 'Let . match newline characters as well' },
  { flag: 'u', label: 'Unicode', description: 'Treat the pattern as a sequence of Unicode code points' },
];

export const SAMPLES = [
  {
    id: 'email',
    label: 'Email address',
    pattern: '(?<user>[a-zA-Z0-9._%+-]+)@(?<domain>[a-zA-Z0-9.-]+\\.[a-zA-Z]{2,})',
    flags: 'g',
    input: 'Contact support@libreutils.org or security+reports@example.co.uk\nInvalid: not-an-email@, @missing-user.org, user@localhost\nTeam leads: alice.smith@acme-corp.io, bob_42@sub.domain.net',
    replacement: '$<user> [at] $<domain>',
  },
  {
    id: 'iso-date',
    label: 'ISO 8601 date',
    pattern: '(?<year>\\d{4})-(?<month>0[1-9]|1[0-2])-(?<day>0[1-9]|[12]\\d|3[01])',
    flags: 'g',
    input: 'Release dates:\nv0.1.0 shipped on 2025-11-04\nv0.2.0 shipped on 2026-03-19\nInvalid dates ignored: 2026-13-40, 2026-00-15\nNext milestone: 2026-12-31',
    replacement: '$<day>/$<month>/$<year>',
  },
  {
    id: 'semver',
    label: 'Semantic version',
    pattern: 'v?(?<major>0|[1-9]\\d*)\\.(?<minor>0|[1-9]\\d*)\\.(?<patch>0|[1-9]\\d*)(?:-(?<prerelease>[0-9A-Za-z.-]+))?',
    flags: 'g',
    input: 'Installed packages:\ncore v1.4.2\nparser 2.0.0-rc.1\ncli v0.12.8-beta.3\nlegacy 1.0 (not semver)',
    replacement: 'v$<major>.$<minor>.$<patch>',
  },
  {
    id: 'log-line',
    label: 'Access log line',
    pattern: '^(?<ip>\\d{1,3}(?:\\.\\d{1,3}){3})\\s+(?<method>GET|POST|PUT|DELETE)\\s+(?<path>/\\S*)\\s+(?<status>[1-5]\\d{2})\\s+(?<ms>\\d+)ms$',
    flags: 'gm',
    input: '192.0.2.14 GET /tools/regex-tester/ 200 12ms\n198.51.100.42 POST /api/export 201 84ms\n# comment line skipped\n203.0.113.7 DELETE /items/99 404 5ms',
    replacement: '[$<status>] $<method> $<path> ($<ms>ms from $<ip>)',
  },
  {
    id: 'url',
    label: 'HTTP / HTTPS URL',
    pattern: '(?<scheme>https?)://(?<host>[a-zA-Z0-9.-]+)(?::(?<port>\\d+))?(?<path>/[^\\s?#]*)?',
    flags: 'gi',
    input: 'Docs: https://libreutils.org/tools/regex-tester/\nLocal dev: http://127.0.0.1:8080/about/\nMirror: HTTPS://Example.ORG/downloads/archive.tar.gz\nNot matched: ftp://files.example.org/pub',
    replacement: '$<scheme>://$<host>$<path>',
  },
];

export class RegexSyntaxError extends Error {
  constructor(offset, message) {
    super(offset >= 0 ? `position ${offset + 1}: ${message}` : message);
    this.name = 'RegexSyntaxError';
    this.offset = offset;
    this.detail = message;
  }
}

const hex4 = (cp) => cp.toString(16).toUpperCase().padStart(4, '0');

function quoteText(s) {
  let out = '"';
  for (const ch of s) {
    const cp = ch.codePointAt(0);
    switch (ch) {
      case '"': out += '\\"'; break;
      case '\\': out += '\\\\'; break;
      case '\n': out += '\\n'; break;
      case '\r': out += '\\r'; break;
      case '\t': out += '\\t'; break;
      case '\f': out += '\\f'; break;
      case '\b': out += '\\b'; break;
      default:
        if (cp < 0x20 || cp === 0x7f) out += `\\u${hex4(cp)}`;
        else out += ch;
    }
  }
  return out + '"';
}

const pluralTime = (n) => (n === 1 ? 'time' : 'times');
const formatLiteralSummary = (s) => (s === ' ' ? 'Literal space' : `Literal ${quoteText(s)}`);
const describeLiteralChar = (ch) => (ch === ' ' ? 'space' : quoteText(ch));

function describeClassChar(cp) {
  switch (cp) {
    case 0x20: return 'space';
    case 0x09: return 'tab';
    case 0x0a: return 'newline';
    case 0x0d: return 'carriage return';
    case 0x0c: return 'form feed';
    case 0x0b: return 'vertical tab';
    case 0x00: return 'null (U+0000)';
    default:
      if (cp < 0x20 || cp === 0x7f) return `U+${hex4(cp)}`;
      return `'${String.fromCodePoint(cp)}'`;
  }
}

function formatCodePointSummary(prefix, cp) {
  if (cp >= 0x20 && cp <= 0x7e) {
    return `${prefix} U+${hex4(cp)} (${quoteText(String.fromCodePoint(cp))})`;
  }
  return `${prefix} U+${hex4(cp)}`;
}

const isASCIIDigit = (ch) => ch >= '0' && ch <= '9';
const isASCIIHex = (ch) => isASCIIDigit(ch) || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F');
const isASCIIAlphaNum = (ch) => isASCIIDigit(ch) || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z');

function isValidGroupName(name) {
  if (!name) return false;
  let first = true;
  for (const ch of name) {
    if (first) {
      first = false;
      if (!((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch === '_' || ch === '$')) return false;
    } else if (!isASCIIAlphaNum(ch) && ch !== '_' && ch !== '$') {
      return false;
    }
  }
  return true;
}

export function parseFlags(flags) {
  const seen = new Set();
  for (const ch of flags) {
    if (ch === 'g' || ch === 'i' || ch === 'm' || ch === 's' || ch === 'u') {
      if (seen.has(ch)) throw new RegexSyntaxError(-1, `Duplicate flag ${quoteText(ch)}`);
      seen.add(ch);
    } else {
      throw new RegexSyntaxError(-1, `Unsupported flag ${quoteText(ch)} (allowed: g, i, m, s, u)`);
    }
  }
  let out = '';
  for (const info of SUPPORTED_FLAGS) {
    if (seen.has(info.flag)) out += info.flag;
  }
  return out;
}

export function explain(pattern, flags = '') {
  const canonicalFlags = parseFlags(flags);
  const src = Array.from(pattern);
  if (src.length > MAX_PATTERN_LENGTH) {
    throw new RegexSyntaxError(MAX_PATTERN_LENGTH, `Pattern exceeds maximum length of ${MAX_PATTERN_LENGTH} characters`);
  }

  const flagNotes = SUPPORTED_FLAGS.filter((info) => canonicalFlags.includes(info.flag));
  const parser = {
    src,
    pos: 0,
    multiline: canonicalFlags.includes('m'),
    dotAll: canonicalFlags.includes('s'),
    unicode: canonicalFlags.includes('u'),
    groupCount: 0,
    names: new Set(),
  };

  const tokens = parseAlternation(parser, 0, false);
  if (parser.pos < parser.src.length) {
    throw new RegexSyntaxError(parser.pos, "Unmatched closing parenthesis ')'");
  }

  return {
    pattern,
    flags: canonicalFlags,
    flagNotes,
    groupCount: parser.groupCount,
    tokens,
  };
}

function makeNode(kind, token, summary, extra = {}) {
  const node = { kind, token, summary };
  if (extra.quantifier) node.quantifier = extra.quantifier;
  if (extra.groupIndex) node.groupIndex = extra.groupIndex;
  if (extra.groupName) node.groupName = extra.groupName;
  if (extra.children && extra.children.length > 0) node.children = extra.children;
  return node;
}

function parseAlternation(p, depth, insideGroup) {
  const first = parseSequence(p, depth, insideGroup);
  if (p.pos >= p.src.length || p.src[p.pos] !== '|') {
    return first;
  }
  const branches = [first];
  while (p.pos < p.src.length && p.src[p.pos] === '|') {
    p.pos++;
    branches.push(parseSequence(p, depth, insideGroup));
  }
  const children = branches.map((branch, idx) => {
    const summary = branch.length === 0
      ? `Alternative ${idx + 1} (matches empty string)`
      : `Alternative ${idx + 1}`;
    return makeNode('branch', `#${idx + 1}`, summary, { children: branch });
  });
  return [makeNode('alternation', '|', `Match any one of ${branches.length} alternatives`, { children })];
}

function parseSequence(p, depth, insideGroup) {
  const raw = [];
  while (p.pos < p.src.length) {
    const ch = p.src[p.pos];
    if (ch === '|') break;
    if (ch === ')') {
      if (insideGroup) break;
      throw new RegexSyntaxError(p.pos, "Unmatched closing parenthesis ')'");
    }
    const { node, quantifiable } = parseAtom(p, depth);
    const q = parseQuantifier(p);
    if (q) {
      if (!quantifiable) {
        throw new RegexSyntaxError(p.pos - Array.from(q.token).length, 'Nothing to repeat');
      }
      node.token += q.token;
      node.quantifier = q.token;
      node.summary += `, ${q.desc}`;
      if (p.pos < p.src.length) {
        const next = p.src[p.pos];
        if (next === '*' || next === '+' || next === '?') {
          throw new RegexSyntaxError(p.pos, 'Nothing to repeat');
        }
        if (next === '{') {
          const saved = p.pos;
          const dup = tryBraceQuantifier(p);
          if (dup) throw new RegexSyntaxError(saved, 'Nothing to repeat');
          p.pos = saved;
        }
      }
    }
    raw.push(node);
  }
  return coalesceLiterals(raw);
}

function coalesceLiterals(nodes) {
  if (nodes.length === 0) return [];
  const out = [];
  for (const n of nodes) {
    if (n.kind === 'literal' && !n.quantifier && out.length > 0) {
      const prev = out[out.length - 1];
      if (prev.kind === 'literal' && !prev.quantifier) {
        prev.token += n.token;
        prev.summary = formatLiteralSummary(prev.token);
        continue;
      }
    }
    out.push(n);
  }
  return out;
}

function parseAtom(p, depth) {
  const start = p.pos;
  const ch = p.src[p.pos];
  switch (ch) {
    case '^':
      p.pos++;
      return { node: makeNode('anchor', '^', p.multiline ? 'Start of line' : 'Start of string'), quantifiable: false };
    case '$':
      p.pos++;
      return { node: makeNode('anchor', '$', p.multiline ? 'End of line' : 'End of string'), quantifiable: false };
    case '.':
      p.pos++;
      return {
        node: makeNode('wildcard', '.', p.dotAll ? 'Any character including newlines' : 'Any character except line breaks'),
        quantifiable: true,
      };
    case '*':
    case '+':
    case '?':
      throw new RegexSyntaxError(start, 'Nothing to repeat');
    case '{': {
      const saved = p.pos;
      const q = tryBraceQuantifier(p);
      if (q) throw new RegexSyntaxError(saved, 'Nothing to repeat');
      p.pos = saved;
      if (p.unicode) throw new RegexSyntaxError(start, "Lone quantifier bracket '{'");
      p.pos++;
      return { node: makeNode('literal', '{', formatLiteralSummary('{')), quantifiable: true };
    }
    case '}':
      if (p.unicode) throw new RegexSyntaxError(start, "Lone quantifier bracket '}'");
      p.pos++;
      return { node: makeNode('literal', '}', formatLiteralSummary('}')), quantifiable: true };
    case ']':
      if (p.unicode) throw new RegexSyntaxError(start, "Lone character class bracket ']'");
      p.pos++;
      return { node: makeNode('literal', ']', formatLiteralSummary(']')), quantifiable: true };
    case '[':
      return { node: parseCharClass(p), quantifiable: true };
    case '(':
      return parseGroup(p, depth);
    case '\\':
      return parseEscape(p);
    default:
      p.pos++;
      return { node: makeNode('literal', ch, formatLiteralSummary(ch)), quantifiable: true };
  }
}

function parseGroup(p, depth) {
  const start = p.pos;
  if (depth >= MAX_DEPTH) {
    throw new RegexSyntaxError(start, `Group nesting exceeds maximum depth of ${MAX_DEPTH}`);
  }
  p.pos++; // consume '('

  let header = '(...)';
  let summary = '';
  let groupIndex = 0;
  let groupName = '';
  let quantifiable = true;

  if (p.pos < p.src.length && p.src[p.pos] === '?') {
    p.pos++;
    if (p.pos >= p.src.length) throw new RegexSyntaxError(start, 'Unterminated group');
    const spec = p.src[p.pos];
    if (spec === ':') {
      p.pos++;
      header = '(?:...)';
      summary = 'Non-capturing group';
    } else if (spec === '=') {
      p.pos++;
      header = '(?=...)';
      summary = 'Positive lookahead (asserts what follows matches)';
      quantifiable = false;
    } else if (spec === '!') {
      p.pos++;
      header = '(?!...)';
      summary = 'Negative lookahead (asserts what follows does not match)';
      quantifiable = false;
    } else if (spec === '<') {
      p.pos++;
      if (p.pos >= p.src.length) throw new RegexSyntaxError(start, 'Unterminated group specifier');
      const next = p.src[p.pos];
      if (next === '=') {
        p.pos++;
        header = '(?<=...)';
        summary = 'Positive lookbehind (asserts what precedes matches)';
        quantifiable = false;
      } else if (next === '!') {
        p.pos++;
        header = '(?<!...)';
        summary = 'Negative lookbehind (asserts what precedes does not match)';
        quantifiable = false;
      } else {
        const nameStart = p.pos;
        while (p.pos < p.src.length && p.src[p.pos] !== '>') p.pos++;
        if (p.pos >= p.src.length) throw new RegexSyntaxError(nameStart, 'Unterminated named capture group');
        const name = p.src.slice(nameStart, p.pos).join('');
        p.pos++; // consume '>'
        if (!isValidGroupName(name)) throw new RegexSyntaxError(nameStart, `Invalid capture group name ${quoteText(name)}`);
        if (p.names.has(name)) throw new RegexSyntaxError(nameStart, `Duplicate capture group name ${quoteText(name)}`);
        p.names.add(name);
        p.groupCount++;
        groupIndex = p.groupCount;
        groupName = name;
        header = `(?<${name}>...)`;
        summary = `Named capturing group #${groupIndex} ${quoteText(name)}`;
      }
    } else {
      throw new RegexSyntaxError(p.pos, `Invalid group specifier '(?${spec}'`);
    }
  } else {
    p.groupCount++;
    groupIndex = p.groupCount;
    header = '(...)';
    summary = `Capturing group #${groupIndex}`;
  }

  const children = parseAlternation(p, depth + 1, true);
  if (p.pos >= p.src.length || p.src[p.pos] !== ')') {
    throw new RegexSyntaxError(start, "Unclosed group '('");
  }
  p.pos++; // consume ')'

  return {
    node: makeNode('group', header, summary, { groupIndex, groupName, children }),
    quantifiable,
  };
}

function parseCharClass(p) {
  const start = p.pos;
  p.pos++; // consume '['
  let negated = false;
  if (p.pos < p.src.length && p.src[p.pos] === '^') {
    negated = true;
    p.pos++;
  }

  const items = [];
  let prev = null;
  const flushPrev = () => {
    if (prev) {
      items.push(prev.desc);
      prev = null;
    }
  };

  while (p.pos < p.src.length && p.src[p.pos] !== ']') {
    const itemPos = p.pos;
    if (p.src[p.pos] === '-' && prev && prev.isSingle && p.pos + 1 < p.src.length && p.src[p.pos + 1] !== ']') {
      p.pos++; // consume '-'
      const endPos = p.pos;
      const endAtom = parseClassAtom(p, endPos);
      if (!endAtom.isSingle) {
        if (p.unicode) throw new RegexSyntaxError(itemPos, 'Invalid character class range');
        items.push(prev.desc, describeClassChar(0x2d), endAtom.desc);
        prev = null;
        continue;
      }
      if (prev.cp > endAtom.cp) {
        throw new RegexSyntaxError(
          itemPos,
          `Character class range out of order: ${describeClassChar(prev.cp)}-${describeClassChar(endAtom.cp)}`,
        );
      }
      items.push(`${describeClassChar(prev.cp)} to ${describeClassChar(endAtom.cp)}`);
      prev = null;
      continue;
    }

    flushPrev();
    prev = parseClassAtom(p, itemPos);
  }
  flushPrev();

  if (p.pos >= p.src.length || p.src[p.pos] !== ']') {
    throw new RegexSyntaxError(start, "Unclosed character class '['");
  }
  p.pos++; // consume ']'

  const token = p.src.slice(start, p.pos).join('');
  let summary;
  if (items.length === 0 && negated) summary = 'Any character including newlines';
  else if (items.length === 0) summary = 'Empty character class (matches nothing)';
  else if (negated) summary = `Any character except: ${items.join(', ')}`;
  else summary = `Any character in: ${items.join(', ')}`;
  return makeNode('charclass', token, summary);
}

function parseClassAtom(p, start) {
  if (p.src[p.pos] !== '\\') {
    const ch = p.src[p.pos++];
    const cp = ch.codePointAt(0);
    return { isSingle: true, cp, desc: describeClassChar(cp) };
  }
  p.pos++; // consume '\'
  if (p.pos >= p.src.length) throw new RegexSyntaxError(start, 'Trailing backslash at end of pattern');
  const ch = p.src[p.pos++];
  switch (ch) {
    case 'd': return { isSingle: false, cp: 0, desc: 'digits (0-9)' };
    case 'D': return { isSingle: false, cp: 0, desc: 'non-digits' };
    case 'w': return { isSingle: false, cp: 0, desc: 'word characters' };
    case 'W': return { isSingle: false, cp: 0, desc: 'non-word characters' };
    case 's': return { isSingle: false, cp: 0, desc: 'whitespace' };
    case 'S': return { isSingle: false, cp: 0, desc: 'non-whitespace' };
    case 'b': return { isSingle: true, cp: 0x08, desc: 'backspace' };
    case 'n': return { isSingle: true, cp: 0x0a, desc: 'newline' };
    case 'r': return { isSingle: true, cp: 0x0d, desc: 'carriage return' };
    case 't': return { isSingle: true, cp: 0x09, desc: 'tab' };
    case 'f': return { isSingle: true, cp: 0x0c, desc: 'form feed' };
    case 'v': return { isSingle: true, cp: 0x0b, desc: 'vertical tab' };
    case '0': return { isSingle: true, cp: 0x00, desc: 'null (U+0000)' };
    case 'x': {
      const cp = parseHexEscape(p, start, 2);
      return { isSingle: true, cp, desc: describeClassChar(cp) };
    }
    case 'u': {
      const cp = parseUnicodeEscape(p, start);
      return { isSingle: true, cp, desc: describeClassChar(cp) };
    }
    case 'p':
    case 'P': {
      const prop = parseUnicodeProperty(p, start);
      return { isSingle: false, cp: 0, desc: ch === 'p' ? `Unicode property ${prop}` : `non-Unicode property ${prop}` };
    }
    case 'c': {
      const cp = parseControlEscape(p, start);
      return { isSingle: true, cp, desc: describeClassChar(cp) };
    }
    default: {
      const cp = ch.codePointAt(0);
      return { isSingle: true, cp, desc: describeClassChar(cp) };
    }
  }
}

function parseEscape(p) {
  const start = p.pos;
  p.pos++; // consume '\'
  if (p.pos >= p.src.length) throw new RegexSyntaxError(start, 'Trailing backslash at end of pattern');
  const ch = p.src[p.pos++];
  switch (ch) {
    case 'b': return { node: makeNode('anchor', '\\b', 'Word boundary'), quantifiable: false };
    case 'B': return { node: makeNode('anchor', '\\B', 'Non-word boundary'), quantifiable: false };
    case 'd': return { node: makeNode('shorthand', '\\d', 'Any digit (0-9)'), quantifiable: true };
    case 'D': return { node: makeNode('shorthand', '\\D', 'Any non-digit character'), quantifiable: true };
    case 'w': return { node: makeNode('shorthand', '\\w', 'Any word character (A-Z, a-z, 0-9, _)'), quantifiable: true };
    case 'W': return { node: makeNode('shorthand', '\\W', 'Any non-word character'), quantifiable: true };
    case 's': return { node: makeNode('shorthand', '\\s', 'Any whitespace character'), quantifiable: true };
    case 'S': return { node: makeNode('shorthand', '\\S', 'Any non-whitespace character'), quantifiable: true };
    case 'n': return { node: makeNode('escape', '\\n', 'Newline character'), quantifiable: true };
    case 'r': return { node: makeNode('escape', '\\r', 'Carriage return character'), quantifiable: true };
    case 't': return { node: makeNode('escape', '\\t', 'Tab character'), quantifiable: true };
    case 'f': return { node: makeNode('escape', '\\f', 'Form feed character'), quantifiable: true };
    case 'v': return { node: makeNode('escape', '\\v', 'Vertical tab character'), quantifiable: true };
    case '0': return { node: makeNode('escape', '\\0', 'Null character (U+0000)'), quantifiable: true };
    case '1': case '2': case '3': case '4': case '5': case '6': case '7': case '8': case '9': {
      const numStart = p.pos - 1;
      while (p.pos < p.src.length && isASCIIDigit(p.src[p.pos])) p.pos++;
      const numStr = p.src.slice(numStart, p.pos).join('');
      return {
        node: makeNode('backref', `\\${numStr}`, `Backreference to capturing group #${numStr}`),
        quantifiable: true,
      };
    }
    case 'k': {
      if (p.pos >= p.src.length || p.src[p.pos] !== '<') {
        throw new RegexSyntaxError(start, 'Invalid named backreference (expected \\k<name>)');
      }
      p.pos++; // consume '<'
      const nameStart = p.pos;
      while (p.pos < p.src.length && p.src[p.pos] !== '>') p.pos++;
      if (p.pos >= p.src.length) throw new RegexSyntaxError(start, 'Unterminated named backreference');
      const name = p.src.slice(nameStart, p.pos).join('');
      p.pos++; // consume '>'
      if (!isValidGroupName(name)) throw new RegexSyntaxError(nameStart, `Invalid backreference name ${quoteText(name)}`);
      return {
        node: makeNode('backref', p.src.slice(start, p.pos).join(''), `Backreference to named group ${quoteText(name)}`, { groupName: name }),
        quantifiable: true,
      };
    }
    case 'x': {
      const cp = parseHexEscape(p, start, 2);
      return {
        node: makeNode('escape', p.src.slice(start, p.pos).join(''), formatCodePointSummary('Hex character', cp)),
        quantifiable: true,
      };
    }
    case 'u': {
      const cp = parseUnicodeEscape(p, start);
      return {
        node: makeNode('escape', p.src.slice(start, p.pos).join(''), formatCodePointSummary('Unicode character', cp)),
        quantifiable: true,
      };
    }
    case 'p':
    case 'P': {
      const prop = parseUnicodeProperty(p, start);
      const summary = ch === 'p'
        ? `Any character with Unicode property ${prop}`
        : `Any character without Unicode property ${prop}`;
      return {
        node: makeNode('shorthand', p.src.slice(start, p.pos).join(''), summary),
        quantifiable: true,
      };
    }
    case 'c': {
      const cp = parseControlEscape(p, start);
      const letter = p.src[p.pos - 1].toUpperCase();
      return {
        node: makeNode('escape', p.src.slice(start, p.pos).join(''), `Control character Ctrl+${letter} (U+${hex4(cp)})`),
        quantifiable: true,
      };
    }
    default:
      return {
        node: makeNode('escape', p.src.slice(start, p.pos).join(''), `Escaped literal ${describeLiteralChar(ch)}`),
        quantifiable: true,
      };
  }
}

function parseHexEscape(p, start, width) {
  if (p.pos + width > p.src.length) throw new RegexSyntaxError(start, 'Incomplete hex escape');
  let raw = '';
  for (let i = 0; i < width; i++) {
    const ch = p.src[p.pos + i];
    if (!isASCIIHex(ch)) throw new RegexSyntaxError(start, 'Invalid hex escape');
    raw += ch;
  }
  p.pos += width;
  return parseInt(raw, 16);
}

function parseUnicodeEscape(p, start) {
  if (p.pos < p.src.length && p.src[p.pos] === '{') {
    p.pos++; // consume '{'
    const hexStart = p.pos;
    while (p.pos < p.src.length && p.src[p.pos] !== '}') {
      if (!isASCIIHex(p.src[p.pos])) throw new RegexSyntaxError(start, 'Invalid Unicode escape');
      p.pos++;
    }
    if (p.pos >= p.src.length || p.pos === hexStart) throw new RegexSyntaxError(start, 'Invalid Unicode escape');
    const raw = p.src.slice(hexStart, p.pos).join('');
    p.pos++; // consume '}'
    if (raw.length > 6) throw new RegexSyntaxError(start, 'Unicode code point out of range');
    const val = parseInt(raw, 16);
    if (val > 0x10ffff) throw new RegexSyntaxError(start, 'Unicode code point out of range');
    return val;
  }
  return parseHexEscape(p, start, 4);
}

function parseUnicodeProperty(p, start) {
  if (p.pos >= p.src.length || p.src[p.pos] !== '{') throw new RegexSyntaxError(start, 'Invalid Unicode property escape');
  p.pos++; // consume '{'
  const propStart = p.pos;
  while (p.pos < p.src.length && p.src[p.pos] !== '}') {
    const ch = p.src[p.pos];
    if (!isASCIIAlphaNum(ch) && ch !== '_' && ch !== '=') throw new RegexSyntaxError(start, 'Invalid Unicode property escape');
    p.pos++;
  }
  if (p.pos >= p.src.length || p.pos === propStart) throw new RegexSyntaxError(start, 'Invalid Unicode property escape');
  const prop = p.src.slice(propStart, p.pos).join('');
  p.pos++; // consume '}'
  return prop;
}

function parseControlEscape(p, start) {
  if (p.pos >= p.src.length) throw new RegexSyntaxError(start, 'Invalid control escape');
  const ch = p.src[p.pos];
  if (!((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z'))) {
    throw new RegexSyntaxError(start, 'Invalid control escape (expected \\cA through \\cZ)');
  }
  p.pos++;
  return ch.charCodeAt(0) % 32;
}

function parseQuantifier(p) {
  if (p.pos >= p.src.length) return null;
  let token = '';
  let desc = '';
  const ch = p.src[p.pos];
  if (ch === '*') {
    p.pos++;
    token = '*';
    desc = '0 or more times';
  } else if (ch === '+') {
    p.pos++;
    token = '+';
    desc = '1 or more times';
  } else if (ch === '?') {
    p.pos++;
    token = '?';
    desc = '0 or 1 time (optional)';
  } else if (ch === '{') {
    const brace = tryBraceQuantifier(p);
    if (!brace) return null;
    token = brace.token;
    desc = brace.desc;
  } else {
    return null;
  }
  if (p.pos < p.src.length && p.src[p.pos] === '?') {
    p.pos++;
    token += '?';
    desc += ' (lazy, as few as possible)';
  }
  return { token, desc };
}

function parseQuantifierInt(s, start) {
  if (s.length > 9) throw new RegexSyntaxError(start, 'Quantifier value is too large');
  const val = Number(s);
  if (!Number.isSafeInteger(val) || val > MAX_QUANTIFIER) {
    throw new RegexSyntaxError(start, 'Quantifier value is too large');
  }
  return val;
}

function tryBraceQuantifier(p) {
  const start = p.pos;
  if (start >= p.src.length || p.src[start] !== '{') return null;
  let i = start + 1;
  const minStart = i;
  while (i < p.src.length && isASCIIDigit(p.src[i])) i++;
  if (i === minStart || i >= p.src.length) return null;
  const minStr = p.src.slice(minStart, i).join('');
  let hasComma = false;
  let maxStr = '';
  if (p.src[i] === ',') {
    hasComma = true;
    i++;
    const maxStart = i;
    while (i < p.src.length && isASCIIDigit(p.src[i])) i++;
    maxStr = p.src.slice(maxStart, i).join('');
  }
  if (i >= p.src.length || p.src[i] !== '}') return null;
  i++; // consume '}'

  const minVal = parseQuantifierInt(minStr, start);
  let desc;
  if (!hasComma) {
    desc = `exactly ${minVal} ${pluralTime(minVal)}`;
  } else if (maxStr === '') {
    desc = `${minVal} or more times`;
  } else {
    const maxVal = parseQuantifierInt(maxStr, start);
    if (minVal > maxVal) {
      throw new RegexSyntaxError(start, `Quantifier range out of order: {${minVal},${maxVal}}`);
    }
    desc = minVal === maxVal
      ? `exactly ${minVal} ${pluralTime(minVal)}`
      : `between ${minVal} and ${maxVal} times`;
  }
  p.pos = i;
  return { token: p.src.slice(start, i).join(''), desc };
}

// --- Live JS RegExp matcher and replacer -------------------------------------

// collectGroupNames returns a map of 1-based capture group index -> name from an AST.
function collectGroupNames(nodes, out = new Map()) {
  if (!nodes) return out;
  for (const node of nodes) {
    if (node.kind === 'group' && node.groupIndex && node.groupName) {
      out.set(node.groupIndex, node.groupName);
    }
    if (node.children) collectGroupNames(node.children, out);
  }
  return out;
}

// buildUTF16ToCodePoint maps every UTF-16 code unit offset in s to its Unicode code-point index.
function buildUTF16ToCodePoint(s) {
  const table = new Int32Array(s.length + 1);
  let cp = 0;
  let i = 0;
  while (i < s.length) {
    table[i] = cp;
    const code = s.codePointAt(i);
    if (code > 0xffff) {
      table[i + 1] = cp;
      i += 2;
    } else {
      i += 1;
    }
    cp++;
  }
  table[s.length] = cp;
  return table;
}

function compileJSRegExp(pattern, flags, withIndices) {
  const canonicalFlags = parseFlags(flags);
  if (Array.from(pattern).length > MAX_PATTERN_LENGTH) {
    throw new RegexSyntaxError(MAX_PATTERN_LENGTH, `Pattern exceeds maximum length of ${MAX_PATTERN_LENGTH} characters`);
  }
  const actualFlags = withIndices ? `${canonicalFlags}d` : canonicalFlags;
  try {
    return { re: new RegExp(pattern, actualFlags), flags: canonicalFlags };
  } catch (err) {
    if (withIndices) {
      // Fallback if an older engine lacks the /d hasIndices flag.
      try {
        return { re: new RegExp(pattern, canonicalFlags), flags: canonicalFlags };
      } catch (inner) {
        throw new RegexSyntaxError(-1, inner.message);
      }
    }
    throw new RegexSyntaxError(-1, err.message);
  }
}

// testRegex runs pattern with flags against input using JS RegExp, guarding
// against zero-width infinite loops and capping output at MAX_MATCHES.
export function testRegex(pattern, flags, input) {
  const ast = explain(pattern, flags);
  const groupNames = collectGroupNames(ast.tokens);
  const { re, flags: canonicalFlags } = compileJSRegExp(pattern, ast.flags, true);
  const global = canonicalFlags.includes('g');
  const unicode = canonicalFlags.includes('u');
  const u16ToCP = buildUTF16ToCodePoint(input);

  const matches = [];
  let truncated = false;

  if (!global) {
    const m = re.exec(input);
    if (m) matches.push(buildMatchRecord(m, 1, ast.groupCount, groupNames, u16ToCP));
  } else {
    re.lastIndex = 0;
    while (true) {
      const m = re.exec(input);
      if (!m) break;
      if (matches.length >= MAX_MATCHES) {
        truncated = true;
        break;
      }
      matches.push(buildMatchRecord(m, matches.length + 1, ast.groupCount, groupNames, u16ToCP));
      if (m[0].length === 0) {
        // Advance past zero-width match to guarantee termination.
        if (re.lastIndex >= input.length) break;
        const step = unicode && input.codePointAt(re.lastIndex) > 0xffff ? 2 : 1;
        re.lastIndex += step;
      }
    }
  }

  return {
    flags: canonicalFlags,
    matches,
    totalCount: matches.length,
    truncated,
    groupCount: ast.groupCount,
  };
}

function buildMatchRecord(m, index, groupCount, groupNames, u16ToCP) {
  const u16Start = m.index;
  const u16End = u16Start + m[0].length;
  const groups = [];
  for (let g = 1; g <= groupCount; g++) {
    const val = m[g];
    const name = groupNames.get(g) || '';
    const idxRange = m.indices?.[g];
    const matched = val !== undefined;
    const item = {
      index: g,
      matched,
      value: matched ? val : '',
      start: matched && idxRange ? u16ToCP[idxRange[0]] : -1,
      end: matched && idxRange ? u16ToCP[idxRange[1]] : -1,
      u16Start: matched && idxRange ? idxRange[0] : -1,
      u16End: matched && idxRange ? idxRange[1] : -1,
    };
    if (name) item.name = name;
    groups.push(item);
  }
  return {
    index,
    start: u16ToCP[u16Start],
    end: u16ToCP[u16End],
    u16Start,
    u16End,
    value: m[0],
    groups,
  };
}

// replaceRegex applies a JS replacement template against input and reports the
// replaced text along with the exact number of replacements performed.
export function replaceRegex(pattern, flags, input, template) {
  const ast = explain(pattern, flags);
  const { re, flags: canonicalFlags } = compileJSRegExp(pattern, ast.flags, false);
  const global = canonicalFlags.includes('g');
  const unicode = canonicalFlags.includes('u');

  // Count replacements safely without infinite loops on zero-width patterns.
  let replacements = 0;
  if (!global) {
    if (re.exec(input)) replacements = 1;
  } else {
    re.lastIndex = 0;
    while (true) {
      const m = re.exec(input);
      if (!m) break;
      replacements++;
      if (m[0].length === 0) {
        if (re.lastIndex >= input.length) break;
        const step = unicode && input.codePointAt(re.lastIndex) > 0xffff ? 2 : 1;
        re.lastIndex += step;
      }
    }
  }
  re.lastIndex = 0;
  const output = replacements > 0 ? input.replace(re, template) : input;
  return { flags: canonicalFlags, output, replacements };
}

// --- Highlight builder (DOM nodes only, no inline styles) --------------------

// buildHighlightSegments splits a match into non-overlapping UTF-16 sub-spans
// annotated with their innermost capturing group index (0 = match background only).
function buildMatchSpans(match) {
  const start = match.u16Start;
  const end = match.u16End;
  if (start === end) return [];

  const points = new Set([start, end]);
  const validGroups = [];
  for (const g of match.groups) {
    if (g.matched && g.u16Start >= start && g.u16End <= end && g.u16Start < g.u16End) {
      validGroups.push(g);
      points.add(g.u16Start);
      points.add(g.u16End);
    }
  }
  const sorted = Array.from(points).sort((a, b) => a - b);
  const spans = [];
  for (let i = 0; i < sorted.length - 1; i++) {
    const a = sorted[i];
    const b = sorted[i + 1];
    // Choose the innermost (narrowest, or highest index on tie) capturing group.
    let best = null;
    for (const g of validGroups) {
      if (g.u16Start <= a && g.u16End >= b) {
        if (!best || (g.u16End - g.u16Start) <= (best.u16End - best.u16Start)) {
          best = g;
        }
      }
    }
    spans.push({ start: a, end: b, group: best });
  }
  return spans;
}

// --- Page wiring -------------------------------------------------------------

const utf8Length = (text) => new TextEncoder().encode(text).length;
const lineCount = (text) => (text === '' ? 0 : text.split('\n').length);

function formatSize(text, formatBytes) {
  const lines = lineCount(text);
  return `${lines} ${lines === 1 ? 'line' : 'lines'} · ${formatBytes(utf8Length(text))}`;
}

function formatErrorSnippet(pattern, offset) {
  const chars = Array.from(pattern);
  const width = 80;
  let winStart = 0;
  let caret = Math.max(0, Math.min(offset, chars.length));
  if (chars.length > width) {
    winStart = Math.max(0, Math.min(caret - Math.floor(width / 2), chars.length - width));
    caret -= winStart;
  }
  const slice = chars.slice(winStart, winStart + width).join('');
  const prefix = winStart > 0 ? '…/' : '/';
  const suffix = winStart + width < chars.length ? '/…' : '/';
  return {
    line: `${prefix}${slice}${suffix}`,
    caret: ' '.repeat(Array.from(prefix).length + caret) + '^',
  };
}

export function init(lu) {
  const { $, $$, el, formatBytes, copyText, setStatus, bindTabs } = lu;

  const presetEl = $('#rx-preset');
  const sampleBtn = $('#rx-sample');
  const copyPatternBtn = $('#rx-copy-pattern');
  const clearBtn = $('#rx-clear');
  const patternEl = $('#rx-pattern');
  const flagsReadoutEl = $('#rx-flags-readout');
  const flagButtons = $$('[data-flag]');
  const validityEl = $('#rx-validity');
  const statMatchesEl = $('#rx-stat-matches');
  const statGroupsEl = $('#rx-stat-groups');
  const statFlagsEl = $('#rx-stat-flags');
  const statusEl = $('#rx-status');
  const snippetEl = $('#rx-snippet');
  const inputEl = $('#rx-input');
  const inputSizeEl = $('#rx-input-size');
  const highlightNoteEl = $('#rx-highlight-note');
  const highlightEl = $('#rx-highlight');
  const matchesSummaryEl = $('#rx-matches-summary');
  const copyMatchesBtn = $('#rx-copy-matches');
  const matchesEl = $('#rx-matches');
  const replaceEl = $('#rx-replace');
  const replaceCountEl = $('#rx-replace-count');
  const replaceOutputEl = $('#rx-replace-output');
  const explainFlagsEl = $('#rx-explain-flags');
  const explainEl = $('#rx-explain');

  let activeFlags = new Set(['g']);
  let lastMatches = [];

  const currentFlags = () => SUPPORTED_FLAGS.map((f) => f.flag).filter((f) => activeFlags.has(f)).join('');

  function syncFlagButtons() {
    for (const btn of flagButtons) {
      btn.setAttribute('aria-pressed', String(activeFlags.has(btn.dataset.flag)));
    }
    const flags = currentFlags();
    flagsReadoutEl.textContent = flags ? `Flags: ${flags}` : 'Flags: none';
    statFlagsEl.textContent = flags ? `/${flags}` : 'none';
  }

  function setFlags(flagStr) {
    activeFlags = new Set(Array.from(flagStr));
    syncFlagButtons();
  }

  function renderHighlight(input, matches, truncated) {
    if (input === '') {
      highlightEl.replaceChildren(el('p', { class: 'rx-empty', text: 'Enter a test string to see live highlighted matches.' }));
      highlightNoteEl.textContent = '0 matches';
      return;
    }
    if (matches.length === 0) {
      highlightEl.replaceChildren(document.createTextNode(input));
      highlightNoteEl.textContent = '0 matches';
      return;
    }

    const frag = document.createDocumentFragment();
    let cursor = 0;

    for (let i = 0; i < matches.length; i++) {
      const m = matches[i];
      if (m.u16Start > cursor) {
        frag.append(document.createTextNode(input.slice(cursor, m.u16Start)));
      }
      if (m.u16Start === m.u16End) {
        frag.append(el('span', {
          class: 'rx-hl-empty',
          title: `Match #${m.index} (zero-width at ${m.start})`,
          'aria-label': `Zero-width match ${m.index} at position ${m.start}`,
        }));
      } else {
        const markProps = i % 2 === 0
          ? { class: 'rx-hl-a', title: `Match #${m.index} (${m.start}–${m.end})` }
          : { class: 'rx-hl-b', title: `Match #${m.index} (${m.start}–${m.end})` };
        const mark = el('mark', markProps);
        const spans = buildMatchSpans(m);
        for (const sp of spans) {
          const slice = input.slice(sp.start, sp.end);
          if (!sp.group) {
            mark.append(document.createTextNode(slice));
          } else {
            const gMod = (sp.group.index - 1) % 3;
            const gTitle = sp.group.name
              ? `Match #${m.index} · Group #${sp.group.index} (${sp.group.name})`
              : `Match #${m.index} · Group #${sp.group.index}`;
            const gProps = gMod === 0
              ? { class: 'rx-grp-1', title: gTitle, text: slice }
              : gMod === 1
                ? { class: 'rx-grp-2', title: gTitle, text: slice }
                : { class: 'rx-grp-3', title: gTitle, text: slice };
            mark.append(el('span', gProps));
          }
        }
        frag.append(mark);
      }
      cursor = Math.max(cursor, m.u16End);
    }

    if (cursor < input.length) {
      frag.append(document.createTextNode(input.slice(cursor)));
    }
    highlightEl.replaceChildren(frag);
    highlightNoteEl.textContent = truncated
      ? `${matches.length}+ matches (first ${MAX_MATCHES} highlighted)`
      : `${matches.length} ${matches.length === 1 ? 'match' : 'matches'}`;
  }

  function renderMatchesPanel(matches, truncated) {
    if (matches.length === 0) {
      matchesSummaryEl.textContent = '0 matches';
      copyMatchesBtn.disabled = true;
      matchesEl.replaceChildren(el('p', { class: 'rx-empty', text: 'No matches found for this pattern and test string.' }));
      return;
    }

    matchesSummaryEl.textContent = truncated
      ? `Showing first ${MAX_MATCHES} matches (more exist)`
      : `${matches.length} ${matches.length === 1 ? 'match' : 'matches'}`;
    copyMatchesBtn.disabled = false;

    const frag = document.createDocumentFragment();
    for (const m of matches) {
      const len = m.end - m.start;
      const copyBtn = el('button', {
        type: 'button',
        class: 'btn btn-secondary rx-copy-sm',
        text: 'Copy',
        'aria-label': `Copy match ${m.index}`,
        on: { click: () => copyText(m.value, copyBtn) },
      });
      const card = el('div', { class: 'rx-match-card' },
        el('div', { class: 'rx-match-head' },
          el('span', { class: 'rx-match-idx', text: `#${m.index}` }),
          el('span', { class: 'rx-match-range', text: `${m.start}–${m.end} (${len} ${len === 1 ? 'char' : 'chars'})` }),
          copyBtn,
        ),
        el('code', { class: 'rx-match-val', text: m.value === '' ? '(empty match)' : m.value }),
      );

      if (m.groups.length > 0) {
        const groupList = el('div', { class: 'rx-groups' });
        for (const g of m.groups) {
          const tagLabel = g.name ? `$${g.index} · ${g.name}` : `$${g.index}`;
          const gCopyBtn = g.matched ? el('button', {
            type: 'button',
            class: 'btn btn-secondary rx-copy-sm',
            text: 'Copy',
            'aria-label': `Copy group ${g.index}${g.name ? ` (${g.name})` : ''} of match ${m.index}`,
            on: { click: () => copyText(g.value, gCopyBtn) },
          }) : null;
          groupList.append(el('div', { class: 'rx-group-row' },
            el('span', { class: 'rx-group-tag', text: tagLabel }),
            g.matched
              ? el('code', { class: 'rx-group-val', text: g.value === '' ? '(empty)' : g.value })
              : el('span', { class: 'rx-unmatched', text: '(unmatched)' }),
            gCopyBtn,
          ));
        }
        card.append(groupList);
      }
      frag.append(card);
    }
    matchesEl.replaceChildren(frag);
  }

  function renderExplainTree(nodes) {
    const list = el('ul', { class: 'rx-tree' });
    for (const node of nodes) {
      const row = el('div', { class: 'rx-node-row' },
        el('code', { class: 'rx-tok', data: { kind: node.kind }, text: node.token }),
        el('span', { class: 'rx-node-desc', text: node.summary }),
        node.quantifier ? el('span', { class: 'rx-quant', text: node.quantifier }) : null,
      );
      const item = el('li', { class: 'rx-node' }, row);
      if (node.children && node.children.length > 0) {
        item.append(renderExplainTree(node.children));
      }
      list.append(item);
    }
    return list;
  }

  function renderExplainPanel(exp) {
    if (exp.flagNotes.length > 0) {
      const frag = document.createDocumentFragment();
      for (const f of exp.flagNotes) {
        frag.append(el('div', { class: 'rx-flag-item' },
          el('span', { class: 'rx-flag-badge', text: f.flag }),
          el('span', { text: `${f.label}: ${f.description}` }),
        ));
      }
      explainFlagsEl.replaceChildren(frag);
      explainFlagsEl.hidden = false;
    } else {
      explainFlagsEl.replaceChildren();
      explainFlagsEl.hidden = true;
    }

    if (exp.tokens.length === 0) {
      explainEl.replaceChildren(el('p', { class: 'rx-empty', text: 'Empty pattern matches the empty string.' }));
      return;
    }
    explainEl.replaceChildren(renderExplainTree(exp.tokens));
  }

  function resetInvalid(err, pattern) {
    lastMatches = [];
    validityEl.dataset.state = 'invalid';
    validityEl.textContent = 'Invalid';
    statMatchesEl.textContent = '–';
    statGroupsEl.textContent = '–';
    setStatus(statusEl, err instanceof RegexSyntaxError ? err.message : String(err.message || err), 'error');

    if (err instanceof RegexSyntaxError && err.offset >= 0 && pattern.length > 0) {
      const snip = formatErrorSnippet(pattern, err.offset);
      snippetEl.replaceChildren(
        el('span', { class: 'rx-snippet-line', text: snip.line }),
        el('span', { class: 'rx-snippet-caret', text: snip.caret }),
      );
      snippetEl.hidden = false;
    } else {
      snippetEl.replaceChildren();
      snippetEl.hidden = true;
    }

    highlightNoteEl.textContent = '–';
    highlightEl.replaceChildren(el('p', { class: 'rx-empty', text: 'Fix the regular expression error to preview matches.' }));
    matchesSummaryEl.textContent = '–';
    copyMatchesBtn.disabled = true;
    matchesEl.replaceChildren(el('p', { class: 'rx-empty', text: 'Fix the regular expression error to inspect matches.' }));
    replaceOutputEl.value = '';
    replaceCountEl.textContent = '–';
    explainFlagsEl.replaceChildren();
    explainFlagsEl.hidden = true;
    explainEl.replaceChildren(el('p', { class: 'rx-empty', text: 'Fix the regular expression error to view the explanation.' }));
  }

  function resetEmpty(input) {
    lastMatches = [];
    validityEl.dataset.state = 'empty';
    validityEl.textContent = 'Empty';
    statMatchesEl.textContent = '–';
    statGroupsEl.textContent = '–';
    setStatus(statusEl, '');
    snippetEl.replaceChildren();
    snippetEl.hidden = true;

    highlightNoteEl.textContent = '0 matches';
    highlightEl.replaceChildren(
      input === ''
        ? el('p', { class: 'rx-empty', text: 'Enter a pattern and test string, or load a sample.' })
        : document.createTextNode(input),
    );
    matchesSummaryEl.textContent = 'No matches';
    copyMatchesBtn.disabled = true;
    matchesEl.replaceChildren(el('p', { class: 'rx-empty', text: 'Enter a regular expression above to list matches and capture groups.' }));
    replaceOutputEl.value = input;
    replaceCountEl.textContent = '–';
    explainFlagsEl.replaceChildren();
    explainFlagsEl.hidden = true;
    explainEl.replaceChildren(el('p', { class: 'rx-empty', text: 'Enter a regular expression above for a step-by-step plain-English breakdown.' }));
  }

  function update() {
    const pattern = patternEl.value;
    const input = inputEl.value;
    const flags = currentFlags();
    inputSizeEl.textContent = formatSize(input, formatBytes);

    if (pattern === '') {
      resetEmpty(input);
      return;
    }

    let exp;
    let matchRes;
    let repRes;
    try {
      exp = explain(pattern, flags);
      matchRes = testRegex(pattern, flags, input);
      repRes = replaceRegex(pattern, flags, input, replaceEl.value);
    } catch (err) {
      resetInvalid(err, pattern);
      return;
    }

    lastMatches = matchRes.matches;
    snippetEl.replaceChildren();
    snippetEl.hidden = true;

    validityEl.dataset.state = matchRes.truncated ? 'warn' : 'valid';
    validityEl.textContent = matchRes.truncated ? 'Capped' : 'Valid';
    statMatchesEl.textContent = matchRes.truncated ? `${MAX_MATCHES}+` : String(matchRes.totalCount);
    statGroupsEl.textContent = String(matchRes.groupCount);

    if (matchRes.truncated) {
      setStatus(statusEl, `Displayed first ${MAX_MATCHES} matches to keep the page responsive; more matches exist.`, 'warn');
    } else {
      setStatus(statusEl, '');
    }

    renderHighlight(input, matchRes.matches, matchRes.truncated);
    renderMatchesPanel(matchRes.matches, matchRes.truncated);
    replaceOutputEl.value = repRes.output;
    replaceCountEl.textContent = `${repRes.replacements} ${repRes.replacements === 1 ? 'replacement' : 'replacements'}`;
    renderExplainPanel(exp);
  }

  function loadSample(id) {
    const sample = SAMPLES.find((s) => s.id === id) || SAMPLES[0];
    presetEl.value = sample.id;
    patternEl.value = sample.pattern;
    setFlags(sample.flags);
    inputEl.value = sample.input;
    replaceEl.value = sample.replacement;
    update();
  }

  bindTabs($('.tab-group'));

  for (const btn of flagButtons) {
    btn.addEventListener('click', () => {
      const f = btn.dataset.flag;
      if (activeFlags.has(f)) activeFlags.delete(f);
      else activeFlags.add(f);
      syncFlagButtons();
      update();
    });
  }

  patternEl.addEventListener('input', update);
  inputEl.addEventListener('input', update);
  replaceEl.addEventListener('input', update);

  presetEl.addEventListener('change', () => loadSample(presetEl.value));
  sampleBtn.addEventListener('click', () => loadSample(presetEl.value));

  copyPatternBtn.addEventListener('click', () => {
    const pattern = patternEl.value;
    if (!pattern) return;
    copyText(`/${pattern}/${currentFlags()}`, copyPatternBtn);
  });

  copyMatchesBtn.addEventListener('click', () => {
    if (lastMatches.length === 0) return;
    copyText(lastMatches.map((m) => m.value).join('\n'), copyMatchesBtn);
  });

  clearBtn.addEventListener('click', () => {
    patternEl.value = '';
    inputEl.value = '';
    replaceEl.value = '';
    setFlags('g');
    update();
    patternEl.focus();
  });

  syncFlagButtons();
  update();
}

export const mcp = {
  test: ({ pattern, flags = '', text = '' } = {}) => {
    if (typeof pattern !== 'string' || pattern === '') throw new Error('pattern is required');
    return testRegex(pattern, flags, text);
  },
  replace: ({ pattern, flags = '', text = '', template = '' } = {}) => {
    if (typeof pattern !== 'string' || pattern === '') throw new Error('pattern is required');
    return replaceRegex(pattern, flags, text, template);
  },
  explain: ({ pattern, flags = '' } = {}) => {
    if (typeof pattern !== 'string' || pattern === '') throw new Error('pattern is required');
    return explain(pattern, flags);
  },
};
