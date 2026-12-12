<script setup lang="ts">
// Write something and attach pictures, GIFs, voice messages or videos. Files
// upload as soon as they're picked, so sending is quick. Used for messages
// (chats and channels) and posts.
import { ImagePlus, Keyboard, SendHorizontal, Smile, Trash2, Video, X } from '@lucide/vue'
import { ActionList, AudioPlayer, Avatar, Button, Card, Drawer, Emoji, emojiNamed, emojiSkin, InputRichText, loadEmoji, Progress, searchEmoji, Spinner, useNotifications, type ActionListItem, type EmojiInfo } from '@thekestongroup/ui'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api, type Attachment, type Gif, type User } from '../lib/api'
import { displayName, nicknames } from '../lib/nicknames'
import { useKeyboard } from '../lib/keyboard'
import { mentionAt } from '../lib/richtext'
import { videoInfo } from '../lib/videoInfo'
import { uploadVideo } from '../lib/upload'
import { avatarOf, me } from '../lib/session'
import ExpressionPicker from './ExpressionPicker.vue'
import ExpressionTabs from './ExpressionTabs.vue'
import { noteEmoji } from '../lib/emoji'
import VoiceRecorder from './VoiceRecorder.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

type Kind = 'image' | 'gif' | 'voice' | 'video'

const props = withDefaults(
  defineProps<{
    /** What can be attached. */
    allow?: Kind[]
    /** People to suggest first for @mentions (a server's members). */
    members?: User[]
    label: string
    placeholder?: string
    submitLabel?: string
    maxLength?: number
    /** Enter sends (Shift+Enter for a new line), as in chats. */
    enterSends?: boolean
    /** Send with nothing written (e.g. a video's text is optional). */
    requireBody?: boolean
    send: (body: string, attachments: Attachment[]) => Promise<void>
    /** Called (at most every few seconds) while something's being written: "… is typing". */
    typing?: () => void
    /**
     * Keeps what's written on this device until it's sent (e.g. "chat:<id>"),
     * so leaving, reloading or signing in again doesn't lose it.
     */
    draftKey?: string
  }>(),
  { allow: () => ['image', 'gif', 'voice'], maxLength: 4000, placeholder: '' },
)

interface Pending {
  key: number
  kind: Kind
  preview?: string
  name: string
  uploaded?: Attachment
  error?: string
  /** How much of a video has gone, 0 to 1. */
  progress?: number
}

const { notify } = useNotifications()
// The draft, kept per account (in localStorage) so it outlives the page.
const draftStore = computed(() => (props.draftKey && me.value ? `keston-social-draft:${me.value.user.id}:${props.draftKey}` : undefined))
const body = ref('')
watch(
  draftStore,
  (key) => {
    if (key && !body.value) body.value = localStorage.getItem(key) ?? ''
  },
  { immediate: true },
)
watch(body, (v) => {
  const key = draftStore.value
  if (!key) return
  try {
    if (v.trim()) localStorage.setItem(key, v)
    else localStorage.removeItem(key)
  } catch {
    // Storage full or off: the draft just isn't kept.
  }
})
const pending = ref<Pending[]>([])
const sending = ref(false)
let next = 0

const uploading = computed(() => pending.value.some((p) => !p.uploaded && !p.error))
const canSend = computed(
  () => !sending.value && !uploading.value && (props.requireBody ? !!body.value.trim() : !!body.value.trim() || pending.value.some((p) => p.uploaded)),
)
const gifs = computed(() => props.allow.includes('gif') && me.value?.can.gifs)

async function add(kind: 'image' | 'voice' | 'video', file: Blob, name: string, duration?: number, trim?: [number, number]) {
  const p: Pending = { key: next++, kind, name, preview: kind === 'image' ? URL.createObjectURL(file) : undefined }
  pending.value.push(p)
  const item = pending.value[pending.value.length - 1]
  try {
    const info = kind === 'video' ? await videoInfo(file) : { duration }
    // Videos go in parts (big ones, slow connections); the rest in one go.
    const up =
      kind === 'video' && file instanceof File
        ? await uploadVideo(file, info, (sent, total) => (item.progress = sent / total))
        : await api.upload(kind, file, { ...info, trim })
    item.uploaded = { kind, mediaId: up.id, url: up.url, contentType: up.contentType, duration: info.duration, width: up.width || undefined, height: up.height || undefined }
  } catch (e) {
    item.error = e instanceof Error ? e.message : String(e)
  }
}

const fileInput = ref<HTMLInputElement>()
const videoInput = ref<HTMLInputElement>()
function picked(e: Event, kind: 'image' | 'video') {
  const input = e.target as HTMLInputElement
  for (const f of Array.from(input.files ?? [])) {
    if (pending.value.length >= 10) break
    void add(kind, f, f.name)
  }
  input.value = ''
}

function addGif(g: Gif) {
  pending.value.push({ key: next++, kind: 'gif', name: g.title || t('attachments.gif'), preview: g.preview, uploaded: { kind: 'gif', ...g } })
  backToWriting()
}

// After picking a GIF, back to the message box, so Enter sends. The picker
// hands focus back to its button as it closes (Enter there would open it
// again), so for a moment focus landing anywhere else comes here instead.
const form = ref<HTMLFormElement>()
// The message box: plain text with emoji drawn as Twemoji (InputRichText
// plain). Its caret and changes are offsets into the text.
const box = ref<InstanceType<typeof InputRichText>>()
const caret = () => box.value?.selection() ?? { start: body.value.length, end: body.value.length }
/** Replaces part of the text (keeps undo and the caret, after it). */
function replace(start: number, end: number, text: string) {
  if (box.value) box.value.replace(start, end, text)
  else body.value = body.value.slice(0, start) + text + body.value.slice(end)
}
function backToWriting() {
  const editable = box.value?.element()
  if (!form.value || !editable) return
  box.value?.focus()
  const el = form.value
  const redirect = (e: FocusEvent) => {
    if (!editable.contains(e.target as Node)) box.value?.focus()
    stop()
  }
  const stop = () => el.removeEventListener('focusin', redirect)
  el.addEventListener('focusin', redirect)
  setTimeout(stop, 1000)
}

// "… is typing": tell the others now and then while writing. After each
// change, look for :name: emoji and @mentions at the caret (once the
// editor's done with the change).
let lastTyping = 0
function input(value: string) {
  queueMicrotask(() => {
    findMention()
    void findEmoji()
  })
  if (!props.typing || !value.trim() || Date.now() - lastTyping < 3000) return
  lastTyping = Date.now()
  props.typing()
}

// A new recording: played back and trimmed here, then sent.
const review = ref<{ blob: Blob; url: string; seconds: number; trim: [number, number]; waveform?: number[] }>()
function recorded(blob: Blob, seconds: number) {
  dropReview()
  const r = { blob, url: URL.createObjectURL(blob), seconds, trim: [0, seconds] as [number, number], waveform: undefined as number[] | undefined }
  review.value = r
  void levels(blob).then((w) => review.value?.url === r.url && (review.value.waveform = w))
}
function dropReview() {
  if (review.value) URL.revokeObjectURL(review.value.url)
  review.value = undefined
}
// Its waveform, worked out here (the server makes the sent one's).
async function levels(blob: Blob, bars = 48): Promise<number[] | undefined> {
  try {
    const ctx = new AudioContext()
    const audio = await ctx.decodeAudioData(await blob.arrayBuffer())
    void ctx.close()
    const data = audio.getChannelData(0)
    const size = Math.max(1, Math.floor(data.length / bars))
    const out = Array.from({ length: bars }, (_, i) => {
      let sum = 0
      for (let j = i * size; j < Math.min((i + 1) * size, data.length); j++) sum += data[j]! * data[j]!
      return Math.sqrt(sum / size)
    })
    const top = Math.max(...out, 0.001)
    return out.map((v) => v / top)
  } catch {
    return undefined
  }
}
// Send: only the trimmed part (cut by the server), along with anything else
// in the box.
const sendingVoice = ref(false)
async function sendVoice() {
  const r = review.value
  if (!r || sendingVoice.value) return
  sendingVoice.value = true
  const [from, to] = r.trim
  const trimmed = from > 0.05 || to < r.seconds - 0.05
  try {
    await add('voice', r.blob, t('attachments.voice'), trimmed ? to - from : r.seconds, trimmed ? [from, to] : undefined)
    dropReview()
    if (pending.value.some((p) => p.error)) return
    await nextTick()
    await submit()
  } finally {
    sendingVoice.value = false
  }
}
onBeforeUnmount(dropReview)

function remove(p: Pending) {
  if (p.preview?.startsWith('blob:')) URL.revokeObjectURL(p.preview)
  pending.value = pending.value.filter((x) => x.key !== p.key)
}

async function submit() {
  if (!canSend.value) return
  sending.value = true
  try {
    await props.send(
      body.value.trim(),
      pending.value.flatMap((p) => (p.uploaded ? [p.uploaded] : [])),
    )
    body.value = ''
    lastTyping = 0
    pending.value.forEach((p) => p.preview?.startsWith('blob:') && URL.revokeObjectURL(p.preview))
    pending.value = []
  } catch (e) {
    notify({ type: 'error', title: t('composer.couldntSend'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    sending.value = false
  }
}

// ── Emoji: from the picker, at the caret ───────────────────────────────
function insertEmoji(e: string) {
  const { start, end } = caret()
  replace(start, end, e)
}

// ── On a phone: emoji, GIFs and stickers in a Drawer where the keyboard
// was (not modal: the message box above still works); the smiley swaps to a
// keyboard to go back. Its handle makes it the full height of the screen.
const panel = ref(false)
const tall = ref(false)

function togglePanel() {
  if (panel.value) {
    panel.value = false
    box.value?.focus()
    return
  }
  box.value?.blur()
  panel.value = true
}
// Typing again (tapping the box) brings the keyboard back instead.
function boxFocused() {
  panel.value = false
}
// The panel's delete key: takes off the last character (a whole emoji) before the caret.
function backspace() {
  const { start, end } = caret()
  if (end > start) return replace(start, end, '')
  const last = [...new Intl.Segmenter().segment(body.value.slice(0, start))].at(-1)
  if (last) replace(start - last.segment.length, start, '')
}
function panelGif(g: Gif) {
  panel.value = false
  addGif(g)
}

// ── :name: emoji, like Discord: suggestions after ":jo", and a finished
// ":joy:" turns into 😂 ──────────────────────────────────────────────────
const skinned = (e: EmojiInfo) => (emojiSkin.value && e.skins ? (e.skins[emojiSkin.value - 1] ?? e.emoji) : e.emoji)
const emojiMatches = ref<EmojiInfo[]>([])
let colon: { start: number; query: string } | undefined
let emojiList: EmojiInfo[] | undefined
async function findEmoji() {
  emojiList ??= await loadEmoji()
  const cursor = caret().start
  const before = body.value.slice(0, cursor)
  // A finished name: swap it for the emoji.
  const done = /(^|\s):([a-z0-9_+-]{2,}):$/i.exec(before)
  const named = done && emojiNamed(done[2]!)
  if (done && named) {
    const start = cursor - done[2]!.length - 2
    const e = skinned(named)
    replace(start, cursor, e)
    noteEmoji(e)
    emojiMatches.value = []
    return
  }
  const m = /(^|\s):([a-z0-9_+-]{2,30})$/i.exec(before)
  colon = m ? { start: cursor - m[2]!.length - 1, query: m[2]! } : undefined
  emojiMatches.value = colon ? searchEmoji(emojiList, colon.query, phone.value ? 12 : 8) : []
  if (emojiMatches.value.length && colon) placeAt(colon.start)
}
const emojiItems = computed<ActionListItem[]>(() => emojiMatches.value.map((e) => ({ key: e.emoji, label: `:${e.names[0]}:` })))
function pickEmoji(item: ActionListItem | undefined) {
  const e = emojiMatches.value.find((x) => x.emoji === item?.key)
  if (!e || !colon) return
  const insert = skinned(e)
  const end = colon.start + 1 + colon.query.length
  replace(colon.start, end, insert)
  noteEmoji(insert)
  emojiMatches.value = []
  colon = undefined
  box.value?.focus()
}

// ── @mentions: people to pick as you type @… ───────────────────────────
// Only people you may mention (with a username). Tab or Enter picks the
// first; ↓ goes into the list; Escape closes it. On a computer they pop up
// at the caret; on a phone they're a row just above the keyboard, like its
// own suggestions (tapping one keeps the keyboard up).
const suggestions = ref<User[]>([])
const { phone, inset } = useKeyboard()

// On a page that scrolls (a post and its replies, under the box), what's
// fixed along the bottom of the screen (the emoji panel, the suggestions
// bar) would cover the end of the page: room is added below it, so all of
// it can still be scrolled into view. Pages that fill the screen (chats)
// make room themselves.
const route = useRoute()
const covering = computed(() => {
  if (!phone.value || route.meta.fill) return 0
  if (panel.value) return Math.min(window.innerHeight * 0.5, 26 * 16)
  return suggestions.value.length || emojiMatches.value.length ? 44 : 0
})
watch(covering, (px) => (document.body.style.paddingBottom = px ? `${px}px` : ''), { immediate: true })
onBeforeUnmount(() => (document.body.style.paddingBottom = ''))
const boxWrap = ref<HTMLElement>()
// Where the list goes (computer): by the @, above it, or below it if
// there's no room above.
const place = ref<{ top: number; left: number; above: boolean }>({ top: 0, left: 0, above: true })
function placeSuggestions() {
  if (mention) placeAt(mention.start)
}
function placeAt(at: number) {
  const c = box.value?.caretRect(at)
  if (!c || !boxWrap.value) return
  const wrap = boxWrap.value.getBoundingClientRect()
  const top = c.top - wrap.top
  const left = Math.max(0, Math.min(c.left - wrap.left, wrap.width - 256))
  const above = c.top > 280
  place.value = { top: above ? top - 4 : top + c.height + 4, left, above }
}
let mention: { start: number; query: string } | undefined
let searchTimer: ReturnType<typeof setTimeout> | undefined
let searchSeq = 0
function findMention() {
  mention = box.value ? mentionAt(body.value, caret().start) : undefined
  clearTimeout(searchTimer)
  if (!mention || !mention.query) {
    suggestions.value = []
    return
  }
  const query = mention.query
  const seq = ++searchSeq
  searchTimer = setTimeout(async () => {
    try {
      // A server's own members first (by name, username or email), then
      // anyone else you may mention.
      const q = query.toLowerCase()
      const near = (props.members ?? []).filter(
        (u) =>
          !!u.handle &&
          (u.handle.startsWith(q) ||
            (u.name ?? '').toLowerCase().includes(q) ||
            u.email?.toLowerCase() === q ||
            (nicknames.value[u.id] ?? '').toLowerCase().includes(q)),
      )
      const people = await api.people(query, { mentionable: true })
      if (seq !== searchSeq) return
      const all = [...near, ...people.filter((p) => !near.some((n) => n.id === p.id))]
      suggestions.value = all.filter((p) => p.id !== me.value?.user.id).slice(0, phone.value ? 10 : 6)
      if (suggestions.value.length) placeSuggestions()
    } catch {
      suggestions.value = []
    }
  }, 150)
}
const suggestionItems = computed<ActionListItem[]>(() =>
  suggestions.value.map((u) => ({ key: u.id, label: displayName(u), description: `@${u.handle}` })),
)
function pickMention(item: ActionListItem | undefined) {
  const u = suggestions.value.find((p) => p.id === item?.key)
  if (!u?.handle || !mention) return
  const insert = `@${u.handle} `
  const end = mention.start + 1 + mention.query.length
  replace(mention.start, end, insert)
  suggestions.value = []
  mention = undefined
  box.value?.focus()
}

function keydown(e: KeyboardEvent) {
  const open = suggestions.value.length || emojiMatches.value.length
  if (open && !e.isComposing) {
    if (e.key === 'Escape') {
      e.preventDefault()
      suggestions.value = []
      emojiMatches.value = []
      return
    }
    if (e.key === 'Tab' || (e.key === 'Enter' && !e.shiftKey)) {
      e.preventDefault()
      if (emojiMatches.value.length) pickEmoji(emojiItems.value[0])
      else pickMention(suggestionItems.value[0])
      return
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      form.value?.querySelector<HTMLElement>('[data-mentions] button, [data-mentions] a')?.focus()
      return
    }
  }
  if (props.enterSends && e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    void submit()
  }
}

onBeforeUnmount(() => pending.value.forEach((p) => p.preview?.startsWith('blob:') && URL.revokeObjectURL(p.preview)))

const seconds = (s?: number) => (s ? `${Math.floor(s / 60)}:${String(Math.round(s % 60)).padStart(2, '0')}` : '')
</script>

<template>
  <form ref="form" class="flex flex-col gap-2" @submit.prevent="submit">
    <!-- A new voice message: play it back, trim it, then send it (or delete it). -->
    <div v-if="review" class="flex flex-col gap-1.5" role="group" :aria-label="t('voice.review')">
      <div class="flex items-center gap-2">
        <AudioPlayer
          :src="review.url"
          :label="t('voice.review')"
          :duration="review.seconds"
          :waveform="review.waveform"
          v-model:trim="review.trim"
          class="min-w-0 flex-1"
        />
        <Button variant="ghost" size="sm" square type="button" :aria-label="t('voice.discard')" :title="t('voice.discard')" @click="dropReview"><Trash2 /></Button>
        <Button variant="primary" size="sm" type="button" :status="sendingVoice ? 'loading' : 'idle'" @click="sendVoice">
          <SendHorizontal class="size-4" aria-hidden="true" />
          {{ t('composer.send') }}
        </Button>
      </div>
      <p class="text-xs text-ink/65">{{ t('voice.trimHint') }}</p>
    </div>
    <ul v-if="pending.length" class="flex flex-wrap gap-2" :aria-label="t('composer.attached')">
      <template v-for="p in pending" :key="p.key">
      <!-- A GIF: just the GIF, with × to take it off before sending. -->
      <li v-if="p.kind === 'gif'" class="relative">
        <img
          :src="p.preview"
          :alt="p.name"
          :width="p.uploaded?.width || undefined"
          :height="p.uploaded?.height || undefined"
          class="h-28 w-auto max-w-full rounded-lg"
        />
        <Button
          variant="ghost"
          size="sm"
          square
          type="button"
          class="absolute top-1 right-1 bg-black/60 text-white hover:bg-black/80"
          :aria-label="t('composer.remove', { name: p.name })"
          @click="remove(p)"
        >
          <X class="size-3.5" aria-hidden="true" />
        </Button>
      </li>
      <li v-else class="relative flex items-center gap-2 rounded-lg border border-ink/10 bg-surface-muted p-1.5 pr-8 text-sm">
        <img v-if="p.preview" :src="p.preview" alt="" class="size-12 rounded object-cover" />
        <span class="max-w-40 truncate">
          {{ p.kind === 'voice' ? t('composer.voice', { time: seconds(p.uploaded?.duration) }) : p.name }}
        </span>
        <Progress
          v-if="!p.uploaded && !p.error && p.progress !== undefined"
          :value="Math.round(p.progress * 100)"
          :max="100"
          :label="t('upload.uploading')"
          class="w-16"
        />
        <Spinner v-else-if="!p.uploaded && !p.error" :label="t('upload.uploading')" />
        <span v-if="p.error" class="text-xs text-red-fg" role="alert">{{ p.error }}</span>
        <Button variant="ghost" size="sm" square type="button" class="absolute top-1 right-1" :aria-label="t('composer.remove', { name: p.name })" @click="remove(p)">
          <X class="size-3.5" aria-hidden="true" />
        </Button>
      </li>
      </template>
    </ul>
    <slot name="above" />
    <div ref="boxWrap" class="relative">
    <InputRichText
      ref="box"
      v-model="body"
      plain
      :label="label"
      hide-label
      :placeholder="placeholder"
      :max-length="maxLength"
      @keydown="keydown"
      @update:model-value="input"
      @click="findMention"
      @focus="boxFocused"
    />
    <!-- :name: emoji (computer), at the colon. -->
    <Card
      v-if="emojiMatches.length && !phone"
      data-mentions
      padding="none"
      class="absolute z-30 w-64 shadow-lg"
      :class="place.above && '-translate-y-full'"
      :style="{ top: `${place.top}px`, left: `${place.left}px` }"
      @mousedown.prevent
    >
      <ActionList :items="emojiItems" :label="t('composer.emojiSuggestions')" :chevron="false" @select="pickEmoji">
        <template #leading="{ item }"><Emoji :emoji="String(item.key)" decorative class="size-5" /></template>
      </ActionList>
    </Card>
    <!-- Computer: at the @. -->
    <Card
      v-if="suggestions.length && !phone"
      data-mentions
      padding="none"
      class="absolute z-30 w-64 shadow-lg"
      :class="place.above && '-translate-y-full'"
      :style="{ top: `${place.top}px`, left: `${place.left}px` }"
      @mousedown.prevent
    >
      <ActionList :items="suggestionItems" :label="t('composer.mentionSuggestions')" :chevron="false" @select="pickMention">
        <template #leading="{ item }">
          <Avatar :user="avatarOf(suggestions.find((u) => u.id === item.key))" size="sm" decorative />
        </template>
      </ActionList>
    </Card>
    </div>
    <!-- Phone: a row just above the keyboard (with room for it at the end,
         so it doesn't cover the buttons). -->
    <Teleport to="body">
      <div
        v-if="emojiMatches.length && phone"
        data-mentions
        role="listbox"
        :aria-label="t('composer.emojiSuggestions')"
        class="fixed inset-x-0 z-50 flex gap-1 overflow-x-auto border-t border-ink/10 bg-surface px-2 py-1.5"
        :style="{ bottom: `${inset}px` }"
        @pointerdown.prevent
      >
        <Button v-for="item in emojiItems" :key="item.key" variant="ghost" size="sm" square role="option" class="shrink-0" :aria-label="item.label" @click="pickEmoji(item)">
          <Emoji :emoji="String(item.key)" decorative class="size-6" />
        </Button>
      </div>
      <div
        v-if="suggestions.length && phone"
        data-mentions
        role="listbox"
        :aria-label="t('composer.mentionSuggestions')"
        class="fixed inset-x-0 z-50 flex gap-1 overflow-x-auto border-t border-ink/10 bg-surface px-2 py-1.5"
        :style="{ bottom: `${inset}px` }"
        @pointerdown.prevent
      >
        <Button
          v-for="item in suggestionItems"
          :key="item.key"
          variant="ghost"
          size="sm"
          role="option"
          class="shrink-0"
          @click="pickMention(item)"
        >
          <template #leading><Avatar :user="avatarOf(suggestions.find((u) => u.id === item.key))" size="xs" decorative /></template>
          {{ item.description }}
        </Button>
      </div>
    </Teleport>
    <div class="flex flex-wrap items-center gap-1">
      <template v-if="allow.includes('image')">
        <input ref="fileInput" type="file" accept="image/jpeg,image/png,image/gif,image/webp" multiple class="hidden" @change="picked($event, 'image')" />
        <Button variant="ghost" size="sm" square type="button" :aria-label="t('composer.addPictures')" @click="fileInput?.click()">
          <ImagePlus class="size-4" aria-hidden="true" />
        </Button>
      </template>
      <template v-if="allow.includes('video')">
        <input ref="videoInput" type="file" accept="video/mp4,video/webm,video/quicktime" class="hidden" @change="picked($event, 'video')" />
        <Button variant="ghost" size="sm" square type="button" :aria-label="t('composer.addVideo')" @click="videoInput?.click()">
          <Video class="size-4" aria-hidden="true" />
        </Button>
      </template>
      <Button
        v-if="phone"
        variant="ghost"
        size="sm"
        square
        type="button"
        :aria-label="panel ? t('expressions.keyboard') : t('expressions.open')"
        :aria-expanded="panel"
        @click="togglePanel"
      >
        <Keyboard v-if="panel" /><Smile v-else />
      </Button>
      <template v-else>
        <template v-if="gifs">
          <ExpressionPicker start="gifs" gifs @gif="addGif" @emoji="insertEmoji" />
          <ExpressionPicker start="stickers" gifs @gif="addGif" @emoji="insertEmoji" />
        </template>
        <ExpressionPicker start="emoji" :gifs="!!gifs" @gif="addGif" @emoji="insertEmoji" />
      </template>
      <VoiceRecorder v-if="allow.includes('voice') && !review" @recorded="recorded" />
      <div class="ml-auto flex items-center gap-2">
        <slot name="actions" />
        <Button type="submit" variant="primary" size="sm" :disabled="!canSend" :status="sending ? 'loading' : 'idle'">
          <SendHorizontal v-if="enterSends" class="size-4" aria-hidden="true" />
          {{ submitLabel ?? t('composer.send') }}
        </Button>
      </div>
    </div>
    <div v-if="(suggestions.length || emojiMatches.length) && phone" class="h-11 shrink-0" aria-hidden="true" />
    <!-- Phone: where the keyboard was. A space as tall as the drawer's lower
         height keeps the box above it; dragging its handle up makes it the
         full height of the screen. -->
    <template v-if="phone">
      <div v-if="panel" class="h-[min(50dvh,26rem)] shrink-0" aria-hidden="true" />
      <Drawer v-model:open="panel" v-model:expanded="tall" :title="t('expressions.label')" :modal="false" :ui="{ body: 'px-0' }">
        <ExpressionTabs :start="'emoji'" :gifs="!!gifs" phone class="min-h-0 flex-1" @emoji="insertEmoji" @gif="panelGif" @backspace="backspace" />
      </Drawer>
    </template>
  </form>
</template>
