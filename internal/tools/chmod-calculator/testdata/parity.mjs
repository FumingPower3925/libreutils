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
out.octals = request.octals.map((text) => attempt(() => tool.parseOctal(text)));
out.symbolics = request.symbolics.map((text) => attempt(() => {
  const [mode, kind] = tool.parseSymbolic(text);
  return { mode, kind };
}));
out.modes = request.modes.map((mode) => ({
  octal: tool.octal(mode),
  octal4: tool.octal4(mode),
  umask: tool.umask(mode),
  symbolic: tool.symbolic(mode, ''),
  directory: tool.symbolic(mode, 'd'),
  describe: tool.describe(mode),
  specials: tool.specials(mode),
  warnings: tool.warnings(mode),
  clauses: tool.symbolicClauses(mode),
}));
out.commands = request.commands.map(({ mode, path, recursive }) => tool.commands(mode, path, recursive));
out.quotes = request.quotes.map((path) => tool.shellQuote(path));
out.presets = tool.PRESETS;

process.stdout.write(JSON.stringify(out));
