// Test harness: runs cases from standard input through ../tool.js and prints
// what the script made of each. Started by tool_test.go under Node.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));
await tool.loadEntities('data:application/json;base64,' + readFileSync(new URL('../entities.json', here)).toString('base64'));

const req = JSON.parse(readFileSync(0, 'utf8'));

const results = req.cases.map(({ op, mode, input, options }) => {
  try {
    return { output: op === 'encode' ? tool.encode(mode, input, options || {}) : tool.decode(mode, input) };
  } catch (err) {
    return { error: String(err.message) };
  }
});

const dataResults = (req.dataCases || []).map((input) => {
  try {
    const res = tool.decodeDataInput(input);
    return {
      dataBase64: Buffer.from(res.data).toString('base64'),
      mimeType: res.mimeType,
      extension: res.extension,
      mimeSource: res.mimeSource,
      isDataURI: res.isDataURI,
    };
  } catch (err) {
    return { error: String(err.message) };
  }
});

process.stdout.write(JSON.stringify({ modes: tool.MODES, results, dataResults }));
