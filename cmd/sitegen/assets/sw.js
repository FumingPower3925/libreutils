const CACHE_VERSION = '1.0.0';
const CACHE_NAME = `libreutils-v${CACHE_VERSION}`;
const PRECACHE_URLS = [
  '/',
  '/index.html',
  '/about/',
  '/legal/',
  '/tools/text-encoder/',
  '/tools/password-generator/',
  '/tools/encryption-decryption/',
  '/tools/checksum-generator/',
  '/tools/metadata-scrubber/',
  '/tools/image-compressor/',
  '/tools/archive-manager/',
  '/assets/styles.css',
  '/assets/app.js',
  '/assets/wasm-worker.js',
  '/manifest.json',
  '/favicon.svg'
];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(PRECACHE_URLS)).catch(() => {})
  );
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(
        keys
          .filter((key) => key.startsWith('libreutils-') && key !== CACHE_NAME)
          .map((key) => caches.delete(key))
      )
    )
  );
  self.clients.claim();
});

self.addEventListener('fetch', (event) => {
  if (event.request.method !== 'GET') return;
  const url = new URL(event.request.url);
  if (url.origin !== self.location.origin) return;

  // Cache-first with background refresh for static pages and lazy-loaded WASM modules.
  event.respondWith(
    caches.match(event.request).then((cached) => {
      const networkFetch = fetch(event.request)
        .then((response) => {
          if (response && response.ok) {
            const copy = response.clone();
            caches.open(CACHE_NAME).then((cache) => cache.put(event.request, copy));
          }
          return response;
        })
        .catch(() => {
          if (cached) return cached;
          if (event.request.mode === 'navigate') {
            return caches.match('/');
          }
          return new Response('Offline', { status: 503 });
        });

      return cached || networkFetch;
    })
  );
});
