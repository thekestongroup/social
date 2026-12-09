// The service worker: keeps every file of this version of the app, and
// answers from them first. Made by pwa/plugin.ts when the app is built.
//
// - The app's own pages and files: from what's kept (nothing to download,
//   however slow the connection). The app's routes all get index.html.
// - /config.json: fresh if it can be, otherwise the last one.
// - Everything else (the API, uploaded files, Keston ID): straight to the
//   network, never kept.
//
// A new version downloads in the background and waits; the app offers to
// switch to it (lib/pwa.ts), which sends 'update'.
const NAME = __NAME__
const VERSION = __VERSION__
const FILES = __FILES__
const CACHE = `${NAME}-${VERSION}`
const CONFIG = `${NAME}-config`

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE).then((c) => c.addAll(FILES.map((f) => new Request(f, { cache: 'reload' })))),
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith(`${NAME}-`) && k !== CACHE && k !== CONFIG).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('message', (event) => {
  if (event.data === 'update') self.skipWaiting()
})

const own = new Set(FILES)
const data = /^\/(api|media|csp-report)(\/|$)/

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return
  const url = new URL(req.url)
  if (url.origin !== self.location.origin || data.test(url.pathname)) return

  if (url.pathname === '/config.json') {
    event.respondWith(
      fetch(req)
        .then((res) => {
          if (res.ok) {
            const copy = res.clone()
            caches.open(CONFIG).then((c) => c.put('/config.json', copy))
          }
          return res
        })
        .catch(() => caches.open(CONFIG).then((c) => c.match('/config.json')).then((r) => r || Response.error())),
    )
    return
  }

  if (req.mode === 'navigate') {
    event.respondWith(caches.open(CACHE).then((c) => c.match('/')).then((r) => r || fetch(req)))
    return
  }

  if (own.has(url.pathname)) {
    event.respondWith(caches.open(CACHE).then((c) => c.match(url.pathname)).then((r) => r || fetch(req)))
  }
})
