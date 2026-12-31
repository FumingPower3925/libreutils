// Test harness: runs wasm-worker.js against a stand-in for a Go module and for
// FileReaderSync, to verify that a File handed to the worker is read in pieces
// and fed to the module in order, with progress, and that failures leave no
// state behind in the module.
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const scenarios = JSON.parse(readFileSync(0, 'utf8'));
const workerCode = readFileSync(new URL('../assets/wasm-worker.js', import.meta.url), 'utf8');

async function runScenario(scenario) {
  const posted = [];
  const calls = [];
  let closed = false;
  const reads = [];

  const selfObj = {
    postMessage(msg) {
      posted.push(msg);
    },
    close() {
      closed = true;
    },
  };

  const data = Uint8Array.from({ length: scenario.size }, (_, i) => (i * 31 + 7) & 0xff);
  const blob = {
    size: scenario.size,
    slice: (start, end) => ({ start, end }),
  };

  let total = 0;
  let updates = 0;
  const api = {
    call(action, args) {
      const call = { action, bytes: 0 };
      calls.push(call);
      if (action === 'hashInit') return { ok: true, result: { handle: 7 } };
      call.handle = args[0];
      if (action === 'hashUpdate') {
        updates++;
        if (scenario.failAtUpdate === updates) return { ok: false, error: 'the module failed' };
        if (scenario.trapAtUpdate === updates) throw new Error('RuntimeError: unreachable');
        call.bytes = args[1].length;
        // The pieces must be the file, in order.
        for (let i = 0; i < args[1].length; i++) if (args[1][i] !== data[total + i]) call.wrong = true;
        total += args[1].length;
        return { ok: true, result: { size: total } };
      }
      if (action === 'hashFinal') return { ok: true, result: { digests: {}, size: total } };
      return { ok: true, result: null };
    },
  };

  const context = {
    self: selfObj,
    console: { log() {}, error() {} },
    TextDecoder,
    Uint8Array,
    Promise,
    Error,
    Object,
    Array,
    Set,
    FileReaderSync: class {
      readAsArrayBuffer(piece) {
        reads.push([piece.start, piece.end]);
        if (scenario.unreadable) throw new Error('NotReadableError');
        return data.slice(piece.start, piece.end).buffer;
      }
    },
    importScripts() {
      context.Go = class MockGo {
        constructor() {
          this.importObject = {};
          this.exited = false;
        }
        run() {
          selfObj.libreutilsWasm = api;
          selfObj.__onWasmReady('crypto-hash', 1);
          return new Promise(() => {});
        }
      };
    },
    fetch: async () => ({ ok: true, status: 200, clone() { return this; }, arrayBuffer: async () => new ArrayBuffer(8) }),
    WebAssembly: { instantiateStreaming: async () => ({ instance: {} }), instantiate: async () => ({ instance: {} }) },
  };
  context.globalThis = context;
  vm.runInNewContext(workerCode, context);

  await selfObj.onmessage({
    data: {
      id: 3,
      module: 'crypto-hash',
      action: 'hashInit',
      args: ['sha256'],
      stream: { blob, update: 'hashUpdate', final: 'hashFinal', abort: 'hashAbort', pieceSize: scenario.pieceSize },
      wasm: '/wasm/crypto-hash.deadbeef.wasm',
      exec: '/assets/wasm_exec-tinygo.js',
    },
  });
  return { posted, calls, reads, closed };
}

const results = [];
for (const scenario of scenarios) results.push(await runScenario(scenario));
process.stdout.write(JSON.stringify(results));
