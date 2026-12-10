import { currentUser } from './auth'

/**
 * Live updates while the app is open: the API's event stream (/api/events),
 * read with fetch so it can carry the token. It reconnects when it drops,
 * and when the token is renewed (the server ends the stream when it runs out).
 */
export interface LiveEvent {
  type: 'message' | 'chat' | 'server' | 'typing' | 'presence' | 'read' | 'listen' | 'profile' | 'notification'
  chatId?: string
  serverId?: string
  channelId?: string
  messageId?: string
  /** Typing: who. Presence: whose status changed. Read: who read the chat. Profile: whose name or picture changed. */
  userId?: string
  userName?: string
  /** Listen: someone's listening to a voice message (messageId, mediaId). */
  mediaId?: string
  ranges?: Array<[number, number]>
  position?: number
  playing?: boolean
  rate?: number
}

type Listener = (e: LiveEvent) => void
const listeners = new Set<Listener>()
let running = false

/** Calls fn for every event until the returned function is called. */
export function onLive(fn: Listener): () => void {
  listeners.add(fn)
  start()
  return () => listeners.delete(fn)
}

function start() {
  if (running) return
  running = true
  void loop()
}

async function loop() {
  for (;;) {
    const user = await currentUser()
    if (!user) {
      // Signed out (or the token's run out): the next API call signs in again.
      await sleep(5000)
      continue
    }
    try {
      const res = await fetch('/api/events', { headers: { Authorization: `Bearer ${user.access_token}` } })
      if (!res.ok || !res.body) throw new Error(res.statusText)
      await read(res.body)
    } catch {
      // Dropped: try again shortly.
    }
    await sleep(2000)
  }
}

async function read(body: ReadableStream<Uint8Array>) {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  for (;;) {
    const { value, done } = await reader.read()
    if (done) return
    buffer += decoder.decode(value, { stream: true })
    let end: number
    while ((end = buffer.indexOf('\n\n')) >= 0) {
      const block = buffer.slice(0, end)
      buffer = buffer.slice(end + 2)
      const data = block
        .split('\n')
        .filter((l) => l.startsWith('data: '))
        .map((l) => l.slice(6))
        .join('\n')
      if (!data) continue
      try {
        const e = JSON.parse(data) as LiveEvent
        for (const fn of listeners) fn(e)
      } catch {
        // Not an event.
      }
    }
  }
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))
