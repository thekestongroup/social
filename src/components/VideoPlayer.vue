<script setup lang="ts">
// A video attachment. Once processed it streams (HLS), the way YouTube and
// TikTok do: the size suits the player and the connection, and changes as
// they do, starting small on a slow connection. Safari plays the stream
// itself; elsewhere hls.js does, loaded only when there's a stream to play.
// Until then (or if processing failed) the file plays as uploaded.
import type Hls from 'hls.js/light'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import type { Attachment } from '../lib/api'
import { slowConnection } from '../lib/dataSaver'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ video: Attachment; preload?: 'none' | 'metadata' | 'auto' }>()

const el = ref<HTMLVideoElement>()
let hls: Hls | undefined

// Apple's browsers play HLS themselves (and better: AirPlay, battery).
const nativeHls = (() => {
  const v = document.createElement('video')
  return v.canPlayType('application/vnd.apple.mpegurl') !== '' && /Apple/.test(navigator.vendor)
})()
const src = computed(() => (props.video.stream ? (nativeHls ? props.video.stream : undefined) : props.video.url))

async function attach() {
  hls?.destroy()
  hls = undefined
  const stream = props.video.stream
  const video = el.value
  if (!stream || nativeHls || !video) return
  const { default: Player } = await import('hls.js/light')
  if (!Player.isSupported()) {
    // No Media Source Extensions: let the browser try the stream itself.
    video.src = stream
    return
  }
  const lazy = props.preload === 'none'
  hls = new Player({
    enableWorker: false, // the page's security policy has no workers from blob: links
    capLevelToPlayerSize: true,
    startLevel: slowConnection.value ? 0 : -1,
    autoStartLoad: !lazy,
    // Load up to 30 seconds ahead (a minute at most), not the whole video:
    // most aren't watched to the end, and data costs.
    maxBufferLength: slowConnection.value ? 15 : 30,
    maxMaxBufferLength: slowConnection.value ? 30 : 60,
  })
  if (lazy) video.addEventListener('play', () => hls?.startLoad(), { once: true })
  hls.loadSource(stream)
  hls.attachMedia(video)
}

watch([el, () => props.video.stream], () => void attach(), { immediate: true })
onBeforeUnmount(() => hls?.destroy())
</script>

<template>
  <video ref="el" v-bind="$attrs" :src="src" :poster="video.poster" :preload="preload" playsinline />
</template>
