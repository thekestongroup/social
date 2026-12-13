<script setup lang="ts">
// Messages in a chat or a channel, oldest at the top. The list stays at the
// bottom as messages arrive, unless you've scrolled up to read.
import { Check, CheckCheck, Copy, CornerUpLeft, Link2, Pencil, Reply, Smile, Trash2 } from '@lucide/vue'
import { Avatar, Button, ConfirmDialog, ContextMenu, Emoji, EmojiPicker, InputRichText, Menu, RelativeTime, Tooltip, formatDateTime, useNotifications, type ContextMenuItem, EmojiText } from '@thekestongroup/ui'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { api, type Message, type Read, type User } from '../lib/api'
import { avatarOf, me } from '../lib/session'
import Attachments from './Attachments.vue'
import LinkPreview from './LinkPreview.vue'
import PersonMenu from './PersonMenu.vue'
import ReactionPicker from './ReactionPicker.vue'
import { doubleTapReaction, limitedTo, loadFavourites, quickReactions, setDoubleTapReaction, used } from '../lib/reactions'
import { frequentEmoji, noteEmoji } from '../lib/emoji'
import Reactions from './Reactions.vue'
import { displayName } from '../lib/nicknames'
import RichText from './RichText.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{
  messages: Message[]
  /** They run the server: they can delete anyone's messages. */
  moderator?: boolean
  hasMore?: boolean
  loadingMore?: boolean
  /** In a chat: up to when the others have read it (read receipts). */
  reads?: Read[]
  /** In a chat: who's in it (for "Seen by"). */
  members?: User[]
  group?: boolean
  /** Where this chat or channel is (e.g. /messages/<id>), for links to its messages. */
  link: string
}>()
const emit = defineEmits<{ older: []; changed: [m: Message]; removed: [id: string]; reply: [m: Message] }>()
const { notify } = useNotifications()

// Reacting from the hover button: through the message's reactions row if it
// has one (same toggling), otherwise straight to the server.
const reactionRows = new Map<string, InstanceType<typeof Reactions>>()
function setReactions(id: string, el: unknown) {
  if (el) reactionRows.set(id, el as InstanceType<typeof Reactions>)
  else reactionRows.delete(id)
}
async function react(m: Message, emoji: string) {
  const row = reactionRows.get(m.id)
  if (row) return row.toggle(emoji)
  try {
    emit('changed', { ...m, reactions: await api.reactToMessage(m.id, emoji, true) })
  } catch (e) {
    notify({ type: 'error', title: t('reactions.couldntReact'), description: e instanceof Error ? e.message : String(e) })
  }
}
const list = ref<HTMLElement>()

// Double-tap anywhere on a message (a phone), its author's name and picture
// and its pictures included: react with your double-tap reaction (set in
// the press-and-hold drawer). Already reacted with it: nothing.
//
// A tap on something that does something (the name, a picture, a link)
// waits a moment first: a second tap reacts instead; otherwise it goes
// ahead. Not on controls you tap quickly (reactions, players, fields).
const DOUBLE_TAP_MS = 320
const NOT_DOUBLE_TAP = 'input, textarea, audio, video, [role="slider"], [data-no-double-tap]'
const ACTS = 'a, button, [role="button"]'
let lastTap: { id: string; at: number; x: number; y: number } | undefined
let touchTap = false
let swallowClick = false
let replaying = false
let waiting: { timer: ReturnType<typeof setTimeout>; el: HTMLElement } | undefined
function tapped(m: Message, e: PointerEvent) {
  touchTap = e.pointerType === 'touch'
  if (!touchTap || m.deleted || editing.value === m.id) return
  if ((e.target as HTMLElement).closest(NOT_DOUBLE_TAP)) return
  const now = e.timeStamp
  if (lastTap && lastTap.id === m.id && now - lastTap.at < DOUBLE_TAP_MS && Math.hypot(e.clientX - lastTap.x, e.clientY - lastTap.y) < 30) {
    lastTap = undefined
    // The first tap's link or button doesn't go ahead, nor this one's.
    if (waiting) clearTimeout(waiting.timer)
    waiting = undefined
    swallowClick = true
    const emoji = doubleTapReaction.value
    if (limitedTo.value && !limitedTo.value.includes(emoji)) return
    if (m.reactions?.some((r) => r.emoji === emoji && r.mine)) return
    navigator.vibrate?.(10)
    quickReact(m, emoji)
    return
  }
  lastTap = { id: m.id, at: now, x: e.clientX, y: e.clientY }
}
function onMessageClick(e: MouseEvent) {
  if (replaying) return
  if (swallowClick) {
    swallowClick = false
    e.preventDefault()
    e.stopPropagation()
    return
  }
  if (!touchTap) return
  touchTap = false
  const target = e.target as HTMLElement
  const el = target.closest<HTMLElement>(ACTS)
  if (!el || target.closest(NOT_DOUBLE_TAP)) return
  // Held back for a moment, in case it's the first of a double tap.
  e.preventDefault()
  e.stopPropagation()
  if (waiting) clearTimeout(waiting.timer)
  waiting = {
    el,
    timer: setTimeout(() => {
      waiting = undefined
      replaying = true
      try {
        el.click()
      } finally {
        replaying = false
      }
    }, DOUBLE_TAP_MS),
  }
}
async function copyText(m: Message) {
  try {
    await navigator.clipboard.writeText(m.body)
    notify({ type: 'success', title: t('messages.textCopied') })
  } catch {
    notify({ type: 'error', title: t('messages.couldntCopy') })
  }
}
function quickReact(m: Message, emoji: string) {
  used(emoji)
  noteEmoji(emoji)
  void react(m, emoji)
}

// ── Right-click a message (computer), or press and hold it (phone: in a
// drawer), like Discord: your reactions, any other emoji (the full picker,
// in the menu's place), then its actions. One menu for the whole list;
// which message is where it was opened. Holding an emoji in the drawer makes
// it your double-tap reaction.
const menuFor = ref<Message>()
const menuOpen = ref(false)
// The emoji picker in the menu's place: to react, or (Edit, in the phone
// drawer, like Discord) to choose your double-tap reaction.
const picking = ref<'react' | 'doubleTap'>('react')
watch(menuOpen, (o) => o && (picking.value = 'react'))
function pickDoubleTap(emoji: string, back: () => void) {
  void setDoubleTapReaction(emoji, { saved: t('reactions.doubleTapSet', { emoji }), failed: t('reactions.doubleTapFailed') })
  back()
}
function canOpenMenu(e: MouseEvent | PointerEvent) {
  const el = e.target as HTMLElement
  const li = el.closest<HTMLElement>('[data-message]')
  const m = li && props.messages.find((x) => x.id === li.dataset.message)
  // Links, pictures, videos, players and the message being edited keep
  // their own (the browser's menu: open in a new tab, copy, save…); so do
  // gaps between messages.
  const own = el.closest('a[href], img, video, audio, input, textarea, [contenteditable="true"], [role="slider"]')
  if (!m || m.deleted || editing.value === m.id || own) return false
  menuFor.value = m
  void loadFavourites()
}
const menuQuick = computed<ContextMenuItem[]>(() => {
  const m = menuFor.value
  if (!m) return []
  const items: ContextMenuItem[] = quickReactions.value.slice(0, 6).map((e) => ({
    label: t('reactions.reactWith', { emoji: e }),
    emoji: e,
    onSelect: () => quickReact(m, e),
  }))
  if (!limitedTo.value) items.push({ label: t('reactions.other'), icon: Smile, opensPanel: true })
  return items
})
const menuItems = computed<ContextMenuItem[]>(() => {
  const m = menuFor.value
  if (!m) return []
  const all = actions(m)
  return [
    ...all.filter((a) => a.group === 'edit'),
    ...(m.body ? [{ label: t('messages.copyText'), icon: Copy, onSelect: () => copyText(m) }] : []),
    ...all.filter((a) => a.group !== 'edit'),
  ]
})
const mayEdit = (m: Message) => m.author?.id === me.value?.user.id && !m.deleted && !!me.value?.can.edit && !tooOld(m)

// Near the bottom (within a screenful's fifth, at least 150px): new messages,
// and pictures in them that load a moment later, keep it at the bottom.
let atBottom = true
function scrolled() {
  const el = list.value
  if (el) atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < Math.max(150, el.clientHeight / 5)
}
let grows: ResizeObserver | undefined
let scrollRaf = 0
watch(list, (el) => {
  grows?.disconnect()
  if (scrollRaf) {
    cancelAnimationFrame(scrollRaf)
    scrollRaf = 0
  }
  if (!el || typeof ResizeObserver === 'undefined') return
  grows = new ResizeObserver(() => {
    if (!atBottom || scrollRaf) return
    scrollRaf = requestAnimationFrame(() => {
      scrollRaf = 0
      if (atBottom && list.value) list.value.scrollTop = list.value.scrollHeight
    })
  })
  grows.observe(el)
  watchAll()
})
// Each message (observing one twice does nothing): new ones as they come.
function watchAll() {
  const el = list.value
  if (el && grows) for (const child of el.children) grows.observe(child)
}
watch(() => props.messages.length, () => void nextTick(watchAll))
onBeforeUnmount(() => {
  grows?.disconnect()
  if (scrollRaf) cancelAnimationFrame(scrollRaf)
})
function toBottom(force = false) {
  void nextTick(() => {
    if (list.value && (force || atBottom)) list.value.scrollTop = list.value.scrollHeight
  })
}
watch(
  () => props.messages.at(-1)?.id,
  (_, old) => toBottom(!old || props.messages.at(-1)?.author?.id === me.value?.user.id),
  { immediate: true },
)
defineExpose({ toBottom })

const editing = ref<string>()
/** Whether it's too late to edit this one (their organisation sets how long). */
function tooOld(m: Message) {
  const window = me.value?.can.editWindow ?? 0
  return window > 0 && Date.now() - new Date(m.createdAt).getTime() > window * 1000
}
const draft = ref('')
// Editing: Enter saves, Shift+Enter is a new line, Escape stops.
function editKey(e: KeyboardEvent, m: Message) {
  if (e.key === 'Escape') {
    e.preventDefault()
    editing.value = undefined
  } else if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    void saveEdit(m)
  }
}
function edit(m: Message) {
  editing.value = m.id
  draft.value = m.body
}
async function saveEdit(m: Message) {
  try {
    emit('changed', await api.editMessage(m.id, draft.value))
    editing.value = undefined
  } catch (e) {
    notify({ type: 'error', title: t('messages.couldntEdit'), description: e instanceof Error ? e.message : String(e) })
  }
}

const deleting = ref<Message>()
const removing = ref<'idle' | 'loading'>('idle')
async function remove() {
  const m = deleting.value
  if (!m) return
  removing.value = 'loading'
  try {
    await api.deleteMessage(m.id)
    emit('removed', m.id)
  } catch (e) {
    notify({ type: 'error', title: t('common.couldntDelete'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    removing.value = 'idle'
    deleting.value = undefined
  }
}

// Links to a message: the chat or channel, with ?message=<id> (only people
// who can see it can open it).
async function copyLink(m: Message) {
  try {
    await navigator.clipboard.writeText(`${location.origin}${props.link}?message=${m.id}`)
    notify({ type: 'success', title: t('messages.linkCopied'), compact: true })
  } catch (e) {
    notify({ type: 'error', title: t('messages.couldntCopy'), description: e instanceof Error ? e.message : String(e) })
  }
}

// Opened from a link: scroll to that message and light it up for a moment,
// loading older messages until it's there.
const route = useRoute()
const target = computed(() => (typeof route.query.message === 'string' ? route.query.message : undefined))
const lit = ref<string>()
const glow = ref<string>()
// Lights a message up for a moment: fades in, holds, fades out.
function light(id: string) {
  glow.value = id
  lit.value = undefined
  requestAnimationFrame(() => requestAnimationFrame(() => (lit.value = id)))
  setTimeout(() => lit.value === id && (lit.value = undefined), 2000)
  setTimeout(() => glow.value === id && (glow.value = undefined), 2600)
}
// A reply's quote: to the message it replies to, lit up for a moment (if
// it's loaded; older ones aren't).
function goTo(id: string) {
  const el = document.getElementById(`message-${id}`)
  if (!el) return
  el.scrollIntoView({ block: 'center', behavior: 'smooth' })
  light(id)
}
let found: string | undefined
let tries = 0
watch(
  [target, () => props.messages.length, () => props.loadingMore],
  ([id]) => {
    if (!id || found === id || !props.messages.length || props.loadingMore) return
    if (props.messages.some((m) => m.id === id)) {
      found = id
      void nextTick(() => {
        document.getElementById(`message-${id}`)?.scrollIntoView({ block: 'center' })
        atBottom = false
        light(id)
      })
    } else if (props.hasMore && tries++ < 20) emit('older')
  },
  { immediate: true },
)

function actions(m: Message) {
  const mine = m.author?.id === me.value?.user.id
  const items = []
  // Reply: the message box quotes it.
  if (!m.deleted) items.push({ label: t('messages.reply'), icon: Reply, group: 'edit' as const, onSelect: () => emit('reply', m) })
  // Edit, if their organisation lets them; turned off once it's too late.
  if (mine && !m.deleted && me.value?.can.edit) {
    const old = tooOld(m)
    items.push({ label: t('messages.edit'), icon: Pencil, disabled: old, hint: old ? t('messages.tooOld') : undefined, group: 'edit' as const, onSelect: () => edit(m) })
  }
  if (!m.deleted) items.push({ label: t('messages.copyLink'), icon: Link2, group: 'copy' as const, onSelect: () => copyLink(m) })
  if ((mine || props.moderator) && !m.deleted) items.push({ label: t('common.delete'), icon: Trash2, danger: true, onSelect: () => (deleting.value = m) })
  return items
}

// Read receipts, under your latest message: "Read" (one-to-one) or "Seen by
// …" (groups), like iMessage and Teams. Only for people whose read receipts
// you can see (you both have them on).
const lastMine = computed(() => {
  for (let i = props.messages.length - 1; i >= 0; i--) {
    const m = props.messages[i]
    if (!m.deleted && m.author?.id === me.value?.user.id) return i
  }
  return -1
})
const readers = computed(() => {
  const m = props.messages[lastMine.value]
  if (!m || !props.reads) return []
  const at = Date.parse(m.createdAt)
  return props.reads.filter((r) => Date.parse(r.readAt) >= at)
})
const receipt = computed(() => {
  if (!props.reads?.length || lastMine.value < 0) return undefined
  const n = readers.value.length
  if (!props.group) return n ? { read: true, text: t('receipts.read') } : { read: false, text: t('receipts.sent') }
  if (!n) return { read: false, text: t('receipts.sent') }
  const all = n >= props.reads.length
  if (n > 3) return { read: all, text: t('receipts.seenByMany', { n }) }
  const names = readers.value.map((r) => {
    const u = props.members?.find((x) => x.id === r.userId)
    return u ? displayName(u).split(' ')[0] : ''
  }).filter(Boolean)
  return { read: all, text: t('receipts.seenBy', { names: names.join(', ') }, names.length) }
})

// The receipt sits by the name at the top of the group your latest message is in.
const receiptAt = computed(() => {
  let i = lastMine.value
  while (i > 0 && !startsGroup(i)) i--
  return i
})

// A new day, or more than a few minutes since: show who and when again.
function startsGroup(i: number) {
  const m = props.messages[i]
  const prev = props.messages[i - 1]
  return !prev || prev.author?.id !== m.author?.id || Date.parse(m.createdAt) - Date.parse(prev.createdAt) > 5 * 60_000
}
</script>

<template>
  <ContextMenu
    v-model:open="menuOpen"
    as-child
    :quick="menuQuick"
    :quick-label="t('reactions.add')"
    :items="menuItems"
    :can-open="canOpenMenu"
  >
  <ol ref="list" class="relative flex min-h-0 flex-1 flex-col overflow-y-auto px-2 py-4 sm:px-4" :aria-label="t('titles.messages')" @scroll="scrolled">
    <li v-if="hasMore" class="flex justify-center pb-3">
      <Button size="sm" :status="loadingMore ? 'loading' : 'idle'" @click="emit('older')">{{ t('messages.older') }}</Button>
    </li>
    <li
      v-for="(m, i) in messages"
      :id="`message-${m.id}`"
      :key="m.id"
      :data-message="m.id"
      :class="[
        // The highlight's instant on hover; only a message opened from a
        // link fades back slowly after lighting up.
        'group relative flex gap-3 rounded-lg px-2 pointer-fine:hover:bg-hover',
        // Lit up (opened from a link or a reply's quote): fades in, holds, and
        // fades out again, so it's easy to spot.
        glow === m.id && 'transition-[background-color,box-shadow] duration-500 ease-out',
        menuOpen && menuFor?.id === m.id && 'bg-hover',
        // touch-manipulation: a double tap reacts, not zooms.
        'pointer-coarse:select-none pointer-coarse:[-webkit-touch-callout:none] touch-manipulation',
        startsGroup(i) ? 'mt-3 pt-1.5 pb-1' : 'py-0.5',
        lit === m.id && 'bg-focus/15 ring-2 ring-focus ring-inset',
      ]"
      @pointerup="(e: PointerEvent) => tapped(m, e)"
      @click.capture="onMessageClick"
    >
      <div class="w-8 shrink-0">
        <PersonMenu v-if="startsGroup(i) && m.author" :user="m.author" as="div">
          <RouterLink :to="`/directory/${m.author.id}`" class="block rounded-full focus-visible:outline-2 focus-visible:outline-focus">
            <Avatar :user="avatarOf(m.author)" size="sm" decorative />
            <span class="sr-only">{{ displayName(m.author) }}</span>
          </RouterLink>
        </PersonMenu>
        <Avatar v-else-if="startsGroup(i)" :user="avatarOf(null)" size="sm" decorative />
      </div>
      <div class="flex min-w-0 flex-1 flex-col gap-1">
        <p v-if="startsGroup(i)" class="text-sm">
          <PersonMenu v-if="m.author" :user="m.author"><RouterLink :to="`/directory/${m.author.id}`" class="font-bold hover:underline focus-visible:outline-2 focus-visible:outline-focus"><EmojiText :text="displayName(m.author) ?? ''" :jumbo="false" /></RouterLink></PersonMenu>
          <span v-else class="font-bold"><EmojiText :text="displayName(m.author) ?? ''" :jumbo="false" /></span>
          <span v-if="m.author && !m.author.personal && m.author.organisationId !== me?.organisation.id" class="text-ink/65"> · {{ m.author.organisation }}</span>
          <RelativeTime :date="m.createdAt" class="ml-1.5 text-xs text-ink/65" />
          <span v-if="i === receiptAt && receipt" class="ml-1.5 inline-flex items-center gap-1 align-middle text-xs text-ink/65">
            <CheckCheck v-if="receipt.read" class="size-3.5 text-blue-fg" aria-hidden="true" />
            <Check v-else class="size-3.5" aria-hidden="true" />
            {{ receipt.text }}
          </span>
        </p>
        <p v-if="m.deleted" class="text-sm text-ink/65 italic">{{ t('messages.wasDeleted') }}</p>
        <form v-else-if="editing === m.id" class="flex gap-2" @submit.prevent="saveEdit(m)">
          <InputRichText v-model="draft" plain :label="t('messages.editLabel')" hide-label class="flex-1" @keydown="editKey($event, m)" />
          <Button size="sm" type="button" @click="editing = undefined">{{ t('common.cancel') }}</Button>
          <Button size="sm" variant="primary" type="submit">{{ t('common.save') }}</Button>
        </form>
        <template v-else>
          <!-- The message it replies to: who, and the start of it. Goes to it. -->
          <button
            v-if="m.replyTo"
            type="button"
            class="flex min-w-0 items-center gap-1.5 self-start rounded text-left text-xs text-ink/65 hover:text-ink focus-visible:outline-2 focus-visible:outline-focus"
            :aria-label="t('messages.replyingToLabel', { name: m.replyTo.authorName || t('people.deleted') })"
            @click="goTo(m.replyTo.id)"
          >
            <CornerUpLeft class="size-3.5 shrink-0" aria-hidden="true" />
            <span class="shrink-0 font-bold">{{ m.replyTo.authorName || t('people.deleted') }}</span>
            <span v-if="m.replyTo.deleted" class="truncate italic">{{ t('messages.wasDeleted') }}</span>
            <span v-else class="truncate"><EmojiText :text="m.replyTo.body || t('messages.attachment')" :jumbo="false" /></span>
          </button>
          <p v-if="m.body" class="text-sm break-words whitespace-pre-wrap"><RichText :text="m.body" :mentions="m.mentions" jumbo /><Tooltip v-if="m.editedAt" :text="t('posts.editedAt', { time: formatDateTime(m.editedAt) })"><span tabindex="0" class="ml-1 cursor-default text-xs text-ink/65" :title="t('posts.editedAt', { time: formatDateTime(m.editedAt) })">{{ t('messages.edited') }}</span></Tooltip></p>
          <LinkPreview v-if="m.body" :text="m.body" compact />
          <Attachments :items="m.attachments" :message="m" :group="group || !!m.channelId" compact />
          <!-- The first reaction grows the message's space smoothly (and the
               last shrinks it), so the messages below don't jump. -->
          <Transition
            enter-active-class="grid transition-[grid-template-rows,opacity] duration-200 ease-out motion-reduce:transition-none [&>*]:overflow-hidden"
            enter-from-class="grid-rows-[0fr] opacity-0"
            enter-to-class="grid-rows-[1fr]"
            leave-active-class="grid transition-[grid-template-rows,opacity] duration-150 ease-in motion-reduce:transition-none [&>*]:overflow-hidden"
            leave-from-class="grid-rows-[1fr]"
            leave-to-class="grid-rows-[0fr] opacity-0"
          >
            <div v-if="m.reactions?.length">
              <div class="min-h-0">
                <Reactions
                  :ref="(el) => setReactions(m.id, el)"
                  :reactions="m.reactions"
                  data-no-double-tap
                  :react="(emoji, on) => api.reactToMessage(m.id, emoji, on)"
                  class="pt-1"
                  @update:reactions="(r) => emit('changed', { ...m, reactions: r })"
                />
              </div>
            </div>
          </Transition>
        </template>
      </div>
      <!-- On a computer: a bar of actions over the message's top corner while
           it's hovered (or focused), like Discord. Phones: press and hold. -->
      <div
        v-if="!m.deleted && editing !== m.id"
        role="toolbar"
        :aria-label="t('messages.actions')"
        :class="[
          'absolute -top-4 right-3 z-10 flex items-center gap-0.5 rounded-md border border-ink/10 bg-surface-elevated p-0.5 shadow-sm',
          'invisible group-hover:visible group-focus-within:visible has-aria-expanded:visible pointer-coarse:hidden',
          // Buttons animate their own visibility: off here, so the emoji and
          // icons show and hide with the bar, not after it.
          '[&_*]:transition-none',
        ]"
      >
        <Button
          v-for="e in quickReactions.slice(0, 3)"
          :key="e"
          variant="ghost"
          size="sm"
          square
          :aria-label="t('reactions.reactWith', { emoji: e })"
          :title="t('reactions.reactWith', { emoji: e })"
          @click="quickReact(m, e)"
        >
          <Emoji :emoji="e" decorative class="size-[1.125rem]" />
        </Button>
        <ReactionPicker @pick="(e) => react(m, e)" />
        <Button variant="ghost" size="sm" square :aria-label="t('messages.reply')" :title="t('messages.reply')" @click="emit('reply', m)"><Reply /></Button>
        <Button v-if="mayEdit(m)" variant="ghost" size="sm" square :aria-label="t('messages.edit')" :title="t('messages.edit')" @click="edit(m)"><Pencil /></Button>
        <Menu v-if="actions(m).length" :items="actions(m)" :label="t('messages.more')" size="sm" />
      </div>
    </li>
  </ol>
    <!-- Under the reactions in the phone drawer, like Discord's. -->
    <template v-if="!limitedTo" #quick-hint="{ openPanel }">
      <i18n-t keypath="reactions.doubleTapLine" scope="global" tag="span" class="inline-flex items-center gap-1.5">
        <template #emoji><Emoji :emoji="doubleTapReaction" decorative class="size-5" /><span class="sr-only">{{ doubleTapReaction }}</span></template>
      </i18n-t>
      <Button variant="ghost" size="sm" class="px-1.5 text-sm text-accent-fg" :aria-label="t('reactions.doubleTapEditLabel')" @click="(picking = 'doubleTap'), openPanel()">{{ t('reactions.doubleTapEdit') }}</Button>
    </template>
    <template #panel="{ close, back, drawer }">
      <EmojiPicker v-if="picking === 'doubleTap'" :recent="frequentEmoji" nav="bottom" class="h-auto min-h-0 w-full max-w-none flex-1" @pick="(e) => pickDoubleTap(e, back)" />
      <!-- In the phone drawer: the screen's width, tabs at the bottom, no keyboard straight away. -->
      <EmojiPicker v-else-if="drawer" :recent="frequentEmoji" nav="bottom" class="h-auto min-h-0 w-full max-w-none flex-1" @pick="(e) => (menuFor && quickReact(menuFor, e), close())" />
      <EmojiPicker v-else autofocus gutter="md" :recent="frequentEmoji" @pick="(e) => (menuFor && quickReact(menuFor, e), close())" />
    </template>
  </ContextMenu>
  <ConfirmDialog
    :open="!!deleting"
    :title="t('messages.deleteTitle')"
    :description="t('messages.deleteDescription')"
    :confirm-label="t('common.delete')"
    danger
    :status="removing"
    @confirm="remove"
    @update:open="(o: boolean) => !o && (deleting = undefined)"
  />
</template>
