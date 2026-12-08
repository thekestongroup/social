<script setup lang="ts">
// Write something and attach pictures, GIFs, voice messages or videos. Files
// upload as soon as they're picked, so sending is quick. Used for messages
// (chats and channels) and posts.
import { ImagePlus, SendHorizontal, Video, X } from '@lucide/vue'
import { Button, InputTextArea, Spinner, useNotifications } from '@thekestongroup/ui'
import { computed, onBeforeUnmount, ref } from 'vue'
import { api, type Attachment, type Gif } from '../lib/api'
import { me } from '../lib/session'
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
}

const { notify } = useNotifications()
const body = ref('')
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
    const up = await api.upload(kind, file, duration)
    item.uploaded = { kind, mediaId: up.id, url: up.url, contentType: up.contentType, duration }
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
    pending.value.forEach((p) => p.preview?.startsWith('blob:') && URL.revokeObjectURL(p.preview))
    pending.value = []
  } catch (e) {
    notify({ type: 'error', title: t('composer.couldntSend'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    sending.value = false
  }
}

function keydown(e: KeyboardEvent) {
  if (props.enterSends && e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
    e.preventDefault()
    void submit()
  }
}

onBeforeUnmount(() => pending.value.forEach((p) => p.preview?.startsWith('blob:') && URL.revokeObjectURL(p.preview)))

const seconds = (s?: number) => (s ? `${Math.floor(s / 60)}:${String(Math.round(s % 60)).padStart(2, '0')}` : '')
</script>

<template>
  <form class="flex flex-col gap-2" @submit.prevent="submit">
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
        <Spinner v-if="!p.uploaded && !p.error" :label="t('upload.uploading')" />
        <span v-if="p.error" class="text-xs text-red-fg" role="alert">{{ p.error }}</span>
        <Button variant="ghost" size="sm" square type="button" class="absolute top-1 right-1" :aria-label="t('composer.remove', { name: p.name })" @click="remove(p)">
          <X class="size-3.5" aria-hidden="true" />
        </Button>
      </li>
      </template>
    </ul>
    <slot name="above" />
    <InputTextArea
      v-model="body"
      :label="label"
      hide-label
      :placeholder="placeholder"
      :max-length="maxLength"
      @keydown="keydown"
    />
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
  </form>
</template>
