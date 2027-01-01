// SQL Formatter & Minifier: browser engine (mirrors pkg/tools/sqlfmt) and UI.

export const MAX_INPUT_BYTES = 1 << 20;

export const DIALECTS = [
  { id: 'standard', label: 'Standard SQL' },
  { id: 'postgresql', label: 'PostgreSQL' },
  { id: 'mysql', label: 'MySQL' },
  { id: 'sqlite', label: 'SQLite' },
];

export const MODES = [
  { id: 'format', label: 'Format (Pretty)' },
  { id: 'minify', label: 'Minify' },
];

export const KEYWORD_CASES = [
  { id: 'upper', label: 'UPPERCASE' },
  { id: 'lower', label: 'lowercase' },
  { id: 'preserve', label: 'Preserve' },
];

export const INDENTS = [
  { id: '2', label: '2 spaces' },
  { id: '4', label: '4 spaces' },
  { id: 'tab', label: 'Tabs' },
];

export const SAMPLES = [
  {
    id: 'cte-analytics',
    label: 'CTE + Join Analytics',
    dialect: 'standard',
    sql: "-- Monthly active orders summary\nwith active_orders as (select o.id, o.customer_id, o.total_cents, o.created_at from orders o where o.status in ('paid', 'shipped') and o.created_at between '2026-01-01' and '2026-12-31') select c.id, c.email, count(a.id) as order_count, sum(a.total_cents) / 100.0 as revenue_usd /* USD total */ from customers c inner join active_orders a on a.customer_id = c.id where c.country = 'US' and c.email not like '%@example.test' group by c.id, c.email having count(a.id) >= 2 order by revenue_usd desc, c.id asc limit 25;",
  },
  {
    id: 'pg-dollar',
    label: 'PostgreSQL DDL + Dollar Quote',
    dialect: 'postgresql',
    sql: `create table if not exists audit_events (id bigserial primary key, actor text not null, payload jsonb not null default '{}'::jsonb, note text default $$contains 'quotes' and -- not a comment$$, created_at timestamptz not null default now()); insert into audit_events (actor, payload, note) values ('ops', '{"ok":true}'::jsonb, $msg$deploy "v0.6.0" complete$msg$) returning id, created_at;`,
  },
  {
    id: 'mysql-upsert',
    label: 'MySQL Backticks + Update',
    dialect: 'mysql',
    sql: "select `u`.`id`, `u`.`display_name`, coalesce(`p`.`tier`, 'free') as `plan` from `users` as `u` left join `plans` as `p` on `p`.`user_id` = `u`.`id` where `u`.`note` <> 'don\\'t touch /* keep */' order by `u`.`id` desc limit 10; update `users` set `last_seen` = now(), `active` = 1 where `id` = 42;",
  },
];

export class SqlSyntaxError extends Error {
  constructor(detail, offset = 0, line = 0, column = 0) {
    super(line > 0 && column > 0 ? `${detail} (line ${line}, column ${column})` : detail);
    this.name = 'SqlSyntaxError';
    this.detail = detail;
    this.offset = offset;
    this.line = line;
    this.column = column;
  }
}

const TOK_WORD = 0;
const TOK_NUMBER = 1;
const TOK_STRING = 2;
const TOK_QUOTED_IDENT = 3;
const TOK_PARAM = 4;
const TOK_LINE_COMMENT = 5;
const TOK_BLOCK_COMMENT = 6;
const TOK_OPERATOR = 7;
const TOK_PUNCT = 8;

const PAREN_SPACE_KEYWORDS = new Set([
  'AS', 'IN', 'NOT', 'AND', 'OR', 'WHERE', 'HAVING', 'ON', 'FROM', 'JOIN',
  'SELECT', 'VALUES', 'SET', 'USING', 'CASE', 'WHEN', 'THEN', 'ELSE', 'CHECK',
  'OVER', 'TABLE', 'INTO', 'RETURNING', 'EXISTS',
]);

const SQL_KEYWORDS = new Set([
  'ADD', 'ALL', 'ALTER', 'ANALYZE', 'AND', 'ANY', 'AS', 'ASC', 'AUTO_INCREMENT', 'AUTOINCREMENT',
  'BEGIN', 'BETWEEN', 'BIGINT', 'BIGSERIAL', 'BLOB', 'BOOL', 'BOOLEAN', 'BY', 'BYTEA', 'CASCADE',
  'CASE', 'CAST', 'CHAR', 'CHARACTER', 'CHECK', 'COALESCE', 'COLLATE', 'COLUMN', 'COMMIT', 'CONFLICT',
  'CONSTRAINT', 'CREATE', 'CROSS', 'CURRENT_DATE', 'CURRENT_TIME', 'CURRENT_TIMESTAMP', 'DATE', 'DECIMAL',
  'DEFAULT', 'DELETE', 'DESC', 'DISTINCT', 'DO', 'DOUBLE', 'DROP', 'ELSE', 'END', 'ESCAPE',
  'EXCEPT', 'EXISTS', 'EXPLAIN', 'FALSE', 'FETCH', 'FILTER', 'FIRST', 'FLOAT', 'FOREIGN', 'FROM',
  'FULL', 'GRANT', 'GROUP', 'HAVING', 'IF', 'ILIKE', 'IN', 'INDEX', 'INNER', 'INSERT',
  'INT', 'INTEGER', 'INTERSECT', 'INTO', 'IS', 'JOIN', 'JSON', 'JSONB', 'KEY', 'LAST',
  'LATERAL', 'LEFT', 'LIKE', 'LIMIT', 'MATCHED', 'MERGE', 'NATURAL', 'NEXT', 'NOT', 'NOTHING',
  'NULL', 'NULLIF', 'NULLS', 'NUMERIC', 'OFFSET', 'ON', 'ONLY', 'OR', 'ORDER', 'OUTER',
  'OVER', 'PARTITION', 'PRIMARY', 'REAL', 'RECURSIVE', 'REFERENCES', 'REPLACE', 'RESTRICT', 'RETURNING',
  'REVOKE', 'RIGHT', 'ROLLBACK', 'ROW', 'ROWS', 'SELECT', 'SERIAL', 'SET', 'SIMILAR', 'SMALLINT',
  'SOME', 'TABLE', 'TEMP', 'TEMPORARY', 'TEXT', 'THEN', 'TIME', 'TIMESTAMP', 'TIMESTAMPTZ', 'TINYINT',
  'TO', 'TRANSACTION', 'TRUE', 'TRUNCATE', 'UNION', 'UNIQUE', 'UPDATE', 'USING', 'UUID', 'VALUES',
  'VARCHAR', 'VIEW', 'WHEN', 'WHERE', 'WINDOW', 'WITH',
]);

const MULTI_CLAUSES = [
  { words: ['LEFT', 'OUTER', 'JOIN'], clause: 'JOIN' },
  { words: ['RIGHT', 'OUTER', 'JOIN'], clause: 'JOIN' },
  { words: ['FULL', 'OUTER', 'JOIN'], clause: 'JOIN' },
  { words: ['INNER', 'JOIN'], clause: 'JOIN' },
  { words: ['LEFT', 'JOIN'], clause: 'JOIN' },
  { words: ['RIGHT', 'JOIN'], clause: 'JOIN' },
  { words: ['FULL', 'JOIN'], clause: 'JOIN' },
  { words: ['CROSS', 'JOIN'], clause: 'JOIN' },
  { words: ['NATURAL', 'JOIN'], clause: 'JOIN' },
  { words: ['GROUP', 'BY'], clause: 'GROUP_BY' },
  { words: ['ORDER', 'BY'], clause: 'ORDER_BY' },
  { words: ['INSERT', 'INTO'], clause: 'INSERT' },
  { words: ['ON', 'CONFLICT'], clause: 'ON_CONFLICT' },
  { words: ['CREATE', 'TEMPORARY', 'TABLE'], clause: 'CREATE_TABLE' },
  { words: ['CREATE', 'TEMP', 'TABLE'], clause: 'CREATE_TABLE' },
  { words: ['CREATE', 'TABLE'], clause: 'CREATE_TABLE' },
];

const encoder = new TextEncoder();
const utf8Len = (s) => encoder.encode(s).length;

function isAsciiAlpha(c) {
  return (c >= 97 && c <= 122) || (c >= 65 && c <= 90) || c === 95;
}

function isAsciiDigit(c) {
  return c >= 48 && c <= 57;
}

function isIdentPart(c) {
  return isAsciiAlpha(c) || isAsciiDigit(c) || c === 36;
}

function isSpace(c) {
  return c === 32 || c === 9 || c === 10 || c === 13 || c === 12;
}

function isHexDigit(c) {
  return isAsciiDigit(c) || (c >= 97 && c <= 102) || (c >= 65 && c <= 70);
}

function parseDollarTag(s, pos) {
  if (pos >= s.length || s.charCodeAt(pos) !== 36) return null;
  let j = pos + 1;
  if (j < s.length && s.charCodeAt(j) === 36) return '$$';
  if (j >= s.length || !isAsciiAlpha(s.charCodeAt(j))) return null;
  j++;
  while (j < s.length && (isAsciiAlpha(s.charCodeAt(j)) || isAsciiDigit(s.charCodeAt(j)))) j++;
  if (j < s.length && s.charCodeAt(j) === 36) return s.slice(pos, j + 1);
  return null;
}

function tokenize(input, dialect) {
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
    if (isSpace(c)) {
      advance(1);
      continue;
    }

    const startOff = i;
    const startLine = line;
    const startCol = col;

    // -- line comment
    if (c === 45 && i + 1 < n && input.charCodeAt(i + 1) === 45) {
      advance(2);
      while (i < n && input.charCodeAt(i) !== 10) advance(1);
      const raw = input.slice(startOff, i).replace(/\r+$/, '');
      tokens.push({ kind: TOK_LINE_COMMENT, raw, upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // MySQL # line comment
    if (dialect === 'mysql' && c === 35) {
      advance(1);
      while (i < n && input.charCodeAt(i) !== 10) advance(1);
      const raw = input.slice(startOff, i).replace(/\r+$/, '');
      tokens.push({ kind: TOK_LINE_COMMENT, raw, upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // /* block comment */
    if (c === 47 && i + 1 < n && input.charCodeAt(i + 1) === 42) {
      advance(2);
      let depth = 1;
      while (i < n && depth > 0) {
        if (dialect === 'postgresql' && input.charCodeAt(i) === 47 && i + 1 < n && input.charCodeAt(i + 1) === 42) {
          depth++;
          advance(2);
          continue;
        }
        if (input.charCodeAt(i) === 42 && i + 1 < n && input.charCodeAt(i + 1) === 47) {
          depth--;
          advance(2);
          continue;
        }
        advance(1);
      }
      if (depth > 0) {
        throw new SqlSyntaxError('unclosed block comment', startOff, startLine, startCol);
      }
      tokens.push({ kind: TOK_BLOCK_COMMENT, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Prefixed strings E'...', N'...', B'...', X'...'
    if (
      (c === 69 || c === 101 || c === 78 || c === 110 || c === 66 || c === 98 || c === 88 || c === 120) &&
      i + 1 < n && input.charCodeAt(i + 1) === 39
    ) {
      const allowBackslash = (c === 69 || c === 101) || dialect === 'mysql';
      advance(2);
      let closed = false;
      while (i < n) {
        if (allowBackslash && input.charCodeAt(i) === 92 && i + 1 < n) {
          advance(2);
          continue;
        }
        if (input.charCodeAt(i) === 39) {
          if (i + 1 < n && input.charCodeAt(i + 1) === 39) {
            advance(2);
            continue;
          }
          advance(1);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) {
        throw new SqlSyntaxError('unclosed single-quoted string', startOff, startLine, startCol);
      }
      tokens.push({ kind: TOK_STRING, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Single-quoted string
    if (c === 39) {
      const allowBackslash = dialect === 'mysql';
      advance(1);
      let closed = false;
      while (i < n) {
        if (allowBackslash && input.charCodeAt(i) === 92 && i + 1 < n) {
          advance(2);
          continue;
        }
        if (input.charCodeAt(i) === 39) {
          if (i + 1 < n && input.charCodeAt(i + 1) === 39) {
            advance(2);
            continue;
          }
          advance(1);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) {
        throw new SqlSyntaxError('unclosed single-quoted string', startOff, startLine, startCol);
      }
      tokens.push({ kind: TOK_STRING, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Double-quoted identifier
    if (c === 34) {
      const allowBackslash = dialect === 'mysql';
      advance(1);
      let closed = false;
      while (i < n) {
        if (allowBackslash && input.charCodeAt(i) === 92 && i + 1 < n) {
          advance(2);
          continue;
        }
        if (input.charCodeAt(i) === 34) {
          if (i + 1 < n && input.charCodeAt(i + 1) === 34) {
            advance(2);
            continue;
          }
          advance(1);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) {
        throw new SqlSyntaxError('unclosed double-quoted identifier', startOff, startLine, startCol);
      }
      tokens.push({ kind: TOK_QUOTED_IDENT, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Backtick-quoted identifier
    if (c === 96) {
      advance(1);
      let closed = false;
      while (i < n) {
        if (input.charCodeAt(i) === 96) {
          if (i + 1 < n && input.charCodeAt(i + 1) === 96) {
            advance(2);
            continue;
          }
          advance(1);
          closed = true;
          break;
        }
        advance(1);
      }
      if (!closed) {
        throw new SqlSyntaxError('unclosed backtick-quoted identifier', startOff, startLine, startCol);
      }
      tokens.push({ kind: TOK_QUOTED_IDENT, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Dollar-quoted string or $1 parameter
    if (c === 36) {
      const tag = parseDollarTag(input, i);
      if (tag !== null) {
        advance(tag.length);
        const endIdx = input.indexOf(tag, i);
        if (endIdx < 0) {
          throw new SqlSyntaxError(`unclosed dollar-quoted string (${tag})`, startOff, startLine, startCol);
        }
        advance(endIdx - i + tag.length);
        tokens.push({ kind: TOK_STRING, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
        continue;
      }
      if (i + 1 < n && isAsciiDigit(input.charCodeAt(i + 1))) {
        advance(2);
        while (i < n && isAsciiDigit(input.charCodeAt(i))) advance(1);
        tokens.push({ kind: TOK_PARAM, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
        continue;
      }
    }

    // ? parameter or PostgreSQL ?| / ?&
    if (c === 63) {
      if (dialect === 'postgresql' && i + 1 < n && (input.charCodeAt(i + 1) === 124 || input.charCodeAt(i + 1) === 38)) {
        advance(2);
        tokens.push({ kind: TOK_OPERATOR, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
        continue;
      }
      advance(1);
      tokens.push({ kind: TOK_PARAM, raw: '?', upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // :: and :=
    if (c === 58 && i + 1 < n && input.charCodeAt(i + 1) === 58) {
      advance(2);
      tokens.push({ kind: TOK_OPERATOR, raw: '::', upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }
    if (c === 58 && i + 1 < n && input.charCodeAt(i + 1) === 61) {
      advance(2);
      tokens.push({ kind: TOK_OPERATOR, raw: ':=', upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // :name / @name parameter
    if ((c === 58 || c === 64) && i + 1 < n && isAsciiAlpha(input.charCodeAt(i + 1))) {
      advance(2);
      while (i < n && (isAsciiAlpha(input.charCodeAt(i)) || isAsciiDigit(input.charCodeAt(i)))) advance(1);
      tokens.push({ kind: TOK_PARAM, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Numbers
    if (isAsciiDigit(c) || (c === 46 && i + 1 < n && isAsciiDigit(input.charCodeAt(i + 1)))) {
      if (c === 48 && i + 1 < n && (input.charCodeAt(i + 1) === 120 || input.charCodeAt(i + 1) === 88)) {
        advance(2);
        while (i < n && isHexDigit(input.charCodeAt(i))) advance(1);
      } else {
        let hasDot = c === 46;
        advance(1);
        while (i < n) {
          const ch = input.charCodeAt(i);
          if (isAsciiDigit(ch)) {
            advance(1);
          } else if (!hasDot && ch === 46 && (i + 1 >= n || input.charCodeAt(i + 1) !== 46)) {
            hasDot = true;
            advance(1);
          } else {
            break;
          }
        }
        if (i < n && (input.charCodeAt(i) === 101 || input.charCodeAt(i) === 69)) {
          let k = i + 1;
          if (k < n && (input.charCodeAt(k) === 43 || input.charCodeAt(k) === 45)) k++;
          if (k < n && isAsciiDigit(input.charCodeAt(k))) {
            advance(k - i);
            while (i < n && isAsciiDigit(input.charCodeAt(i))) advance(1);
          }
        }
      }
      tokens.push({ kind: TOK_NUMBER, raw: input.slice(startOff, i), upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Words
    if (isAsciiAlpha(c) || c >= 0x80) {
      advance(1);
      while (i < n && (isIdentPart(input.charCodeAt(i)) || input.charCodeAt(i) >= 0x80)) advance(1);
      const raw = input.slice(startOff, i);
      tokens.push({ kind: TOK_WORD, raw, upper: raw.toUpperCase(), offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Punctuation
    const ch = input[i];
    if (ch === '(' || ch === ')' || ch === ',' || ch === ';' || ch === '.' || ch === '[' || ch === ']') {
      advance(1);
      tokens.push({ kind: TOK_PUNCT, raw: ch, upper: '', offset: startOff, line: startLine, col: startCol });
      continue;
    }

    // Multi-char operators
    if (i + 2 < n) {
      const tri = input.slice(i, i + 3);
      if (tri === '->>' || tri === '#>>' || tri === '!~*') {
        advance(3);
        tokens.push({ kind: TOK_OPERATOR, raw: tri, upper: '', offset: startOff, line: startLine, col: startCol });
        continue;
      }
    }
    if (i + 1 < n) {
      const two = input.slice(i, i + 2);
      if (
        two === '<=' || two === '>=' || two === '<>' || two === '!=' || two === '||' || two === '&&' ||
        two === '->' || two === '#>' || two === '@>' || two === '<@' || two === '~*' || two === '!~' ||
        two === '<<' || two === '>>'
      ) {
        advance(2);
        tokens.push({ kind: TOK_OPERATOR, raw: two, upper: '', offset: startOff, line: startLine, col: startCol });
        continue;
      }
    }

    // Single-char operator
    advance(1);
    tokens.push({ kind: TOK_OPERATOR, raw: ch, upper: '', offset: startOff, line: startLine, col: startCol });
  }

  return tokens;
}

function validateBalance(tokens) {
  const stack = [];
  for (const tok of tokens) {
    if (tok.kind !== TOK_PUNCT) continue;
    if (tok.raw === '(') {
      stack.push(tok);
    } else if (tok.raw === ')') {
      if (stack.length === 0) {
        throw new SqlSyntaxError("unexpected closing parenthesis ')'", tok.offset, tok.line, tok.col);
      }
      stack.pop();
    }
  }
  if (stack.length > 0) {
    const open = stack[stack.length - 1];
    throw new SqlSyntaxError("unclosed parenthesis '('", open.offset, open.line, open.col);
  }
}

function countStatements(tokens) {
  let count = 0;
  let hasContent = false;
  for (const tok of tokens) {
    if (tok.kind === TOK_LINE_COMMENT || tok.kind === TOK_BLOCK_COMMENT) continue;
    if (tok.kind === TOK_PUNCT && tok.raw === ';') {
      if (hasContent) {
        count++;
        hasContent = false;
      }
      continue;
    }
    hasContent = true;
  }
  if (hasContent) count++;
  return count;
}

function applyCase(tok, kwCase, afterDot) {
  if (tok.kind !== TOK_WORD || afterDot || !SQL_KEYWORDS.has(tok.upper)) return tok.raw;
  if (kwCase === 'lower') return tok.raw.toLowerCase();
  if (kwCase === 'preserve') return tok.raw;
  return tok.upper;
}

function isWordLike(k) {
  return k === TOK_WORD || k === TOK_NUMBER || k === TOK_STRING || k === TOK_QUOTED_IDENT || k === TOK_PARAM;
}

function needsMinifySpace(prev, cur) {
  if ((prev.kind === TOK_PUNCT && prev.raw === '.') || (cur.kind === TOK_PUNCT && cur.raw === '.')) return false;
  if ((prev.kind === TOK_OPERATOR && prev.raw === '::') || (cur.kind === TOK_OPERATOR && cur.raw === '::')) return false;
  if (cur.kind === TOK_PUNCT && (cur.raw === ',' || cur.raw === ';' || cur.raw === ')' || cur.raw === ']')) return false;
  if (prev.kind === TOK_PUNCT && (prev.raw === '(' || prev.raw === '[')) return false;
  if (prev.kind === TOK_PUNCT && (prev.raw === ',' || prev.raw === ';')) return true;
  if (cur.kind === TOK_PUNCT && cur.raw === '(') {
    return prev.kind === TOK_WORD && PAREN_SPACE_KEYWORDS.has(prev.upper);
  }
  if (prev.kind === TOK_PUNCT && prev.raw === ')') return isWordLike(cur.kind);
  if (cur.kind === TOK_PUNCT && cur.raw === '[') return false;
  if (prev.kind === TOK_PUNCT && prev.raw === ']') return isWordLike(cur.kind);
  if (isWordLike(prev.kind) && isWordLike(cur.kind)) return true;
  if (prev.kind === TOK_OPERATOR && cur.kind === TOK_OPERATOR) return true;
  if (prev.kind === TOK_OPERATOR || cur.kind === TOK_OPERATOR) return true;
  return false;
}

function minifyTokens(tokens, kwCase) {
  const parts = [];
  let prev = null;
  for (const tok of tokens) {
    if (tok.kind === TOK_LINE_COMMENT || tok.kind === TOK_BLOCK_COMMENT) continue;
    const afterDot = prev !== null && prev.kind === TOK_PUNCT && prev.raw === '.';
    const text = applyCase(tok, kwCase, afterDot);
    if (prev !== null && needsMinifySpace(prev, tok)) parts.push(' ');
    parts.push(text);
    prev = tok;
  }
  return parts.join('');
}

function needsFormatSpace(prev, cur) {
  if (prev === null) return false;
  if (prev.kind === TOK_PUNCT && (prev.raw === '(' || prev.raw === '.' || prev.raw === '[')) return false;
  if (prev.kind === TOK_OPERATOR && prev.raw === '::') return false;
  if (cur.kind === TOK_PUNCT && (cur.raw === ',' || cur.raw === ';' || cur.raw === ')' || cur.raw === '.' || cur.raw === ']')) return false;
  if (cur.kind === TOK_PUNCT && cur.raw === '[') return false;
  return true;
}

const PAREN_INLINE = 0;
const PAREN_BLOCK = 1;
const PAREN_SUBQUERY = 2;

function formatTokens(tokens, kwCase, indentUnit) {
  let out = '';
  const n = tokens.length;
  let indent = 0;
  let lineStart = true;
  let clause = '';
  let betweenPending = false;
  let prevNonComment = null;
  const parenStack = [];

  const newline = (level) => {
    out = out.replace(/ +$/, '');
    if (out.length > 0) out += '\n';
    if (level > 0) out += indentUnit.repeat(level);
    lineStart = true;
  };

  const writeText = (text) => {
    out += text;
    lineStart = false;
  };

  const nextNonComment = (idx) => {
    while (idx < n && (tokens[idx].kind === TOK_LINE_COMMENT || tokens[idx].kind === TOK_BLOCK_COMMENT)) idx++;
    return idx;
  };

  const matchWords = (idx, words) => {
    let cur = idx;
    for (const w of words) {
      if (cur >= n || tokens[cur].kind !== TOK_WORD || tokens[cur].upper !== w) return -1;
      cur++;
    }
    return cur;
  };

  const isBlockParen = (openIdx) => {
    const first = nextNonComment(openIdx + 1);
    if (first < n && tokens[first].kind === TOK_WORD) {
      const u = tokens[first].upper;
      if (u === 'SELECT' || u === 'WITH') return PAREN_SUBQUERY;
    }
    if (clause === 'CREATE_TABLE' && parenStack.length === 0) return PAREN_BLOCK;
    return PAREN_INLINE;
  };

  let i = 0;
  while (i < n) {
    const tok = tokens[i];

    if (tok.kind === TOK_LINE_COMMENT) {
      if (!lineStart) out += ' ';
      writeText(tok.raw);
      if (nextNonComment(i + 1) < n) newline(indent);
      i++;
      continue;
    }

    if (tok.kind === TOK_BLOCK_COMMENT) {
      if (!lineStart) out += ' ';
      writeText(tok.raw);
      i++;
      continue;
    }

    if (tok.kind === TOK_PUNCT && tok.raw === ';') {
      writeText(';');
      clause = '';
      betweenPending = false;
      prevNonComment = tok;
      if (nextNonComment(i + 1) < n) {
        out += '\n\n';
        lineStart = true;
        indent = 0;
      }
      i++;
      continue;
    }

    if (tok.kind === TOK_PUNCT && tok.raw === '(') {
      const mode = isBlockParen(i);
      const needSpace = !lineStart && prevNonComment !== null && (
        prevNonComment.kind === TOK_OPERATOR ||
        (prevNonComment.kind === TOK_PUNCT && prevNonComment.raw === ',') ||
        (prevNonComment.kind === TOK_WORD && (PAREN_SPACE_KEYWORDS.has(prevNonComment.upper) || mode !== PAREN_INLINE))
      );
      if (needSpace) out += ' ';
      writeText('(');
      parenStack.push({ mode, savedIndent: indent, savedClause: clause, savedBetween: betweenPending });
      if (mode === PAREN_SUBQUERY || mode === PAREN_BLOCK) {
        indent++;
        clause = '';
        betweenPending = false;
        newline(indent);
      }
      prevNonComment = tok;
      i++;
      continue;
    }

    if (tok.kind === TOK_PUNCT && tok.raw === ')') {
      const frame = parenStack.length > 0 ? parenStack.pop() : { mode: PAREN_INLINE, savedIndent: 0, savedClause: '', savedBetween: false };
      if (frame.mode === PAREN_SUBQUERY || frame.mode === PAREN_BLOCK) {
        indent = frame.savedIndent;
        clause = frame.savedClause;
        betweenPending = frame.savedBetween;
        newline(indent);
      }
      writeText(')');
      prevNonComment = tok;
      i++;
      continue;
    }

    if (tok.kind === TOK_PUNCT && tok.raw === ',') {
      writeText(',');
      const top = parenStack.length > 0 ? parenStack[parenStack.length - 1] : null;
      const inInline = top !== null && top.mode === PAREN_INLINE;
      const inBlock = top !== null && top.mode === PAREN_BLOCK;
      if (!inInline && (inBlock || clause === 'SELECT' || clause === 'GROUP_BY' || clause === 'ORDER_BY' || clause === 'SET' || clause === 'WITH')) {
        const target = (!inBlock && clause !== 'WITH') ? indent + 1 : indent;
        newline(target);
      }
      prevNonComment = tok;
      i++;
      continue;
    }

    if ((tok.kind === TOK_PUNCT && tok.raw === '.') || (tok.kind === TOK_OPERATOR && tok.raw === '::')) {
      writeText(tok.raw);
      prevNonComment = tok;
      i++;
      continue;
    }

    const afterDot = prevNonComment !== null && prevNonComment.kind === TOK_PUNCT && prevNonComment.raw === '.';
    const inInline = parenStack.length > 0 && parenStack[parenStack.length - 1].mode === PAREN_INLINE;

    if (tok.kind === TOK_WORD && !afterDot && !inInline) {
      let multiHandled = false;
      for (const mc of MULTI_CLAUSES) {
        const endIdx = matchWords(i, mc.words);
        if (endIdx >= 0) {
          if (!lineStart) newline(indent);
          const parts = [];
          for (let k = i; k < endIdx; k++) parts.push(applyCase(tokens[k], kwCase, false));
          writeText(parts.join(' '));
          clause = mc.clause;
          betweenPending = false;
          prevNonComment = tokens[endIdx - 1];
          i = endIdx;
          multiHandled = true;
          break;
        }
      }
      if (multiHandled) continue;

      const u = tok.upper;
      if (u === 'WITH') {
        if (!lineStart) newline(indent);
        writeText(applyCase(tok, kwCase, false));
        clause = 'WITH';
        prevNonComment = tok;
        i++;
        continue;
      }
      if (u === 'SELECT') {
        if (!lineStart) newline(indent);
        writeText(applyCase(tok, kwCase, false));
        if (i + 1 < n && tokens[i + 1].kind === TOK_WORD && tokens[i + 1].upper === 'DISTINCT') {
          out += ' ';
          writeText(applyCase(tokens[i + 1], kwCase, false));
          prevNonComment = tokens[i + 1];
          i += 2;
        } else {
          prevNonComment = tok;
          i++;
        }
        clause = 'SELECT';
        const next = nextNonComment(i);
        if (next < n && tokens[next].raw !== ';' && tokens[next].raw !== ')') newline(indent + 1);
        continue;
      }
      if (
        u === 'FROM' || u === 'WHERE' || u === 'HAVING' || u === 'LIMIT' ||
        u === 'OFFSET' || u === 'VALUES' || u === 'RETURNING' || u === 'SET' ||
        u === 'UPDATE' || u === 'WINDOW'
      ) {
        if (u === 'SET' && clause === 'ON_CONFLICT') {
          out += ' ';
          writeText(applyCase(tok, kwCase, false));
          clause = 'SET';
          newline(indent + 1);
          prevNonComment = tok;
          i++;
          continue;
        }
        if (u === 'FROM' && clause === 'DELETE') {
          out += ' ';
          writeText(applyCase(tok, kwCase, false));
          clause = 'FROM';
          prevNonComment = tok;
          i++;
          continue;
        }
        if (!lineStart) newline(indent);
        writeText(applyCase(tok, kwCase, false));
        clause = u;
        betweenPending = false;
        if (u === 'SET') newline(indent + 1);
        prevNonComment = tok;
        i++;
        continue;
      }
      if (u === 'JOIN') {
        if (!lineStart) newline(indent);
        writeText(applyCase(tok, kwCase, false));
        clause = 'JOIN';
        prevNonComment = tok;
        i++;
        continue;
      }
      if (u === 'ON' && clause === 'JOIN') {
        newline(indent + 1);
        writeText(applyCase(tok, kwCase, false));
        clause = 'ON';
        betweenPending = false;
        prevNonComment = tok;
        i++;
        continue;
      }
      if (u === 'AND' || u === 'OR') {
        if (u === 'AND' && betweenPending) {
          betweenPending = false;
        } else if (clause === 'WHERE' || clause === 'HAVING' || clause === 'ON') {
          newline(indent + 1);
          writeText(applyCase(tok, kwCase, false));
          prevNonComment = tok;
          i++;
          continue;
        }
      }
      if (u === 'BETWEEN') {
        betweenPending = true;
      }
      if (u === 'UNION' || u === 'INTERSECT' || u === 'EXCEPT') {
        if (!lineStart) newline(indent);
        writeText(applyCase(tok, kwCase, false));
        if (i + 1 < n && tokens[i + 1].kind === TOK_WORD && tokens[i + 1].upper === 'ALL') {
          out += ' ';
          writeText(applyCase(tokens[i + 1], kwCase, false));
          prevNonComment = tokens[i + 1];
          i += 2;
        } else {
          prevNonComment = tok;
          i++;
        }
        clause = '';
        newline(indent);
        continue;
      }
      if (u === 'DELETE') {
        if (!lineStart) newline(indent);
        writeText(applyCase(tok, kwCase, false));
        clause = 'DELETE';
        prevNonComment = tok;
        i++;
        continue;
      }
      if (u === 'WHEN' || u === 'ELSE') {
        if (!lineStart) newline(indent + 1);
        writeText(applyCase(tok, kwCase, false));
        prevNonComment = tok;
        i++;
        continue;
      }
      if (u === 'END') {
        if (!lineStart) newline(indent);
        writeText(applyCase(tok, kwCase, false));
        prevNonComment = tok;
        i++;
        continue;
      }
    }

    const text = applyCase(tok, kwCase, afterDot);
    if (!lineStart && needsFormatSpace(prevNonComment, tok)) out += ' ';
    writeText(text);
    prevNonComment = tok;
    i++;
  }

  return out.replace(/[ \t\n]+$/, '');
}

export function processSql(input, opts = {}) {
  const inputBytes = utf8Len(input);
  if (inputBytes > MAX_INPUT_BYTES) {
    throw new SqlSyntaxError(`input exceeds ${MAX_INPUT_BYTES} bytes`);
  }
  const dialect = ['postgresql', 'mysql', 'sqlite'].includes(opts.dialect) ? opts.dialect : 'standard';
  const mode = opts.mode === 'minify' ? 'minify' : 'format';
  const kwCase = ['lower', 'preserve'].includes(opts.keywordCase) ? opts.keywordCase : 'upper';
  const indentUnit = opts.indent === '4' ? '    ' : opts.indent === 'tab' ? '\t' : '  ';

  const tokens = tokenize(input, dialect);
  validateBalance(tokens);

  const statements = countStatements(tokens);
  const output = mode === 'minify' ? minifyTokens(tokens, kwCase) : formatTokens(tokens, kwCase, indentUnit);
  return {
    output,
    inputBytes,
    outputBytes: utf8Len(output),
    statements,
    tokens: tokens.length,
  };
}

export function init(lu) {
  const dialectEl = lu.$('#sf-dialect');
  const modeEl = lu.$('#sf-mode');
  const caseEl = lu.$('#sf-case');
  const indentEl = lu.$('#sf-indent');
  const sampleSelect = lu.$('#sf-sample-select');
  const loadSampleBtn = lu.$('#sf-load-sample');
  const clearBtn = lu.$('#sf-clear');
  const inputEl = lu.$('#sf-input');
  const outputEl = lu.$('#sf-output');
  const inputSizeEl = lu.$('#sf-input-size');
  const outputSizeEl = lu.$('#sf-output-size');
  const statusEl = lu.$('#sf-status');

  const update = () => {
    const raw = inputEl.value;
    const inBytes = utf8Len(raw);
    inputSizeEl.textContent = lu.formatBytes(inBytes);
    indentEl.disabled = modeEl.value === 'minify';

    if (!raw.trim()) {
      outputEl.value = '';
      outputSizeEl.textContent = '0 B';
      lu.setStatus(statusEl, '', 'info');
      return;
    }

    try {
      const res = processSql(raw, {
        dialect: dialectEl.value,
        mode: modeEl.value,
        keywordCase: caseEl.value,
        indent: indentEl.value,
      });
      outputEl.value = res.output;
      outputSizeEl.textContent = lu.formatBytes(res.outputBytes);
      const verb = modeEl.value === 'minify' ? 'Minified' : 'Formatted';
      const stmtWord = res.statements === 1 ? 'statement' : 'statements';
      lu.setStatus(statusEl, `${verb} ${res.statements} ${stmtWord} (${lu.formatBytes(res.inputBytes)} to ${lu.formatBytes(res.outputBytes)}).`, 'ok');
    } catch (err) {
      outputEl.value = '';
      outputSizeEl.textContent = '0 B';
      lu.setStatus(statusEl, lu.errorText(err), 'error');
    }
  };

  for (const ctrl of [dialectEl, modeEl, caseEl, indentEl]) {
    ctrl.addEventListener('change', update);
  }
  inputEl.addEventListener('input', update);

  loadSampleBtn.addEventListener('click', () => {
    const chosen = SAMPLES.find((s) => s.id === sampleSelect.value) || SAMPLES[0];
    dialectEl.value = chosen.dialect;
    inputEl.value = chosen.sql;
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
  format: ({ text, dialect = 'standard', mode = 'format', keyword_case = 'upper', indent = '2' } = {}) => {
    if (typeof text !== 'string' || !text.trim()) throw new Error('text is required');
    return processSql(text, { dialect, mode, keywordCase: keyword_case, indent });
  },
};
