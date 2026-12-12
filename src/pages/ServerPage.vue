<script setup lang="ts">
// A server: its channels on the left, the open channel's messages, and (for
// its admins) its settings, channels and members.
import { useKeyboard } from '../lib/keyboard'
import { current as newest } from '../lib/profiles'
import { Bell, Copy, Hash, Link2, LogOut, Plus, Settings2, Trash2, UserCheck, UserPlus, Users } from '@lucide/vue'
import { AsyncState, Avatar, Button, ConfirmDialog, EmptyState, Input, InputTextArea, Menu, RadioGroup, Select, Slideover, Spinner, TypingIndicator, formatDateTime, useNotifications, EmojiText } from '@thekestongroup/ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch, type Component } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import Composer from '../components/Composer.vue'
import ReplyBar from '../components/ReplyBar.vue'
import JoinAccess from '../components/JoinAccess.vue'
import MessageList from '../components/MessageList.vue'
import PeoplePicker from '../components/PeoplePicker.vue'
import { api, oldestFirst, type Attachment, type Message, type Server, type ServerInvite, type ServerNotify, type User } from '../lib/api'
import { onLive } from '../lib/live'
import { useTyping } from '../lib/typing'
import { displayName } from '../lib/nicknames'
import { avatarOf, loadServers } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{ id: string; channel?: string }>()
const router = useRouter()
const { notify } = useNotifications()

const server = ref<Server>()
const loading = ref(true)
const error = ref<string | null>(null)
const admin = computed(() => server.value?.role === 'owner' || server.value?.role === 'admin')
const current = computed(() => server.value?.channels?.find((c) => c.id === props.channel) ?? server.value?.channels?.[0])

async function load() {
  error.value = null
  try {
    server.value = await api.server(props.id)
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)

// ── The open channel ────────────────────────────────────────────────────
const messages = ref<Message[]>([])
const loadingMessages = ref(false)
const hasMore = ref(false)
const loadingMore = ref(false)
const PAGE = 50

async function openChannel(id?: string) {
  messages.value = []
  if (!id || !server.value?.role) return
  loadingMessages.value = true
  try {
    const list = await api.channelMessages(id)
    messages.value = oldestFirst(list)
    hasMore.value = list.length === PAGE
  } finally {
    loadingMessages.value = false
  }
}
watch(() => [current.value?.id, server.value?.role], () => openChannel(current.value?.id), { immediate: true })

async function older() {
  if (!current.value || !messages.value.length) return
  loadingMore.value = true
  try {
    const list = await api.channelMessages(current.value.id, messages.value[0].createdAt)
    messages.value = [...oldestFirst(list), ...messages.value]
    hasMore.value = list.length === PAGE
  } finally {
    loadingMore.value = false
  }
}

function upsert(m: Message) {
  const i = messages.value.findIndex((x) => x.id === m.id)
  if (i >= 0) messages.value[i] = m
  else messages.value = [...messages.value, m]
}

// Replying to a message: the bar above the box, sent with the next message.
const replying = ref<Message>()
const box = ref<HTMLElement>()
function reply(m: Message) {
  replying.value = m
  // Into the message box, and again once whatever menu it came from has
  // closed (menus give focus back to what opened them as they go).
  const focus = () => box.value?.querySelector<HTMLElement>('[contenteditable="true"], textarea')?.focus()
  void nextTick(focus)
  setTimeout(() => !box.value?.contains(document.activeElement) && focus(), 350)
}
watch(() => current.value?.id, () => (replying.value = undefined))

async function send(body: string, attachments: Attachment[]) {
  if (!current.value) return
  const m = await api.sendToChannel(current.value.id, body, attachments, replying.value?.id)
  replying.value = undefined
  upsert(m)
}

const typing = useTyping((e) => e.channelId === current.value?.id)
watch(() => current.value?.id, typing.clear)
// Opening a channel: its notifications on the bell have been seen.
watch(
  () => current.value?.id,
  (id) => id && server.value?.role && api.readChannel(id).catch(() => undefined),
  { immediate: true },
)

// Everyone in the server, to suggest for @mentions.
const everyone = ref<User[]>([])
watch(
  () => server.value?.role && server.value.id,
  async (id) => (everyone.value = id ? await api.serverMembers(id).catch(() => []) : []),
  { immediate: true },
)

// What you're told about this server.
const notifyOpen = ref(false)
const notifyOptions = computed(() => [
  { value: 'all', label: t('server.notify.all'), description: t('server.notify.allHint') },
  { value: 'mentions', label: t('server.notify.mentions'), description: t('server.notify.mentionsHint') },
  { value: 'none', label: t('server.notify.none'), description: t('server.notify.noneHint') },
])
async function setNotify(v: unknown) {
  if (!server.value || (v !== 'all' && v !== 'mentions' && v !== 'none')) return
  const before = server.value.notify
  server.value = { ...server.value, notify: v as ServerNotify }
  try {
    await api.setServerNotify(server.value.id, v as ServerNotify)
  } catch (e) {
    server.value = { ...server.value, notify: before }
    notify({ type: 'error', title: t('server.notify.couldnt'), description: e instanceof Error ? e.message : String(e) })
  }
}
function sayTyping() {
  if (current.value) api.channelTyping(current.value.id).catch(() => undefined)
}

let stop: (() => void) | undefined
onMounted(() => {
  stop = onLive(async (e) => {
    if (e.serverId !== props.id) return
    if (e.type === 'server') return void load()
    if (e.type === 'message' && e.channelId === current.value?.id && e.messageId) {
      try {
        const m = await api.message(e.messageId)
        upsert(m)
        typing.stopped(m.author?.id)
      } catch {
        // Gone.
      }
    }
  })
})
onBeforeUnmount(() => stop?.())

// ── Joining and leaving ─────────────────────────────────────────────────
async function join() {
  try {
    server.value = await api.joinServer(props.id)
    if (server.value.role) await loadServers()
  } catch (e) {
    notify({ type: 'error', title: t('servers.couldntJoin'), description: e instanceof Error ? e.message : String(e) })
  }
}
async function withdraw() {
  try {
    server.value = await api.withdrawJoinRequest(props.id)
  } catch (e) {
    notify({ type: 'error', title: t('servers.couldntWithdraw'), description: e instanceof Error ? e.message : String(e) })
  }
}
const leaving = ref(false)
async function leave() {
  await api.leaveServer(props.id)
  await loadServers()
  void router.push('/servers')
}

// ── Settings (admins) ───────────────────────────────────────────────────
const settingsOpen = ref(false)
const form = ref({ name: '', description: '', open: false, approval: false })
function openSettings() {
  if (!server.value) return
  form.value = { name: server.value.name, description: server.value.description, open: server.value.open, approval: server.value.approval }
  settingsOpen.value = true
}
async function saveSettings() {
  try {
    server.value = await api.updateServer(props.id, form.value)
    await loadServers()
    settingsOpen.value = false
  } catch (e) {
    notify({ type: 'error', title: t('common.couldntSave'), description: e instanceof Error ? e.message : String(e) })
  }
}
const deleting = ref(false)
async function deleteServer() {
  await api.deleteServer(props.id)
  await loadServers()
  void router.push('/servers')
}

const newChannel = ref('')
const addingChannel = ref(false)
async function addChannel() {
  try {
    const c = await api.createChannel(props.id, newChannel.value)
    await load()
    addingChannel.value = false
    newChannel.value = ''
    void router.push(`/servers/${props.id}/${c.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('server.couldntAddChannel'), description: e instanceof Error ? e.message : String(e) })
  }
}
async function deleteChannel(id: string) {
  try {
    await api.deleteChannel(id)
    await load()
    void router.push(`/servers/${props.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('server.couldntDeleteChannel'), description: e instanceof Error ? e.message : String(e) })
  }
}

// ── Join requests (owner and admins) ────────────────────────────────────
const requestsOpen = ref(false)
const requests = ref<User[]>([])
async function openRequests() {
  requestsOpen.value = true
  requests.value = await api.joinRequests(props.id)
}
// Someone asked or withdrew while it's open: keep the list current.
watch(
  () => server.value?.requests,
  async () => {
    if (requestsOpen.value) requests.value = await api.joinRequests(props.id).catch(() => requests.value)
  },
)
async function answer(u: User, approve: boolean) {
  try {
    await api.answerJoinRequest(props.id, u.id, approve)
    requests.value = requests.value.filter((x) => x.id !== u.id)
    await load()
    if (membersOpen.value) members.value = await api.serverMembers(props.id)
  } catch (e) {
    notify({ type: 'error', title: t('server.couldntAnswer'), description: e instanceof Error ? e.message : String(e) })
  }
}

// ── Members ─────────────────────────────────────────────────────────────
const membersOpen = ref(false)
const members = ref<(User & { role: Server['role'] })[]>([])
async function openMembers() {
  membersOpen.value = true
  members.value = await api.serverMembers(props.id)
}
const inviting = ref(false)
const invite = ref<User[]>([])
async function addMembers() {
  try {
    await api.addToServer(props.id, invite.value.map((u) => u.id))
    invite.value = []
    inviting.value = false
    await load()
    if (membersOpen.value) members.value = await api.serverMembers(props.id)
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntAdd'), description: e instanceof Error ? e.message : String(e) })
  }
}
function memberActions(m: User & { role: Server['role'] }) {
  if (!admin.value || m.role === 'owner') return []
  const items: MenuItem[] = []
  if (server.value?.role === 'owner')
    items.push(
      m.role === 'admin'
        ? { label: t('server.makeMember'), onSelect: () => setRole(m, 'member') }
        : { label: t('server.makeAdmin'), onSelect: () => setRole(m, 'admin') },
    )
  items.push({ label: t('server.remove'), icon: Trash2, onSelect: () => removeMember(m) })
  return items
}
async function setRole(m: User & { role: Server['role'] }, role: 'admin' | 'member') {
  await api.setServerRole(props.id, m.id, role)
  m.role = role
}
async function removeMember(m: User) {
  await api.removeFromServer(props.id, m.id)
  members.value = members.value.filter((x) => x.id !== m.id)
}

// ── Invite links (admins) ───────────────────────────────────────────────
const invitesOpen = ref(false)
const invites = ref<ServerInvite[]>([])
const loadingInvites = ref(false)
const creatingInvite = ref(false)
const inviteExpiry = ref('168')
const inviteMaxUses = ref('')
const inviteExpiryOptions = computed(() => [
  { value: '0', label: t('server.invites.never') },
  { value: '1', label: t('server.invites.h1') },
  { value: '24', label: t('server.invites.h24') },
  { value: '168', label: t('server.invites.d7') },
  { value: '720', label: t('server.invites.d30') },
])
async function openInvites() {
  invitesOpen.value = true
  loadingInvites.value = true
  try {
    invites.value = await api.serverInvites(props.id)
  } finally {
    loadingInvites.value = false
  }
}
async function createInvite() {
  if (creatingInvite.value) return
  creatingInvite.value = true
  try {
    const maxUses = Math.max(0, Number.parseInt(inviteMaxUses.value || '0', 10) || 0)
    const expiresInHours = Math.max(0, Number.parseInt(inviteExpiry.value || '0', 10) || 0)
    const inv = await api.createServerInvite(props.id, { maxUses, expiresInHours })
    invites.value = [inv, ...invites.value]
    inviteMaxUses.value = ''
  } catch (e) {
    notify({ type: 'error', title: t('common.couldntSave'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    creatingInvite.value = false
  }
}
async function copyInvite(code: string) {
  try {
    await navigator.clipboard.writeText(`${location.origin}/invites/${code}`)
    notify({ type: 'success', title: t('server.invites.copied'), compact: true })
  } catch {
    notify({ type: 'error', title: t('messages.couldntCopy') })
  }
}
async function revokeInvite(code: string) {
  try {
    await api.revokeServerInvite(props.id, code)
    invites.value = invites.value.filter((i) => i.code !== code)
  } catch (e) {
    notify({ type: 'error', title: t('common.couldntDelete'), description: e instanceof Error ? e.message : String(e) })
  }
}

interface MenuItem {
  label: string
  icon?: Component
  onSelect: () => void
}
// On narrow screens the channels are in the menu too.
const channelItems = computed<MenuItem[]>(() =>
  (server.value?.channels ?? []).map((c) => ({ label: `#${c.name}`, icon: Hash, onSelect: () => void router.push(`/servers/${props.id}/${c.id}`) })),
)
const serverMenu = computed(() => {
  const items: MenuItem[] = [
    { label: t('server.members'), icon: Users, onSelect: () => void openMembers() },
    ...(server.value?.role ? [{ label: t('server.notify.title'), icon: Bell, onSelect: () => (notifyOpen.value = true) }] : []),
  ]
  if (admin.value && server.value?.approval)
    items.push({
      label: server.value.requests ? t('server.requestsCount', { n: server.value.requests }) : t('server.requests'),
      icon: UserCheck,
      onSelect: () => void openRequests(),
    })
  if (admin.value)
    items.push(
      { label: t('chats.addPeople'), icon: UserPlus, onSelect: () => (inviting.value = true) },
      { label: t('server.invites.title'), icon: Link2, onSelect: () => void openInvites() },
      { label: t('server.addChannel'), icon: Plus, onSelect: () => (addingChannel.value = true) },
      { label: t('server.settings'), icon: Settings2, onSelect: openSettings },
    )
  if (server.value?.role === 'owner') items.push({ label: t('server.delete'), icon: Trash2, onSelect: () => (deleting.value = true) })
  else if (server.value?.role) items.push({ label: t('server.leave'), icon: LogOut, onSelect: () => (leaving.value = true) })
  return items
})

// Room under the message box for the iPhone's home bar (none while the
// keyboard's up: it sits above the home bar).
const { inset: keyboardUp, viewportHeight } = useKeyboard()
const homeBar = computed(() => (keyboardUp.value > 0 ? undefined : { paddingBottom: 'max(0.25rem, env(safe-area-inset-bottom))' }))
</script>

<template>
  <AsyncState :loading="loading" :error="error" retryable class="p-6" @retry="load">
    <div v-if="server" class="flex h-[calc(100dvh-3rem)] min-h-0 w-full" :style="viewportHeight ? { height: `calc(${viewportHeight}px - 3rem)` } : undefined">
      <aside class="flex w-56 shrink-0 flex-col border-r border-ink/10 max-md:hidden" :aria-label="t('server.channels')">
        <div class="flex items-start justify-between gap-2 p-4">
          <h1 tabindex="-1" class="min-w-0 truncate text-lg font-bold outline-none"><EmojiText :text="server.name ?? ''" :jumbo="false" /></h1>
          <Menu :items="serverMenu" :label="t('server.menu')" size="sm" />
        </div>
        <ul class="flex flex-col gap-0.5 px-2">
          <li v-for="c in server.channels" :key="c.id" class="group flex items-center">
            <RouterLink
              :to="`/servers/${server.id}/${c.id}`"
              :aria-current="c.id === current?.id ? 'page' : undefined"
              :class="['flex min-w-0 flex-1 items-center gap-1.5 rounded-md px-2 py-1.5 text-sm hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus', c.id === current?.id ? 'bg-hover font-bold' : 'text-ink/80']"
            >
              <Hash class="size-4 shrink-0" aria-hidden="true" /><span class="truncate"><EmojiText :text="c.name ?? ''" :jumbo="false" /></span>
            </RouterLink>
            <Button
              v-if="admin && (server.channels?.length ?? 0) > 1"
              variant="ghost"
              size="sm"
              square
              class="opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
              :aria-label="t('server.deleteChannel', { name: c.name })"
              @click="deleteChannel(c.id)"
            >
              <Trash2 class="size-3.5" aria-hidden="true" />
            </Button>
          </li>
        </ul>
      </aside>

      <section class="flex min-h-0 min-w-0 flex-1 flex-col" :aria-label="current ? `#${current.name}` : server.name">
        <header class="flex shrink-0 items-center gap-2 border-b border-ink/10 p-3">
          <Hash class="size-5 text-ink/65" aria-hidden="true" />
          <h2 class="min-w-0 flex-1 truncate font-bold"><EmojiText :text="current?.name ?? ''" :jumbo="false" /></h2>
          <span class="text-xs text-ink/65 max-sm:hidden">{{ t('servers.members', server.members) }}</span>
          <Menu class="md:hidden" :items="[...channelItems, ...serverMenu]" :label="t('server.channelsAndMenu')" size="sm" />
        </header>
        <div v-if="!server.role" class="flex flex-1 items-center justify-center p-6">
          <EmptyState
            v-if="server.requested"
            :icon="UserCheck"
            :title="t('servers.requestSent')"
            :description="t('server.waiting', { name: server.name })"
          >
            <Button @click="withdraw">{{ t('servers.withdraw') }}</Button>
          </EmptyState>
          <EmptyState
            v-else
            :icon="Users"
            :title="t('server.join', { name: server.name })"
            :description="server.description || (server.approval ? t('server.askDescription') : t('server.joinDescription'))"
          >
            <Button variant="primary" @click="join">{{ server.approval ? t('servers.askToJoin') : t('server.joinButton') }}</Button>
          </EmptyState>
        </div>
        <template v-else>
          <div v-if="loadingMessages" class="flex flex-1 items-center justify-center"><Spinner :label="t('chats.loading')" /></div>
          <MessageList
            v-else
            :messages="messages"
            :moderator="admin"
            :link="`/servers/${server.id}/${current?.id ?? ''}`"
            :has-more="hasMore"
            :loading-more="loadingMore"
            @older="older"
            @changed="upsert"
            @removed="(mid) => upsert({ ...messages.find((m) => m.id === mid)!, deleted: true, body: '', attachments: [] })"
          @reply="reply"
          />
          <div ref="box" class="border-t border-ink/10 px-3 pt-1 pb-1" :style="homeBar">
            <!-- Who's typing: just above the box, where it's seen (on a phone too, with the keyboard up). -->
            <TypingIndicator :names="typing.names.value" class="px-1 pb-1" />
            <ReplyBar v-if="replying" :message="replying" @cancel="replying = undefined" />
            <Composer :key="current?.id" :draft-key="current ? `channel:${current.id}` : undefined" :label="t('chats.message')" :placeholder="t('server.messageChannel', { name: current?.name ?? '' })" enter-sends :submit-label="t('composer.send')" :send="send" :typing="sayTyping" :members="everyone">
            </Composer>
          </div>
        </template>
      </section>
    </div>

    <Slideover v-model:open="notifyOpen" :title="t('server.notify.title')" :description="server?.name">
      <template #body>
        <RadioGroup :model-value="server?.notify || 'mentions'" :label="t('server.notify.question')" :options="notifyOptions" @update:model-value="setNotify" />
      </template>
    </Slideover>
    <Slideover v-model:open="membersOpen" :title="t('server.members')" :description="server?.name">
      <template #body>
        <ul class="flex flex-col gap-1">
          <li v-for="m in members" :key="m.id" class="flex items-center gap-3 rounded-lg p-2">
            <RouterLink :to="`/directory/${m.id}`" class="rounded-full" tabindex="-1" aria-hidden="true"><Avatar :user="avatarOf(m)" size="sm" decorative /></RouterLink>
            <RouterLink :to="`/directory/${m.id}`" class="min-w-0 flex-1 truncate text-sm font-bold hover:underline"><EmojiText :text="newest(m).name ?? ''" :jumbo="false" /></RouterLink>
            <span v-if="m.role !== 'member'" class="text-xs text-ink/65">{{ m.role === 'owner' ? t('server.owner') : t('server.admin') }}</span>
            <Menu v-if="memberActions(m).length" :items="memberActions(m)" :label="t('server.manage', { name: m.name })" size="sm" />
          </li>
        </ul>
      </template>
    </Slideover>

    <Slideover v-model:open="requestsOpen" :title="t('server.requests')" :description="server?.name">
      <template #body>
        <EmptyState v-if="!requests.length" :icon="UserCheck" size="sm" :title="t('server.noRequests')" />
        <ul v-else class="flex flex-col gap-1">
          <li v-for="u in requests" :key="u.id" class="flex items-center gap-3 rounded-lg p-2">
            <RouterLink :to="`/directory/${u.id}`" class="rounded-full" tabindex="-1" aria-hidden="true"><Avatar :user="avatarOf(u)" size="sm" decorative /></RouterLink>
            <span class="flex min-w-0 flex-1 flex-col">
              <RouterLink :to="`/directory/${u.id}`" class="truncate text-sm font-bold hover:underline"><EmojiText :text="displayName(u) ?? ''" :jumbo="false" /></RouterLink>
              <span v-if="u.email || u.handle" class="truncate text-xs text-ink/65">{{ u.email || `@${u.handle}` }}</span>
            </span>
            <Button size="sm" variant="ghost" @click="answer(u, false)">{{ t('server.decline') }}</Button>
            <Button size="sm" variant="primary" @click="answer(u, true)">{{ t('server.approve') }}</Button>
          </li>
        </ul>
      </template>
    </Slideover>

    <Slideover v-model:open="inviting" :title="t('chats.addPeople')" :description="server?.name">
      <template #body>
        <PeoplePicker v-model="invite" own-only :exclude="members.map((m) => m.id)" />
      </template>
      <template #footer>
        <Button variant="primary" :disabled="!invite.length" @click="addMembers">{{ t('chats.add', invite.length) }}</Button>
      </template>
    </Slideover>

    <Slideover v-model:open="invitesOpen" :title="t('server.invites.title')" :description="server?.name">
      <template #body>
        <div class="flex flex-col gap-5">
          <form class="flex flex-col gap-3 rounded-xl border border-line bg-surface p-3" @submit.prevent="createInvite">
            <Select v-model="inviteExpiry" :label="t('server.invites.expires')" :options="inviteExpiryOptions" />
            <Input v-model="inviteMaxUses" type="number" min="0" max="10000" :label="t('server.invites.maxUses')" :placeholder="t('server.invites.unlimited')" />
            <Button type="submit" variant="primary" size="sm" :disabled="creatingInvite">
              <Link2 class="size-4" aria-hidden="true" />
              {{ t('server.invites.create') }}
            </Button>
          </form>
          <Spinner v-if="loadingInvites" :label="t('common.loading')" />
          <p v-else-if="!invites.length" class="text-sm text-ink/65">{{ t('server.invites.none') }}</p>
          <ul v-else class="flex flex-col gap-2">
            <li v-for="inv in invites" :key="inv.code" class="flex items-center justify-between gap-2 rounded-lg border border-line px-3 py-2">
              <div class="min-w-0">
                <p class="truncate font-mono text-sm font-bold">{{ inv.code }}</p>
                <p class="text-xs text-ink/65">
                  {{ inv.maxUses ? t('server.invites.usesLimited', { uses: inv.uses, max: inv.maxUses }) : t('server.invites.usesUnlimited', { uses: inv.uses }) }}
                  <template v-if="inv.expiresAt"> · {{ t('server.invites.expiresAt', { time: formatDateTime(inv.expiresAt) }) }}</template>
                </p>
              </div>
              <div class="flex shrink-0 items-center gap-1">
                <Button size="sm" variant="basic" :aria-label="t('server.invites.copy')" @click="copyInvite(inv.code)">
                  <Copy class="size-3.5" aria-hidden="true" />
                </Button>
                <Button size="sm" variant="ghost" :aria-label="t('server.invites.revoke')" @click="revokeInvite(inv.code)">
                  <Trash2 class="size-3.5" aria-hidden="true" />
                </Button>
              </div>
            </li>
          </ul>
        </div>
      </template>
    </Slideover>

    <Slideover v-model:open="addingChannel" :title="t('server.addChannel')">
      <template #body>
        <form id="new-channel" @submit.prevent="addChannel">
          <Input v-model="newChannel" :label="t('server.channelName')" :placeholder="t('server.channelPlaceholder')" :max-length="60" />
        </form>
      </template>
      <template #footer>
        <Button type="submit" form="new-channel" variant="primary" :disabled="!newChannel.trim()">{{ t('server.addChannelButton') }}</Button>
      </template>
    </Slideover>

    <Slideover v-model:open="settingsOpen" :title="t('server.settings')">
      <template #body>
        <form id="server-settings" class="flex flex-col gap-4" @submit.prevent="saveSettings">
          <Input v-model="form.name" :label="t('servers.name')" :max-length="100" />
          <InputTextArea v-model="form.description" :label="t('upload.description')" :max-length="500" />
          <JoinAccess v-model:open="form.open" v-model:approval="form.approval" />
        </form>
      </template>
      <template #footer>
        <Button type="submit" form="server-settings" variant="primary" :disabled="!form.name.trim()">{{ t('common.save') }}</Button>
      </template>
    </Slideover>

    <ConfirmDialog
      v-model:open="deleting"
      :title="t('server.deleteTitle', { name: server?.name ?? '' })"
      :description="t('server.deleteDescription')"
      :confirm-label="t('server.delete')"
      danger
      @confirm="deleteServer"
    />
    <ConfirmDialog v-model:open="leaving" :title="t('server.leaveTitle', { name: server?.name ?? '' })" :confirm-label="t('server.leaveButton')" @confirm="leave" />
  </AsyncState>
</template>
