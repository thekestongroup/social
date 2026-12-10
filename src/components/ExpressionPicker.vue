<script setup lang="ts">
// On a computer: the GIF, sticker and smiley buttons by the message box,
// each opening the GIFs, stickers and emoji picker on its own tab (like
// Discord's). Emoji keep it open, so you can add a few.
import { Smile, Sticker } from '@lucide/vue'
import { Button, Popover } from '@thekestongroup/ui'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Gif } from '../lib/api'
import ExpressionTabs, { type ExpressionTab } from './ExpressionTabs.vue'

defineProps<{ start: ExpressionTab; gifs: boolean }>()
const emit = defineEmits<{ gif: [gif: Gif]; emoji: [emoji: string] }>()
const { t } = useI18n()
// Opened afresh each time, on its button's tab.
const n = ref(0)
</script>

<template>
  <Popover :ui="{ content: 'h-[28rem] w-[23rem] max-w-[calc(100vw-1rem)] overflow-hidden p-0 pt-1' }" @update:open="(o?: boolean) => o && n++">
    <Button v-if="start === 'gifs'" variant="ghost" size="sm" type="button" :aria-label="t('gifs.add')" class="font-bold">{{ t('attachments.gif') }}</Button>
    <Button v-else-if="start === 'stickers'" variant="ghost" size="sm" square type="button" :aria-label="t('expressions.addSticker')" :title="t('expressions.addSticker')"><Sticker /></Button>
    <Button v-else variant="ghost" size="sm" square type="button" :aria-label="t('expressions.addEmoji')" :title="t('expressions.addEmoji')"><Smile /></Button>
    <template #content="{ close }">
      <ExpressionTabs :key="n" :start="start" :gifs="gifs" @gif="(g) => (emit('gif', g), close())" @emoji="(e) => emit('emoji', e)" />
    </template>
  </Popover>
</template>
