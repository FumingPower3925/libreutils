// Test harness: answers questions from tool_test.go about ../tool.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));
const formatBytes = (n) => `${n} B`;

process.stdout.write(JSON.stringify({
  initialRows: tool.INITIAL_ROWS,
  rowStep: tool.ROW_STEP,
  formats: tool.FORMATS,
  compressionLevels: tool.COMPRESSION_LEVELS,
  names: request.names.map(([typed, format, first]) => tool.archiveFileName(typed, format, first)),
  baseNames: request.baseNames.map((path) => tool.baseName(path)),
  summaries: request.listings.map((listing) => tool.summarize(listing, formatBytes)),
  notices: request.listings.map((listing) => tool.notices(listing)),
  sortedBySize: tool.sortEntries(request.sampleEntries, 'size').map((e) => e.name),
  sortedByName: tool.sortEntries(request.sampleEntries, 'name').map((e) => e.name),
  sortedByPath: tool.sortEntries(request.sampleEntries, 'path').map((e) => e.name),
  filtered: tool.filterEntries(request.sampleEntries, 'docs').map((e) => e.name),
  previews: request.previewNames.map((name) => tool.classifyPreview(name).kind),
  passwordErrors: {
    required: tool.classifyPasswordError(new Error('ERR_PASSWORD_REQUIRED: locked')),
    wrong: tool.classifyPasswordError(new Error('ERR_WRONG_PASSWORD: wrong')),
    other: tool.classifyPasswordError(new Error('corrupt stream')),
    stripped: tool.stripErrorCode(new Error('ERR_WRONG_PASSWORD: Wrong password — try again.')),
  },
  utf8Checks: {
    ascii: tool.looksLikeUTF8Text(new TextEncoder().encode('hello world\n')),
    binary: tool.looksLikeUTF8Text(new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x00, 0xff])),
  },
  hexDump: tool.formatHexDump(new TextEncoder().encode('Hello!')),
}));
