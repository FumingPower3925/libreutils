// Metadata Scrubber. The Go WebAssembly module metadata-scrubber does the
// work; this script hands it the files and shows its report. A file is only
// ever called clean when the report says nothing was left behind.

export const MAX_FILE_BYTES = 256 * 1024 * 1024;

export const FORMAT_LABELS = { jpeg: 'JPEG', png: 'PNG', webp: 'WebP', mp4: 'MP4', mp3: 'MP3', wav: 'WAV', pdf: 'PDF' };

const count = (n, noun) => `${n} ${noun}${n === 1 ? '' : 's'}`;

// describe turns a report into one of three states:
//   clean    nothing was found
//   cleaned  metadata was found and all of it was removed
//   partial  something could not be removed
// Any warning, or a report that is not marked complete, means partial. That
// state is never shown in green.
export function describe(report) {
  const removed = report.fieldsRemoved.length;
  if (report.incomplete || !report.complete || report.warnings.length > 0) {
    return {
      state: 'partial',
      kind: 'warn',
      headline: removed
        ? `Partially cleaned: ${count(removed, 'item')} removed, but some metadata could not be removed.`
        : 'Not fully clean: some metadata could not be removed.',
    };
  }
  if (removed === 0) return { state: 'clean', kind: 'ok', headline: 'Nothing to remove: no metadata was found in this file.' };
  return { state: 'cleaned', kind: 'ok', headline: `Cleaned: ${count(removed, 'item')} removed.` };
}

// tally folds repeated entries into one line each, in order of first appearance.
export function tally(items) {
  const counts = new Map();
  for (const item of items) counts.set(item, (counts.get(item) ?? 0) + 1);
  return Array.from(counts, ([label, times]) => (times > 1 ? `${label} (×${times})` : label));
}

export function init(lu) {
  const { $, el } = lu;
  const zone = $('#ms-drop');
  const status = $('#ms-status');
  const results = $('#ms-results');
  const clear = $('#ms-clear');

  // Each group of the report is a ruled list; its kind sets the marker.
  const list = (title, items, kind) => items.length > 0 && el('section', { class: 'result-group', data: { kind } },
    el('h3', { class: 'result-group-label', text: title }),
    el('ul', { class: 'result-items' }, tally(items).map((text) => el('li', { text }))),
  );

  const head = (file, meta) => el('header', { class: 'result-head' },
    el('h2', { class: 'result-name', text: file.name }),
    meta && el('p', { class: 'result-meta', text: meta }),
  );

  const resultCard = (file, { data, report }) => {
    const { state, kind, headline } = describe(report);
    const cleaned = new Blob([data], { type: file.type || 'application/octet-stream' });
    const meta = `${FORMAT_LABELS[report.format] ?? report.format} · ${lu.formatBytes(report.originalSize)} → ${lu.formatBytes(report.scrubbedSize)}`;
    return el('article', { class: 'result-card', data: { state } },
      head(file, meta),
      el('p', { class: `status status-${kind}`, text: headline }),
      el('div', { class: 'result-groups' },
        list('Could not be removed', report.warnings, 'left'),
        list('Removed', report.fieldsRemoved, 'removed'),
        list('Kept on purpose, because the file needs it', report.kept, 'kept'),
      ),
      el('div', { class: 'row' },
        el('button', {
          type: 'button', class: 'btn btn-primary', text: state === 'clean' ? 'Download a copy' : 'Download the cleaned file',
          on: { click: () => lu.triggerDownload(`scrubbed-${file.name}`, cleaned) },
        }),
      ),
    );
  };

  const errorCard = (file, err) => el('article', { class: 'result-card', data: { state: 'error' } },
    head(file, lu.formatBytes(file.size)),
    el('p', { class: 'status status-error', text: `Not cleaned. ${lu.errorText(err)}` }),
  );

  let working = false;
  lu.bindDropzone(zone, $('#ms-file'), async (files) => {
    if (working) return;
    working = true;
    const tallyByState = { clean: 0, cleaned: 0, partial: 0, error: 0 };
    try {
      await lu.busy([zone, clear], async () => {
        for (const [index, file] of files.entries()) {
          lu.setStatus(status, `Cleaning ${file.name} (${index + 1} of ${files.length})…`);
          let card;
          try {
            const bytes = await lu.readFile(file, MAX_FILE_BYTES);
            card = resultCard(file, await lu.callWasm('metadata-scrubber', 'scrub', [bytes], { transfer: [bytes.buffer] }));
          } catch (err) {
            card = errorCard(file, err);
          }
          tallyByState[card.dataset.state]++;
          results.prepend(card);
          clear.hidden = false;
        }
      });
    } finally {
      working = false;
    }

    const { clean, cleaned, partial, error } = tallyByState;
    const parts = [
      cleaned && `${count(cleaned, 'file')} cleaned`,
      clean && `${count(clean, 'file')} had nothing to remove`,
      partial && `${count(partial, 'file')} only partly cleaned`,
      error && `${count(error, 'file')} could not be processed`,
    ].filter(Boolean);
    // Trouble with any file is never reported in green.
    lu.setStatus(status, `Done: ${parts.join(', ')}.`, error ? 'error' : partial ? 'warn' : 'ok');
  });

  clear.addEventListener('click', () => {
    results.replaceChildren();
    clear.hidden = true;
    lu.setStatus(status, '');
  });
}
