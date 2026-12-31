// Test harness: runs cases from standard input through ../tool.js and prints
// what the script made of each. Started by parity_test.go under Node.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));
await tool.loadEntities('data:application/json;base64,' + readFileSync(new URL('../entities.json', here)).toString('base64'));

const cases = JSON.parse(readFileSync(0, 'utf8'));
const results = cases.map(({ op, mode, input }) => {
  try {
    return { output: tool[op](mode, input) };
  } catch (err) {
    return { error: String(err.message) };
  }
});
process.stdout.write(JSON.stringify({ modes: tool.MODES, results }));
