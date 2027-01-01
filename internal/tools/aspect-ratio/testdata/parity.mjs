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

const out = {};
out.presets = tool.PRESETS;
out.max = tool.MAX_DIMENSION;
out.tolerance = tool.TOLERANCE;
out.dimensions = request.dimensions.map((text) => attempt(() => tool.parseDimension('width', text)));
out.analyses = request.analyses.map(([w, h]) => attempt(() => tool.analyze(w, h)));
out.heights = request.resizes.map(([w, h, n]) => attempt(() => tool.heightFor(w, h, n)));
out.widths = request.resizes.map(([w, h, n]) => attempt(() => tool.widthFor(w, h, n)));
out.gcds = request.gcds.map(([a, b]) => tool.gcd(a, b));

process.stdout.write(JSON.stringify(out));
