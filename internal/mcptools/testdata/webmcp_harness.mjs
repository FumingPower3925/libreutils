// Node.js ES module harness that loads LibreUtils Group A tool.js modules
// without a DOM, checks that exported `mcp` keys match registry.Tool.Ops, and
// invokes happy-path and error-path WebMCP calls.
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const raw = readFileSync(0, 'utf8');
const req = JSON.parse(raw);

const results = [];
for (const tc of req.cases) {
  const mod = await import(pathToFileURL(tc.scriptPath).href);
  const entry = {
    slug: tc.slug,
    hasMCP: Boolean(mod.mcp && typeof mod.mcp === 'object'),
    keys: mod.mcp ? Object.keys(mod.mcp).sort() : [],
  };

  if (entry.hasMCP && tc.op && typeof mod.mcp[tc.op] === 'function') {
    try {
      const out = await mod.mcp[tc.op](tc.happyArgs || {});
      entry.happyOK = true;
      entry.happyOut = out;
    } catch (err) {
      entry.happyOK = false;
      entry.happyErr = String(err?.message ?? err);
    }

    if (tc.errOp && typeof mod.mcp[tc.errOp] === 'function') {
      try {
        const out = await mod.mcp[tc.errOp](tc.errArgs || {});
        entry.errThrew = false;
        entry.errOut = out;
      } catch (err) {
        entry.errThrew = true;
        entry.errMsg = String(err?.message ?? err);
      }
    }
  }
  results.push(entry);
}

process.stdout.write(JSON.stringify({ results }));
