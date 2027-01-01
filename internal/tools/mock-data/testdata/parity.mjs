// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const out = {};
out.generates = (request.generates ?? []).map(({ fields, count, seed, format, pretty }) => {
  try {
    return { value: tool.generate(fields, { count, seed, format, pretty }) };
  } catch (err) {
    return { error: String(err.message) };
  }
});
out.presets = tool.PRESETS;
out.types = tool.TYPES;

process.stdout.write(JSON.stringify(out));
