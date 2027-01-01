// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const out = {};
out.generates = request.generates.map(({ text, rootName, inline, omitEmpty, alias }) => {
  try {
    const shape = tool.inferTypes(text);
    const options = { rootName, inline, omitEmpty, alias };
    return { value: { go: tool.generateGo(shape, options), ts: tool.generateTypeScript(shape, options), schema: tool.generateSchema(shape, options) } };
  } catch (err) {
    return { error: String(err.message) };
  }
});

process.stdout.write(JSON.stringify(out));
