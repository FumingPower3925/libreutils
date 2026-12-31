// LibreUtils service worker. It keeps a copy of the whole site so that every
// tool works offline, and it never changes the version of a page that is
// already open: a new version waits until the user asks for it.
//
// The build fills in the two values below, once, after every other file of
// the site exists.
'use strict';

const VERSION = '__LU_VERSION__';
const PRECACHE = __LU_PRECACHE__;

const CACHE_PREFIX = 'lu-cache-';
const CACHE_NAME = CACHE_PREFIX + VERSION;
// The first release of LibreUtils kept its files in caches of this name.
const LEGACY_PREFIX = 'libreutils-';
const NOT_FOUND = '/404.html';

// Only complete, same-origin, direct answers are worth keeping. An error
// page, an opaque answer or the far end of a redirect is not the file that
// was asked for.
const cacheable = (response) => response.ok && response.type === 'basic' && !response.redirected;

const legacyCaches = async () => (await caches.keys()).filter((key) => key.startsWith(LEGACY_PREFIX));

async function precache() {
  const cache = await caches.open(CACHE_NAME);
  await Promise.all(PRECACHE.map(async (url) => {
    let response = await fetch(new Request(url, { cache: 'no-cache' }));
    if (url === NOT_FOUND && response.ok && response.redirected) {
      // Some hosts answer /404.html with a redirect to /404. A redirected
      // answer cannot be handed to a navigation later, so copy it.
      response = new Response(await response.blob(), { status: 200, headers: response.headers });
    } else if (!cacheable(response)) {
      throw new Error(`could not fetch ${url} (HTTP ${response.status})`);
    }
    await cache.put(url, response);
  }));
}

// If anything is missing the installation fails as a whole, and the browser
// tries again later: half a site is never put in charge.
self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    await precache();
    // Pages of the first release cannot ask for an update. Replace their
    // service worker at once; they are reloaded on activation, below.
    if ((await legacyCaches()).length > 0) await self.skipWaiting();
  })());
});

self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const legacy = await legacyCaches();
    const stale = (await caches.keys()).filter((key) => key.startsWith(CACHE_PREFIX) && key !== CACHE_NAME);
    await Promise.all([...legacy, ...stale].map((key) => caches.delete(key)));
    if (legacy.length > 0) {
      await self.clients.claim();
      for (const client of await self.clients.matchAll({ type: 'window' })) sendOn(client);
    }
  })());
});

// sendOn loads the new site in an open tab of the first release. It starts
// the navigation and does not wait for it: the request is answered by this
// worker, which answers nothing before it is active, and it is not active
// before the work of the activate event is done. Waiting here would have
// each side wait for the other.
function sendOn(client) {
  try {
    client.navigate(upgradedAddress(client.url)).catch(() => {});
  } catch (err) {
    // A tab that cannot be sent on stays as it is until it is reloaded.
  }
}

// upgradedAddress returns where an open tab of the first release is sent.
// That release was a single page that kept its place in the fragment:
// /#/tools/<slug>, /#/about, /#/legal and /#/?category=<id>. Sending a tab to
// the address it already has loads nothing when that address has a fragment,
// so the fragment is turned into the address of the page it stands for.
function upgradedAddress(address) {
  const url = new URL(address);
  const route = url.hash.slice(1);
  url.hash = '';
  if (!route.startsWith('/')) return url.href;
  const at = route.indexOf('?');
  const page = pageKey((at < 0 ? route : route.slice(0, at)).replace(/\/+$/, '') || '/');
  if (page === NOT_FOUND || !PRECACHE.includes(page)) return url.href;
  const category = at < 0 ? null : new URLSearchParams(route.slice(at + 1)).get('category');
  url.pathname = page;
  url.search = page === '/' && category && /^[a-z]+$/.test(category) ? `?category=${category}` : '';
  return url.href;
}

// The page asks for this when the user chooses to update.
self.addEventListener('message', (event) => {
  if (event.data && event.data.type === 'SKIP_WAITING') event.waitUntil(self.skipWaiting());
});

// pageKey maps the address of a page to the form it is cached under:
// /about, /about/ and /about/index.html are all /about/. The page for missing
// addresses is the one page that is a file of its own, and hosts serve it
// under its name without the extension as well.
function pageKey(pathname) {
  const path = pathname.replace(/\/index\.html$/, '/');
  if (path === NOT_FOUND || `${path}.html` === NOT_FOUND) return NOT_FOUND;
  return path.endsWith('/') ? path : `${path}/`;
}

// forgetFirstRelease deletes the caches of the first release. Its worker may
// have been saving a file at the moment this one took over, and so have made
// its cache anew. Left alone, that cache would make the next version take
// over as if it replaced the first release, without asking. Whenever this
// worker answers for a page, the first release is no longer in charge and
// whatever it left is rubbish.
async function forgetFirstRelease() {
  try {
    await Promise.all((await legacyCaches()).map((key) => caches.delete(key)));
  } catch (err) {
    // The next page view tries again.
  }
}

// Pages come from the network, so that an online visitor always sees the
// current version; the saved copy is for when there is no network. Answers
// from the network are passed on untouched and never saved: the saved pages
// and the saved scripts must stay one consistent version.
async function page(request) {
  try {
    return await fetch(request);
  } catch (err) {
    const cache = await caches.open(CACHE_NAME);
    const saved = await cache.match(pageKey(new URL(request.url).pathname), { ignoreVary: true });
    if (saved) return saved;
    const notFound = await cache.match(NOT_FOUND, { ignoreVary: true });
    if (notFound) return new Response(notFound.body, { status: 404, statusText: 'Not Found', headers: notFound.headers });
    return Response.error();
  }
}

// Scripts, styles and WebAssembly modules carry a hash of their content in
// their name, so a saved copy never goes stale. Returns the answer and, when
// a new file was fetched, the promise of having saved it.
async function immutable(request) {
  const cache = await caches.open(CACHE_NAME);
  const saved = await cache.match(request.url, { ignoreVary: true });
  if (saved) return { response: saved, stored: null };
  const response = await fetch(request);
  const stored = cacheable(response) ? cache.put(request.url, response.clone()).catch(() => null) : null;
  return { response, stored };
}

// Everything else that was saved (icons, the manifest) is tried on the
// network first and falls back to the saved copy.
async function other(request) {
  try {
    return await fetch(request);
  } catch (err) {
    const cache = await caches.open(CACHE_NAME);
    return (await cache.match(request.url, { ignoreVary: true })) || Response.error();
  }
}

self.addEventListener('fetch', (event) => {
  const { request } = event;
  if (request.method !== 'GET') return;
  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  if (request.mode === 'navigate') {
    event.respondWith(page(request));
    event.waitUntil(forgetFirstRelease());
  } else if (url.pathname.startsWith('/assets/') || url.pathname.startsWith('/wasm/')) {
    // waitUntil is called here, while the event is being dispatched, with a
    // promise that covers the saving that follows the answer.
    const work = immutable(request);
    event.respondWith(work.then((done) => done.response));
    event.waitUntil(work.then((done) => done.stored, () => null));
  } else if (PRECACHE.includes(url.pathname)) {
    event.respondWith(other(request));
  }
});
