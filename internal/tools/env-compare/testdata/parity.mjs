import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const cases = JSON.parse(readFileSync(0, 'utf8'));
const results = cases.map((c) => {
  const comparison = tool.compareEnv(c.left, c.right, { sortKeys: Boolean(c.sortKeys) });
  const template = tool.formatMissingTemplate(comparison, Boolean(c.includeValues));
  return { comparison, template };
});
process.stdout.write(JSON.stringify({ results }));
