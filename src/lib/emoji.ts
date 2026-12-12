// Emoji you've used lately on this device (in messages and reactions), for
// the emoji picker's "Frequently used" row: the latest first.
import { commonEmoji, emojiUrl } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { quickReactions } from './reactions'

const KEY = 'keston-social:recent-emoji'
const MAX = 36

function readList(key: string): string[] {
  try {
    const raw = JSON.parse(localStorage.getItem(key) ?? '[]') as unknown
    return Array.isArray(raw) ? raw.filter((v): v is string => typeof v === 'string') : []
  } catch {
    return []
  }
}

const recent = ref<string[]>(readList(KEY))

/** Counts an emoji as used (sent or reacted with). */
export function noteEmoji(emoji: string) {
  recent.value = [emoji, ...recent.value.filter((e) => e !== emoji)].slice(0, MAX)
  localStorage.setItem(KEY, JSON.stringify(recent.value))
}

/** For EmojiPicker's `recent`: yours lately, then your quick reactions. */
export const frequentEmoji = computed(() => [...new Set([...recent.value, ...quickReactions.value])])

/**
 * Keeps the common emoji's pictures (and yours lately) on the device ahead
 * of time, so they show straight away on a slow connection, or none. The
 * service worker keeps each picture as it's fetched; this fetches them one
 * at a time in the background, once (new ones only, on later launches).
 * Skipped when the browser's saving data.
 */
export async function keepEmojiAhead() {
  const sw = navigator.serviceWorker
  const connection = (navigator as Navigator & { connection?: { saveData?: boolean } }).connection
  if (!sw?.controller || connection?.saveData) return
  const KEPT = 'keston-social:emoji-kept'
  const kept = new Set<string>(readList(KEPT))
  const wanted = [...new Set([...recent.value, ...quickReactions.value, ...commonEmoji])].filter((e) => !kept.has(e))
  for (const e of wanted) {
    if (!navigator.onLine) return
    try {
      const res = await fetch(emojiUrl(e), { priority: 'low' } as RequestInit)
      if (!res.ok) continue
      kept.add(e)
      localStorage.setItem(KEPT, JSON.stringify([...kept]))
    } catch {
      return
    }
  }
}
