<script setup lang="ts">
// A green (online) or yellow (away) dot on someone's picture, like Teams.
// Nothing when they're offline, or don't share it with you.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { presence } from '../lib/presence'

const { t } = useI18n()
const props = defineProps<{
  userId?: string
  /** A grey dot when they're offline too (e.g. on their profile, where tapping it says when they were last seen). */
  offline?: boolean
  /** A bigger dot, for a big picture: top right, like a notification badge. */
  large?: boolean
}>()
const status = computed(() => (props.userId ? presence.get(props.userId)?.status : undefined))
const shown = computed(() => status.value === 'online' || status.value === 'away' || (props.offline && status.value === 'offline'))
</script>

<template>
  <span class="relative inline-flex shrink-0">
    <slot />
    <span
      v-if="shown"
      role="img"
      :aria-label="t(`presence.${status}`)"
      :class="[
        'absolute rounded-full ring-2 ring-background',
        large ? 'top-1 right-1 size-4 ring-4' : 'right-0 bottom-0 size-2.5',
        status === 'online' ? 'bg-green-fg' : status === 'away' ? 'bg-yellow-fg' : 'bg-ink/40',
      ]"
    />
  </span>
</template>
