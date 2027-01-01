// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const out = {};
out.sample = tool.SAMPLE_TEXT;
out.cases = tool.CASES;
out.defaults = tool.DEFAULT_OPTIONS;
out.transliteration = Array.from(tool.TRANSLITERATION, ([cp, to]) => [String.fromCodePoint(cp), to]);
out.words = request.texts.map((text) => tool.splitWords(text));
out.converts = request.converts.map(({ text, options }) => attempt(() => tool.convert(text, options)));
out.slugs = request.slugs.map(({ text, separator, max }) => tool.slug(text, separator, max));
out.maxLengths = request.maxLengths.map((text) => attempt(() => tool.parseMaxLength(text)));

process.stdout.write(JSON.stringify(out));
