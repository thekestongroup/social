<script setup lang="ts">
// Above the message box while replying: who to, the start of their
// message, and a cross to stop replying.
import { CornerUpLeft, X } from '@lucide/vue'
import { Button, EmojiText } from '@thekestongroup/ui'
import { useI18n } from 'vue-i18n'
import type { Message } from '../lib/api'
import { displayName } from '../lib/nicknames'

defineProps<{ message: Message }>()
const emit = defineEmits<{ cancel: [] }>()
const { t } = useI18n()
</script>

<template>
  <div class="mb-1.5 flex min-w-0 items-center gap-2 rounded-md bg-surface-muted py-1 pr-1 pl-2.5 text-xs text-ink/65" role="status">
    <CornerUpLeft class="size-3.5 shrink-0" aria-hidden="true" />
    <span class="min-w-0 flex-1 truncate">
      {{ t('messages.replyingTo') }}
      <span class="font-bold text-ink"><EmojiText :text="message.author ? displayName(message.author) : t('people.deleted')" :jumbo="false" /></span>
      <template v-if="message.body">: <EmojiText :text="message.body" :jumbo="false" /></template>
    </span>
    <Button variant="ghost" size="sm" square :aria-label="t('messages.stopReplying')" :title="t('messages.stopReplying')" @click="emit('cancel')"><X /></Button>
  </div>
</template>
