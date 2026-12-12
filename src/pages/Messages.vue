<script lang="ts">
import { ref as plainRef } from 'vue'
// Whether the list shows your closed chats: kept while you open them (the
// page is made afresh for each chat).
const closedListShown = plainRef(false)
</script>

<script setup lang="ts">
// Messages: your chats (one-to-one and groups) on the left, the open one on
// the right. New messages arrive live.
import { useKeyboard } from '../lib/keyboard'
import { current as newest } from '../lib/profiles'
import { Eye, ArrowLeft, Bell, BellOff, CheckCheck, EyeOff, ImagePlus, LogOut, MessageCirclePlus, MessagesSquare, Pencil, Shield, Trash2, UserPlus, Users } from '@lucide/vue'
import { Avatar, AvatarGroup, Button, ContextMenu, EmptyState, Input, Menu, type ContextMenuItem, RelativeTime, Slideover, Spinner, TypingIndicator, useNotifications, EmojiText } from '@thekestongroup/ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { useSwipeBack } from '../lib/swipeBack'
import Composer from '../components/Composer.vue'
import ReplyBar from '../components/ReplyBar.vue'
import MessageList from '../components/MessageList.vue'
import PeoplePicker from '../components/PeoplePicker.vue'
import PresenceDot from '../components/PresenceDot.vue'
import PresenceText from '../components/PresenceText.vue'
import { watchPresence } from '../lib/presence'
import { api, oldestFirst, type Attachment, type Chat, type ChatMember, type Message, type User } from '../lib/api'
import { onLive } from '../lib/live'
import { useTyping } from '../lib/typing'
import { avatarOf, chatName, chats, isMuted, loadChats, me } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t, locale } = useI18n()

const props = defineProps<{ id?: string }>()
const router = useRouter()
const { notify } = useNotifications()

const chat = computed<Chat | undefined>(() => chats.value.find((c) => c.id === props.id))
const messages = ref<Message[]>([])
const loading = ref(false)
const hasMore = ref(false)
const loadingMore = ref(false)
const PAGE = 50

async function open(id?: string) {
  messages.value = []
  if (!id) return
  loading.value = true
  try {
    if (!chats.value.some((c) => c.id === id)) await loadChats()
    const list = await api.chatMessages(id)
    messages.value = oldestFirst(list)
    hasMore.value = list.length === PAGE
    await readWhenLooking(id)
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntOpen'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    loading.value = false
  }
}
watch(() => props.id, open, { immediate: true })

// Read only once you're looking: a chat open in a tab (or window) you're not
// in stays unread, and is read when you go to it.
let unseen: string | undefined
async function readWhenLooking(id: string) {
  if (document.visibilityState === 'visible' && document.hasFocus()) return markRead(id)
  unseen = id
}
function looking() {
  if (!unseen || document.visibilityState !== 'visible' || !document.hasFocus()) return
  const id = unseen
  unseen = undefined
  if (id === props.id) void markRead(id).catch(() => undefined)
}

async function markRead(id: string) {
  // Its notifications on this device have been seen (the service worker clears them).
  navigator.serviceWorker?.controller?.postMessage({ type: 'read', group: `chat-${id}` })
  await api.readChat(id)
  const c = chats.value.find((x) => x.id === id)
  if (c) c.unread = 0
}

async function older() {
  if (!props.id || !messages.value.length) return
  loadingMore.value = true
  try {
    const list = await api.chatMessages(props.id, messages.value[0].createdAt)
    messages.value = [...oldestFirst(list), ...messages.value]
    hasMore.value = list.length === PAGE
  } finally {
    loadingMore.value = false
  }
}

// Replying to a message: the bar above the box, sent with the next message.
const replying = ref<Message>()
const box = ref<HTMLElement>()

// Phones: the chat slides in over the list, and swiping right slides it off.
const chatEl = ref<HTMLElement>()
const swipe = useSwipeBack(chatEl, '/messages')
const phoneSized = window.matchMedia('(max-width: 767px)').matches
function reply(m: Message) {
  replying.value = m
  // Into the message box, and again once whatever menu it came from has
  // closed (menus give focus back to what opened them as they go).
  const focus = () => box.value?.querySelector<HTMLElement>('[contenteditable="true"], textarea')?.focus()
  void nextTick(focus)
  setTimeout(() => !box.value?.contains(document.activeElement) && focus(), 350)
}
watch(() => props.id, () => (replying.value = undefined))

async function send(body: string, attachments: Attachment[]) {
  if (!props.id) return
  const m = await api.sendToChat(props.id, body, attachments, replying.value?.id)
  replying.value = undefined
  upsert(m)
}

const typing = useTyping((e) => !!e.chatId && e.chatId === props.id)
function sayTyping() {
  if (props.id) api.chatTyping(props.id).catch(() => undefined)
}

function upsert(m: Message) {
  const i = messages.value.findIndex((x) => x.id === m.id)
  if (i >= 0) messages.value[i] = m
  else messages.value = [...messages.value, m]
}

// Live: a message here (new, edited or deleted) is fetched and shown.
let stop: (() => void) | undefined
onMounted(() => {
  window.addEventListener('focus', looking)
  document.addEventListener('visibilitychange', looking)
  stop = onLive(async (e) => {
    if (e.type !== 'message' || !e.chatId || e.chatId !== props.id || !e.messageId) return
    try {
      const m = await api.message(e.messageId)
      upsert(m)
      typing.stopped(m.author?.id)
      void readWhenLooking(e.chatId).catch(() => undefined)
    } catch {
      // Gone (we left the chat?): nothing to show.
    }
  })
})
onBeforeUnmount(() => {
  stop?.()
  window.removeEventListener('focus', looking)
  document.removeEventListener('visibilitychange', looking)
})

// ── New chat or group ───────────────────────────────────────────────────
const starting = ref(false)
const picked = ref<User[]>([])
const groupName = ref('')
const creating = ref<'idle' | 'loading'>('idle')
async function start() {
  creating.value = 'loading'
  try {
    const c = await api.createChat(
      picked.value.map((u) => u.id),
      picked.value.length > 1 ? groupName.value.trim() || picked.value.map((u) => u.name.split(' ')[0]).join(', ') : '',
    )
    await loadChats()
    starting.value = false
    picked.value = []
    groupName.value = ''
    void router.push(`/messages/${c.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntStart'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    creating.value = 'idle'
  }
}

// ── A group's settings ──────────────────────────────────────────────────
const adding = ref(false)
const addPicked = ref<User[]>([])
async function addPeople() {
  if (!props.id) return
  try {
    await api.addToChat(props.id, addPicked.value.map((u) => u.id))
    await loadChats()
    adding.value = false
    addPicked.value = []
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntAdd'), description: e instanceof Error ? e.message : String(e) })
  }
}
const renaming = ref(false)
const newName = ref('')
const iconMediaId = ref<string>()
const iconPreview = ref<string>()
const uploadingIcon = ref(false)
const savingGroup = ref(false)
const iconFileInput = ref<HTMLInputElement>()

function openGroupEdit(c: Chat) {
  newName.value = c.name ?? ''
  iconMediaId.value = undefined
  iconPreview.value = c.icon
  renaming.value = true
}
async function pickIcon(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  if (!file) return
  uploadingIcon.value = true
  try {
    const res = await api.upload('image', file)
    iconMediaId.value = res.id
    iconPreview.value = res.url
  } catch (err) {
    notify({ type: 'error', title: t('chats.couldntUpdate'), description: err instanceof Error ? err.message : String(err) })
  } finally {
    uploadingIcon.value = false
    if (iconFileInput.value) iconFileInput.value.value = ''
  }
}
function clearIcon() {
  iconMediaId.value = ''
  iconPreview.value = undefined
}
async function saveGroup() {
  if (!props.id || savingGroup.value) return
  savingGroup.value = true
  try {
    const body: { name?: string; iconMediaId?: string } = { name: newName.value.trim() }
    if (iconMediaId.value !== undefined) body.iconMediaId = iconMediaId.value
    await api.updateChat(props.id, body)
    await loadChats()
    renaming.value = false
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntUpdate'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    savingGroup.value = false
  }
}

const membersOpen = ref(false)
const isGroupAdmin = (c: Chat | undefined) => !!c?.isGroup && c.myRole === 'admin'
function memberMenu(m: ChatMember) {
  if (!chat.value || !isGroupAdmin(chat.value) || m.id === me.value?.user.id) return []
  return [
    m.role === 'admin'
      ? { label: t('chats.makeMember'), icon: Users, onSelect: () => void changeRole(m, 'member') }
      : { label: t('chats.makeAdmin'), icon: Shield, onSelect: () => void changeRole(m, 'admin') },
    { label: t('chats.removeMember'), icon: Trash2, onSelect: () => void kickMember(m) },
  ]
}
async function changeRole(m: ChatMember, role: 'admin' | 'member') {
  if (!props.id) return
  try {
    await api.setChatRole(props.id, m.id, role)
    await loadChats()
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntUpdate'), description: e instanceof Error ? e.message : String(e) })
  }
}
async function kickMember(m: ChatMember) {
  if (!props.id) return
  try {
    await api.removeChatMember(props.id, m.id)
    await loadChats()
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntUpdate'), description: e instanceof Error ? e.message : String(e) })
  }
}
async function leave(c: Chat) {
  await api.leaveChat(c.id)
  await loadChats()
  if (c.id === props.id) void router.push('/messages')
}
// Closing a chat: off the list (under Closed chats) until there's a new
// message in it, or you open it again.
const showClosed = closedListShown
const shown = computed(() => chats.value.filter((c) => !!c.closed === showClosed.value))
const closedCount = computed(() => chats.value.filter((c) => c.closed).length)
async function setClosed(c: Chat, closed: boolean) {
  try {
    await api.closeChat(c.id, closed)
    await loadChats()
    if (closed && c.id === props.id) void router.push('/messages')
    else if (!closed) showClosed.value = false
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntClose'), description: e instanceof Error ? e.message : String(e) })
  }
}
const listActions = computed(() => [
  { label: closedCount.value ? t('chats.closedCount', { count: closedCount.value }) : t('chats.closed'), icon: EyeOff, onSelect: () => (showClosed.value = true) },
])
// Muting: no notifications from it for a while, or until it's unmuted.
const muteChoices: [string, number][] = [['m15', 15], ['h1', 60], ['h3', 180], ['h8', 480], ['h24', 1440], ['week', 10080], ['forever', -1]]
async function mute(c: Chat, minutes: number) {
  try {
    await api.muteChat(c.id, minutes)
    await loadChats()
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntMute'), description: e instanceof Error ? e.message : String(e) })
  }
}
const mutedLabel = (c: Chat) =>
  c.mutedForever || !c.mutedUntil ? t('chats.muted') : t('chats.mutedUntil', { time: new Date(c.mutedUntil).toLocaleString(locale.value, { weekday: 'short', hour: 'numeric', minute: '2-digit' }) })
// A chat's actions: in its ⋯ menu, and on right-click or press and hold in
// the list. Adding people and renaming happen in the chat, so they open it.
async function inChat(c: Chat, then: () => void) {
  if (c.id !== props.id) await router.push(`/messages/${c.id}`)
  then()
}
function actionsFor(c: Chat | undefined): ContextMenuItem[] {
  if (!c) return []
  return [
    ...(c.isGroup ? [{ label: t('chats.members'), icon: Users, onSelect: () => void inChat(c, () => (membersOpen.value = true)) }] : []),
    ...(isGroupAdmin(c)
      ? [
          { label: t('chats.addPeople'), icon: UserPlus, onSelect: () => void inChat(c, () => (adding.value = true)) },
          { label: t('chats.editGroup'), icon: Pencil, onSelect: () => void inChat(c, () => openGroupEdit(c)) },
        ]
      : []),
    isMuted(c)
      ? { label: t('chats.unmute'), icon: Bell, onSelect: () => void mute(c, 0) }
      : {
          label: t('chats.mute'),
          icon: BellOff,
          children: muteChoices.map(([key, minutes]) => ({ label: t(`chats.muteFor.${key}`), onSelect: () => void mute(c, minutes) })),
        },
    c.closed
      ? { label: t('chats.reopen'), icon: Eye, onSelect: () => void setClosed(c, false) }
      : { label: t('chats.close'), icon: EyeOff, onSelect: () => void setClosed(c, true) },
    ...(c.isGroup ? [{ label: t('chats.leave'), icon: LogOut, danger: true, onSelect: () => void leave(c) }] : []),
  ]
}
const chatActions = computed(() => actionsFor(chat.value))
// Right-click (or press and hold) a chat in the list: mark it read, then its actions.
const menuChat = ref<Chat>()
const menuOpen = ref(false)
function canOpenChatMenu(e: MouseEvent | PointerEvent) {
  const li = (e.target as HTMLElement).closest<HTMLElement>('[data-chat]')
  const c = li && chats.value.find((x) => x.id === li.dataset.chat)
  if (!c) return false
  menuChat.value = c
}
const chatMenuItems = computed<ContextMenuItem[]>(() => {
  const c = menuChat.value
  if (!c) return []
  return [
    ...(c.unread ? [{ label: t('chats.markRead'), icon: CheckCheck, onSelect: () => void markRead(c.id).catch(() => undefined) }] : []),
    ...actionsFor(c),
  ]
})
const others = (c: Chat) => c.members.filter((m) => m.id !== me.value?.user.id)
// Online dots for everyone you chat with one-to-one.
watch(chats, (list) => watchPresence(list.filter((c) => !c.isGroup).map((c) => others(c)[0]?.id)), { immediate: true })
function preview(c: Chat) {
  const m = c.last
  if (!m) return t('chats.noMessages')
  if (m.deleted) return t('chats.messageDeleted')
  const a = m.attachments[0]
  const text = m.body || (a?.kind === 'voice' ? t('attachments.voice') : a?.kind === 'gif' ? t('attachments.gif') : a?.kind === 'video' ? t('attachments.video') : t('attachments.picture'))
  if (m.author?.id === me.value?.user.id) return t('chats.fromYou', { text })
  if (c.isGroup && m.author) return t('chats.from', { name: newest(m.author).name.split(' ')[0], text })
  return text
}

// Room under the message box for the iPhone's home bar (none while the
// keyboard's up: it sits above the home bar).
const { inset: keyboardUp, viewportHeight } = useKeyboard()
const homeBar = computed(() => (keyboardUp.value > 0 ? undefined : { paddingBottom: 'max(0.25rem, env(safe-area-inset-bottom))' }))
</script>

<template>
  <div class="relative flex h-[calc(100dvh-3rem)] min-h-0 w-full overflow-hidden" :style="viewportHeight ? { height: `calc(${viewportHeight}px - 3rem)` } : undefined">
    <!-- The list of chats -->
    <aside :class="['flex w-full min-h-0 flex-col border-r border-ink/10 md:w-80 md:shrink-0', id && !swipe.revealing.value && 'max-md:invisible']" :inert="id && !swipe.revealing.value ? phoneSized : undefined" :aria-label="t('chats.chats')">
      <div class="flex items-center justify-between gap-2 p-4">
        <template v-if="showClosed">
          <Button variant="ghost" size="sm" square :aria-label="t('chats.backToChats')" :title="t('chats.backToChats')" @click="showClosed = false"><ArrowLeft class="size-4" aria-hidden="true" /></Button>
          <h1 tabindex="-1" class="flex-1 text-xl font-bold outline-none">{{ t('chats.closed') }}</h1>
        </template>
        <template v-else>
          <h1 tabindex="-1" class="flex-1 text-xl font-bold outline-none">{{ t('titles.messages') }}</h1>
          <Button size="sm" variant="primary" @click="starting = true"><MessageCirclePlus class="size-4" aria-hidden="true" /> {{ t('chats.new') }}</Button>
          <Menu :items="listActions" :label="t('chats.more')" size="sm" />
        </template>
      </div>
      <p v-if="showClosed && shown.length" class="px-4 pb-2 text-xs text-ink/65">{{ t('chats.hiddenNote') }}</p>
      <EmptyState v-if="showClosed && !shown.length" size="sm" :icon="EyeOff" :title="t('chats.noClosed')" :description="t('chats.noClosedDescription')" class="p-4" />
      <EmptyState v-else-if="!shown.length && closedCount" size="sm" :icon="MessagesSquare" :title="t('chats.allClosed')" :description="t('chats.allClosedDescription')" class="p-4" />
      <EmptyState v-else-if="!shown.length" size="sm" :icon="MessagesSquare" :title="t('chats.none')" :description="t('chats.noneDescription')" class="p-4" />
      <ContextMenu
        v-else
        v-model:open="menuOpen"
        as="ul"
        :items="chatMenuItems"
        :title="menuChat ? chatName(menuChat) : undefined"
        :can-open="canOpenChatMenu"
        :link-component="RouterLink"
        class="flex min-h-0 flex-1 flex-col overflow-y-auto px-2 pb-2"
      >
        <li v-for="c in shown" :key="c.id" :data-chat="c.id">
          <RouterLink
            :to="`/messages/${c.id}`"
            :aria-current="c.id === id ? 'page' : undefined"
            :class="['flex items-center gap-3 rounded-lg p-2 hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus', (c.id === id || (menuOpen && menuChat?.id === c.id)) && 'bg-hover']"
          >
            <Avatar v-if="c.isGroup && c.icon" :user="{ name: chatName(c), avatar: c.icon }" size="md" decorative />
            <AvatarGroup v-else-if="c.isGroup" :users="others(c).slice(0, 2).map(avatarOf)" size="sm" />
            <PresenceDot v-else :user-id="others(c)[0]?.id"><Avatar :user="avatarOf(others(c)[0])" size="md" decorative /></PresenceDot>
            <span class="flex min-w-0 flex-1 flex-col">
              <span class="flex items-baseline justify-between gap-2">
                <span :class="['flex min-w-0 items-center gap-1 text-sm', c.unread && !isMuted(c) ? 'font-bold' : 'font-medium']">
                  <span class="truncate"><EmojiText :text="chatName(c) ?? ''" :jumbo="false" /></span>
                  <BellOff v-if="isMuted(c)" class="size-3.5 shrink-0 text-ink/55" :aria-label="mutedLabel(c)" />
                </span>
                <RelativeTime :date="c.activeAt" class="shrink-0 text-xs text-ink/65" />
              </span>
              <span :class="['truncate text-xs', c.unread ? 'text-ink' : 'text-ink/65']"><EmojiText :text="preview(c) ?? ''" :jumbo="false" /></span>
            </span>
            <span v-if="c.unread" :class="['rounded-full px-1.5 text-xs font-bold', isMuted(c) ? 'bg-ink/15 text-ink/75' : 'bg-red text-white']">{{ c.unread }}<span class="sr-only"> {{ t('chats.unread') }}</span></span>
          </RouterLink>
        </li>
      </ContextMenu>
    </aside>

    <!-- The open chat -->
    <section
      ref="chatEl"
      :class="[
        'flex min-h-0 min-w-0 flex-1 flex-col',
        !id && 'max-md:hidden',
        // On a phone: over the list (which shows underneath while it's swiped).
        id && 'max-md:absolute max-md:inset-0 max-md:z-10 max-md:bg-background max-md:shadow-xl',
        id && swipe.slidIn && 'max-md:animate-slide-in-right',
      ]"
      :style="swipe.style.value" :aria-label="chat ? chatName(chat) : t('chats.chat')">
      <template v-if="id && chat">
        <header class="flex shrink-0 items-center gap-3 border-b border-ink/10 px-4 py-3">
          <Button variant="ghost" size="sm" square class="md:hidden" :aria-label="t('chats.back')" @click="swipe.slideOff()"><ArrowLeft class="size-4" aria-hidden="true" /></Button>
          <Avatar v-if="chat.isGroup && chat.icon" :user="{ name: chatName(chat), avatar: chat.icon }" size="sm" decorative />
          <RouterLink v-else-if="!chat.isGroup && others(chat)[0]" :to="`/directory/${others(chat)[0].id}`" class="rounded-full focus-visible:outline-2 focus-visible:outline-focus" tabindex="-1" aria-hidden="true">
            <PresenceDot :user-id="others(chat)[0]?.id"><Avatar :user="avatarOf(others(chat)[0])" size="sm" decorative /></PresenceDot>
          </RouterLink>
          <div class="flex min-w-0 flex-1 flex-col">
            <h2 class="truncate font-bold">
              <RouterLink v-if="!chat.isGroup && others(chat)[0]" :to="`/directory/${others(chat)[0].id}`" class="hover:underline"><EmojiText :text="chatName(chat) ?? ''" :jumbo="false" /></RouterLink>
              <template v-else><EmojiText :text="chatName(chat) ?? ''" :jumbo="false" /></template>
              <BellOff v-if="isMuted(chat)" class="ml-1.5 inline size-3.5 align-baseline text-ink/55" :aria-label="mutedLabel(chat)" />
            </h2>
            <p v-if="chat.isGroup" class="text-xs text-ink/65">{{ t('chats.people', chat.members.length) }}</p>
            <PresenceText v-else :user-id="others(chat)[0]?.id" class="text-xs text-ink/65" />
          </div>
          <Menu :items="chatActions" :label="t('chats.settings')" size="sm" />
        </header>
        <div v-if="loading" class="flex flex-1 items-center justify-center"><Spinner :label="t('chats.loading')" /></div>
        <MessageList
          v-else
          :messages="messages"
          :has-more="hasMore"
          :loading-more="loadingMore"
          :reads="chat.reads"
          :members="chat.members"
          :group="chat.isGroup"
          :link="`/messages/${chat.id}`"
          @older="older"
          @changed="upsert"
          @removed="(mid) => upsert({ ...messages.find((m) => m.id === mid)!, deleted: true, body: '', attachments: [] })"
          @reply="reply"
        />
        <div ref="box" class="border-t border-ink/10 px-3 pt-1 pb-1" :style="homeBar">
          <!-- Who's typing: just above the box, where it's seen (on a phone too, with the keyboard up). -->
          <TypingIndicator :names="typing.names.value" class="px-1 pb-1" />
          <ReplyBar v-if="replying" :message="replying" @cancel="replying = undefined" />
          <Composer :key="id" :draft-key="`chat:${id}`" :label="t('chats.message')" :placeholder="t('chats.messageTo', { name: chatName(chat) })" enter-sends :submit-label="t('composer.send')" :send="send" :typing="sayTyping" :members="chat?.members">
          </Composer>
        </div>
      </template>
      <div v-else class="flex flex-1 items-center justify-center p-6">
        <EmptyState :icon="MessagesSquare" :title="t('chats.pick')" :description="t('chats.pickDescription')" />
      </div>
    </section>

    <Slideover v-model:open="starting" :title="t('chats.newChat')" :description="t('chats.newChatDescription')" :unsaved-changes="!!picked.length" @discard="picked = []">
      <template #body>
        <div class="flex flex-col gap-4">
          <Input v-if="picked.length > 1" v-model="groupName" :label="t('chats.groupNameOptional')" :max-length="100" />
          <PeoplePicker v-model="picked" />
        </div>
      </template>
      <template #footer>
        <Button variant="primary" :disabled="!picked.length" :status="creating" @click="start">
          {{ picked.length > 1 ? t('chats.startGroup', { n: picked.length + 1 }) : t('chats.startChat') }}
        </Button>
      </template>
    </Slideover>

    <Slideover v-model:open="adding" :title="t('chats.addPeople')" :description="chat ? t('chats.addTo', { name: chatName(chat) }) : undefined">
      <template #body>
        <PeoplePicker v-model="addPicked" :exclude="chat?.members.map((m) => m.id)" />
      </template>
      <template #footer>
        <Button variant="primary" :disabled="!addPicked.length" @click="addPeople">{{ t('chats.add', addPicked.length) }}</Button>
      </template>
    </Slideover>

    <Slideover v-model:open="membersOpen" :title="t('chats.members')" :description="chat ? chatName(chat) : undefined">
      <template #body>
        <ul v-if="chat" class="flex flex-col gap-1">
          <li v-for="m in chat.members" :key="m.id" class="flex items-center gap-3 rounded-lg p-2">
            <RouterLink :to="`/directory/${m.id}`" class="rounded-full" tabindex="-1" aria-hidden="true"><Avatar :user="avatarOf(m)" size="sm" decorative /></RouterLink>
            <RouterLink :to="`/directory/${m.id}`" class="min-w-0 flex-1 truncate text-sm font-bold hover:underline"><EmojiText :text="newest(m).name ?? ''" :jumbo="false" /></RouterLink>
            <span v-if="m.role === 'admin'" class="text-xs font-medium text-ink/65">{{ t('chats.admin') }}</span>
            <Menu v-if="memberMenu(m).length" :items="memberMenu(m)" :label="t('chats.more')" size="sm" />
          </li>
        </ul>
      </template>
    </Slideover>

    <Slideover v-model:open="renaming" :title="t('chats.editGroup')">
      <template #body>
        <form id="rename-chat" class="flex flex-col gap-4" @submit.prevent="saveGroup">
          <div class="flex items-center gap-3">
            <Avatar v-if="iconPreview" :user="{ name: newName || chatName(chat!), avatar: iconPreview }" size="lg" decorative />
            <AvatarGroup v-else-if="chat" :users="others(chat).slice(0, 2).map(avatarOf)" size="md" />
            <div class="flex flex-wrap items-center gap-2">
              <input ref="iconFileInput" type="file" accept="image/jpeg,image/png,image/gif,image/webp" class="sr-only" @change="pickIcon" />
              <Button type="button" size="sm" variant="basic" :disabled="uploadingIcon" @click="iconFileInput?.click()">
                <ImagePlus class="size-4" aria-hidden="true" />
                {{ t('chats.changeIcon') }}
              </Button>
              <Button v-if="iconPreview" type="button" size="sm" variant="ghost" @click="clearIcon">
                {{ t('chats.removeIcon') }}
              </Button>
            </div>
          </div>
          <Input v-model="newName" :label="t('chats.groupName')" :max-length="100" />
        </form>
      </template>
      <template #footer>
        <Button type="submit" form="rename-chat" variant="primary" :disabled="savingGroup || uploadingIcon">{{ t('common.save') }}</Button>
      </template>
    </Slideover>
  </div>
</template>
