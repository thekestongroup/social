<script setup lang="ts">
// A stand-in for a photo or video: a gradient until there's real media.
import { Images, Play } from '@lucide/vue'
import type { Media } from '../mock'

withDefaults(defineProps<{ media: Media; ratio?: string; label?: string }>(), { ratio: 'aspect-video' })
</script>

<template>
  <div :class="['relative overflow-hidden rounded-lg bg-linear-to-br', media.tone, ratio]" role="img" :aria-label="label ?? (media.kind === 'video' ? 'Video' : 'Photo')">
    <span v-if="media.kind === 'video'" class="absolute inset-0 flex items-center justify-center">
      <span class="flex size-14 items-center justify-center rounded-full bg-black/45 text-white"><Play class="size-6 translate-x-0.5" fill="currentColor" aria-hidden="true" /></span>
    </span>
    <span v-if="media.duration" :class="['absolute right-2 bottom-2 rounded px-1.5 py-0.5 text-xs font-bold text-white', media.duration === 'LIVE' ? 'bg-red' : 'bg-black/70']">{{ media.duration }}</span>
    <span v-if="media.count" class="absolute top-2 right-2 flex items-center gap-1 rounded bg-black/60 px-1.5 py-0.5 text-xs text-white"><Images class="size-3" aria-hidden="true" /> {{ media.count }}</span>
  </div>
</template>
