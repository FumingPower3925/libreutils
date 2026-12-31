// Checksum Generator. The digests are computed by the Go WebAssembly module
// crypto-hash. A file is fed to it in pieces, so its size is not limited by
// memory, and only the algorithms that were asked for are run.

export const CHUNK_SIZE = 8 * 1024 * 1024;

// hashBlob streams blob through the named algorithms and resolves with
// { digests, size }. Between two pieces it checks options.signal, so that a
// cancelled run stops within one piece and frees its state in the module.
export async function hashBlob(lu, blob, algorithms, { signal, onProgress, chunkSize = CHUNK_SIZE } = {}) {
  const { handle } = await lu.callWasm('crypto-hash', 'hashInit', algorithms);
  try {
    for (let offset = 0; offset < blob.size; offset += chunkSize) {
      signal?.throwIfAborted();
      const chunk = new Uint8Array(await blob.slice(offset, offset + chunkSize).arrayBuffer());
      signal?.throwIfAborted();
      // The buffer is handed over to the worker instead of being copied.
      await lu.callWasm('crypto-hash', 'hashUpdate', [handle, chunk], { transfer: [chunk.buffer] });
      onProgress?.(Math.min(offset + chunkSize, blob.size), blob.size);
    }
    signal?.throwIfAborted();
    return await lu.callWasm('crypto-hash', 'hashFinal', [handle]);
  } catch (err) {
    lu.callWasm('crypto-hash', 'hashAbort', [handle]).catch(() => {});
    throw err;
  }
}

// matchDigest returns the algorithm whose digest equals the expected text,
// ignoring case and surrounding white space, or null.
export function matchDigest(expected, digests) {
  const wanted = expected.trim().toLowerCase();
  if (wanted === '') return null;
  return Object.keys(digests).find((algorithm) => digests[algorithm] === wanted) ?? null;
}

export function init(lu) {
  const { $, $$, el } = lu;
  const status = $('#cs-status');
  const boxes = $$('#cs-algorithms input[type="checkbox"]');
  const progressRow = $('#cs-progress-row');
  const progress = $('#cs-progress');
  const progressText = $('#cs-progress-text');
  const resultPanel = $('#cs-result-panel');
  const expected = $('#cs-expected');
  const verify = $('#cs-verify');
  const starters = [$('#cs-drop'), $('#cs-hash-text'), ...boxes];
  const labels = Object.fromEntries(boxes.map((box) => [box.dataset.algo, box.dataset.label]));

  let digests = {};
  let running = null; // the AbortController of the run in progress

  const showVerdict = () => {
    const match = matchDigest(expected.value, digests);
    if (expected.value.trim() === '') lu.setStatus(verify, '');
    else if (match) lu.setStatus(verify, `Match: this is the ${labels[match]} checksum.`, 'ok');
    else lu.setStatus(verify, 'No match: none of the computed checksums equals this one.', 'warn');
  };
  expected.addEventListener('input', showVerdict);

  const showResults = (title, result) => {
    digests = result.digests;
    $('#cs-result-title').textContent = title;
    $('#cs-results').replaceChildren(...boxes.filter((box) => box.dataset.algo in digests).map((box) => {
      const id = `cs-digest-${box.dataset.algo}`;
      return el('tr', {},
        el('th', { scope: 'row', text: box.dataset.label }),
        el('td', {}, el('code', { id, class: 'mono digest', text: digests[box.dataset.algo] })),
        el('td', { class: 'cell-action' }, el('button', { type: 'button', class: 'btn btn-quiet', data: { copyTarget: id }, text: 'Copy', 'aria-label': `Copy the ${box.dataset.label} checksum` })),
      );
    }));
    resultPanel.hidden = false;
    showVerdict();
  };

  const run = async (name, blob) => {
    if (running) return;
    const algorithms = boxes.filter((box) => box.checked).map((box) => box.dataset.algo);
    if (!algorithms.length) {
      lu.setStatus(status, 'Choose at least one algorithm.', 'error');
      return;
    }
    running = new AbortController();
    progress.value = 0;
    progressText.textContent = '';
    progressRow.hidden = false;
    lu.setStatus(status, `Computing checksums of ${name}…`);
    try {
      const result = await lu.busy(starters, () => hashBlob(lu, blob, algorithms, {
        signal: running.signal,
        onProgress: (done, total) => {
          progress.value = total ? done / total : 1;
          progressText.textContent = `${lu.formatBytes(done)} of ${lu.formatBytes(total)}`;
        },
      }));
      showResults(`Checksums of ${name}`, result);
      lu.setStatus(status, `Done: ${lu.formatBytes(result.size)} hashed.`, 'ok');
    } catch (err) {
      if (err?.name === 'AbortError') lu.setStatus(status, 'Cancelled.');
      else lu.setStatus(status, lu.errorText(err), 'error');
    } finally {
      running = null;
      progressRow.hidden = true;
    }
  };

  lu.bindTabs($('.tab-group'));
  $('#cs-cancel').addEventListener('click', () => running?.abort());
  lu.bindDropzone($('#cs-drop'), $('#cs-file'), ([file]) => run(file.name, file));
  $('#cs-hash-text').addEventListener('click', () => run('the text', new Blob([$('#cs-text').value])));
}
