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

const exportsOut = req.exportCases.map((c) => attempt(() => tool.exportTable(c.table, c.format)));
const importsOut = req.importCases.map((c) => attempt(() => tool.importTable(c.input, c.format)));

process.stdout.write(JSON.stringify({
  limits: tool.LIMITS,
  exportFormats: tool.EXPORT_FORMATS,
  importFormats: tool.IMPORT_FORMATS,
  alignments: tool.ALIGNMENTS,
  presets: tool.PRESETS,
  exports: exportsOut,
  imports: importsOut,
}));
