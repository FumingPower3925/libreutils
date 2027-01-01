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
  parses: req.parses.map((s) => attempt(() => tool.formatAll(tool.parseColor(s)))),
  contrasts: req.contrasts.map(({ fg, bg }) => tool.contrast(fg, bg)),
  ramps: req.ramps.map((c) => tool.tintShadeRamp(c)),
  harmonies: req.harmonies.map((c) => tool.harmonies(c)),
  palettes: req.palettes.map(({ pixels, count }) => {
    const entries = tool.quantizeMedianCut(pixels, count);
    return { entries, css: tool.paletteCSSVariables(entries) };
  }),
};

process.stdout.write(JSON.stringify(out));
