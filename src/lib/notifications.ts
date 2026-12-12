// Notifications on this device (Web Push), for new messages and when
// someone mentions you. The server sends them (api/internal/push) and the
// service worker shows them (pwa/sw.js), even when Keston Social is closed.
// On an iPhone or iPad, only for Keston Social on the home screen (iOS 16.4
// and later).
import { ref } from 'vue'
import type { Router } from 'vue-router'
import { api } from './api'
import { installed, platform } from './install'

export type NotificationState =
  /** This browser can't (or the app isn't the built one, with its service worker). */
  | 'unsupported'
  /** iPhone or iPad, in Safari: add it to the home screen first. */
  | 'homeScreen'
  /** Notifications aren't set up on the server. */
  | 'unavailable'
  /** Turned off in the browser's or device's settings for this site. */
  | 'blocked'
  | 'off'
  | 'on'

export const notificationState = ref<NotificationState>('unsupported')

const supported = () =>
  'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window && import.meta.env.PROD

async function registration() {
  const reg = await navigator.serviceWorker.getRegistration()
  return reg ? navigator.serviceWorker.ready : undefined
}

// The key from base64url, as pushManager.subscribe wants it.
function key(b64: string) {
  const s = atob(b64.replace(/-/g, '+').replace(/_/g, '/') + '='.repeat((4 - (b64.length % 4)) % 4))
  return Uint8Array.from(s, (c) => c.charCodeAt(0))
}

let publicKey: string | undefined
async function serverKey() {
  if (publicKey === undefined) publicKey = (await api.pushKey()).publicKey
  return publicKey
}

/** Works out notificationState. */
export async function checkNotifications() {
  if (!supported()) {
    notificationState.value = platform === 'ios' && !installed.value ? 'homeScreen' : 'unsupported'
    return
  }
  try {
    if (!(await serverKey())) return void (notificationState.value = 'unavailable')
  } catch {
    return void (notificationState.value = 'unavailable')
  }
  if (Notification.permission === 'denied') return void (notificationState.value = 'blocked')
  const reg = await registration()
  if (!reg) return void (notificationState.value = 'unsupported')
  const sub = await reg.pushManager.getSubscription()
  notificationState.value = Notification.permission === 'granted' && sub ? 'on' : 'off'
}

async function subscribe(reg: ServiceWorkerRegistration) {
  const k = await serverKey()
  let sub = await reg.pushManager.getSubscription()
  // Made with another key (they were changed): start again.
  const had = sub?.options.applicationServerKey
  if (sub && had && btoa(String.fromCharCode(...new Uint8Array(had))) !== btoa(String.fromCharCode(...key(k)))) {
    await sub.unsubscribe()
    sub = null
  }
  sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key(k) })
  await api.subscribePush(sub.toJSON())
}

/** Turn them on: asks permission (it must follow a tap). False if not allowed. */
export async function enableNotifications(): Promise<boolean> {
  const reg = await registration()
  if (!reg) return false
  const permission = await Notification.requestPermission()
  if (permission !== 'granted') {
    notificationState.value = permission === 'denied' ? 'blocked' : 'off'
    return false
  }
  await subscribe(reg)
  notificationState.value = 'on'
  return true
}

export async function disableNotifications() {
  const reg = await registration()
  const sub = await reg?.pushManager.getSubscription()
  if (sub) {
    await api.unsubscribePush(sub.endpoint).catch(() => undefined)
    await sub.unsubscribe()
  }
  notificationState.value = 'off'
}

/** The words notifications are shown with, in the app's language. */
export interface NotificationWords {
  from: string
  mentioned: string
  mentionedIn: string
  repliedIn: string
  reacted: string
  /** Your video / Short has finished processing, and what to say without its title. */
  videoLive: string
  shortLive: string
  tapToWatch: string
  attachments: Record<'picture' | 'video' | 'voice' | 'gif', string>
}

/**
 * When the app opens: the service worker gets the app's words; a device
 * with notifications on tells the server its subscription again (browsers
 * renew them now and then); and tapping a notification while the app's
 * open goes to it.
 */
export async function startNotifications(router: Router, words: NotificationWords) {
  if (!supported()) return void checkNotifications()
  navigator.serviceWorker.addEventListener('message', (e) => {
    if (e.data?.type === 'open' && typeof e.data.url === 'string' && e.data.url.startsWith('/')) void router.push(e.data.url)
  })
  const reg = await registration()
  reg?.active?.postMessage({ type: 'words', words })
  await checkNotifications()
  if (reg && notificationState.value === 'on') await subscribe(reg).catch(() => undefined)
}
