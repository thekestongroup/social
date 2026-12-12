// Time on Keston Social today (while it's on screen), for the take-a-break
// card in the Shorts feed: after 15 minutes, 30 minutes, an hour, and every
// hour after that, the next scroll is a break, not a video.
//
// Kept on this device (localStorage), per day, so reloading doesn't reset it.
import { ref } from 'vue'

const KEY = 'social.screenTime'
interface Saved {
  day: string
  seconds: number
  /** Breaks taken today: the next is due at breakAt(breaks) minutes. */
  breaks: number
}

const today = () => new Date().toLocaleDateString('en-CA') // YYYY-MM-DD, local
function read(): Saved {
  try {
    const s = JSON.parse(localStorage.getItem(KEY) ?? '') as Saved
    if (s.day === today()) return s
  } catch {
    // Nothing saved yet, or unreadable: a fresh day.
  }
  return { day: today(), seconds: 0, breaks: 0 }
}
const state = ref<Saved>(read())
const save = () => localStorage.setItem(KEY, JSON.stringify(state.value))

/** When the nth break (from 0) is due, in minutes: 15, 30, 60, 120, 180… */
export function breakAt(n: number): number {
  return n === 0 ? 15 : n === 1 ? 30 : (n - 1) * 60
}

/** A break is due: the next scroll in a feed of videos should be one. */
export function breakDue(): boolean {
  if (state.value.day !== today()) state.value = { day: today(), seconds: 0, breaks: 0 }
  return state.value.seconds >= breakAt(state.value.breaks) * 60
}

/** A break was shown: the next is at the next mark (skipping any passed). */
export function tookBreak() {
  const minutes = state.value.seconds / 60
  let n = state.value.breaks + 1
  while (breakAt(n) <= minutes) n++
  state.value = { ...state.value, breaks: n }
  save()
}

// Counting: every few seconds while the page is on screen.
const TICK = 5
let last = performance.now()
setInterval(() => {
  const now = performance.now()
  const elapsed = (now - last) / 1000
  last = now
  if (document.visibilityState !== 'visible') return
  const s = state.value.day === today() ? state.value : { day: today(), seconds: 0, breaks: 0 }
  // At most one tick's worth (a sleeping phone, a paused tab).
  state.value = { ...s, seconds: s.seconds + Math.min(elapsed, TICK * 2) }
  save()
}, TICK * 1000)
document.addEventListener('visibilitychange', () => (last = performance.now()))
