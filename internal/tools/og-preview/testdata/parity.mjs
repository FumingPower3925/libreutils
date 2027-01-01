import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const req = JSON.parse(readFileSync(0, 'utf8'));

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const out = {
  parses: req.parses.map((html) => attempt(() => tool.parseHTML(html))),
  analyses: req.analyses.map((m) => tool.analyze(m)),
};

process.stdout.write(JSON.stringify(out));
