<script setup lang="ts">
// "Online", "Away" or "Last seen 5 minutes ago", like WhatsApp. Nothing when
// they don't share it with you.
import { RelativeTime } from '@thekestongroup/ui'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { presence } from '../lib/presence'

const { t } = useI18n()
const props = defineProps<{ userId?: string }>()
const p = computed(() => (props.userId ? presence.get(props.userId) : undefined))
</script>

<template>
  <span v-if="p">
    <template v-if="p.status !== 'offline'">{{ t(`presence.${p.status}`) }}</template>
    <i18n-t v-else-if="p.lastSeen" keypath="presence.lastSeen" scope="global">
      <template #time><RelativeTime :date="p.lastSeen" /></template>
    </i18n-t>
  </span>
</template>
