import { reactive } from 'vue'
import { api, type Presence } from './api'
import { onLive } from './live'

/**
 * Who's online, away or offline (and when they were last seen), like Teams
 * and WhatsApp. Pages ask for the people they show (watch), and it stays
 * current from live "presence" events. People who don't share theirs with
 * you aren't in it.
 */
export const presence = reactive(new Map<string, Presence>())

const wanted = new Set<string>()
let pending: ReturnType<typeof setTimeout> | undefined
const queue = new Set<string>()

async function fetchNow(ids: string[]) {
  if (!ids.length) return
  try {
    const list = await api.presence(ids)
    for (const id of ids) presence.delete(id)
    for (const p of list) presence.set(p.userId, p)
  } catch {
    // Not now: the next event or page asks again.
  }
}

function fetchSoon(ids: Iterable<string>) {
  for (const id of ids) queue.add(id)
  clearTimeout(pending)
  pending = setTimeout(() => {
    const ids = [...queue]
    queue.clear()
    for (let i = 0; i < ids.length; i += 200) void fetchNow(ids.slice(i, i + 200))
  }, 50)
}

/** Keep these people's status current. */
export function watchPresence(ids: (string | undefined)[]) {
  const fresh = ids.filter((id): id is string => !!id && !wanted.has(id))
  for (const id of fresh) wanted.add(id)
  if (fresh.length) fetchSoon(fresh)
}

let started = false
/**
 * Start: tell the server when the app's hidden or nobody's used it for 5
 * minutes (away), and when it's used again; follow others' changes.
 */
export function startPresence() {
  if (started) return
  started = true
  onLive((e) => {
    if (e.type === 'presence' && e.userId && wanted.has(e.userId)) fetchSoon([e.userId])
  })
  // Reconnected after a while: statuses may have moved on.
  setInterval(() => {
    if (wanted.size && document.visibilityState === 'visible') fetchSoon(wanted)
  }, 60_000)

  let away = false
  let idle: ReturnType<typeof setTimeout> | undefined
  const set = (v: boolean) => {
    if (v === away) return
    away = v
    api.setAway(v).catch(() => undefined)
  }
  const used = () => {
    clearTimeout(idle)
    idle = setTimeout(() => set(true), 5 * 60_000)
    if (document.visibilityState === 'visible') set(false)
  }
  for (const ev of ['pointerdown', 'keydown', 'scroll', 'touchstart'] as const) window.addEventListener(ev, used, { passive: true })
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') set(true)
    else used()
  })
  used()
}
