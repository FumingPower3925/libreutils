import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const cases = JSON.parse(readFileSync(0, 'utf8'));
const results = cases.map(({ input, direction, wrapComponent, componentName }) => {
  try {
    return { ok: tool.convertMarkup(input, { direction, wrapComponent, componentName }) };
  } catch (err) {
    if (err instanceof tool.MarkupSyntaxError) {
      return { error: { message: err.detail, offset: err.offset, line: err.line, column: err.column } };
    }
    return { error: { message: String(err.message), offset: 0, line: 0, column: 0 } };
  }
});

globalThis.process.stdout.write(JSON.stringify({ results }));
