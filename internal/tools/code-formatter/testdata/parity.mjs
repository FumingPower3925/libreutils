import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const cases = JSON.parse(readFileSync(0, 'utf8'));
const results = cases.map(({ input, language, mode, indent }) => {
  try {
    return { ok: tool.processCode(input, { language, mode, indent }) };
  } catch (err) {
    if (err instanceof tool.CodeSyntaxError) {
      return { error: { message: err.detail, offset: err.offset, line: err.line, column: err.column } };
    }
    return { error: { message: String(err.message), offset: 0, line: 0, column: 0 } };
  }
});

globalThis.process.stdout.write(JSON.stringify({ samples: tool.SAMPLES, results }));
