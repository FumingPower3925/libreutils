(() => {
  'use strict';

  /* ---------- Utilities ---------- */
  const $ = (sel, root = document) => root.querySelector(sel);
  const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

  function formatBytes(n) {
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
    return `${(n / (1024 * 1024)).toFixed(2)} MB`;
  }

  function escapeHTML(str) {
    return String(str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function triggerDownload(filename, bytes, mime = 'application/octet-stream') {
    const blob = new Blob([bytes], { type: mime });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  async function copyText(text, btn) {
    if (!text) return;
    try {
      await navigator.clipboard.writeText(text);
      if (btn) {
        const orig = btn.textContent;
        btn.textContent = 'Copied';
        setTimeout(() => { btn.textContent = orig; }, 1400);
      }
    } catch {
      const ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      document.execCommand('copy');
      ta.remove();
    }
  }

  function setStatus(el, msg, kind = 'info') {
    if (!el) return;
    el.textContent = msg;
    el.className = `status status-${kind}`;
    el.classList.remove('hidden');
  }

  function bindDropzone(zoneEl, inputEl, onFiles) {
    if (!zoneEl || !inputEl) return;
    zoneEl.addEventListener('click', () => inputEl.click());
    zoneEl.addEventListener('keydown', (e) => {
      if (e.key === 'Enter' || e.key === ' ') {
        e.preventDefault();
        inputEl.click();
      }
    });
    zoneEl.addEventListener('dragover', (e) => {
      e.preventDefault();
      zoneEl.classList.add('dragover');
    });
    zoneEl.addEventListener('dragleave', () => zoneEl.classList.remove('dragover'));
    zoneEl.addEventListener('drop', (e) => {
      e.preventDefault();
      zoneEl.classList.remove('dragover');
      if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files.length) {
        onFiles(Array.from(e.dataTransfer.files));
      }
    });
    inputEl.addEventListener('change', () => {
      if (inputEl.files && inputEl.files.length) {
        onFiles(Array.from(inputEl.files));
      }
    });
  }

  function bindTabs(container) {
    if (!container) return;
    const btns = $$('[role="tab"]', container);
    const panels = $$('[role="tabpanel"]', container);
    if (!btns.length) return;

    const activate = (btn, moveFocus = false) => {
      const target = btn.getAttribute('aria-controls');
      btns.forEach((b) => {
        const selected = b === btn;
        b.setAttribute('aria-selected', String(selected));
        b.setAttribute('tabindex', selected ? '0' : '-1');
      });
      panels.forEach((p) => p.classList.toggle('hidden', p.id !== target));
      if (moveFocus) btn.focus();
    };

    const initial = btns.find((b) => b.getAttribute('aria-selected') === 'true') || btns[0];
    activate(initial, false);

    btns.forEach((btn, idx) => {
      btn.addEventListener('click', () => activate(btn, false));
      btn.addEventListener('keydown', (e) => {
        let nextIdx = -1;
        switch (e.key) {
          case 'ArrowRight':
            nextIdx = (idx + 1) % btns.length;
            break;
          case 'ArrowLeft':
            nextIdx = (idx - 1 + btns.length) % btns.length;
            break;
          case 'Home':
            nextIdx = 0;
            break;
          case 'End':
            nextIdx = btns.length - 1;
            break;
          default:
            return;
        }
        e.preventDefault();
        activate(btns[nextIdx], true);
      });
    });
  }

  /* ---------- Lazy WASM Worker Pool ---------- */
  const workers = new Map();
  let nextReqId = 1;

  function teardownWorker(moduleName, entry, reason) {
    const err = new Error(reason || 'WASM worker terminated');
    for (const p of entry.pending.values()) p.reject(err);
    entry.pending.clear();
    try {
      entry.worker.terminate();
    } catch {
      // ignore termination errors
    }
    if (workers.get(moduleName) === entry) {
      workers.delete(moduleName);
    }
  }

  function callWasm(moduleName, action, args = [], transfers = []) {
    let entry = workers.get(moduleName);
    if (!entry) {
      const worker = new Worker('/assets/wasm-worker.js');
      const pending = new Map();
      entry = { worker, pending };
      worker.onmessage = (e) => {
        const { id, ok, result, error } = e.data || {};
        // Fatal unkeyed worker/init error: reject all pending calls and allow respawn.
        if (id === null || id === undefined) {
          teardownWorker(moduleName, entry, error || 'WASM worker initialization failed');
          return;
        }
        const p = pending.get(id);
        if (!p) return;
        pending.delete(id);
        if (ok) p.resolve(result);
        else p.reject(new Error(error || 'WASM error'));
      };
      worker.onerror = (err) => {
        teardownWorker(moduleName, entry, err.message || 'Worker error');
      };
      workers.set(moduleName, entry);
    }

    const id = nextReqId++;
    return new Promise((resolve, reject) => {
      entry.pending.set(id, { resolve, reject });
      entry.worker.postMessage({ id, module: moduleName, action, args }, transfers);
    });
  }

  // Expose helper for programmatic verification and tests.
  window.LibreUtils = { callWasm };

  /* ---------- Theme Toggle & Service Worker ---------- */
  function initTheme() {
    const root = document.documentElement;
    const saved = localStorage.getItem('libreutils-theme');
    if (saved === 'dark') root.classList.add('lu-theme-dark');
    if (saved === 'light') root.classList.add('lu-theme-light');

    const btn = $('#theme-toggle');
    if (!btn) return;
    const isDark = () =>
      root.classList.contains('lu-theme-dark') ||
      (!root.classList.contains('lu-theme-light') &&
        window.matchMedia('(prefers-color-scheme: dark)').matches);

    const syncLabel = () => {
      const dark = isDark();
      btn.textContent = dark ? 'Light mode' : 'Dark mode';
      btn.setAttribute('aria-pressed', String(dark));
    };
    syncLabel();

    btn.addEventListener('click', () => {
      const nextDark = !isDark();
      root.classList.toggle('lu-theme-dark', nextDark);
      root.classList.toggle('lu-theme-light', !nextDark);
      localStorage.setItem('libreutils-theme', nextDark ? 'dark' : 'light');
      syncLabel();
    });
  }

  function initServiceWorker() {
    if ('serviceWorker' in navigator && location.protocol !== 'file:') {
      navigator.serviceWorker.register('/sw.js').catch(() => {});
    }
  }

  function initCopyButtons() {
    $$('[data-copy-target]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const target = $(btn.getAttribute('data-copy-target'));
        if (!target) return;
        const val = 'value' in target ? target.value : target.textContent;
        copyText(val, btn);
      });
    });
  }

  /* ---------- Home Catalog Filter ---------- */
  function initHome() {
    const search = $('#tool-search');
    const cards = $$('.tool-card');
    const catBtns = $$('.category-btn');
    const empty = $('#tools-empty');
    if (!cards.length) return;

    let activeCat = 'all';
    const apply = () => {
      const q = (search ? search.value : '').trim().toLowerCase();
      let shown = 0;
      cards.forEach((card) => {
        const cat = card.dataset.category || '';
        const text = (card.dataset.search || '').toLowerCase();
        const matchCat = activeCat === 'all' || cat === activeCat;
        const matchQuery = !q || text.includes(q);
        const visible = matchCat && matchQuery;
        card.classList.toggle('hidden', !visible);
        if (visible) shown++;
      });
      if (empty) empty.classList.toggle('hidden', shown > 0);
    };

    if (search) search.addEventListener('input', apply);
    catBtns.forEach((btn) => {
      btn.addEventListener('click', () => {
        activeCat = btn.dataset.category || 'all';
        catBtns.forEach((b) => {
          b.classList.toggle('active', b === btn);
          b.setAttribute('aria-pressed', String(b === btn));
        });
        apply();
      });
    });
  }

  /* ---------- Tool 1: Text Encoder (0-WASM) ---------- */
  function initTextEncoder() {
    const modeEl = $('#te-mode');
    const inputEl = $('#te-input');
    const outputEl = $('#te-output');
    const statusEl = $('#te-status');

    const toB64 = (str) => {
      const bytes = new TextEncoder().encode(str);
      let bin = '';
      bytes.forEach((b) => { bin += String.fromCharCode(b); });
      return btoa(bin);
    };
    const fromB64 = (b64) => {
      const bin = atob(b64.trim());
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      return new TextDecoder().decode(bytes);
    };

    const codecs = {
      base64: {
        enc: toB64,
        dec: fromB64,
      },
      base64url: {
        enc: (s) => toB64(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''),
        dec: (s) => {
          let t = s.trim().replace(/-/g, '+').replace(/_/g, '/');
          while (t.length % 4) t += '=';
          return fromB64(t);
        },
      },
      url: {
        enc: (s) => encodeURIComponent(s),
        dec: (s) => decodeURIComponent(s),
      },
      html: {
        enc: (s) => escapeHTML(s),
        dec: (s) => {
          const doc = new DOMParser().parseFromString(s, 'text/html');
          return doc.documentElement.textContent || '';
        },
      },
      hex: {
        enc: (s) => Array.from(new TextEncoder().encode(s)).map((b) => b.toString(16).padStart(2, '0')).join(''),
        dec: (s) => {
          const clean = s.replace(/\s+/g, '');
          if (clean.length % 2 !== 0 || !/^[0-9a-fA-F]*$/.test(clean)) throw new Error('Invalid hex input');
          const bytes = new Uint8Array(clean.length / 2);
          for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16);
          return new TextDecoder().decode(bytes);
        },
      },
      unicode: {
        enc: (s) => Array.from(s).map((ch) => {
          const cp = ch.codePointAt(0);
          return cp <= 0xFFFF ? `\\u${cp.toString(16).padStart(4, '0')}` : `\\u{${cp.toString(16)}}`;
        }).join(''),
        dec: (s) => s
          .replace(/\\u\{([0-9a-fA-F]+)\}/g, (_, h) => String.fromCodePoint(parseInt(h, 16)))
          .replace(/\\U([0-9a-fA-F]{8})/g, (_, h) => String.fromCodePoint(parseInt(h, 16)))
          .replace(/\\u([0-9a-fA-F]{4})/g, (_, h) => String.fromCharCode(parseInt(h, 16))),
      },
    };

    const run = (dir) => {
      try {
        const mode = modeEl.value;
        outputEl.value = codecs[mode][dir](inputEl.value);
        setStatus(statusEl, `${dir === 'enc' ? 'Encoded' : 'Decoded'} with ${mode}.`, 'ok');
      } catch (err) {
        setStatus(statusEl, err.message || 'Conversion failed', 'error');
      }
    };

    $('#te-encode')?.addEventListener('click', () => run('enc'));
    $('#te-decode')?.addEventListener('click', () => run('dec'));
    $('#te-swap')?.addEventListener('click', () => {
      const tmp = inputEl.value;
      inputEl.value = outputEl.value;
      outputEl.value = tmp;
    });
    $('#te-clear')?.addEventListener('click', () => {
      inputEl.value = '';
      outputEl.value = '';
      statusEl.classList.add('hidden');
    });
  }

  /* ---------- Tool 2: Password Generator (0-WASM CSPRNG) ---------- */
  function initPasswordGenerator() {
    const WORDS = [
      'acorn', 'agate', 'alder', 'amber', 'anchor', 'anise', 'anvil', 'apple',
      'arbor', 'arrow', 'aspen', 'atlas', 'autumn', 'bamboo', 'barley', 'basalt',
      'beacon', 'beech', 'birch', 'bison', 'bloom', 'boulder', 'breeze', 'bridge',
      'brook', 'cairn', 'canyon', 'canvas', 'cedar', 'chalk', 'cider', 'cinder',
      'citron', 'cliff', 'clover', 'cobalt', 'comet', 'compass', 'copper', 'coral',
      'crane', 'creek', 'crest', 'crocus', 'crown', 'crystal', 'cypress', 'dahlia',
      'dawn', 'delta', 'dolphin', 'drift', 'dune', 'eagle', 'ember', 'emerald',
      'falcon', 'fennel', 'fern', 'finch', 'fjord', 'flint', 'flora', 'forest',
      'fossil', 'frost', 'gale', 'garden', 'garnet', 'geyser', 'ginger', 'glacier',
      'glade', 'granite', 'grove', 'harbor', 'harvest', 'hawk', 'hazel', 'heather',
      'heron', 'hickory', 'horizon', 'indigo', 'iris', 'island', 'ivory', 'jade',
      'jasmine', 'jasper', 'juniper', 'kayak', 'kestrel', 'lagoon', 'lantern', 'larch',
      'laurel', 'lavender', 'lemon', 'lilac', 'linden', 'lotus', 'lupine', 'lynx',
      'maple', 'marble', 'meadow', 'mesa', 'meteor', 'mint', 'mist', 'monarch',
      'moss', 'nebula', 'nectar', 'nutmeg', 'oak', 'oasis', 'obsidian', 'olive',
      'onyx', 'opal', 'orchid', 'osprey', 'otter', 'paddle', 'pebble', 'peony',
      'pepper', 'petal', 'phoenix', 'pine', 'plum', 'poplar', 'poppy', 'prairie',
      'prism', 'quartz', 'quail', 'quince', 'raven', 'reef', 'ridge', 'river',
      'robin', 'rowan', 'ruby', 'saffron', 'sage', 'sapphire', 'sequoia', 'silver',
      'slate', 'sparrow', 'spruce', 'stone', 'stream', 'summit', 'sycamore', 'thistle',
      'thyme', 'timber', 'topaz', 'torrent', 'trail', 'tulip', 'tundra', 'valley',
      'velvet', 'violet', 'walnut', 'willow', 'wren', 'yarrow', 'zephyr', 'zinnia'
    ];

    function randInt(max) {
      const limit = Math.floor(0x100000000 / max) * max;
      const buf = new Uint32Array(1);
      let v;
      do {
        crypto.getRandomValues(buf);
        v = buf[0];
      } while (v >= limit);
      return v % max;
    }

    function entropyBits(pw) {
      let pool = 0;
      if (/[a-z]/.test(pw)) pool += 26;
      if (/[A-Z]/.test(pw)) pool += 26;
      if (/[0-9]/.test(pw)) pool += 10;
      if (/[^a-zA-Z0-9]/.test(pw)) pool += 32;
      if (!pool) pool = 26;
      return Math.round(pw.length * Math.log2(pool) * 10) / 10;
    }

    const outputEl = $('#pw-output');
    const meterEl = $('#pw-meter');
    const statusEl = $('#pw-status');
    const lenEl = $('#pw-length');
    const lenValEl = $('#pw-length-val');

    const updateMeter = (pw) => {
      const bits = entropyBits(pw);
      const label = bits >= 100 ? 'Very Strong' : bits >= 72 ? 'Strong' : bits >= 50 ? 'Good' : bits >= 32 ? 'Fair' : 'Weak';
      if (meterEl) meterEl.textContent = `${bits} bits (${label})`;
    };

    const generatePassword = () => {
      const length = parseInt(lenEl.value, 10) || 20;
      const exclude = $('#pw-ambiguous').checked;
      const filter = (s) => (exclude ? s.replace(/[Il1O0]/g, '') : s);
      const sets = [];
      if ($('#pw-lower').checked) sets.push(filter('abcdefghijklmnopqrstuvwxyz'));
      if ($('#pw-upper').checked) sets.push(filter('ABCDEFGHIJKLMNOPQRSTUVWXYZ'));
      if ($('#pw-digits').checked) sets.push(filter('0123456789'));
      if ($('#pw-symbols').checked) sets.push('!@#$%^&*()-_=+[]{}|;:,.<>?');

      if (!sets.length) {
        setStatus(statusEl, 'Select at least one character set.', 'error');
        return;
      }
      statusEl.classList.add('hidden');
      const all = sets.join('');
      const chars = [];
      for (const s of sets) {
        if (chars.length < length) chars.push(s[randInt(s.length)]);
      }
      while (chars.length < length) chars.push(all[randInt(all.length)]);
      for (let i = chars.length - 1; i > 0; i--) {
        const j = randInt(i + 1);
        [chars[i], chars[j]] = [chars[j], chars[i]];
      }
      outputEl.value = chars.join('');
      updateMeter(outputEl.value);
    };

    const generatePassphrase = () => {
      const rawCount = parseInt($('#pp-words').value, 10);
      const count = Math.max(5, Math.min(12, Number.isNaN(rawCount) ? 6 : rawCount));
      $('#pp-words').value = String(count);
      const sep = $('#pp-sep').value || '-';
      const cap = $('#pp-cap').checked;
      const addNum = $('#pp-num').checked;
      const picked = [];
      for (let i = 0; i < count; i++) {
        let w = WORDS[randInt(WORDS.length)];
        if (cap) w = w[0].toUpperCase() + w.slice(1);
        picked.push(w);
      }
      if (addNum) {
        const pos = randInt(picked.length);
        picked[pos] += String(randInt(100));
      }
      outputEl.value = picked.join(sep);
      updateMeter(outputEl.value);
    };

    bindTabs($('.tool-workspace'));
    lenEl?.addEventListener('input', () => {
      if (lenValEl) lenValEl.textContent = lenEl.value;
      generatePassword();
    });
    $('#pw-generate')?.addEventListener('click', generatePassword);
    $('#pp-generate')?.addEventListener('click', generatePassphrase);
    generatePassword();
  }

  /* ---------- Tool 3: Encryptor / Decryptor (Web Crypto LUE1 + lazy WASM fallback) ---------- */
  function initCrypto() {
    const MAGIC = [0x4C, 0x55, 0x45, 0x31]; // "LUE1"
    const ITERATIONS = 310000;
    const HEADER_SIZE = 38;

    async function encryptEnvelope(plainBytes, password) {
      if (!password) throw new Error('Password must not be empty');
      if (crypto.subtle) {
        const header = new Uint8Array(HEADER_SIZE);
        header.set(MAGIC, 0);
        header[4] = 1;
        header[5] = 1;
        new DataView(header.buffer).setUint32(6, ITERATIONS, false);
        const salt = header.subarray(10, 26);
        const nonce = header.subarray(26, 38);
        crypto.getRandomValues(salt);
        crypto.getRandomValues(nonce);

        const baseKey = await crypto.subtle.importKey(
          'raw', new TextEncoder().encode(password), 'PBKDF2', false, ['deriveKey']
        );
        const aesKey = await crypto.subtle.deriveKey(
          { name: 'PBKDF2', salt, iterations: ITERATIONS, hash: 'SHA-256' },
          baseKey,
          { name: 'AES-GCM', length: 256 },
          false,
          ['encrypt']
        );
        const ct = new Uint8Array(await crypto.subtle.encrypt(
          { name: 'AES-GCM', iv: nonce, additionalData: header },
          aesKey,
          plainBytes
        ));
        const out = new Uint8Array(HEADER_SIZE + ct.length);
        out.set(header, 0);
        out.set(ct, HEADER_SIZE);
        return out;
      }
      const res = await callWasm('crypto-hash', 'encrypt', [plainBytes, password]);
      return res.data;
    }

    async function decryptEnvelope(envBytes, password) {
      if (!password) throw new Error('Password must not be empty');
      if (envBytes.length < HEADER_SIZE + 16) throw new Error('Invalid encrypted envelope');
      if (crypto.subtle) {
        for (let i = 0; i < 4; i++) {
          if (envBytes[i] !== MAGIC[i]) throw new Error('Invalid envelope header');
        }
        if (envBytes[4] !== 1 || envBytes[5] !== 1) throw new Error('Unsupported envelope version');
        const iterations = new DataView(envBytes.buffer, envBytes.byteOffset, HEADER_SIZE).getUint32(6, false);
        const header = envBytes.subarray(0, HEADER_SIZE);
        const salt = envBytes.subarray(10, 26);
        const nonce = envBytes.subarray(26, 38);
        const ct = envBytes.subarray(HEADER_SIZE);

        const baseKey = await crypto.subtle.importKey(
          'raw', new TextEncoder().encode(password), 'PBKDF2', false, ['deriveKey']
        );
        const aesKey = await crypto.subtle.deriveKey(
          { name: 'PBKDF2', salt, iterations, hash: 'SHA-256' },
          baseKey,
          { name: 'AES-GCM', length: 256 },
          false,
          ['decrypt']
        );
        try {
          const plain = await crypto.subtle.decrypt(
            { name: 'AES-GCM', iv: nonce, additionalData: header },
            aesKey,
            ct
          );
          return new Uint8Array(plain);
        } catch {
          throw new Error('Decryption failed: wrong password or tampered data');
        }
      }
      const res = await callWasm('crypto-hash', 'decrypt', [envBytes, password]);
      return res.data;
    }

    const bytesToB64 = (bytes) => {
      let bin = '';
      for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
      return btoa(bin);
    };
    const b64ToBytes = (str) => {
      const bin = atob(str.trim());
      const out = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
      return out;
    };

    bindTabs($('.tool-workspace'));
    const passEl = $('#cr-password');
    const inEl = $('#cr-input');
    const outEl = $('#cr-output');
    const statusEl = $('#cr-status');

    $('#cr-encrypt-text')?.addEventListener('click', async () => {
      try {
        setStatus(statusEl, 'Encrypting with AES-256-GCM + PBKDF2-SHA256...', 'info');
        const env = await encryptEnvelope(new TextEncoder().encode(inEl.value), passEl.value);
        outEl.value = bytesToB64(env);
        setStatus(statusEl, `Encrypted (${formatBytes(env.length)} LUE1 envelope).`, 'ok');
      } catch (err) {
        setStatus(statusEl, err.message, 'error');
      }
    });

    $('#cr-decrypt-text')?.addEventListener('click', async () => {
      try {
        setStatus(statusEl, 'Decrypting and verifying GCM authentication tag...', 'info');
        const plain = await decryptEnvelope(b64ToBytes(inEl.value), passEl.value);
        outEl.value = new TextDecoder().decode(plain);
        setStatus(statusEl, 'Decrypted and authenticated successfully.', 'ok');
      } catch (err) {
        setStatus(statusEl, err.message, 'error');
      }
    });

    let selectedFile = null;
    const fileLabel = $('#cr-file-name');
    const fileStatus = $('#cr-file-status');
    bindDropzone($('#cr-dropzone'), $('#cr-file-input'), (files) => {
      selectedFile = files[0];
      if (fileLabel) fileLabel.textContent = `${selectedFile.name} (${formatBytes(selectedFile.size)})`;
    });

    $('#cr-encrypt-file')?.addEventListener('click', async () => {
      if (!selectedFile) return setStatus(fileStatus, 'Choose a file first.', 'error');
      try {
        setStatus(fileStatus, 'Encrypting file...', 'info');
        const bytes = new Uint8Array(await selectedFile.arrayBuffer());
        const env = await encryptEnvelope(bytes, $('#cr-file-password').value);
        triggerDownload(`${selectedFile.name}.lue`, env);
        setStatus(fileStatus, `Encrypted ${selectedFile.name} (${formatBytes(env.length)}).`, 'ok');
      } catch (err) {
        setStatus(fileStatus, err.message, 'error');
      }
    });

    $('#cr-decrypt-file')?.addEventListener('click', async () => {
      if (!selectedFile) return setStatus(fileStatus, 'Choose a .lue file first.', 'error');
      try {
        setStatus(fileStatus, 'Decrypting file...', 'info');
        const bytes = new Uint8Array(await selectedFile.arrayBuffer());
        const plain = await decryptEnvelope(bytes, $('#cr-file-password').value);
        const outName = selectedFile.name.endsWith('.lue') ? selectedFile.name.slice(0, -4) : `decrypted-${selectedFile.name}`;
        triggerDownload(outName, plain);
        setStatus(fileStatus, `Decrypted ${outName} (${formatBytes(plain.length)}).`, 'ok');
      } catch (err) {
        setStatus(fileStatus, err.message, 'error');
      }
    });
  }

  /* ---------- Tool 4: Checksum Generator (Web Crypto + lazy crypto-hash.wasm) ---------- */
  function initChecksum() {
    const tbody = $('#cs-results');
    const statusEl = $('#cs-status');
    const verifyInput = $('#cs-verify-input');
    const verifyStatus = $('#cs-verify-status');
    const textInput = $('#cs-text');
    let latestDigests = {};

    const ORDER = [
      ['md5', 'MD5'],
      ['sha1', 'SHA-1'],
      ['sha256', 'SHA-256'],
      ['sha384', 'SHA-384'],
      ['sha512', 'SHA-512'],
      ['sha3-256', 'SHA3-256'],
      ['sha3-512', 'SHA3-512'],
    ];

    function renderDigests(digests) {
      latestDigests = digests;
      tbody.innerHTML = ORDER.map(([key, label]) => `
        <tr>
          <td><strong>${label}</strong></td>
          <td class="hash-value" data-algo="${key}">${escapeHTML(digests[key] || '')}</td>
          <td><button type="button" class="btn btn-secondary btn-sm" data-copy-hash="${key}">Copy</button></td>
        </tr>
      `).join('');
      $$('[data-copy-hash]', tbody).forEach((btn) => {
        btn.addEventListener('click', () => copyText(digests[btn.dataset.copyHash] || '', btn));
      });
      checkVerify();
    }

    function checkVerify() {
      const want = (verifyInput?.value || '').trim().toLowerCase();
      if (!want || !Object.keys(latestDigests).length) {
        verifyStatus?.classList.add('hidden');
        return;
      }
      const match = ORDER.find(([k]) => latestDigests[k] === want);
      if (match) {
        setStatus(verifyStatus, `[OK] Checksum matches ${match[1]}!`, 'ok');
      } else {
        setStatus(verifyStatus, '[X] Checksum does not match any computed digest.', 'error');
      }
    }

    async function computeBytes(bytes, label) {
      try {
        setStatus(statusEl, `Computing hashes for ${label} (${formatBytes(bytes.length)})...`, 'info');
        const res = await callWasm('crypto-hash', 'hashAll', [bytes]);
        renderDigests(res.digests);
        setStatus(statusEl, `Computed 7 digests for ${label} via Go WASM Worker.`, 'ok');
      } catch (err) {
        setStatus(statusEl, err.message, 'error');
      }
    }

    $('#cs-hash-text')?.addEventListener('click', () => {
      computeBytes(new TextEncoder().encode(textInput.value), 'text input');
    });

    bindDropzone($('#cs-dropzone'), $('#cs-file-input'), async (files) => {
      const f = files[0];
      const bytes = new Uint8Array(await f.arrayBuffer());
      await computeBytes(bytes, f.name);
    });

    verifyInput?.addEventListener('input', checkVerify);
  }

  /* ---------- Tool 5: Metadata Scrubber (lazy metadata-scrubber.wasm) ---------- */
  function initMetadataScrubber() {
    const statusEl = $('#ms-status');
    const resultsEl = $('#ms-results');

    async function scrubFiles(files) {
      resultsEl.innerHTML = '';
      setStatus(statusEl, `Loading Go WASM scrubber worker for ${files.length} file(s)...`, 'info');
      let done = 0;

      for (const file of files) {
        try {
          const bytes = new Uint8Array(await file.arrayBuffer());
          const res = await callWasm('metadata-scrubber', 'scrub', [bytes], [bytes.buffer]);
          const r = res.report;
          const card = document.createElement('div');
          card.className = 'panel';
          const fieldsList = r.fieldsRemoved && r.fieldsRemoved.length
            ? r.fieldsRemoved.map((f) => `<span class="badge">${escapeHTML(f)}</span>`).join(' ')
            : '<span class="badge badge-engine">No metadata found (already clean)</span>';
          const notesHTML = r.notes && r.notes.length
            ? `<div class="status status-info" style="margin-top:0.75rem;">${r.notes.map((n) => escapeHTML(n)).join('<br>')}</div>`
            : '';

          card.innerHTML = `
            <div class="row" style="justify-content:space-between;margin-bottom:0.75rem;">
              <div>
                <strong>${escapeHTML(file.name)}</strong>
                <span class="badge" style="margin-left:0.5rem;">${escapeHTML(String(r.format).toUpperCase())}</span>
              </div>
              <button type="button" class="btn btn-primary btn-sm ms-dl-btn">Download Cleaned File</button>
            </div>
            <p style="margin:0 0 0.5rem;font-size:0.875rem;color:var(--lu-text-secondary);">
              Original: ${formatBytes(r.originalSize)} | Scrubbed: ${formatBytes(r.scrubbedSize)} |
              Bytes removed: ${formatBytes(r.bytesRemoved)} | Metadata bytes cleared: ${formatBytes(r.metadataBytesCleared)}
            </p>
            <div class="row">${fieldsList}</div>
            ${notesHTML}
          `;
          $('.ms-dl-btn', card).addEventListener('click', () => {
            triggerDownload(`scrubbed-${file.name}`, res.data, file.type || 'application/octet-stream');
          });
          resultsEl.appendChild(card);
          done++;
        } catch (err) {
          const card = document.createElement('div');
          card.className = 'status status-error';
          card.textContent = `${file.name}: ${err.message}`;
          resultsEl.appendChild(card);
        }
      }
      setStatus(statusEl, `Finished scrubbing ${done} of ${files.length} file(s) locally in WebAssembly.`, done > 0 ? 'ok' : 'error');
    }

    bindDropzone($('#ms-dropzone'), $('#ms-file-input'), scrubFiles);
  }

  /* ---------- Tool 6: Image Compressor (0-WASM Native Canvas) ---------- */
  function initImageCompressor() {
    const formatEl = $('#ic-format');
    const qualityEl = $('#ic-quality');
    const qualityVal = $('#ic-quality-val');
    const maxWEl = $('#ic-max-width');
    const maxHEl = $('#ic-max-height');
    const statusEl = $('#ic-status');
    const resultPanel = $('#ic-result');
    const previewImg = $('#ic-preview');
    const statsEl = $('#ic-stats');
    const dlBtn = $('#ic-download');

    let currentFile = null;
    let lastBlob = null;
    let lastOutName = 'compressed.webp';

    async function process() {
      if (!currentFile) return;
      try {
        setStatus(statusEl, 'Compressing image in browser Canvas...', 'info');
        const bmp = await createImageBitmap(currentFile);
        let w = bmp.width;
        let h = bmp.height;
        const maxW = parseInt(maxWEl.value, 10) || 0;
        const maxH = parseInt(maxHEl.value, 10) || 0;
        let scale = 1;
        if (maxW > 0 && w > maxW) scale = Math.min(scale, maxW / w);
        if (maxH > 0 && h > maxH) scale = Math.min(scale, maxH / h);
        const tw = Math.max(1, Math.round(w * scale));
        const th = Math.max(1, Math.round(h * scale));

        const canvas = document.createElement('canvas');
        canvas.width = tw;
        canvas.height = th;
        const ctx = canvas.getContext('2d');
        ctx.drawImage(bmp, 0, 0, tw, th);
        bmp.close();

        const mime = formatEl.value;
        const quality = (parseInt(qualityEl.value, 10) || 80) / 100;
        const blob = await new Promise((resolve) => canvas.toBlob(resolve, mime, quality));
        if (!blob) throw new Error('Browser could not encode requested format');

        lastBlob = blob;
        const ext = mime === 'image/png' ? 'png' : mime === 'image/jpeg' ? 'jpg' : 'webp';
        const stem = currentFile.name.replace(/\.[^.]+$/, '');
        lastOutName = `${stem}-compressed.${ext}`;

        const url = URL.createObjectURL(blob);
        previewImg.onload = () => URL.revokeObjectURL(url);
        previewImg.src = url;

        const savedPct = currentFile.size > 0
          ? (((currentFile.size - blob.size) / currentFile.size) * 100).toFixed(1)
          : '0.0';
        statsEl.textContent = `${w}x${h} -> ${tw}x${th} | ${formatBytes(currentFile.size)} -> ${formatBytes(blob.size)} (${savedPct}% smaller)`;
        resultPanel.classList.remove('hidden');
        setStatus(statusEl, 'Image compressed locally.', 'ok');
      } catch (err) {
        setStatus(statusEl, err.message, 'error');
      }
    }

    bindDropzone($('#ic-dropzone'), $('#ic-file-input'), (files) => {
      currentFile = files[0];
      process();
    });
    qualityEl?.addEventListener('input', () => {
      if (qualityVal) qualityVal.textContent = `${qualityEl.value}%`;
    });
    $('#ic-compress')?.addEventListener('click', process);
    dlBtn?.addEventListener('click', async () => {
      if (!lastBlob) return;
      triggerDownload(lastOutName, new Uint8Array(await lastBlob.arrayBuffer()), lastBlob.type);
    });
  }

  /* ---------- Tool 7: Archive Manager (lazy archive-manager.wasm) ---------- */
  function initArchiveManager() {
    bindTabs($('.tool-workspace'));
    const inspectStatus = $('#am-inspect-status');
    const entriesTbody = $('#am-entries');
    const extractBtn = $('#am-extract-btn');
    const extractedWrap = $('#am-extracted');

    let loadedArchiveName = '';
    let loadedArchiveBytes = null;

    bindDropzone($('#am-dropzone'), $('#am-file-input'), async (files) => {
      const f = files[0];
      try {
        loadedArchiveName = f.name;
        loadedArchiveBytes = new Uint8Array(await f.arrayBuffer());
        setStatus(inspectStatus, `Inspecting ${f.name} in Go WASM Worker...`, 'info');
        const res = await callWasm('archive-manager', 'list', [f.name, loadedArchiveBytes]);
        entriesTbody.innerHTML = res.entries.map((e) => `
          <tr>
            <td class="mono">${escapeHTML(e.name)}</td>
            <td>${e.isDir ? 'Directory' : formatBytes(e.size)}</td>
            <td>${e.isDir ? '-' : formatBytes(e.compressedSize)}</td>
          </tr>
        `).join('');
        extractBtn.classList.remove('hidden');
        extractedWrap.innerHTML = '';
        setStatus(inspectStatus, `Detected ${res.format.toUpperCase()} archive with ${res.entries.length} entries.`, 'ok');
      } catch (err) {
        setStatus(inspectStatus, err.message, 'error');
      }
    });

    extractBtn?.addEventListener('click', async () => {
      if (!loadedArchiveBytes) return;
      try {
        setStatus(inspectStatus, 'Extracting safely (zip-slip & size-cap checked)...', 'info');
        const res = await callWasm('archive-manager', 'extract', [loadedArchiveName, loadedArchiveBytes]);
        extractedWrap.innerHTML = '';
        res.files.filter((f) => !f.isDir).forEach((file) => {
          const row = document.createElement('div');
          row.className = 'row';
          row.style.justifyContent = 'space-between';
          row.style.padding = '0.5rem 0';
          row.style.borderBottom = '1px solid var(--lu-border)';
          row.innerHTML = `
            <span class="mono">${escapeHTML(file.name)} (${formatBytes(file.data.byteLength)})</span>
            <button type="button" class="btn btn-secondary btn-sm">Download</button>
          `;
          $('button', row).addEventListener('click', () => {
            const base = file.name.split('/').pop() || 'file';
            triggerDownload(base, file.data);
          });
          extractedWrap.appendChild(row);
        });
        setStatus(inspectStatus, `Extracted ${res.files.length} item(s) safely.`, 'ok');
      } catch (err) {
        setStatus(inspectStatus, err.message, 'error');
      }
    });

    // Create archive tab
    let createFiles = [];
    const createList = $('#am-create-list');
    const createStatus = $('#am-create-status');
    const createFormat = $('#am-create-format');

    bindDropzone($('#am-create-dropzone'), $('#am-create-input'), (files) => {
      createFiles = files;
      createList.innerHTML = files.map((f) => `<li>${escapeHTML(f.name)} (${formatBytes(f.size)})</li>`).join('');
    });

    $('#am-create-btn')?.addEventListener('click', async () => {
      if (!createFiles.length) return setStatus(createStatus, 'Select at least one file.', 'error');
      try {
        const format = createFormat.value;
        setStatus(createStatus, `Building ${format} archive in Go WASM Worker...`, 'info');
        const payload = await Promise.all(createFiles.map(async (f) => ({
          name: f.name,
          data: new Uint8Array(await f.arrayBuffer()),
        })));
        const res = await callWasm('archive-manager', 'create', [format, payload]);
        const ext = format === 'tar.gz' ? 'tar.gz' : format;
        const outName = format === 'gz' ? `${createFiles[0].name}.gz` : `libreutils-archive.${ext}`;
        triggerDownload(outName, res.data);
        setStatus(createStatus, `Created ${outName} (${formatBytes(res.data.byteLength)}).`, 'ok');
      } catch (err) {
        setStatus(createStatus, err.message, 'error');
      }
    });
  }

  /* ---------- Bootstrap ---------- */
  document.addEventListener('DOMContentLoaded', () => {
    initTheme();
    initServiceWorker();
    initCopyButtons();

    const tool = document.body.dataset.tool || '';
    switch (tool) {
      case 'home': initHome(); break;
      case 'text-encoder': initTextEncoder(); break;
      case 'password-generator': initPasswordGenerator(); break;
      case 'encryption-decryption': initCrypto(); break;
      case 'checksum-generator': initChecksum(); break;
      case 'metadata-scrubber': initMetadataScrubber(); break;
      case 'image-compressor': initImageCompressor(); break;
      case 'archive-manager': initArchiveManager(); break;
      default: break;
    }
  });
})();
