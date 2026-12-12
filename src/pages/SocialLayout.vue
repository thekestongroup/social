<script setup lang="ts">
// Every signed-in page: the header, the sidebar (pages, and your servers),
// and live updates for the chats and servers lists.
import NicknameEditor from '../components/NicknameEditor.vue'
import InstallApp from '../components/InstallApp.vue'
import NotificationPrompt from '../components/NotificationPrompt.vue'
import { installed, offerInstall } from '../lib/install'
import { Bookmark, CircleAlert, WifiOff, CircleUserRound, Hash, House, MessageCircle, MessagesSquare, MonitorPlay, Settings, Users, Smartphone } from '@lucide/vue'
import { AppShell, Button, Card, EmojiText, EmptyState, NotificationPane, Spinner, createNotifications, type AppLauncherApp, type NotificationInput, type Notifications, type SidebarSection } from '@thekestongroup/ui'
import { computed, h, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { api, type SocialNotification } from '../lib/api'
import { idUrl, loginHintFor, signOut, switchUser } from '../lib/auth'
import { loadFavouriteGifs } from '../lib/gifs'
import { loadNicknames } from '../lib/nicknames'
import { onLive } from '../lib/live'
import { startPresence } from '../lib/presence'
import { refreshProfile } from '../lib/profiles'
import { startNotifications } from '../lib/notifications'
import { chats, chatsLoaded, isMuted, loadChats, loadMe, loadServers, me, servers } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const router = useRouter()

const route = useRoute()
const error = ref<string>()
const active = (to: string, exact = true) => (exact ? route.path === to : route.path === to || route.path.startsWith(`${to}/`))

// ── The bell: new messages, mentions, replies, reactions to your messages ──

const bell = shallowRef<Notifications>(createNotifications())
let lastBell = ''
const attachmentWord = (a?: string) => t(`notifications.words.${a === 'video' || a === 'voice' || a === 'gif' ? a : 'picture'}`)
function bellItem(n: SocialNotification): NotificationInput {
  const d = n.data
  const text = d.text || attachmentWord(d.attachment)
  let title: string
  let description = text
  switch (n.kind) {
    case 'message':
      title = d.where || d.from
      description = `${t('notifications.bell.newMessages', n.count)} · ${d.where ? t('notifications.words.from', { name: d.from, text }) : text}`
      break
    case 'mention':
      title = d.where ? t('notifications.words.mentionedIn', { name: d.from, where: d.where }) : t('notifications.words.mentioned', { name: d.from })
      break
    case 'reply':
      title = d.where ? t('notifications.words.repliedIn', { name: d.from, where: d.where }) : t('notifications.words.replied', { name: d.from })
      break
    case 'live':
      // Your video (or Short) has finished processing: everyone can see it now.
      title = d.attachment === 'short' ? t('notifications.words.shortLive') : t('notifications.words.videoLive')
      description = d.text || t('notifications.words.tapToWatch')
      break
    default:
      title = t('notifications.words.reacted', { name: d.from, emoji: d.emoji ?? '' })
  }
  return {
    id: n.id,
    type: 'info',
    // Emoji in names, messages and reactions drawn like everywhere else.
    title,
    description: () => h(EmojiText, { text: description, jumbo: false }),
    createdAt: new Date(n.createdAt),
    read: !!n.readAt,
    action: d.url ? { label: t('notifications.bell.open'), onSelect: () => void router.push(d.url) } : undefined,
  }
}
async function loadBell() {
  const list = await api.notifications().catch(() => undefined)
  if (!list) return
  const ids = list.map((n) => n.id + n.count + (n.readAt ? 'r' : '')).join()
  if (ids === lastBell) return
  lastBell = ids
  bell.value = createNotifications(list.map(bellItem))
}
// Opening the bell marks them read; Clear all clears them.
watch(
  () => bell.value.paneOpen,
  (open) => {
    if (open && bell.value.unreadCount.value > 0) api.readNotifications().catch(() => undefined)
  },
)
watch(
  () => bell.value.items.length,
  (n, before) => {
    if (n === 0 && before > 0) api.clearNotifications().then(() => (lastBell = '')).catch(() => undefined)
  },
)

// Muted chats don't count.
const unread = computed(() => chats.value.reduce((n, c) => n + (isMuted(c) ? 0 : c.unread), 0))

// The number on the app's icon (home screen apps; notifications set it too
// while the app's closed).
watch(
  [unread, chatsLoaded],
  ([n, loaded]) => {
    if (!loaded || !('setAppBadge' in navigator)) return
    void (n ? navigator.setAppBadge(n) : navigator.clearAppBadge()).catch(() => undefined)
  },
  { immediate: true },
)

// The tab's title, with how many unread messages there are: "(1) Messages – Keston Social".
watch(
  // fullPath: the router sets the plain title on every navigation.
  [() => route.fullPath, unread],
  ([, n]) => {
    const title = route.meta.title
    const page = title ? t('titles.page', { page: t(title) }) : t('app.name')
    document.title = n ? t('titles.unread', { n, title: page }) : page
  },
  { immediate: true, flush: 'post' },
)

const installing = ref(false)

// On your own profile (Profile is lit in the sidebar, not Directory).
const mine = computed(() => !!me.value && active(`/directory/${me.value.user.id}`))

const nav = computed<SidebarSection[]>(() => {
  const items: SidebarSection['items'] = [
    { label: t('titles.home'), icon: House, to: '/', active: active('/') || active('/posts', false) },
    { label: t('titles.watch'), icon: MonitorPlay, to: '/watch', active: active('/watch') },
    { label: t('titles.messages'), icon: MessageCircle, to: '/messages', active: active('/messages', false), ...(unread.value ? { badge: unread.value, badgeColor: 'red' as const } : {}) },
    { label: t('titles.servers'), icon: MessagesSquare, to: '/servers', active: active('/servers') },
    { label: t('titles.bookmarks'), icon: Bookmark, to: '/bookmarks', active: active('/bookmarks') },
  ]
  // The directory is your organisation's people: personal accounts have none.
  if (!me.value?.organisation.personal) items.push({ label: t('titles.directory'), icon: Users, to: '/directory', active: active('/directory', false) && !mine.value })
  const sections: SidebarSection[] = [{ items }]
  if (servers.value.length)
    sections.push({
      label: t('servers.yours'),
      items: servers.value.map((s) => ({ label: s.name, icon: Hash, to: `/servers/${s.id}`, active: active(`/servers/${s.id}`, false) })),
    })
  // At the bottom: your own profile (like TikTok's; the account menu, top
  // right, is the same in every Keston app), settings, and on a phone's
  // browser (not the installed app) "Use as an app".
  const bottom: SidebarSection['items'] = []
  if (me.value) bottom.push({ label: t('titles.profile'), icon: CircleUserRound, to: `/directory/${me.value.user.id}`, active: mine.value })
  bottom.push({ label: t('titles.settings'), icon: Settings, to: '/settings', active: active('/settings') })
  if (offerInstall && !installed.value) bottom.push({ label: t('install.useAsApp'), icon: Smartphone, onSelect: () => (installing.value = true) })
  sections.push({ items: bottom, bottom: true })
  return sections
})

const user = computed(() =>
  me.value
    ? { name: me.value.user.name, email: me.value.user.email ?? '', avatar: me.value.user.picture || undefined, organisation: me.value.organisation.personal ? undefined : me.value.organisation.name }
    : undefined,
)

// The launcher: the apps this account can use (Keston ID decides). Just
// Keston Social until they load, or if they can't.
// public/brand has the logo (the header) and the app icon (the launcher, and
// Keston ID's sign-in page).
const brandLogo = '/brand/social-logo.svg'
const ownApp: AppLauncherApp = { id: 'social', label: t('app.name'), href: '/', icon: { light: '/brand/social-app-icon.svg' } }
const launcherApps = ref<AppLauncherApp[]>()
async function loadLauncher() {
  launcherApps.value = await api
    .launcher()
    // As Keston ID lists them, so it's the same list in every Keston app.
    .then((list) =>
      list.map((a): AppLauncherApp => ({
        id: a.id,
        label: a.label,
        href: a.href,
        icon: a.icon ?? (a.logoUrl ? { light: a.logoUrl } : undefined),
        signsIn: a.signsIn,
      })),
    )
    .catch(() => undefined)
}

const offline = ref(false)
const retry = () => location.reload()

let stop: (() => void) | undefined
let refresh: ReturnType<typeof setTimeout> | undefined
onMounted(async () => {
  try {
    await loadMe()
    await Promise.all([loadChats(), loadServers()])
  } catch (e) {
    // No connection (the app itself is on the device, but not the data):
    // say so, and carry on by itself once it's back.
    offline.value = e instanceof TypeError || !navigator.onLine
    error.value = offline.value ? t('app.offlineDescription') : e instanceof Error ? e.message : String(e)
    if (offline.value) window.addEventListener('online', () => location.reload(), { once: true })
    return
  }
  void loadLauncher()
  // For the stars on GIFs (they're shown again when the picker opens).
  loadFavouriteGifs().catch(() => undefined)
  // Your nicknames for people (from Keston ID), shown in place of their names.
  loadNicknames().catch(() => undefined)
  // Online, away, last seen (yours, to others; and theirs).
  startPresence()
  // Notifications on this device: kept current, shown in the app's language.
  void startNotifications(router, {
    from: t('notifications.words.from'),
    mentioned: t('notifications.words.mentioned'),
    mentionedIn: t('notifications.words.mentionedIn'),
    repliedIn: t('notifications.words.repliedIn'),
    reacted: t('notifications.words.reacted'),
    videoLive: t('notifications.words.videoLive'),
    shortLive: t('notifications.words.shortLive'),
    tapToWatch: t('notifications.words.tapToWatch'),
    attachments: {
      picture: t('notifications.words.picture'),
      video: t('notifications.words.video'),
      voice: t('notifications.words.voice'),
      gif: t('notifications.words.gif'),
    },
  })
  // Chats and servers change elsewhere: keep the lists current (a burst of
  // events is one refresh).
  void loadBell()
  stop = onLive((e) => {
    if (e.type === 'notification') return void loadBell()
    // Someone's new name or picture (yours too, from another device).
    if (e.type === 'profile' && e.userId) {
      if (e.userId === me.value?.user.id) void loadMe().catch(() => undefined)
      else void refreshProfile(e.userId).catch(() => undefined)
      return
    }
    clearTimeout(refresh)
    refresh = setTimeout(() => {
      if (e.type === 'message' && e.chatId) void loadChats()
      if (e.type === 'chat' || e.type === 'read') void loadChats()
      if (e.type === 'server') void loadServers()
    }, 300)
  })
})
// Back to Social (from changing your picture or name in Keston ID, say):
// fetch yours again, so it's new straight away, here and for everyone else.
let lastLook = Date.now()
function lookAgain() {
  if (document.visibilityState !== 'visible' || !me.value || Date.now() - lastLook < 5_000) return
  lastLook = Date.now()
  void loadMe().catch(() => undefined)
}
onMounted(() => {
  document.addEventListener('visibilitychange', lookAgain)
  window.addEventListener('focus', lookAgain)
})
onBeforeUnmount(() => {
  stop?.()
  document.removeEventListener('visibilitychange', lookAgain)
  window.removeEventListener('focus', lookAgain)
})

// Your own account (name, picture, password) is in Keston ID.
function accountSettings() {
  window.location.assign(`${idUrl()}/account`)
}

const footer = { appName: t('app.name'), version: __APP_VERSION__, build: __APP_BUILD__ || undefined }
</script>

<template>
  <div v-if="error" class="flex min-h-dvh items-center justify-center bg-background p-4">
    <Card class="w-full max-w-100">
      <EmptyState
        :icon="offline ? WifiOff : CircleAlert"
        :title="offline ? t('app.offline') : t('app.unavailable')"
        :heading-level="2"
        :ui="{ icon: 'mb-2 rounded-full bg-ink/5 p-4 [&>svg]:size-10', title: 'text-xl', description: 'text-balance' }"
      >
        <template #description><span role="alert">{{ error }}</span></template>
        <template #actions><Button @click="retry">{{ t('app.tryAgain') }}</Button></template>
      </EmptyState>
    </Card>
  </div>
  <div v-else-if="!me" class="flex min-h-dvh items-center justify-center bg-background"><Spinner :label="t('app.loading')" /></div>
  <AppShell
    v-else
    :title="t('app.name')"
    title-to="/"
    :header="{ logo: brandLogo }"
    :sections="nav"
    :user="user"
    :link-component="RouterLink"
    :footer="route.meta.fill ? undefined : footer"
    :launcher="{ current: 'social', apps: launcherApps ?? [ownApp], loginHint: me.user.email ? loginHintFor({ user: { email: me.user.email } }) : undefined }"
    :user-actions="['account-settings', 'switch-account', 'log-out']"
    @account-settings="accountSettings"
    @switch-account="switchUser"
    @log-out="signOut"
  >
    <template #header-trailing>
      <NotificationPane :notifications="bell" />
    </template>
    <RouterView :key="route.params.id as string" />
    <NicknameEditor />
  </AppShell>
  <InstallApp v-if="offerInstall" v-model:open="installing" />
  <NotificationPrompt v-if="me" @install="installing = true" />
</template>
