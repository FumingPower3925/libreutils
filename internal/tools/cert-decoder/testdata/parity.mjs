// Test harness: answers questions from tool_test.go about ../tool.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const attempt = async (fn) => {
  try {
    return { value: await fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const results = await Promise.all(request.cases.map((c) => attempt(() => {
  const bytes = Uint8Array.from(Buffer.from(c.dataBase64, 'base64'));
  return tool.parseCertificates(bytes, c.nowUnix);
})));

process.stdout.write(JSON.stringify({ results }));
