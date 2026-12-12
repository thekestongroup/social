<script setup lang="ts">
// Emoji reactions under a message or a reply: each one used, with how many,
// pressed if it's yours (tap to add or take back), and a button to add one.
import { Button, Emoji, useNotifications } from '@thekestongroup/ui'
import { useI18n } from 'vue-i18n'
import type { Reaction } from '../lib/api'
import ReactionPicker from './ReactionPicker.vue'

const props = defineProps<{
  reactions: Reaction[]
  /** Adds (on) or takes back an emoji; answers with the reactions now. */
  react: (emoji: string, on: boolean) => Promise<Reaction[]>
  /** No add button (it's elsewhere, as in chats). */
  noAdd?: boolean
}>()
const emit = defineEmits<{ 'update:reactions': [Reaction[]] }>()
const { t } = useI18n()
const { notify } = useNotifications()

defineExpose({ toggle })

async function toggle(emoji: string) {
  const had = props.reactions.find((r) => r.emoji === emoji)
  const on = !had?.mine
  // Straight away, then what the server says.
  const before = props.reactions
  const next = had
    ? props.reactions
        .map((r) => (r.emoji === emoji ? { ...r, mine: on, count: r.count + (on ? 1 : -1) } : r))
        .filter((r) => r.count > 0)
    : [...props.reactions, { emoji, count: 1, mine: true }]
  emit('update:reactions', next)
  try {
    emit('update:reactions', await props.react(emoji, on))
  } catch (e) {
    emit('update:reactions', before)
    notify({ type: 'error', title: t('reactions.couldntReact'), description: e instanceof Error ? e.message : String(e) })
  }
}
</script>

<template>
  <!-- New ones pop in, and the others slide aside for them. -->
  <TransitionGroup
    tag="div"
    class="relative flex flex-wrap items-center gap-1"
    enter-active-class="transition-[scale,opacity] duration-200 ease-out motion-reduce:transition-none"
    enter-from-class="scale-50 opacity-0"
    leave-active-class="absolute transition-[scale,opacity] duration-150 ease-in motion-reduce:transition-none"
    leave-to-class="scale-50 opacity-0"
    move-class="transition-transform duration-200 ease-out motion-reduce:transition-none"
  >
    <Button
      v-for="r in reactions"
      :key="r.emoji"
      size="sm"
      :variant="r.mine ? 'basic' : 'ghost'"
      :aria-pressed="r.mine"
      :aria-label="t('reactions.label', { emoji: r.emoji, n: r.count }, r.count)"
      :class="r.mine ? 'border-accent text-accent-fg' : 'border-ink/10'"
      @click="toggle(r.emoji)"
    >
      <span class="inline-flex items-center gap-1" aria-hidden="true"><Emoji :emoji="r.emoji" decorative class="size-4" />{{ r.count }}</span>
    </Button>
    <ReactionPicker v-if="!noAdd" key="add" @pick="toggle" />
  </TransitionGroup>
</template>
