import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const input = JSON.parse(readFileSync(0, 'utf8'));
const out = {};
for (const [name, b64] of Object.entries(input)) {
  try {
    tool.parsePDF(new Uint8Array(Buffer.from(b64, 'base64')));
    out[name] = '';
  } catch (e) {
    out[name] = String(e && e.message);
  }
}
process.stdout.write(JSON.stringify(out));
