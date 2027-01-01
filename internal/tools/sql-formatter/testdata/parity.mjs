// Test harness: runs cases from stdin through ../tool.js and prints JSON results.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const cases = JSON.parse(readFileSync(0, 'utf8'));
const results = cases.map(({ input, dialect, mode, keywordCase, indent }) => {
  try {
    return { ok: tool.processSql(input, { dialect, mode, keywordCase, indent }) };
  } catch (err) {
    if (err instanceof tool.SqlSyntaxError) {
      return { error: { message: err.detail, offset: err.offset, line: err.line, column: err.column } };
    }
    return { error: { message: String(err.message), offset: 0, line: 0, column: 0 } };
  }
});

globalThis.process.stdout.write(JSON.stringify({
  dialects: tool.DIALECTS,
  modes: tool.MODES,
  keywordCases: tool.KEYWORD_CASES,
  indents: tool.INDENTS,
  samples: tool.SAMPLES,
  results,
}));
