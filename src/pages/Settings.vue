<script setup lang="ts">
// Your Keston Social settings. Privacy (personal accounts): who may
// @mention you. In an organisation, it decides.
import { AsyncState, Card, PageHeader, PageSection, RadioGroup, useNotifications } from '@thekestongroup/ui'
import { onMounted, ref } from 'vue'
import { api, type MentionPrivacy } from '../lib/api'
import { me } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const { notify } = useNotifications()

const mentions = ref<MentionPrivacy>()
const loading = ref(true)
const error = ref<string | null>(null)
const personal = () => !!me.value?.organisation.personal

async function load() {
  error.value = null
  try {
    mentions.value = (await api.privacy()).mentions
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  if (personal()) void load()
})

// Saved as soon as it's picked.
async function pick(v: string | number | boolean | undefined) {
  const was = mentions.value
  mentions.value = v as MentionPrivacy
  try {
    await api.setPrivacy(v as MentionPrivacy)
    notify({ type: 'success', title: t('settings.saved') })
  } catch (e) {
    mentions.value = was
    notify({ type: 'error', title: t('settings.couldntSave'), description: e instanceof Error ? e.message : String(e) })
  }
}

const options = (['everyone', 'friends_of_friends', 'friends', 'no_one'] as const).map((v) => ({
  value: v,
  label: t(`settings.mentions.${v}`),
  description: t(`settings.mentions.${v}Description`),
}))
</script>

<template>
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-6 p-4 sm:p-6">
    <PageHeader :title="t('titles.settings')" />
    <PageSection :title="t('settings.privacy')" :description="personal() ? undefined : t('settings.organisationDecides', { organisation: me?.organisation.name ?? '' })">
      <AsyncState v-if="personal()" :loading="loading" :error="error" retryable @retry="load">
        <Card padding="md">
          <RadioGroup
            :model-value="mentions"
            :label="t('settings.mentions.label')"
            :helper="t('settings.mentions.helper')"
            :options="options"
            @update:model-value="pick"
          />
        </Card>
      </AsyncState>
    </PageSection>
  </div>
</template>
