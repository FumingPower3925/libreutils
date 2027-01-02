// LibreUtils core: the helpers every page shares, the bridge to the Go
// WebAssembly workers, the theme switch and the service worker registration.
// Each tool is a module of its own that receives these helpers as `lu`.

const assets = JSON.parse(document.getElementById('lu-assets').textContent);

export const $ = (selector, root = document) => root.querySelector(selector);
export const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

export const MiB = 1024 * 1024;

// el builds a DOM node. Text always goes in as text, never as markup.
export function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (value === false || value == null) continue;
    if (key === 'class') node.className = value;
    else if (key === 'text') node.textContent = value;
    else if (key === 'on') for (const [type, handler] of Object.entries(value)) node.addEventListener(type, handler);
    else if (key === 'data') Object.assign(node.dataset, value);
    else node.setAttribute(key, value === true ? '' : value);
  }
  node.append(...children.flat().filter((child) => child != null && child !== false));
  return node;
}

export function formatBytes(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < MiB) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * MiB) return `${(bytes / MiB).toFixed(2)} MB`;
  return `${(bytes / (1024 * MiB)).toFixed(2)} GB`;
}

export function triggerDownload(filename, data, type = 'application/octet-stream') {
  const url = URL.createObjectURL(data instanceof Blob ? data : new Blob([data], { type }));
  const link = el('a', { href: url, download: filename, hidden: true });
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

export async function copyText(text, button) {
  if (!text) return;
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    // No clipboard permission: fall back to selecting a hidden field.
    const field = el('textarea', { class: 'sr-only', readonly: true });
    field.value = text;
    document.body.append(field);
    field.select();
    document.execCommand('copy');
    field.remove();
  }
  if (!button) return;
  // Remember the label once, so that a second click cannot store "Copied".
  button.dataset.origLabel ??= button.textContent;
  button.textContent = 'Copied';
  button.classList.add('copied');
  clearTimeout(button.copyTimer);
  button.copyTimer = setTimeout(() => {
    button.textContent = button.dataset.origLabel;
    button.classList.remove('copied');
  }, 1400);
}

// setStatus writes a message into a status area. Errors go to the assertive
// live region, everything else to the polite one; both stay rendered.
export function setStatus(area, message = '', kind = 'info') {
  if (!area) return;
  const [polite, alert] = area.children;
  const isError = kind === 'error' && message !== '';
  polite.className = `status status-${isError ? 'info' : kind}`;
  polite.textContent = isError ? '' : message;
  alert.textContent = isError ? message : '';
}

// errorText turns whatever was thrown into one sentence for the user.
export function errorText(err) {
  const text = String(err?.message ?? err ?? '').trim() || 'Something went wrong';
  return text.charAt(0).toUpperCase() + text.slice(1) + (/[.!?…]$/.test(text) ? '' : '.');
}

// A dropzone is not a form control, so it is switched off through
// aria-disabled; bindDropzone honours that.
const isOff = (control) => ('disabled' in control ? control.disabled : control.getAttribute('aria-disabled') === 'true');
function switchOff(control, off) {
  if ('disabled' in control) control.disabled = off;
  else if (off) control.setAttribute('aria-disabled', 'true');
  else control.removeAttribute('aria-disabled');
}

// busy runs task with the given controls switched off, so that a slow
// operation cannot be started twice, and puts them back as they were.
export async function busy(controls, task) {
  const list = [controls].flat().filter(Boolean);
  const before = list.map(isOff);
  for (const control of list) switchOff(control, true);
  try {
    return await task();
  } finally {
    list.forEach((control, i) => switchOff(control, before[i]));
  }
}

export function bindDropzone(zone, input, onFiles) {
  // The foot of the zone names what was chosen last, and how large it is.
  const strip = $('.dropzone-file', zone);
  const take = (files) => {
    if (strip) {
      const total = files.reduce((sum, file) => sum + file.size, 0);
      strip.replaceChildren(
        el('span', { class: 'dropzone-file-name', text: files.length === 1 ? files[0].name : `${files.length} files` }),
        el('span', { class: 'dropzone-file-size', text: formatBytes(total) }),
      );
      strip.hidden = false;
    }
    onFiles(files);
  };
  const open = () => {
    if (!isOff(zone)) input.click();
  };
  zone.addEventListener('click', (event) => {
    // The click this sends to the input bubbles back up to the zone.
    if (event.target === input) return;
    open();
  });
  zone.addEventListener('keydown', (event) => {
    if (event.target !== zone || (event.key !== 'Enter' && event.key !== ' ')) return;
    event.preventDefault();
    open();
  });

  // dragenter and dragleave also fire for every child element, so count them.
  let depth = 0;
  const leave = () => {
    depth = 0;
    zone.classList.remove('dragover');
  };
  zone.addEventListener('dragenter', (event) => {
    event.preventDefault();
    depth++;
    zone.classList.add('dragover');
  });
  zone.addEventListener('dragover', (event) => event.preventDefault());
  zone.addEventListener('dragleave', () => {
    if (--depth <= 0) leave();
  });
  zone.addEventListener('drop', (event) => {
    event.preventDefault();
    leave();
    const files = Array.from(event.dataTransfer?.files ?? []);
    if (files.length && !isOff(zone)) take(input.multiple ? files : files.slice(0, 1));
  });
  input.addEventListener('change', () => {
    const files = Array.from(input.files ?? []);
    // Reset, so that choosing the same file again fires another change.
    input.value = '';
    if (files.length) take(files);
  });
}

export function bindTabs(group, onChange) {
  const tabs = $$('[role="tab"]', group);
  const select = (tab, focus) => {
    for (const other of tabs) {
      const selected = other === tab;
      other.setAttribute('aria-selected', String(selected));
      other.tabIndex = selected ? 0 : -1;
      document.getElementById(other.getAttribute('aria-controls')).hidden = !selected;
    }
    if (focus) tab.focus();
    onChange?.(document.getElementById(tab.getAttribute('aria-controls')));
  };
  tabs.forEach((tab, index) => {
    tab.addEventListener('click', () => select(tab, false));
    tab.addEventListener('keydown', (event) => {
      const move = { ArrowRight: index + 1, ArrowLeft: index - 1, Home: 0, End: tabs.length - 1 }[event.key];
      if (move === undefined) return;
      event.preventDefault();
      select(tabs[(move + tabs.length) % tabs.length], true);
    });
  });
}

// readFile returns the bytes of a file, refusing files too large to process
// in memory before reading them.
export async function readFile(file, maxBytes) {
  if (maxBytes && file.size > maxBytes) {
    throw new Error(`${file.name} is ${formatBytes(file.size)}; the limit for this tool is ${formatBytes(maxBytes)}.`);
  }
  return new Uint8Array(await file.arrayBuffer());
}

// --- Go WebAssembly workers ---------------------------------------------------
//
// Each module runs in a worker of its own, started on first use. A worker
// that crashes, hangs or is cancelled is thrown away; the next call starts a
// fresh one.

const workers = new Map();
let nextCall = 1;
const DEFAULT_TIMEOUT = 120_000;

function discardWorker(module, entry, reason) {
  if (workers.get(module) === entry) workers.delete(module);
  entry.worker.terminate();
  for (const call of entry.calls.values()) call.reject(new Error(reason));
  entry.calls.clear();
}

function startWorker(module) {
  const entry = { worker: new Worker(assets.worker), calls: new Map() };
  entry.worker.onmessage = ({ data }) => {
    if (data.fatal || data.id == null) {
      discardWorker(module, entry, data.error || 'The WebAssembly module stopped unexpectedly. Try again.');
      return;
    }
    if (data.streamChunk) {
      entry.calls.get(data.id)?.onChunk?.(data.chunk);
      return;
    }
    const call = entry.calls.get(data.id);
    if (!call) return;
    if (data.progress) {
      // The worker is alive and working on a long call: give it more time.
      call.rearm();
      call.onProgress?.(...data.progress);
      return;
    }
    entry.calls.delete(data.id);
    if (data.ok) call.resolve(data.result);
    else call.reject(new Error(data.error || 'The operation failed.'));
  };
  entry.worker.onerror = (event) => {
    event.preventDefault?.();
    discardWorker(module, entry, 'The WebAssembly module crashed. Try again; a very large file may need more memory than this browser allows.');
  };
  entry.worker.onmessageerror = () => discardWorker(module, entry, 'A result could not be received from the WebAssembly module.');
  workers.set(module, entry);
  return entry;
}

// callWasm runs one action of a Go WebAssembly module and resolves with its
// result. Options: transfer (buffers to hand over instead of copying),
// timeout in milliseconds, signal (an AbortSignal; aborting stops the
// worker, since a running call cannot be interrupted any other way), and
// onChunk (called with each streamed Uint8Array output chunk).
//
// With stream, { blob, update, final, abort, pieceSize }, the call starts a
// run on the module and the worker reads the blob itself, piece by piece, so
// a file of any size is handed over without being read here or copied. See
// stream in wasm-worker.js. Then onProgress(done, total) reports each piece,
// and timeout is the longest the worker may go without finishing one.
export function callWasm(module, action, args = [], { transfer = [], timeout = DEFAULT_TIMEOUT, signal, onChunk, stream, onProgress } = {}) {
  return new Promise((resolve, reject) => {
    const asset = assets.wasm?.[module];
    if (!asset?.url || !asset?.exec) throw new Error(`This page does not load the module "${module}".`);
    if (signal?.aborted) throw new DOMException('Cancelled.', 'AbortError');

    const entry = workers.get(module) ?? startWorker(module);
    const id = nextCall++;
    const settle = (finish) => (value) => {
      clearTimeout(watchdog);
      signal?.removeEventListener('abort', onAbort);
      finish(value);
    };
    const onAbort = () => {
      entry.calls.delete(id);
      discardWorker(module, entry, 'Stopped because another operation was cancelled.');
      settle(reject)(new DOMException('Cancelled.', 'AbortError'));
    };
    const arm = () => setTimeout(() => {
      discardWorker(module, entry, `The operation did not finish within ${Math.round(timeout / 1000)} seconds and was stopped.`);
    }, timeout);
    let watchdog = arm();
    const rearm = () => {
      clearTimeout(watchdog);
      watchdog = arm();
    };
    signal?.addEventListener('abort', onAbort, { once: true });

    entry.calls.set(id, { resolve: settle(resolve), reject: settle(reject), rearm, onProgress, onChunk });
    try {
      entry.worker.postMessage({ id, module, action, args, stream, wasm: asset.url, exec: asset.exec }, transfer);
    } catch (err) {
      entry.calls.delete(id);
      settle(reject)(err);
    }
  });
}

// --- Theme --------------------------------------------------------------------

function initTheme() {
  const button = $('#theme-toggle');
  if (!button) return;
  const root = document.documentElement;
  const system = matchMedia('(prefers-color-scheme: dark)');
  const isDark = () => (root.dataset.theme ? root.dataset.theme === 'dark' : system.matches);
  const sync = () => {
    const label = isDark() ? 'Switch to light theme' : 'Switch to dark theme';
    button.setAttribute('aria-label', label);
    button.setAttribute('title', label);
  };
  sync();
  system.addEventListener('change', sync);
  button.addEventListener('click', () => {
    root.dataset.theme = isDark() ? 'light' : 'dark';
    try {
      localStorage.setItem('libreutils-theme', root.dataset.theme);
    } catch {
      // Storage is disabled: the choice lasts for this page only.
    }
    sync();
  });
}

// --- Recently used tools and the quick search -----------------------------------

// The last six tools opened, newest first, as slugs in localStorage. They
// never leave the device; the home page has a Clear button.
const RECENT_KEY = 'libreutils-recent';
const recent = {
  get() {
    try {
      const list = JSON.parse(localStorage.getItem(RECENT_KEY));
      return list.filter((slug, i) => typeof slug === 'string' && /^[a-z0-9-]{1,64}$/.test(slug) && list.indexOf(slug) === i).slice(0, 6);
    } catch {
      return [];
    }
  },
  set(list) {
    try {
      if (list.length) localStorage.setItem(RECENT_KEY, JSON.stringify(list.slice(0, 6)));
      else localStorage.removeItem(RECENT_KEY);
    } catch {
      // Storage is disabled: nothing is remembered.
    }
  },
  add: (slug) => recent.set([slug, ...recent.get().filter((other) => other !== slug)]),
  clear: () => recent.set([]),
};

// The palette is a script of its own, fetched on the first Ctrl+K or Cmd+K.
let palette;
function openPalette() {
  palette ??= import(assets.palette).then((module) => module.createPalette(lu, assets.index));
  palette.then((open) => open()).catch((err) => {
    palette = undefined;
    console.error(err);
  });
}

// typing reports whether a key press belongs to a field that takes text.
const typing = (target) => target instanceof Element
  && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName));

function initPalette() {
  $('#palette-open')?.addEventListener('click', openPalette);
  // Ctrl+K and Cmd+K open the finder from anywhere, a field included; the
  // plain / key does too, but never takes the key from a field being typed in.
  document.addEventListener('keydown', (event) => {
    if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 'k') {
      event.preventDefault();
      openPalette();
    } else if (event.key === '/' && !event.ctrlKey && !event.metaKey && !event.altKey && !typing(event.target) && !$('dialog[open]')) {
      event.preventDefault();
      openPalette();
    }
  });
  if (assets.tool) recent.add(assets.tool);
}

// --- The split shell: tool list and statusline ------------------------------------

const SIDE_KEY = 'libreutils-sidebar';
const root = document.documentElement;
const narrow = matchMedia('(max-width: 59.9375rem)');

// The statusline names the mode: NORMAL, INSERT while a field has the focus,
// FIND while the finder is open. The layout segment names the split.
function setMode(mode) {
  const cell = $('#sl-mode');
  if (cell) cell.textContent = mode;
}

function syncLayout() {
  const cell = $('#sl-layout');
  if (cell) cell.textContent = root.dataset.side === 'collapsed' ? 'COMPACT' : 'SPLIT';
  const collapse = $('#side-collapse');
  const expand = $('#side-expand');
  const collapsed = root.dataset.side === 'collapsed' && !narrow.matches;
  collapse?.setAttribute('aria-expanded', String(!collapsed));
  expand?.setAttribute('aria-expanded', String(!collapsed));
}

function setSide(collapsed) {
  if (collapsed) root.dataset.side = 'collapsed';
  else delete root.dataset.side;
  try {
    if (collapsed) localStorage.setItem(SIDE_KEY, 'collapsed');
    else localStorage.removeItem(SIDE_KEY);
  } catch {
    // Storage is disabled: the choice lasts for this page only.
  }
  syncLayout();
  if (!collapsed) centerCurrent();
}

// centerCurrent scrolls the list, not the page, so that the tool of this page is in view.
function centerCurrent() {
  const list = $('#side-list');
  const current = list && $('[aria-current="page"]', list);
  if (!current || !list.clientHeight) return;
  list.scrollTop = Math.max(0, current.offsetTop - (list.clientHeight - current.offsetHeight) / 2);
}

function setDrawer(open) {
  const toggle = $('#nav-toggle');
  if (open) root.dataset.drawer = 'open';
  else delete root.dataset.drawer;
  const scrim = $('#scrim');
  if (scrim) scrim.hidden = !open;
  toggle?.setAttribute('aria-expanded', String(open));
  // The open drawer is modal: what lies behind it can neither be reached with Tab nor clicked.
  for (const behind of [$('.shell-main'), $('#statusline')]) if (behind) behind.inert = open;
  if (open) centerCurrent();
}

function initSidebar() {
  const list = $('#side-list');
  if (!list) return;
  const rows = $$('.side-item', list);
  const filter = $('#side-filter');
  const buttons = $$('.side-cat');
  const empty = $('#side-empty');
  const count = $('#side-count');
  let category = 'all';

  // A row is searched by its number, name and category at once, and by the
  // description and keywords too once the list of the finder has arrived.
  const texts = new Map(rows.map((row) => [row, `${row.textContent} ${row.dataset.category}`.toLowerCase()]));
  let loading = null;
  const enrich = () => {
    loading ??= fetch(assets.index).then((response) => response.json()).then((tools) => {
      const bySlug = new Map(tools.map((tool) => [tool.path, `${tool.description} ${tool.keywords.join(' ')} ${tool.category}`.toLowerCase()]));
      for (const row of rows) texts.set(row, `${texts.get(row)} ${bySlug.get($('a', row).getAttribute('href')) ?? ''}`);
      apply();
    }).catch(() => {
      // The list stays as it is: names only.
    });
  };
  const apply = () => {
    const words = filter.value.toLowerCase().split(/\s+/).filter(Boolean);
    let shown = 0;
    for (const row of rows) {
      const match = (category === 'all' || row.dataset.category === category)
        && words.every((word) => texts.get(row).includes(word));
      row.hidden = !match;
      if (match) shown++;
    }
    empty.hidden = shown > 0;
    count.textContent = String(shown);
    for (const button of buttons) button.setAttribute('aria-pressed', String(button.dataset.category === category));
  };
  for (const button of buttons) {
    button.addEventListener('click', () => {
      category = button.dataset.category;
      apply();
    });
  }
  filter.addEventListener('input', () => {
    enrich();
    apply();
  });

  const visibleRows = () => $$('.side-item:not([hidden]) .side-row', list);
  const move = (from, step) => {
    const all = visibleRows();
    const at = all.indexOf(from);
    (all[at < 0 ? (step > 0 ? 0 : all.length - 1) : Math.min(all.length - 1, Math.max(0, at + step))])?.focus();
  };
  filter.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      if (filter.value) {
        filter.value = '';
        apply();
      } else {
        filter.blur();
      }
      event.preventDefault();
    } else if (event.key === 'ArrowDown') {
      event.preventDefault();
      move(null, 1);
    } else if (event.key === 'Enter') {
      visibleRows()[0]?.click();
    }
  });
  // j and k (and the arrow keys) move through the rows; Enter opens the one in focus.
  list.addEventListener('keydown', (event) => {
    const row = event.target.closest?.('.side-row');
    if (!row || event.ctrlKey || event.metaKey || event.altKey) return;
    const step = { j: 1, ArrowDown: 1, k: -1, ArrowUp: -1 }[event.key];
    if (step === undefined) return;
    event.preventDefault();
    move(row, step);
  });

  $('#side-collapse')?.addEventListener('click', () => setSide(true));
  $('#side-expand')?.addEventListener('click', () => {
    setSide(false);
    filter.focus();
  });
  $('#nav-toggle')?.addEventListener('click', () => {
    const open = root.dataset.drawer !== 'open';
    setDrawer(open);
    if (open) filter.focus();
  });
  $('#scrim')?.addEventListener('click', () => {
    setDrawer(false);
    $('#nav-toggle')?.focus();
  });
  narrow.addEventListener('change', () => {
    setDrawer(false);
    syncLayout();
  });
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && root.dataset.drawer === 'open' && !$('dialog[open]')) {
      setDrawer(false);
      $('#nav-toggle')?.focus();
    } else if (event.key === 'b' && !event.ctrlKey && !event.metaKey && !event.altKey && !typing(event.target) && !$('dialog[open]')) {
      event.preventDefault();
      if (narrow.matches) setDrawer(root.dataset.drawer !== 'open');
      else setSide(root.dataset.side !== 'collapsed');
    }
  });
  // Following a link from the drawer loads another page; an in-page jump should close it.
  list.addEventListener('click', (event) => {
    if (event.target.closest?.('.side-row') && narrow.matches) setDrawer(false);
  });
  document.addEventListener('focusin', (event) => typing(event.target) && setMode('INSERT'));
  document.addEventListener('focusout', (event) => typing(event.target) && !$('dialog[open]') && setMode('NORMAL'));
  syncLayout();
  centerCurrent();
}

// --- Service worker -------------------------------------------------------------

function showUpdateToast(registration) {
  const toast = $('#update-toast');
  if (!toast || !toast.hidden) return;
  toast.hidden = false;
  $('#update-status').textContent = 'A new version of this site is ready. Choose Reload to use it.';
  $('button', toast).addEventListener('click', () => {
    registration.waiting?.postMessage({ type: 'SKIP_WAITING' });
  }, { once: true });
}

function initServiceWorker() {
  if (!('serviceWorker' in navigator) || !window.isSecureContext) return;
  const hadController = Boolean(navigator.serviceWorker.controller);
  // A new version has taken over: load the pages that belong to it.
  let reloading = false;
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (!hadController || reloading) return;
    reloading = true;
    location.reload();
  });
  navigator.serviceWorker.register('/sw.js').then((registration) => {
    const watch = (worker) => worker?.addEventListener('statechange', () => {
      if (worker.state === 'installed' && navigator.serviceWorker.controller) showUpdateToast(registration);
    });
    if (registration.waiting && navigator.serviceWorker.controller) showUpdateToast(registration);
    watch(registration.installing);
    registration.addEventListener('updatefound', () => watch(registration.installing));
  }).catch(() => {
    // Offline support is an extra; the tools work without it.
  });
}

// --- Start ----------------------------------------------------------------------

export const lu = {
  $, $$, el, MiB, formatBytes, triggerDownload, copyText, setStatus, errorText, busy, bindDropzone, bindTabs, readFile, callWasm, recent, setMode,
  // data returns the address of a file the current tool published.
  data: (name) => assets.data?.[name] ?? (() => { throw new Error(`Unknown data file "${name}".`); })(),
};

initTheme();
initPalette();
initSidebar();
initServiceWorker();
document.addEventListener('click', (event) => {
  const button = event.target.closest?.('[data-copy-target]');
  if (!button) return;
  const target = document.getElementById(button.dataset.copyTarget);
  if (target) copyText('value' in target ? target.value : target.textContent, button);
});

const syncMCP = (m) => ((document.modelContext?.registerTool || window.toolManager?.registerTool || navigator.modelContext?.registerTool)
  ? import(assets.palette).then((p) => p.registerWebMCP(assets, m, lu)).catch(() => {})
  : undefined);

// Load the script of this page, if it has one. `ready` lets tests wait for it.
export const ready = assets.module
  ? import(assets.module).then((m) => Promise.resolve(m.init(lu)).then(() => syncMCP(m))).catch((err) => {
    console.error(err);
    setStatus($('.status-area'), `This tool could not start. ${errorText(err)}`, 'error');
  })
  : Promise.resolve(syncMCP(null));
window.libreutils = { lu, ready };
