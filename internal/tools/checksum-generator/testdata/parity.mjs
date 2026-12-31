// Test harness: answers questions from tool_test.go about ../tool.js without a
// browser. It drives the pure parts of the script (reading pasted checksums,
// the Copy all text, how a file and a text are handed to the module) and the
// Session that decides which digests still have to be computed.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const aliases = {};
for (const [id, label] of request.algorithms) {
  aliases[tool.squash(id)] = id;
  aliases[tool.squash(label)] = id;
}
const lengths = new Set(request.lengths);

// How a file and a text are handed to the module.
const calls = [];
const lu = {
  callWasm: async (module, action, args, options = {}) => {
    calls.push({ module, action, args: args.map((arg) => (arg instanceof Uint8Array ? Array.from(arg) : arg)), options: { ...options, signal: Boolean(options.signal), onProgress: Boolean(options.onProgress) } });
    return { digests: {}, size: 0 };
  },
};
const file = new Blob(['x']);
await tool.hashFile(lu, file, ['sha256', 'blake3'], { signal: new AbortController().signal, onProgress() {} });
await tool.hashText(lu, 'héllo', ['md5', 'crc32']);
const handedOver = calls.map((call) => ({
  ...call,
  options: { ...call.options, stream: call.options.stream && { ...call.options.stream, blob: call.options.stream.blob === file } },
}));

// A Session over a stand-in for the module, which records every run.
async function session(script) {
  const runs = [];
  const events = [];
  let release = null;
  const compute = (input, algorithms, { signal }) => {
    runs.push({ input: input.name, algorithms: [...algorithms] });
    return new Promise((resolve, reject) => {
      const finish = () => resolve({ digests: Object.fromEntries(algorithms.map((id) => [id, `${id}:${input.name}`])), size: input.size });
      signal.addEventListener('abort', () => reject(new DOMException('Cancelled.', 'AbortError')));
      if (input.fail) setTimeout(() => reject(new Error('the module failed')));
      else if (input.hold) release = finish;
      else setTimeout(finish);
    });
  };
  const s = new tool.Session(compute, {
    onStart: () => events.push('start'),
    onChange: () => events.push('change'),
    onError: (err) => events.push(`error:${err.name === 'AbortError' ? 'cancelled' : err.message}`),
  });
  const out = { runs, events, steps: [] };
  const snapshot = () => out.steps.push({ digests: Object.keys(s.digests).sort(), values: { ...s.digests }, skipped: [...s.skipped].sort() });
  await script({ s, release: () => release(), tick: () => new Promise((resolve) => setTimeout(resolve, 5)), snapshot });
  return out;
}

const sessions = {};

// The bug this guards against: algorithms ticked after the first run were
// never computed. Only the missing ones are, and unticking keeps the cache.
sessions.incremental = await session(async ({ s, snapshot }) => {
  s.load({ name: 'a', size: 10 });
  await s.want(['sha256', 'md5']);
  snapshot();
  await s.want(['sha256', 'md5', 'blake3', 'xxhash64']);
  snapshot();
  await s.want(['sha256']); // untick: nothing to compute, nothing lost
  snapshot();
  await s.want(['sha256', 'blake3']); // tick again: served from the cache
  snapshot();
  await s.want([]);
  snapshot();
});

// A new input starts from nothing.
sessions.newInput = await session(async ({ s, snapshot }) => {
  s.load({ name: 'a', size: 1 });
  await s.want(['sha256']);
  s.load({ name: 'b', size: 2 });
  snapshot();
  await s.want(['sha256', 'md5']);
  snapshot();
});

// Ticking more while a run is in progress: one more run after it, for what is
// still missing, never a second run at the same time.
sessions.whileRunning = await session(async ({ s, release, tick, snapshot }) => {
  s.load({ name: 'big', size: 100, hold: true });
  const first = s.want(['sha256']);
  await tick();
  const second = s.want(['sha256', 'sha3-256', 'blake3']);
  snapshot();
  release();
  await tick();
  release();
  await Promise.all([first, second]);
  snapshot();
});

// Replacing the input in the middle of a run drops that run's result.
sessions.replaced = await session(async ({ s, tick, snapshot }) => {
  s.load({ name: 'old', size: 1, hold: true });
  const pending = s.want(['sha256']);
  await tick();
  s.load({ name: 'new', size: 2 });
  await pending;
  snapshot();
});

// Cancelling stops the run; its algorithms stay off until asked for again.
sessions.cancelled = await session(async ({ s, tick, snapshot }) => {
  s.load({ name: 'big', size: 1, hold: true });
  const pending = s.want(['sha256', 'md5']);
  await tick();
  s.cancel();
  await pending;
  snapshot();
  s.load({ name: 'big', size: 1 });
  await s.want(['sha256'], { retry: true });
  snapshot();
});

// Wanting something before there is an input must not wedge the Session: the
// first tick of a box happens before any file is chosen.
sessions.wantFirst = await session(async ({ s, snapshot }) => {
  await s.want(['sha256']);
  await s.want(['sha256', 'md5']);
  s.load({ name: 'late', size: 3 });
  await s.want(['sha256', 'md5']);
  snapshot();
});

// A failing run is not retried in a loop.
sessions.failed = await session(async ({ s, snapshot }) => {
  s.load({ name: 'bad', size: 1, fail: true });
  await s.want(['sha256']);
  snapshot();
  await s.want(['sha256']);
  snapshot();
});

process.stdout.write(JSON.stringify({
  pieceSize: tool.PIECE_SIZE,
  parsed: request.parse.map(([text, fileName]) => tool.parseExpected(text, { aliases, lengths, fileName: fileName ?? '' })),
  candidates: request.candidates.map(([length, only]) => tool.candidatesFor(length, request.catalog, only ?? null).map((algo) => algo.id)),
  copyAll: tool.copyAllText(request.copyRows, request.copyName),
  copyNothing: tool.copyAllText([], 'x'),
  handedOver,
  sessions,
}));
