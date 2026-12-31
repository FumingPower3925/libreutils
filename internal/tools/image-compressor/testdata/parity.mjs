// Test harness: answers questions from tool_test.go about ../tool.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

process.stdout.write(JSON.stringify({
  maxFileBytes: tool.MAX_FILE_BYTES,
  maxPixels: tool.MAX_PIXELS,
  defaultQuality: tool.DEFAULT_QUALITY,
  formats: tool.FORMATS,
  fitted: request.fit.map(([w, h, maxW, maxH]) => tool.fitDimensions(w, h, maxW, maxH)),
  names: request.names.map(([name, mime]) => tool.outputName(name, mime)),
  changes: request.changes.map(([before, after]) => tool.changeText(before, after)),
}));
