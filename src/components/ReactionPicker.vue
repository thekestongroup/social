<script setup lang="ts">
// The add-a-reaction button: opens the full emoji picker straight away,
// your most-used emoji first (or only your organisation's set list, if it
// limits reactions).
import { SmilePlus } from '@lucide/vue'
import { Button, EmojiPicker, Popover } from '@thekestongroup/ui'
import { useI18n } from 'vue-i18n'
import { frequentEmoji, noteEmoji } from '../lib/emoji'
import { limitedTo, loadFavourites, used } from '../lib/reactions'

const emit = defineEmits<{ pick: [emoji: string] }>()
const { t } = useI18n()

function pick(emoji: string, close: () => void) {
  used(emoji)
  noteEmoji(emoji)
  emit('pick', emoji)
  close()
}
</script>

<template>
  <Popover :ui="{ content: 'overflow-hidden p-0' }" @update:open="(o?: boolean) => o && loadFavourites()">
    <Button variant="ghost" size="sm" square :aria-label="t('reactions.add')" :title="t('reactions.add')"><SmilePlus /></Button>
    <template #content="{ close }">
      <EmojiPicker autofocus gutter="md" :recent="limitedTo ? undefined : frequentEmoji" :only="limitedTo ?? undefined" @pick="(e) => pick(e, close)" />
    </template>
  </Popover>
</template>
