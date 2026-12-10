<script setup lang="ts">
// What's attached to a message or post: pictures, GIFs, voice messages and
// videos. Each keeps its own shape and space before it loads; on a slow
// connection (or if you've said so in Settings) pictures and videos wait
// until you tap them. Until a picture's loaded, a very blurry version of it
// shows (Keston UI's Picture), which fades away as it arrives.
import { ImageIcon, Play } from '@lucide/vue'
import { Button, Picture } from '@thekestongroup/ui'
import { computed, reactive } from 'vue'
import type { Attachment, Message } from '../lib/api'
import { loadMedia } from '../lib/dataSaver'
import { gifOf } from '../lib/gifs'
import GifStar from './GifStar.vue'
import VideoPlayer from './VideoPlayer.vue'
import VoiceMessage from './VoiceMessage.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{
  items: Attachment[]
  compact?: boolean
  /** In a chat or channel: the message (voice messages remember what you've heard). */
  message?: Message
  group?: boolean
}>()
const pictures = computed(() => props.items.filter((a) => a.kind === 'image' || a.kind === 'gif'))
const media = computed(() => props.items.filter((a) => a.kind === 'voice' || a.kind === 'video'))

// Tapped to load (when they don't load by themselves).
const shown = reactive(new Set<Attachment>())
const showing = (a: Attachment) => loadMedia.value || shown.has(a)
const ratio = (a: Attachment) => (a.width && a.height ? `${a.width} / ${a.height}` : undefined)

// Pictures come at the size they're shown, like Discord does: the server
// makes smaller copies (WebP) of the original, which opens when tapped.
const widths = [320, 640, 1280, 1920, 2560]
const resizable = (a: Attachment) => a.kind === 'image' && !!a.mediaId && !!a.url && a.contentType !== 'image/gif'
const sized = (a: Attachment, w: number) => `${a.url}&w=${w}`
function srcset(a: Attachment) {
  if (!resizable(a)) return undefined
  // Copies are never made bigger than the picture: the last is its own width.
  const full = a.width ?? Infinity
  const fit = widths.filter((w) => w < full)
  const last = widths.find((w) => w >= full)
  if (last) fit.push(last)
  return fit.map((w) => `${sized(a, w)} ${Math.min(w, full)}w`).join(', ')
}
const sizes = computed(() =>
  props.compact ? '24rem' : pictures.value.length > 1 ? '(max-width: 40rem) 50vw, 20rem' : '(max-width: 40rem) 100vw, 40rem',
)

// A GIF's width: its own, but no wider than the space and no taller than
// 16rem (compact) or 24rem.
function gifWidth(a: { width?: number; height?: number }) {
  const w = a.width ?? 0
  const h = a.height || 1
  return `min(${w}px, 100%, ${((props.compact ? 16 : 24) * w) / h}rem)`
}
</script>

<template>
  <div v-if="items.length" class="flex flex-col gap-2">
    <div v-if="pictures.length" :class="['grid gap-2', pictures.length > 1 ? 'grid-cols-2' : 'grid-cols-1', compact && 'max-w-sm']">
      <!-- GIFs keep their own shape (the frame is the GIF's size); pictures
           fill their cell, at their own shape when it's known. -->
      <div v-for="(a, i) in pictures" :key="i" :class="['group relative', a.kind === 'gif' && 'w-fit max-w-full']"
        :style="a.kind === 'gif' && a.width && a.height ? { width: gifWidth(a) } : undefined">
        <a
          v-if="a.kind === 'gif' && showing(a)"
          :href="a.url"
          target="_blank"
          rel="noopener"
          class="block overflow-hidden rounded-lg focus-visible:outline-2 focus-visible:outline-focus"
        >
          <!-- Its own size before it's loaded (nothing jumps), no grey behind
               a sticker's see-through parts, and it fades in. -->
          <Picture
            v-if="a.width && a.height"
            :src="a.url"
            :alt="a.title || t('attachments.gif')"
            :width="a.width"
            :height="a.height"
            fit="contain"
            class="w-full bg-transparent"
          />
          <img
            v-else
            :src="a.url"
            :alt="a.title || t('attachments.gif')"
            :class="['block h-auto w-auto max-w-full', compact ? 'max-h-64' : 'max-h-96']"
            loading="lazy"
          />
        </a>
        <a
          v-else-if="a.kind === 'image' && showing(a)"
          :href="a.url"
          target="_blank"
          rel="noopener"
          class="block overflow-hidden rounded-lg focus-visible:outline-2 focus-visible:outline-focus"
        >
          <Picture
            :src="resizable(a) ? sized(a, 1280) : a.url"
            :srcset="srcset(a)"
            :sizes="resizable(a) ? sizes : undefined"
            :alt="t('attachments.picture')"
            :width="a.width || undefined"
            :height="a.height || undefined"
            :placeholder="a.placeholder"
            :class="['w-full', compact ? 'max-h-64' : 'max-h-[32rem]']"
          />
        </a>
        <!-- Held back: its blurry version (or a plain space), to tap to load. -->
        <Picture
          v-else-if="a.kind === 'image'"
          alt=""
          :width="a.width || undefined"
          :height="a.height || undefined"
          :placeholder="a.placeholder"
          :style="a.width || a.placeholder ? undefined : { aspectRatio: '4 / 3' }"
          :class="['w-full rounded-lg', compact ? 'max-h-64' : 'max-h-[32rem]']"
        >
          <Button size="sm" @click="shown.add(a)">
            <template #leading><ImageIcon /></template>
            {{ t('attachments.showPicture') }}
          </Button>
        </Picture>
        <div
          v-else
          class="flex items-center justify-center overflow-hidden rounded-lg bg-surface-muted"
          :style="{ aspectRatio: ratio(a) ?? '4 / 3', width: a.width ? `min(${a.width}px, 100%)` : undefined }"
          :class="compact ? 'max-h-64' : 'max-h-[32rem]'"
        >
          <Button size="sm" @click="shown.add(a)">
            <template #leading><ImageIcon /></template>
            {{ t('attachments.showGif') }}
          </Button>
        </div>
        <GifStar v-if="a.kind === 'gif' && a.url && showing(a)" :gif="gifOf(a)" />
      </div>
    </div>
    <template v-for="(a, i) in media" :key="`m${i}`">
      <VoiceMessage
        v-if="a.kind === 'voice' && a.url"
        :voice="a"
        :message="message"
        :group="group"
        :preload="loadMedia ? 'metadata' : 'none'"
      />
      <VideoPlayer
        v-else-if="showing(a)"
        :video="a"
        controls
        :autoplay="shown.has(a)"
        :preload="a.poster ? 'none' : 'metadata'"
        :style="{ aspectRatio: ratio(a) }"
        :class="['w-full rounded-lg bg-black', compact ? 'max-h-64 max-w-sm' : 'max-h-[32rem]']"
      />
      <Picture
        v-else
        alt=""
        :width="a.width || undefined"
        :height="a.height || undefined"
        :placeholder="a.placeholder"
        :style="a.width || a.placeholder ? undefined : { aspectRatio: '16 / 9' }"
        :class="['w-full rounded-lg bg-black', compact ? 'max-h-64 max-w-sm' : 'max-h-[32rem]']"
      >
        <Button size="sm" @click="shown.add(a)">
          <template #leading><Play /></template>
          {{ t('attachments.playVideo') }}
        </Button>
      </Picture>
    </template>
  </div>
</template>
