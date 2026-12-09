<script setup lang="ts">
// The add-a-reaction button: your most-used emoji (or your organisation's
// set list, if it limits reactions), and … for any other emoji.
import { Ellipsis, SmilePlus } from '@lucide/vue'
import { Button, Input, Popover } from '@thekestongroup/ui'
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { firstEmoji, limitedTo, loadFavourites, quickReactions, used } from '../lib/reactions'

const emit = defineEmits<{ pick: [emoji: string] }>()
const { t } = useI18n()

const other = ref(false)
const typed = ref('')
const wrong = ref(false)

function opened(open: boolean) {
  if (open) return void loadFavourites()
  other.value = false
  typed.value = ''
  wrong.value = false
}
function pick(emoji: string, close: () => void) {
  used(emoji)
  emit('pick', emoji)
  close()
}
function pickTyped(close: () => void) {
  const e = firstEmoji(typed.value)
  if (!e) return void (wrong.value = true)
  pick(e, close)
}
</script>

<template>
  <Popover :ui="{ content: 'p-1' }" @update:open="opened">
    <Button variant="ghost" size="sm" square :aria-label="t('reactions.add')" :title="t('reactions.add')"><SmilePlus /></Button>
    <template #content="{ close }">
      <form v-if="other" class="flex items-end gap-1 p-1" @submit.prevent="pickTyped(close)">
        <Input
          v-model="typed"
          :label="t('reactions.otherLabel')"
          :placeholder="t('reactions.otherHint')"
          :error-text="wrong ? t('reactions.notEmoji') : undefined"
          autofocus
          class="w-44"
          @update:model-value="wrong = false"
        />
        <Button type="submit" variant="primary" size="sm">{{ t('reactions.react') }}</Button>
      </form>
      <div v-else class="flex gap-0.5" role="group" :aria-label="t('reactions.add')">
        <Button v-for="e in quickReactions" :key="e" variant="ghost" size="sm" square :aria-label="t('reactions.reactWith', { emoji: e })" @click="pick(e, close)">
          <span class="text-base" aria-hidden="true">{{ e }}</span>
        </Button>
        <Button v-if="!limitedTo" variant="ghost" size="sm" square :aria-label="t('reactions.other')" :title="t('reactions.other')" @click="other = true">
          <Ellipsis />
        </Button>
      </div>
    </template>
  </Popover>
</template>
