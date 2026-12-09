<script setup lang="ts">
// Who can join a server: only people an admin adds; anyone (in the
// organisation, or on Keston Social for personal accounts) finds and joins
// it; or anyone finds it and asks, and an owner or admin approves.
import { RadioGroup } from '@thekestongroup/ui'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { me } from '../lib/session'

const open = defineModel<boolean>('open', { required: true })
const approval = defineModel<boolean>('approval', { required: true })
const { t } = useI18n()

const who = computed(() =>
  me.value?.organisation.personal ? t('servers.access.everyonePersonal') : t('servers.access.everyone', { organisation: me.value?.organisation.name ?? '' }),
)
const options = computed(() => [
  { value: 'invite', label: t('servers.access.invite'), description: t('servers.access.inviteDescription') },
  { value: 'open', label: t('servers.access.open'), description: t('servers.access.openDescription', { who: who.value }) },
  { value: 'approval', label: t('servers.access.approval'), description: t('servers.access.approvalDescription', { who: who.value }) },
])
const value = computed({
  get: () => (!open.value ? 'invite' : approval.value ? 'approval' : 'open'),
  set: (v) => {
    open.value = v !== 'invite'
    approval.value = v === 'approval'
  },
})
</script>

<template>
  <RadioGroup v-model="value" :label="t('servers.access.label')" :options="options" />
</template>
