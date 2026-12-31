// LibreUtils WebAssembly worker. It hosts one Go module, runs the actions the
// page asks for, and reports back. A Go program that crashes or exits cannot
// be revived, so the worker then says so once and closes itself; the page
// starts a new worker for the next call.
//
// For metadata-scrubber, passing a File/Blob handle avoids reading the whole
// file on the main thread. Large media containers (MP4/MOV/M4A, MKV/WebM,
// WAV, FLAC) stream via File.slice() + FileReaderSync so multi-GB media
// payloads (mdat, data, Cluster, FLAC frames) never enter JS or WASM memory.
'use strict';

const ABI_VERSION = 1;
const MAX_OUTPUT = 64 * 1024;
const STREAM_THRESHOLD = 64 * 1024 * 1024; // 64 MiB
const MAX_WASM_FILE_BYTES = 256 * 1024 * 1024; // 256 MiB for whole-file formats
const MAX_META_SLICE_BYTES = 128 * 1024 * 1024; // 128 MiB cap for one metadata container box
const ZERO_CHUNK_BYTES = 1024 * 1024;

let loading = null; // the promise of { module, go, api }, once a module was asked for
let goOutput = ''; // captured Go/TinyGo runtime output, for crash reports
let hooksInstalled = false;
let sharedZeros = null;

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

// --- Streaming large media container scrubbing -------------------------------

function ascii(bytes, start, end) {
  let s = '';
  for (let i = start; i < end; i++) s += String.fromCharCode(bytes[i]);
  return s;
}

function u32be(b, o) {
  return ((b[o] << 24) >>> 0) + (b[o + 1] << 16) + (b[o + 2] << 8) + b[o + 3];
}

function u32le(b, o) {
  return (b[o] + (b[o + 1] << 8) + (b[o + 2] << 16) + ((b[o + 3] << 24) >>> 0));
}

function u64be(b, o) {
  return u32be(b, o) * 4294967296 + u32be(b, o + 4);
}

function concatBytes(...chunks) {
  let total = 0;
  for (const c of chunks) total += c.length;
  const out = new Uint8Array(total);
  let pos = 0;
  for (const c of chunks) {
    out.set(c, pos);
    pos += c.length;
  }
  return out;
}

function pushZeroChunks(parts, count) {
  if (!sharedZeros) sharedZeros = new Uint8Array(ZERO_CHUNK_BYTES);
  let rem = count;
  while (rem > 0) {
    const n = Math.min(rem, ZERO_CHUNK_BYTES);
    parts.push(n === ZERO_CHUNK_BYTES ? sharedZeros : sharedZeros.subarray(0, n));
    rem -= n;
  }
}

function scanNonZeroBytes(readSlice, start, end) {
  let nonZero = 0;
  for (let pos = start; pos < end; pos += ZERO_CHUNK_BYTES) {
    const chunk = readSlice(pos, Math.min(pos + ZERO_CHUNK_BYTES, end));
    for (let i = 0; i < chunk.length; i++) {
      if (chunk[i] !== 0) nonZero++;
    }
  }
  return nonZero;
}

const MP4_STREAM_BRANDS = new Set([
  'isom', 'iso2', 'iso3', 'iso4', 'iso5', 'iso6', 'mp41', 'mp42', 'avc1',
  'M4A ', 'M4V ', 'M4B ', 'M4P ', 'qt  ', 'dash', 'msdh', 'f4v ', 'mmp4',
]);
const ISO_NON_VIDEO_BRANDS = new Set([
  'heic', 'heix', 'hevc', 'hevx', 'heim', 'heis', 'hevm', 'hevs',
  'mif1', 'msf1', 'avif', 'avis', 'crx ',
]);

function detectStreamContainer(head) {
  if (head.length >= 12 && ascii(head, 0, 4) === 'RIFF' && ascii(head, 8, 12) === 'WAVE') return 'wav';
  if (head.length >= 4 && ascii(head, 0, 4) === 'fLaC') return 'flac';
  if (head.length >= 4 && head[0] === 0x1A && head[1] === 0x45 && head[2] === 0xDF && head[3] === 0xA3) return 'mkv';
  if (head.length >= 16 && ascii(head, 4, 8) === 'ftyp') {
    const sz = Math.min(u32be(head, 0), head.length);
    let isVideo = false;
    for (let pos = 8; pos + 4 <= sz; pos += 4) {
      if (pos === 12) continue;
      const brand = ascii(head, pos, pos + 4);
      if (ISO_NON_VIDEO_BRANDS.has(brand)) return null;
      if (MP4_STREAM_BRANDS.has(brand) || brand.startsWith('3gp') || brand.startsWith('3g2')) isVideo = true;
    }
    if (isVideo) return 'mp4';
  }
  return null;
}

function createReportAccumulator(format) {
  return {
    format,
    fieldsRemoved: [],
    entries: [],
    kept: [],
    keptEntries: [],
    warnings: [],
    metadataBytesCleared: 0,
  };
}

function mergeSubReport(acc, sub) {
  if (!sub) return;
  acc.metadataBytesCleared += sub.metadataBytesCleared || 0;
  for (const f of sub.fieldsRemoved || []) acc.fieldsRemoved.push(f);
  for (const e of sub.entries || []) acc.entries.push(e);
  for (const k of sub.kept || []) acc.kept.push(k);
  for (const ke of sub.keptEntries || []) acc.keptEntries.push(ke);
  for (const w of sub.warnings || []) acc.warnings.push(w);
}

function dedupeStrings(list) {
  const seen = new Set();
  const out = [];
  for (const item of list) {
    if (!seen.has(item)) {
      seen.add(item);
      out.push(item);
    }
  }
  return out;
}

function dedupeEntries(list) {
  const seen = new Set();
  const out = [];
  for (const item of list) {
    const key = `${item.category}\0${item.tag}\0${item.value}`;
    if (!seen.has(key)) {
      seen.add(key);
      out.push(item);
    }
  }
  return out;
}

function finalizeStreamReport(acc, originalSize, scrubbedSize) {
  const warnings = dedupeStrings(acc.warnings);
  return {
    format: acc.format,
    originalSize,
    scrubbedSize,
    bytesRemoved: Math.max(originalSize - scrubbedSize, 0),
    metadataBytesCleared: acc.metadataBytesCleared,
    fieldsRemoved: acc.fieldsRemoved,
    entries: dedupeEntries(acc.entries),
    kept: dedupeStrings(acc.kept),
    keptEntries: dedupeEntries(acc.keptEntries),
    warnings,
    complete: warnings.length === 0,
    incomplete: warnings.length > 0,
    streamed: true,
  };
}

function readMP4TopBox(readSlice, pos, limit) {
  if (limit - pos < 8) return null;
  const hdr = readSlice(pos, Math.min(pos + 16, limit));
  const kind = ascii(hdr, 4, 8);
  let size = u32be(hdr, 0);
  let header = 8;
  if (size === 0) {
    size = limit - pos;
  } else if (size === 1) {
    if (hdr.length < 16) return null;
    size = u64be(hdr, 8);
    header = 16;
  }
  if (size < header || size > limit - pos) return null;
  return { kind, start: pos, header, end: pos + size };
}

function streamScrubMP4(file, readSlice, callScrubWasm) {
  const boxes = [];
  let hasMoov = false;
  let ftypBytes = null;
  let pos = 0;
  while (pos < file.size) {
    const box = readMP4TopBox(readSlice, pos, file.size);
    if (!box) break;
    boxes.push(box);
    if (box.kind === 'moov') hasMoov = true;
    if (box.kind === 'ftyp' && !ftypBytes && box.end - box.start <= 65536) {
      ftypBytes = readSlice(box.start, box.end);
    }
    pos = box.end;
  }
  if (!ftypBytes) throw new Error('Malformed MP4: missing ftyp box.');

  const dummyMoov = new Uint8Array([0, 0, 0, 8, 0x6D, 0x6F, 0x6F, 0x76]);
  const acc = createReportAccumulator('mp4');
  const parts = [];

  for (const box of boxes) {
    const size = box.end - box.start;
    const bodyStart = box.start + box.header;
    const bodyLen = box.end - bodyStart;

    if (box.kind === 'mdat') {
      parts.push(file.slice(box.start, box.end));
      continue;
    }
    if (box.kind === 'moov' || box.kind === 'moof') {
      if (size > MAX_META_SLICE_BYTES) {
        throw new Error(`The ${box.kind} metadata box is larger than 128 MB and cannot be held in WebAssembly memory.`);
      }
      const boxBytes = readSlice(box.start, box.end);
      const res = callScrubWasm(concatBytes(ftypBytes, boxBytes));
      parts.push(res.data.subarray(ftypBytes.length));
      mergeSubReport(acc, res.report);
      continue;
    }
    if (box.kind === 'udta' || (box.kind === 'meta' && hasMoov)) {
      if (size <= MAX_META_SLICE_BYTES) {
        const boxBytes = readSlice(box.start, box.end);
        const res = callScrubWasm(concatBytes(ftypBytes, dummyMoov, boxBytes));
        parts.push(res.data.subarray(ftypBytes.length + dummyMoov.length));
        mergeSubReport(acc, res.report);
      } else {
        const hdr = readSlice(box.start, bodyStart);
        hdr[4] = 0x66; hdr[5] = 0x72; hdr[6] = 0x65; hdr[7] = 0x65; // "free"
        parts.push(hdr);
        pushZeroChunks(parts, bodyLen);
        acc.fieldsRemoved.push(box.kind);
        acc.metadataBytesCleared += bodyLen + 4;
      }
      continue;
    }
    if (box.kind === 'meta' && !hasMoov) {
      parts.push(file.slice(box.start, box.end));
      acc.kept.push('meta box');
      acc.warnings.push('This file has no movie header, so its meta box may describe the content itself. It was kept and may hold metadata.');
      continue;
    }
    if (box.kind === 'uuid' && size <= MAX_META_SLICE_BYTES) {
      const boxBytes = readSlice(box.start, box.end);
      const res = callScrubWasm(concatBytes(ftypBytes, dummyMoov, boxBytes));
      parts.push(res.data.subarray(ftypBytes.length + dummyMoov.length));
      mergeSubReport(acc, res.report);
      continue;
    }
    if (box.kind === 'free' || box.kind === 'skip') {
      const nonZero = scanNonZeroBytes(readSlice, bodyStart, box.end);
      if (nonZero > 0) {
        parts.push(file.slice(box.start, bodyStart));
        pushZeroChunks(parts, bodyLen);
        acc.fieldsRemoved.push(`${box.kind} (leftover data in padding)`);
        acc.entries.push({ category: 'Container', tag: `${box.kind} padding`, value: `Non-zero padding cleared (${nonZero} B)` });
        acc.metadataBytesCleared += nonZero;
      } else {
        parts.push(file.slice(box.start, box.end));
      }
      continue;
    }
    parts.push(file.slice(box.start, box.end));
  }

  if (pos < file.size) {
    parts.push(file.slice(pos, file.size));
    if (scanNonZeroBytes(readSlice, pos, file.size) > 0) {
      acc.warnings.push(`${file.size - pos} bytes after the last readable box could not be interpreted and were left as they are.`);
    }
  }

  const blob = new Blob(parts, { type: file.type || 'video/mp4' });
  return { blob, report: finalizeStreamReport(acc, file.size, blob.size) };
}

const WAV_KEEP_CHUNKS = new Set(['fmt ', 'fact', 'data', 'cue ', 'smpl', 'inst', 'ds64']);

function streamScrubWAV(file, readSlice, callScrubWasm) {
  const head = readSlice(0, 12);
  const declared = u32le(head, 4);
  if (declared < 4 || 8 + declared > file.size) {
    throw new Error('Malformed WAV: RIFF header size exceeds file length.');
  }
  const end = 8 + declared;
  const acc = createReportAccumulator('wav');
  const bodyParts = [];
  let bodyLen = 4; // "WAVE"
  let hasFmt = false;
  let hasData = false;
  let lastUnpadded = false;

  // Minimal valid WAV prefix for inspecting small metadata chunks via WASM.
  const synthPrefix = new Uint8Array([
    0x57, 0x41, 0x56, 0x45, // WAVE
    0x66, 0x6D, 0x74, 0x20, 16, 0, 0, 0, 1, 0, 1, 0, 0x44, 0xAC, 0, 0, 0x88, 0x58, 1, 0, 2, 0, 16, 0,
    0x64, 0x61, 0x74, 0x61, 0, 0, 0, 0,
  ]);

  for (let pos = 12; pos < end;) {
    if (end - pos < 8) throw new Error('Malformed WAV: truncated RIFF chunk header.');
    const ch = readSlice(pos, pos + 8);
    const id = ascii(ch, 0, 4);
    const size = u32le(ch, 4);
    if (size > end - pos - 8) throw new Error(`Malformed WAV: chunk "${id}" runs past end of file.`);
    const payloadEnd = pos + 8 + size;
    const isOdd = (size & 1) === 1;
    const unpadded = isOdd && payloadEnd === end;
    const nextPos = payloadEnd + (isOdd && !unpadded ? 1 : 0);

    if (WAV_KEEP_CHUNKS.has(id)) {
      if (id === 'fmt ') hasFmt = true;
      if (id === 'data') hasData = true;
      if (lastUnpadded) {
        bodyParts.push(new Uint8Array([0]));
        bodyLen += 1;
      }
      bodyParts.push(file.slice(pos, nextPos));
      bodyLen += nextPos - pos;
      lastUnpadded = unpadded;
    } else if (size <= MAX_META_SLICE_BYTES) {
      const rawChunk = readSlice(pos, payloadEnd);
      const pad = isOdd ? new Uint8Array([0]) : new Uint8Array(0);
      const riffSize = synthPrefix.length + rawChunk.length + pad.length;
      const synthHdr = new Uint8Array(8);
      synthHdr.set([0x52, 0x49, 0x46, 0x46]);
      new DataView(synthHdr.buffer).setUint32(4, riffSize, true);
      const res = callScrubWasm(concatBytes(synthHdr, synthPrefix, rawChunk, pad));
      mergeSubReport(acc, res.report);
    } else {
      acc.fieldsRemoved.push(id.trim() || 'Metadata chunk');
      acc.metadataBytesCleared += nextPos - pos;
    }
    pos = nextPos;
  }

  if (!hasFmt || !hasData) throw new Error('Malformed WAV: missing audio format or audio data.');
  if (end < file.size) {
    const tail = file.size - end;
    acc.fieldsRemoved.push(`Trailing data after end of audio (${tail} bytes)`);
    acc.entries.push({ category: 'Container', tag: 'Trailing Data', value: `Data after RIFF (${tail} B)` });
  }
  if (bodyLen > 0xFFFFFFFF) throw new Error('Malformed WAV: RIFF size exceeds 4 GiB.');

  const riffHdr = new Uint8Array(12);
  riffHdr.set([0x52, 0x49, 0x46, 0x46, 0, 0, 0, 0, 0x57, 0x41, 0x56, 0x45]);
  new DataView(riffHdr.buffer).setUint32(4, bodyLen, true);
  const blob = new Blob([riffHdr, ...bodyParts], { type: file.type || 'audio/wav' });
  acc.metadataBytesCleared = Math.max(file.size - blob.size, 0);
  return { blob, report: finalizeStreamReport(acc, file.size, blob.size) };
}

function streamScrubFLAC(file, readSlice, callScrubWasm) {
  let pos = 4;
  let blocks = 0;
  while (pos < file.size) {
    if (pos + 4 > file.size) throw new Error('Malformed FLAC: truncated metadata block header.');
    const hdr = readSlice(pos, pos + 4);
    const isLast = (hdr[0] & 0x80) !== 0;
    const blockType = hdr[0] & 0x7F;
    if (blockType === 127) throw new Error('Malformed FLAC: invalid metadata block type.');
    const length = (hdr[1] << 16) | (hdr[2] << 8) | hdr[3];
    if (length > file.size - pos - 4) throw new Error('Malformed FLAC: truncated metadata block.');
    pos += 4 + length;
    blocks++;
    if (isLast) break;
    if (blocks > 4096) throw new Error('Malformed FLAC: too many metadata blocks.');
  }
  if (pos > MAX_META_SLICE_BYTES) {
    throw new Error('FLAC metadata header exceeds 128 MB and cannot be held in WebAssembly memory.');
  }
  const headerBytes = readSlice(0, pos);
  const res = callScrubWasm(headerBytes);
  const blob = new Blob([res.data, file.slice(pos, file.size)], { type: file.type || 'audio/flac' });
  const report = {
    ...res.report,
    originalSize: file.size,
    scrubbedSize: blob.size,
    bytesRemoved: Math.max(file.size - blob.size, 0),
    metadataBytesCleared: res.report.metadataBytesCleared,
    streamed: true,
  };
  return { blob, report };
}

function readEBMLHeaderAt(readSlice, pos, limit) {
  if (pos >= limit) return null;
  const buf = readSlice(pos, Math.min(pos + 16, limit));
  const firstID = buf[0];
  if (!firstID) return null;
  let idW = 0;
  if (firstID & 0x80) idW = 1;
  else if (firstID & 0x40) idW = 2;
  else if (firstID & 0x20) idW = 3;
  else if (firstID & 0x10) idW = 4;
  else return null;
  if (idW >= buf.length) return null;
  let id = 0;
  for (let i = 0; i < idW; i++) id = (id * 256) + buf[i];

  const firstSz = buf[idW];
  if (!firstSz) return null;
  let szW = 1;
  let mask = 0x80;
  while (szW <= 8 && !(firstSz & mask)) {
    szW++;
    mask >>= 1;
  }
  if (szW > 8 || idW + szW > buf.length) return null;
  let size = firstSz & ~mask;
  let allOnes = mask - 1;
  for (let i = 1; i < szW; i++) {
    size = size * 256 + buf[idW + i];
    allOnes = allOnes * 256 + 0xFF;
  }
  const unknown = size === allOnes;
  const dataPos = pos + idW + szW;
  if (unknown) return { id, start: pos, dataPos, end: limit, unknown: true };
  if (size > limit - dataPos) return null;
  return { id, start: pos, dataPos, end: dataPos + size, unknown: false };
}

function streamScrubMKV(file, readSlice, callScrubWasm) {
  const hdr = readEBMLHeaderAt(readSlice, 0, file.size);
  if (!hdr || hdr.id !== 0x1A45DFA3 || hdr.unknown || hdr.end > 65536) {
    throw new Error('Malformed MKV/WebM: invalid EBML header.');
  }
  const ebmlBytes = readSlice(0, hdr.end);
  const segUnknownHdr = new Uint8Array([0x18, 0x53, 0x80, 0x67, 0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF]);

  // Detect matroska vs webm via WASM on header + empty segment.
  const probe = callScrubWasm(concatBytes(ebmlBytes, segUnknownHdr));
  const format = probe.report.format || 'mkv';

  const acc = createReportAccumulator(format);
  const parts = [file.slice(0, hdr.end)];

  let pos = hdr.end;
  let foundSeg = false;
  while (pos < file.size) {
    const seg = readEBMLHeaderAt(readSlice, pos, file.size);
    if (!seg) throw new Error('Malformed MKV/WebM: invalid top-level EBML element.');
    if (seg.id !== 0x18538067) {
      parts.push(file.slice(seg.start, seg.end));
      pos = seg.end;
      continue;
    }
    foundSeg = true;
    parts.push(file.slice(seg.start, seg.dataPos));
    let cur = seg.dataPos;
    while (cur < seg.end) {
      const el = readEBMLHeaderAt(readSlice, cur, seg.end);
      if (!el) throw new Error('Malformed MKV/WebM: invalid Segment child element.');
      if (el.unknown && el.id !== 0x1F43B675) {
        throw new Error('Unsupported unknown-size MKV/WebM element.');
      }
      if (el.id === 0x1549A966 || el.id === 0x1254C367) {
        // Info or Tags: read small metadata element and let WASM Void-patch it in place.
        const elSize = el.end - el.start;
        if (elSize > MAX_META_SLICE_BYTES) {
          throw new Error('MKV/WebM metadata element exceeds 128 MB.');
        }
        const elBytes = readSlice(el.start, el.end);
        const prefixLen = ebmlBytes.length + segUnknownHdr.length;
        const res = callScrubWasm(concatBytes(ebmlBytes, segUnknownHdr, elBytes));
        parts.push(res.data.subarray(prefixLen));
        mergeSubReport(acc, res.report);
      } else if (el.id === 0xEC) {
        const nonZero = scanNonZeroBytes(readSlice, el.dataPos, el.end);
        if (nonZero > 0) {
          parts.push(file.slice(el.start, el.dataPos));
          pushZeroChunks(parts, el.end - el.dataPos);
          acc.fieldsRemoved.push('EBML Void (leftover padding)');
          acc.entries.push({ category: 'Container', tag: 'Void padding', value: `Non-zero padding cleared (${nonZero} B)` });
          acc.metadataBytesCleared += nonZero;
        } else {
          parts.push(file.slice(el.start, el.end));
        }
      } else {
        parts.push(file.slice(el.start, el.end));
      }
      cur = el.end;
    }
    pos = seg.end;
  }
  if (!foundSeg) throw new Error('Malformed MKV/WebM: missing Segment element.');

  const mime = file.type || (format === 'webm' ? 'video/webm' : 'video/x-matroska');
  const blob = new Blob(parts, { type: mime });
  return { blob, report: finalizeStreamReport(acc, file.size, blob.size) };
}

function scrubFileInWorker(file, opts, state) {
  const reader = new FileReaderSync();
  const readSlice = (start, end) => new Uint8Array(reader.readAsArrayBuffer(file.slice(start, end)));
  const callScrubWasm = (bytes) => {
    let outcome;
    try {
      outcome = state.api.call('scrub', [bytes]);
    } catch (err) {
      fatal(describeCrash(err instanceof Error ? err.message : String(err)));
      throw new Error('WASM module crashed.');
    }
    if (state.go.exited || !outcome) {
      fatal(describeCrash(state.go.exitCode != null ? `exit code ${state.go.exitCode}` : ''));
      throw new Error('WASM module exited.');
    }
    if (!outcome.ok) throw new Error(outcome.error || 'The file could not be scrubbed.');
    return outcome.result;
  };

  const threshold = typeof opts?.streamThreshold === 'number' ? opts.streamThreshold : STREAM_THRESHOLD;
  const head = readSlice(0, Math.min(64, file.size));
  const container = detectStreamContainer(head);

  if (container && file.size >= threshold) {
    switch (container) {
      case 'mp4':
        return streamScrubMP4(file, readSlice, callScrubWasm);
      case 'wav':
        return streamScrubWAV(file, readSlice, callScrubWasm);
      case 'flac':
        return streamScrubFLAC(file, readSlice, callScrubWasm);
      case 'mkv':
        return streamScrubMKV(file, readSlice, callScrubWasm);
    }
  }

  if (file.size > MAX_WASM_FILE_BYTES) {
    throw new Error(`This file is too large to hold in WebAssembly memory at once (limit 256 MB for this format). Large MP4, MOV, M4A, MKV, WebM, WAV and FLAC files stream without this limit.`);
  }
  const bytes = readSlice(0, file.size);
  const res = callScrubWasm(bytes);
  const blob = new Blob([res.data], { type: file.type || 'application/octet-stream' });
  return { blob, report: { ...res.report, streamed: false } };
}

// Crash is thrown when the module can no longer be used: the worker then
// reports it once and closes itself.
class Crash extends Error {}

// invoke runs one action and returns its outcome, { ok, result } or
// { ok: false, error }. A trap, or an exit in the middle of a call, leaves the
// module unusable and throws a Crash.
function invoke(state, action, args) {
  let outcome;
  try {
    outcome = state.api.call(action, args || []);
  } catch (err) {
    throw new Crash(describeCrash(err instanceof Error ? err.message : String(err)));
  }
  if (state.go.exited || !outcome) {
    throw new Crash(describeCrash(state.go.exitCode != null ? `exit code ${state.go.exitCode}` : ''));
  }
  return outcome;
}

const DEFAULT_PIECE = 1024 * 1024;

// stream feeds a Blob to the module in pieces. The call named by data.action
// starts it and returns { handle }; every piece of the blob goes to
// stream.update as (handle, bytes); stream.final(handle) ends it and gives the
// result. The page hands over the File itself, which costs no copy; the
// pieces are read here, one at a time, with FileReaderSync, so that the file
// never has to fit in memory. After a failure stream.abort(handle) forgets
// the state the module holds.
function stream(state, data) {
  const { blob, update, final, abort, pieceSize = DEFAULT_PIECE } = data.stream;
  const started = invoke(state, data.action, data.args);
  if (!started.ok) return started;
  const { handle } = started.result;
  try {
    const reader = new FileReaderSync();
    const total = blob.size;
    for (let offset = 0; offset < total; offset += pieceSize) {
      const end = Math.min(offset + pieceSize, total);
      let piece;
      try {
        piece = new Uint8Array(reader.readAsArrayBuffer(blob.slice(offset, end)));
      } catch (err) {
        throw new Error(`The file could not be read (${err?.message || err}). It may have been moved or changed.`);
      }
      const fed = invoke(state, update, [handle, piece]);
      if (!fed.ok) throw new Error(fed.error);
      self.postMessage({ id: data.id, progress: [end, total] });
    }
    return invoke(state, final, [handle]);
  } catch (err) {
    if (!(err instanceof Crash)) invoke(state, abort, [handle]);
    throw err;
  }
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

  if (module === 'metadata-scrubber' && action === 'scrub' && args && isBlob(args[0])) {
    try {
      const result = scrubFileInWorker(args[0], args[1], state);
      self.postMessage({ id, ok: true, result });
    } catch (err) {
      if (!state.go.exited) {
        self.postMessage({ id, ok: false, error: err instanceof Error ? err.message : String(err) });
      }
    }
    return;
  }

  const callFileIds = [];
  const prepared = prepareArgs(args || [], callFileIds);
  activeCallId = id;
  let outcome;
  try {
    outcome = data.stream ? stream(state, data) : invoke(state, action, prepared);
  } catch (err) {
    if (err instanceof Crash) {
      fatal(err.message);
      return;
    }
    // Reading the file failed, or the module refused a piece.
    self.postMessage({ id, ok: false, error: err instanceof Error ? err.message : String(err) });
    return;
  } finally {
    activeCallId = null;
    for (const fileId of callFileIds) {
      if (!pinnedFiles.has(fileId)) openFiles.delete(fileId);
    }
  }
  if (!outcome.ok) {
    self.postMessage({ id, ok: false, error: outcome.error });
    return;
  }
  self.postMessage({ id, ok: true, result: outcome.result }, transferables(outcome.result));
};
