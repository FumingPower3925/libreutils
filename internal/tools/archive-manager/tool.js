// Archive Manager. Reading and writing archives is done by the Go WebAssembly
// module archive-manager; this script moves files in and out and shows what
// the module reports.

export const MAX_ARCHIVE_BYTES = 256 * 1024 * 1024;
export const MAX_CREATE_BYTES = 256 * 1024 * 1024;
export const MAX_CREATE_FILES = 2000;
// A table of tens of thousands of rows freezes the page, so only the first
// rows are rendered; the summary still counts everything.
export const MAX_ROWS = 500;
const SLOW_CALL = 300_000;

export const FORMATS = {
  zip: { extension: 'zip', mime: 'application/zip', label: 'ZIP' },
  'tar.gz': { extension: 'tar.gz', mime: 'application/gzip', label: 'TAR.GZ' },
  tar: { extension: 'tar', mime: 'application/x-tar', label: 'TAR' },
  gz: { extension: 'gz', mime: 'application/gzip', label: 'GZ' },
};

const READ_LABELS = { ...Object.fromEntries(Object.entries(FORMATS).map(([id, format]) => [id, format.label])), 'tar.bz2': 'TAR.BZ2', bz2: 'BZ2' };

export const baseName = (path) => path.replace(/\/+$/, '').split('/').pop() || 'file';

// archiveFileName builds the download name of a new archive from what the
// user typed. A gzip file holds one file and is named after it.
export function archiveFileName(typed, format, firstFile = '') {
  const { extension } = FORMATS[format];
  // Path separators, control characters and characters Windows forbids.
  let base = typed.trim().replace(/[\u0000-\u001f\u007f<>:"/\\|?*]/g, '_').replace(/^\.+/, '');
  if (base.toLowerCase().endsWith(`.${extension}`)) base = base.slice(0, -extension.length - 1);
  if (!base) base = format === 'gz' && firstFile ? firstFile : 'archive';
  return `${base}.${extension}`;
}

// summarize describes a listing in one line.
export function summarize(listing, formatBytes) {
  const files = listing.entries.filter((entry) => !entry.isDir);
  const folders = listing.entries.length - files.length;
  const size = files.reduce((sum, entry) => sum + entry.size, 0);
  const plural = (n, noun) => `${n} ${noun}${n === 1 ? '' : 's'}`;
  return [
    `${READ_LABELS[listing.format] ?? listing.format} archive`,
    plural(files.length, 'file') + (folders ? ` and ${plural(folders, 'folder')}` : ''),
    `${formatBytes(size)} unpacked`,
  ].join(' · ');
}

// notices lists what the user must know before trusting a listing.
export function notices(listing) {
  const out = [];
  if (listing.encrypted) out.push('This archive is password-protected. Its contents are listed, but they cannot be extracted here.');
  if (listing.truncated) out.push(`This archive has more entries than can be read at once. Only the first ${listing.entries.length} are listed.`);
  const skipped = listing.skipped ?? [];
  if (skipped.length) {
    const shown = skipped.slice(0, 5).map((entry) => `${entry.name} (${entry.reason})`).join('; ');
    out.push(`${skipped.length === 1 ? '1 entry was' : `${skipped.length} entries were`} left out: ${shown}${skipped.length > 5 ? '; …' : ''}.`);
  }
  return out;
}

export function init(lu) {
  const { $, el } = lu;
  const status = $('#am-status');
  const fail = (err) => lu.setStatus(status, lu.errorText(err), 'error');
  const moreNote = (node, shown, total, noun) => {
    node.hidden = total <= shown;
    node.textContent = `Showing the first ${shown} of ${total} ${noun}.`;
  };

  lu.bindTabs($('.tab-group'));

  // --- Open an archive -------------------------------------------------------

  const openZone = $('#am-drop');
  const listingBox = $('#am-listing');
  const extractButton = $('#am-extract');
  const extractedBox = $('#am-extracted');
  let opened = null; // the File that is being looked at

  // The archive is read again for every call: its bytes are handed over to
  // the worker, so they are gone from this side afterwards.
  const call = async (action) => {
    const bytes = await lu.readFile(opened, MAX_ARCHIVE_BYTES);
    return lu.callWasm('archive-manager', action, [opened.name, bytes], { transfer: [bytes.buffer], timeout: SLOW_CALL });
  };

  const clearOpened = () => {
    listingBox.hidden = true;
    extractedBox.hidden = true;
    $('#am-entries').replaceChildren();
    $('#am-files').replaceChildren();
    $('#am-notices').replaceChildren();
  };

  lu.bindDropzone(openZone, $('#am-file'), async ([file]) => {
    // Nothing of the previous archive may stay on screen while, or after,
    // the new one is read.
    opened = file;
    clearOpened();
    lu.setStatus(status, `Reading ${file.name}…`);
    try {
      const listing = await lu.busy([openZone, extractButton], () => call('list'));
      $('#am-title').textContent = file.name;
      $('#am-summary').textContent = summarize(listing, lu.formatBytes);
      $('#am-notices').replaceChildren(...notices(listing).map((text) => el('li', { class: 'status status-warn', text })));
      $('#am-entries').replaceChildren(...listing.entries.slice(0, MAX_ROWS).map((entry) => el('tr', {},
        el('td', { class: 'mono', text: entry.name + (entry.encrypted ? ' (encrypted)' : '') }),
        el('td', { class: 'num', text: entry.isDir ? 'Folder' : lu.formatBytes(entry.size) }),
        el('td', { class: 'num', text: entry.isDir ? '' : lu.formatBytes(entry.compressedSize) }),
        el('td', { class: 'num', text: entry.modTime ? entry.modTime.slice(0, 16).replace('T', ' ') : '' }),
      )));
      moreNote($('#am-more'), MAX_ROWS, listing.entries.length, 'entries');
      extractButton.disabled = listing.encrypted || !listing.entries.some((entry) => !entry.isDir);
      listingBox.hidden = false;
      lu.setStatus(status, `Read ${file.name}.`, notices(listing).length ? 'warn' : 'ok');
    } catch (err) {
      opened = null;
      fail(err);
    }
  });

  extractButton.addEventListener('click', async () => {
    if (!opened) return;
    lu.setStatus(status, `Extracting ${opened.name}…`);
    try {
      const unpacked = await lu.busy([openZone, extractButton], () => call('extract'));
      const files = unpacked.files.filter((file) => !file.isDir);
      $('#am-files').replaceChildren(...files.slice(0, MAX_ROWS).map((file) => {
        // A blob lets the browser keep large files out of the page's memory.
        const blob = new Blob([file.data]);
        return el('tr', {},
          el('td', { class: 'mono', text: file.name }),
          el('td', { class: 'num', text: lu.formatBytes(blob.size) }),
          el('td', { class: 'cell-action' }, el('button', {
            type: 'button', class: 'btn btn-quiet', text: 'Save', 'aria-label': `Save ${file.name}`,
            on: { click: () => lu.triggerDownload(baseName(file.name), blob) },
          })),
        );
      }));
      moreNote($('#am-files-more'), MAX_ROWS, files.length, 'files');
      extractedBox.hidden = false;
      const skipped = unpacked.skipped?.length ?? 0;
      lu.setStatus(status, `Extracted ${files.length} file${files.length === 1 ? '' : 's'}${skipped ? `; ${skipped} entr${skipped === 1 ? 'y was' : 'ies were'} left out` : ''}.`, skipped ? 'warn' : 'ok');
    } catch (err) {
      fail(err);
    }
  });

  // --- Create an archive -----------------------------------------------------

  const addZone = $('#am-add-drop');
  const createButton = $('#am-create');
  const clearButton = $('#am-clear');
  const formatSelect = $('#am-format');
  let queue = [];

  const renderQueue = () => {
    const total = queue.reduce((sum, file) => sum + file.size, 0);
    $('#am-queue').replaceChildren(...queue.slice(0, MAX_ROWS).map((file) => el('tr', {},
      el('td', { class: 'mono', text: file.name }),
      el('td', { class: 'num', text: lu.formatBytes(file.size) }),
      el('td', { class: 'cell-action' }, el('button', {
        type: 'button', class: 'btn btn-quiet', text: 'Remove', 'aria-label': `Remove ${file.name}`,
        on: { click: () => { queue = queue.filter((other) => other !== file); renderQueue(); } },
      })),
    )));
    $('#am-queue-summary').textContent = `${queue.length} file${queue.length === 1 ? '' : 's'}, ${lu.formatBytes(total)}`
      + (queue.length > MAX_ROWS ? `. Showing the first ${MAX_ROWS}.` : '');
    $('#am-queue-box').hidden = queue.length === 0;
    createButton.disabled = queue.length === 0;
    clearButton.disabled = queue.length === 0;
  };

  lu.bindDropzone(addZone, $('#am-add-file'), (files) => {
    const next = [...queue, ...files];
    if (next.length > MAX_CREATE_FILES) return fail(new Error(`An archive can hold at most ${MAX_CREATE_FILES} files here.`));
    if (next.reduce((sum, file) => sum + file.size, 0) > MAX_CREATE_BYTES) {
      return fail(new Error(`These files are larger than ${lu.formatBytes(MAX_CREATE_BYTES)} together.`));
    }
    queue = next;
    renderQueue();
    return lu.setStatus(status, '');
  });

  clearButton.addEventListener('click', () => {
    queue = [];
    renderQueue();
    lu.setStatus(status, '');
  });

  createButton.addEventListener('click', async () => {
    const format = formatSelect.value;
    if (format === 'gz' && queue.length !== 1) {
      fail(new Error('A GZ file holds exactly one file. Choose ZIP or TAR.GZ to pack several.'));
      return;
    }
    const name = archiveFileName($('#am-name').value, format, queue[0].name);
    lu.setStatus(status, `Packing ${queue.length} file${queue.length === 1 ? '' : 's'}…`);
    try {
      const packed = await lu.busy([addZone, createButton, clearButton, formatSelect], async () => {
        const args = [format];
        const transfer = [];
        for (const file of queue) {
          const bytes = await lu.readFile(file);
          args.push(file.name, bytes);
          transfer.push(bytes.buffer);
        }
        return lu.callWasm('archive-manager', 'create', args, { transfer, timeout: SLOW_CALL });
      });
      lu.triggerDownload(name, packed.data, FORMATS[format].mime);
      lu.setStatus(status, `Created ${name} (${lu.formatBytes(packed.data.length)}).`, 'ok');
    } catch (err) {
      fail(err);
    }
  });
}
