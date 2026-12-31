// Archive Manager. Reading, previewing, extracting and packing archives runs
// in the Go WebAssembly module archive-manager via streaming File.slice()
// handles; this script manages the browser UI, search/sort/pagination,
// hovering preview modal, password unlock/create, compression levels, and
// downloads.

export const INITIAL_ROWS = 5;
export const ROW_STEP = 50;
export const QUEUE_ROWS = 100;
export const WARN_EXTRACT_BYTES = 512 * 1024 * 1024;
export const WARN_EXTRACT_FILES = 5000;
export const TEXT_PREVIEW_LIMIT = 512 * 1024;
export const IMAGE_PREVIEW_LIMIT = 32 * 1024 * 1024;
export const MEDIA_PREVIEW_LIMIT = 64 * 1024 * 1024;
export const HEX_PREVIEW_LIMIT = 256;
const SLOW_CALL = 600_000;

export const FORMATS = {
  zip: { extension: 'zip', mime: 'application/zip', label: 'ZIP', single: false },
  'tar.gz': { extension: 'tar.gz', mime: 'application/gzip', label: 'TAR.GZ', single: false },
  'tar.zst': { extension: 'tar.zst', mime: 'application/zstd', label: 'TAR.ZST', single: false },
  'tar.xz': { extension: 'tar.xz', mime: 'application/x-xz', label: 'TAR.XZ', single: false },
  'tar.bz2': { extension: 'tar.bz2', mime: 'application/x-bzip2', label: 'TAR.BZ2', single: false },
  tar: { extension: 'tar', mime: 'application/x-tar', label: 'TAR', single: false },
  gz: { extension: 'gz', mime: 'application/gzip', label: 'GZ', single: true },
  zst: { extension: 'zst', mime: 'application/zstd', label: 'ZST', single: true },
  xz: { extension: 'xz', mime: 'application/x-xz', label: 'XZ', single: true },
  bz2: { extension: 'bz2', mime: 'application/x-bzip2', label: 'BZ2', single: true },
};

export const COMPRESSION_LEVELS = ['store', 'fast', 'default', 'best'];

const READ_LABELS = {
  ...Object.fromEntries(Object.entries(FORMATS).map(([id, format]) => [id, format.label])),
  '7z': '7Z',
  rar: 'RAR',
  'tar.lz4': 'TAR.LZ4',
  lz4: 'LZ4',
  br: 'BR',
};

const IMAGE_MIMES = {
  png: 'image/png',
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  webp: 'image/webp',
  gif: 'image/gif',
  avif: 'image/avif',
  bmp: 'image/bmp',
  ico: 'image/x-icon',
  svg: 'image/svg+xml',
};

const AUDIO_MIMES = {
  mp3: 'audio/mpeg',
  wav: 'audio/wav',
  ogg: 'audio/ogg',
  m4a: 'audio/mp4',
  flac: 'audio/flac',
};

const VIDEO_MIMES = {
  mp4: 'video/mp4',
  webm: 'video/webm',
  mov: 'video/quicktime',
};

const TEXT_EXTENSIONS = new Set([
  'txt', 'md', 'markdown', 'rst', 'json', 'jsonl', 'ndjson', 'yaml', 'yml', 'toml', 'xml', 'csv', 'tsv',
  'log', 'ini', 'cfg', 'conf', 'env', 'properties', 'html', 'htm', 'css', 'scss', 'less', 'js', 'mjs', 'cjs',
  'ts', 'tsx', 'jsx', 'go', 'py', 'rb', 'rs', 'c', 'h', 'cc', 'cpp', 'hpp', 'java', 'kt', 'swift', 'cs',
  'php', 'sh', 'bash', 'zsh', 'fish', 'ps1', 'bat', 'cmd', 'sql', 'graphql', 'proto', 'tf', 'hcl',
  'dockerfile', 'makefile', 'gitignore', 'gitattributes', 'editorconfig', 'diff', 'patch', 'tex', 'lua',
]);

export const baseName = (path) => path.replace(/\/+$/, '').split('/').pop() || 'file';

export function fileExtension(path) {
  const name = baseName(path).toLowerCase();
  const dot = name.lastIndexOf('.');
  if (dot <= 0 || dot === name.length - 1) return name;
  return name.slice(dot + 1);
}

// classifyPasswordError inspects a WASM error for structured password tags.
export function classifyPasswordError(err) {
  const msg = String(err?.message ?? err ?? '');
  if (msg.startsWith('ERR_WRONG_PASSWORD:')) return 'wrong';
  if (msg.startsWith('ERR_PASSWORD_REQUIRED:')) return 'required';
  return null;
}

// stripErrorCode removes a structured machine prefix before displaying text.
export function stripErrorCode(err) {
  return String(err?.message ?? err ?? '').replace(/^ERR_[A-Z_]+:\s*/, '');
}

// classifyPreview determines how an archive entry should be previewed and how
// many bytes the worker should extract for it.
export function classifyPreview(name) {
  const ext = fileExtension(name);
  if (IMAGE_MIMES[ext]) return { kind: 'image', mime: IMAGE_MIMES[ext], label: `${ext.toUpperCase()} image`, maxBytes: IMAGE_PREVIEW_LIMIT };
  if (AUDIO_MIMES[ext]) return { kind: 'audio', mime: AUDIO_MIMES[ext], label: `${ext.toUpperCase()} audio`, maxBytes: MEDIA_PREVIEW_LIMIT };
  if (VIDEO_MIMES[ext]) return { kind: 'video', mime: VIDEO_MIMES[ext], label: `${ext.toUpperCase()} video`, maxBytes: MEDIA_PREVIEW_LIMIT };
  if (ext === 'pdf') return { kind: 'pdf', mime: 'application/pdf', label: 'PDF document', maxBytes: MEDIA_PREVIEW_LIMIT };
  if (TEXT_EXTENSIONS.has(ext)) return { kind: 'text', mime: 'text/plain; charset=utf-8', label: `${ext.toUpperCase()} text`, maxBytes: TEXT_PREVIEW_LIMIT };
  // Unknown extension: pull up to TEXT_PREVIEW_LIMIT so valid UTF-8 text files
  // without an extension (like README, LICENSE, Makefile) still preview cleanly.
  return { kind: 'auto', mime: 'application/octet-stream', label: 'File', maxBytes: TEXT_PREVIEW_LIMIT };
}

// looksLikeUTF8Text checks whether bytes decode cleanly as UTF-8 without NUL
// bytes or a high ratio of control characters.
export function looksLikeUTF8Text(bytes) {
  if (!bytes || bytes.byteLength === 0) return true;
  const sample = bytes.subarray(0, Math.min(bytes.byteLength, 8192));
  let controls = 0;
  for (let i = 0; i < sample.length; i++) {
    const b = sample[i];
    if (b === 0) return false;
    if (b < 0x09 || (b > 0x0d && b < 0x20)) controls++;
  }
  if (controls / sample.length > 0.05) return false;
  try {
    new TextDecoder('utf-8', { fatal: true }).decode(sample);
    return true;
  } catch {
    return false;
  }
}

// formatHexDump formats up to 256 bytes as an offset + hex + printable ASCII view.
export function formatHexDump(bytes, limit = HEX_PREVIEW_LIMIT) {
  const slice = bytes.subarray(0, Math.min(bytes.byteLength, limit));
  const lines = [];
  for (let offset = 0; offset < slice.length; offset += 16) {
    const row = slice.subarray(offset, Math.min(offset + 16, slice.length));
    const hex = [];
    let ascii = '';
    for (let i = 0; i < 16; i++) {
      if (i < row.length) {
        hex.push(row[i].toString(16).padStart(2, '0'));
        ascii += row[i] >= 0x20 && row[i] <= 0x7e ? String.fromCharCode(row[i]) : '.';
      } else {
        hex.push('  ');
      }
    }
    const addr = offset.toString(16).padStart(8, '0');
    lines.push(`${addr}  ${hex.slice(0, 8).join(' ')}  ${hex.slice(8).join(' ')}  |${ascii}|`);
  }
  return lines.join('\n');
}

// archiveFileName builds the download name of a new archive from what the
// user typed. Single-file formats default to the source file name.
export function archiveFileName(typed, format, firstFile = '') {
  const { extension, single } = FORMATS[format];
  // Path separators, control characters and characters Windows forbids.
  let base = typed.trim().replace(/[\u0000-\u001f\u007f<>:"/\\|?*]/g, '_').replace(/^\.+/, '');
  if (base.toLowerCase().endsWith(`.${extension}`)) base = base.slice(0, -extension.length - 1);
  if (!base) base = single && firstFile ? firstFile : 'archive';
  return `${base}.${extension}`;
}

// sortEntries returns a sorted copy of entries according to mode:
// 'size' (Largest first, folders last), 'name' (basename asc), or 'path' (full path asc).
export function sortEntries(entries, mode = 'size') {
  const copy = [...entries];
  if (mode === 'name') {
    copy.sort((a, b) => baseName(a.name).localeCompare(baseName(b.name), undefined, { numeric: true, sensitivity: 'base' })
      || a.name.localeCompare(b.name));
  } else if (mode === 'path') {
    copy.sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: 'base' }));
  } else {
    copy.sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? 1 : -1;
      if (b.size !== a.size) return b.size - a.size;
      return a.name.localeCompare(b.name);
    });
  }
  return copy;
}

// filterEntries filters entries by case-insensitive substring match against path.
export function filterEntries(entries, query) {
  const needle = query.trim().toLowerCase();
  if (!needle) return entries;
  return entries.filter((entry) => entry.name.toLowerCase().includes(needle));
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
  if (listing.encrypted && !listing.unlocked) {
    out.push('This archive contains password-protected entries. Enter the password above to preview or extract them.');
  }
  if (listing.truncated) {
    out.push(`This archive has more entries than can be listed at once. Only the first ${listing.entries.length} are shown.`);
  }
  const skipped = listing.skipped ?? [];
  if (skipped.length) {
    const shown = skipped.slice(0, 5).map((entry) => `${entry.name} (${entry.reason})`).join('; ');
    out.push(`${skipped.length === 1 ? '1 entry was' : `${skipped.length} entries were`} left out: ${shown}${skipped.length > 5 ? '; …' : ''}.`);
  }
  return out;
}

// writeToDirectory writes a single extracted file to a FileSystemDirectoryHandle,
// creating parent directories as needed.
async function writeToDirectory(rootHandle, relativePath, bytes) {
  const parts = relativePath.split('/').filter(Boolean);
  if (parts.length === 0) return;
  let dir = rootHandle;
  for (let i = 0; i < parts.length - 1; i++) {
    dir = await dir.getDirectoryHandle(parts[i], { create: true });
  }
  const fileHandle = await dir.getFileHandle(parts[parts.length - 1], { create: true });
  const writable = await fileHandle.createWritable();
  try {
    await writable.write(bytes);
    await writable.close();
  } catch (err) {
    await writable.abort().catch(() => {});
    throw err;
  }
}

function bindPasswordToggle(input, button) {
  button.addEventListener('click', () => {
    const reveal = input.type === 'password';
    input.type = reveal ? 'text' : 'password';
    button.setAttribute('aria-pressed', String(reveal));
  });
}

export function init(lu) {
  const { $, el } = lu;
  const status = $('#am-status');
  const fail = (err) => lu.setStatus(status, lu.errorText(stripErrorCode(err)), 'error');

  lu.bindTabs($('.tab-group'), () => lu.setStatus(status, ''));

  // --- Open an archive -------------------------------------------------------

  const openZone = $('#am-drop');
  const unlockBox = $('#am-unlock');
  const unlockTitle = $('#am-unlock-title');
  const unlockDesc = $('#am-unlock-desc');
  const unlockInput = $('#am-unlock-password');
  const unlockShow = $('#am-unlock-show');
  const unlockSubmit = $('#am-unlock-submit');
  const unlockCancel = $('#am-unlock-cancel');
  const unlockError = $('#am-unlock-error');

  const listingBox = $('#am-listing');
  const extractButton = $('#am-extract');
  const extractFolderButton = $('#am-extract-folder');
  const confirmBox = $('#am-confirm');
  const confirmText = $('#am-confirm-text');
  const confirmGo = $('#am-confirm-go');
  const confirmCancel = $('#am-confirm-cancel');
  const searchInput = $('#am-search');
  const searchClear = $('#am-search-clear');
  const sortSelect = $('#am-sort');
  const matchCount = $('#am-match-count');
  const entriesBody = $('#am-entries');
  const emptyFilter = $('#am-empty-filter');
  const pagerBox = $('#am-pager');
  const moreNote = $('#am-more');
  const showMoreBtn = $('#am-show-more');
  const showAllBtn = $('#am-show-all');
  const collapseBtn = $('#am-collapse');

  const previewDialog = $('#am-preview');
  const previewName = $('#am-preview-name');
  const previewMeta = $('#am-preview-meta');
  const previewNotice = $('#am-preview-notice');
  const previewBody = $('#am-preview-body');
  const previewDownload = $('#am-preview-download');
  const previewClose = $('#am-preview-close');

  const extractedBox = $('#am-extracted');
  const filesBody = $('#am-files');
  const filesPager = $('#am-files-pager');
  const filesMore = $('#am-files-more');
  const filesShowMore = $('#am-files-show-more');

  bindPasswordToggle(unlockInput, unlockShow);

  const supportsDirPicker = typeof window.showDirectoryPicker === 'function';
  if (supportsDirPicker) {
    extractFolderButton.hidden = false;
    extractButton.className = 'btn btn-secondary';
  }

  let opened = null; // File handle currently inspected
  let sessionPassword = ''; // In-memory only for the current open archive
  let archiveUnlocked = false;
  let pendingAction = null;
  let currentListing = null;
  let sortedEntries = [];
  let filteredEntries = [];
  let visibleRows = INITIAL_ROWS;
  let extractedFiles = [];
  let visibleExtracted = ROW_STEP;
  let previewObjectURL = null;
  let previewEntry = null;
  let previewFullBlob = null;
  let previewTrigger = null;

  const revokePreviewURL = () => {
    if (previewObjectURL) {
      URL.revokeObjectURL(previewObjectURL);
      previewObjectURL = null;
    }
  };

  const resetPreviewState = () => {
    revokePreviewURL();
    previewEntry = null;
    previewFullBlob = null;
    previewNotice.hidden = true;
    previewNotice.textContent = '';
    previewBody.replaceChildren();
  };

  const closePreview = () => {
    if (previewDialog.open) {
      previewDialog.close();
    } else {
      resetPreviewState();
    }
  };

  previewDialog.addEventListener('close', () => {
    const trigger = previewTrigger;
    previewTrigger = null;
    resetPreviewState();
    if (trigger && trigger.isConnected) {
      trigger.focus();
    }
  });

  previewDialog.addEventListener('click', (event) => {
    if (event.target === previewDialog) {
      previewDialog.close();
    }
  });

  const resetUnlockPrompt = () => {
    unlockBox.hidden = true;
    unlockInput.value = '';
    unlockInput.type = 'password';
    unlockShow.setAttribute('aria-pressed', 'false');
    unlockError.hidden = true;
    unlockError.textContent = '';
  };

  const showUnlockPrompt = (description, { errorMessage = '', focus = true } = {}) => {
    if (!opened) return;
    unlockTitle.textContent = `Unlock ${opened.name}`;
    unlockDesc.textContent = description;
    if (errorMessage) {
      unlockError.textContent = errorMessage;
      unlockError.hidden = false;
    } else {
      unlockError.textContent = '';
      unlockError.hidden = true;
    }
    unlockBox.hidden = false;
    if (focus) {
      unlockInput.focus();
      if (errorMessage) unlockInput.select();
    }
  };

  const clearOpened = () => {
    previewTrigger = null;
    closePreview();
    sessionPassword = '';
    archiveUnlocked = false;
    pendingAction = null;
    resetUnlockPrompt();
    currentListing = null;
    sortedEntries = [];
    filteredEntries = [];
    visibleRows = INITIAL_ROWS;
    extractedFiles = [];
    visibleExtracted = ROW_STEP;
    confirmBox.hidden = true;
    listingBox.hidden = true;
    extractedBox.hidden = true;
    searchInput.value = '';
    searchClear.hidden = true;
    sortSelect.value = 'size';
    entriesBody.replaceChildren();
    filesBody.replaceChildren();
    $('#am-notices').replaceChildren();
  };

  const applyListing = (file, listing) => {
    currentListing = listing;
    archiveUnlocked = Boolean(listing.unlocked || (listing.encrypted && sessionPassword !== ''));
    sortedEntries = sortEntries(listing.entries, sortSelect.value);
    visibleRows = INITIAL_ROWS;

    $('#am-title').textContent = file.name;
    $('#am-summary').textContent = summarize(listing, lu.formatBytes);
    const listingNotices = notices(listing);
    $('#am-notices').replaceChildren(...listingNotices.map((text) => el('li', { class: 'status status-warn', text })));

    const hasFiles = listing.entries.some((entry) => !entry.isDir);
    const locked = Boolean(listing.encrypted && !archiveUnlocked);
    extractButton.disabled = locked || !hasFiles;
    extractFolderButton.disabled = locked || !hasFiles;
    listingBox.hidden = false;
    renderBrowser();

    if (locked) {
      showUnlockPrompt('Encrypted entries detected. Enter the archive password to preview or extract them. The password stays in memory for this archive only.');
    } else {
      resetUnlockPrompt();
    }
  };

  const handlePasswordFailure = (err, retryAction) => {
    const kind = classifyPasswordError(err);
    if (!kind) return false;
    pendingAction = retryAction ?? null;
    if (kind === 'wrong') {
      sessionPassword = '';
      archiveUnlocked = false;
      lu.setStatus(status, '');
      showUnlockPrompt('Enter the password for this archive. It stays in memory for this session only.', {
        errorMessage: 'Wrong password — try again.',
        focus: true,
      });
    } else {
      lu.setStatus(status, '');
      showUnlockPrompt('This archive is password-protected. Enter its password to inspect and extract its contents. The password stays in memory for this archive only.', {
        focus: true,
      });
    }
    return true;
  };

  const downloadSingleEntry = async (entry) => {
    if (!opened) return;
    lu.setStatus(status, `Extracting ${entry.name}…`);
    try {
      const args = sessionPassword
        ? [opened.name, opened, entry.name, sessionPassword]
        : [opened.name, opened, entry.name];
      const res = await lu.busy([openZone, extractButton, extractFolderButton], () =>
        lu.callWasm('archive-manager', 'extractOne', args, { timeout: SLOW_CALL }),
      );
      const blob = new Blob([res.data]);
      lu.triggerDownload(baseName(res.name), blob);
      lu.setStatus(status, `Extracted ${baseName(res.name)} (${lu.formatBytes(blob.size)}).`, 'ok');
    } catch (err) {
      if (!handlePasswordFailure(err, () => downloadSingleEntry(entry))) {
        fail(err);
      }
    }
  };

  const openPreview = async (entry, trigger = null) => {
    if (!opened) return;
    const plan = classifyPreview(entry.name);
    const requestBytes = plan.kind === 'auto' && entry.size > TEXT_PREVIEW_LIMIT
      ? TEXT_PREVIEW_LIMIT
      : plan.maxBytes;

    revokePreviewURL();
    previewEntry = entry;
    previewFullBlob = null;
    previewTrigger = trigger ?? (document.activeElement instanceof HTMLElement ? document.activeElement : null);
    previewName.textContent = entry.name;
    previewMeta.textContent = `Loading preview (${lu.formatBytes(entry.size)})…`;
    previewNotice.hidden = true;
    previewNotice.textContent = '';
    previewBody.replaceChildren();
    if (!previewDialog.open) {
      previewDialog.showModal();
    }

    try {
      const args = sessionPassword
        ? [opened.name, opened, entry.name, requestBytes, sessionPassword]
        : [opened.name, opened, entry.name, requestBytes];
      const res = await lu.busy([openZone, extractButton, extractFolderButton], () =>
        lu.callWasm('archive-manager', 'previewOne', args, { timeout: SLOW_CALL }),
      );
      if (!previewDialog.open || previewEntry !== entry) return;

      const bytes = res.data;
      const totalSize = Math.max(res.size ?? 0, entry.size ?? 0, bytes.byteLength);
      if (!res.truncated) {
        previewFullBlob = new Blob([bytes], { type: plan.mime });
      }

      let kind = plan.kind;
      let label = plan.label;
      if (kind === 'auto') {
        if (looksLikeUTF8Text(bytes)) {
          kind = 'text';
          label = 'UTF-8 text';
        } else {
          kind = 'binary';
          label = 'Binary data';
        }
      }

      previewMeta.textContent = `${label} · ${lu.formatBytes(totalSize)}`;

      if (kind === 'text') {
        const text = new TextDecoder('utf-8', { fatal: false }).decode(bytes);
        if (res.truncated) {
          previewNotice.textContent = `Showing the first ${lu.formatBytes(bytes.byteLength)} of ${lu.formatBytes(totalSize)}. Use Download file for the full contents.`;
          previewNotice.hidden = false;
        }
        previewBody.replaceChildren(el('pre', { class: 'preview-code', tabindex: '0', text }));
      } else if (kind === 'image') {
        if (res.truncated) {
          previewNotice.textContent = `This image is ${lu.formatBytes(totalSize)}, larger than the ${lu.formatBytes(IMAGE_PREVIEW_LIMIT)} inline preview limit. Use Download file to view it.`;
          previewNotice.hidden = false;
          previewBody.replaceChildren(el('p', { class: 'hint', text: 'Inline preview skipped for oversized image.' }));
        } else {
          const blob = new Blob([bytes], { type: plan.mime });
          previewFullBlob = blob;
          previewObjectURL = URL.createObjectURL(blob);
          previewBody.replaceChildren(
            el('div', { class: 'preview-frame' },
              el('img', { src: previewObjectURL, alt: entry.name }),
            ),
          );
        }
      } else if (kind === 'audio' || kind === 'video') {
        if (res.truncated) {
          previewNotice.textContent = `This media file is ${lu.formatBytes(totalSize)}, larger than the ${lu.formatBytes(MEDIA_PREVIEW_LIMIT)} inline preview limit. Use Download file to play it.`;
          previewNotice.hidden = false;
          previewBody.replaceChildren(el('p', { class: 'hint', text: 'Inline playback skipped for oversized media file.' }));
        } else {
          const blob = new Blob([bytes], { type: plan.mime });
          previewFullBlob = blob;
          previewObjectURL = URL.createObjectURL(blob);
          const mediaEl = kind === 'audio'
            ? el('audio', { class: 'preview-audio', controls: true, src: previewObjectURL })
            : el('video', { class: 'preview-video', controls: true, src: previewObjectURL });
          previewBody.replaceChildren(el('div', { class: 'preview-media' }, mediaEl));
        }
      } else if (kind === 'pdf') {
        const actions = [];
        if (!res.truncated) {
          const blob = new Blob([bytes], { type: 'application/pdf' });
          previewFullBlob = blob;
          previewObjectURL = URL.createObjectURL(blob);
          actions.push(el('button', {
            type: 'button',
            class: 'btn btn-primary',
            text: 'Open in new tab',
            on: { click: () => window.open(previewObjectURL, '_blank', 'noopener,noreferrer') },
          }));
        }
        actions.push(el('button', {
          type: 'button',
          class: 'btn btn-secondary',
          text: 'Download file',
          on: { click: () => previewDownload.click() },
        }));
        previewBody.replaceChildren(
          el('div', { class: 'preview-summary' },
            el('p', { class: 'hint', text: `PDF document (${lu.formatBytes(totalSize)}). Open it in a new browser tab or download the file directly.` }),
            el('div', { class: 'row' }, ...actions),
          ),
        );
      } else {
        const dump = formatHexDump(bytes, HEX_PREVIEW_LIMIT);
        previewBody.replaceChildren(
          el('div', { class: 'preview-summary' },
            el('p', { class: 'hint', text: `Binary file (${lu.formatBytes(totalSize)}). Showing the first ${Math.min(bytes.byteLength, HEX_PREVIEW_LIMIT)} bytes in hex and ASCII:` }),
            el('pre', { class: 'preview-code', tabindex: '0', text: dump || '(empty file)' }),
          ),
        );
      }
    } catch (err) {
      closePreview();
      if (!handlePasswordFailure(err, () => openPreview(entry, trigger))) {
        fail(err);
      }
    }
  };

  previewClose.addEventListener('click', closePreview);
  previewDownload.addEventListener('click', () => {
    if (!previewEntry) return;
    if (previewFullBlob) {
      lu.triggerDownload(baseName(previewEntry.name), previewFullBlob);
      lu.setStatus(status, `Extracted ${baseName(previewEntry.name)} (${lu.formatBytes(previewFullBlob.size)}).`, 'ok');
      return;
    }
    downloadSingleEntry(previewEntry);
  });

  const renderEntryRow = (entry) => {
    const actionCell = el('td', { class: 'cell-action' });
    const entryLocked = Boolean(entry.encrypted && !archiveUnlocked);
    if (!entry.isDir && !entryLocked) {
      actionCell.append(
        el('div', { class: 'cell-actions' },
          el('button', {
            type: 'button', class: 'btn btn-quiet', text: 'Preview', 'aria-label': `Preview ${entry.name}`,
            on: { click: (event) => openPreview(entry, event.currentTarget) },
          }),
          el('button', {
            type: 'button', class: 'btn btn-quiet', text: 'Download', 'aria-label': `Download ${entry.name}`,
            on: { click: () => downloadSingleEntry(entry) },
          }),
        ),
      );
    } else if (entryLocked) {
      actionCell.append(
        el('div', { class: 'cell-actions' },
          el('span', { class: 'entry-tag', text: 'Encrypted' }),
          el('button', {
            type: 'button', class: 'btn btn-quiet', text: 'Unlock', 'aria-label': `Unlock ${entry.name}`,
            on: { click: () => unlockInput.focus() },
          }),
        ),
      );
    }
    return el('tr', {},
      el('td', { class: 'mono', text: entry.name + (entryLocked ? ' (encrypted)' : '') }),
      el('td', { class: 'num', text: entry.isDir ? 'Folder' : lu.formatBytes(entry.size) }),
      el('td', { class: 'num', text: entry.isDir || !entry.compressedSize ? '' : lu.formatBytes(entry.compressedSize) }),
      el('td', { class: 'num', text: entry.modTime ? entry.modTime.slice(0, 16).replace('T', ' ') : '' }),
      actionCell,
    );
  };

  const renderBrowser = () => {
    if (!currentListing) return;
    const total = sortedEntries.length;
    const query = searchInput.value;
    searchClear.hidden = query.length === 0;
    filteredEntries = filterEntries(sortedEntries, query);
    const matched = filteredEntries.length;
    const shown = Math.min(visibleRows, matched);

    matchCount.textContent = query.trim() ? `${matched} / ${total}` : `${total} ${total === 1 ? 'entry' : 'entries'}`;

    const frag = document.createDocumentFragment();
    for (let i = 0; i < shown; i++) {
      frag.append(renderEntryRow(filteredEntries[i]));
    }
    entriesBody.replaceChildren(frag);
    emptyFilter.hidden = matched > 0 || total === 0;

    const remaining = matched - shown;
    const showPager = matched > INITIAL_ROWS;
    pagerBox.hidden = !showPager;
    if (showPager) {
      moreNote.textContent = `Showing ${shown} of ${matched} ${matched === 1 ? 'entry' : 'entries'}`;
      showMoreBtn.hidden = remaining <= 0;
      if (remaining > 0) {
        const nextStep = Math.min(ROW_STEP, remaining);
        showMoreBtn.textContent = `Show ${nextStep} more`;
      }
      showAllBtn.hidden = remaining <= 0;
      if (remaining > 0) {
        showAllBtn.textContent = `Show all ${matched}`;
      }
      collapseBtn.hidden = shown <= INITIAL_ROWS;
    }
  };

  searchInput.addEventListener('input', () => {
    visibleRows = INITIAL_ROWS;
    renderBrowser();
  });

  searchClear.addEventListener('click', () => {
    searchInput.value = '';
    visibleRows = INITIAL_ROWS;
    renderBrowser();
    searchInput.focus();
  });

  sortSelect.addEventListener('change', () => {
    if (!currentListing) return;
    sortedEntries = sortEntries(currentListing.entries, sortSelect.value);
    renderBrowser();
  });

  showMoreBtn.addEventListener('click', () => {
    visibleRows += ROW_STEP;
    renderBrowser();
  });

  showAllBtn.addEventListener('click', () => {
    visibleRows = filteredEntries.length;
    renderBrowser();
  });

  collapseBtn.addEventListener('click', () => {
    visibleRows = INITIAL_ROWS;
    renderBrowser();
  });

  const renderExtractedList = () => {
    const total = extractedFiles.length;
    const shown = Math.min(visibleExtracted, total);
    const frag = document.createDocumentFragment();
    for (let i = 0; i < shown; i++) {
      const file = extractedFiles[i];
      frag.append(el('tr', {},
        el('td', { class: 'mono', text: file.name }),
        el('td', { class: 'num', text: lu.formatBytes(file.blob.size) }),
        el('td', { class: 'cell-action' }, el('button', {
          type: 'button', class: 'btn btn-quiet', text: 'Save', 'aria-label': `Save ${file.name}`,
          on: { click: () => lu.triggerDownload(baseName(file.name), file.blob) },
        })),
      ));
    }
    filesBody.replaceChildren(frag);
    const remaining = total - shown;
    filesPager.hidden = total <= ROW_STEP && remaining <= 0;
    filesMore.textContent = `Showing ${shown} of ${total} extracted files`;
    filesShowMore.hidden = remaining <= 0;
    if (remaining > 0) {
      filesShowMore.textContent = `Show ${Math.min(ROW_STEP, remaining)} more`;
    }
  };

  filesShowMore.addEventListener('click', () => {
    visibleExtracted += ROW_STEP;
    renderExtractedList();
  });

  const submitUnlock = async () => {
    if (!opened) return;
    const pw = unlockInput.value;
    if (!pw) {
      unlockError.textContent = 'Enter a password to unlock this archive.';
      unlockError.hidden = false;
      unlockInput.focus();
      return;
    }
    unlockError.hidden = true;
    unlockError.textContent = '';
    lu.setStatus(status, `Unlocking ${opened.name}…`);
    try {
      const listing = await lu.busy(
        [openZone, unlockInput, unlockShow, unlockSubmit, unlockCancel, extractButton, extractFolderButton],
        () => lu.callWasm('archive-manager', 'list', [opened.name, opened, pw], { timeout: SLOW_CALL }),
      );
      sessionPassword = pw;
      const resume = pendingAction;
      pendingAction = null;
      applyListing(opened, listing);
      if (resume) {
        lu.setStatus(status, '');
        await resume();
      } else {
        lu.setStatus(status, 'Archive unlocked.', 'ok');
      }
    } catch (err) {
      if (classifyPasswordError(err) === 'wrong') {
        lu.setStatus(status, '');
        unlockError.textContent = 'Wrong password — try again.';
        unlockError.hidden = false;
        unlockInput.focus();
        unlockInput.select();
      } else {
        fail(err);
      }
    }
  };

  unlockSubmit.addEventListener('click', submitUnlock);
  unlockInput.addEventListener('keydown', (event) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      submitUnlock();
    }
  });
  unlockCancel.addEventListener('click', () => {
    opened = null;
    clearOpened();
    const strip = $('.dropzone-file', openZone);
    if (strip) {
      strip.replaceChildren();
      strip.hidden = true;
    }
    lu.setStatus(status, '');
  });

  lu.bindDropzone(openZone, $('#am-file'), async ([file]) => {
    clearOpened();
    opened = file;
    lu.setStatus(status, `Inspecting ${file.name}…`);
    try {
      const listing = await lu.busy([openZone, extractButton, extractFolderButton], () =>
        lu.callWasm('archive-manager', 'list', [file.name, file], { timeout: SLOW_CALL }),
      );
      applyListing(file, listing);
      // Reserve status notices for meaningful user actions or warnings/errors;
      // the header already displays the opened archive summary.
      lu.setStatus(status, '');
    } catch (err) {
      if (!handlePasswordFailure(err, null)) {
        opened = null;
        fail(err);
      }
    }
  });

  // runStreamingExtract iterates through all archive entries in one pass.
  const runStreamingExtract = async (onEntry) => {
    const args = sessionPassword
      ? [opened.name, opened, sessionPassword]
      : [opened.name, opened];
    const { handle } = await lu.callWasm('archive-manager', 'extractOpen', args, { timeout: SLOW_CALL });
    try {
      while (true) {
        const step = await lu.callWasm('archive-manager', 'extractNext', [handle], { timeout: SLOW_CALL });
        if (step.done) return step.skipped ?? [];
        await onEntry(step);
      }
    } finally {
      await lu.callWasm('archive-manager', 'extractClose', [handle]).catch(() => {});
    }
  };

  const runInMemoryExtract = async () => {
    confirmBox.hidden = true;
    extractedFiles = [];
    visibleExtracted = ROW_STEP;
    lu.setStatus(status, `Extracting ${opened.name}…`);
    try {
      let count = 0;
      const skipped = await lu.busy([openZone, extractButton, extractFolderButton], () =>
        runStreamingExtract((entry) => {
          if (entry.isDir) return;
          count++;
          extractedFiles.push({ name: entry.name, blob: new Blob([entry.data]) });
          if (count % 50 === 0) lu.setStatus(status, `Extracting ${count} files…`);
        }),
      );
      renderExtractedList();
      extractedBox.hidden = false;
      const skippedCount = skipped.length;
      lu.setStatus(
        status,
        `Extracted ${extractedFiles.length} file${extractedFiles.length === 1 ? '' : 's'}${skippedCount ? `; ${skippedCount} entr${skippedCount === 1 ? 'y was' : 'ies were'} left out` : ''}.`,
        skippedCount ? 'warn' : 'ok',
      );
    } catch (err) {
      if (!handlePasswordFailure(err, runInMemoryExtract)) {
        fail(err);
      }
    }
  };

  extractButton.addEventListener('click', () => {
    if (!opened || !currentListing) return;
    const files = currentListing.entries.filter((entry) => !entry.isDir);
    const totalBytes = files.reduce((sum, entry) => sum + entry.size, 0);
    if (totalBytes > WARN_EXTRACT_BYTES || files.length > WARN_EXTRACT_FILES) {
      const advice = supportsDirPicker
        ? 'Use Extract to folder or download individual files to keep browser memory low.'
        : 'Download individual files from the table above to keep browser memory low.';
      confirmText.textContent = `This archive unpacks ${files.length} files (${lu.formatBytes(totalBytes)}) into browser memory. ${advice}`;
      confirmBox.hidden = false;
      return;
    }
    runInMemoryExtract();
  });

  confirmGo.addEventListener('click', runInMemoryExtract);
  confirmCancel.addEventListener('click', () => { confirmBox.hidden = true; });

  extractFolderButton.addEventListener('click', async () => {
    if (!opened || !supportsDirPicker) return;
    confirmBox.hidden = true;
    let dirHandle;
    try {
      dirHandle = await window.showDirectoryPicker({ mode: 'readwrite' });
    } catch (err) {
      if (err?.name === 'AbortError') return;
      fail(err);
      return;
    }
    lu.setStatus(status, `Extracting ${opened.name} to ${dirHandle.name}…`);
    try {
      let count = 0;
      const skipped = await lu.busy([openZone, extractButton, extractFolderButton], () =>
        runStreamingExtract(async (entry) => {
          if (entry.isDir) return;
          await writeToDirectory(dirHandle, entry.name, entry.data);
          count++;
          if (count % 10 === 0) lu.setStatus(status, `Extracted ${count} files to ${dirHandle.name}…`);
        }),
      );
      const skippedCount = skipped.length;
      lu.setStatus(
        status,
        `Extracted ${count} file${count === 1 ? '' : 's'} to ${dirHandle.name}${skippedCount ? `; ${skippedCount} entr${skippedCount === 1 ? 'y was' : 'ies were'} left out` : ''}.`,
        skippedCount ? 'warn' : 'ok',
      );
    } catch (err) {
      if (!handlePasswordFailure(err, null)) {
        fail(err);
      }
    }
  });

  // --- Create an archive -----------------------------------------------------

  const addZone = $('#am-add-drop');
  const createButton = $('#am-create');
  const createSaveButton = $('#am-create-save');
  const clearButton = $('#am-clear');
  const formatSelect = $('#am-format');
  const levelSelect = $('#am-level');
  const levelNote = $('#am-level-note');
  const storeOption = $('option[value="store"]', levelSelect);
  const createPassword = $('#am-create-password');
  const createPasswordShow = $('#am-create-password-show');
  const passwordNote = $('#am-password-note');

  bindPasswordToggle(createPassword, createPasswordShow);

  const supportsSavePicker = typeof window.showSaveFilePicker === 'function';
  if (supportsSavePicker) createSaveButton.hidden = false;
  let queue = [];

  const syncCreateOptions = () => {
    const format = formatSelect.value;
    const isZip = format === 'zip';
    const isTar = format === 'tar';

    if (storeOption) {
      storeOption.hidden = !isZip;
      storeOption.disabled = !isZip;
    }
    if (!isZip && levelSelect.value === 'store') {
      levelSelect.value = 'default';
    }
    levelSelect.disabled = isTar;
    levelNote.hidden = !isTar;

    createPassword.disabled = !isZip;
    createPasswordShow.disabled = !isZip;
    passwordNote.hidden = isZip;
    if (!isZip) {
      createPassword.type = 'password';
      createPasswordShow.setAttribute('aria-pressed', 'false');
    }
  };

  formatSelect.addEventListener('change', syncCreateOptions);
  syncCreateOptions();

  const renderQueue = () => {
    const total = queue.reduce((sum, file) => sum + file.size, 0);
    $('#am-queue').replaceChildren(...queue.slice(0, QUEUE_ROWS).map((file) => el('tr', {},
      el('td', { class: 'mono', text: file.name }),
      el('td', { class: 'num', text: lu.formatBytes(file.size) }),
      el('td', { class: 'cell-action' }, el('button', {
        type: 'button', class: 'btn btn-quiet', text: 'Remove', 'aria-label': `Remove ${file.name}`,
        on: { click: () => { queue = queue.filter((other) => other !== file); renderQueue(); } },
      })),
    )));
    $('#am-queue-summary').textContent = `${queue.length} file${queue.length === 1 ? '' : 's'}, ${lu.formatBytes(total)}`
      + (queue.length > QUEUE_ROWS ? `. Showing the first ${QUEUE_ROWS}.` : '');
    $('#am-queue-box').hidden = queue.length === 0;
    createButton.disabled = queue.length === 0;
    createSaveButton.disabled = queue.length === 0;
    clearButton.disabled = queue.length === 0;
  };

  lu.bindDropzone(addZone, $('#am-add-file'), (files) => {
    queue = [...queue, ...files];
    renderQueue();
    lu.setStatus(status, '');
  });

  clearButton.addEventListener('click', () => {
    queue = [];
    createPassword.value = '';
    createPassword.type = 'password';
    createPasswordShow.setAttribute('aria-pressed', 'false');
    renderQueue();
    lu.setStatus(status, '');
  });

  const validatePack = () => {
    const format = formatSelect.value;
    const info = FORMATS[format];
    if (info.single && queue.length !== 1) {
      fail(new Error(`A ${info.label} file holds exactly one file. Choose ZIP or TAR.${info.extension.toUpperCase()} to pack several.`));
      return null;
    }
    const level = format === 'tar' ? 'store' : levelSelect.value;
    const password = format === 'zip' ? createPassword.value : '';
    return {
      format,
      info,
      options: { level, password },
      name: archiveFileName($('#am-name').value, format, queue[0].name),
    };
  };

  createButton.addEventListener('click', async () => {
    const spec = validatePack();
    if (!spec) return;
    lu.setStatus(status, `Packing ${queue.length} file${queue.length === 1 ? '' : 's'}…`);
    try {
      const chunks = [];
      const result = await lu.busy(
        [addZone, createButton, createSaveButton, clearButton, formatSelect, levelSelect, createPassword, createPasswordShow],
        () => lu.callWasm('archive-manager', 'create', [spec.format, queue, spec.options], {
          timeout: SLOW_CALL,
          onChunk: (chunk) => chunks.push(chunk),
        }),
      );
      const blob = new Blob(chunks, { type: spec.info.mime });
      lu.triggerDownload(spec.name, blob);
      const encryptedTag = spec.options.password ? 'AES-256 encrypted, ' : '';
      lu.setStatus(status, `Created ${spec.name} (${encryptedTag}${lu.formatBytes(result.totalBytes ?? blob.size)}).`, 'ok');
    } catch (err) {
      fail(err);
    }
  });

  createSaveButton.addEventListener('click', async () => {
    if (!supportsSavePicker) return;
    const spec = validatePack();
    if (!spec) return;
    let fileHandle;
    try {
      fileHandle = await window.showSaveFilePicker({ suggestedName: spec.name });
    } catch (err) {
      if (err?.name === 'AbortError') return;
      fail(err);
      return;
    }
    lu.setStatus(status, `Streaming ${queue.length} file${queue.length === 1 ? '' : 's'} to ${fileHandle.name}…`);
    const writable = await fileHandle.createWritable();
    let writeChain = Promise.resolve();
    let writeErr = null;
    try {
      const result = await lu.busy(
        [addZone, createButton, createSaveButton, clearButton, formatSelect, levelSelect, createPassword, createPasswordShow],
        () => lu.callWasm('archive-manager', 'create', [spec.format, queue, spec.options], {
          timeout: SLOW_CALL,
          onChunk: (chunk) => {
            writeChain = writeChain.then(() => writable.write(chunk)).catch((err) => { writeErr ??= err; });
          },
        }),
      );
      await writeChain;
      if (writeErr) throw writeErr;
      await writable.close();
      const encryptedTag = spec.options.password ? 'AES-256 encrypted, ' : '';
      lu.setStatus(status, `Created ${fileHandle.name} (${encryptedTag}${lu.formatBytes(result.totalBytes)}).`, 'ok');
    } catch (err) {
      await writable.abort().catch(() => {});
      fail(err);
    }
  });
}
