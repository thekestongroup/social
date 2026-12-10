<script setup lang="ts">
// On a phone: press and hold a message for this drawer from the bottom, like
// Discord's: react (your quick reactions, or any emoji), then the message's
// actions. On a computer the same things are on the message's hover bar.
import { Copy, Ellipsis, type LucideIcon } from '@lucide/vue'
import { Button, Input, Slideover } from '@thekestongroup/ui'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Message } from '../lib/api'
import { displayName } from '../lib/nicknames'
import { firstEmoji, limitedTo, loadFavourites, quickReactions, used } from '../lib/reactions'

export interface SheetAction {
  label: string
  icon?: LucideIcon
  disabled?: boolean
  hint?: string
  onSelect: () => void
}

const props = defineProps<{ message?: Message; actions: SheetAction[] }>()
const emit = defineEmits<{ close: []; react: [emoji: string]; copyText: [] }>()
const { t } = useI18n()

const open = computed({
  get: () => !!props.message,
  set: (o) => !o && emit('close'),
})
const other = ref(false)
const typed = ref('')
const wrong = ref(false)
watch(open, (o) => {
  if (o) loadFavourites()
  other.value = false
  typed.value = ''
  wrong.value = false
})

function react(emoji: string) {
  used(emoji)
  emit('react', emoji)
  emit('close')
}
function reactTyped() {
  const e = firstEmoji(typed.value)
  if (!e) return void (wrong.value = true)
  react(e)
}
function run(a: SheetAction) {
  emit('close')
  a.onSelect()
}
</script>

<template>
  <Slideover
    v-model:open="open"
    side="bottom"
    :title="message ? t('messages.from', { name: displayName(message.author) }) : ''"
  >
    <template #body>
      <div v-if="message" class="flex flex-col gap-4 pb-2">
        <form v-if="other" class="flex items-end gap-2" @submit.prevent="reactTyped">
          <Input
            v-model="typed"
            :label="t('reactions.otherLabel')"
            :placeholder="t('reactions.otherHint')"
            :error-text="wrong ? t('reactions.notEmoji') : undefined"
            autofocus
            class="flex-1"
            @update:model-value="wrong = false"
          />
          <Button type="submit" variant="primary">{{ t('reactions.react') }}</Button>
        </form>
        <!-- One row, sharing the width. -->
        <div v-else-if="!message.deleted" class="flex gap-1.5" role="group" :aria-label="t('reactions.add')">
          <Button v-for="e in quickReactions" :key="e" size="lg" class="min-w-0 flex-1 px-0" :aria-label="t('reactions.reactWith', { emoji: e })" @click="react(e)">
            <span class="text-xl" aria-hidden="true">{{ e }}</span>
          </Button>
          <Button v-if="!limitedTo" size="lg" class="min-w-0 flex-1 px-0" :aria-label="t('reactions.other')" @click="other = true"><Ellipsis /></Button>
        </div>
        <div class="flex flex-col">
          <Button v-if="message.body && !message.deleted" variant="ghost" size="lg" class="justify-start" @click="emit('copyText'); emit('close')">
            <template #leading><Copy /></template>
            {{ t('messages.copyText') }}
          </Button>
          <Button v-for="a in actions" :key="a.label" variant="ghost" size="lg" class="justify-start" :disabled="a.disabled" :title="a.hint" @click="run(a)">
            <template v-if="a.icon" #leading><component :is="a.icon" /></template>
            {{ a.label }}
          </Button>
        </div>
      </div>
    </template>
  </Slideover>
</template>
