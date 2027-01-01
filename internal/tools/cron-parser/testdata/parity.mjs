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
    return { error: String(err.message), index: err.index };
  }
};

const out = {};
out.parses = request.parses.map((text) => attempt(() => {
  const s = tool.parse(text);
  return { input: s.input, macro: s.macro, expression: s.expression, description: tool.describe(s), fields: s.fields };
}));
out.nexts = request.nexts.map(({ expression, from, count, zone }) => attempt(() => tool.next(tool.parse(expression), from, count, zone)));
out.crontabs = request.crontabs.map((text) => tool.parseCrontab(text));
out.presets = tool.PRESETS;
out.macros = tool.MACRO_NAMES.map((name) => [name, tool.expand(name)]);

process.stdout.write(JSON.stringify(out));
