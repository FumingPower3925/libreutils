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
out.formats = tool.FORMATS;
out.presets = tool.PRESETS;
out.detects = (request.detects ?? []).map((text) => tool.detect(text));
out.converts = (request.converts ?? []).map(({ text, from, to, pretty }) => attempt(() => tool.convert(text, from, to, { pretty })));

process.stdout.write(JSON.stringify(out));
