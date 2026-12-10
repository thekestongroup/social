<script setup lang="ts">
// Record a voice message with the microphone. Hold the button to record and
// let go to finish, or tap it to start and tap again to stop. The recording is
// then handed over to be played back, trimmed and sent.
import { Mic, Square } from '@lucide/vue'
import { Button, useNotifications } from '@thekestongroup/ui'
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const emit = defineEmits<{ recorded: [blob: Blob, seconds: number] }>()
const { notify } = useNotifications()
const recording = ref(false)
// Held down (recording until it's let go), rather than tapped.
const holding = ref(false)
const seconds = ref(0)
let recorder: MediaRecorder | undefined
let stream: MediaStream | undefined
let started = 0
let timer: ReturnType<typeof setInterval> | undefined
let starting = false
let downAt = 0
// Let go before the microphone was ready (after a hold): stop once it is.
let stopWhenReady = false
const MAX = 5 * 60 // five minutes
// Held at least this long: a hold (let go to finish), not a tap.
const HOLD_MS = 350

async function start() {
  if (starting || recording.value) return
  starting = true
  stopWhenReady = false
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: true })
  } catch {
    starting = false
    holding.value = false
    notify({ type: 'error', title: t('voice.noMicrophone'), description: t('voice.noMicrophoneDescription') })
    return
  }
  starting = false
  const chunks: Blob[] = []
  const rec = new MediaRecorder(stream)
  recorder = rec
  rec.ondataavailable = (e) => {
    if (e.data.size) chunks.push(e.data)
  }
  rec.onstop = () => {
    release()
    const secs = (Date.now() - started) / 1000
    if (secs >= 0.5) emit('recorded', new Blob(chunks, { type: rec.mimeType || 'audio/webm' }), secs)
  }
  started = Date.now()
  seconds.value = 0
  rec.start()
  recording.value = true
  timer = setInterval(() => {
    seconds.value = Math.floor((Date.now() - started) / 1000)
    if (seconds.value >= MAX) rec.stop()
  }, 250)
  if (stopWhenReady) stop()
}

function stop() {
  if (recorder?.state === 'recording') recorder.stop()
  else if (starting) stopWhenReady = true
}

// Pressed: start straight away. Let go: a hold finishes; a tap keeps going
// until the stop button.
function down(e: PointerEvent) {
  if (e.button !== 0) return
  e.preventDefault()
  downAt = Date.now()
  holding.value = true
  window.addEventListener('pointerup', up, { once: true })
  window.addEventListener('pointercancel', up, { once: true })
  void start()
}
function up() {
  window.removeEventListener('pointerup', up)
  window.removeEventListener('pointercancel', up)
  const held = Date.now() - downAt >= HOLD_MS
  holding.value = false
  if (held) stop()
}
// The keyboard: Enter or Space starts, and again stops.
function key() {
  if (recording.value) stop()
  else void start()
}

function release() {
  clearInterval(timer)
  stream?.getTracks().forEach((t) => t.stop())
  recording.value = false
  holding.value = false
}

onBeforeUnmount(() => {
  window.removeEventListener('pointerup', up)
  window.removeEventListener('pointercancel', up)
  if (recorder?.state === 'recording') {
    recorder.onstop = null
    recorder.stop()
  }
  release()
})

const clock = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
</script>

<template>
  <Button
    v-if="!recording"
    variant="ghost"
    size="sm"
    square
    type="button"
    :aria-label="t('voice.record')"
    :title="t('voice.record')"
    class="touch-none select-none"
    @pointerdown="down"
    @contextmenu.prevent
    @keydown.enter.prevent="key"
    @keydown.space.prevent="key"
  >
    <Mic class="size-4" aria-hidden="true" />
  </Button>
  <!-- Held: let go to finish. Tapped: tap to stop. -->
  <Button v-else-if="holding" variant="danger" size="sm" type="button" class="touch-none select-none" aria-live="polite">
    <span class="size-2 animate-pulse rounded-full bg-current" aria-hidden="true" />
    <span>{{ t('voice.recording', { time: clock(seconds) }) }} · {{ t('voice.release') }}</span>
  </Button>
  <Button v-else variant="danger" size="sm" type="button" @click="stop">
    <Square class="size-3.5" fill="currentColor" aria-hidden="true" />
    <span>{{ t('voice.stop', { time: clock(seconds) }) }}</span>
  </Button>
</template>
