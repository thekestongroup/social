<script setup lang="ts">
// The add-a-reaction button: opens the full emoji picker straight away,
// your most-used emoji first (or only your organisation's set list, if it
// limits reactions). In a popover on a computer; in a drawer on a phone.
import { SmilePlus } from '@lucide/vue'
import { Button, Drawer, EmojiPicker, Popover } from '@thekestongroup/ui'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { frequentEmoji, noteEmoji } from '../lib/emoji'
import { limitedTo, loadFavourites, used } from '../lib/reactions'

const emit = defineEmits<{ pick: [emoji: string] }>()
const { t } = useI18n()

const phone = typeof window !== 'undefined' && window.matchMedia('(max-width: 767px) and (pointer: coarse)').matches
const drawerOpen = ref(false)

function pick(emoji: string, close: () => void) {
  used(emoji)
  noteEmoji(emoji)
  emit('pick', emoji)
  close()
}
function openDrawer() {
  void loadFavourites()
  drawerOpen.value = true
}
</script>

<template>
  <template v-if="phone">
    <Button variant="ghost" size="sm" square :aria-label="t('reactions.add')" :title="t('reactions.add')" @click="openDrawer"><SmilePlus /></Button>
    <Drawer v-model:open="drawerOpen" :title="t('reactions.add')" height="75dvh">
      <EmojiPicker
        :recent="limitedTo ? undefined : frequentEmoji"
        :only="limitedTo ?? undefined"
        nav="bottom"
        class="h-auto min-h-0 w-full max-w-none flex-1"
        @pick="(e) => pick(e, () => (drawerOpen = false))"
      />
    </Drawer>
  </template>
  <Popover v-else :ui="{ content: 'overflow-hidden p-0' }" @update:open="(o?: boolean) => o && loadFavourites()">
    <Button variant="ghost" size="sm" square :aria-label="t('reactions.add')" :title="t('reactions.add')"><SmilePlus /></Button>
    <template #content="{ close }">
      <EmojiPicker autofocus gutter="md" :recent="limitedTo ? undefined : frequentEmoji" :only="limitedTo ?? undefined" @pick="(e) => pick(e, close)" />
    </template>
  </Popover>
</template>
