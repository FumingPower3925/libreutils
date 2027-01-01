// Password Generator.
//
// This is the browser twin of the Go package pkg/tools/password: the same
// character sets, the same way of drawing, and the same entropy arithmetic.
// Strength always comes from the rules a secret was drawn by, never from
// looking at the finished string.

export const CHARSETS = {
  lower: 'abcdefghijklmnopqrstuvwxyz',
  upper: 'ABCDEFGHIJKLMNOPQRSTUVWXYZ',
  digits: '0123456789',
  symbols: '!@#$%^&*()-_=+[]{}|;:,.<>?',
};
export const AMBIGUOUS = 'Il1O0';
export const LIMITS = { minLength: 4, maxLength: 256, minWords: 4, maxWords: 12, maxSeparatorBytes: 8, numberRange: 100 };
export const DEFAULT_SEPARATOR = '-';

function fail(message) {
  throw new Error(message);
}

// randomIndex returns a uniformly distributed integer in [0, n). Values at
// the top of the 32-bit range that would favour small results are drawn
// again; a plain remainder would be biased.
export function randomIndex(n) {
  if (!Number.isInteger(n) || n <= 0 || n > 0xFFFFFFFF) fail('Random bound out of range.');
  const limit = Math.floor(0x100000000 / n) * n;
  const buffer = new Uint32Array(1);
  for (;;) {
    crypto.getRandomValues(buffer);
    if (buffer[0] < limit) return buffer[0] % n;
  }
}

// enabledSets returns the character sets a password draws from.
export function enabledSets(options) {
  if (!Number.isInteger(options.length) || options.length < LIMITS.minLength || options.length > LIMITS.maxLength) {
    fail(`Password length must be between ${LIMITS.minLength} and ${LIMITS.maxLength}.`);
  }
  const sets = [];
  for (const name of ['lower', 'upper', 'digits', 'symbols']) {
    if (!options[name]) continue;
    const chars = options.excludeAmbiguous ? [...CHARSETS[name]].filter((c) => !AMBIGUOUS.includes(c)).join('') : CHARSETS[name];
    sets.push(chars);
  }
  if (!sets.length) fail('Select at least one kind of character.');
  return sets;
}

// generatePassword picks every character uniformly from all enabled sets
// together and starts over until each set is represented. The result is
// uniform over all passwords that satisfy the options, which is what makes
// passwordEntropy exact.
export function generatePassword(options) {
  const sets = enabledSets(options);
  const pool = sets.join('');
  for (;;) {
    let candidate = '';
    for (let i = 0; i < options.length; i++) candidate += pool[randomIndex(pool.length)];
    if (sets.every((set) => [...set].some((c) => candidate.includes(c)))) return candidate;
  }
}

// passwordEntropy returns the bits of entropy of generatePassword's output.
// Of the P^L strings over the pool, only those holding a character of every
// set are produced; their share follows from inclusion-exclusion over the
// sets left out.
export function passwordEntropy(options) {
  const sets = enabledSets(options);
  const pool = sets.reduce((sum, set) => sum + set.length, 0);
  let accepted = 0;
  for (let mask = 0; mask < 1 << sets.length; mask++) {
    let excluded = 0;
    let sign = 1;
    sets.forEach((set, i) => {
      if (mask & (1 << i)) {
        excluded += set.length;
        sign = -sign;
      }
    });
    accepted += sign * Math.pow((pool - excluded) / pool, options.length);
  }
  return options.length * Math.log2(pool) + Math.log2(accepted);
}

// checkSeparator returns the separator to use. Letters and digits are
// refused: they could be read as part of a word or of the number, so two
// different draws could look the same.
export function checkSeparator(separator) {
  if (separator === '') return DEFAULT_SEPARATOR;
  const wellFormed = typeof separator.isWellFormed !== 'function' || separator.isWellFormed();
  if (!wellFormed || new TextEncoder().encode(separator).length > LIMITS.maxSeparatorBytes || /[\p{L}\p{Nd}\p{Cc}]/u.test(separator)) {
    fail(`The separator may be up to ${LIMITS.maxSeparatorBytes} bytes of punctuation or spaces, without letters or digits.`);
  }
  return separator;
}

function checkWords(words) {
  if (!Number.isInteger(words) || words < LIMITS.minWords || words > LIMITS.maxWords) {
    fail(`Use between ${LIMITS.minWords} and ${LIMITS.maxWords} words.`);
  }
}

// generatePassphrase draws words independently and uniformly from the list.
export function generatePassphrase(options, wordlist) {
  checkWords(options.words);
  const separator = checkSeparator(options.separator);
  const chosen = [];
  for (let i = 0; i < options.words; i++) {
    const word = wordlist[randomIndex(wordlist.length)];
    chosen.push(options.capitalize ? word[0].toUpperCase() + word.slice(1) : word);
  }
  if (options.includeNumber) chosen[randomIndex(chosen.length)] += String(randomIndex(LIMITS.numberRange));
  return chosen.join(separator);
}

// passphraseEntropy: every word contributes log2 of the list size. The
// number contributes its values times the choice of the word it follows.
export function passphraseEntropy(options, wordCount) {
  checkWords(options.words);
  checkSeparator(options.separator);
  let bits = options.words * Math.log2(wordCount);
  if (options.includeNumber) bits += Math.log2(LIMITS.numberRange * options.words);
  return bits;
}

export function strength(bits) {
  if (bits >= 100) return 'Very Strong';
  if (bits >= 72) return 'Strong';
  if (bits >= 50) return 'Good';
  if (bits >= 32) return 'Fair';
  return 'Weak';
}

// LEVELS places each strength on the five segments of the meter.
export const LEVELS = { Weak: 1, Fair: 2, Good: 3, Strong: 4, 'Very Strong': 5 };

export function parseWordlist(text) {
  return text.split(/\s+/).filter(Boolean);
}

export function init(lu) {
  const { $ } = lu;
  const output = $('#pw-output');
  const meter = $('#pw-meter');
  const bar = $('#pw-strength');
  const status = $('#pw-status');
  const lengthInput = $('#pw-length');
  let wordlist = null;
  let mode = 'pw-tab-password';

  const show = (secret, bits) => {
    output.value = secret;
    meter.textContent = `${bits.toFixed(1)} bits (${strength(bits)})`;
    bar.dataset.level = String(LEVELS[strength(bits)]);
    lu.setStatus(status, '');
  };
  const showError = (err) => {
    output.value = '';
    meter.textContent = '–';
    bar.dataset.level = '0';
    lu.setStatus(status, err.message, 'error');
  };

  const passwordOptions = () => ({
    length: parseInt(lengthInput.value, 10),
    lower: $('#pw-lower').checked,
    upper: $('#pw-upper').checked,
    digits: $('#pw-digits').checked,
    symbols: $('#pw-symbols').checked,
    excludeAmbiguous: $('#pw-ambiguous').checked,
  });
  const passphraseOptions = () => ({
    words: Number($('#pp-words').value),
    separator: $('#pp-separator').value,
    capitalize: $('#pp-capitalize').checked,
    includeNumber: $('#pp-number').checked,
  });

  const generate = async () => {
    try {
      if (mode === 'pw-tab-password') {
        const options = passwordOptions();
        show(generatePassword(options), passwordEntropy(options));
        return;
      }
      if (!wordlist) {
        const response = await fetch(lu.data('wordlist.txt'));
        if (!response.ok) throw new Error(`Could not load the word list (HTTP ${response.status}).`);
        wordlist = parseWordlist(await response.text());
      }
      const options = passphraseOptions();
      show(generatePassphrase(options, wordlist), passphraseEntropy(options, wordlist.length));
    } catch (err) {
      showError(err);
    }
  };

  lu.bindTabs($('.tab-group'), (panel) => {
    mode = panel.id;
    generate();
  });
  lengthInput.addEventListener('input', () => {
    $('#pw-length-value').textContent = lengthInput.value;
    generate();
  });
  for (const id of ['pw-lower', 'pw-upper', 'pw-digits', 'pw-symbols', 'pw-ambiguous', 'pp-capitalize', 'pp-number']) {
    $(`#${id}`).addEventListener('change', generate);
  }
  for (const id of ['pp-words', 'pp-separator']) $(`#${id}`).addEventListener('input', generate);
  $('#pw-regenerate').addEventListener('click', generate);
  generate();
}

let mcpWordlist = null;

export const mcp = {
  password: ({ length = 20, uppercase = true, lowercase = true, digits = true, symbols = true, exclude_ambiguous = false } = {}) => {
    const opts = { length: Number(length) || 20, upper: Boolean(uppercase), lower: Boolean(lowercase), digits: Boolean(digits), symbols: Boolean(symbols), excludeAmbiguous: Boolean(exclude_ambiguous) };
    const value = generatePassword(opts);
    const bits = passwordEntropy(opts);
    return { password: value, entropy: { bits, strength: strength(bits) } };
  },
  passphrase: async ({ words = 6, separator = DEFAULT_SEPARATOR, capitalize = false, include_number = false, wordlist = null } = {}, lu) => {
    let list = Array.isArray(wordlist) && wordlist.length ? wordlist : mcpWordlist;
    if (!list) {
      if (!lu?.data) throw new Error('wordlist is required outside the browser page');
      const response = await fetch(lu.data('wordlist.txt'));
      if (!response.ok) throw new Error(`Could not load wordlist (HTTP ${response.status}).`);
      list = (mcpWordlist = parseWordlist(await response.text()));
    }
    const opts = { words: Number(words) || 6, separator: separator ?? DEFAULT_SEPARATOR, capitalize: Boolean(capitalize), includeNumber: Boolean(include_number) };
    const value = generatePassphrase(opts, list);
    const bits = passphraseEntropy(opts, list.length);
    return { passphrase: value, entropy: { bits, strength: strength(bits) } };
  },
};
