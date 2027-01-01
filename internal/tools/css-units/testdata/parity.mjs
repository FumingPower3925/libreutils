// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const context = (c) => ({ rootFont: c.rootFont, parentFont: c.parentFont, viewportW: c.viewportW, viewportH: c.viewportH, dpi: c.dpi });
const fluid = (f) => ({ minSize: f.minSize, maxSize: f.maxSize, minViewport: f.minViewport, maxViewport: f.maxViewport, rootFont: f.rootFont });

const out = {};
out.units = tool.UNITS;
out.defaults = tool.DEFAULT_CONTEXT;
out.numbers = request.numbers.map((text) => attempt(() => tool.parseNumber(text)));
out.formats = request.formats.map((v) => tool.formatNumber(v));
out.converts = request.converts.map((c) => attempt(() => tool.convert(c.value, c.unit, context(c.context))));
out.clamps = request.clamps.map((f) => attempt(() => tool.clampRule(fluid(f))));
out.clampsAt = request.clampsAt.map(({ fluid: f, viewport }) => attempt(() => tool.clampAt(fluid(f), viewport)));

process.stdout.write(JSON.stringify(out));
