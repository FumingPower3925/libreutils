// Test harness: reads hostile Markdown with ../tool.js and says how long it took.
// Started under Node.js by TestHostileMarkdownIsLinear.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));

const cases = {
  brackets: '['.repeat(80000),
  images: '![a](b'.repeat(100000),
  references: '[a]: http://x\n'.repeat(50000) + '[a] '.repeat(50000),
  titles: '[a](b "'.repeat(60000),
  angle: '[a](<'.repeat(60000),
  spaces: '[a](' + ' '.repeat(200000),
};

const out = {};
for (const [name, text] of Object.entries(cases)) {
  const start = performance.now();
  let error = '';
  try {
    tool.parseMarkdown(text);
  } catch (err) {
    error = String(err.message);
  }
  out[name] = { ms: performance.now() - start, error };
}
process.stdout.write(JSON.stringify(out));
