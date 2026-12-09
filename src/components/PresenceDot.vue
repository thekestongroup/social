<script setup lang="ts">
// A green (online) or yellow (away) dot on someone's picture, like Teams.
// Nothing when they're offline, or don't share it with you.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { presence } from '../lib/presence'

const { t } = useI18n()
const props = defineProps<{ userId?: string }>()
const status = computed(() => (props.userId ? presence.get(props.userId)?.status : undefined))
</script>

<template>
  <span class="relative inline-flex shrink-0">
    <slot />
    <span
      v-if="status === 'online' || status === 'away'"
      role="img"
      :aria-label="t(`presence.${status}`)"
      :class="['absolute right-0 bottom-0 size-2.5 rounded-full ring-2 ring-background', status === 'online' ? 'bg-green-fg' : 'bg-yellow-fg']"
    />
  </span>
</template>
