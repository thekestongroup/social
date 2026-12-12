<script setup lang="ts">
// Setting (or changing, or removing) your nickname for someone: only you
// see it, in place of their name, in every Keston app. One for the whole
// app, opened with nameSomeone().
import { Button, Input, Slideover, useNotifications } from '@thekestongroup/ui'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { nicknames, setNickname } from '../lib/nicknames'
import { naming } from '../lib/people'

const { t } = useI18n()
const { notify } = useNotifications()
const open = computed({
  get: () => !!naming.value,
  set: (o) => !o && (naming.value = null),
})
const current = computed(() => (naming.value ? (nicknames.value[naming.value.id] ?? '') : ''))
const draft = ref('')
const saving = ref<'idle' | 'loading'>('idle')
watch(naming, (n) => n && (draft.value = current.value))

async function save(value = draft.value) {
  if (!naming.value) return
  saving.value = 'loading'
  try {
    await setNickname(naming.value.id, value.trim())
    naming.value = null
  } catch (e) {
    notify({ type: 'error', title: t('profile.couldntNickname'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    saving.value = 'idle'
  }
}
</script>

<template>
  <Slideover v-model:open="open" initial-focus="auto" :title="t('profile.nicknameFor', { name: naming?.name ?? '' })">
    <template #body>
      <form id="nickname" @submit.prevent="save()">
        <Input v-model="draft" :label="t('profile.nickname')" :helper="t('profile.nicknameHelper')" :max-length="64" :placeholder="naming?.name" />
      </form>
    </template>
    <template #footer>
      <Button v-if="current" :disabled="saving === 'loading'" @click="save('')">{{ t('profile.removeNickname') }}</Button>
      <Button type="submit" form="nickname" variant="primary" :status="saving">{{ t('common.save') }}</Button>
    </template>
  </Slideover>
</template>
