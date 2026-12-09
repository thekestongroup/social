<script setup lang="ts">
// Write something and attach pictures, GIFs, voice messages or videos. Files
// upload as soon as they're picked, so sending is quick. Used for messages
// (chats and channels) and posts.
import { ImagePlus, SendHorizontal, Video, X } from '@lucide/vue'
import { ActionList, Avatar, Button, Card, InputTextArea, Progress, Spinner, useNotifications, type ActionListItem } from '@thekestongroup/ui'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { api, type Attachment, type Gif, type User } from '../lib/api'
import { displayName } from '../lib/nicknames'
import { caretOffset } from '../lib/caret'
import { useKeyboard } from '../lib/keyboard'
import { mentionAt } from '../lib/richtext'
import { videoInfo } from '../lib/videoInfo'
import { uploadVideo } from '../lib/upload'
import { avatarOf, me } from '../lib/session'
import GifPicker from './GifPicker.vue'
import VoiceRecorder from './VoiceRecorder.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

type Kind = 'image' | 'gif' | 'voice' | 'video'

const props = withDefaults(
  defineProps<{
    /** What can be attached. */
    allow?: Kind[]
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

async function add(kind: 'image' | 'voice' | 'video', file: Blob, name: string, duration?: number) {
  const p: Pending = { key: next++, kind, name, preview: kind === 'image' ? URL.createObjectURL(file) : undefined }
  pending.value.push(p)
  const item = pending.value[pending.value.length - 1]
  try {
    const info = kind === 'video' ? await videoInfo(file) : { duration }
    // Videos go in parts (big ones, slow connections); the rest in one go.
    const up =
      kind === 'video' && file instanceof File
        ? await uploadVideo(file, info, (sent, total) => (item.progress = sent / total))
        : await api.upload(kind, file, info)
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
function backToWriting() {
  const box = form.value?.querySelector('textarea')
  if (!form.value || !box) return
  box.focus()
  const el = form.value
  const redirect = (e: FocusEvent) => {
    if (e.target !== box) box.focus()
    stop()
  }
  const stop = () => el.removeEventListener('focusin', redirect)
  el.addEventListener('focusin', redirect)
  setTimeout(stop, 1000)
}

// "… is typing": tell the others now and then while writing.
let lastTyping = 0
function input(value: string) {
  if (!props.typing || !value.trim() || Date.now() - lastTyping < 3000) return
  lastTyping = Date.now()
  props.typing()
}

function recorded(blob: Blob, seconds: number) {
  void add('voice', blob, t('attachments.voice'), seconds)
}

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

// ── @mentions: people to pick as you type @… ───────────────────────────
// Only people you may mention (with a username). Tab or Enter picks the
// first; ↓ goes into the list; Escape closes it. On a computer they pop up
// at the caret; on a phone they're a row just above the keyboard, like its
// own suggestions (tapping one keeps the keyboard up).
const suggestions = ref<User[]>([])
const { phone, inset } = useKeyboard()
const boxWrap = ref<HTMLElement>()
// Where the list goes (computer): by the @, above it, or below it if
// there's no room above.
const place = ref<{ top: number; left: number; above: boolean }>({ top: 0, left: 0, above: true })
function placeSuggestions() {
  const box = boxWrap.value?.querySelector('textarea')
  if (!box || !boxWrap.value || !mention) return
  const wrap = boxWrap.value.getBoundingClientRect()
  const area = box.getBoundingClientRect()
  const c = caretOffset(box, mention.start)
  const top = area.top - wrap.top + c.top
  const left = Math.max(0, Math.min(area.left - wrap.left + c.left, wrap.width - 256))
  const above = area.top + c.top > 280
  place.value = { top: above ? top - 4 : top + c.height + 4, left, above }
}
let mention: { start: number; query: string } | undefined
let searchTimer: ReturnType<typeof setTimeout> | undefined
let searchSeq = 0
function findMention() {
  const box = form.value?.querySelector('textarea')
  mention = box ? mentionAt(body.value, box.selectionStart ?? body.value.length) : undefined
  clearTimeout(searchTimer)
  if (!mention || !mention.query) {
    suggestions.value = []
    return
  }
  const query = mention.query
  const seq = ++searchSeq
  searchTimer = setTimeout(async () => {
    try {
      const people = await api.people(query, { mentionable: true })
      if (seq !== searchSeq) return
      suggestions.value = people.filter((p) => p.id !== me.value?.user.id).slice(0, phone.value ? 10 : 6)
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
  const box = form.value?.querySelector('textarea')
  if (!u?.handle || !mention || !box) return
  const insert = `@${u.handle} `
  const end = mention.start + 1 + mention.query.length
  const pos = mention.start + insert.length
  body.value = body.value.slice(0, mention.start) + insert + body.value.slice(end)
  suggestions.value = []
  mention = undefined
  requestAnimationFrame(() => {
    box.focus()
    box.setSelectionRange(pos, pos)
  })
}

function keydown(e: KeyboardEvent) {
  if (suggestions.value.length && !e.isComposing) {
    if (e.key === 'Escape') {
      e.preventDefault()
      suggestions.value = []
      return
    }
    if (e.key === 'Tab' || (e.key === 'Enter' && !e.shiftKey)) {
      e.preventDefault()
      pickMention(suggestionItems.value[0])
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
    <InputTextArea
      v-model="body"
      :label="label"
      hide-label
      :placeholder="placeholder"
      :max-length="maxLength"
      @keydown="keydown"
      @update:model-value="input"
      @input="findMention"
      @click="findMention"
    />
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
      <GifPicker v-if="gifs" @pick="addGif" />
      <VoiceRecorder v-if="allow.includes('voice')" @recorded="recorded" />
      <div class="ml-auto flex items-center gap-2">
        <slot name="actions" />
        <Button type="submit" variant="primary" size="sm" :disabled="!canSend" :status="sending ? 'loading' : 'idle'">
          <SendHorizontal v-if="enterSends" class="size-4" aria-hidden="true" />
          {{ submitLabel ?? t('composer.send') }}
        </Button>
      </div>
    </div>
    <div v-if="suggestions.length && phone" class="h-11 shrink-0" aria-hidden="true" />
  </form>
</template>
