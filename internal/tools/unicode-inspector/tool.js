// Unicode Character Inspector: pure-JS twin of pkg/tools/unicodeinfo plus DOM wiring.

export const SAMPLES = {
  // ASCII + Catalan + CJK + Rocket + Technologist emoji ZWJ sequence
  mixed: 'Caf\u00e8 \u00e7 \u4e2d\u6587 \u{1f680} \u{1f468}\u200d\u{1f4bb}',
  // BOM + ZWSP + NBSP + Trojan Source RLO + LRI/PDI
  hidden: '\ufeffaccess\u200bLevel\u00a0=\u202e"user"\u2066// admin\u2069',
  // Mixed-script Cyrillic homoglyph + decomposed accent + fi ligature + superscript
  norm: 'p\u0430ypal.com cafe\u0301 \ufb01\u00b2 \uff21',
};

const SPECIAL_CHARS = new Map([
  [0x0000, { pill: '[NUL]', note: 'Null character', invisible: false, bidi: false }],
  [0x0007, { pill: '[BEL]', note: 'Bell control', invisible: false, bidi: false }],
  [0x0008, { pill: '[BS]', note: 'Backspace', invisible: false, bidi: false }],
  [0x0009, { pill: '[TAB]', note: 'Horizontal tab', invisible: false, bidi: false }],
  [0x000a, { pill: '[LF]', note: 'Line feed (newline)', invisible: false, bidi: false }],
  [0x000b, { pill: '[VT]', note: 'Vertical tab', invisible: false, bidi: false }],
  [0x000c, { pill: '[FF]', note: 'Form feed', invisible: false, bidi: false }],
  [0x000d, { pill: '[CR]', note: 'Carriage return', invisible: false, bidi: false }],
  [0x001b, { pill: '[ESC]', note: 'Escape control', invisible: false, bidi: false }],
  [0x0020, { pill: '[SP]', note: 'ASCII space', invisible: false, bidi: false }],
  [0x007f, { pill: '[DEL]', note: 'Delete control', invisible: false, bidi: false }],
  [0x00a0, { pill: '[NBSP]', note: 'No-break space', invisible: false, bidi: false }],
  [0x00ad, { pill: '[SHY]', note: 'Soft hyphen (invisible)', invisible: true, bidi: false }],
  [0x034f, { pill: '[CGJ]', note: 'Combining grapheme joiner', invisible: true, bidi: false }],
  [0x061c, { pill: '[ALM]', note: 'Arabic letter mark (BiDi)', invisible: true, bidi: true }],
  [0x1680, { pill: '[OSPM]', note: 'Ogham space mark', invisible: false, bidi: false }],
  [0x180e, { pill: '[MVS]', note: 'Mongolian vowel separator', invisible: true, bidi: false }],
  [0x2000, { pill: '[NQSP]', note: 'En quad', invisible: false, bidi: false }],
  [0x2001, { pill: '[MQSP]', note: 'Em quad', invisible: false, bidi: false }],
  [0x2002, { pill: '[ENSP]', note: 'En space', invisible: false, bidi: false }],
  [0x2003, { pill: '[EMSP]', note: 'Em space', invisible: false, bidi: false }],
  [0x2004, { pill: '[3/MSP]', note: 'Three-per-em space', invisible: false, bidi: false }],
  [0x2005, { pill: '[4/MSP]', note: 'Four-per-em space', invisible: false, bidi: false }],
  [0x2006, { pill: '[6/MSP]', note: 'Six-per-em space', invisible: false, bidi: false }],
  [0x2007, { pill: '[FSP]', note: 'Figure space', invisible: false, bidi: false }],
  [0x2008, { pill: '[PSP]', note: 'Punctuation space', invisible: false, bidi: false }],
  [0x2009, { pill: '[THSP]', note: 'Thin space', invisible: false, bidi: false }],
  [0x200a, { pill: '[HSP]', note: 'Hair space', invisible: false, bidi: false }],
  [0x200b, { pill: '[ZWSP]', note: 'Zero-width space', invisible: true, bidi: false }],
  [0x200c, { pill: '[ZWNJ]', note: 'Zero-width non-joiner', invisible: true, bidi: false }],
  [0x200d, { pill: '[ZWJ]', note: 'Zero-width joiner', invisible: true, bidi: false }],
  [0x200e, { pill: '[LRM]', note: 'Left-to-right mark (BiDi)', invisible: true, bidi: true }],
  [0x200f, { pill: '[RLM]', note: 'Right-to-left mark (BiDi)', invisible: true, bidi: true }],
  [0x2028, { pill: '[LS]', note: 'Line separator', invisible: false, bidi: false }],
  [0x2029, { pill: '[PS]', note: 'Paragraph separator', invisible: false, bidi: false }],
  [0x202a, { pill: '[LRE]', note: 'Left-to-right embedding (BiDi override)', invisible: true, bidi: true }],
  [0x202b, { pill: '[RLE]', note: 'Right-to-left embedding (BiDi override)', invisible: true, bidi: true }],
  [0x202c, { pill: '[PDF]', note: 'Pop directional formatting (BiDi)', invisible: true, bidi: true }],
  [0x202d, { pill: '[LRO]', note: 'Left-to-right override (Trojan Source BiDi)', invisible: true, bidi: true }],
  [0x202e, { pill: '[RLO]', note: 'Right-to-left override (Trojan Source BiDi)', invisible: true, bidi: true }],
  [0x202f, { pill: '[NNBSP]', note: 'Narrow no-break space', invisible: false, bidi: false }],
  [0x205f, { pill: '[MMSP]', note: 'Medium mathematical space', invisible: false, bidi: false }],
  [0x2060, { pill: '[WJ]', note: 'Word joiner (zero-width)', invisible: true, bidi: false }],
  [0x2061, { pill: '[FA]', note: 'Function application (invisible)', invisible: true, bidi: false }],
  [0x2062, { pill: '[IT]', note: 'Invisible times', invisible: true, bidi: false }],
  [0x2063, { pill: '[IS]', note: 'Invisible separator', invisible: true, bidi: false }],
  [0x2064, { pill: '[IP]', note: 'Invisible plus', invisible: true, bidi: false }],
  [0x2066, { pill: '[LRI]', note: 'Left-to-right isolate (Trojan Source BiDi)', invisible: true, bidi: true }],
  [0x2067, { pill: '[RLI]', note: 'Right-to-left isolate (Trojan Source BiDi)', invisible: true, bidi: true }],
  [0x2068, { pill: '[FSI]', note: 'First strong isolate (Trojan Source BiDi)', invisible: true, bidi: true }],
  [0x2069, { pill: '[PDI]', note: 'Pop directional isolate (Trojan Source BiDi)', invisible: true, bidi: true }],
  [0x3000, { pill: '[IDSP]', note: 'Ideographic space', invisible: false, bidi: false }],
  [0xfe0e, { pill: '[VS15]', note: 'Variation selector-15 (text presentation)', invisible: false, bidi: false }],
  [0xfe0f, { pill: '[VS16]', note: 'Variation selector-16 (emoji presentation)', invisible: false, bidi: false }],
  [0xfeff, { pill: '[BOM]', note: 'Byte order mark / zero-width no-break space', invisible: true, bidi: false }],
  [0xfffd, { pill: '[REPL]', note: 'Unicode replacement character', invisible: false, bidi: false }],
]);

const HOMOGLYPHS = new Map([
  [0x0410, 'A'], [0x0412, 'B'], [0x0415, 'E'], [0x041a, 'K'], [0x041c, 'M'],
  [0x041d, 'H'], [0x041e, 'O'], [0x0420, 'P'], [0x0421, 'C'], [0x0422, 'T'],
  [0x0425, 'X'], [0x0406, 'I'], [0x0408, 'J'], [0x0405, 'S'],
  [0x0430, 'a'], [0x0435, 'e'], [0x043e, 'o'], [0x0440, 'p'], [0x0441, 'c'],
  [0x0443, 'y'], [0x0445, 'x'], [0x0456, 'i'], [0x0458, 'j'], [0x0455, 's'],
  [0x0501, 'd'],
  [0x0391, 'A'], [0x0392, 'B'], [0x0395, 'E'], [0x0396, 'Z'], [0x0397, 'H'],
  [0x0399, 'I'], [0x039a, 'K'], [0x039c, 'M'], [0x039d, 'N'], [0x039f, 'O'],
  [0x03a1, 'P'], [0x03a4, 'T'], [0x03a5, 'Y'], [0x03a7, 'X'],
  [0x03b1, 'a'], [0x03b9, 'i'], [0x03bd, 'v'], [0x03bf, 'o'], [0x03c1, 'p'],
]);

const CATEGORY_LIST = [
  ['Lu', 'Letter', /^\p{Lu}$/u],
  ['Ll', 'Letter', /^\p{Ll}$/u],
  ['Lt', 'Letter', /^\p{Lt}$/u],
  ['Lm', 'Letter', /^\p{Lm}$/u],
  ['Lo', 'Letter', /^\p{Lo}$/u],
  ['Mn', 'Mark', /^\p{Mn}$/u],
  ['Mc', 'Mark', /^\p{Mc}$/u],
  ['Me', 'Mark', /^\p{Me}$/u],
  ['Nd', 'Number', /^\p{Nd}$/u],
  ['Nl', 'Number', /^\p{Nl}$/u],
  ['No', 'Number', /^\p{No}$/u],
  ['Pc', 'Punctuation', /^\p{Pc}$/u],
  ['Pd', 'Punctuation', /^\p{Pd}$/u],
  ['Ps', 'Punctuation', /^\p{Ps}$/u],
  ['Pe', 'Punctuation', /^\p{Pe}$/u],
  ['Pi', 'Punctuation', /^\p{Pi}$/u],
  ['Pf', 'Punctuation', /^\p{Pf}$/u],
  ['Po', 'Punctuation', /^\p{Po}$/u],
  ['Sm', 'Symbol', /^\p{Sm}$/u],
  ['Sc', 'Symbol', /^\p{Sc}$/u],
  ['Sk', 'Symbol', /^\p{Sk}$/u],
  ['So', 'Symbol', /^\p{So}$/u],
  ['Zs', 'Separator', /^\p{Zs}$/u],
  ['Zl', 'Separator', /^\p{Zl}$/u],
  ['Zp', 'Separator', /^\p{Zp}$/u],
  ['Cc', 'Control', /^\p{Cc}$/u],
  ['Cf', 'Format', /^\p{Cf}$/u],
  ['Cs', 'Other', /^\p{Cs}$/u],
  ['Co', 'Other', /^\p{Co}$/u],
];

const SCRIPT_LIST = [
  'Latin', 'Common', 'Inherited', 'Han', 'Hiragana', 'Katakana', 'Hangul',
  'Cyrillic', 'Greek', 'Arabic', 'Hebrew', 'Devanagari', 'Bengali', 'Gurmukhi',
  'Gujarati', 'Tamil', 'Telugu', 'Kannada', 'Malayalam', 'Thai', 'Lao', 'Tibetan',
  'Myanmar', 'Georgian', 'Armenian', 'Ethiopic', 'Khmer', 'Bopomofo', 'Braille',
  'Syriac', 'Cherokee', 'Sinhala',
].map((name) => [name, new RegExp(`^\\p{Script=${name}}$`, 'u')]);

const UNICODE_BLOCKS = [
  [0x0000, 0x007f, 'Basic Latin'],
  [0x0080, 0x00ff, 'Latin-1 Supplement'],
  [0x0100, 0x017f, 'Latin Extended-A'],
  [0x0180, 0x024f, 'Latin Extended-B'],
  [0x0250, 0x02af, 'IPA Extensions'],
  [0x02b0, 0x02ff, 'Spacing Modifier Letters'],
  [0x0300, 0x036f, 'Combining Diacritical Marks'],
  [0x0370, 0x03ff, 'Greek and Coptic'],
  [0x0400, 0x04ff, 'Cyrillic'],
  [0x0500, 0x052f, 'Cyrillic Supplement'],
  [0x0530, 0x058f, 'Armenian'],
  [0x0590, 0x05ff, 'Hebrew'],
  [0x0600, 0x06ff, 'Arabic'],
  [0x0700, 0x074f, 'Syriac'],
  [0x0900, 0x097f, 'Devanagari'],
  [0x0980, 0x09ff, 'Bengali'],
  [0x0a00, 0x0a7f, 'Gurmukhi'],
  [0x0a80, 0x0aff, 'Gujarati'],
  [0x0b80, 0x0bff, 'Tamil'],
  [0x0c00, 0x0c7f, 'Telugu'],
  [0x0c80, 0x0cff, 'Kannada'],
  [0x0d00, 0x0d7f, 'Malayalam'],
  [0x0d80, 0x0dff, 'Sinhala'],
  [0x0e00, 0x0e7f, 'Thai'],
  [0x0e80, 0x0eff, 'Lao'],
  [0x0f00, 0x0fff, 'Tibetan'],
  [0x1000, 0x109f, 'Myanmar'],
  [0x10a0, 0x10ff, 'Georgian'],
  [0x1100, 0x11ff, 'Hangul Jamo'],
  [0x1200, 0x137f, 'Ethiopic'],
  [0x13a0, 0x13ff, 'Cherokee'],
  [0x1680, 0x169f, 'Ogham'],
  [0x1780, 0x17ff, 'Khmer'],
  [0x1800, 0x18af, 'Mongolian'],
  [0x1e00, 0x1eff, 'Latin Extended Additional'],
  [0x1f00, 0x1fff, 'Greek Extended'],
  [0x2000, 0x206f, 'General Punctuation'],
  [0x2070, 0x209f, 'Superscripts and Subscripts'],
  [0x20a0, 0x20cf, 'Currency Symbols'],
  [0x20d0, 0x20ff, 'Combining Diacritical Marks for Symbols'],
  [0x2100, 0x214f, 'Letterlike Symbols'],
  [0x2150, 0x218f, 'Number Forms'],
  [0x2190, 0x21ff, 'Arrows'],
  [0x2200, 0x22ff, 'Mathematical Operators'],
  [0x2300, 0x23ff, 'Miscellaneous Technical'],
  [0x2400, 0x243f, 'Control Pictures'],
  [0x2460, 0x24ff, 'Enclosed Alphanumerics'],
  [0x2500, 0x257f, 'Box Drawing'],
  [0x2580, 0x259f, 'Block Elements'],
  [0x25a0, 0x25ff, 'Geometric Shapes'],
  [0x2600, 0x26ff, 'Miscellaneous Symbols'],
  [0x2700, 0x27bf, 'Dingbats'],
  [0x2800, 0x28ff, 'Braille Patterns'],
  [0x2900, 0x297f, 'Supplemental Arrows-B'],
  [0x2980, 0x29ff, 'Miscellaneous Mathematical Symbols-B'],
  [0x2a00, 0x2aff, 'Supplemental Mathematical Operators'],
  [0x2b00, 0x2bff, 'Miscellaneous Symbols and Arrows'],
  [0x2e80, 0x2eff, 'CJK Radicals Supplement'],
  [0x3000, 0x303f, 'CJK Symbols and Punctuation'],
  [0x3040, 0x309f, 'Hiragana'],
  [0x30a0, 0x30ff, 'Katakana'],
  [0x3100, 0x312f, 'Bopomofo'],
  [0x3130, 0x318f, 'Hangul Compatibility Jamo'],
  [0x3200, 0x32ff, 'Enclosed CJK Letters and Months'],
  [0x3300, 0x33ff, 'CJK Compatibility'],
  [0x3400, 0x4dbf, 'CJK Unified Ideographs Extension A'],
  [0x4e00, 0x9fff, 'CJK Unified Ideographs'],
  [0xac00, 0xd7af, 'Hangul Syllables'],
  [0xe000, 0xf8ff, 'Private Use Area'],
  [0xf900, 0xfaff, 'CJK Compatibility Ideographs'],
  [0xfb00, 0xfb4f, 'Alphabetic Presentation Forms'],
  [0xfb50, 0xfdff, 'Arabic Presentation Forms-A'],
  [0xfe00, 0xfe0f, 'Variation Selectors'],
  [0xfe20, 0xfe2f, 'Combining Half Marks'],
  [0xfe30, 0xfe4f, 'CJK Compatibility Forms'],
  [0xfe50, 0xfe6f, 'Small Form Variants'],
  [0xfe70, 0xfeff, 'Arabic Presentation Forms-B'],
  [0xff00, 0xffef, 'Halfwidth and Fullwidth Forms'],
  [0xfff0, 0xffff, 'Specials'],
  [0x1d400, 0x1d7ff, 'Mathematical Alphanumeric Symbols'],
  [0x1f000, 0x1f02f, 'Mahjong Tiles'],
  [0x1f0a0, 0x1f0ff, 'Playing Cards'],
  [0x1f100, 0x1f1ff, 'Enclosed Alphanumeric Supplement'],
  [0x1f200, 0x1f2ff, 'Enclosed Ideographic Supplement'],
  [0x1f300, 0x1f5ff, 'Miscellaneous Symbols and Pictographs'],
  [0x1f600, 0x1f64f, 'Emoticons'],
  [0x1f650, 0x1f67f, 'Ornamental Dingbats'],
  [0x1f680, 0x1f6ff, 'Transport and Map Symbols'],
  [0x1f700, 0x1f77f, 'Alchemical Symbols'],
  [0x1f780, 0x1f7ff, 'Geometric Shapes Extended'],
  [0x1f800, 0x1f8ff, 'Supplemental Arrows-C'],
  [0x1f900, 0x1f9ff, 'Supplemental Symbols and Pictographs'],
  [0x1fa00, 0x1fa6f, 'Chess Symbols'],
  [0x1fa70, 0x1faff, 'Symbols and Pictographs Extended-A'],
  [0x20000, 0x2a6df, 'CJK Unified Ideographs Extension B'],
  [0xe0000, 0xe007f, 'Tags'],
  [0xe0100, 0xe01ef, 'Variation Selectors Supplement'],
];

const utf8Encoder = new TextEncoder();

export function isInvisible(cp) {
  const sp = SPECIAL_CHARS.get(cp);
  if (sp && sp.invisible) return true;
  return cp >= 0xe0000 && cp <= 0xe007f;
}

export function isBidiControl(cp) {
  const sp = SPECIAL_CHARS.get(cp);
  return Boolean(sp && sp.bidi);
}

export function stripInvisible(input) {
  let out = '';
  for (const ch of input) {
    if (!isInvisible(ch.codePointAt(0))) out += ch;
  }
  return out;
}

export function blockOf(cp) {
  let lo = 0;
  let hi = UNICODE_BLOCKS.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const b = UNICODE_BLOCKS[mid];
    if (cp < b[0]) hi = mid - 1;
    else if (cp > b[1]) lo = mid + 1;
    else return b[2];
  }
  return 'Other';
}

export function categoryOf(ch) {
  for (const [code, label, re] of CATEGORY_LIST) {
    if (re.test(ch)) return [label, code];
  }
  return ['Other', 'Cn'];
}

export function scriptOf(ch) {
  for (const [name, re] of SCRIPT_LIST) {
    if (re.test(ch)) return name;
  }
  return 'Other';
}

function formatCodePoint(cp) {
  return 'U+' + cp.toString(16).toUpperCase().padStart(4, '0');
}

function utf8Hex(ch) {
  const bytes = utf8Encoder.encode(ch);
  const parts = [];
  for (const b of bytes) parts.push(b.toString(16).toUpperCase().padStart(2, '0'));
  return parts.join(' ');
}

function utf16Hex(cp) {
  if (cp <= 0xffff) return cp.toString(16).toUpperCase().padStart(4, '0');
  const v = cp - 0x10000;
  const hi = 0xd800 + (v >> 10);
  const lo = 0xdc00 + (v & 0x3ff);
  return hi.toString(16).toUpperCase().padStart(4, '0') + ' ' + lo.toString(16).toUpperCase().padStart(4, '0');
}

function goEscape(cp) {
  if (cp <= 0xffff) return '\\u' + cp.toString(16).toUpperCase().padStart(4, '0');
  return '\\U' + cp.toString(16).toUpperCase().padStart(8, '0');
}

function jsEscape(cp) {
  if (cp <= 0xffff) return '\\u' + cp.toString(16).toUpperCase().padStart(4, '0');
  return '\\u{' + cp.toString(16).toUpperCase() + '}';
}

function glyphPreview(ch, cp, catCode) {
  const sp = SPECIAL_CHARS.get(cp);
  if (sp) return { glyph: sp.pill, isPill: true, note: sp.note };
  if (cp >= 0xe0000 && cp <= 0xe007f) return { glyph: '[TAG]', isPill: true, note: 'Unicode Tag character (invisible)' };
  if ((cp >= 0xfe00 && cp <= 0xfe0f) || (cp >= 0xe0100 && cp <= 0xe01ef)) {
    return { glyph: '[VS]', isPill: true, note: 'Variation selector' };
  }
  switch (catCode) {
    case 'Cc': return { glyph: '[CTRL]', isPill: true, note: 'Control character' };
    case 'Cf': return { glyph: '[FMT]', isPill: true, note: 'Format character' };
    case 'Zs': return { glyph: '[SP]', isPill: true, note: 'Space separator' };
    case 'Zl': return { glyph: '[LS]', isPill: true, note: 'Line separator' };
    case 'Zp': return { glyph: '[PS]', isPill: true, note: 'Paragraph separator' };
    case 'Mn':
    case 'Mc':
    case 'Me':
      return { glyph: '\u25cc' + ch, isPill: false, note: 'Combining mark' };
    default:
      return { glyph: ch, isPill: false, note: '' };
  }
}

function formatCodePointSequence(s) {
  const parts = [];
  for (const ch of s) parts.push(formatCodePoint(ch.codePointAt(0)));
  return parts.join(' ');
}

function compareNormalizations(input) {
  return ['NFC', 'NFD', 'NFKC', 'NFKD'].map((form) => {
    const text = input.normalize(form);
    let cps = 0;
    for (const _ of text) cps++;
    return {
      form,
      text,
      codePoints: cps,
      utf8Bytes: utf8Encoder.encode(text).length,
      hexPoints: formatCodePointSequence(text),
      sameAsInput: text === input,
    };
  });
}

export function inspect(input) {
  if (input === '') {
    return {
      chars: [],
      codePointCount: 0,
      utf8Bytes: 0,
      utf16Units: 0,
      invisibleCount: 0,
      bidiCount: 0,
      bomCount: 0,
      homoglyphCount: 0,
      scripts: [],
      warnings: [],
      normalizations: [],
    };
  }

  let hasLatin = false;
  const scriptSet = new Set();
  for (const ch of input) {
    const sc = scriptOf(ch);
    if (sc === 'Latin') hasLatin = true;
    if (sc !== 'Common' && sc !== 'Inherited') scriptSet.add(sc);
  }
  const scripts = Array.from(scriptSet).sort();

  const chars = [];
  let utf16Units = 0;
  let invisibleCount = 0;
  let bidiCount = 0;
  let bomCount = 0;
  let homoglyphCount = 0;
  let idx = 0;

  for (const ch of input) {
    const cp = ch.codePointAt(0);
    const [cat, catCode] = categoryOf(ch);
    const sc = scriptOf(ch);
    const blk = blockOf(cp);
    const preview = glyphPreview(ch, cp, catCode);
    const inv = isInvisible(cp);
    const bidi = isBidiControl(cp);
    if (inv) invisibleCount++;
    if (bidi) bidiCount++;
    if (cp === 0xfeff) bomCount++;

    let confusableOf = '';
    let note = preview.note;
    if (hasLatin) {
      const mimics = HOMOGLYPHS.get(cp);
      if (mimics) {
        confusableOf = mimics;
        homoglyphCount++;
        note = `Mixed-script homoglyph (${sc} mimics Latin '${mimics}')`;
      }
    }

    utf16Units += cp > 0xffff ? 2 : 1;
    chars.push({
      index: idx,
      char: ch,
      glyph: preview.glyph,
      isPill: preview.isPill,
      codePoint: formatCodePoint(cp),
      decimal: cp,
      utf8Hex: utf8Hex(ch),
      utf16Hex: utf16Hex(cp),
      block: blk,
      script: sc,
      category: cat,
      categoryCode: catCode,
      htmlEntity: `&#x${cp.toString(16).toUpperCase()};`,
      goEscape: goEscape(cp),
      jsEscape: jsEscape(cp),
      invisible: inv,
      bidiControl: bidi,
      confusableOf,
      note,
    });
    idx++;
  }

  const warnings = [];
  if (bidiCount > 0) {
    warnings.push({
      code: 'bidi',
      title: 'BiDi override or directional control detected',
      message: `Found ${bidiCount} bidirectional control character(s) that can reorder rendered text (Trojan Source risk).`,
      count: bidiCount,
    });
  }
  if (bomCount > 0) {
    warnings.push({
      code: 'bom',
      title: 'Byte Order Mark (U+FEFF) detected',
      message: `Found ${bomCount} U+FEFF Byte Order Mark character(s) inside the text.`,
      count: bomCount,
    });
  }
  const otherInvisible = invisibleCount - bidiCount - bomCount;
  if (otherInvisible > 0) {
    warnings.push({
      code: 'invisible',
      title: 'Invisible zero-width characters detected',
      message: `Found ${otherInvisible} zero-width or invisible format character(s) such as ZWSP, ZWNJ, ZWJ, or soft hyphen.`,
      count: otherInvisible,
    });
  }
  if (homoglyphCount > 0) {
    warnings.push({
      code: 'homoglyph',
      title: 'Mixed-script homoglyphs detected',
      message: `Found ${homoglyphCount} Cyrillic or Greek lookalike character(s) mixed with Latin text.`,
      count: homoglyphCount,
    });
  }

  return {
    chars,
    codePointCount: chars.length,
    utf8Bytes: utf8Encoder.encode(input).length,
    utf16Units,
    invisibleCount,
    bidiCount,
    bomCount,
    homoglyphCount,
    scripts,
    warnings,
    normalizations: compareNormalizations(input),
  };
}

export function init(lu) {
  const { $, $$, el, bindTabs, copyText, setStatus } = lu;

  const inputEl = $('#uc-input');
  const stripBtn = $('#uc-strip');
  const statusEl = $('#uc-status');
  const statCps = $('#uc-stat-cps');
  const statUtf8 = $('#uc-stat-utf8');
  const statUtf16 = $('#uc-stat-utf16');
  const statInv = $('#uc-stat-inv');
  const statHomo = $('#uc-stat-homo');
  const bannerEl = $('#uc-banner');
  const warningsEl = $('#uc-warnings');
  const onlyFlaggedEl = $('#uc-only-flagged');
  const charsBody = $('#uc-chars-body');
  const charsEmpty = $('#uc-chars-empty');
  const normGrid = $('#uc-norm-grid');
  const normEmpty = $('#uc-norm-empty');

  const tabGroup = $('.tab-group');
  if (tabGroup) bindTabs(tabGroup);

  const MAX_RENDER_ROWS = 2000;

  const render = () => {
    const text = inputEl.value;
    const report = inspect(text);

    statCps.textContent = String(report.codePointCount);
    statUtf8.textContent = String(report.utf8Bytes);
    statUtf16.textContent = String(report.utf16Units);
    statInv.textContent = String(report.invisibleCount);
    statHomo.textContent = String(report.homoglyphCount);

    stripBtn.disabled = report.invisibleCount === 0;

    if (report.warnings.length > 0) {
      warningsEl.replaceChildren(...report.warnings.map((w) =>
        el('li', { class: 'uc-warning-item' },
          el('strong', { text: `${w.title}: ` }),
          el('span', { text: w.message }),
        ),
      ));
      bannerEl.hidden = false;
    } else {
      warningsEl.replaceChildren();
      bannerEl.hidden = true;
    }

    // Code points table
    const onlyFlagged = onlyFlaggedEl.checked;
    const filtered = onlyFlagged
      ? report.chars.filter((c) => c.invisible || c.bidiControl || c.confusableOf !== '')
      : report.chars;

    const visible = filtered.slice(0, MAX_RENDER_ROWS);
    charsBody.replaceChildren(...visible.map((c) => {
      const flagged = c.bidiControl || c.invisible || c.confusableOf !== '';
      let glyphNode;
      if (c.isPill) {
        glyphNode = el('span', { class: 'uc-pill', title: c.note || c.codePoint, text: c.glyph });
        if (c.bidiControl || c.invisible) glyphNode.classList.add('uc-pill-danger');
      } else {
        glyphNode = el('span', { class: 'uc-glyph', title: c.note || c.codePoint, text: c.glyph });
        if (c.confusableOf) glyphNode.classList.add('uc-glyph-warn');
      }

      const metaChildren = [
        el('span', { class: 'uc-block', text: c.block }),
        el('span', { class: 'uc-sub', text: c.script }),
      ];
      if (c.note) metaChildren.push(el('span', { class: 'uc-note', text: c.note }));

      const row = el('tr', {},
        el('td', { class: 'mono', text: String(c.index + 1) }),
        el('td', {}, glyphNode),
        el('td', { class: 'mono', text: c.codePoint }),
        el('td', { class: 'mono', text: c.utf8Hex }),
        el('td', { class: 'mono', text: c.utf16Hex }),
        el('td', {}, ...metaChildren),
        el('td', {},
          el('span', { text: c.category }),
          el('span', { class: 'uc-sub mono', text: ` (${c.categoryCode})` }),
        ),
        el('td', { class: 'mono', text: c.htmlEntity }),
        el('td', { class: 'mono uc-escapes' },
          el('span', { text: c.goEscape }),
          el('span', { class: 'uc-sub', text: ` / ${c.jsEscape}` }),
        ),
      );
      if (flagged) row.classList.add('uc-row-flagged');
      return row;
    }));

    if (report.codePointCount === 0) {
      charsEmpty.textContent = 'Paste or load sample text above to inspect every code point.';
      charsEmpty.hidden = false;
    } else if (filtered.length === 0) {
      charsEmpty.textContent = 'No invisible, BiDi or homoglyph characters found in this text.';
      charsEmpty.hidden = false;
    } else {
      charsEmpty.hidden = true;
    }

    // Normalization cards
    if (report.normalizations.length > 0) {
      normGrid.replaceChildren(...report.normalizations.map((entry) => {
        const cpDiff = entry.codePoints - report.codePointCount;
        const byteDiff = entry.utf8Bytes - report.utf8Bytes;
        const badgeText = entry.sameAsInput
          ? 'Same as input'
          : `Differs (${cpDiff >= 0 ? '+' : ''}${cpDiff} cp, ${byteDiff >= 0 ? '+' : ''}${byteDiff} B)`;
        const copyBtn = el('button', {
          type: 'button',
          class: 'btn btn-secondary btn-small',
          text: 'Copy',
          on: { click: () => copyText(entry.text, copyBtn) },
        });
        const hexPreview = entry.hexPoints.length > 400
          ? `${entry.hexPoints.slice(0, 400)} …`
          : entry.hexPoints;
        const badge = el('span', { class: 'uc-badge', text: badgeText });
        if (entry.sameAsInput) badge.classList.add('uc-badge-same');
        else badge.classList.add('uc-badge-diff');
        return el('article', { class: 'uc-norm-card' },
          el('div', { class: 'uc-norm-head' },
            el('h3', { class: 'uc-norm-title', text: entry.form }),
            badge,
            copyBtn,
          ),
          el('pre', { class: 'uc-norm-text mono', text: entry.text }),
          el('p', { class: 'uc-norm-meta mono', text: `${entry.codePoints} code points · ${entry.utf8Bytes} UTF-8 bytes` }),
          el('p', { class: 'uc-norm-hex mono', text: hexPreview }),
        );
      }));
      normGrid.hidden = false;
      normEmpty.hidden = true;
    } else {
      normGrid.replaceChildren();
      normGrid.hidden = true;
      normEmpty.hidden = false;
    }

    if (report.codePointCount === 0) {
      setStatus(statusEl, '', 'info');
    } else if (filtered.length > MAX_RENDER_ROWS) {
      setStatus(statusEl, `Inspected ${report.codePointCount} code points (showing first ${MAX_RENDER_ROWS} rows).`, 'warn');
    } else if (report.warnings.length > 0) {
      setStatus(statusEl, `Inspected ${report.codePointCount} code points; ${report.warnings.length} warning class(es) flagged.`, 'warn');
    } else {
      const cpWord = report.codePointCount === 1 ? 'code point' : 'code points';
      setStatus(statusEl, `Inspected ${report.codePointCount} ${cpWord} (${report.utf8Bytes} UTF-8 bytes).`, 'ok');
    }
  };

  inputEl.addEventListener('input', render);
  onlyFlaggedEl.addEventListener('change', render);

  for (const button of $$('[data-sample]')) {
    button.addEventListener('click', () => {
      const text = SAMPLES[button.dataset.sample];
      if (text !== undefined) {
        inputEl.value = text;
        render();
      }
    });
  }

  stripBtn.addEventListener('click', () => {
    const before = inputEl.value;
    const after = stripInvisible(before);
    const removed = Array.from(before).length - Array.from(after).length;
    inputEl.value = after;
    render();
    if (removed > 0) {
      const word = removed === 1 ? 'character' : 'characters';
      setStatus(statusEl, `Stripped ${removed} invisible ${word}.`, 'ok');
    }
  });

  $('#uc-clear').addEventListener('click', () => {
    inputEl.value = '';
    onlyFlaggedEl.checked = false;
    render();
  });

  render();
}

export const mcp = {
  inspect: ({ text = '' } = {}) => inspect(String(text)),
  normalize: ({ text = '', form } = {}) => {
    const f = String(form || '').toUpperCase();
    if (!['NFC', 'NFD', 'NFKC', 'NFKD'].includes(f)) throw new Error(`unsupported normalization form "${form}"`);
    return { form: f, output: String(text).normalize(f) };
  },
  strip_invisible: ({ text = '' } = {}) => {
    const s = String(text);
    const output = stripInvisible(s);
    return { output, removed_bytes: new TextEncoder().encode(s).length - new TextEncoder().encode(output).length };
  },
};
