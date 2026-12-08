<script setup lang="ts">
import { Bookmark, Clapperboard, Compass, Hash, House, MessageCircle, MonitorPlay, Settings2, Users } from '@lucide/vue'
import { AppShell, NotificationPane, createNotifications, type SidebarSection } from '@thekestongroup/ui'
import { computed } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { account, accounts, conversations, policy, spaces } from '../mock'

const route = useRoute()
const router = useRouter()
const active = (to: string, exact = true) => (exact ? route.path === to : route.path.startsWith(to))
const work = computed(() => account.value === 'work')

// The same app for both accounts. An organisation account has extra pages
// (People, Organisation settings), and only what the organisation allows.
const nav = computed<SidebarSection[]>(() => {
  const unread = conversations.filter((c) => c.account === account.value).reduce((n, c) => n + (c.unread ?? 0), 0)
  const items: SidebarSection['items'] = [{ label: 'Home', icon: House, to: '/', active: active('/') }]
  if (!work.value || policy.shorts) items.push({ label: 'Shorts', icon: Clapperboard, to: '/shorts', active: active('/shorts') })
  items.push({ label: work.value ? 'Videos' : 'Watch', icon: MonitorPlay, to: '/watch', active: active('/watch', false) })
  items.push(
    { label: 'Messages', icon: MessageCircle, to: '/messages', active: active('/messages', false), ...(unread ? { badge: unread, badgeColor: 'red' as const } : {}) },
    { label: 'Spaces', icon: Compass, to: '/spaces', active: active('/spaces') },
  )
  if (work.value) items.push({ label: 'People', icon: Users, to: '/people', active: active('/people') })
  items.push({ label: 'Saved', icon: Bookmark, to: '/saved', active: active('/saved') })

  const sections: SidebarSection[] = [
    { items },
    {
      label: 'Your spaces',
      items: spaces
        .filter((s) => s.account === account.value && s.joined)
        .map((s) => {
          const unread = s.channels.reduce((n, c) => n + (c.unread ?? 0), 0)
          return { label: s.name, icon: Hash, to: `/spaces/${s.id}`, active: active(`/spaces/${s.id}`, false), ...(unread ? { badge: unread } : {}) }
        }),
    },
  ]
  if (work.value) sections.push({ label: 'Example Ltd', items: [{ label: 'Organisation settings', icon: Settings2, to: '/organisation', active: active('/organisation') }] })
  return sections
})

const user = computed(() => {
  const a = accounts[account.value]
  return { name: a.name, email: a.email, organisation: work.value ? a.label : undefined }
})

// Switch account: in the real app, Keston ID's account chooser. In the
// mockup it swaps between the personal and the Example Ltd account.
function switchAccount() {
  account.value = work.value ? 'personal' : 'work'
  void router.push('/')
}

const notifications = createNotifications([
  { title: 'Sam Doe sent you a message', description: 'Are you still coming for Sunday lunch?' },
  { title: 'Priya Shah posted an announcement', description: 'A day off for your birthday', createdAt: new Date(Date.now() - 3_600_000) },
  { type: 'success', title: 'Maya Chen and 40 others liked your post', createdAt: new Date(Date.now() - 86_400_000) },
])

const footer = { appName: 'Keston Social', version: __APP_VERSION__, build: __APP_BUILD__ || undefined }
</script>

<template>
  <AppShell
    title="Keston Social"
    title-to="/"
    :sections="nav"
    :user="user"
    :link-component="RouterLink"
    :footer="footer"
    launcher
    :user-actions="['account-settings', 'switch-account', 'log-out']"
    @switch-account="switchAccount"
  >
    <template #header-trailing>
      <NotificationPane :notifications="notifications" />
    </template>
    <RouterView :key="account" />
  </AppShell>
</template>
