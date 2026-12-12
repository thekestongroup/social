// The reaction picker's quick row: the emoji you react with most (padded
// with common ones), or your organisation's set list if it limits reactions.
import { computed, ref } from 'vue'
import { useNotifications } from '@thekestongroup/ui'
import { api } from './api'
import { me } from './session'

const common = ['👍', '❤️', '😂', '😮', '😢', '🙏']
const QUICK = 6

const favourites = ref<string[]>()
let loading: Promise<void> | undefined

/** Loads your favourites once (the picker calls it when it opens). */
export function loadFavourites() {
  loading ??= api
    .favouriteReactions()
    .then((list) => void (favourites.value = list))
    .catch(() => void (loading = undefined))
  return loading
}

/** Your organisation's set list, or undefined for any emoji. */
export const limitedTo = computed(() => me.value?.can.reactions ?? undefined)

export const quickReactions = computed(() => {
  if (limitedTo.value) return limitedTo.value
  const out = [...(favourites.value ?? [])].slice(0, QUICK)
  for (const e of common) if (out.length < QUICK && !out.includes(e)) out.push(e)
  return out
})

/** Picking one counts towards your favourites straight away. */
export function used(emoji: string) {
  if (!favourites.value) return
  const rest = favourites.value.filter((e) => e !== emoji)
  // Moves up one place each use, so a one-off doesn't jump to the front.
  const at = favourites.value.indexOf(emoji)
  rest.splice(at < 0 ? rest.length : Math.max(0, at - 1), 0, emoji)
  favourites.value = rest
}

/** The first emoji in text, or undefined if it doesn't start with one. */
export function firstEmoji(text: string) {
  const first = [...new Intl.Segmenter().segment(text.trim())][0]?.segment
  return first && /\p{Extended_Pictographic}|\p{Regional_Indicator}|[#*0-9]️?⃣/u.test(first) ? first : undefined
}

// ── Double-tap a message to react ───────────────────────────────────────
/** What double-tapping a message reacts with (❤️ unless they've chosen). */
export const doubleTapReaction = computed(() => me.value?.preferences?.doubleTapReaction || '❤️')
/** Makes an emoji the double-tap reaction (holding it in the message menu). */
export async function setDoubleTapReaction(emoji: string, done: { saved: string; failed: string }) {
  const { notify } = useNotifications()
  if (!me.value) return
  const was = me.value.preferences
  me.value.preferences = { autoContinueVoice: true, ...was, doubleTapReaction: emoji }
  try {
    me.value.preferences = await api.setPreferences({ doubleTapReaction: emoji })
    notify({ type: 'success', title: done.saved })
  } catch (e) {
    me.value.preferences = was
    notify({ type: 'error', title: done.failed, description: e instanceof Error ? e.message : String(e) })
  }
}
