// Test harness: runs wasm-worker.js against mocked Go and TinyGo runtimes
// to verify crash reporting for both compilers (console.log/error capture,
// go.exitCode fallback, and full-output "fatal error:" OOM detection).
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const scenarios = JSON.parse(readFileSync(0, 'utf8'));
const workerCode = readFileSync(new URL('../assets/wasm-worker.js', import.meta.url), 'utf8');

async function runScenario(scenario) {
  const posted = [];
  let closed = false;
  let importedExec = null;

  const consoleStub = {
    log: () => {},
    error: () => {},
  };

  const selfObj = {
    postMessage(msg) {
      posted.push(msg);
    },
    close() {
      closed = true;
    },
  };

  const context = {
    self: selfObj,
    console: consoleStub,
    TextDecoder,
    Uint8Array,
    Promise,
    Error,
    Object,
    Array,
    Set,
    importScripts(url) {
      importedExec = url;
      if (scenario.runtime === 'go') {
        context.globalThis.fs = {
          writeSync(_fd, buf) {
            return buf.length;
          },
        };
      }
      context.Go = class MockGo {
        constructor() {
          this.importObject = {};
          this.exited = false;
        }
        run() {
          if (scenario.kind === 'go-oom-tail-truncation') {
            const enc = new TextEncoder();
            context.globalThis.fs.writeSync(2, enc.encode('fatal error: runtime: out of memory\n'));
            context.globalThis.fs.writeSync(2, enc.encode('goroutine 1 [running]:\n' + 'frame()\n'.repeat(1200)));
            this.exited = true;
            this.exit(2);
            return Promise.resolve();
          }
          if (scenario.kind === 'tinygo-exit-code') {
            context.console.log('panic: runtime error: index out of range');
            this.exited = true;
            this.exitCode = 2;
            return Promise.resolve(2);
          }
          if (scenario.kind === 'tinygo-silent-exit') {
            this.exited = true;
            this.exitCode = 7;
            return Promise.resolve(7);
          }
          if (scenario.kind === 'tinygo-console-error') {
            context.console.error('fatal error: stack overflow');
            this.exited = true;
            return Promise.reject(new Error('RuntimeError: unreachable'));
          }
          if (scenario.kind === 'tinygo-oom') {
            context.console.log('panic: runtime error: out of memory');
            this.exited = true;
            return Promise.reject(new Error('RuntimeError: unreachable'));
          }
          return new Promise(() => {});
        }
      };
    },
    fetch: async () => ({
      ok: true,
      status: 200,
      clone() { return this; },
      arrayBuffer: async () => new ArrayBuffer(8),
    }),
    WebAssembly: {
      instantiateStreaming: async () => ({ instance: {} }),
      instantiate: async () => ({ instance: {} }),
    },
  };
  context.globalThis = context;

  vm.runInNewContext(workerCode, context);
  await selfObj.onmessage({
    data: {
      id: 1,
      module: scenario.module,
      action: 'test',
      args: [],
      wasm: `/wasm/${scenario.module}.deadbeef.wasm`,
      exec: scenario.exec,
    },
  });
  return { posted, closed, importedExec };
}

const results = [];
for (const scenario of scenarios) {
  results.push(await runScenario(scenario));
}
process.stdout.write(JSON.stringify(results));
