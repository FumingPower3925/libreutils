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

// A size is answered as the text of its value in bits: numerator/denominator, reduced.
const gcd = (a, b) => (b === 0n ? a : gcd(b, a % b));
const text = (r) => {
  const g = gcd(r.num, r.den) || 1n;
  return `${r.num / g}/${r.den / g}`;
};

const out = {};
out.parses = request.parses.map(({ text: t, fallback }) => attempt(() => ({ bits: text(tool.parse(t, fallback)), rows: tool.convert(tool.parse(t, fallback)) })));
out.rates = request.rates.map((t) => attempt(() => text(tool.parseRate(t))));
out.efficiencies = request.efficiencies.map((t) => attempt(() => text(tool.parseEfficiency(t))));
out.times = request.times.map(({ size, rate, efficiency }) => attempt(() => tool.duration(tool.transferSeconds(tool.parse(size, 'B'), tool.parseRate(rate), tool.parseEfficiency(efficiency)))));
out.gaps = request.gaps.map((level) => tool.gap(level));
out.units = tool.UNITS.map((u) => ({ name: u.name, group: u.group, level: u.level, bytes: tool.bytesOf(u) }));
out.unitParses = request.unitParses.map((name) => attempt(() => tool.parseUnit(name).name));

process.stdout.write(JSON.stringify(out));
