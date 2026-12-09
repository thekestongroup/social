<script setup lang="ts">
// Your Keston Social settings:
// - Privacy: who may @mention you (personal accounts; in an organisation,
//   it decides).
// - On this device: when pictures and videos load.
// - Your account: your name, username and picture are your Keston account's,
//   the same in every Keston app, so they're changed in Keston ID.
import { ExternalLink } from '@lucide/vue'
import { AsyncState, Button, Card, PageHeader, Select, SettingsRow, useNotifications } from '@thekestongroup/ui'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type MentionPrivacy } from '../lib/api'
import { idUrl } from '../lib/auth'
import { mediaLoading, setMediaLoading, type MediaLoading } from '../lib/dataSaver'
import { me } from '../lib/session'

const { t } = useI18n()
const { notify } = useNotifications()

const personal = computed(() => me.value?.organisation.personal === true)
const mentions = ref<MentionPrivacy>()
const loading = ref(false)
const error = ref<string | null>(null)

async function load() {
  loading.value = true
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
  if (personal.value) void load()
})

// Saved as soon as it's picked.
async function pick(v: unknown) {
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

const options = computed(() =>
  (['everyone', 'friends_of_friends', 'friends', 'no_one'] as const).map((v) => ({
    value: v,
    label: t(`settings.mentions.${v}`),
    description: t(`settings.mentions.${v}Description`),
  })),
)
const mediaOptions = computed(() =>
  (['auto', 'always', 'tap'] as const).map((v) => ({
    value: v,
    label: t(`settings.mediaLoading.${v}`),
    description: t(`settings.mediaLoading.${v}Description`),
  })),
)
function pickMedia(v: unknown) {
  setMediaLoading(v as MediaLoading)
  notify({ type: 'success', title: t('settings.saved') })
}
const accountUrl = computed(() => `${idUrl()}/account`)
</script>

<template>
  <div class="mx-auto flex w-full max-w-3xl flex-col gap-6 p-4 sm:p-6">
    <PageHeader :title="t('titles.settings')" :description="t('settings.description')" />

    <Card :title="t('settings.privacy')" :description="personal ? undefined : t('settings.organisationDecides', { organisation: me?.organisation.name ?? '' })">
      <AsyncState v-if="personal" :loading="loading" :error="error" retryable @retry="load">
        <SettingsRow :label="t('settings.mentions.label')" :description="t('settings.mentions.helper')">
          <Select
            :model-value="mentions"
            :label="t('settings.mentions.label')"
            hide-label
            :options="options"
            class="sm:w-64"
            @update:model-value="pick"
          />
        </SettingsRow>
      </AsyncState>
    </Card>

    <Card :title="t('settings.thisDevice')" :description="t('settings.thisDeviceDescription')">
      <SettingsRow :label="t('settings.mediaLoading.label')" :description="t('settings.mediaLoading.helper')">
        <Select
          :model-value="mediaLoading"
          :label="t('settings.mediaLoading.label')"
          hide-label
          :options="mediaOptions"
          class="sm:w-64"
          @update:model-value="pickMedia"
        />
      </SettingsRow>
    </Card>

    <Card :title="t('settings.account')" :description="t('settings.accountDescription')">
      <div>
        <Button as="a" :href="accountUrl">
          {{ t('settings.manageAccount') }}
          <template #trailing><ExternalLink /></template>
        </Button>
      </div>
    </Card>
  </div>
</template>
