// JSON Mock Data Generator.
//
// This is the browser twin of the Go package pkg/tools/mockdata: the same
// small pseudo-random generator (SFC32, seeded from text), the same lists and
// the same way of making every kind of value from it, so that a schema, a
// number of rows and a seed give the same bytes here and there. The tests
// feed both the same schemas and seeds and compare every byte.

// --- JSON tree --------------------------------------------------------------------
//
// The twin of pkg/tools/jsontree: JSON, and JSON with comments and trailing
// commas, read into a tree that keeps the order of the keys and the digits of
// every number as they were written, and written back as JSON.

const MAX_DEPTH = 1000;

const newNull = () => ({ kind: 'Null', raw: 'null' });
const newBool = (b) => ({ kind: 'Boolean', raw: b ? 'true' : 'false' });
const newNumber = (raw) => ({ kind: 'Number', raw });
const newString = (str) => ({ kind: 'String', str });
const newDateTime = (raw) => ({ kind: 'DateTime', raw });
const newArray = (items = []) => ({ kind: 'Array', items });
const newObject = () => ({ kind: 'Object', members: [] });

// find returns the position of a key in an object, or -1.
function find(object, key) {
  const { members } = object;
  if (members.length <= 16) {
    for (let i = 0; i < members.length; i++) if (members[i].key === key) return i;
    return -1;
  }
  if (!object.index || object.index.size !== members.length) {
    object.index = new Map();
    for (let i = 0; i < members.length; i++) object.index.set(members[i].key, i);
  }
  return object.index.size === members.length ? (object.index.get(key) ?? -1) : members.findIndex((m) => m.key === key);
}

const getMember = (object, key) => {
  const at = find(object, key);
  return at < 0 ? null : object.members[at].value;
};

// setMember gives the key a value. A key that is already there keeps its place.
function setMember(object, key, value) {
  const at = find(object, key);
  if (at >= 0) {
    object.members[at].value = value;
    return;
  }
  object.members.push({ key, value });
  if (object.index) object.index.set(key, object.members.length - 1);
}

export class JsonSyntaxError extends Error {
  constructor(message, line, column) {
    super(`line ${line}, column ${column}: ${message}`);
    this.name = 'JsonSyntaxError';
    this.detail = message;
    this.line = line;
    this.column = column;
  }
}

class Failure {
  constructor(pos, message) {
    this.pos = pos;
    this.message = message;
  }
}

const hex = (code, width = 4) => code.toString(16).toUpperCase().padStart(width, '0');

// show names a character for a message: itself in quotes, or its code point
// when it cannot be seen.
function show(c) {
  const invisible = c < 0x20 || (c >= 0x7f && c <= 0xa0) || c === 0xad || (c >= 0x2000 && c <= 0x200f)
    || (c >= 0x2028 && c <= 0x202f) || (c >= 0x205f && c <= 0x206f) || c === 0x3000 || c === 0xfeff || (c >= 0xfff0 && c <= 0xffff);
  if (invisible) return `character U+${hex(c)}`;
  if (c === 0x22) return `'"'`;
  return `"${String.fromCodePoint(c)}"`;
}

const isDigit = (c) => c >= 0x30 && c <= 0x39;
const isHex = (c) => isDigit(c) || (c >= 0x61 && c <= 0x66) || (c >= 0x41 && c <= 0x46);
const isLetter = (c) => (c >= 0x61 && c <= 0x7a) || (c >= 0x41 && c <= 0x5a);

// locate turns a position in text (a UTF-16 index) into a line and a column,
// both from 1. The column counts characters, not UTF-16 units.
function locate(text, pos) {
  const before = text.slice(0, pos);
  const start = before.lastIndexOf('\n') + 1;
  let line = 1;
  for (let at = before.indexOf('\n'); at >= 0; at = before.indexOf('\n', at + 1)) line++;
  let column = 1;
  for (let i = start; i < before.length; i++) {
    const c = before.charCodeAt(i);
    if (c >= 0xdc00 && c <= 0xdfff && i > start && before.charCodeAt(i - 1) >= 0xd800 && before.charCodeAt(i - 1) <= 0xdbff) continue;
    column++;
  }
  return { line, column };
}

function hex4(text, at) {
  return parseInt(text.substr(at, 4), 16);
}

// unescape decodes the inside of a string whose escapes are well formed. A
// half of a surrogate pair that has no partner becomes U+FFFD.
function unescape(raw) {
  let out = '';
  for (let i = 0; i < raw.length; i++) {
    const c = raw[i];
    if (c !== '\\') {
      out += c;
      continue;
    }
    i++;
    switch (raw[i]) {
      case 'b': out += '\b'; break;
      case 'f': out += '\f'; break;
      case 'n': out += '\n'; break;
      case 'r': out += '\r'; break;
      case 't': out += '\t'; break;
      case 'u': {
        const code = hex4(raw, i + 1);
        i += 4;
        if (code >= 0xd800 && code < 0xdc00) {
          if (i + 7 <= raw.length && raw[i + 1] === '\\' && raw[i + 2] === 'u') {
            const low = hex4(raw, i + 3);
            if (low >= 0xdc00 && low < 0xe000) {
              out += String.fromCharCode(code, low);
              i += 6;
              break;
            }
          }
          out += '\ufffd';
        } else if (code >= 0xdc00 && code < 0xe000) {
          out += '\ufffd';
        } else {
          out += String.fromCharCode(code);
        }
        break;
      }
      default: out += raw[i];
    }
  }
  return out;
}

class JsonParser {
  constructor(s, opt) {
    this.s = s;
    this.pos = 0;
    this.opt = opt;
  }

  fail(pos, message) {
    throw new Failure(pos, message);
  }

  peek() {
    return this.pos < this.s.length ? this.s.charCodeAt(this.pos) : -1;
  }

  describe() {
    return this.pos >= this.s.length ? 'Unexpected end of input' : `Unexpected ${show(this.s.codePointAt(this.pos))}`;
  }

  unexpected(expect, key = false) {
    let hint = '';
    if (this.pos < this.s.length) {
      const c = this.s.charCodeAt(this.pos);
      if (c === 0x2f && !this.opt.comments) hint = ' (comments are not allowed in JSON)';
      else if (c === 0x27) hint = ' (use double quotes for strings and keys)';
      else if (key && (isLetter(c) || c === 0x5f || c === 0x24 || isDigit(c))) hint = ' (keys must be in double quotes)';
    }
    this.fail(this.pos, `${this.describe()}, expected ${expect}${hint}`);
  }

  // skip passes white space, and comments where they are allowed.
  skip() {
    for (;;) {
      const c = this.peek();
      if (c === 0x20 || c === 0x09 || c === 0x0a || c === 0x0d) {
        this.pos++;
      } else if (c === 0x2f && this.opt.comments && this.pos + 1 < this.s.length) {
        const next = this.s.charCodeAt(this.pos + 1);
        if (next === 0x2f) {
          const end = this.s.indexOf('\n', this.pos);
          this.pos = end < 0 ? this.s.length : end;
        } else if (next === 0x2a) {
          const end = this.s.indexOf('*/', this.pos + 2);
          if (end < 0) this.fail(this.pos, 'Unterminated comment');
          this.pos = end + 2;
        } else {
          return;
        }
      } else {
        return;
      }
    }
  }

  value(depth, expect) {
    const c = this.peek();
    if (c === 0x7b) return this.object(depth + 1);
    if (c === 0x5b) return this.array(depth + 1);
    if (c === 0x22) return newString(this.str());
    if (c === 0x2d || isDigit(c)) return this.number();
    if (c === 0x74) return this.literal('true', 'Boolean');
    if (c === 0x66) return this.literal('false', 'Boolean');
    if (c === 0x6e) return this.literal('null', 'Null');
    return this.unexpected(expect);
  }

  enter(depth) {
    if (depth > MAX_DEPTH) this.fail(this.pos, `Nesting is deeper than ${MAX_DEPTH} levels`);
  }

  // closing reads what follows an element of a container: a comma and the
  // next element (false), or the closing bracket (true).
  closing(end) {
    const c = this.peek();
    if (c === 0x2c) {
      const comma = this.pos;
      this.pos++;
      this.skip();
      if (this.peek() === end) {
        if (!this.opt.trailingCommas) this.fail(comma, 'Trailing comma is not allowed');
        this.pos++;
        return true;
      }
      return false;
    }
    if (c === end) {
      this.pos++;
      return true;
    }
    this.unexpected(`"," or "${String.fromCharCode(end)}"`);
    return true;
  }

  object(depth) {
    this.enter(depth);
    const node = newObject();
    this.pos++;
    this.skip();
    if (this.peek() === 0x7d) {
      this.pos++;
      return node;
    }
    for (let first = true; ; first = false) {
      if (this.peek() !== 0x22) this.unexpected(first ? 'a string key or "}"' : 'a string key', true);
      const key = this.str();
      this.skip();
      if (this.peek() !== 0x3a) this.unexpected('":"');
      this.pos++;
      this.skip();
      setMember(node, key, this.value(depth, 'a value'));
      this.skip();
      if (this.closing(0x7d)) return node;
    }
  }

  array(depth) {
    this.enter(depth);
    const node = newArray();
    this.pos++;
    this.skip();
    if (this.peek() === 0x5d) {
      this.pos++;
      return node;
    }
    let expect = 'a value or "]"';
    for (;;) {
      node.items.push(this.value(depth, expect));
      expect = 'a value';
      this.skip();
      if (this.closing(0x5d)) return node;
    }
  }

  // str reads a string and returns its decoded text.
  str() {
    const start = this.pos;
    this.pos++;
    let escaped = false;
    for (;;) {
      if (this.pos >= this.s.length) this.fail(start, 'Unterminated string');
      const c = this.s.charCodeAt(this.pos);
      if (c === 0x22) {
        this.pos++;
        const raw = this.s.slice(start + 1, this.pos - 1);
        return escaped ? unescape(raw) : raw;
      }
      if (c < 0x20) this.fail(this.pos, `Unescaped control character U+${hex(c)} in a string`);
      if (c !== 0x5c) {
        this.pos++;
        continue;
      }
      escaped = true;
      this.pos++;
      if (this.pos >= this.s.length) this.fail(start, 'Unterminated string');
      const e = this.s[this.pos];
      if ('"\\/bfnrt'.includes(e)) {
        this.pos++;
      } else if (e === 'u') {
        for (let i = 1; i <= 4; i++) {
          if (this.pos + i >= this.s.length) this.fail(start, 'Unterminated string');
          if (!isHex(this.s.charCodeAt(this.pos + i))) this.fail(this.pos + i, 'Invalid \\u escape, expected 4 hexadecimal digits');
        }
        this.pos += 5;
      } else {
        this.fail(this.pos - 1, `Invalid escape: a backslash followed by ${show(this.s.codePointAt(this.pos))}`);
      }
    }
  }

  number() {
    const start = this.pos;
    if (this.peek() === 0x2d) {
      this.pos++;
      if (!isDigit(this.peek())) this.unexpected('a digit after "-"');
    }
    if (this.peek() === 0x30) {
      this.pos++;
      if (isDigit(this.peek())) this.fail(this.pos, 'Leading zeros are not allowed in numbers');
    }
    while (isDigit(this.peek())) this.pos++;
    if (this.peek() === 0x2e) {
      this.pos++;
      if (!isDigit(this.peek())) this.unexpected('a digit after "."');
      while (isDigit(this.peek())) this.pos++;
    }
    if (this.peek() === 0x65 || this.peek() === 0x45) {
      this.pos++;
      if (this.peek() === 0x2b || this.peek() === 0x2d) this.pos++;
      if (!isDigit(this.peek())) this.unexpected('a digit in the exponent');
      while (isDigit(this.peek())) this.pos++;
    }
    return newNumber(this.s.slice(start, this.pos));
  }

  literal(word, kind) {
    for (let i = 0; i < word.length; i++) {
      if (this.pos + i >= this.s.length || this.s[this.pos + i] !== word[i]) {
        this.pos += i;
        this.unexpected(`"${word}"`);
      }
    }
    this.pos += word.length;
    return kind === 'Null' ? newNull() : { kind, raw: word };
  }
}

// parseJSON reads one JSON document and throws a JsonSyntaxError that says
// what is wrong and where. Nothing but white space (and comments, with
// opt.comments) may follow the value.
export function parseJSON(text, opt = {}) {
  const p = new JsonParser(text, opt);
  try {
    p.skip();
    const root = p.value(0, 'a value');
    p.skip();
    if (p.pos < p.s.length) p.fail(p.pos, `${p.describe()} after the end of the value`);
    return root;
  } catch (err) {
    if (!(err instanceof Failure)) throw err;
    const { line, column } = locate(text, err.pos);
    throw new JsonSyntaxError(err.message, line, column);
  }
}

// quote writes s as a JSON string.
export function quote(s) {
  let out = '"';
  for (const c of s) {
    const code = c.codePointAt(0);
    if (c === '"') out += '\\"';
    else if (c === '\\') out += '\\\\';
    else if (c === '\n') out += '\\n';
    else if (c === '\r') out += '\\r';
    else if (c === '\t') out += '\\t';
    else if (c === '\b') out += '\\b';
    else if (c === '\f') out += '\\f';
    else if (code < 0x20) out += `\\u${code.toString(16).padStart(4, '0')}`;
    else out += c;
  }
  return `${out}"`;
}

// writeJSON writes the value as JSON. An empty indent gives the compact form;
// any other gives one element per line, indented by it.
export function writeJSON(value, indent = '') {
  const out = [];
  const nl = (level) => {
    if (indent !== '') out.push(`\n${indent.repeat(level)}`);
  };
  const walk = (v, level) => {
    switch (v.kind) {
      case 'Null': case 'Boolean': case 'Number': out.push(v.raw); break;
      case 'String': out.push(quote(v.str)); break;
      case 'DateTime': out.push(quote(v.raw)); break;
      case 'Array':
        if (v.items.length === 0) {
          out.push('[]');
          break;
        }
        out.push('[');
        v.items.forEach((item, i) => {
          if (i > 0) out.push(',');
          nl(level + 1);
          walk(item, level + 1);
        });
        nl(level);
        out.push(']');
        break;
      default:
        if (v.members.length === 0) {
          out.push('{}');
          break;
        }
        out.push('{');
        v.members.forEach((m, i) => {
          if (i > 0) out.push(',');
          nl(level + 1);
          out.push(quote(m.key), indent === '' ? ':' : ': ');
          walk(m.value, level + 1);
        });
        nl(level);
        out.push('}');
    }
  };
  walk(value, 0);
  return out.join('');
}
// --- The lists the generators pick from -----------------------------------------

const firstNames = [
  'Ada', 'Alan', 'Amara', 'Andrés', 'Beatrice', 'Bruno', 'Camila', 'Chen', 'Dana', 'Diego', 'Elena', 'Emeka', 'Farah',
  'Felix', 'Grace', 'Gustav', 'Hana', 'Hugo', 'Ines', 'Ivan', 'Jade', 'Jonas', 'Kaito', 'Keisha', 'Lars', 'Leila',
  'Mateo', 'Maya', 'Nadia', 'Noah', 'Olga', 'Omar', 'Paloma', 'Pavel', 'Quinn', 'Rafael', 'Rosa', 'Sanjay', 'Sofia',
  'Soren', 'Tariq', 'Thea', 'Uma', 'Viktor', 'Wen', 'Xavier', 'Yara', 'Yusuf', 'Zoë', 'Zoltan', 'Aisha', 'Bjorn',
  'Carmen', 'Dmitri', 'Esther', 'Fatima', 'Giulia', 'Hiro', 'Isla', 'Jamal', 'Klara', 'Liam', 'Mei', 'Nico',
];

const lastNames = [
  'Adeyemi', 'Andersson', 'Baker', 'Bianchi', 'Brown', 'Castillo', 'Chen', 'Costa', 'Dubois', 'Eriksson', 'Fischer',
  'Garcia', 'Gupta', 'Hansen', 'Haruki', 'Ibrahim', 'Ivanov', 'Jensen', 'Kaya', 'Khan', 'Kowalski', 'Kumar', 'Larsen',
  'Lopez', 'Martin', 'Meyer', 'Moreau', 'Murphy', 'Nakamura', 'Novak', 'Okafor', 'Olsen', 'Park', 'Patel', 'Petrov',
  'Quintero', 'Ramirez', 'Rossi', 'Santos', 'Schmidt', 'Silva', 'Singh', 'Smith', 'Suzuki', 'Tanaka', 'Torres', 'Tran',
  'Ueda', 'Vargas', 'Wagner', 'Walker', 'Weber', 'Wilson', 'Yamamoto', 'Yilmaz', 'Zhang', 'Zimmer', 'Álvarez',
  'Østergaard', 'Müller', 'Nguyen', 'Popescu', 'Lindqvist',
];

const cities = [
  'Lisbon', 'Berlin', 'Madrid', 'Paris', 'Rome', 'Vienna', 'Prague', 'Warsaw', 'Oslo', 'Stockholm', 'Helsinki',
  'Dublin', 'Amsterdam', 'Brussels', 'Zürich', 'Athens', 'Istanbul', 'Cairo', 'Nairobi', 'Lagos', 'Cape Town',
  'Mumbai', 'Delhi', 'Bangkok', 'Jakarta', 'Singapore', 'Seoul', 'Tokyo', 'Osaka', 'Sydney', 'Melbourne', 'Auckland',
  'Toronto', 'Vancouver', 'Montréal', 'New York', 'Chicago', 'Austin', 'Seattle', 'Denver', 'Mexico City', 'Bogotá',
  'Lima', 'Santiago', 'São Paulo', 'Buenos Aires', 'Reykjavik', 'Tallinn',
];

const countries = [
  'Portugal', 'Germany', 'Spain', 'France', 'Italy', 'Austria', 'Czechia', 'Poland', 'Norway', 'Sweden', 'Finland',
  'Ireland', 'Netherlands', 'Belgium', 'Switzerland', 'Greece', 'Turkey', 'Egypt', 'Kenya', 'Nigeria', 'South Africa',
  'India', 'Thailand', 'Indonesia', 'Singapore', 'South Korea', 'Japan', 'Australia', 'New Zealand', 'Canada',
  'United States', 'Mexico', 'Colombia', 'Peru', 'Chile', 'Brazil', 'Argentina', 'Iceland', 'Estonia', 'Denmark',
  'Hungary', 'Romania', 'Morocco', 'Ghana', 'Vietnam', 'Philippines', 'Malaysia', 'Uruguay',
];

const companyWords = [
  'Acme', 'Apex', 'Arbor', 'Atlas', 'Aurora', 'Beacon', 'Birch', 'Cedar', 'Cobalt', 'Delta', 'Ember', 'Fjord',
  'Granite', 'Harbor', 'Indigo', 'Juniper', 'Keystone', 'Lumen', 'Maple', 'Nimbus', 'Orbit', 'Pioneer', 'Quartz',
  'Raven', 'Summit', 'Tidal', 'Umber', 'Vertex', 'Willow', 'Zephyr', 'Northwind', 'Bluebird', 'Redwood', 'Silverline',
];

const companySuffixes = [
  'Inc', 'LLC', 'Ltd', 'GmbH', 'Group', 'Labs', 'Systems', 'Partners',
];

const words = [
  'the', 'of', 'to', 'and', 'a', 'in', 'is', 'it', 'you', 'that', 'he', 'was', 'for', 'on', 'are', 'with', 'as', 'his',
  'they', 'be', 'at', 'one', 'have', 'this', 'from', 'or', 'had', 'by', 'hot', 'word', 'but', 'what', 'some', 'we',
  'can', 'out', 'other', 'were', 'all', 'there', 'when', 'up', 'use', 'your', 'how', 'said', 'an', 'each', 'she',
  'which', 'do', 'their', 'time', 'if', 'will', 'way', 'about', 'many', 'then', 'them', 'write', 'would', 'like', 'so',
  'these', 'her', 'long', 'make', 'thing', 'see', 'him', 'two', 'has', 'look', 'more', 'day', 'could', 'go', 'come',
  'did', 'number', 'sound', 'no', 'most', 'people', 'my', 'over', 'know', 'water', 'than', 'call', 'first', 'who',
  'may', 'down', 'side', 'been', 'now', 'find', 'head', 'stand', 'own', 'page', 'should', 'country', 'found', 'answer',
  'school', 'grow', 'study', 'still', 'learn', 'plant', 'cover', 'food', 'sun', 'four', 'between', 'state', 'keep',
  'eye', 'never', 'last', 'let', 'thought', 'city', 'tree', 'cross', 'farm', 'hard', 'start', 'might', 'story', 'saw',
  'far', 'sea', 'draw', 'left', 'late', 'run', 'while', 'press', 'close', 'night', 'real', 'life', 'few', 'north',
  'open', 'seem', 'together', 'next', 'white', 'children', 'begin', 'got', 'walk', 'example', 'ease', 'paper', 'often',
  'always', 'music', 'those', 'both', 'mark', 'book', 'letter', 'until', 'mile', 'river', 'car', 'feet', 'care',
  'second', 'group', 'carry', 'took', 'rain', 'eat', 'room', 'friend', 'began', 'idea', 'fish', 'mountain', 'stop',
  'once', 'base', 'hear', 'horse', 'cut',
];

const emailDomains = [
  'example.com', 'example.org', 'example.net', 'mail.test', 'demo.test', 'sample.invalid',
];

const urlWords = [
  'docs', 'blog', 'shop', 'api', 'app', 'news', 'help', 'about', 'pricing', 'status', 'careers', 'press', 'support',
  'learn', 'store', 'media', 'events', 'labs', 'team',
];

const tlds = [
  'com', 'org', 'net', 'dev',
];

// --- Mock data --------------------------------------------------------------------

export const MAX_ROWS = 500;
export const MAX_FIELDS = 100;
export const MAX_PICK_ITEMS = 500;
export const MAX_DECIMALS = 6;
const MAX_RANGE = 2 ** 32;
const MAX_BOUND = 1e12;

export const TYPES = [
  { id: 'uuid', label: 'UUID v7' },
  { id: 'fullName', label: 'Full name' },
  { id: 'firstName', label: 'First name' },
  { id: 'lastName', label: 'Last name' },
  { id: 'email', label: 'Email' },
  { id: 'username', label: 'Username' },
  { id: 'date', label: 'ISO date' },
  { id: 'dateTime', label: 'ISO date and time' },
  { id: 'timestamp', label: 'Unix timestamp' },
  { id: 'integer', label: 'Integer (min to max)' },
  { id: 'float', label: 'Decimal (min to max)' },
  { id: 'boolean', label: 'Boolean' },
  { id: 'pick', label: 'Pick from list' },
  { id: 'ipv4', label: 'IPv4 address' },
  { id: 'url', label: 'URL' },
  { id: 'company', label: 'Company' },
  { id: 'city', label: 'City' },
  { id: 'country', label: 'Country' },
  { id: 'sentence', label: 'Sentence' },
];

const spec = (name, type, extra = {}) => ({ name, type, min: 0, max: 0, decimals: 0, values: [], ...extra });

export const PRESETS = [
  {
    id: 'users',
    label: 'Users API',
    fields: [
      spec('id', 'uuid'), spec('name', 'fullName'), spec('email', 'email'), spec('username', 'username'),
      spec('age', 'integer', { min: 18, max: 80 }), spec('active', 'boolean'), spec('role', 'pick', { values: ['admin', 'editor', 'viewer'] }),
      spec('created_at', 'dateTime'), spec('city', 'city'), spec('country', 'country'),
    ],
  },
  {
    id: 'orders',
    label: 'E-commerce Orders',
    fields: [
      spec('order_id', 'uuid'), spec('customer', 'fullName'), spec('email', 'email'), spec('items', 'integer', { min: 1, max: 8 }),
      spec('total', 'float', { min: 5, max: 999, decimals: 2 }), spec('currency', 'pick', { values: ['USD', 'EUR', 'GBP'] }),
      spec('status', 'pick', { values: ['pending', 'paid', 'shipped', 'delivered', 'refunded'] }), spec('placed_at', 'dateTime'), spec('country', 'country'),
    ],
  },
  {
    id: 'logs',
    label: 'Log Events',
    fields: [
      spec('timestamp', 'dateTime'), spec('level', 'pick', { values: ['INFO', 'INFO', 'INFO', 'WARN', 'ERROR'] }),
      spec('service', 'pick', { values: ['api', 'auth', 'billing', 'worker'] }), spec('request_id', 'uuid'), spec('client_ip', 'ipv4'), spec('url', 'url'),
      spec('duration_ms', 'integer', { min: 1, max: 2500 }), spec('message', 'sentence'),
    ],
  },
];

export class MockError extends Error {
  constructor(message) {
    super(message);
    this.name = 'MockError';
  }
}

const problem = (message) => new MockError(message);
const q = (s) => quote(s);
const number = (x) => String(x);

const KNOWN = new Set(TYPES.map((t) => t.id));

// bounds turns the minimum and maximum of a numeric field into whole numbers:
// the values of an integer field, and the values of a decimal field in units
// of its last digit.
function bounds(field) {
  if (field.type === 'integer') return [Math.ceil(field.min), Math.floor(field.max)];
  const scale = 10 ** field.decimals;
  return [Math.floor(field.min * scale + 0.5), Math.floor(field.max * scale + 0.5)];
}

function validate(fields, o) {
  if (fields.length === 0) throw problem('The schema has no fields: add at least one');
  if (fields.length > MAX_FIELDS) throw problem(`The schema has ${fields.length} fields, and ${MAX_FIELDS} is the most there can be`);
  if (!Number.isInteger(o.count) || o.count < 1 || o.count > MAX_ROWS) throw problem(`The number of rows must be a whole number from 1 to ${MAX_ROWS}`);
  if (o.format !== 'json' && o.format !== 'jsonl' && o.format !== 'csv') throw problem('The format must be json, jsonl or csv');
  const names = new Map();
  fields.forEach((field, i) => {
    if (field.name === '') throw problem(`Field ${i + 1} has no name`);
    if (names.has(field.name)) throw problem(`Field ${i + 1} is called ${q(field.name)} like field ${names.get(field.name)}: names must be different`);
    names.set(field.name, i + 1);
    if (field.type === 'integer' || field.type === 'float') {
      if (Number.isNaN(field.min) || Number.isNaN(field.max) || Math.abs(field.min) > MAX_BOUND || Math.abs(field.max) > MAX_BOUND) {
        throw problem(`Field ${q(field.name)} needs a minimum and a maximum between -${number(MAX_BOUND)} and ${number(MAX_BOUND)}`);
      }
      if (field.min > field.max) throw problem(`Field ${q(field.name)} has a minimum of ${number(field.min)}, which is above its maximum of ${number(field.max)}`);
      if (field.type === 'float' && (!Number.isInteger(field.decimals) || field.decimals < 0 || field.decimals > MAX_DECIMALS)) {
        throw problem(`Field ${q(field.name)} needs from 0 to ${MAX_DECIMALS} decimals`);
      }
      const [lo, hi] = bounds(field);
      if (hi < lo) throw problem(`Field ${q(field.name)} has no whole number between its minimum and its maximum`);
      if (hi - lo + 1 > MAX_RANGE) throw problem(`Field ${q(field.name)} has a range of more than ${MAX_RANGE} values: bring its minimum and maximum closer`);
    } else if (field.type === 'pick') {
      if (field.values.length === 0) throw problem(`Field ${q(field.name)} has nothing to pick from: give at least one value`);
      if (field.values.length > MAX_PICK_ITEMS) throw problem(`Field ${q(field.name)} has ${field.values.length} values to pick from, and ${MAX_PICK_ITEMS} is the most there can be`);
    } else if (!KNOWN.has(field.type)) {
      throw problem(`Field ${q(field.name)} has a type that is not known: ${q(field.type)}`);
    }
  });
}

// --- The random number generator --------------------------------------------------

// splitmix steps a 32-bit state and returns a well mixed number.
function splitmix(state) {
  state.s = (state.s + 0x9e3779b9) >>> 0;
  let z = state.s;
  z = Math.imul(z ^ (z >>> 16), 0x85ebca6b) >>> 0;
  z = Math.imul(z ^ (z >>> 13), 0xc2b2ae35) >>> 0;
  return (z ^ (z >>> 16)) >>> 0;
}

// Rng is SFC32 by Chris Doty-Humphrey, seeded from text.
class Rng {
  constructor(seed) {
    // FNV-1a of the UTF-8 bytes of the seed.
    let h = 2166136261;
    for (const byte of new TextEncoder().encode(seed)) h = Math.imul(h ^ byte, 16777619) >>> 0;
    const state = { s: h };
    this.a = splitmix(state);
    this.b = splitmix(state);
    this.c = splitmix(state);
    this.d = splitmix(state);
    for (let i = 0; i < 12; i++) this.next();
  }

  next() {
    const t = (this.a + this.b + this.d) >>> 0;
    this.d = (this.d + 1) >>> 0;
    this.a = (this.b ^ (this.b >>> 9)) >>> 0;
    this.b = (this.c + ((this.c << 3) >>> 0)) >>> 0;
    this.c = ((this.c << 21) | (this.c >>> 11)) >>> 0;
    this.c = (this.c + t) >>> 0;
    return t;
  }

  // intn returns a number from 0 to n-1.
  intn(n) {
    return this.next() % n;
  }

  pick(list) {
    return list[this.intn(list.length)];
  }
}

// --- Values -----------------------------------------------------------------------

// Reference time: 2025-01-01T00:00:00Z, in milliseconds, is where UUIDs start.
const UUID_EPOCH = 1735689600000;

// The dates are between 2020-01-01 and 2025-12-31.
const FIRST_SECOND = 1577836800;
const SECOND_SPAN = 189388800;
const FIRST_DAY = 18262;
const DAY_SPAN = 2191;

// civil turns a count of days since 1970-01-01 into a date.
function civil(days) {
  const z = days + 719468;
  const era = Math.floor(z / 146097);
  const doe = z - era * 146097;
  const yoe = Math.floor((doe - Math.floor(doe / 1460) + Math.floor(doe / 36524) - Math.floor(doe / 146096)) / 365);
  let year = yoe + era * 400;
  const doy = doe - (365 * yoe + Math.floor(yoe / 4) - Math.floor(yoe / 100));
  const mp = Math.floor((5 * doy + 2) / 153);
  const day = doy - Math.floor((153 * mp + 2) / 5) + 1;
  const month = mp < 10 ? mp + 3 : mp - 9;
  if (month <= 2) year++;
  return [year, month, day];
}

const pad = (n, width) => String(n).padStart(width, '0');
const hexLower = (n, width) => n.toString(16).padStart(width, '0');

// slug keeps the ASCII letters and digits of a name, in lower case.
const slug = (s) => s.replace(/[^A-Za-z0-9]/g, '').replace(/[A-Z]/g, (c) => String.fromCharCode(c.charCodeAt(0) + 32));

class Generator {
  constructor(seed) {
    this.r = new Rng(seed);
    // uuidTime is the time of the last UUID, for each field.
    this.uuidTime = new Map();
  }

  uuid(index) {
    const r = this.r;
    const at = (this.uuidTime.get(index) ?? UUID_EPOCH) + 1 + r.intn(1000);
    this.uuidTime.set(index, at);
    const randA = r.next() & 0xfff;
    const randB = ((r.next() & 0x3fffffff) | 0x80000000) >>> 0;
    const randC = r.next();
    return `${hexLower(Math.floor(at / 65536), 8)}-${hexLower(at % 65536, 4)}-7${hexLower(randA, 3)}-${hexLower(randB >>> 16, 4)}-${hexLower(randB & 0xffff, 4)}${hexLower(randC, 8)}`;
  }

  email() {
    const r = this.r;
    const first = slug(r.pick(firstNames));
    const last = slug(r.pick(lastNames));
    let local;
    switch (r.intn(4)) {
      case 0: local = `${first}.${last}`; break;
      case 1: local = `${first}_${last}${10 + r.intn(90)}`; break;
      case 2: local = first.slice(0, 1) + last; break;
      default: local = `${last}.${first}`;
    }
    return `${local}@${r.pick(emailDomains)}`;
  }

  username() {
    const r = this.r;
    const first = slug(r.pick(firstNames));
    const last = slug(r.pick(lastNames));
    switch (r.intn(3)) {
      case 0: return `${first}_${last}`;
      case 1: return `${first}${1 + r.intn(999)}`;
      default: return `${first.slice(0, 1)}${last}${10 + r.intn(90)}`;
    }
  }

  sentence() {
    const r = this.r;
    const n = 5 + r.intn(8);
    const parts = [];
    for (let i = 0; i < n; i++) parts.push(r.pick(words));
    parts[0] = parts[0].slice(0, 1).toUpperCase() + parts[0].slice(1);
    return `${parts.join(' ')}.`;
  }

  // value makes one value: its text, and the kind of JSON value it is.
  value(index, field) {
    const r = this.r;
    const text = (s) => ({ text: s, kind: 'String' });
    switch (field.type) {
      case 'uuid': return text(this.uuid(index));
      case 'fullName': return text(`${r.pick(firstNames)} ${r.pick(lastNames)}`);
      case 'firstName': return text(r.pick(firstNames));
      case 'lastName': return text(r.pick(lastNames));
      case 'email': return text(this.email());
      case 'username': return text(this.username());
      case 'date': {
        const [y, m, d] = civil(FIRST_DAY + r.intn(DAY_SPAN));
        return text(`${pad(y, 4)}-${pad(m, 2)}-${pad(d, 2)}`);
      }
      case 'dateTime': {
        const secs = FIRST_SECOND + r.intn(SECOND_SPAN);
        const [y, m, d] = civil(Math.floor(secs / 86400));
        const rest = secs % 86400;
        return text(`${pad(y, 4)}-${pad(m, 2)}-${pad(d, 2)}T${pad(Math.floor(rest / 3600), 2)}:${pad(Math.floor((rest % 3600) / 60), 2)}:${pad(rest % 60, 2)}Z`);
      }
      case 'timestamp': return { text: String(FIRST_SECOND + r.intn(SECOND_SPAN)), kind: 'Number' };
      case 'integer': {
        const [lo, hi] = bounds(field);
        return { text: String(lo + r.intn(hi - lo + 1)), kind: 'Number' };
      }
      case 'float': {
        const [lo, hi] = bounds(field);
        let v = lo + r.intn(hi - lo + 1);
        let sign = '';
        if (v < 0) {
          sign = '-';
          v = -v;
        }
        let digits = String(v);
        if (field.decimals > 0) {
          digits = '0'.repeat(Math.max(0, field.decimals + 1 - digits.length)) + digits;
          digits = `${digits.slice(0, digits.length - field.decimals)}.${digits.slice(digits.length - field.decimals)}`;
        }
        return { text: sign + digits, kind: 'Number' };
      }
      case 'boolean': return { text: r.next() >>> 31 === 1 ? 'true' : 'false', kind: 'Boolean' };
      case 'pick': return text(r.pick(field.values));
      case 'ipv4': return text(`${1 + r.intn(223)}.${r.intn(256)}.${r.intn(256)}.${1 + r.intn(254)}`);
      case 'url': return text(`https://${r.pick(urlWords)}.example.${r.pick(tlds)}/${r.pick(urlWords)}/${1 + r.intn(9999)}`);
      case 'company': return text(`${r.pick(companyWords)} ${r.pick(companySuffixes)}`);
      case 'city': return text(r.pick(cities));
      case 'country': return text(r.pick(countries));
      default: return text(this.sentence());
    }
  }
}

// quoteCSV writes a field, in double quotes when it needs them.
function quoteCSV(s) {
  const needs = /[",\r\n]/.test(s) || (s !== '' && (s[0] === ' ' || s[s.length - 1] === ' '));
  return needs ? `"${s.replaceAll('"', '""')}"` : s;
}

// generate makes the data set: fields is a list of {name, type, min, max,
// decimals, values}, and options holds count, seed, format ('json', 'jsonl' or
// 'csv') and pretty.
export function generate(fields, options) {
  const o = { count: 0, seed: '', format: 'json', pretty: false, ...options };
  validate(fields, o);
  const g = new Generator(o.seed);
  const rows = [];
  for (let i = 0; i < o.count; i++) rows.push(fields.map((field, j) => g.value(j, field)));

  if (o.format === 'csv') {
    const lines = [`${fields.map((field) => quoteCSV(field.name)).join(',')}\n`];
    for (const row of rows) lines.push(`${row.map((c) => quoteCSV(c.text)).join(',')}\n`);
    return lines.join('');
  }
  const object = (row) => {
    const v = newObject();
    fields.forEach((field, i) => {
      const c = row[i];
      if (c.kind === 'String') setMember(v, field.name, newString(c.text));
      else if (c.kind === 'Boolean') setMember(v, field.name, newBool(c.text === 'true'));
      else setMember(v, field.name, newNumber(c.text));
    });
    return v;
  };
  if (o.format === 'jsonl') return rows.map((row) => `${writeJSON(object(row))}\n`).join('');
  return `${writeJSON(newArray(rows.map(object)), o.pretty ? '  ' : '')}\n`;
}

// --- The page ---------------------------------------------------------------------

const DEFAULTS = {
  integer: { min: 1, max: 100 },
  float: { min: 0, max: 100, decimals: 2 },
  pick: { valuesText: 'red, green, blue' },
};

const parseValues = (text) => text.split(',').map((s) => s.trim()).filter((s) => s !== '');
const plural = (n, one, many) => `${n.toLocaleString('en-US')} ${n === 1 ? one : many}`;

// fromPreset turns the fields of a preset into the state of the editor.
const fromPreset = (fields) => fields.map((field) => ({ ...field, valuesText: field.values.join(', ') }));

const EXTENSIONS = { json: ['json', 'application/json'], jsonl: ['jsonl', 'application/x-ndjson'], csv: ['csv', 'text/csv'] };

export function init(lu) {
  const { $, el } = lu;

  const list = $('#md-fields');
  const count = $('#md-count');
  const seed = $('#md-seed');
  const format = $('#md-format');
  const pretty = $('#md-pretty');
  const output = $('#md-output');
  const outputSize = $('#md-output-size');
  const download = $('#md-download');
  const status = $('#md-status');

  // fields is what the editor holds, one entry for each row of the schema.
  let fields = fromPreset(PRESETS[0].fields);

  const toSchema = () => fields.map(({ name, type, min, max, decimals, valuesText }) => ({ name, type, min, max, decimals, values: parseValues(valuesText) }));

  const update = () => {
    pretty.disabled = format.value !== 'json';
    const rows = Number(count.value === '' ? 'x' : count.value);
    try {
      const text = generate(toSchema(), { count: rows, seed: seed.value, format: format.value, pretty: pretty.checked });
      output.value = text;
      outputSize.textContent = lu.formatBytes(new TextEncoder().encode(text).length);
      download.disabled = false;
      lu.setStatus(status, `Made ${plural(rows, 'row', 'rows')} of ${plural(fields.length, 'field', 'fields')} from the seed "${seed.value}".`, 'info');
    } catch (err) {
      output.value = '';
      outputSize.textContent = '';
      download.disabled = true;
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  };

  const numberInput = (label, value, min, max, apply) => {
    const input = el('input', { type: 'number', class: 'mono', value: Number.isNaN(value) ? '' : String(value), step: 'any', min, max, 'aria-label': label });
    input.addEventListener('input', () => {
      apply(input.value === '' ? Number.NaN : Number(input.value));
      update();
    });
    return el('label', { class: 'md-param' }, el('span', { text: label.split(' of ')[0] }), input);
  };

  const paramControls = (field, position) => {
    if (field.type === 'integer' || field.type === 'float') {
      const controls = [
        numberInput(`Minimum of field ${position}`, field.min, null, null, (n) => { field.min = n; }),
        numberInput(`Maximum of field ${position}`, field.max, null, null, (n) => { field.max = n; }),
      ];
      if (field.type === 'float') {
        controls.push(numberInput(`Decimals of field ${position}`, field.decimals, '0', String(MAX_DECIMALS), (n) => { field.decimals = n; }));
      }
      return controls;
    }
    if (field.type === 'pick') {
      const input = el('input', { type: 'text', class: 'mono', value: field.valuesText, autocomplete: 'off', spellcheck: 'false', placeholder: 'comma, separated, values', 'aria-label': `Values of field ${position}` });
      input.addEventListener('input', () => {
        field.valuesText = input.value;
        update();
      });
      return [el('label', { class: 'md-param md-param-wide' }, el('span', { text: 'Values' }), input)];
    }
    return [];
  };

  const render = (focus = null) => {
    list.replaceChildren(...fields.map((field, index) => {
      const position = index + 1;
      const name = el('input', { type: 'text', class: 'mono', value: field.name, autocomplete: 'off', spellcheck: 'false', placeholder: 'name', 'aria-label': `Name of field ${position}` });
      name.addEventListener('input', () => {
        field.name = name.value;
        update();
      });
      const type = el('select', { 'aria-label': `Type of field ${position}` }, ...TYPES.map((t) => el('option', { value: t.id, text: t.label })));
      type.value = field.type;
      type.addEventListener('change', () => {
        field.type = type.value;
        Object.assign(field, { min: 0, max: 0, decimals: 0, valuesText: '' }, DEFAULTS[field.type]);
        render({ index, what: 'type' });
        update();
      });
      const move = (label, by, enabled) => {
        const button = el('button', { type: 'button', class: 'btn btn-quiet btn-small', text: label, 'aria-label': `Move field ${position} ${label.toLowerCase()}`, disabled: !enabled });
        button.addEventListener('click', () => {
          [fields[index], fields[index + by]] = [fields[index + by], fields[index]];
          render({ index: index + by, what: label });
          update();
        });
        return button;
      };
      const remove = el('button', { type: 'button', class: 'btn btn-quiet btn-small', text: 'Remove', 'aria-label': `Remove field ${position}` });
      remove.addEventListener('click', () => {
        fields.splice(index, 1);
        render({ index: Math.min(index, fields.length - 1), what: 'Remove' });
        update();
      });
      const row = el('li', { class: 'md-field' },
        name, type,
        el('span', { class: 'md-params' }, ...paramControls(field, position)),
        el('span', { class: 'md-actions' }, move('Up', -1, index > 0), move('Down', 1, index < fields.length - 1), remove));
      row.dataset.position = String(position);
      return row;
    }));
    if (!focus || focus.index < 0) return;
    const row = list.children[focus.index];
    const target = focus.what === 'type' ? row.querySelector('select')
      : [...row.querySelectorAll('button:not([disabled])')].find((b) => b.textContent === focus.what) ?? row.querySelector('input');
    target?.focus();
  };

  const load = (preset) => {
    fields = fromPreset(preset.fields);
    render();
    update();
  };

  for (const button of lu.$$('[data-preset]')) button.addEventListener('click', () => load(PRESETS.find((p) => p.id === button.dataset.preset)));
  $('#md-add').addEventListener('click', () => {
    let n = fields.length + 1;
    while (fields.some((field) => field.name === `field${n}`)) n++;
    fields.push({ name: `field${n}`, type: 'fullName', min: 0, max: 0, decimals: 0, values: [], valuesText: '' });
    render({ index: fields.length - 1, what: 'name' });
    list.lastElementChild.querySelector('input').focus();
    update();
  });
  $('#md-clear').addEventListener('click', () => {
    fields = [];
    render();
    update();
  });
  $('#md-reseed').addEventListener('click', () => {
    seed.value = String(crypto.getRandomValues(new Uint32Array(1))[0]);
    update();
  });
  for (const control of [count, seed, format, pretty]) control.addEventListener('input', update);
  download.addEventListener('click', () => {
    const [extension, type] = EXTENSIONS[format.value];
    lu.triggerDownload(`mock-data.${extension}`, output.value, type);
  });

  render();
  update();
}

export const mcp = {
  generate: ({ fields, count = 10, seed = '', format = 'json', pretty = true } = {}) => {
    if (!Array.isArray(fields) || fields.length === 0) throw new Error('fields must contain at least one field');
    let usedSeed = seed;
    if (!usedSeed) {
      const buf = new Uint8Array(8);
      crypto.getRandomValues(buf);
      usedSeed = Array.from(buf, (b) => b.toString(16).padStart(2, '0')).join('');
    }
    const output = generate(fields, { count: Number(count) || 10, seed: usedSeed, format: format || 'json', pretty: Boolean(pretty) });
    return { seed: usedSeed, count: Number(count) || 10, format: format || 'json', output };
  },
};
