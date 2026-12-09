<script setup lang="ts">
// "Don't miss out": a nudge to turn notifications on, a few seconds after the
// app opens, when they're off on this device. "Not now" waits two weeks
// before asking again. On an iPhone or iPad in Safari (notifications need the
// app on the home screen) it offers to show how to add it.
import { ConfirmDialog, useNotifications } from '@thekestongroup/ui'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { enableNotifications, notificationState } from '../lib/notifications'

const emit = defineEmits<{ install: [] }>()
const { t } = useI18n()
const { notify } = useNotifications()

const KEY = 'keston-social:notification-prompt'
const AGAIN = 14 * 24 * 60 * 60 * 1000

const open = ref(false)
const status = ref<'idle' | 'loading'>('idle')
const homeScreen = computed(() => notificationState.value === 'homeScreen')

function askedLately() {
  const at = Number(localStorage.getItem(KEY))
  return at > 0 && Date.now() - at < AGAIN
}
function remember() {
  localStorage.setItem(KEY, String(Date.now()))
}

let timer: ReturnType<typeof setTimeout> | undefined
watch(
  notificationState,
  (s) => {
    clearTimeout(timer)
    if ((s !== 'off' && s !== 'homeScreen') || askedLately()) return
    // Not straight away: let the app open first.
    timer = setTimeout(() => (open.value = true), 4000)
  },
  { immediate: true }
)
onBeforeUnmount(() => clearTimeout(timer))

// Closed any way other than turning them on: ask again in a while.
watch(open, (o) => {
  if (!o && status.value !== 'loading') remember()
})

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
  />
</template>
