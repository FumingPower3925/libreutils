// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const out = {};
out.detects = request.detects.map((text) => tool.detectDelimiter(text));
out.csvs = request.csvs.map(({ text, delimiter, header, infer, pretty }) => attempt(() => {
  const { output, table } = tool.csvToJSON(text, { delimiter, header, infer, pretty });
  return { output, delimiter: table.delimiter, headers: table.headers, rows: table.rows };
}));
out.jsons = request.jsons.map(({ text, delimiter, header }) => attempt(() => {
  const { output, headers } = tool.convertJSON(text, { delimiter, header });
  return { output, headers };
}));
out.infers = request.infers.map((field) => tool.writeJSON(tool.inferField(field)));

process.stdout.write(JSON.stringify(out));
