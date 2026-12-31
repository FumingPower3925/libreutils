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

const params = (list) => list.map((p) => ({ key: p.key, value: p.value, rawKey: p.rawKey, rawValue: p.rawValue, hasValue: p.hasValue }));

const out = {};
out.parses = request.parses.map((text) => attempt(() => {
  const url = tool.parse(text);
  return { url, string: tool.toString(url), origin: tool.origin(url), segments: tool.pathSegments(url), warnings: tool.warnings(url) };
}));
out.composes = request.composes.map((url) => tool.toString(url));
out.encodes = request.encodes.map((text) => ({
  component: tool.encodeComponent(text),
  uri: tool.encodeURL(text),
  form: tool.encodeForm(text),
}));
out.decodes = request.decodes.map((text) => ({ plain: tool.decode(text), form: tool.decodeForm(text) }));
out.queries = request.queries.map((text) => params(tool.parseQuery(text)));
out.builds = request.builds.map(({ params: list, plus, reencode }) => tool.buildQuery(list, { plusForSpace: plus, reencode }));
out.sorts = request.sorts.map((list) => params(tool.sortParams(list)));
out.jsons = request.jsons.map((list) => tool.paramsJSON(list));
out.imports = request.imports.map((text) => attempt(() => params(tool.parseParamsJSON(text))));
out.warningMessages = tool.WARNINGS;

process.stdout.write(JSON.stringify(out));
