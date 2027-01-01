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
out.parses = request.parses.map(({ text, base }) => attempt(() => tool.parse(text, base).toString()));
out.formats = request.formats.map(({ decimal, base }) => tool.format(BigInt(decimal), base));
out.groups = request.groups.map(({ text, size }) => tool.group(text, size));
out.describes = request.describes.map(({ decimal, width }) => attempt(() => tool.describe(BigInt(decimal), width)));
out.applies = request.applies.map(({ decimal, width, op, amount }) => attempt(() => tool.apply(BigInt(decimal), width, op, amount).toString()));
out.allowed = request.allowed.map((base) => tool.allowed(base));

process.stdout.write(JSON.stringify(out));
