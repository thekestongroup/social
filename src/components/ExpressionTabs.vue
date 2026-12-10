<script setup lang="ts">
// Emoji | GIFs | Stickers: the inside of the picker by the
// message box (a popover on a computer, a panel in place of the keyboard on
// a phone).
import { EmojiPicker, Tabs } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Gif } from '../lib/api'
import { frequentEmoji, noteEmoji } from '../lib/emoji'
import GifBrowser from './GifBrowser.vue'

export type ExpressionTab = 'emoji' | 'gifs' | 'stickers'
const props = defineProps<{
  start: ExpressionTab
  /** GIFs and stickers are allowed (Giphy's set up, and the organisation lets them). */
  gifs: boolean
  /** On a phone: categories along the bottom, bigger emoji, and a delete key. */
  phone?: boolean
}>()
const emit = defineEmits<{ gif: [gif: Gif]; emoji: [emoji: string]; backspace: [] }>()
const { t } = useI18n()

const tab = ref<string>(props.gifs ? props.start : 'emoji')
const options = computed(() => [
  { value: 'emoji', label: t('expressions.emoji') },
  { value: 'gifs', label: t('expressions.gifs') },
  { value: 'stickers', label: t('expressions.stickers') },
])
function pickEmoji(e: string) {
  noteEmoji(e)
  emit('emoji', e)
}
</script>

<template>
  <!-- Keston UI's Tabs, sharing the width; the open tab fills the rest. -->
  <Tabs
    v-if="gifs"
    v-model="tab"
    :tabs="options"
    :label="t('expressions.label')"
    block
    :ui="{ list: 'px-3 pt-1', content: 'flex min-h-0 flex-1 flex-col' }"
    class="h-full min-h-0 gap-1"
  >
    <template #emoji>
      <EmojiPicker :recent="frequentEmoji" :nav="phone ? 'bottom' : 'side'" :backspace="phone" :autofocus="!phone" :gutter="phone ? 'sm' : 'md'" class="h-auto min-h-0 w-full max-w-none flex-1" @pick="pickEmoji" @backspace="emit('backspace')" />
    </template>
    <!-- The tabs' line and the emoji picker's reach the edges; GIFs keep a margin. -->
    <template #gifs><GifBrowser class="px-3 pb-3" @pick="(g) => emit('gif', g)" /></template>
    <template #stickers><GifBrowser stickers class="px-3 pb-3" @pick="(g) => emit('gif', g)" /></template>
  </Tabs>
  <EmojiPicker
    v-else
    :recent="frequentEmoji"
    :nav="phone ? 'bottom' : 'side'"
    :backspace="phone"
    :autofocus="!phone"
    :gutter="phone ? 'sm' : 'md'"
    class="h-full min-h-0 w-full max-w-none"
    @pick="pickEmoji"
    @backspace="emit('backspace')"
  />
</template>
