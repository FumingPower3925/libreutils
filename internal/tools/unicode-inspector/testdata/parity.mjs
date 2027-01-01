// Test harness: runs ../tool.js under Node.js for Go/JS parity verification.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const reports = request.inputs.map((s) => tool.inspect(s));
const stripped = request.inputs.map((s) => tool.stripInvisible(s));

process.stdout.write(JSON.stringify({ reports, stripped }));
