<script setup lang="ts">
// What's attached to a message or post: pictures, GIFs, voice messages and
// videos. Each keeps its own shape and space before it loads; on a slow
// connection (or if you've said so in Settings) pictures and videos wait
// until you tap them.
import { ImageIcon, Play } from '@lucide/vue'
import { Button } from '@thekestongroup/ui'
import { computed, reactive } from 'vue'
import type { Attachment } from '../lib/api'
import { loadMedia } from '../lib/dataSaver'
import { gifOf } from '../lib/gifs'
import GifStar from './GifStar.vue'
import VideoPlayer from './VideoPlayer.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{ items: Attachment[]; compact?: boolean }>()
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
</script>

<template>
  <div v-if="items.length" class="flex flex-col gap-2">
    <div v-if="pictures.length" :class="['grid gap-2', pictures.length > 1 ? 'grid-cols-2' : 'grid-cols-1', compact && 'max-w-sm']">
      <!-- GIFs keep their own shape (the frame is the GIF's size); pictures
           fill their cell, at their own shape when it's known. -->
      <div v-for="(a, i) in pictures" :key="i" :class="['group relative', a.kind === 'gif' && 'w-fit max-w-full']">
        <a
          v-if="showing(a)"
          :href="a.url"
          target="_blank"
          rel="noopener"
          class="block overflow-hidden rounded-lg bg-surface-muted focus-visible:outline-2 focus-visible:outline-focus"
        >
          <img
            v-if="a.kind === 'gif'"
            :src="a.url"
            :alt="a.title || t('attachments.gif')"
            :width="a.width || undefined"
            :height="a.height || undefined"
            :class="['block h-auto w-auto max-w-full', compact ? 'max-h-64' : 'max-h-96']"
            loading="lazy"
          />
          <img
            v-else
            :src="resizable(a) ? sized(a, 1280) : a.url"
            :srcset="srcset(a)"
            :sizes="resizable(a) ? sizes : undefined"
            :alt="t('attachments.picture')"
            :width="a.width || undefined"
            :height="a.height || undefined"
            :style="{ aspectRatio: ratio(a) }"
            :class="['w-full object-cover', compact ? 'max-h-64' : 'max-h-[32rem]']"
            loading="lazy"
            decoding="async"
          />
        </a>
        <div
          v-else
          class="flex items-center justify-center overflow-hidden rounded-lg bg-surface-muted"
          :style="{ aspectRatio: ratio(a) ?? '4 / 3', width: a.kind === 'gif' && a.width ? `min(${a.width}px, 100%)` : undefined }"
          :class="compact ? 'max-h-64' : 'max-h-[32rem]'"
        >
          <Button size="sm" @click="shown.add(a)">
            <template #leading><ImageIcon /></template>
            {{ a.kind === 'gif' ? t('attachments.showGif') : t('attachments.showPicture') }}
          </Button>
        </div>
        <GifStar v-if="a.kind === 'gif' && a.url && showing(a)" :gif="gifOf(a)" />
      </div>
    </div>
    <template v-for="(a, i) in media" :key="`m${i}`">
      <audio v-if="a.kind === 'voice'" :src="a.url" controls :preload="loadMedia ? 'metadata' : 'none'" class="w-full max-w-sm" :aria-label="t('attachments.voice')" />
      <VideoPlayer
        v-else-if="showing(a)"
        :video="a"
        controls
        :autoplay="shown.has(a)"
        :preload="a.poster ? 'none' : 'metadata'"
        :style="{ aspectRatio: ratio(a) }"
        :class="['w-full rounded-lg bg-black', compact ? 'max-h-64 max-w-sm' : 'max-h-[32rem]']"
      />
      <div
        v-else
        class="flex w-full items-center justify-center rounded-lg bg-black"
        :style="{ aspectRatio: ratio(a) ?? '16 / 9' }"
        :class="compact ? 'max-h-64 max-w-sm' : 'max-h-[32rem]'"
      >
        <Button size="sm" @click="shown.add(a)">
          <template #leading><Play /></template>
          {{ t('attachments.playVideo') }}
        </Button>
      </div>
    </template>
  </div>
</template>
