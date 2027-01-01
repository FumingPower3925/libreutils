// Test harness: reads hostile workbooks with ../tool.js, converts what it could
// read, and says what came out and how long it took. Started under Node.js by
// TestHostileWorkbooks.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const input = JSON.parse(readFileSync(0, 'utf8'));

const out = {};
for (const { name, data } of input.cases) {
  const bytes = new Uint8Array(Buffer.from(data, 'base64'));
  const start = performance.now();
  let error = '';
  try {
    const wb = tool.readWorkbook(bytes, name, true);
    for (const format of ['csv', 'json', 'xlsx']) await tool.convert(wb, format, 0, { store: true });
  } catch (err) {
    error = String(err.message);
  }
  out[name] = { ms: performance.now() - start, error };
}
process.stdout.write(JSON.stringify(out));
