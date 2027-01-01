/* TileMCU PWA shell service worker.
 * The 36MB wasm runtime keeps using the app's IndexedDB chunk cache, so this
 * worker only caches the lightweight app shell (never /sdk, wasm or AI proxy).
 */
const CACHE = 'tilemcu-shell-v4';
const SHELL = [
  './',
  './index.html',
  './icon.svg',
  './icon.png',
  './icon-192.png',
  './icon-512-maskable.png',
  './apple-touch-icon.png',
  './manifest.webmanifest',
  './wasm_exec.js'
];

self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(CACHE);
    await Promise.all(SHELL.map(async (url) => {
      try {
        const res = await fetch(url, { cache: 'reload' });
        if (res && res.ok) await cache.put(url, res);
      } catch (_) {}
    }));
    await self.skipWaiting();
  })());
});

self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const keys = await caches.keys();
    await Promise.all(keys.filter((k) => k.startsWith('tilemcu-shell-') && k !== CACHE).map((k) => caches.delete(k)));
    await self.clients.claim();
  })());
});

async function networkFirst(request, fallbackUrl) {
  const cache = await caches.open(CACHE);
  try {
    const res = await fetch(request, { cache: 'no-store' });
    if (res && res.ok) cache.put(fallbackUrl || request, res.clone()).catch(() => {});
    return res;
  } catch (_) {
    const cached = await cache.match(fallbackUrl || request, { ignoreSearch: true });
    if (cached) return cached;
    throw _;
  }
}

async function cacheFirst(request) {
  const cache = await caches.open(CACHE);
  const cached = await cache.match(request, { ignoreSearch: true });
  if (cached) return cached;
  const res = await fetch(request);
  if (res && res.ok) cache.put(request, res.clone()).catch(() => {});
  return res;
}

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;
  const url = new URL(req.url);
  if (url.origin !== self.location.origin) return;
  const path = url.pathname;
  // Heavy / dynamic resources stay on the normal network stack.
  if (req.headers.has('range') || path.endsWith('.wasm') || path.endsWith('.wasm.gz') ||
      path.includes('/sdk/') || path.includes('/api/') || path.endsWith('.php')) {
    return;
  }
  if (req.mode === 'navigate') {
    event.respondWith(networkFirst(req, './index.html'));
    return;
  }
  if (path.endsWith('/index.html') || path.endsWith('/wasm_exec.js')) {
    event.respondWith(networkFirst(req));
    return;
  }
  if (/\.(svg|png|ico|webmanifest)$/i.test(path)) {
    event.respondWith(cacheFirst(req));
  }
});