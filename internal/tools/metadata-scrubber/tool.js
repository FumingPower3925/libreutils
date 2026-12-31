// Metadata Scrubber. Files are handed straight to the Web Worker as File
// handles (zero main-thread copy). Normal files run through the TinyGo WASM
// scrubber; large MP4/MOV/M4A, MKV/WebM, WAV and FLAC files stream container
// headers via File.slice() so multi-GB media never enters JS or WASM RAM.

export const FORMAT_LABELS = {
  jpeg: 'JPEG',
  png: 'PNG',
  webp: 'WebP',
  gif: 'GIF',
  svg: 'SVG',
  tiff: 'TIFF',
  heic: 'HEIC',
  avif: 'AVIF',
  mp4: 'MP4',
  mkv: 'MKV',
  webm: 'WebM',
  mp3: 'MP3',
  wav: 'WAV',
  flac: 'FLAC',
  ogg: 'OGG',
  pdf: 'PDF',
  docx: 'DOCX',
  xlsx: 'XLSX',
  pptx: 'PPTX',
  odt: 'ODT',
  ods: 'ODS',
  odp: 'ODP',
};

const count = (n, noun) => `${n} ${noun}${n === 1 ? '' : 's'}`;

// describe turns a report into one of three states:
//   clean    nothing was found
//   cleaned  metadata was found and all of it was removed
//   partial  something could not be removed
// Any warning, or a report that is not marked complete, means partial. That
// state is never shown in green.
export function describe(report) {
  const entries = Array.isArray(report.entries) ? report.entries.length : 0;
  const fields = Array.isArray(report.fieldsRemoved) ? report.fieldsRemoved.length : 0;
  const removed = entries || fields;
  if (report.incomplete || !report.complete || (report.warnings?.length ?? 0) > 0) {
    return {
      state: 'partial',
      kind: 'warn',
      headline: removed
        ? `Partially cleaned: ${count(removed, 'field')} removed, but some metadata could not be removed.`
        : 'Not fully clean: some metadata could not be removed.',
    };
  }
  if (fields === 0 && entries === 0) {
    return { state: 'clean', kind: 'ok', headline: 'Nothing to remove: no metadata was found in this file.' };
  }
  return { state: 'cleaned', kind: 'ok', headline: `Cleaned: ${count(removed, 'field')} removed.` };
}

// tally folds repeated entries into one line each, in order of first appearance.
export function tally(items) {
  const counts = new Map();
  for (const item of items) counts.set(item, (counts.get(item) ?? 0) + 1);
  return Array.from(counts, ([label, times]) => (times > 1 ? `${label} (×${times})` : label));
}

// --- Zero-dependency store-mode ZIP packer for batch download ----------------

const CRC_TABLE = (() => {
  const t = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = i;
    for (let k = 0; k < 8; k++) c = (c & 1) ? (0xEDB88320 ^ (c >>> 1)) : (c >>> 1);
    t[i] = c >>> 0;
  }
  return t;
})();

function crc32Update(crc, bytes) {
  let c = crc ^ 0xFFFFFFFF;
  for (let i = 0; i < bytes.length; i++) c = CRC_TABLE[(c ^ bytes[i]) & 0xFF] ^ (c >>> 8);
  return (c ^ 0xFFFFFFFF) >>> 0;
}

async function crc32Blob(blob) {
  const CHUNK = 4 * 1024 * 1024;
  let crc = 0;
  for (let off = 0; off < blob.size; off += CHUNK) {
    const buf = await blob.slice(off, Math.min(off + CHUNK, blob.size)).arrayBuffer();
    crc = crc32Update(crc, new Uint8Array(buf));
  }
  return crc;
}

function uniqueZipName(base, used) {
  if (!used.has(base)) {
    used.add(base);
    return base;
  }
  const dot = base.lastIndexOf('.');
  const stem = dot > 0 ? base.slice(0, dot) : base;
  const ext = dot > 0 ? base.slice(dot) : '';
  for (let n = 2; ; n++) {
    const candidate = `${stem} (${n})${ext}`;
    if (!used.has(candidate)) {
      used.add(candidate);
      return candidate;
    }
  }
}

// packZipStore builds a valid uncompressed (method 0) ZIP Blob from
// [{ name, blob }] without loading all blobs into RAM simultaneously.
export async function packZipStore(files) {
  const encoder = new TextEncoder();
  const usedNames = new Set();
  const parts = [];
  const central = [];
  let offset = 0;

  for (const item of files) {
    const name = uniqueZipName(item.name, usedNames);
    const nameBytes = encoder.encode(name);
    const size = item.blob.size;
    if (offset + 30 + nameBytes.length + size > 0xFFFFFFFF) {
      throw new Error('Combined archive exceeds the 4 GB ZIP limit; download large videos individually.');
    }
    const crc = await crc32Blob(item.blob);

    const local = new Uint8Array(30 + nameBytes.length);
    const lv = new DataView(local.buffer);
    lv.setUint32(0, 0x04034B50, true);
    lv.setUint16(4, 20, true);
    lv.setUint16(6, 0x0800, true); // UTF-8 filename flag
    lv.setUint16(8, 0, true); // store (uncompressed)
    lv.setUint32(14, crc, true);
    lv.setUint32(18, size, true);
    lv.setUint32(22, size, true);
    lv.setUint16(26, nameBytes.length, true);
    local.set(nameBytes, 30);

    const cd = new Uint8Array(46 + nameBytes.length);
    const cv = new DataView(cd.buffer);
    cv.setUint32(0, 0x02014B50, true);
    cv.setUint16(4, 20, true);
    cv.setUint16(6, 20, true);
    cv.setUint16(8, 0x0800, true);
    cv.setUint16(10, 0, true);
    cv.setUint32(16, crc, true);
    cv.setUint32(20, size, true);
    cv.setUint32(24, size, true);
    cv.setUint16(28, nameBytes.length, true);
    cv.setUint32(42, offset, true);
    cd.set(nameBytes, 46);

    parts.push(local, item.blob);
    central.push(cd);
    offset += local.length + size;
  }

  let cdSize = 0;
  for (const cd of central) cdSize += cd.length;
  const eocd = new Uint8Array(22);
  const ev = new DataView(eocd.buffer);
  ev.setUint32(0, 0x06054B50, true);
  ev.setUint16(8, central.length, true);
  ev.setUint16(10, central.length, true);
  ev.setUint32(12, cdSize, true);
  ev.setUint32(16, offset, true);

  return new Blob([...parts, ...central, eocd], { type: 'application/zip' });
}

const STATE_LABELS = {
  cleaned: 'Cleaned',
  clean: 'Clean',
  partial: 'Partial',
  error: 'Error',
};

export function init(lu) {
  const { $, el } = lu;
  const zone = $('#ms-drop');
  const status = $('#ms-status');
  const clear = $('#ms-clear');
  const summaryPanel = $('#ms-summary-panel');
  const aggregate = $('#ms-aggregate');
  const downloadAll = $('#ms-download-all');
  const tableBody = $('#ms-results');

  const inspector = $('#ms-inspector');
  const inspName = $('#ms-inspector-name');
  const inspMeta = $('#ms-inspector-meta');
  const inspDownload = $('#ms-inspector-download');
  const inspStatus = $('#ms-inspector-status');
  const inspWarnings = $('#ms-inspector-warnings');
  const inspFilterWrap = $('#ms-inspector-filter-wrap');
  const inspFilter = $('#ms-inspector-filter');
  const inspTableWrap = $('#ms-inspector-table-wrap');
  const inspTbody = $('#ms-inspector-tbody');
  const inspEmpty = $('#ms-inspector-empty');
  const inspKept = $('#ms-inspector-kept');

  const records = [];
  let nextId = 1;
  let selectedId = null;

  const updateAggregate = () => {
    const total = records.length;
    summaryPanel.hidden = total === 0;
    clear.hidden = total === 0;
    if (total === 0) {
      inspector.hidden = true;
      selectedId = null;
      return;
    }
    let cleaned = 0;
    let clean = 0;
    let partial = 0;
    let failed = 0;
    let removedTotal = 0;
    let downloadable = 0;
    for (const r of records) {
      if (r.state === 'cleaned') cleaned++;
      else if (r.state === 'clean') clean++;
      else if (r.state === 'partial') partial++;
      else failed++;
      removedTotal += r.removedCount;
      if (r.blob) downloadable++;
    }
    const segs = [
      count(total, 'file'),
      cleaned && `${cleaned} cleaned`,
      clean && `${clean} clean`,
      partial && `${partial} partial`,
      failed && `${failed} failed`,
      `${count(removedTotal, 'metadata field')} removed`,
    ].filter(Boolean);
    aggregate.textContent = segs.join(' · ');
    downloadAll.hidden = downloadable < 2;
  };

  const renderMetaRows = (rec, query) => {
    const q = query.trim().toLowerCase();
    const entries = rec.displayEntries;
    const filtered = q
      ? entries.filter((item) => item.category.toLowerCase().includes(q)
          || item.tag.toLowerCase().includes(q)
          || item.value.toLowerCase().includes(q))
      : entries;

    if (entries.length === 0) {
      inspTableWrap.hidden = true;
      inspEmpty.hidden = false;
      inspEmpty.textContent = rec.state === 'error'
        ? 'No metadata could be read from this file.'
        : 'No identifying metadata was found in this file.';
      return;
    }
    if (filtered.length === 0) {
      inspTableWrap.hidden = true;
      inspEmpty.hidden = false;
      inspEmpty.textContent = `No metadata entries match "${query.trim()}".`;
      return;
    }
    inspEmpty.hidden = true;
    inspTableWrap.hidden = false;
    inspTbody.replaceChildren(...filtered.map((item) => el('tr', {},
      el('td', {}, el('span', { class: 'ms-cat', data: { cat: item.category.toLowerCase() }, text: item.category })),
      el('td', { class: 'ms-tag', text: item.tag }),
      el('td', { class: 'ms-val', text: item.value }),
    )));
  };

  const selectRecord = (id) => {
    const rec = records.find((r) => r.id === id);
    if (!rec) return;
    selectedId = id;
    for (const row of tableBody.children) {
      const active = Number(row.dataset.id) === id;
      row.setAttribute('aria-selected', String(active));
      if (active) row.scrollIntoView({ block: 'nearest' });
    }

    inspector.hidden = false;
    inspName.textContent = rec.file.name;
    inspMeta.textContent = rec.metaLine;
    inspStatus.className = `status status-${rec.kind}`;
    inspStatus.textContent = rec.headline;

    if (rec.blob) {
      inspDownload.hidden = false;
      inspDownload.textContent = rec.state === 'clean' ? 'Download a copy' : 'Download cleaned file';
    } else {
      inspDownload.hidden = true;
    }

    inspWarnings.replaceChildren();
    if (rec.report?.warnings?.length > 0) {
      inspWarnings.append(el('section', { class: 'result-group', data: { kind: 'left' } },
        el('h3', { class: 'result-group-label', text: 'Could not be removed' }),
        el('ul', { class: 'result-items' }, tally(rec.report.warnings).map((text) => el('li', { text }))),
      ));
    }

    inspFilter.value = '';
    inspFilterWrap.hidden = rec.displayEntries.length < 6;
    renderMetaRows(rec, '');

    inspKept.replaceChildren();
    const keptEntries = rec.report?.keptEntries ?? [];
    const keptLines = keptEntries.length > 0
      ? keptEntries.map((k) => `${k.tag}: ${k.value}`)
      : tally(rec.report?.kept ?? []);
    if (keptLines.length > 0) {
      inspKept.append(el('section', { class: 'result-group', data: { kind: 'kept' } },
        el('h3', { class: 'result-group-label', text: 'Kept on purpose, because the file needs it' }),
        el('ul', { class: 'result-items' }, keptLines.map((text) => el('li', { text }))),
      ));
    }
  };

  inspFilter.addEventListener('input', () => {
    const rec = records.find((r) => r.id === selectedId);
    if (rec) renderMetaRows(rec, inspFilter.value);
  });

  inspDownload.addEventListener('click', () => {
    const rec = records.find((r) => r.id === selectedId);
    if (rec?.blob) lu.triggerDownload(`scrubbed-${rec.file.name}`, rec.blob);
  });

  const buildRow = (rec) => {
    const row = el('tr', { class: 'ms-row', data: { id: String(rec.id), state: rec.state }, 'aria-selected': 'false' },
      el('td', {},
        el('button', {
          type: 'button',
          class: 'ms-file-btn',
          on: { click: () => selectRecord(rec.id) },
        }, el('span', { class: 'ms-file-name', text: rec.file.name })),
      ),
      el('td', {}, el('span', { class: 'ms-format', text: rec.formatLabel })),
      el('td', { class: 'num', text: rec.sizeCompact }),
      el('td', { class: 'num', text: rec.state === 'error' ? '—' : String(rec.removedCount) }),
      el('td', {}, el('span', { class: 'ms-pill', data: { state: rec.state }, text: STATE_LABELS[rec.state] })),
      el('td', { class: 'cell-action' },
        el('div', { class: 'ms-actions' },
          el('button', {
            type: 'button',
            class: 'btn btn-quiet',
            text: 'Inspect',
            on: { click: () => selectRecord(rec.id) },
          }),
          rec.blob && el('button', {
            type: 'button',
            class: 'btn btn-secondary',
            text: 'Download',
            on: {
              click: (event) => {
                event.stopPropagation();
                lu.triggerDownload(`scrubbed-${rec.file.name}`, rec.blob);
              },
            },
          }),
        ),
      ),
    );
    row.addEventListener('click', (event) => {
      if (event.target.closest('button')) return;
      selectRecord(rec.id);
    });
    return row;
  };

  const makeSuccessRecord = (file, res) => {
    const { report } = res;
    const blob = res.blob instanceof Blob
      ? res.blob
      : new Blob([res.data], { type: file.type || 'application/octet-stream' });
    const { state, kind, headline } = describe(report);
    const formatLabel = FORMAT_LABELS[report.format] ?? String(report.format || '').toUpperCase();
    const entries = Array.isArray(report.entries) ? report.entries : [];
    const fallbackEntries = entries.length === 0 && (report.fieldsRemoved?.length ?? 0) > 0
      ? tally(report.fieldsRemoved).map((tag) => ({ category: 'Container', tag, value: 'Removed' }))
      : entries;
    const removedCount = entries.length || (report.fieldsRemoved?.length ?? 0);
    const sizeText = report.originalSize === report.scrubbedSize
      ? lu.formatBytes(report.originalSize)
      : `${lu.formatBytes(report.originalSize)} → ${lu.formatBytes(report.scrubbedSize)}`;
    const streamedNote = report.streamed ? ' · streamed' : '';
    const clearedNote = report.metadataBytesCleared > 0 ? ` · ${lu.formatBytes(report.metadataBytesCleared)} cleared` : '';
    return {
      id: nextId++,
      file,
      blob,
      report,
      state,
      kind,
      headline,
      formatLabel,
      removedCount,
      displayEntries: fallbackEntries,
      sizeCompact: report.streamed ? `${sizeText} (streamed)` : sizeText,
      metaLine: `${formatLabel} · ${sizeText}${clearedNote}${streamedNote}`,
    };
  };

  const makeErrorRecord = (file, err) => ({
    id: nextId++,
    file,
    blob: null,
    report: null,
    state: 'error',
    kind: 'error',
    headline: `Not cleaned. ${lu.errorText(err)}`,
    formatLabel: '—',
    removedCount: 0,
    displayEntries: [],
    sizeCompact: lu.formatBytes(file.size),
    metaLine: lu.formatBytes(file.size),
  });

  let working = false;
  lu.bindDropzone(zone, $('#ms-file'), async (files) => {
    if (working) return;
    working = true;
    const tallyByState = { clean: 0, cleaned: 0, partial: 0, error: 0 };
    let firstInterestingId = null;
    let firstAddedId = null;
    try {
      await lu.busy([zone, clear, downloadAll], async () => {
        for (const [index, file] of files.entries()) {
          lu.setStatus(status, `Cleaning ${file.name} (${index + 1} of ${files.length})…`);
          let rec;
          try {
            // Pass the File handle directly to the worker (zero copy on main thread).
            const res = await lu.callWasm('metadata-scrubber', 'scrub', [file]);
            rec = makeSuccessRecord(file, res);
          } catch (err) {
            rec = makeErrorRecord(file, err);
          }
          tallyByState[rec.state]++;
          records.push(rec);
          tableBody.append(buildRow(rec));
          firstAddedId ??= rec.id;
          if (firstInterestingId == null && (rec.state === 'cleaned' || rec.state === 'partial')) {
            firstInterestingId = rec.id;
          }
          updateAggregate();
        }
      });
    } finally {
      working = false;
    }

    if (firstInterestingId != null) selectRecord(firstInterestingId);
    else if (firstAddedId != null) selectRecord(firstAddedId);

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

  downloadAll.addEventListener('click', async () => {
    const ready = records.filter((r) => r.blob).map((r) => ({ name: `scrubbed-${r.file.name}`, blob: r.blob }));
    if (ready.length < 2) return;
    try {
      await lu.busy([downloadAll, clear], async () => {
        lu.setStatus(status, `Packing ${count(ready.length, 'cleaned file')} into a ZIP archive…`);
        const zipBlob = await packZipStore(ready);
        lu.triggerDownload('scrubbed-files.zip', zipBlob, 'application/zip');
        lu.setStatus(status, `Downloaded ${count(ready.length, 'file')} in scrubbed-files.zip.`, 'ok');
      });
    } catch (err) {
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  });

  clear.addEventListener('click', () => {
    records.length = 0;
    selectedId = null;
    tableBody.replaceChildren();
    updateAggregate();
    lu.setStatus(status, '');
  });
}
