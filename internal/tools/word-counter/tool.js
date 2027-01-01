// Word and Character Counter.
//
// This is the browser twin of the Go package pkg/tools/wordcount: the same
// words, characters, graphemes, sentences, reading times, readability and
// keyword table for the same text, digit for digit. The tests hold the two to
// each other.

export const READING_WPM = 225;
export const SPEAKING_WPM = 135;

export const SAMPLE_TEXT = `Good tools stay out of your way. A word counter should tell you how long a text is, how long it takes to read, and which words it leans on, and it should do that without sending a single letter anywhere.

This paragraph is the second one. It has three sentences, and none of them is hard to read! Short words and short sentences make a text easy to follow; long, winding sentences full of subordinate clauses and unnecessary complications do not.

Try the limits below: a tweet, a text message and a search result all cut a message off at a different length. Café, naïve and résumé count as one character each.`;

export const LIMITS = [
  { key: 'sms', label: 'SMS, one message', max: 160 },
  { key: 'meta-title', label: 'Meta title, about', max: 60 },
  { key: 'meta-description', label: 'Meta description, about', max: 160 },
  { key: 'x-post', label: 'X post', max: 280 },
  { key: 'bluesky-post', label: 'Bluesky post', max: 300 },
];

// The common English words the keyword table can leave out.
const STOP_WORDS = new Set([
  'a', 'about', 'above', 'after', 'again', 'against', 'all', 'am', 'an', 'and', 'any', 'are', 'as', 'at', 'be', 'because', 'been', 'before', 'being', 'below', 'between', 'both', 'but',
  'by', 'can', 'could', 'did', 'do', 'does', 'doing', 'down', 'during', 'each', 'few', 'for', 'from', 'further', 'had', 'has', 'have', 'having', 'he', 'her', 'here', 'hers', 'him', 'his',
  'how', 'i', 'if', 'in', 'into', 'is', 'it', 'its', 'just', 'me', 'more', 'most', 'my', 'no', 'nor', 'not', 'now', 'of', 'off', 'on', 'once', 'only', 'or', 'other', 'our', 'out', 'over', 'own', 'same',
  'she', 'should', 'so', 'some', 'such', 'than', 'that', 'the', 'their', 'them', 'then', 'there', 'these', 'they', 'this', 'those', 'through', 'to', 'too', 'under', 'until', 'up',
  'very', 'was', 'we', 'were', 'what', 'when', 'where', 'which', 'while', 'who', 'whom', 'why', 'will', 'with', 'would', 'you', 'your', 'aren\'t', 'can\'t', 'couldn\'t', 'didn\'t',
  'doesn\'t', 'don\'t', 'hadn\'t', 'hasn\'t', 'haven\'t', 'he\'s', 'i\'m', 'i\'ve', 'isn\'t', 'it\'s', 'let\'s', 'she\'s', 'shouldn\'t', 'that\'s', 'there\'s', 'they\'re', 'wasn\'t',
  'we\'re', 'weren\'t', 'won\'t', 'wouldn\'t', 'you\'re',
]);

// --- Characters ---------------------------------------------------------------------------------------

const toCodePoints = (text) => Array.from(text, (ch) => ch.codePointAt(0));
// String.fromCodePoint(...cps) passes every code point as an argument, which
// throws a RangeError for a long token, so the string is built in chunks.
const CODE_POINT_CHUNK = 8192;
const fromCodePoints = (cps) => {
  if (cps.length <= CODE_POINT_CHUNK) return String.fromCodePoint(...cps);
  let out = '';
  for (let i = 0; i < cps.length; i += CODE_POINT_CHUNK) out += String.fromCodePoint(...cps.slice(i, i + CODE_POINT_CHUNK));
  return out;
};
const sliceString = (cps, from, to) => cps.slice(from, to).map((cp) => String.fromCodePoint(cp)).join('');

const LETTER = /\p{L}/u;
const NUMBER = /\p{N}/u;
const MARK = /\p{M}/u;

const isLetter = (cp) => (cp < 128 ? (cp >= 65 && cp <= 90) || (cp >= 97 && cp <= 122) : LETTER.test(String.fromCodePoint(cp)));
const isNumber = (cp) => (cp < 128 ? cp >= 48 && cp <= 57 : NUMBER.test(String.fromCodePoint(cp)));
const isMark = (cp) => cp >= 0x300 && MARK.test(String.fromCodePoint(cp));
const isWordRune = (cp) => isLetter(cp) || isNumber(cp) || isMark(cp);
const isASCIIDigit = (cp) => cp >= 48 && cp <= 57;

function isSpace(cp) {
  if (cp === 32 || (cp >= 9 && cp <= 13)) return true;
  if (cp === 0x85 || cp === 0xa0 || cp === 0x1680 || (cp >= 0x2000 && cp <= 0x200a)) return true;
  return cp === 0x2028 || cp === 0x2029 || cp === 0x202f || cp === 0x205f || cp === 0x3000;
}

// lowerRune lowers a code point to one code point, or leaves it alone.
function lowerRune(cp) {
  if (cp === 0x130) return cp;
  const lowered = Array.from(String.fromCodePoint(cp).toLowerCase());
  return lowered.length === 1 ? lowered[0].codePointAt(0) : cp;
}

const lower = (s) => fromCodePoints(toCodePoints(s).map(lowerRune));

const normalize = (text) => text.replaceAll('\r\n', '\n').replaceAll('\r', '\n');

// wordTokens splits a text into its words: runs of letters, digits and
// marks. An apostrophe or a hyphen between two of them joins them (don't,
// well-known), and so does a dot or a comma between two digits (3.14).
export function wordTokens(text) {
  const runes = toCodePoints(text);
  const n = runes.length;
  const out = [];
  let i = 0;
  while (i < n) {
    if (!isWordRune(runes[i])) {
      i++;
      continue;
    }
    const start = i;
    while (i < n) {
      const r = runes[i];
      if (isWordRune(r)) i++;
      else if ((r === 39 || r === 0x2019 || r === 45) && i + 1 < n && isWordRune(runes[i + 1])) i++;
      else if ((r === 46 || r === 44) && isASCIIDigit(runes[i - 1]) && i + 1 < n && isASCIIDigit(runes[i + 1])) i++;
      else break;
    }
    out.push(sliceString(runes, start, i));
  }
  return out;
}

// paragraphs are the blocks of lines between blank lines.
function paragraphs(text) {
  const out = [];
  let block = [];
  const flush = () => {
    if (block.length > 0) {
      out.push(block.join('\n'));
      block = [];
    }
  };
  for (const line of text.split('\n')) {
    if (toCodePoints(line).every(isSpace)) flush();
    else block.push(line);
  }
  flush();
  return out;
}

const isTerminator = (cp) => cp === 46 || cp === 33 || cp === 63 || cp === 0x2026;
const isCloser = (cp) => cp === 34 || cp === 39 || cp === 41 || cp === 93 || cp === 0x201d || cp === 0x2019 || cp === 0xbb;

// sentencesIn counts the sentences of one paragraph: the stretches of words
// that end at . ! ? or an ellipsis followed by a space or the end.
function sentencesIn(p) {
  const runes = toCodePoints(p);
  const n = runes.length;
  let count = 0;
  let hasWord = false;
  for (let i = 0; i < n; i++) {
    const r = runes[i];
    if (isWordRune(r)) {
      hasWord = true;
      continue;
    }
    if (!isTerminator(r)) continue;
    let j = i + 1;
    while (j < n && (isTerminator(runes[j]) || isCloser(runes[j]))) j++;
    if (j === n || isSpace(runes[j])) {
      if (hasWord) {
        count++;
        hasWord = false;
      }
      i = j - 1;
    }
  }
  if (hasWord) count++;
  return count;
}

const isExtend = (cp) => isMark(cp) || cp === 0x200c || (cp >= 0x1f3fb && cp <= 0x1f3ff) || (cp >= 0xe0020 && cp <= 0xe007f);
const isRegional = (cp) => cp >= 0x1f1e6 && cp <= 0x1f1ff;

function isPictographic(cp) {
  if (cp === 0xa9 || cp === 0xae || cp === 0x203c || cp === 0x2049 || cp === 0x2122 || cp === 0x2139 || cp === 0x24c2 || cp === 0x3030 || cp === 0x303d || cp === 0x3297 || cp === 0x3299) return true;
  if ((cp >= 0x2194 && cp <= 0x21aa) || (cp >= 0x231a && cp <= 0x23ff) || (cp >= 0x25aa && cp <= 0x25fe) || (cp >= 0x2600 && cp <= 0x27bf)
    || (cp >= 0x2934 && cp <= 0x2935) || (cp >= 0x2b05 && cp <= 0x2b55)) return true;
  return cp >= 0x1f000 && cp <= 0x1faff;
}

const isControl = (cp) => cp < 0x20 || (cp >= 0x7f && cp < 0xa0);

// countGraphemes counts what a reader sees as one character: a base with the
// marks that follow it, an emoji with its modifiers and joined emoji, a flag,
// and a line break.
export function countGraphemes(runes) {
  const n = runes.length;
  let count = 0;
  let i = 0;
  while (i < n) {
    const r = runes[i];
    i++;
    count++;
    if (r === 13 && i < n && runes[i] === 10) {
      i++;
      continue;
    }
    if (isControl(r)) continue;
    if (isRegional(r) && i < n && isRegional(runes[i])) i++;
    while (i < n) {
      const c = runes[i];
      if (isExtend(c)) i++;
      else if (c === 0x200d) {
        i++;
        if (i < n && isPictographic(runes[i])) i++;
      } else break;
    }
  }
  return count;
}

// --- Words ----------------------------------------------------------------------------------------------

const VOWELS = 'aeiouyàáâãäåæèéêëìíîïòóôõöøùúûüýÿœ';
const isVowel = (cp) => VOWELS.includes(String.fromCodePoint(cp));

// syllables estimates the syllables of an English word: the groups of
// vowels, less the silent final e, es and ed.
export function syllables(word) {
  const w = toCodePoints(lower(word));
  let groups = 0;
  let prev = false;
  for (const r of w) {
    const v = isVowel(r);
    if (v && !prev) groups++;
    prev = v;
  }
  const s = fromCodePoints(w);
  if (groups > 1) {
    if (s.endsWith('e')) {
      if (!(s.endsWith('le') && w.length >= 3 && !isVowel(w[w.length - 3]))) groups--;
    } else if (s.endsWith('ed') && !s.endsWith('ted') && !s.endsWith('ded')) {
      groups--;
    } else if (s.endsWith('es')) {
      const kept = ['ses', 'zes', 'ces', 'ges', 'xes', 'ches', 'shes'].some((suffix) => s.endsWith(suffix));
      if (!kept) groups--;
    }
  }
  return Math.max(groups, 1);
}

// round rounds half away from zero to the given number of decimals.
function round(v, decimals) {
  const p = 10 ** decimals;
  let r = Math.floor(Math.abs(v) * p + 0.5) / p;
  if (v < 0) r = -r;
  return r === 0 ? 0 : r;
}

const roundDiv = (a, b) => Math.floor((2 * a + b) / (2 * b));

export function formatDuration(seconds, words) {
  if (words === 0) return '0 sec';
  if (seconds === 0) return '< 1 sec';
  if (seconds < 60) return `${seconds} sec`;
  if (seconds % 60 === 0) return `${seconds / 60} min`;
  return `${Math.floor(seconds / 60)} min ${seconds % 60} sec`;
}

function fleschLabel(score) {
  if (score >= 90) return 'Very easy';
  if (score >= 80) return 'Easy';
  if (score >= 70) return 'Fairly easy';
  if (score >= 60) return 'Plain English';
  if (score >= 50) return 'Fairly difficult';
  if (score >= 30) return 'Difficult';
  return 'Very difficult';
}

const encoder = new TextEncoder();

export function analyze(input) {
  const text = normalize(input);
  const runes = toCodePoints(text);
  const s = {
    words: 0, characters: runes.length, charactersNoSpaces: 0, bytes: encoder.encode(text).length, graphemes: countGraphemes(runes), runes: runes.length,
    sentences: 0, paragraphs: 0, lines: 0, syllables: 0, readingSeconds: 0, speakingSeconds: 0, readingText: '', speakingText: '',
    readable: false, flesch: 0, fleschText: '', grade: 0, gradeText: '', fleschLabel: '',
  };
  for (const r of runes) if (!isSpace(r)) s.charactersNoSpaces++;
  const tokens = wordTokens(text);
  s.words = tokens.length;
  for (const token of tokens) s.syllables += syllables(token);
  const paras = paragraphs(text);
  s.paragraphs = paras.length;
  for (const p of paras) s.sentences += sentencesIn(p);
  if (text !== '') {
    s.lines = text.split('\n').length;
    if (text.endsWith('\n')) s.lines--;
  }
  s.readingSeconds = roundDiv(s.words * 60, READING_WPM);
  s.speakingSeconds = roundDiv(s.words * 60, SPEAKING_WPM);
  s.readingText = formatDuration(s.readingSeconds, s.words);
  s.speakingText = formatDuration(s.speakingSeconds, s.words);
  s.fleschText = '–';
  s.gradeText = '–';
  if (s.words > 0 && s.sentences > 0) {
    s.readable = true;
    const perSentence = s.words / s.sentences;
    const perWord = s.syllables / s.words;
    s.flesch = Math.min(Math.max(round(206.835 - 1.015 * perSentence - 84.6 * perWord, 1), 0), 100);
    s.grade = Math.max(round(0.39 * perSentence + 11.8 * perWord - 15.59, 1), 0);
    s.fleschText = String(s.flesch);
    s.gradeText = String(s.grade);
    s.fleschLabel = fleschLabel(s.flesch);
  }
  return s;
}

// compare orders strings by code point.
function compare(a, b) {
  const ra = toCodePoints(a);
  const rb = toCodePoints(b);
  for (let i = 0; i < ra.length && i < rb.length; i++) {
    if (ra[i] !== rb[i]) return ra[i] < rb[i] ? -1 : 1;
  }
  return ra.length - rb.length;
}

// topWords counts the words of a text, lower-cased, and lists the limit most
// frequent, the most used first and alphabetically among equals. With
// ignoreCommon, the common English words and numbers are left out.
export function topWords(text, ignoreCommon, limit) {
  const tokens = wordTokens(normalize(text));
  const out = { total: tokens.length, unique: 0, rows: [] };
  const counts = new Map();
  const order = [];
  for (const token of tokens) {
    const word = lower(token.replaceAll('\u2019', "'"));
    if (ignoreCommon && (STOP_WORDS.has(word) || !LETTER.test(word))) continue;
    if (!counts.has(word)) {
      counts.set(word, 0);
      order.push(word);
    }
    counts.set(word, counts.get(word) + 1);
  }
  out.unique = order.length;
  if (limit <= 0) return out;
  order.sort((a, b) => (counts.get(a) !== counts.get(b) ? counts.get(b) - counts.get(a) : compare(a, b)));
  for (const word of order.slice(0, Math.min(limit, order.length))) {
    const percent = round((counts.get(word) * 100) / out.total, 1);
    out.rows.push({ word, count: counts.get(word), percent, percentText: String(percent) });
  }
  return out;
}

// usageState says how full a limit is: "ok", "near" from nine tenths, or "over".
export function usageState(count, limit) {
  if (count > limit) return 'over';
  if (count * 10 >= limit * 9) return 'near';
  return 'ok';
}

// summary writes the figures as text to copy.
export function summary(s) {
  const lines = [
    `Words: ${s.words}`,
    `Characters: ${s.characters} with spaces, ${s.charactersNoSpaces} without`,
    `UTF-8 bytes: ${s.bytes}`,
    `Graphemes: ${s.graphemes}, runes: ${s.runes}`,
    `Sentences: ${s.sentences}`,
    `Paragraphs: ${s.paragraphs}`,
    `Lines: ${s.lines}`,
    `Reading time: ${s.readingText}`,
    `Speaking time: ${s.speakingText}`,
  ];
  if (s.readable) {
    lines.push(`Flesch reading ease: ${s.fleschText} (${s.fleschLabel})`, `Grade level: ${s.gradeText}`);
  } else {
    lines.push('Readability: not enough text');
  }
  return lines.join('\n');
}

// --- The page -----------------------------------------------------------------------------------------

const TILES = [
  ['words', 'wc-words'], ['characters', 'wc-chars'], ['charactersNoSpaces', 'wc-chars-nospace'], ['bytes', 'wc-bytes'], ['graphemes', 'wc-graphemes'],
  ['runes', 'wc-runes'], ['sentences', 'wc-sentences'], ['paragraphs', 'wc-paragraphs'], ['lines', 'wc-lines'],
];

const KEYWORD_ROWS = 10;

export function init(lu) {
  const { $, el } = lu;

  const input = $('#wc-input');
  const empty = $('#wc-empty');
  const stopwords = $('#wc-stopwords');
  const keywordBody = $('#wc-keywords-body');
  const keywordWrap = keywordBody.closest('.table-wrap');
  const keywordEmpty = $('#wc-keywords-empty');
  const keywordNote = $('#wc-keywords-note');
  const tiles = TILES.map(([field, id]) => [field, $(`#${id}`)]);
  const reading = $('#wc-reading');
  const speaking = $('#wc-speaking');
  const flesch = $('#wc-flesch');
  const fleschNote = $('#wc-flesch-label');
  const grade = $('#wc-grade');
  const bars = LIMITS.map((limit) => ({ limit, row: $(`#wc-limit-${limit.key}-row`), bar: $(`#wc-limit-${limit.key}`), text: $(`#wc-limit-${limit.key}-text`) }));

  let stats = analyze('');

  const status = $('#wc-status');
  const render = () => {
    try {
      draw();
      lu.setStatus(status);
    } catch (err) {
      // Never leave the tiles half drawn without a word about it.
      lu.setStatus(status, `The text could not be counted: ${lu.errorText(err)}`, 'error');
    }
  };
  const draw = () => {
    const text = input.value;
    stats = analyze(text);
    empty.hidden = text !== '';
    for (const [field, node] of tiles) node.textContent = String(stats[field]);
    reading.textContent = stats.readingText;
    speaking.textContent = stats.speakingText;
    flesch.textContent = stats.fleschText;
    fleschNote.textContent = stats.readable ? stats.fleschLabel : 'Needs a sentence';
    grade.textContent = stats.gradeText;
    for (const { limit, row, bar, text: label } of bars) {
      bar.max = limit.max;
      bar.value = Math.min(stats.graphemes, limit.max);
      row.dataset.state = usageState(stats.graphemes, limit.max);
      label.textContent = `${stats.graphemes} / ${limit.max}`;
    }
    const top = topWords(text, stopwords.checked, KEYWORD_ROWS);
    keywordBody.replaceChildren(...top.rows.map((row, index) => el('tr', {},
      el('td', { class: 'mono', text: String(index + 1) }),
      el('th', { scope: 'row', class: 'mono', text: row.word }),
      el('td', { class: 'mono', text: String(row.count) }),
      el('td', { class: 'mono', text: `${row.percentText}%` }),
    )));
    keywordWrap.hidden = top.rows.length === 0;
    keywordEmpty.hidden = top.rows.length > 0;
    keywordNote.textContent = top.rows.length === 0 ? '' : `${top.unique} different ${top.unique === 1 ? 'word' : 'words'} in ${top.total} ${top.total === 1 ? 'word' : 'words'}.`;
  };

  input.addEventListener('input', render);
  stopwords.addEventListener('change', render);
  $('#wc-sample').addEventListener('click', () => {
    input.value = SAMPLE_TEXT;
    render();
  });
  $('#wc-clear').addEventListener('click', () => {
    input.value = '';
    render();
    input.focus();
  });
  $('#wc-copy').addEventListener('click', (event) => lu.copyText(summary(stats), event.currentTarget));
  render();
}

export const mcp = {
  analyze: ({ text = '', ignore_common = true, top_limit } = {}) => {
    let limit = 10;
    if (top_limit !== undefined && top_limit !== null) {
      limit = Number(top_limit);
      if (!Number.isFinite(limit) || limit < 0) throw new Error('top_limit must be non-negative');
    }
    const stats = analyze(String(text));
    return { stats, summary: summary(stats), keywords: topWords(String(text), Boolean(ignore_common), limit) };
  },
};
