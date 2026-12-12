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
const WORDS = `${NAME}-words`
// Emoji pictures (Twemoji), kept as they're first shown, for every version.
const EMOJI = `${NAME}-emoji`

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches.open(CACHE).then((c) => c.addAll(FILES.map((f) => new Request(f, { cache: 'reload' })))),
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k.startsWith(`${NAME}-`) && k !== CACHE && k !== CONFIG && k !== WORDS && k !== EMOJI).map((k) => caches.delete(k))))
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

  if (url.pathname.startsWith('/emoji/')) {
    event.respondWith(
      caches.open(EMOJI).then((c) =>
        c.match(url.pathname).then(
          (hit) =>
            hit ||
            fetch(req).then((res) => {
              if (res.ok) c.put(url.pathname, res.clone())
              return res
            }),
        ),
      ),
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

// ── Notifications (Web Push) ────────────────────────────────────────────
// The server sends {kind, from, where, text, attachment, title, body, url,
// tag, badge} (api/internal/push); badge: their unread messages, shown as
// the number on the app's icon where the device can (home screen apps). Shown in the app's language: the app sends its
// words ('words') when notifications are turned on and each time it opens;
// until then, the server's English.

self.addEventListener('message', (event) => {
  if (event.data && event.data.type === 'words') {
    event.waitUntil(
      caches.open(WORDS).then((c) => c.put('/words', new Response(JSON.stringify(event.data.words), { headers: { 'Content-Type': 'application/json' } }))),
    )
  }
})

function fill(s, values) {
  return s.replace(/\{(\w+)\}/g, (_, k) => values[k] ?? '')
}

async function words() {
  try {
    const r = await caches.open(WORDS).then((c) => c.match('/words'))
    return r ? await r.json() : null
  } catch {
    return null
  }
}

async function show(n) {
  const w = await words()
  let title = n.title
  let body = n.body
  if (w) {
    const text = n.text || (w.attachments && w.attachments[n.attachment]) || n.body
    if (n.kind === 'message') {
      title = n.where || n.from
      body = n.where ? fill(w.from, { name: n.from, text }) : text
    } else if (n.kind === 'mention') {
      title = n.where ? fill(w.mentionedIn, { name: n.from, where: n.where }) : fill(w.mentioned, { name: n.from })
      body = text
    } else if (n.kind === 'reply' && w.repliedIn) {
      title = fill(w.repliedIn, { name: n.from, where: n.where })
      body = text
    } else if (n.kind === 'live' && w.videoLive) {
      title = n.attachment === 'short' ? w.shortLive : w.videoLive
      body = n.text || w.tapToWatch
    } else if (n.kind === 'reaction' && w.reacted) {
      title = fill(w.reacted, { name: n.from, emoji: n.emoji })
      body = text
    }
  }
  if (typeof n.badge === 'number' && self.navigator.setAppBadge) {
    await (n.badge ? self.navigator.setAppBadge(n.badge) : self.navigator.clearAppBadge()).catch(() => undefined)
  }
  // Each message its own notification (a tag of its own), so every one pops
  // up: iPhones don't support renotify, so one that replaced the chat's last
  // notification arrived silently. They're grouped under the app anyway, and
  // opening the chat clears its ones ('read', below). data.group: the chat.
  await self.registration.showNotification(title, {
    body,
    tag: `${n.tag}:${Date.now()}`,
    // The sender's picture where the device shows one (not iPhones).
    icon: n.icon || '/icons/icon-192.png',
    data: { url: n.url, group: n.tag },
  })
}

// The app opened a chat (or channel): its notifications have been seen.
self.addEventListener('message', (event) => {
  if (!event.data || event.data.type !== 'read' || !event.data.group) return
  event.waitUntil(
    self.registration.getNotifications().then((list) => {
      for (const n of list) if (n.data && n.data.group === event.data.group) n.close()
    }),
  )
})

self.addEventListener('push', (event) => {
  let n
  try {
    n = event.data.json()
  } catch {
    return
  }
  event.waitUntil(show(n))
})

// Tapping one: the app, at the chat (or post, or channel). An open window
// goes there; otherwise a new one opens.
self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const target = new URL((event.notification.data && event.notification.data.url) || '/', self.location.origin)
  // Only somewhere in the app; the app's router takes a path.
  const path = target.origin === self.location.origin ? target.pathname + target.search + target.hash : '/'
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then(async (list) => {
      // The app's already open: it goes there itself (no reload, and phones
      // don't let a notification reload a page). The one in front first.
      const ours = list.filter((c) => new URL(c.url).origin === self.location.origin)
      const c = ours.find((x) => x.focused) || ours.find((x) => x.visibilityState === 'visible') || ours[0]
      if (c) {
        c.postMessage({ type: 'open', url: path })
        return c.focus().catch(() => undefined)
      }
      return self.clients.openWindow(path)
    }),
  )
})

