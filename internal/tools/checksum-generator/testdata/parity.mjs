// Test harness: answers questions from tool_test.go about ../tool.js. It
// drives hashBlob against a stand-in for the WebAssembly module that records
// every call, so the way a file is cut into pieces can be checked without a
// browser.
import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

function fakeModule({ failAtUpdate } = {}) {
  const calls = [];
  const hash = createHash('sha256');
  let size = 0;
  let updates = 0;
  return {
    calls,
    callWasm: async (module, action, args, options = {}) => {
      const call = { module, action, bytes: 0, transferred: false };
      calls.push(call);
      if (action === 'hashInit') {
        call.algorithms = args;
        return { handle: 41 };
      }
      call.handle = args[0];
      if (action === 'hashUpdate') {
        if (++updates === failAtUpdate) throw new Error('the module failed');
        call.bytes = args[1].length;
        call.transferred = options.transfer?.length === 1 && options.transfer[0] === args[1].buffer;
        hash.update(args[1]);
        size += args[1].length;
        return { size };
      }
      if (action === 'hashFinal') return { digests: { sha256: hash.digest('hex') }, size };
      return null;
    },
  };
}

const pattern = (size) => Uint8Array.from({ length: size }, (_, i) => (i * 31 + 7) & 0xff);

const runs = [];
for (const c of request.runs) {
  const lu = fakeModule({ failAtUpdate: c.failAtUpdate });
  const controller = new AbortController();
  const progress = [];
  const run = { calls: lu.calls, progress };
  try {
    run.result = await tool.hashBlob(lu, new Blob([pattern(c.size)]), ['sha256'], {
      signal: controller.signal,
      chunkSize: c.chunkSize ?? undefined,
      onProgress: (done, total) => {
        progress.push([done, total]);
        if (progress.length === c.abortAfter) controller.abort();
      },
    });
  } catch (err) {
    run.error = err.name === 'AbortError' ? 'aborted' : String(err.message);
  }
  runs.push(run);
}

process.stdout.write(JSON.stringify({
  chunkSize: tool.CHUNK_SIZE,
  runs,
  matches: request.matches.map(([expected, digests]) => tool.matchDigest(expected, digests)),
}));
