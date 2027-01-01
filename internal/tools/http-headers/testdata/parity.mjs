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
out.samples = tool.SAMPLES;
out.securityHeaders = tool.SECURITY_HEADERS;
out.emptyError = tool.ERR_EMPTY;
out.parses = request.texts.map((text) => attempt(() => {
  const message = tool.parse(text);
  return { message, explained: tool.explainAll(message), audit: tool.runAudit(message) };
}));
out.explains = request.headers.map((h) => tool.explain(h));
out.durations = request.durations.map((n) => [tool.humanDuration(n), tool.secondsText(n)]);

process.stdout.write(JSON.stringify(out));
