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
out.addrs = request.addrs.map((text) => attempt(() => {
  const a = tool.parseAddr(text);
  return { version: a.version, text: tool.formatAddr(a.version, a.value) };
}));
out.calcs = request.calcs.map((text) => attempt(() => tool.calculate(text)));
out.splits = request.splits.map(({ input, count }) => attempt(() => tool.splitBlock(input, count)));
out.compares = request.compares.map(({ block, other }) => attempt(() => tool.compare(block, other)));
out.masks = request.masks.map(({ version, prefix }) => attempt(() => tool.maskOf(version, prefix)));

process.stdout.write(JSON.stringify(out));
