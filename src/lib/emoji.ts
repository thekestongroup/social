// Emoji you've used lately on this device (in messages and reactions), for
// the emoji picker's "Frequently used" row: the latest first.
import { computed, ref } from 'vue'
import { quickReactions } from './reactions'

const KEY = 'keston-social:recent-emoji'
const MAX = 36

const recent = ref<string[]>(JSON.parse(localStorage.getItem(KEY) ?? '[]') as string[])

/** Counts an emoji as used (sent or reacted with). */
export function noteEmoji(emoji: string) {
  recent.value = [emoji, ...recent.value.filter((e) => e !== emoji)].slice(0, MAX)
  localStorage.setItem(KEY, JSON.stringify(recent.value))
}

/** For EmojiPicker's `recent`: yours lately, then your quick reactions. */
export const frequentEmoji = computed(() => [...new Set([...recent.value, ...quickReactions.value])])
