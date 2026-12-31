/* LibreUtils Reusable Lazy Go WASM Web Worker */
/* global Go, importScripts, self */

let loadedModule = null;
let readyPromise = null;

async function ensureModule(moduleName) {
  if (loadedModule === moduleName && readyPromise) {
    return readyPromise;
  }
  if (loadedModule && loadedModule !== moduleName) {
    throw new Error(`Worker already bound to ${loadedModule}; spawn a separate worker for ${moduleName}`);
  }
  loadedModule = moduleName;

  readyPromise = (async () => {
    try {
      if (typeof Go === 'undefined') {
        importScripts('/assets/wasm_exec.js');
      }
      const go = new Go();
      const wasmURL = `/wasm/${moduleName}.wasm`;

      const readySignal = new Promise((resolve) => {
        self.__onWasmReady = () => resolve();
      });

      let result;
      const response = await fetch(wasmURL);
      if (!response.ok) {
        throw new Error(`Failed to fetch ${wasmURL}: HTTP ${response.status}`);
      }
      if (WebAssembly.instantiateStreaming) {
        try {
          result = await WebAssembly.instantiateStreaming(response.clone(), go.importObject);
        } catch (_streamErr) {
          const bytes = await response.arrayBuffer();
          result = await WebAssembly.instantiate(bytes, go.importObject);
        }
      } else {
        const bytes = await response.arrayBuffer();
        result = await WebAssembly.instantiate(bytes, go.importObject);
      }

      // go.run never resolves because Go main() blocks on select{}.
      // If the Go runtime exits/crashes later, broadcast a fatal id:null error.
      go.run(result.instance).catch((err) => {
        loadedModule = null;
        readyPromise = null;
        self.postMessage({ id: null, ok: false, error: String(err) });
      });

      await readySignal;
      return self.libreutilsWasm;
    } catch (err) {
      loadedModule = null;
      readyPromise = null;
      throw err;
    }
  })();

  return readyPromise;
}

self.onmessage = async (event) => {
  const { id, module, action, args } = event.data || {};
  try {
    const api = await ensureModule(module);
    if (!api || typeof api[action] !== 'function') {
      throw new Error(`Unknown WASM action "${action}" on module "${module}"`);
    }

    const res = api[action](...(args || []));
    if (!res || res.ok === false) {
      self.postMessage({ id, ok: false, error: (res && res.error) || 'WASM operation failed' });
      return;
    }

    // Collect transferable ArrayBuffers for zero-copy return where possible.
    const transfers = [];
    if (res.data instanceof Uint8Array) {
      transfers.push(res.data.buffer);
    } else if (Array.isArray(res.files)) {
      for (const f of res.files) {
        if (f && f.data instanceof Uint8Array) {
          transfers.push(f.data.buffer);
        }
      }
    }

    self.postMessage({ id, ok: true, result: res }, transfers);
  } catch (err) {
    self.postMessage({ id, ok: false, error: err instanceof Error ? err.message : String(err) });
  }
};
