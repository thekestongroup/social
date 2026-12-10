<script setup lang="ts">
// Emoji | GIFs | Stickers: the inside of the picker by the
// message box (a popover on a computer, a panel in place of the keyboard on
// a phone).
import { EmojiPicker, SegmentedControl } from '@thekestongroup/ui'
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
defineSlots<{ end?(): unknown }>()
const { t } = useI18n()

const tab = ref<ExpressionTab>(props.gifs ? props.start : 'emoji')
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
  <div class="flex h-full min-h-0 flex-col gap-3">
    <div v-if="gifs || $slots.end" class="flex items-center gap-2">
      <SegmentedControl v-if="gifs" v-model="tab" :label="t('expressions.label')" hide-label block :options="options" class="flex-1" />
      <slot name="end" />
    </div>
    <EmojiPicker
      v-if="tab === 'emoji'"
      :recent="frequentEmoji"
      :nav="phone ? 'bottom' : 'side'"
      :backspace="phone"
      class="h-auto min-h-0 w-full max-w-none flex-1 [&>div:first-child]:px-0"
      @pick="pickEmoji"
      @backspace="emit('backspace')"
    />
    <GifBrowser v-else-if="tab === 'gifs'" @pick="(g) => emit('gif', g)" />
    <GifBrowser v-else stickers @pick="(g) => emit('gif', g)" />
  </div>
</template>
