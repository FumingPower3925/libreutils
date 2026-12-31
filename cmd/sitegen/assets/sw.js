const CACHE_VERSION = '__BUILD_HASH__';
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
  '/assets/wasm_exec.js',
  '/manifest.json',
  '/favicon.svg'
];

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then(async (cache) => {
      try {
        await cache.addAll(PRECACHE_URLS);
      } catch (err) {
        console.warn('[SW] Precache incomplete, caching individually:', err);
        await Promise.allSettled(
          PRECACHE_URLS.map((url) =>
            cache.add(url).catch((itemErr) => {
              console.warn(`[SW] Failed to cache ${url}:`, itemErr);
            })
          )
        );
      }
    })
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

  // Stale-while-revalidate with event.waitUntil keeping background cache writes alive.
  event.respondWith(
    caches.match(event.request).then((cached) => {
      const networkPromise = fetch(event.request)
        .then((response) => {
          if (response && response.ok) {
            const copy = response.clone();
            event.waitUntil(
              caches.open(CACHE_NAME)
                .then((cache) => cache.put(event.request, copy))
                .catch((err) => console.warn('[SW] Cache update failed:', err))
            );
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

      if (cached) {
        event.waitUntil(networkPromise.catch(() => {}));
        return cached;
      }
      return networkPromise;
    })
  );
});
