// Test harness: answers questions from tool_test.go about ../tool.js.
// Started under Node.js, which provides the same crypto.getRandomValues.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));
const wordlist = tool.parseWordlist(request.wordlist);

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

process.stdout.write(JSON.stringify({
  charsets: tool.CHARSETS,
  ambiguous: tool.AMBIGUOUS,
  limits: tool.LIMITS,
  defaultSeparator: tool.DEFAULT_SEPARATOR,
  wordCount: wordlist.length,
  passwords: request.passwords.map((options) => ({
    entropy: attempt(() => tool.passwordEntropy(options)),
    samples: attempt(() => Array.from({ length: request.samples }, () => tool.generatePassword(options))),
  })),
  passphrases: request.passphrases.map((options) => ({
    entropy: attempt(() => tool.passphraseEntropy(options, wordlist.length)),
    samples: attempt(() => Array.from({ length: request.samples }, () => tool.generatePassphrase(options, wordlist))),
  })),
  strengths: request.strengths.map((bits) => tool.strength(bits)),
  indexes: request.bounds.map((n) => Array.from({ length: 2000 }, () => tool.randomIndex(n))),
}));
