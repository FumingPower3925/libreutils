// Slug and Case Converter.
//
// This is the browser twin of the Go package pkg/tools/caseconv: the same
// split of a line into words, the same twelve cases and the same URL slug,
// character for character. The tests hold the two to each other.

export const MAX_SLUG_LENGTH = 1000;

export const DEFAULT_OPTIONS = { separator: '-', maxLength: 0 };

export const CASES = [
  { key: 'slug', label: 'URL slug' },
  { key: 'camel', label: 'camelCase' },
  { key: 'pascal', label: 'PascalCase' },
  { key: 'snake', label: 'snake_case' },
  { key: 'screaming', label: 'SCREAMING_SNAKE_CASE' },
  { key: 'kebab', label: 'kebab-case' },
  { key: 'cobol', label: 'COBOL-CASE' },
  { key: 'dot', label: 'dot.case' },
  { key: 'path', label: 'path/case' },
  { key: 'title', label: 'Title Case' },
  { key: 'sentence', label: 'Sentence case' },
  { key: 'lower', label: 'lower case' },
  { key: 'upper', label: 'UPPER CASE' },
];

export const SAMPLE_TEXT = `Café naïve: the Quick Brown Fox!
parseHTMLString
userID
getHTTPResponseCode
  user_profile-page.v2  `;

// Letters beyond ASCII and the ASCII a URL slug writes them with.
const TRANSLITERATION_DATA =
  'À=A Á=A Â=A Ã=A Ä=A Å=A Æ=AE Ç=C È=E É=E Ê=E Ë=E Ì=I Í=I Î=I Ï=I Ð=D Ñ=N Ò=O Ó=O Ô=O Õ=O Ö=O Ø=O Ù=U Ú=U Û=U Ü=U Ý=Y Þ=TH ' +
  'ß=ss à=a á=a â=a ã=a ä=a å=a æ=ae ç=c è=e é=e ê=e ë=e ì=i í=i î=i ï=i ð=d ñ=n ò=o ó=o ô=o õ=o ö=o ø=o ù=u ú=u û=u ü=u ý=y ' +
  'þ=th ÿ=y Ā=A ā=a Ă=A ă=a Ą=A ą=a Ć=C ć=c Ĉ=C ĉ=c Ċ=C ċ=c Č=C č=c Ď=D ď=d Đ=D đ=d Ē=E ē=e Ĕ=E ĕ=e Ė=E ė=e Ę=E ę=e Ě=E ě=e Ĝ=G ' +
  'ĝ=g Ğ=G ğ=g Ġ=G ġ=g Ģ=G ģ=g Ĥ=H ĥ=h Ħ=H ħ=h Ĩ=I ĩ=i Ī=I ī=i Ĭ=I ĭ=i Į=I į=i İ=I ı=i Ĳ=IJ ĳ=ij Ĵ=J ĵ=j Ķ=K ķ=k Ĺ=L ĺ=l Ļ=L ' +
  'ļ=l Ľ=L ľ=l Ŀ=L ŀ=l Ł=L ł=l Ń=N ń=n Ņ=N ņ=n Ň=N ň=n Ō=O ō=o Ŏ=O ŏ=o Ő=O ő=o Œ=OE œ=oe Ŕ=R ŕ=r Ŗ=R ŗ=r Ř=R ř=r Ś=S ś=s Ŝ=S ' +
  'ŝ=s Ş=S ş=s Š=S š=s Ţ=T ţ=t Ť=T ť=t Ŧ=T ŧ=t Ũ=U ũ=u Ū=U ū=u Ŭ=U ŭ=u Ů=U ů=u Ű=U ű=u Ų=U ų=u Ŵ=W ŵ=w Ŷ=Y ŷ=y Ÿ=Y Ź=Z ź=z Ż=Z ' +
  'ż=z Ž=Z ž=z Ș=S ș=s Ț=T ț=t ẞ=SS';

export const TRANSLITERATION = new Map(TRANSLITERATION_DATA.split(' ').filter((pair) => pair !== '').map((pair) => {
  const [from, to] = pair.split('=');
  return [from.codePointAt(0), to];
}));

export const transliterate = (ch) => TRANSLITERATION.get(ch.codePointAt(0)) ?? null;

// --- Characters ---------------------------------------------------------------------------------------

const LETTER = /\p{L}/u;
const UPPER = /\p{Lu}/u;
const NUMBER = /\p{N}/u;
const MARK = /\p{M}/u;

const chars = (s) => Array.from(s);
const isSpace = (ch) => {
  const cp = ch.codePointAt(0);
  if (cp === 32 || (cp >= 9 && cp <= 13)) return true;
  if (cp === 0x85 || cp === 0xa0 || cp === 0x1680 || (cp >= 0x2000 && cp <= 0x200a)) return true;
  return cp === 0x2028 || cp === 0x2029 || cp === 0x202f || cp === 0x205f || cp === 0x3000;
};
const isWordRune = (ch) => LETTER.test(ch) || NUMBER.test(ch) || MARK.test(ch);

// trim removes the spaces at both ends, by the same set of spaces as the Go engine.
function trim(s) {
  const list = chars(s);
  let from = 0;
  let to = list.length;
  while (from < to && isSpace(list[from])) from++;
  while (to > from && isSpace(list[to - 1])) to--;
  return list.slice(from, to).join('');
}

const single = (s, ch) => (chars(s).length === 1 ? s : ch);
const lowerRune = (ch) => (ch === '\u0130' ? ch : single(ch.toLowerCase(), ch));
const upperRune = (ch) => (ch === '\u0130' ? ch : single(ch.toUpperCase(), ch));
const lower = (s) => chars(s).map(lowerRune).join('');
const upper = (s) => chars(s).map(upperRune).join('');
const capitalize = (s) => chars(s).map((ch, i) => (i === 0 ? upperRune(ch) : lowerRune(ch))).join('');

const SEP = 0;
const UPPER_CLASS = 1;
const LOWER_CLASS = 2;
const DIGIT_CLASS = 3;
const MARK_CLASS = 4;

function classOf(ch) {
  if (UPPER.test(ch)) return UPPER_CLASS;
  if (LETTER.test(ch)) return LOWER_CLASS;
  if (NUMBER.test(ch)) return DIGIT_CLASS;
  if (MARK.test(ch)) return MARK_CLASS;
  return SEP;
}

// splitWords cuts a line into words. Anything that is not a letter, a digit
// or a mark separates words; so does a capital after a lower-case letter
// (userID), and the last capital of a run of capitals that starts a word (the
// S of HTMLString), and one that starts a capitalized word after a digit (the
// P of html5Parser). Apostrophes vanish (don't is dont).
export function splitWords(line) {
  const list = chars(line);
  const n = list.length;
  const words = [];
  let cur = [];
  const flush = () => {
    if (cur.length > 0) {
      words.push(cur.join(''));
      cur = [];
    }
  };
  let prev = SEP;
  for (let i = 0; i < n; i++) {
    const ch = list[i];
    if (ch === "'" || ch === '\u2019') continue;
    const c = classOf(ch);
    if (c === SEP) {
      flush();
      prev = SEP;
      continue;
    }
    if (c === MARK_CLASS) {
      cur.push(ch);
      continue;
    }
    if (cur.length > 0 && c === UPPER_CLASS) {
      const followedByLower = i + 1 < n && classOf(list[i + 1]) === LOWER_CLASS;
      if (prev === LOWER_CLASS || ((prev === DIGIT_CLASS || prev === UPPER_CLASS) && followedByLower)) flush();
    }
    cur.push(ch);
    prev = c;
  }
  flush();
  return words;
}

// slugWords cuts a line into the lower-case ASCII words of a slug. Only
// separators split: a slug keeps a word as it is written.
function slugWords(line) {
  const words = [];
  let cur = '';
  const flush = () => {
    if (cur !== '') {
      words.push(cur);
      cur = '';
    }
  };
  for (const ch of line) {
    const cp = ch.codePointAt(0);
    if ((cp >= 97 && cp <= 122) || (cp >= 48 && cp <= 57)) cur += ch;
    else if (cp >= 65 && cp <= 90) cur += String.fromCharCode(cp + 32);
    else if (cp === 39 || cp === 0x2019 || (cp >= 0x300 && cp <= 0x36f)) continue;
    else {
      const t = TRANSLITERATION.get(cp);
      if (t === undefined) flush();
      else for (const c of t) cur += c >= 'A' && c <= 'Z' ? String.fromCharCode(c.charCodeAt(0) + 32) : c;
    }
  }
  flush();
  return words;
}

// slug writes a line as a URL slug: lower-case ASCII words joined by the
// separator, cut at a word if it is longer than max (which is 0 for no limit).
export function slug(line, separator, max) {
  let out = slugWords(line).join(separator);
  if (max > 0 && out.length > max) {
    let cut = out.slice(0, max);
    if (out.slice(max, max + 1) !== separator) {
      const at = cut.lastIndexOf(separator);
      if (at > 0) cut = cut.slice(0, at);
    }
    out = cut.replace(separator === '-' ? /-+$/ : /_+$/, '');
  }
  return out;
}

const hasSpace = (s) => chars(s).some(isSpace);

// titleText capitalizes every word of a text and keeps the rest as it is.
function titleText(line) {
  const list = chars(line);
  const n = list.length;
  let inWord = false;
  return list.map((ch, i) => {
    if (isWordRune(ch)) {
      const out = inWord ? lowerRune(ch) : upperRune(ch);
      inWord = true;
      return out;
    }
    if (!((ch === "'" || ch === '\u2019') && inWord && i + 1 < n && isWordRune(list[i + 1]))) inWord = false;
    return ch;
  }).join('');
}

// sentenceText lower-cases a text and capitalizes the first letter of every
// sentence.
function sentenceText(line) {
  const list = chars(lower(line));
  const n = list.length;
  let capital = true;
  return list.map((ch, i) => {
    if (capital && LETTER.test(ch)) {
      capital = false;
      return upperRune(ch);
    }
    if (capital && NUMBER.test(ch)) capital = false;
    else if ((ch === '.' || ch === '!' || ch === '?' || ch === '\u2026') && (i + 1 === n || isSpace(list[i + 1]))) capital = true;
    return ch;
  }).join('');
}

// convertLine writes one line in one case.
function convertLine(key, line, o) {
  const words = splitWords(line);
  switch (key) {
    case 'slug': return slug(line, o.separator, o.maxLength);
    case 'camel': return words.map((w, i) => (i === 0 ? lower(w) : capitalize(w))).join('');
    case 'pascal': return words.map(capitalize).join('');
    case 'snake': return words.map(lower).join('_');
    case 'screaming': return words.map(upper).join('_');
    case 'kebab': return words.map(lower).join('-');
    case 'cobol': return words.map(upper).join('-');
    case 'dot': return words.map(lower).join('.');
    case 'path': return words.map(lower).join('/');
    case 'title': return hasSpace(line) ? titleText(line) : words.map(capitalize).join(' ');
    case 'sentence': return hasSpace(line) ? sentenceText(line) : sentenceText(words.join(' '));
    case 'lower': return lower(line);
    case 'upper': return upper(line);
    default: return '';
  }
}

const MAX_LENGTH_ERROR = `the maximum length must be a whole number from 0 to ${MAX_SLUG_LENGTH}`;

export function validateOptions(o) {
  if (o.separator !== '-' && o.separator !== '_') throw new Error('the separator must be - or _');
  if (!Number.isInteger(o.maxLength) || o.maxLength < 0 || o.maxLength > MAX_SLUG_LENGTH) throw new Error(MAX_LENGTH_ERROR);
}

// parseMaxLength reads the maximum length field: empty means no limit.
export function parseMaxLength(text) {
  const s = text.replace(/^[ \t\r\n]+|[ \t\r\n]+$/g, '');
  if (s === '') return 0;
  if (!/^[0-9]+$/.test(s) || s.length > 4) throw new Error(MAX_LENGTH_ERROR);
  const n = Number(s);
  if (n > MAX_SLUG_LENGTH) throw new Error(MAX_LENGTH_ERROR);
  return n;
}

// convert writes a text, line by line, in every case.
export function convert(input, o) {
  validateOptions(o);
  const text = input.replaceAll('\r\n', '\n').replaceAll('\r', '\n');
  const res = { outputs: [], lines: 0, warnings: [] };
  if (trim(text) === '') {
    res.outputs = CASES.map((c) => ({ key: c.key, label: c.label, value: '' }));
    return res;
  }
  let lines = text.split('\n');
  if (lines[lines.length - 1] === '') lines = lines.slice(0, -1);
  res.lines = lines.length;
  lines = lines.map(trim);
  res.outputs = CASES.map((c) => ({ key: c.key, label: c.label, value: lines.map((line) => convertLine(c.key, line, o)).join('\n') }));
  lines.forEach((line, j) => {
    if (line === '' || slug(line, '-', 0) !== '') return;
    res.warnings.push(lines.length === 1
      ? 'The slug is empty, because the text has no letters or digits that can be written in ASCII.'
      : `Line ${j + 1}: the slug is empty, because the line has no letters or digits that can be written in ASCII.`);
  });
  return res;
}

const errorText = (err) => {
  const text = String(err.message);
  return text.charAt(0).toUpperCase() + text.slice(1) + '.';
};

export function init(lu) {
  const { $ } = lu;

  const input = $('#cc-input');
  const separator = $('#cc-sep');
  const maxLength = $('#cc-max');
  const status = $('#cc-status');
  const warnings = $('#cc-warnings');
  const empty = $('#cc-empty');
  const outputs = new Map(CASES.map((c) => [c.key, $(`#cc-out-${c.key}`)]));

  const clearOutputs = () => {
    for (const field of outputs.values()) {
      field.value = '';
      field.rows = 1;
    }
  };

  const render = () => {
    let res;
    try {
      res = convert(input.value, { separator: separator.value, maxLength: parseMaxLength(maxLength.value) });
    } catch (err) {
      lu.setStatus(status, errorText(err), 'error');
      clearOutputs();
      warnings.replaceChildren();
      warnings.hidden = true;
      return;
    }
    lu.setStatus(status);
    empty.hidden = input.value.trim() !== '';
    for (const { key, value } of res.outputs) {
      const field = outputs.get(key);
      field.value = value;
      field.rows = Math.min(Math.max(res.lines, 1), 6);
    }
    warnings.replaceChildren(...res.warnings.map((text) => lu.el('li', { class: 'cc-warning', text })));
    warnings.hidden = res.warnings.length === 0;
  };

  input.addEventListener('input', render);
  separator.addEventListener('change', render);
  maxLength.addEventListener('input', render);
  $('#cc-sample').addEventListener('click', () => {
    input.value = SAMPLE_TEXT;
    render();
  });
  $('#cc-clear').addEventListener('click', () => {
    input.value = '';
    render();
    input.focus();
  });
  render();
}

export const mcp = {
  convert: ({ text, separator = '-', max_length = 0 } = {}) => {
    if (typeof text !== 'string' || text === '') throw new Error('text is required');
    return convert(text, { separator: separator || '-', maxLength: Number(max_length) || 0 });
  },
};
