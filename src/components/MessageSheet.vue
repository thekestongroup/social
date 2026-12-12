<script setup lang="ts">
// On a phone: press and hold a message for this drawer from the bottom, like
// Discord's: react (your quick reactions, or any emoji), then the message's
// actions. On a computer the same things are on the message's hover bar.
import { Copy, Smile, type LucideIcon } from '@lucide/vue'
import { ActionList, Button, Emoji, EmojiPicker, Slideover, type ActionListItem } from '@thekestongroup/ui'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Message } from '../lib/api'
import { displayName } from '../lib/nicknames'
import { frequentEmoji, noteEmoji } from '../lib/emoji'
import { doubleTapReaction, limitedTo, loadFavourites, quickReactions, setDoubleTapReaction, used } from '../lib/reactions'

export interface SheetAction {
  label: string
  icon?: LucideIcon
  disabled?: boolean
  hint?: string
  /** Can't be undone (Delete): red, in a group of its own. */
  danger?: boolean
  /** Actions on the message (Edit) come first, then copying, then Delete. */
  group?: 'edit' | 'copy'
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
watch(open, (o) => {
  if (o) loadFavourites()
  other.value = false
})

// Holding one of the quick emoji makes it your double-tap reaction (like
// Discord); a tap reacts with it.
let holdTimer: ReturnType<typeof setTimeout> | undefined
let held = false
function holdEmoji(emoji: string) {
  held = false
  clearTimeout(holdTimer)
  holdTimer = setTimeout(() => {
    held = true
    navigator.vibrate?.(10)
    void setDoubleTapReaction(emoji, { saved: t('reactions.doubleTapSet', { emoji }), failed: t('reactions.doubleTapFailed') })
  }, 500)
}
const letGo = () => clearTimeout(holdTimer)
function tapEmoji(emoji: string) {
  if (held) return void (held = false)
  react(emoji)
}

function react(emoji: string) {
  used(emoji)
  noteEmoji(emoji)
  emit('react', emoji)
  emit('close')
}
// Edit; Copy text, Copy link; Delete.
const groups = computed(() => {
  const m = props.message
  if (!m) return []
  const item = (a: SheetAction, key: string): ActionListItem => ({ key, label: a.label, icon: a.icon, disabledReason: a.disabled ? a.hint : undefined, disabled: a.disabled && !a.hint, danger: a.danger })
  const all = props.actions.map((a, i) => ({ a, key: String(i) }))
  const copy: ActionListItem[] = m.body && !m.deleted ? [{ key: 'copyText', label: t('messages.copyText'), icon: Copy }] : []
  return [
    all.filter((x) => x.a.group === 'edit').map((x) => item(x.a, x.key)),
    [...copy, ...all.filter((x) => x.a.group === 'copy').map((x) => item(x.a, x.key))],
    all.filter((x) => !x.a.group).map((x) => item(x.a, x.key)),
  ].filter((g) => g.length)
})
function select(i?: ActionListItem) {
  emit('close')
  if (i?.key === 'copyText') return emit('copyText')
  props.actions[Number(i?.key)]?.onSelect()
}
</script>

<template>
  <Slideover
    v-model:open="open"
    side="bottom"
    :title="message ? t('messages.from', { name: displayName(message.author) }) : ''"
  >
    <template #body>
      <!-- Held open with a finger: nothing in it gets selected. -->
      <div v-if="message" class="flex flex-col gap-4 pb-2 select-none [-webkit-touch-callout:none]">
        <EmojiPicker v-if="other" :recent="frequentEmoji" nav="bottom" class="h-[60dvh] w-full max-w-none" @pick="(e) => react(e)" />
        <template v-else>
          <!-- One row of squares, sharing the width, then the smiley for any emoji. -->
          <div v-if="!message.deleted" class="flex gap-2" role="group" :aria-label="t('reactions.add')">
            <Button
              v-for="e in quickReactions"
              :key="e"
              size="lg"
              :class="['aspect-square h-auto min-w-0 flex-1 px-0', e === doubleTapReaction && 'ring-2 ring-accent ring-inset']"
              :aria-label="e === doubleTapReaction ? t('reactions.doubleTapCurrent', { emoji: e }) : t('reactions.reactWith', { emoji: e })"
              @pointerdown="holdEmoji(e)"
              @pointerup="letGo"
              @pointercancel="letGo"
              @pointerleave="letGo"
              @contextmenu.prevent
              @click="tapEmoji(e)"
            >
              <Emoji :emoji="e" decorative class="size-7" />
            </Button>
            <Button v-if="!limitedTo" size="lg" class="aspect-square h-auto min-w-0 flex-1 px-0 text-ink/65" :aria-label="t('reactions.other')" @click="other = true"><Smile class="size-7" /></Button>
          </div>
          <p v-if="!message.deleted && !limitedTo" class="-mt-2 text-xs text-ink/65">{{ t('reactions.doubleTapHint') }}</p>
          <!-- The actions in groups, like Discord's. -->
          <ActionList v-for="(g, i) in groups" :key="i" :items="g" :label="t('messages.actions')" :chevron="false" @select="select" />
        </template>
      </div>
    </template>
  </Slideover>
</template>
