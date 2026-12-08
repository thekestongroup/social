<script setup lang="ts">
// Record a voice message with the microphone. Click to start, click again to
// stop: the recording is then handed over to be sent.
import { Mic, Square } from '@lucide/vue'
import { Button, useNotifications } from '@thekestongroup/ui'
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const emit = defineEmits<{ recorded: [blob: Blob, seconds: number] }>()
const { notify } = useNotifications()
const recording = ref(false)
const seconds = ref(0)
let recorder: MediaRecorder | undefined
let stream: MediaStream | undefined
let started = 0
let timer: ReturnType<typeof setInterval> | undefined
const MAX = 5 * 60 // five minutes

async function start() {
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: true })
  } catch {
    notify({ type: 'error', title: t('voice.noMicrophone'), description: t('voice.noMicrophoneDescription') })
    return
  }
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
}

function stop() {
  if (recorder?.state === 'recording') recorder.stop()
}

function release() {
  clearInterval(timer)
  stream?.getTracks().forEach((t) => t.stop())
  recording.value = false
}

onBeforeUnmount(() => {
  if (recorder?.state === 'recording') {
    recorder.onstop = null
    recorder.stop()
  }
  release()
})

const clock = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
</script>

<template>
  <Button v-if="!recording" variant="ghost" size="sm" square type="button" :aria-label="t('voice.record')" @click="start">
    <Mic class="size-4" aria-hidden="true" />
  </Button>
  <Button v-else variant="danger" size="sm" type="button" @click="stop">
    <Square class="size-3.5" fill="currentColor" aria-hidden="true" />
    <span>{{ t('voice.stop', { time: clock(seconds) }) }}</span>
  </Button>
</template>
