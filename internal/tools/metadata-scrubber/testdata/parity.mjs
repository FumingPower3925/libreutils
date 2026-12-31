// Test harness: answers questions from tool_test.go about ../tool.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const zipBlob = await tool.packZipStore(
  request.zipFiles.map((f) => ({ name: f.name, blob: new Blob([f.text]) })),
);
const zipBase64 = Buffer.from(await zipBlob.arrayBuffer()).toString('base64');

process.stdout.write(JSON.stringify({
  formatLabels: tool.FORMAT_LABELS,
  described: request.reports.map((report) => tool.describe(report)),
  tallied: request.tallies.map((items) => tool.tally(items)),
  zipBase64,
}));
