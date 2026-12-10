<script setup lang="ts">
// The add-a-reaction button: your most-used emoji (or your organisation's
// set list, if it limits reactions), and … for the full emoji picker.
import { Ellipsis, SmilePlus } from '@lucide/vue'
import { Button, Emoji, EmojiPicker, Popover } from '@thekestongroup/ui'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { frequentEmoji, noteEmoji } from '../lib/emoji'
import { limitedTo, loadFavourites, quickReactions, used } from '../lib/reactions'

const emit = defineEmits<{ pick: [emoji: string] }>()
const { t } = useI18n()

const other = ref(false)

function opened(open: boolean) {
  if (open) return void loadFavourites()
  other.value = false
}
function pick(emoji: string, close: () => void) {
  used(emoji)
  noteEmoji(emoji)
  emit('pick', emoji)
  close()
}
</script>

<template>
  <Popover :ui="{ content: 'p-1' }" @update:open="opened">
    <Button variant="ghost" size="sm" square :aria-label="t('reactions.add')" :title="t('reactions.add')"><SmilePlus /></Button>
    <template #content="{ close }">
      <EmojiPicker v-if="other" :recent="frequentEmoji" @pick="(e) => pick(e, close)" />
      <div v-else class="flex gap-0.5" role="group" :aria-label="t('reactions.add')">
        <Button v-for="e in quickReactions" :key="e" variant="ghost" size="sm" square :aria-label="t('reactions.reactWith', { emoji: e })" @click="pick(e, close)">
          <Emoji :emoji="e" decorative class="size-[1.125rem]" />
        </Button>
        <Button v-if="!limitedTo" variant="ghost" size="sm" square :aria-label="t('reactions.other')" :title="t('reactions.other')" @click="other = true">
          <Ellipsis />
        </Button>
      </div>
    </template>
  </Popover>
</template>
