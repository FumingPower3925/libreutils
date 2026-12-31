// Test harness: answers questions from tool_test.go about ../tool.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

process.stdout.write(JSON.stringify({
  maxFileBytes: tool.MAX_FILE_BYTES,
  formatLabels: tool.FORMAT_LABELS,
  described: request.reports.map((report) => tool.describe(report)),
  tallied: request.tallies.map((items) => tool.tally(items)),
}));
