// Test harness: answers questions from tool_test.go about ../tool.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));
const formatBytes = (n) => `${n} B`;

process.stdout.write(JSON.stringify({
  maxArchiveBytes: tool.MAX_ARCHIVE_BYTES,
  maxCreateBytes: tool.MAX_CREATE_BYTES,
  maxCreateFiles: tool.MAX_CREATE_FILES,
  maxRows: tool.MAX_ROWS,
  formats: tool.FORMATS,
  names: request.names.map(([typed, format, first]) => tool.archiveFileName(typed, format, first)),
  baseNames: request.baseNames.map((path) => tool.baseName(path)),
  summaries: request.listings.map((listing) => tool.summarize(listing, formatBytes)),
  notices: request.listings.map((listing) => tool.notices(listing)),
}));
