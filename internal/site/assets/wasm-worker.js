// LibreUtils WebAssembly worker. It hosts one Go module, runs the actions the
// page asks for, and reports back. A Go program that crashes or exits cannot
// be revived, so the worker then says so once and closes itself; the page
// starts a new worker for the next call.
'use strict';

const ABI_VERSION = 1;

let loading = null; // the promise of { module, go, api }, once a module was asked for
let goOutput = ''; // the tail of what the Go runtime printed, for crash reports

function fatal(error) {
  self.postMessage({ id: null, fatal: true, error });
  self.close();
}

// describeCrash turns the last words of the Go runtime into one sentence.
function describeCrash(cause) {
  const line = goOutput.split('\n').reverse().find((text) => /^(fatal error|panic|runtime):/.test(text)) || '';
  if (/out of memory|cannot allocate/i.test(line + cause)) {
    return 'The file needs more memory than this browser allows for WebAssembly.';
  }
  const detail = line || cause;
  return `The WebAssembly module stopped unexpectedly${detail ? ` (${detail})` : ''}. Try again.`;
}

async function load(module, wasmURL, execURL) {
  if (typeof Go === 'undefined') {
    importScripts(execURL);
    // Keep what Go prints: a panic message is the best crash report there is.
    const decoder = new TextDecoder();
    const write = globalThis.fs.writeSync;
    globalThis.fs.writeSync = function writeSync(fd, buffer) {
      goOutput = (goOutput + decoder.decode(buffer)).slice(-4000);
      return write.call(this, fd, buffer);
    };
  }

  const go = new Go();
  let exitCode = 0;
  go.exit = (code) => { exitCode = code; };

  // The Go program calls this once its actions are registered.
  const ready = new Promise((resolve, reject) => {
    self.__onWasmReady = (name, abi) => {
      if (name === module && abi === ABI_VERSION) resolve();
      else reject(new Error(`Loaded ${name} (interface ${abi}) where ${module} (interface ${ABI_VERSION}) was expected. Reload the page.`));
    };
  });

  const response = await fetch(wasmURL);
  if (!response.ok) throw new Error(`Could not load the ${module} module (HTTP ${response.status}).`);
  let instance;
  try {
    ({ instance } = await WebAssembly.instantiateStreaming(response.clone(), go.importObject));
  } catch {
    // Streaming compilation needs the application/wasm content type.
    ({ instance } = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject));
  }

  // go.run resolves when the Go program ends. A healthy module never ends,
  // so reaching that point, during start-up or later, is always a failure.
  const exited = go.run(instance).then(() => {
    throw new Error(describeCrash(`exit code ${exitCode}`));
  });
  await Promise.race([ready, exited]);
  exited.catch((err) => fatal(err.message));

  return { module, go, api: self.libreutilsWasm };
}

// transferables lists the buffers of every byte array in a result, so that
// large outputs are handed to the page instead of being copied.
function transferables(value, found = new Set(), depth = 0) {
  if (value instanceof Uint8Array) found.add(value.buffer);
  else if (value && typeof value === 'object' && depth < 4) {
    for (const item of Array.isArray(value) ? value : Object.values(value)) transferables(item, found, depth + 1);
  }
  return Array.from(found);
}

self.onmessage = async ({ data }) => {
  const { id, module, action, args, wasm, exec } = data;
  let state;
  try {
    loading ??= load(module, wasm, exec);
    state = await loading;
    if (state.module !== module) throw new Error(`This worker runs ${state.module}, not ${module}.`);
  } catch (err) {
    // Nothing is running yet: let the next call try again.
    loading = null;
    self.postMessage({ id, ok: false, error: err instanceof Error ? err.message : String(err) });
    return;
  }

  let outcome;
  try {
    outcome = state.api.call(action, args || []);
  } catch (err) {
    // A trap, or an exit in the middle of a call, leaves the module unusable.
    fatal(describeCrash(err instanceof Error ? err.message : String(err)));
    return;
  }
  if (state.go.exited || !outcome) {
    fatal(describeCrash(''));
    return;
  }
  if (!outcome.ok) {
    self.postMessage({ id, ok: false, error: outcome.error });
    return;
  }
  self.postMessage({ id, ok: true, result: outcome.result }, transferables(outcome.result));
};
