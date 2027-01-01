// Test harness: runs ../tool.js under Node.js for Go/JS parity verification.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const results = request.cases.map(({ input, options }) => {
  try {
    return { result: tool.transform(input, options) };
  } catch (err) {
    return { error: String(err.message) };
  }
});

const natural = request.natural.map(([a, b]) => tool.compareNatural(a, b));

process.stdout.write(JSON.stringify({ results, natural }));
