// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const b64 = (bytes) => Buffer.from(bytes).toString('base64');
const fromB64 = (text) => new Uint8Array(Buffer.from(text, 'base64'));

const attempt = async (fn) => {
  try {
    return { value: await fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const book = (wb) => ({ sheets: wb.sheets.map((s) => ({ name: s.name, rows: s.rows.map((row) => row.map((c) => [c.kind, c.value])) })) });
const unbook = (wb) => ({ sheets: wb.sheets.map((s) => ({ name: s.name, rows: s.rows.map((row) => row.map(([kind, value]) => ({ kind, value }))) })) });

const out = {};
out.reads = await Promise.all(request.reads.map(({ name, data }) => attempt(() => book(tool.readWorkbook(fromB64(data), name, true)))));
out.writes = await Promise.all(request.writes.map(({ workbook, format, sheet, options }) => attempt(async () => {
  const result = await tool.convert(unbook(workbook), format, sheet, { ...options, store: true });
  return typeof result === 'string' ? { text: result } : { data: b64(result) };
})));
// What the browser writes without store is deflated: the Go reader takes it back.
out.deflated = await Promise.all(request.deflate.map(({ workbook, format, options }) => attempt(async () => {
  const result = await tool.convert(unbook(workbook), format, 0, { ...options, store: false });
  return { data: b64(result) };
})));
out.dates = request.serials.map(([serial, is1904]) => tool.serialToISO(serial, is1904));
out.samples = Object.fromEntries(Object.entries(tool.SAMPLES).map(([key, text]) => [key, attemptSync(() => book(tool.readText(text, '', true)))]));

function attemptSync(fn) {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
}

process.stdout.write(JSON.stringify(out));
