<script setup lang="ts">
// Your Keston Social settings:
// - Privacy: who may @mention you, who sees when you're online and last
//   seen, and read receipts (personal accounts; in an organisation, it
//   decides, and you see what it chose).
// - Notifications: on or off for this device.
// - On this device: when pictures and videos load.
// - Your account: your name, username and picture are your Keston account's,
//   the same in every Keston app, so they're changed in Keston ID.
import { ExternalLink } from '@lucide/vue'
import { AsyncState, Avatar, Button, Card, EmojiText, PageHeader, Select, SettingsRow, Switch, ThemeSwitcher, useNotifications } from '@thekestongroup/ui'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { RouterLink } from 'vue-router'
import { api, type Privacy, type User } from '../lib/api'
import { idUrl } from '../lib/auth'
import { mediaLoading, setMediaLoading, type MediaLoading } from '../lib/dataSaver'
import { displayName } from '../lib/nicknames'
import { avatarOf, me } from '../lib/session'
import { checkNotifications, disableNotifications, enableNotifications, notificationState } from '../lib/notifications'

const { t } = useI18n()
const { notify } = useNotifications()

const personal = computed(() => me.value?.organisation.personal === true)
const privacy = ref<Privacy>()
const blockedUsers = ref<User[]>([])
const loading = ref(false)
const error = ref<string | null>(null)

async function load() {
  loading.value = true
  error.value = null
  try {
    const [p, b] = await Promise.all([api.privacy(), api.blocks()])
    privacy.value = p
    blockedUsers.value = b
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)

const unblocking = ref<Record<string, boolean>>({})
async function unblock(user: User) {
  if (unblocking.value[user.id]) return
  unblocking.value[user.id] = true
  try {
    await api.block(user.id, false)
    blockedUsers.value = blockedUsers.value.filter((u) => u.id !== user.id)
    notify({ type: 'success', title: t('people.unblockedToast', { name: displayName(user) ?? user.name }), compact: true })
  } catch (e) {
    notify({ type: 'error', title: t('people.couldntBlock'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    unblocking.value[user.id] = false
  }
}

// Saved as soon as it's picked.
async function save(change: Partial<Omit<Privacy, 'personal'>>) {
  if (!privacy.value) return
  const was = { ...privacy.value }
  privacy.value = { ...privacy.value, ...change }
  try {
    privacy.value = await api.setPrivacy(change)
    notify({ type: 'success', title: t('settings.saved') })
  } catch (e) {
    privacy.value = was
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
const lastSeenOptions = computed(() =>
  (['everyone', 'friends', 'no_one'] as const).map((v) => ({
    value: v,
    label: t(`settings.lastSeen.${v}`),
    description: t(`settings.lastSeen.${v}Description`),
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
// Notifications: on or off for this device (asks permission when turned on).
onMounted(() => void checkNotifications())
const switching = ref(false)
async function toggleNotifications(on: boolean) {
  switching.value = true
  try {
    if (!on) {
      await disableNotifications()
      notify({ type: 'success', title: t('notifications.off') })
    } else if (await enableNotifications()) {
      notify({ type: 'success', title: t('notifications.on') })
    } else {
      notify({ type: 'error', title: t('notifications.notAllowed'), description: t('notifications.notAllowedDescription') })
    }
  } catch (e) {
    notify({ type: 'error', title: t('notifications.couldntChange'), description: e instanceof Error ? e.message : String(e) })
    void checkNotifications()
  } finally {
    switching.value = false
  }
}
const notificationsNote = computed(() =>
  ['unsupported', 'homeScreen', 'unavailable', 'blocked'].includes(notificationState.value) ? t(`notifications.${notificationState.value}`) : undefined,
)

const accountUrl = computed(() => `${idUrl()}/account`)

// Auto Continue Voice Notes: saved to their account.
const autoContinueVoice = computed(() => me.value?.preferences?.autoContinueVoice ?? true)
async function setAutoContinue(on: boolean) {
  if (!me.value) return
  const was = me.value.preferences
  me.value.preferences = { doubleTapReaction: '❤️', ...was, autoContinueVoice: on }
  try {
    me.value.preferences = await api.setPreferences({ autoContinueVoice: on })
    notify({ type: 'success', title: t('settings.saved') })
  } catch (e) {
    me.value.preferences = was
    notify({ type: 'error', title: t('settings.couldntSave'), description: e instanceof Error ? e.message : String(e) })
  }
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-3xl flex-col gap-6 p-4 sm:p-6">
    <PageHeader :title="t('titles.settings')" :description="t('settings.description')" />

    <Card :title="t('settings.appearance')" :description="t('settings.appearanceDescription')">
      <ThemeSwitcher appearance="segmented" show-palettes hide-label />
    </Card>

    <Card :title="t('settings.privacy')" :description="personal ? undefined : t('settings.organisationDecides', { organisation: me?.organisation.name ?? '' })">
      <AsyncState :loading="loading" :error="error" retryable @retry="load">
        <div v-if="privacy" class="flex flex-col gap-4">
          <SettingsRow v-if="personal" :label="t('settings.mentions.label')" :description="t('settings.mentions.helper')">
            <Select
              :model-value="privacy.mentions"
              :label="t('settings.mentions.label')"
              hide-label
              :options="options"
              class="sm:w-64"
              @update:model-value="(v) => save({ mentions: v as Privacy['mentions'] })"
            />
          </SettingsRow>
          <SettingsRow :label="t('settings.lastSeen.label')" :description="t('settings.lastSeen.helper')">
            <Select
              v-if="personal"
              :model-value="privacy.lastSeen"
              :label="t('settings.lastSeen.label')"
              hide-label
              :options="lastSeenOptions"
              class="sm:w-64"
              @update:model-value="(v) => save({ lastSeen: v as Privacy['lastSeen'] })"
            />
            <span v-else class="text-sm">{{ privacy.lastSeen === 'no_one' ? t('settings.notShared') : t('settings.shared') }}</span>
          </SettingsRow>
          <SettingsRow :label="t('settings.readReceipts.label')" :description="t('settings.readReceipts.helper')">
            <Switch
              v-if="personal"
              :model-value="privacy.readReceipts"
              :label="t('settings.readReceipts.label')"
              hide-label
              @update:model-value="(v: boolean) => save({ readReceipts: v })"
            />
            <span v-else class="text-sm">{{ privacy.readReceipts ? t('settings.on') : t('settings.off') }}</span>
          </SettingsRow>
        </div>
      </AsyncState>
    </Card>

    <Card :title="t('settings.blocked.title')" :description="t('settings.blocked.description')">
      <p v-if="!blockedUsers.length" class="text-sm text-ink/65">{{ t('settings.blocked.empty') }}</p>
      <ul v-else class="divide-y divide-line">
        <li v-for="u in blockedUsers" :key="u.id" class="flex items-center justify-between gap-3 py-2.5 first:pt-0 last:pb-0">
          <RouterLink :to="`/directory/${u.id}`" class="flex min-w-0 items-center gap-3 hover:underline">
            <Avatar :user="avatarOf(u)" size="sm" decorative />
            <div class="min-w-0">
              <p class="truncate text-sm font-medium"><EmojiText :text="displayName(u) ?? u.name" :jumbo="false" /></p>
              <p v-if="u.handle" class="truncate text-xs text-ink/65">@{{ u.handle }}</p>
            </div>
          </RouterLink>
          <Button variant="basic" size="sm" :disabled="unblocking[u.id]" @click="unblock(u)">
            {{ t('people.unblock') }}
          </Button>
        </li>
      </ul>
    </Card>

    <Card :title="t('notifications.title')" :description="t('notifications.description')">
      <SettingsRow :label="t('notifications.label')" :description="notificationsNote ?? t('notifications.helper')">
        <Switch
          :model-value="notificationState === 'on'"
          :label="t('notifications.label')"
          hide-label
          :disabled="!!notificationsNote || switching"
          @update:model-value="(v: boolean) => toggleNotifications(v)"
        />
      </SettingsRow>
    </Card>

    <Card :title="t('settings.playback')" :description="t('settings.playbackDescription')">
      <SettingsRow :label="t('settings.autoContinueVoice.label')" :description="t('settings.autoContinueVoice.helper')">
        <Switch
          :model-value="autoContinueVoice"
          :label="t('settings.autoContinueVoice.label')"
          hide-label
          @update:model-value="(v: boolean) => setAutoContinue(v)"
        />
      </SettingsRow>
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
