// Open Graph & Meta Tag Previewer: parses HTML <head>/<meta> snippets,
// validates character budgets and missing tags, and generates clean <meta>
// markup locally with zero remote network fetches. Browser twin of pkg/tools/ogmeta.

export const TITLE_LIMIT = 60;
export const DESCRIPTION_LIMIT = 160;

const SAMPLE_META = {
  title: 'LibreUtils — Local, Private Browser Utilities',
  description: 'Fast developer and design tools that run completely on your device with strict CSP, zero trackers, and offline PWA support.',
  url: 'https://libreutils.org/tools/og-preview/',
  image: 'https://libreutils.org/og-image.png',
  imageAlt: 'LibreUtils tool workbench preview card',
  type: 'website',
  siteName: 'LibreUtils',
  twitterCard: 'summary_large_image',
  twitterSite: '@libreutils',
  twitterTitle: '',
  twitterDescription: '',
  twitterImage: '',
};

const SAMPLE_HTML = `<head>
  <title>LibreUtils — Local, Private Browser Utilities</title>
  <meta property="og:type" content="article">
  <meta property="og:site_name" content="LibreUtils">
  <meta property="og:url" content="https://libreutils.org/tools/og-preview/">
  <meta property="og:title" content="Open Graph &amp; Twitter Card Previewer">
  <meta property="og:description" content="Inspect and generate social card metadata locally with length budgets and zero external image fetches.">
  <meta property="og:image" content="https://libreutils.org/og-image.png">
  <meta property="og:image:alt" content="LibreUtils preview card">
  <meta name="twitter:card" content="summary_large_image">
  <meta name="twitter:site" content="@libreutils">
</head>`;

function isMetaDelim(ch) {
  return ch === ' ' || ch === '\t' || ch === '\n' || ch === '\r' || ch === '/' || ch === '>';
}

function findTagClose(s, start) {
  let quote = '';
  for (let i = start; i < s.length; i++) {
    const ch = s[i];
    if (quote) {
      if (ch === quote) quote = '';
      continue;
    }
    if (ch === '"' || ch === "'") quote = ch;
    else if (ch === '>') return i;
  }
  return -1;
}

function parseAttrs(body) {
  const attrs = Object.create(null);
  let i = 0;
  while (i < body.length) {
    while (i < body.length && ' \t\n\r/'.includes(body[i])) i++;
    if (i >= body.length) break;
    const nameStart = i;
    while (i < body.length && !'= \t\n\r/'.includes(body[i])) i++;
    const name = body.slice(nameStart, i).toLowerCase();
    while (i < body.length && ' \t\n\r'.includes(body[i])) i++;
    if (i >= body.length || body[i] !== '=') continue;
    i++;
    while (i < body.length && ' \t\n\r'.includes(body[i])) i++;
    if (i >= body.length) break;
    let val = '';
    if (body[i] === '"' || body[i] === "'") {
      const q = body[i++];
      const valStart = i;
      while (i < body.length && body[i] !== q) i++;
      val = body.slice(valStart, i);
      if (i < body.length) i++;
    } else {
      const valStart = i;
      while (i < body.length && !' \t\n\r'.includes(body[i])) i++;
      val = body.slice(valStart, i);
    }
    if (name) attrs[name] = val;
  }
  return attrs;
}

function decodeEntities(s) {
  return s.replace(/&(?:quot|#34|#x22|#X22|#39|#x27|#X27|apos|lt|gt|amp);/g, (m) => {
    switch (m) {
      case '&quot;':
      case '&#34;':
      case '&#x22;':
      case '&#X22;':
        return '"';
      case '&#39;':
      case '&#x27;':
      case '&#X27;':
      case '&apos;':
        return "'";
      case '&lt;':
        return '<';
      case '&gt;':
        return '>';
      case '&amp;':
        return '&';
      default:
        return m;
    }
  });
}

function escapeHTMLAttr(s) {
  return s.replaceAll('&', '&amp;').replaceAll('"', '&quot;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
}

export function parseHTML(snippet) {
  const src = String(snippet ?? '');
  if (!src.trim()) throw new Error('HTML snippet is empty');

  const m = {
    title: '',
    description: '',
    url: '',
    image: '',
    imageAlt: '',
    type: '',
    siteName: '',
    twitterCard: '',
    twitterSite: '',
    twitterTitle: '',
    twitterDescription: '',
    twitterImage: '',
  };
  let fallbackTitle = '';
  let fallbackDesc = '';
  let found = 0;

  const lower = src.toLowerCase();
  const tStart = lower.indexOf('<title');
  if (tStart >= 0) {
    const gt = src.indexOf('>', tStart);
    if (gt > tStart) {
      const contentStart = gt + 1;
      const tEnd = lower.indexOf('</title>', contentStart);
      if (tEnd >= 0) {
        fallbackTitle = decodeEntities(src.slice(contentStart, tEnd)).trim();
        if (fallbackTitle) found++;
      }
    }
  }

  let pos = 0;
  while (pos < src.length) {
    const idx = lower.indexOf('<meta', pos);
    if (idx < 0) break;
    const after = idx + 5;
    if (after < src.length && !isMetaDelim(src[after])) {
      pos = after;
      continue;
    }
    const tagEnd = findTagClose(src, after);
    if (tagEnd < 0) throw new Error('unclosed <meta> tag in HTML snippet');
    const attrs = parseAttrs(src.slice(after, tagEnd));
    pos = tagEnd + 1;

    const key = (attrs.property || attrs.name || '').trim().toLowerCase();
    if (!key || !Object.hasOwn(attrs, 'content')) continue;
    const val = decodeEntities(attrs.content).trim();
    switch (key) {
      case 'og:title': m.title = val; found++; break;
      case 'og:description': m.description = val; found++; break;
      case 'og:url': m.url = val; found++; break;
      case 'og:image': m.image = val; found++; break;
      case 'og:image:alt': m.imageAlt = val; found++; break;
      case 'og:type': m.type = val; found++; break;
      case 'og:site_name': m.siteName = val; found++; break;
      case 'twitter:card': m.twitterCard = val; found++; break;
      case 'twitter:site': m.twitterSite = val; found++; break;
      case 'twitter:title': m.twitterTitle = val; found++; break;
      case 'twitter:description': m.twitterDescription = val; found++; break;
      case 'twitter:image': m.twitterImage = val; found++; break;
      case 'description': fallbackDesc = val; found++; break;
      default: break;
    }
  }

  if (found === 0) throw new Error('no Open Graph, Twitter Card, or <title> metadata tags found');
  if (!m.title) m.title = fallbackTitle;
  if (!m.description) m.description = fallbackDesc;
  return m;
}

function budgetFor(field, val, limit) {
  const n = Array.from(String(val ?? '').trim()).length;
  let status = 'ok';
  if (n === 0) status = 'empty';
  else if (n > limit) status = 'over';
  else if (n > Math.floor(limit * 0.85)) status = 'warn';
  return { field, length: n, limit, status };
}

function parseHTTPURL(raw) {
  const s = String(raw ?? '').trim();
  if (!/^https?:\/\//i.test(s)) return null;
  try {
    const u = new URL(s);
    if ((u.protocol === 'http:' || u.protocol === 'https:') && u.host) return u;
  } catch {
    return null;
  }
  return null;
}

export function generateHTML(m) {
  const lines = [];
  const prop = (name, val) => {
    const v = String(val ?? '').trim();
    if (v) lines.push(`<meta property="${name}" content="${escapeHTMLAttr(v)}">`);
  };
  const named = (name, val) => {
    const v = String(val ?? '').trim();
    if (v) lines.push(`<meta name="${name}" content="${escapeHTMLAttr(v)}">`);
  };

  let ogType = String(m.type ?? '').trim();
  if (!ogType && (String(m.title ?? '').trim() || String(m.url ?? '').trim())) ogType = 'website';

  prop('og:type', ogType);
  prop('og:site_name', m.siteName);
  prop('og:url', m.url);
  prop('og:title', m.title);
  prop('og:description', m.description);
  prop('og:image', m.image);
  prop('og:image:alt', m.imageAlt);

  named('twitter:card', m.twitterCard);
  named('twitter:site', m.twitterSite);
  named('twitter:title', String(m.twitterTitle ?? '').trim() || String(m.title ?? '').trim());
  named('twitter:description', String(m.twitterDescription ?? '').trim() || String(m.description ?? '').trim());
  named('twitter:image', String(m.twitterImage ?? '').trim() || String(m.image ?? '').trim());

  return lines.join('\n');
}

export function analyze(m) {
  const clean = {
    title: String(m.title ?? '').trim(),
    description: String(m.description ?? '').trim(),
    url: String(m.url ?? '').trim(),
    image: String(m.image ?? '').trim(),
    imageAlt: String(m.imageAlt ?? '').trim(),
    type: String(m.type ?? '').trim(),
    siteName: String(m.siteName ?? '').trim(),
    twitterCard: String(m.twitterCard ?? '').trim(),
    twitterSite: String(m.twitterSite ?? '').trim(),
    twitterTitle: String(m.twitterTitle ?? '').trim(),
    twitterDescription: String(m.twitterDescription ?? '').trim(),
    twitterImage: String(m.twitterImage ?? '').trim(),
  };

  const titleBudget = budgetFor('title', clean.title, TITLE_LIMIT);
  const descriptionBudget = budgetFor('description', clean.description, DESCRIPTION_LIMIT);
  const warnings = [];
  const addWarn = (code, severity, message) => warnings.push({ code, severity, message });

  if (!clean.title) {
    addWarn('missing-title', 'error', 'Missing og:title; social cards need a title.');
  } else if (titleBudget.length > TITLE_LIMIT) {
    addWarn('title-too-long', 'warn', `Title is ${titleBudget.length} characters; keep it at or under ${TITLE_LIMIT} to avoid truncation.`);
  }

  if (!clean.description) {
    addWarn('missing-description', 'warn', 'Missing og:description; platforms may scrape arbitrary page text.');
  } else if (descriptionBudget.length > DESCRIPTION_LIMIT) {
    addWarn('description-too-long', 'warn', `Description is ${descriptionBudget.length} characters; keep it at or under ${DESCRIPTION_LIMIT} to avoid truncation.`);
  }

  const parsedURL = parseHTTPURL(clean.url);
  if (!clean.url) {
    addWarn('missing-url', 'warn', 'Missing og:url; add a canonical https:// URL.');
  } else if (!parsedURL) {
    addWarn('invalid-url', 'error', 'og:url should be an absolute http:// or https:// URL.');
  }

  if (!clean.image) {
    addWarn('missing-image', 'warn', 'Missing og:image; posts without an image get lower visual prominence.');
  } else if (!parseHTTPURL(clean.image)) {
    addWarn('invalid-image-url', 'error', 'og:image should be an absolute http:// or https:// URL.');
  }

  if (!clean.twitterCard) {
    addWarn('missing-twitter-card', 'warn', 'Missing twitter:card; recommend summary_large_image or summary.');
  } else if (!['summary', 'summary_large_image', 'app', 'player'].includes(clean.twitterCard)) {
    addWarn('invalid-twitter-card', 'warn', `Unrecognized twitter:card "${clean.twitterCard}"; expected summary or summary_large_image.`);
  }

  return {
    meta: clean,
    displayHost: parsedURL ? parsedURL.host.toLowerCase() : '',
    effectiveTwitterTitle: clean.twitterTitle || clean.title,
    effectiveTwitterDescription: clean.twitterDescription || clean.description,
    effectiveTwitterImage: clean.twitterImage || clean.image,
    titleBudget,
    descriptionBudget,
    warnings,
    generatedHTML: generateHTML(clean),
  };
}

// --- Canvas placeholder drawing (strict CSP safe, zero external requests) ---

function drawPlaceholderCover(canvas, siteName, host, imageURL) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const { width, height } = canvas;
  const grad = ctx.createLinearGradient(0, 0, width, height);
  grad.addColorStop(0, '#1e2126');
  grad.addColorStop(1, '#2b1913');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, width, height);

  // Subtle architectural grid
  ctx.strokeStyle = 'rgba(255, 255, 255, 0.06)';
  ctx.lineWidth = 1;
  for (let x = 40; x < width; x += 40) {
    ctx.beginPath(); ctx.moveTo(x, 0); ctx.lineTo(x, height); ctx.stroke();
  }
  for (let y = 40; y < height; y += 40) {
    ctx.beginPath(); ctx.moveTo(0, y); ctx.lineTo(width, y); ctx.stroke();
  }

  // Accent rule
  ctx.fillStyle = '#c84326';
  ctx.fillRect(28, 28, 48, 5);

  ctx.fillStyle = '#eceae4';
  ctx.font = '600 26px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.textBaseline = 'top';
  ctx.fillText((siteName || host || 'Open Graph Cover').slice(0, 34), 28, 50);

  ctx.fillStyle = '#bdbbb4';
  ctx.font = '400 14px ui-monospace, SFMono-Regular, Menlo, monospace';
  const note = imageURL
    ? `og:image set (not fetched remotely): ${imageURL.slice(0, 46)}`
    : '1200 x 630 preview placeholder (drop local image above)';
  ctx.fillText(note, 28, height - 42);
}

export function init(lu) {
  const { $, el, setStatus, errorText, bindTabs, bindDropzone } = lu;

  bindTabs($('.tab-group'));

  const titleInput = $('#og-title');
  const descInput = $('#og-desc');
  const urlInput = $('#og-url');
  const siteInput = $('#og-site');
  const imageInput = $('#og-image');
  const imageAltInput = $('#og-image-alt');
  const typeSelect = $('#og-type');
  const twCardSelect = $('#og-tw-card');
  const twSiteInput = $('#og-tw-site');

  const titleBudgetEl = $('#og-title-budget');
  const descBudgetEl = $('#og-desc-budget');
  const loadSampleBtn = $('#og-load-sample');
  const clearBtn = $('#og-clear');
  const imgDropzone = $('#og-img-dropzone');
  const imgFileInput = $('#og-img-file');
  const imgClearBtn = $('#og-img-clear');

  const htmlInput = $('#og-html-input');
  const parseBtn = $('#og-parse-btn');
  const importSampleBtn = $('#og-import-sample');
  const parseStatus = $('#og-parse-status');
  const mainStatus = $('#og-status');

  const warningsList = $('#og-warnings');
  const warningsOK = $('#og-warnings-ok');
  const generatedArea = $('#og-generated');

  const twCardArticle = $('#og-card-twitter');
  const genHost = $('#og-gen-host');
  const genTitle = $('#og-gen-title');
  const genDesc = $('#og-gen-desc');
  const twHost = $('#og-tw-host');
  const twTitle = $('#og-tw-title');
  const twDesc = $('#og-tw-desc');
  const liTitle = $('#og-li-title');
  const liHost = $('#og-li-host');
  const slSite = $('#og-sl-site');
  const slTitle = $('#og-sl-title');
  const slDesc = $('#og-sl-desc');

  const canvases = [$('#og-canvas-generic'), $('#og-canvas-twitter'), $('#og-canvas-linkedin'), $('#og-canvas-slack')];
  const imgs = [$('#og-img-generic'), $('#og-img-twitter'), $('#og-img-linkedin'), $('#og-img-slack')];

  let localImageURL = null;

  function readForm() {
    return {
      title: titleInput.value,
      description: descInput.value,
      url: urlInput.value,
      image: imageInput.value,
      imageAlt: imageAltInput.value,
      type: typeSelect.value,
      siteName: siteInput.value,
      twitterCard: twCardSelect.value,
      twitterSite: twSiteInput.value,
      twitterTitle: '',
      twitterDescription: '',
      twitterImage: '',
    };
  }

  function writeForm(m) {
    titleInput.value = m.title || '';
    descInput.value = m.description || '';
    urlInput.value = m.url || '';
    imageInput.value = m.image || '';
    imageAltInput.value = m.imageAlt || '';
    typeSelect.value = ['website', 'article', 'product', 'profile'].includes(m.type) ? m.type : 'website';
    siteInput.value = m.siteName || '';
    twCardSelect.value = m.twitterCard === 'summary' ? 'summary' : 'summary_large_image';
    twSiteInput.value = m.twitterSite || '';
  }

  function revokeLocalImage() {
    if (localImageURL) {
      URL.revokeObjectURL(localImageURL);
      localImageURL = null;
    }
    for (const img of imgs) {
      img.removeAttribute('src');
      img.hidden = true;
    }
    for (const c of canvases) c.hidden = false;
    imgClearBtn.disabled = true;
  }

  function render() {
    const res = analyze(readForm());
    titleBudgetEl.textContent = `${res.titleBudget.length} / ${res.titleBudget.limit}`;
    titleBudgetEl.dataset.state = res.titleBudget.status;
    descBudgetEl.textContent = `${res.descriptionBudget.length} / ${res.descriptionBudget.limit}`;
    descBudgetEl.dataset.state = res.descriptionBudget.status;

    if (res.warnings.length === 0) {
      warningsList.replaceChildren();
      warningsList.hidden = true;
      warningsOK.hidden = false;
    } else {
      warningsOK.hidden = true;
      warningsList.hidden = false;
      warningsList.replaceChildren(...res.warnings.map((w) => el('li', {
        class: 'og-warn-item',
        data: { severity: w.severity },
        text: w.message,
      })));
    }

    const host = res.displayHost || 'example.com';
    const title = res.meta.title || 'Untitled page';
    const desc = res.meta.description || 'Add an og:description to preview how your summary appears across social feeds.';
    const siteName = res.meta.siteName || host;

    genHost.textContent = host.toUpperCase();
    genTitle.textContent = title;
    genDesc.textContent = desc;

    twCardArticle.dataset.card = res.meta.twitterCard === 'summary' ? 'summary' : 'summary_large_image';
    twHost.textContent = host;
    twTitle.textContent = res.effectiveTwitterTitle || title;
    twDesc.textContent = res.effectiveTwitterDescription || desc;

    liTitle.textContent = title;
    liHost.textContent = host;

    slSite.textContent = siteName;
    slTitle.textContent = title;
    slDesc.textContent = desc;

    if (!localImageURL) {
      for (const c of canvases) drawPlaceholderCover(c, siteName, host, res.meta.image);
    }

    generatedArea.value = res.generatedHTML;
  }

  for (const ctrl of [titleInput, descInput, urlInput, siteInput, imageInput, imageAltInput, typeSelect, twCardSelect, twSiteInput]) {
    ctrl.addEventListener('input', render);
    ctrl.addEventListener('change', render);
  }

  loadSampleBtn.addEventListener('click', () => {
    writeForm(SAMPLE_META);
    render();
    setStatus(mainStatus, 'Loaded sample metadata.', 'ok');
  });

  clearBtn.addEventListener('click', () => {
    writeForm({ type: 'website', twitterCard: 'summary_large_image' });
    render();
    setStatus(mainStatus, 'Cleared metadata fields.', 'info');
  });

  importSampleBtn.addEventListener('click', () => {
    htmlInput.value = SAMPLE_HTML;
    setStatus(parseStatus, '', 'info');
  });

  parseBtn.addEventListener('click', () => {
    try {
      const parsed = parseHTML(htmlInput.value);
      writeForm(parsed);
      render();
      setStatus(parseStatus, 'Parsed metadata tags into the previewer.', 'ok');
      setStatus(mainStatus, 'Imported metadata from HTML snippet.', 'ok');
    } catch (err) {
      setStatus(parseStatus, errorText(err), 'error');
    }
  });

  bindDropzone(imgDropzone, imgFileInput, (files) => {
    if (!files.length) return;
    const file = files[0];
    if (!file.type.startsWith('image/')) {
      setStatus(mainStatus, `${file.name} is not an image file.`, 'error');
      return;
    }
    if (localImageURL) URL.revokeObjectURL(localImageURL);
    localImageURL = URL.createObjectURL(file);
    for (const img of imgs) {
      img.src = localImageURL;
      img.hidden = false;
    }
    for (const c of canvases) c.hidden = true;
    imgClearBtn.disabled = false;
    setStatus(mainStatus, `Loaded local preview image ${file.name}.`, 'ok');
  });

  imgClearBtn.addEventListener('click', () => {
    revokeLocalImage();
    const strip = $('.dropzone-file', imgDropzone);
    if (strip) strip.hidden = true;
    render();
    setStatus(mainStatus, 'Removed local preview image.', 'info');
  });

  writeForm(SAMPLE_META);
  render();
}

export const mcp = {
  parse: ({ html } = {}) => {
    if (typeof html !== 'string' || !html.trim()) throw new Error('html is required');
    const meta = parseHTML(html);
    return { meta, analysis: analyze(meta) };
  },
  generate: (args = {}) => {
    const meta = {
      title: args.title || '', description: args.description || '', url: args.url || '',
      image: args.image || '', imageAlt: args.image_alt || '', type: args.type || '', siteName: args.site_name || '',
      twitterCard: args.twitter_card || '', twitterSite: args.twitter_site || '',
      twitterTitle: args.twitter_title || '', twitterDescription: args.twitter_description || '', twitterImage: args.twitter_image || '',
    };
    return { html: generateHTML(meta), analysis: analyze(meta) };
  },
};
