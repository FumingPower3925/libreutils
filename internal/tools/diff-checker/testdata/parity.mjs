// Test harness: runs diff cases from standard input through ../tool.js and
// prints the compare results and unified patches for Go/JS parity testing.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const cases = JSON.parse(readFileSync(0, 'utf8'));
const results = cases.map((c) => {
  const opts = {
    ignoreWhitespace: Boolean(c.ignoreWhitespace),
    ignoreCase: Boolean(c.ignoreCase),
    contextLines: c.contextLines ?? 3,
  };
  const cmp = tool.compare(c.original, c.modified, opts);
  const patch = tool.formatUnifiedPatch(c.original, c.modified, c.oldName, c.newName, opts);
  return {
    ops: cmp.ops,
    side: cmp.side,
    unified: cmp.unified,
    stats: cmp.stats,
    patch,
  };
});
process.stdout.write(JSON.stringify({ results }));
