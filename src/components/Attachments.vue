<script setup lang="ts">
// What's attached to a message or post: pictures, GIFs, voice messages and
// videos.
import { computed } from 'vue'
import type { Attachment } from '../lib/api'
import { gifOf } from '../lib/gifs'
import GifStar from './GifStar.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{ items: Attachment[]; compact?: boolean }>()
const pictures = computed(() => props.items.filter((a) => a.kind === 'image' || a.kind === 'gif'))
const media = computed(() => props.items.filter((a) => a.kind === 'voice' || a.kind === 'video'))
</script>

<template>
  <div v-if="items.length" class="flex flex-col gap-2">
    <div v-if="pictures.length" :class="['grid gap-2', pictures.length > 1 ? 'grid-cols-2' : 'grid-cols-1', compact && 'max-w-sm']">
      <!-- GIFs keep their own shape (the frame is the GIF's size); pictures
           fill their cell. -->
      <div v-for="(a, i) in pictures" :key="i" :class="['group relative', a.kind === 'gif' && 'w-fit max-w-full']">
        <a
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
            :src="a.url"
            :alt="t('attachments.picture')"
            :class="['w-full object-cover', compact ? 'max-h-64' : 'max-h-[32rem]']"
            loading="lazy"
          />
        </a>
        <GifStar v-if="a.kind === 'gif' && a.url" :gif="gifOf(a)" />
      </div>
    </div>
    <template v-for="(a, i) in media" :key="`m${i}`">
      <audio v-if="a.kind === 'voice'" :src="a.url" controls preload="metadata" class="w-full max-w-sm" :aria-label="t('attachments.voice')" />
      <video v-else :src="a.url" controls playsinline preload="metadata" :class="['w-full rounded-lg bg-black', compact ? 'max-h-64 max-w-sm' : 'max-h-[32rem]']" />
    </template>
  </div>
</template>
