// Test harness: answers questions from tool_test.go about ../tool.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const hex = (bytes) => Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
const attempt = async (fn) => {
  try {
    return { value: await fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const out = {};
out.algorithms = tool.ALGORITHMS;
out.md5 = request.md5.map((s) => hex(tool.md5(new TextEncoder().encode(s))));
out.inspected = await Promise.all(request.inspect.map((line) => attempt(() => tool.inspectPublicKey(line))));
out.generated = [];
for (const alg of request.generate) {
  const res = await attempt(() => tool.generateKeyPair(alg, 'js-parity@test'));
  out.generated.push({ alg, ...res });
}

process.stdout.write(JSON.stringify(out));
