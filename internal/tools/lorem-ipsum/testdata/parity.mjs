// Test harness: runs Go-driven parity checks against ../tool.js under Node.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));
const req = JSON.parse(readFileSync(0, 'utf8'));

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const texts = req.textCases.map((c) => attempt(() => tool.generateText(c)));
const svgs = req.svgCases.map((c) => attempt(() => tool.generateSVG(c)));

process.stdout.write(JSON.stringify({
  limits: tool.LIMITS,
  corpora: tool.CORPORA,
  units: tool.UNITS,
  sizePresets: tool.SIZE_PRESETS,
  colorPresets: tool.COLOR_PRESETS,
  texts,
  svgs,
}));
