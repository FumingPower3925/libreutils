// LibreUtils WebAssembly worker. It hosts one Go module, runs the actions the
// page asks for, and reports back. A Go program that crashes or exits cannot
// be revived, so the worker then says so once and closes itself; the page
// starts a new worker for the next call.
'use strict';

const ABI_VERSION = 1;
const MAX_OUTPUT = 64 * 1024;

let loading = null; // the promise of { module, go, api }, once a module was asked for
let goOutput = ''; // captured Go/TinyGo runtime output, for crash reports
let hooksInstalled = false;

// Streaming File/Blob bridge: File handles transferred via postMessage are
// registered here so Go can read arbitrary byte ranges synchronously via
// FileReaderSync + Blob.slice() without ever copying the whole file into RAM.
const openFiles = new Map();
const pinnedFiles = new Set();
let nextFileId = 1;
let syncReader = null;
let activeCallId = null;

function isBlob(value) {
  return typeof Blob === 'function' && value instanceof Blob;
}

function registerBlob(blob, callFileIds) {
  const id = nextFileId++;
  openFiles.set(id, blob);
  callFileIds.push(id);
  return { __luFileId: id, name: blob.name || '', size: blob.size };
}

function prepareArgs(args, callFileIds) {
  return args.map((arg) => {
    if (isBlob(arg)) return registerBlob(arg, callFileIds);
    if (Array.isArray(arg)) {
      return arg.map((item) => (isBlob(item) ? registerBlob(item, callFileIds) : item));
    }
    return arg;
  });
}

self.__luReadAt = (fileId, offset, target) => {
  const blob = openFiles.get(fileId);
  if (!blob) throw new Error('File handle is no longer open.');
  if (offset >= blob.size || target.byteLength === 0) return 0;
  const end = Math.min(blob.size, offset + target.byteLength);
  syncReader ??= new FileReaderSync();
  const buf = syncReader.readAsArrayBuffer(blob.slice(offset, end));
  const view = new Uint8Array(buf);
  target.set(view);
  return view.byteLength;
};

self.__luPinFile = (fileId) => {
  if (openFiles.has(fileId)) pinnedFiles.add(fileId);
};

self.__luReleaseFile = (fileId) => {
  pinnedFiles.delete(fileId);
  openFiles.delete(fileId);
};

self.__luWriteChunk = (chunk) => {
  if (activeCallId == null || !chunk || chunk.byteLength === 0) return;
  const copy = new Uint8Array(chunk.byteLength);
  copy.set(chunk);
  self.postMessage({ id: activeCallId, streamChunk: true, chunk: copy }, [copy.buffer]);
};

function appendOutput(text) {
  if (!text) return;
  goOutput += text;
  // Keep both the beginning (where Go prints "fatal error: ..." ahead of a
  // long stack dump) and the tail (where recent panic lines appear).
  if (goOutput.length > MAX_OUTPUT) {
    const half = MAX_OUTPUT / 2;
    goOutput = `${goOutput.slice(0, half)}\n${goOutput.slice(-half)}`;
  }
}

function installOutputHooks() {
  if (hooksInstalled) return;
  hooksInstalled = true;
  // Keep what Go or TinyGo prints: a panic or fatal error message is the best
  // crash report there is. Standard Go writes via fs.writeSync (which forwards
  // complete lines to console.log); TinyGo writes directly via console.log and
  // console.error.
  const formatArgs = (args) => args.map((item) => (typeof item === 'string' ? item : String(item))).join(' ');
  for (const method of ['log', 'error']) {
    if (typeof console[method] === 'function') {
      const original = console[method].bind(console);
      console[method] = (...args) => {
        appendOutput(`${formatArgs(args)}\n`);
        original(...args);
      };
    }
  }
  if (globalThis.fs && typeof globalThis.fs.writeSync === 'function') {
    const decoder = new TextDecoder();
    const write = globalThis.fs.writeSync;
    globalThis.fs.writeSync = function writeSync(fd, buffer) {
      appendOutput(decoder.decode(buffer, { stream: true }));
      return write.call(this, fd, buffer);
    };
  }
}

function fatal(error) {
  openFiles.clear();
  pinnedFiles.clear();
  self.postMessage({ id: null, fatal: true, error });
  self.close();
}

// describeCrash turns what the Go/TinyGo runtime printed into one sentence.
function describeCrash(cause) {
  const lines = goOutput.split('\n').map((text) => text.trim()).filter(Boolean);
  // Search the full captured output for "fatal error:" first so a long stack
  // dump after an OOM or runtime fault cannot bury the root cause.
  const fatalLine = lines.find((text) => text.includes('fatal error:'));
  const line = fatalLine || [...lines].reverse().find((text) => /^(fatal error|panic|runtime):/.test(text)) || '';
  if (/out of memory|cannot allocate/i.test(`${line}\n${goOutput}\n${cause}`)) {
    return 'The file needs more memory than this browser allows for WebAssembly.';
  }
  const detail = line || cause;
  return `The WebAssembly module stopped unexpectedly${detail ? ` (${detail})` : ''}. Try again.`;
}

async function load(module, wasmURL, execURL) {
  goOutput = '';
  if (typeof Go === 'undefined') {
    importScripts(execURL);
  }
  installOutputHooks();

  const go = new Go();
  let exitCode = null;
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
  // Standard Go calls go.exit(code); TinyGo sets go.exitCode and resolves
  // with that code without calling go.exit.
  const exited = go.run(instance).then(
    (returnedCode) => {
      const code = exitCode ?? go.exitCode ?? returnedCode ?? 0;
      throw new Error(describeCrash(`exit code ${code}`));
    },
    (err) => {
      throw new Error(describeCrash(err instanceof Error ? err.message : String(err)));
    },
  );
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

  const callFileIds = [];
  const prepared = prepareArgs(args || [], callFileIds);
  activeCallId = id;
  let outcome;
  try {
    outcome = state.api.call(action, prepared);
  } catch (err) {
    // A trap, or an exit in the middle of a call, leaves the module unusable.
    fatal(describeCrash(err instanceof Error ? err.message : String(err)));
    return;
  } finally {
    activeCallId = null;
    for (const fileId of callFileIds) {
      if (!pinnedFiles.has(fileId)) openFiles.delete(fileId);
    }
  }
  if (state.go.exited || !outcome) {
    fatal(describeCrash(state.go.exitCode != null ? `exit code ${state.go.exitCode}` : ''));
    return;
  }
  if (!outcome.ok) {
    self.postMessage({ id, ok: false, error: outcome.error });
    return;
  }
  self.postMessage({ id, ok: true, result: outcome.result }, transferables(outcome.result));
};
