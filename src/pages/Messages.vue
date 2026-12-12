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
import { Archive, ArchiveRestore, ArrowLeft, LogOut, MessageCirclePlus, MessagesSquare, Pencil, UserPlus } from '@lucide/vue'
import { Avatar, AvatarGroup, Button, EmptyState, Input, Menu, RelativeTime, Slideover, Spinner, TypingIndicator, useNotifications, EmojiText } from '@thekestongroup/ui'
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
import { api, oldestFirst, type Attachment, type Chat, type Message, type User } from '../lib/api'
import { onLive } from '../lib/live'
import { useTyping } from '../lib/typing'
import { avatarOf, chatName, chats, loadChats, me } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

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
async function rename() {
  if (!props.id) return
  await api.renameChat(props.id, newName.value.trim())
  await loadChats()
  renaming.value = false
}
async function leave() {
  if (!props.id) return
  await api.leaveChat(props.id)
  await loadChats()
  void router.push('/messages')
}
// Closing a chat: off the list (under Closed chats) until there's a new
// message in it, or you open it again.
const showClosed = closedListShown
const shown = computed(() => chats.value.filter((c) => !!c.closed === showClosed.value))
const closedCount = computed(() => chats.value.filter((c) => c.closed).length)
async function setClosed(closed: boolean) {
  if (!props.id) return
  try {
    await api.closeChat(props.id, closed)
    await loadChats()
    if (closed) void router.push('/messages')
    else showClosed.value = false
  } catch (e) {
    notify({ type: 'error', title: t('chats.couldntClose'), description: e instanceof Error ? e.message : String(e) })
  }
}
const listActions = computed(() => [
  { label: closedCount.value ? t('chats.closedCount', { count: closedCount.value }) : t('chats.closed'), icon: Archive, onSelect: () => (showClosed.value = true) },
])
const chatActions = computed(() => [
  ...(chat.value?.isGroup
    ? [
        { label: t('chats.addPeople'), icon: UserPlus, onSelect: () => (adding.value = true) },
        { label: t('chats.rename'), icon: Pencil, onSelect: () => ((newName.value = chat.value?.name ?? ''), (renaming.value = true)) },
      ]
    : []),
  chat.value?.closed
    ? { label: t('chats.reopen'), icon: ArchiveRestore, onSelect: () => void setClosed(false) }
    : { label: t('chats.close'), icon: Archive, onSelect: () => void setClosed(true) },
  ...(chat.value?.isGroup ? [{ label: t('chats.leave'), icon: LogOut, onSelect: leave }] : []),
])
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
const { inset: keyboardUp } = useKeyboard()
const homeBar = computed(() => (keyboardUp.value > 0 ? undefined : { paddingBottom: 'max(0.25rem, env(safe-area-inset-bottom))' }))
</script>

<template>
  <div class="relative flex h-[calc(100dvh-3rem)] min-h-0 w-full overflow-hidden">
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
      <EmptyState v-if="showClosed && !shown.length" size="sm" :icon="Archive" :title="t('chats.noClosed')" :description="t('chats.noClosedDescription')" class="p-4" />
      <EmptyState v-else-if="!shown.length && closedCount" size="sm" :icon="MessagesSquare" :title="t('chats.allClosed')" :description="t('chats.allClosedDescription')" class="p-4" />
      <EmptyState v-else-if="!shown.length" size="sm" :icon="MessagesSquare" :title="t('chats.none')" :description="t('chats.noneDescription')" class="p-4" />
      <ul v-else class="flex min-h-0 flex-1 flex-col overflow-y-auto px-2 pb-2">
        <li v-for="c in shown" :key="c.id">
          <RouterLink
            :to="`/messages/${c.id}`"
            :aria-current="c.id === id ? 'page' : undefined"
            :class="['flex items-center gap-3 rounded-lg p-2 hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus', c.id === id && 'bg-hover']"
          >
            <AvatarGroup v-if="c.isGroup" :users="others(c).slice(0, 2).map(avatarOf)" size="sm" />
            <PresenceDot v-else :user-id="others(c)[0]?.id"><Avatar :user="avatarOf(others(c)[0])" size="md" decorative /></PresenceDot>
            <span class="flex min-w-0 flex-1 flex-col">
              <span class="flex items-baseline justify-between gap-2">
                <span :class="['truncate text-sm', c.unread ? 'font-bold' : 'font-medium']"><EmojiText :text="chatName(c) ?? ''" :jumbo="false" /></span>
                <RelativeTime :date="c.activeAt" class="shrink-0 text-xs text-ink/65" />
              </span>
              <span :class="['truncate text-xs', c.unread ? 'text-ink' : 'text-ink/65']"><EmojiText :text="preview(c) ?? ''" :jumbo="false" /></span>
            </span>
            <span v-if="c.unread" class="rounded-full bg-red-fg px-1.5 text-xs font-bold text-white">{{ c.unread }}<span class="sr-only"> {{ t('chats.unread') }}</span></span>
          </RouterLink>
        </li>
      </ul>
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
        <header class="flex items-center gap-3 border-b border-ink/10 px-4 py-3">
          <Button variant="ghost" size="sm" square class="md:hidden" :aria-label="t('chats.back')" @click="swipe.slideOff()"><ArrowLeft class="size-4" aria-hidden="true" /></Button>
          <RouterLink v-if="!chat.isGroup && others(chat)[0]" :to="`/directory/${others(chat)[0].id}`" class="rounded-full focus-visible:outline-2 focus-visible:outline-focus" tabindex="-1" aria-hidden="true">
            <PresenceDot :user-id="others(chat)[0]?.id"><Avatar :user="avatarOf(others(chat)[0])" size="sm" decorative /></PresenceDot>
          </RouterLink>
          <div class="flex min-w-0 flex-1 flex-col">
            <h2 class="truncate font-bold">
              <RouterLink v-if="!chat.isGroup && others(chat)[0]" :to="`/directory/${others(chat)[0].id}`" class="hover:underline"><EmojiText :text="chatName(chat) ?? ''" :jumbo="false" /></RouterLink>
              <template v-else><EmojiText :text="chatName(chat) ?? ''" :jumbo="false" /></template>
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

    <Slideover v-model:open="renaming" :title="t('chats.renameGroup')">
      <template #body>
        <form id="rename-chat" @submit.prevent="rename"><Input v-model="newName" :label="t('chats.groupName')" :max-length="100" /></form>
      </template>
      <template #footer>
        <Button type="submit" form="rename-chat" variant="primary">{{ t('common.save') }}</Button>
      </template>
    </Slideover>
  </div>
</template>
