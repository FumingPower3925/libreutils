// Checksum Generator. The digests are computed by the Go WebAssembly module
// crypto-hash. A file is handed to its worker as a File and read there in
// pieces of 1 MiB, so its size is not limited by memory and nothing is copied
// on the page's thread; text is hashed in one call.
//
// Which algorithms are shown is a live choice: every digest that was computed
// for the current input is kept, so ticking an algorithm only computes what
// is missing, and unticking one only hides it.

export const PIECE_SIZE = 1024 * 1024;

// The calls that make up a run over a file. The page makes the first; the
// worker makes the others, as it reads the file piece by piece.
const RUN = { start: 'hashInit', update: 'hashUpdate', final: 'hashFinal', abort: 'hashAbort' };

// A file that goes five seconds without a piece is given up on.
const STALL_TIMEOUT = 30_000;

// hashFile streams a File through the named algorithms in the module's worker
// and resolves with { digests, size }. Aborting the signal stops the worker,
// and with it the run.
export function hashFile(lu, file, algorithms, { signal, onProgress, pieceSize = PIECE_SIZE } = {}) {
  return lu.callWasm('crypto-hash', RUN.start, algorithms, {
    signal,
    onProgress,
    timeout: STALL_TIMEOUT,
    stream: { blob: file, update: RUN.update, final: RUN.final, abort: RUN.abort, pieceSize },
  });
}

// hashText hashes the UTF-8 bytes of text in one call.
export function hashText(lu, text, algorithms) {
  return lu.callWasm('crypto-hash', 'hashText', [new TextEncoder().encode(text), ...algorithms]);
}

// --- Reading what was pasted --------------------------------------------------

const HEX = /^[0-9a-f]+$/i;

// squash reduces a name to its lower-case letters and digits: "SHA-512/256",
// "sha512_256" and "Sha512 256" are one name.
export const squash = (name) => name.toLowerCase().replace(/[^a-z0-9]/g, '');

// parseExpected reads a checksum somebody gave us. Besides a bare digest, in
// any case and with any white space or colons in it, it understands what
// checksum tools print:
//
//   <digest>  <file>             sha256sum, md5sum, b3sum ("*file" for binary mode)
//   SHA256 (<file>) = <digest>   BSD tools and openssl
//
// It returns { digest, name, algorithm } where digest is lower case, name is
// the file it was made for and algorithm the id the line names, either of the
// last two null; or null when there is no digest in the text. aliases maps
// squashed algorithm names to ids; lengths is the set of digest lengths the
// tool knows, which is what tells "e3b0 c442 98fc" (one digest in groups)
// from "<digest> <file named like hex>". With several lines, the one that
// names fileName wins, otherwise the first.
export function parseExpected(text, { aliases = {}, lengths = new Set(), fileName = '' } = {}) {
  const tokens = text.split(/[\s:]+/).filter(Boolean);
  const compact = tokens.join('');
  const isHex = compact !== '' && HEX.test(compact);
  // One digest, perhaps in groups. Two tokens of which the first is a whole
  // digest are rather a digest and a file name.
  if (isHex && lengths.has(compact.length) && !(tokens.length === 2 && lengths.has(tokens[0].length))) {
    return { digest: compact.toLowerCase(), name: null, algorithm: null };
  }

  const found = [];
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (line === '' || line.startsWith('#')) continue;
    let match = /^([A-Za-z0-9][A-Za-z0-9 _/-]*?)\s*\((.*)\)\s*=\s*([0-9a-fA-F\s]+)$/.exec(line);
    if (match) {
      const digest = match[3].replace(/\s/g, '').toLowerCase();
      if (digest) found.push({ digest, name: match[2], algorithm: aliases[squash(match[1])] ?? null });
      continue;
    }
    // GNU style: the digest, white space, then a file name that may start
    // with * (binary mode); a leading \ says the name is escaped.
    match = /^\\?([0-9a-fA-F]{4,})[ \t]+\*?(.+)$/.exec(line);
    if (match) found.push({ digest: match[1].toLowerCase(), name: match[2], algorithm: null });
  }
  if (found.length) return found.find((entry) => fileName && entry.name === fileName) ?? found[0];
  // Not a line of any tool: whatever hex there is, so that a digest of the
  // wrong length can be told so.
  return isHex ? { digest: compact.toLowerCase(), name: null, algorithm: null } : null;
}

// candidatesFor lists the algorithms whose digests have this many hex
// characters, keeping only the named one when there is one.
export function candidatesFor(length, algorithms, only = null) {
  return algorithms.filter((algo) => algo.hexLen === length && (!only || algo.id === only));
}

// copyAllText writes one "<digest>  <name>" line per row, the way sha256sum
// does, so that the text can be saved and checked with the matching tool.
export function copyAllText(rows, name) {
  return rows.map(({ digest }) => `${digest}  ${name}`).join('\n') + (rows.length ? '\n' : '');
}

// --- The input and what was computed for it -----------------------------------

// A Session holds the input being hashed and every digest computed for it, and
// computes what the wanted algorithms still lack, one run at a time. It knows
// nothing of the page. compute(input, algorithms, { signal, onProgress })
// resolves with { digests, size }; callbacks tell the page what happened.
export class Session {
  constructor(compute, { onStart, onProgress, onChange, onError } = {}) {
    this.compute = compute;
    this.onStart = onStart;
    this.onProgress = onProgress;
    this.onChange = onChange;
    this.onError = onError;
    this.input = null;
    this.digests = {};
    this.size = null;
    this.wanted = [];
    this.skipped = new Set(); // cancelled or failed: not retried until asked
    this.running = null; // { controller, input, algorithms }
    this.draining = false; // a loop is computing what is missing
    this.pump = Promise.resolve();
  }

  // load replaces the input. Digests of the previous one are dropped and a
  // run for it, if there is one, is cancelled.
  load(input) {
    this.input = input;
    this.digests = {};
    this.size = input?.size ?? null;
    this.skipped.clear();
    this.running?.controller.abort();
  }

  // want says which algorithms are shown now, and computes the missing ones.
  // It resolves once nothing is missing any more.
  want(algorithms, { retry = false } = {}) {
    this.wanted = algorithms;
    if (retry) this.skipped.clear();
    if (!this.draining) {
      this.draining = true;
      this.pump = this.#drain();
    }
    return this.pump;
  }

  // cancel stops the run in progress; its algorithms are not retried until
  // want is called with retry.
  cancel() {
    if (!this.running) return;
    this.running.cancelled = true;
    this.running.controller.abort();
  }

  get missing() {
    return this.wanted.filter((id) => !(id in this.digests) && !this.skipped.has(id));
  }

  async #drain() {
    try {
      for (;;) {
        const input = this.input;
        const algorithms = this.missing;
        if (!input || !algorithms.length) return;
        const run = { controller: new AbortController(), input, algorithms, cancelled: false };
        this.running = run;
        this.onStart?.(run);
        let result;
        try {
          result = await this.compute(input, algorithms, {
            signal: run.controller.signal,
            onProgress: (done, total) => this.onProgress?.(done, total, run),
          });
        } catch (err) {
          if (this.input !== input) continue; // replaced meanwhile: start over with the new input
          for (const id of algorithms) this.skipped.add(id);
          if (err?.name !== 'AbortError' || run.cancelled) this.onError?.(err, run);
          this.onChange?.(run);
          continue;
        } finally {
          this.running = null;
        }
        if (this.input !== input) continue; // a result for an input that is gone
        Object.assign(this.digests, result.digests);
        this.size = result.size;
        this.onChange?.(run);
      }
    } finally {
      this.draining = false;
    }
  }
}

// --- The page -----------------------------------------------------------------

export function init(lu) {
  const { $, $$, el } = lu;
  const status = $('#cs-status');
  const boxes = $$('#cs-algorithms input[type="checkbox"]');
  const progressRow = $('#cs-progress-row');
  const progress = $('#cs-progress');
  const progressText = $('#cs-progress-text');
  const resultPanel = $('#cs-result-panel');
  const results = $('#cs-results');
  const expected = $('#cs-expected');
  const verify = $('#cs-verify');
  const upper = $('#cs-upper');
  const copyAll = $('#cs-copy-all');
  const text = $('#cs-text');

  const algorithms = boxes.map((box) => ({
    id: box.dataset.algo,
    label: box.dataset.label,
    hexLen: Number(box.dataset.hexlen),
    tier: box.dataset.tier,
    group: box.dataset.group,
    box,
  }));
  const byId = Object.fromEntries(algorithms.map((algo) => [algo.id, algo]));
  const aliases = {};
  for (const algo of algorithms) {
    aliases[squash(algo.id)] = algo.id;
    aliases[squash(algo.label)] = algo.id;
  }
  const lengths = new Set(algorithms.map((algo) => algo.hexLen));
  const defaults = new Set(['sha256', 'sha512', 'blake3', 'md5', 'sha1', 'crc32']);

  let file = null; // the last file chosen, kept while the Text tab is in use
  let source = 'file'; // which tab supplies the input
  let name = '-'; // what Copy all writes after the digest
  let title = '';
  let autoTried = ''; // the pasted checksum whose candidates were ticked already
  let matched = new Set();

  const ticked = () => algorithms.filter((algo) => algo.box.checked).map((algo) => algo.id);

  const compute = (input, ids, { signal, onProgress }) => (input.file
    ? hashFile(lu, input.file, ids, { signal, onProgress })
    : hashText(lu, input.text, ids));

  const session = new Session(compute, {
    onStart: (run) => {
      if (run.input.file) {
        progress.value = 0;
        progressText.textContent = '';
        progressRow.hidden = false;
        lu.setStatus(status, `Computing ${run.algorithms.length === 1 ? byId[run.algorithms[0]].label : `${run.algorithms.length} checksums`} of ${title}…`);
      }
      render();
    },
    onProgress: (done, total) => {
      progress.value = total ? done / total : 1;
      progressText.textContent = `${lu.formatBytes(done)} of ${lu.formatBytes(total)}`;
    },
    onChange: () => {
      progressRow.hidden = true;
      render();
      if (session.input && !session.running && !session.missing.length) done();
    },
    onError: (err) => {
      progressRow.hidden = true;
      if (err?.name === 'AbortError') lu.setStatus(status, 'Cancelled. Tick an algorithm, or choose the file again, to start over.');
      else lu.setStatus(status, lu.errorText(err), 'error');
    },
  });

  // done reports a finished input, unless the run ended in an error or was
  // cancelled, whose message stays.
  const done = () => {
    if (session.skipped.size) return;
    lu.setStatus(status, `Done: ${lu.formatBytes(session.size)} hashed.`, 'ok');
  };

  // --- Rows. A row is made once per algorithm and reused, so a digest that
  // is already shown is never rebuilt or flashed when others come and go.
  const rows = new Map();
  const rowFor = (algo) => {
    let row = rows.get(algo.id);
    if (row) return row;
    const code = el('code', { id: `cs-digest-${algo.id}`, class: 'mono digest' });
    const tag = {
      legacy: el('span', { class: 'tier tier-legacy', text: 'legacy' }),
      checksum: el('span', { class: 'tier tier-checksum', text: 'checksum' }),
    }[algo.tier] ?? null;
    const mark = el('span', { class: 'match-mark', text: 'Match', hidden: true });
    const copy = el('button', {
      type: 'button', class: 'btn btn-quiet', data: { copyTarget: code.id }, text: 'Copy', 'aria-label': `Copy the ${algo.label} checksum`,
    });
    const tr = el('tr', { class: 'digest-row', data: { algo: algo.id } },
      el('th', { scope: 'row' }, el('span', { class: 'algo-name', text: algo.label }), tag, mark),
      el('td', {}, code),
      el('td', { class: 'cell-action' }, copy),
    );
    row = { tr, code, mark, copy, shown: undefined };
    rows.set(algo.id, row);
    return row;
  };

  const shownDigest = (digest) => (upper.checked ? digest.toUpperCase() : digest);

  const render = () => {
    const input = session.input;
    const wanted = ticked();
    // Shown while there is something to show or on the way.
    const anything = wanted.some((id) => id in session.digests) || session.running || session.missing.length > 0;
    resultPanel.hidden = !input || !wanted.length || !anything;
    if (resultPanel.hidden) {
      results.replaceChildren();
      updateControls();
      return;
    }
    $('#cs-result-title').textContent = title;
    const nodes = [];
    for (const algo of algorithms.filter((a) => wanted.includes(a.id))) {
      const row = rowFor(algo);
      const digest = session.digests[algo.id];
      if (digest !== undefined) {
        const text = shownDigest(digest);
        if (row.shown !== text) {
          row.code.textContent = text;
          row.shown = text;
        }
      } else if (row.shown === undefined) {
        // Nothing to keep on screen: say what is going on. A digest that is
        // already shown stays until its replacement arrives.
        row.code.textContent = session.skipped.has(algo.id) ? 'not computed' : 'computing…';
      }
      const pending = digest === undefined;
      row.tr.classList.toggle('is-pending', pending);
      row.copy.disabled = pending;
      row.tr.classList.toggle('is-match', matched.has(algo.id));
      row.mark.hidden = !matched.has(algo.id);
      nodes.push(row.tr);
    }
    results.replaceChildren(...nodes);
    updateControls();
  };

  const updateControls = () => {
    const wanted = ticked();
    $('#cs-selected-count').textContent = `${wanted.length} of ${algorithms.length}`;
    copyAll.disabled = !wanted.some((id) => id in session.digests);
    for (const toggle of $$('[data-group-toggle]')) {
      const members = algorithms.filter((algo) => algo.group === toggle.dataset.groupToggle);
      toggle.textContent = members.every((algo) => algo.box.checked) ? 'None' : 'All';
      toggle.setAttribute('aria-label', `${toggle.textContent === 'None' ? 'Clear' : 'Select'} every ${$(`#cs-group-${toggle.dataset.groupToggle}`).textContent} algorithm`);
    }
  };

  // --- The verdict on the checksum that was pasted.
  const showVerdict = () => {
    matched = new Set();
    const value = expected.value;
    if (value.trim() === '') {
      lu.setStatus(verify, '');
      render();
      return;
    }
    const parsed = parseExpected(value, { aliases, lengths, fileName: session.input?.file?.name ?? '' });
    if (!parsed) {
      lu.setStatus(verify, 'This does not look like a checksum: it holds no hexadecimal digits.', 'warn');
      render();
      return;
    }
    const { digest, algorithm } = parsed;
    const candidates = candidatesFor(digest.length, algorithms, algorithm);
    if (!session.input) {
      lu.setStatus(verify, 'Choose a file or enter text first; it will be compared with this checksum.');
      render();
      return;
    }
    const wanted = ticked();
    for (const id of wanted) {
      if (session.digests[id] === digest && (!algorithm || algorithm === id)) matched.add(id);
    }
    if (matched.size) {
      const names = [...matched].map((id) => byId[id].label);
      lu.setStatus(verify, `Match: this is the ${names.join(' and ')} checksum.`, 'ok');
      render();
      return;
    }
    // Nothing shown matches. The digest may be one whose algorithm is not
    // ticked: tick the ones of its length, once, and look again when they
    // are computed.
    const unticked = candidates.filter((algo) => !algo.box.checked);
    const key = `${digest}|${algorithm ?? ''}|${session.input.key}`;
    if (unticked.length && autoTried !== key) {
      autoTried = key;
      for (const algo of unticked) algo.box.checked = true;
      refresh({ retry: true });
      lu.setStatus(verify, `Checking against ${unticked.map((algo) => algo.label).join(', ')}…`);
      return;
    }
    if (candidates.some((algo) => algo.box.checked && !(algo.id in session.digests) && !session.skipped.has(algo.id))) {
      lu.setStatus(verify, 'Checking…');
    } else if (!candidates.length) {
      const known = [...lengths].sort((a, b) => a - b);
      lu.setStatus(verify, `No match: a checksum of ${digest.length} characters is none of the supported kinds (${known.join(', ')} characters).`, 'warn');
    } else {
      lu.setStatus(verify, `No match: the ${candidates.map((algo) => algo.label).join(', ')} checksum of this input ${candidates.length === 1 ? 'is' : 'are'} different from the one given.`, 'warn');
    }
    render();
  };

  // refresh brings the page in line with the ticked algorithms: it shows what
  // is cached, and computes only what is missing.
  const refresh = ({ retry = false } = {}) => {
    render();
    const wanted = ticked();
    if (session.input && !wanted.length) {
      lu.setStatus(status, 'Choose at least one algorithm.', 'error');
      return;
    }
    const pending = session.want(wanted, { retry });
    if (session.input && !session.running && !session.missing.length && !session.skipped.size) done();
    pending.then(showVerdict);
    showVerdict();
  };

  // --- Choosing an input.
  const useInput = (input) => {
    autoTried = '';
    title = `Checksums of ${input.label}`;
    name = input.file ? input.file.name : '-';
    progressRow.hidden = true;
    // Digests of another file must never stay on screen; a text that is being
    // typed keeps its last ones, dimmed, until the new ones are there.
    if (input.file || !session.input || session.input.file) for (const row of rows.values()) row.shown = undefined;
    input.key = `${input.kind}:${input.label}:${input.file?.size ?? input.text.length}:${input.file?.lastModified ?? ''}`;
    session.load(input);
    lu.setStatus(status, '');
    refresh({ retry: true });
  };

  const useFile = (chosen) => {
    file = chosen;
    useInput({ kind: 'file', label: chosen.name, file: chosen, size: chosen.size });
  };

  let typing = 0;
  const useText = () => {
    const value = text.value;
    if (value === '') {
      session.load(null);
      resultPanel.hidden = true;
      lu.setStatus(status, '');
      lu.setStatus(verify, '');
      return;
    }
    useInput({ kind: 'text', label: 'the text', text: value, size: new TextEncoder().encode(value).length });
  };

  // The tab that is open supplies the input.
  lu.bindTabs($('.tab-group'), (panel) => {
    const next = panel.id === 'cs-tab-text' ? 'text' : 'file';
    if (next === source) return;
    source = next;
    if (source === 'text') useText();
    else if (file) useFile(file);
    else {
      session.load(null);
      resultPanel.hidden = true;
      lu.setStatus(status, '');
    }
  });
  text.addEventListener('input', () => {
    clearTimeout(typing);
    typing = setTimeout(useText, 150);
  });
  lu.bindDropzone($('#cs-drop'), $('#cs-file'), ([chosen]) => {
    source = 'file';
    useFile(chosen);
  });
  $('#cs-cancel').addEventListener('click', () => session.cancel());

  // --- Choosing algorithms.
  for (const { box } of algorithms) box.addEventListener('change', () => refresh({ retry: true }));
  const preset = (ids) => {
    for (const algo of algorithms) algo.box.checked = ids.has(algo.id);
    refresh({ retry: true });
  };
  $('#cs-preset-default').addEventListener('click', () => preset(defaults));
  $('#cs-preset-all').addEventListener('click', () => preset(new Set(algorithms.map((algo) => algo.id))));
  $('#cs-preset-none').addEventListener('click', () => preset(new Set()));
  for (const toggle of $$('[data-group-toggle]')) {
    toggle.addEventListener('click', () => {
      const members = algorithms.filter((algo) => algo.group === toggle.dataset.groupToggle);
      const on = !members.every((algo) => algo.box.checked);
      for (const algo of members) algo.box.checked = on;
      refresh({ retry: true });
    });
  }

  // --- Output.
  upper.addEventListener('change', () => {
    for (const row of rows.values()) row.shown = undefined;
    render();
  });
  copyAll.addEventListener('click', () => {
    const shown = ticked().filter((id) => id in session.digests).map((id) => ({ digest: shownDigest(session.digests[id]) }));
    lu.copyText(copyAllText(shown, name), copyAll);
  });

  let pasting = 0;
  expected.addEventListener('input', (event) => {
    clearTimeout(pasting);
    // A paste is complete at once; typing is given a moment to finish, so
    // that the checksums of a half-typed digest are not ticked on the way.
    const wait = event.inputType === 'insertFromPaste' || event.inputType === 'insertFromDrop' ? 0 : 350;
    pasting = setTimeout(showVerdict, wait);
  });

  render();
}

async function subtleDigestHex(alg, text) {
  const map = { sha1: 'SHA-1', sha256: 'SHA-256', sha384: 'SHA-384', sha512: 'SHA-512' };
  const name = map[squash(alg)];
  if (!name) throw new Error(`algorithm "${alg}" requires the browser WebAssembly worker`);
  const buf = await crypto.subtle.digest(name, new TextEncoder().encode(text));
  return Array.from(new Uint8Array(buf), (b) => b.toString(16).padStart(2, '0')).join('');
}

export const mcp = {
  hash: async ({ text, algorithms = ['sha256'] } = {}, lu) => {
    if (typeof text !== 'string') throw new Error('text is required in browser mode');
    const algos = Array.isArray(algorithms) && algorithms.length ? algorithms : ['sha256'];
    if (lu?.callWasm) {
      const res = await hashText(lu, text, algos);
      return { bytes: new TextEncoder().encode(text).length, algorithms: algos, hashes: res.digests ?? res };
    }
    const hashes = {};
    for (const alg of algos) hashes[alg] = await subtleDigestHex(alg, text);
    return { bytes: new TextEncoder().encode(text).length, algorithms: algos, hashes };
  },
  verify: async ({ text, algorithm, expected } = {}, lu) => {
    if (typeof text !== 'string') throw new Error('text is required in browser mode');
    if (!algorithm || !expected) throw new Error('algorithm and expected are required');
    let actual;
    if (lu?.callWasm) {
      const res = await hashText(lu, text, [algorithm]);
      const digests = res.digests ?? res;
      actual = digests[algorithm] ?? Object.values(digests)[0];
    } else {
      actual = await subtleDigestHex(algorithm, text);
    }
    const clean = String(expected).trim().toLowerCase();
    return { algorithm, matched: String(actual).toLowerCase() === clean, actual, expected: clean };
  },
};
