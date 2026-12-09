<script setup lang="ts">
// "Don't miss out": a nudge to turn notifications on, a few seconds after the
// app opens, when they're off on this device. Asked once on each device;
// "No, don't ask me again" stops it on all of them (saved on the account).
// On an iPhone or iPad in Safari (notifications need the app on the home
// screen) it offers to show how to add it.
import { ConfirmDialog, Link, useNotifications } from '@thekestongroup/ui'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../lib/api'
import { enableNotifications, notificationState } from '../lib/notifications'
import { me } from '../lib/session'

const emit = defineEmits<{ install: [] }>()
const { t } = useI18n()
const { notify } = useNotifications()

// For each account on this device.
const key = () => `keston-social:notification-prompt:${me.value?.user.id ?? ''}`

const open = ref(false)
const status = ref<'idle' | 'loading'>('idle')
const homeScreen = computed(() => notificationState.value === 'homeScreen')

function asked() {
  return !!localStorage.getItem(key()) || !!me.value?.noNotificationPrompt
}
function remember() {
  localStorage.setItem(key(), String(Date.now()))
}

let timer: ReturnType<typeof setTimeout> | undefined
watch(
  notificationState,
  (s) => {
    clearTimeout(timer)
    if ((s !== 'off' && s !== 'homeScreen') || asked()) return
    // Not straight away: let the app open first.
    timer = setTimeout(() => (open.value = true), 4000)
  },
  { immediate: true }
)
onBeforeUnmount(() => clearTimeout(timer))

// Asked on this device: not again here, however it's closed.
watch(open, (o) => {
  if (!o && status.value !== 'loading') remember()
})

function never() {
  open.value = false
  if (me.value) me.value.noNotificationPrompt = true
  api.setNotificationPrompt(false).catch(() => {
    // Not saved: it's still not asked again on this device.
  })
}

async function turnOn() {
  if (homeScreen.value) {
    open.value = false
    emit('install')
    return
  }
  status.value = 'loading'
  try {
    const on = await enableNotifications()
    if (on) notify({ type: 'success', title: t('notifications.on') })
    else notify({ type: 'warning', title: t('notifications.notAllowed'), description: t('notifications.notAllowedDescription') })
  } catch {
    notify({ type: 'error', title: t('notifications.couldntChange') })
  } finally {
    status.value = 'idle'
    remember()
    open.value = false
  }
}
</script>

<template>
  <ConfirmDialog
    v-model:open="open"
    :title="t('notifications.prompt.title')"
    :description="homeScreen ? t('notifications.prompt.homeScreen') : t('notifications.prompt.description')"
    :confirm-label="homeScreen ? t('notifications.prompt.showMe') : t('notifications.prompt.turnOn')"
    :cancel-label="t('notifications.prompt.notNow')"
    :status="status"
    @confirm="turnOn"
  >
    <template #footer>
      <Link as="button" @click="never">{{ t('notifications.prompt.never') }}</Link>
    </template>
  </ConfirmDialog>
</template>
