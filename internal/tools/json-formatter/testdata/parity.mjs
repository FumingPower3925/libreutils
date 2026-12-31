// Test harness: runs cases from standard input through ../tool.js and prints
// what the script made of each. Started by tool_test.go under Node.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

function failure(err) {
  if (err instanceof tool.JsonSyntaxError) {
    return { error: { kind: 'syntax', message: err.detail, offset: err.offset, line: err.line, column: err.column, context: err.context, caret: err.caret } };
  }
  if (err instanceof tool.PathError) return { error: { kind: 'path', message: err.detail, offset: err.offset } };
  return { error: { kind: 'other', message: String(err.message) } };
}

const { process: processCases, query: queryCases } = JSON.parse(readFileSync(0, 'utf8'));

const processed = processCases.map(({ input, indent, sort }) => {
  try {
    return { ok: tool.process(input, { indent, sortKeys: sort }) };
  } catch (err) {
    return failure(err);
  }
});

const queried = queryCases.map(({ input, path, indent, sort }) => {
  try {
    return { ok: tool.query(input, path, { indent, sortKeys: sort }) };
  } catch (err) {
    return failure(err);
  }
});

globalThis.process.stdout.write(JSON.stringify({ indents: tool.INDENTS, maxDepth: tool.MAX_DEPTH, processed, queried }));
