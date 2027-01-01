import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const cases = JSON.parse(readFileSync(0, 'utf8'));
const results = cases.map(({ patterns, paths, mode, caseInsensitive }) => {
  try {
    return { ok: tool.evaluateGlob(patterns, paths, { mode, caseInsensitive }) };
  } catch (err) {
    if (err instanceof tool.GlobSyntaxError) {
      return { error: { message: err.detail, line: err.line, column: err.column } };
    }
    return { error: { message: String(err.message), line: 0, column: 0 } };
  }
});

globalThis.process.stdout.write(JSON.stringify({ presets: tool.PRESETS, results }));
