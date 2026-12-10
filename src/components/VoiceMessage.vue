<script lang="ts">
import { ref as moduleRef } from 'vue'
// One speed for every voice message, like most chat apps.
const speed = moduleRef(1)
// The voice messages on screen, by message, to play the next one on.
const players = new Map<string, () => void>()
</script>

<script setup lang="ts">
// A voice message, played with Keston UI's AudioPlayer. In a chat or channel
// it remembers which parts you've heard (saved, so they show next time), and
// shows the others how far you've got as you listen, like read receipts:
// only when both of you have read receipts on (the server decides).
//
// On your own voice message you see the listener's heard parts, and while
// they're playing, where they are now, moving live. On someone else's you see
// your own heard parts, plus where anyone else listening right now is.
import { AudioPlayer } from '@thekestongroup/ui'
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Attachment, type Message } from '../lib/api'
import { onLive } from '../lib/live'
import { displayName, nicknames } from '../lib/nicknames'
import { me } from '../lib/session'

type Span = [number, number]

const props = defineProps<{
  voice: Attachment
  /** The message it's on (left out for posts: nothing's saved or shared there). */
  message?: Message
  /** In a group chat or a channel: say who's listening. */
  group?: boolean
  preload: 'none' | 'metadata'
}>()

const { t } = useI18n()

const rate = speed

// ── Auto Continue Voice Notes ───────────────────────────────────────────
// Played to the end: the message straight after it, if it's a voice message
// too, plays next (unless they've turned it off in Settings).
const player = ref<{ play: () => void }>()
const setPlayer = (p: unknown) => (player.value = (p as { play: () => void } | null) ?? undefined)
onMounted(() => props.message && players.set(props.message.id, () => player.value?.play()))
onBeforeUnmount(() => props.message && players.get(props.message.id) && players.delete(props.message.id))
function playNext() {
  if (!props.message || me.value?.preferences?.autoContinueVoice === false) return
  let el = document.getElementById(`message-${props.message.id}`)?.nextElementSibling
  while (el && !el.id.startsWith('message-')) el = el.nextElementSibling
  const next = el && players.get(el.id.slice('message-'.length))
  if (!next) return
  el!.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  next()
}

const mine = computed(() => !!props.message?.author && props.message.author.id === me.value?.user.id)
const tracked = computed(() => !!props.message && !!props.voice.mediaId)
const label = computed(() =>
  props.message?.author ? t('attachments.voiceFrom', { name: displayName(props.message.author) }) : t('attachments.voice')
)

// ── Yours: the parts you've heard ───────────────────────────────────────
const heard = ref<Span[]>([])
// On your own voice message: what you've played back, not saved.
const played = ref<Span[]>([])
const playing = ref(false)
let position = 0
let sentAt = 0
// Where this stretch of listening started (playing, or carrying on after a
// jump): the player adds it to `heard` only every few seconds, so it's sent
// along with `heard` up to now, or the others' view would lose it between.
let from: number | undefined

function joined(spans: Span[]) {
  const out: Span[] = []
  for (const [a, b] of [...spans].filter(([a, b]) => b > a).sort((x, y) => x[0] - y[0])) {
    const last = out.at(-1)
    if (last && a <= last[1] + 0.25) last[1] = Math.max(last[1], b)
    else out.push([a, b])
  }
  return out
}

function saved(userId?: string) {
  return props.message?.listens?.find((l) => l.mediaId === props.voice.mediaId && l.userId === userId)
}
watch(
  () => saved(me.value?.user.id)?.ranges,
  (r) => {
    // While playing, the player's own record is newer.
    if (r && !playing.value) heard.value = r
  },
  { immediate: true }
)

// Tell the server when something changes: play, pause, the end, a jump or a
// new speed. The others' player moves your position on by itself in between.
// While playing, also every 10 seconds, so what you've heard is saved if the
// app's closed mid-way. Not for your own voice messages.
const HEARTBEAT = 10_000
function send(force = false) {
  if (!tracked.value || mine.value || !props.message || !props.voice.mediaId) return
  const now = Date.now()
  if (!force && now - sentAt < HEARTBEAT) return
  sentAt = now
  const ranges = playing.value && from !== undefined ? joined([...heard.value, [from, position]]) : heard.value
  api
    .listen(props.message.id, props.voice.mediaId, { ranges, position, playing: playing.value, rate: rate.value })
    .catch(() => {
      // Best effort: the next one carries everything heard so far.
    })
}

function onPlay() {
  playing.value = true
  from = position
  send(true)
}
function onPause() {
  playing.value = false
  from = undefined
  // After the player's added what was just heard to `heard`.
  setTimeout(() => send(true))
}
function onTime(seconds: number) {
  // A jump (seeking): a new stretch starts here, and the others hear now.
  const jumped = playing.value && (seconds < position - 0.25 || seconds - position > 1.5)
  if (playing.value && (from === undefined || jumped)) from = seconds
  position = seconds
  if (playing.value) send(jumped)
}
watch(rate, () => playing.value && send(true))
function onHeard(r: Span[]) {
  heard.value = r
}

// ── Theirs: others listening ────────────────────────────────────────────
interface Listener {
  userId: string
  name: string
  ranges: Span[]
  position: number
  playing: boolean
  rate: number
  /** Listening now (or just stopped): their position shows. */
  live: boolean
  at: number
  timer?: ReturnType<typeof setTimeout>
}
const others = reactive(new Map<string, Listener>())

watch(
  () => props.message?.listens,
  (list) => {
    for (const l of list ?? []) {
      if (l.mediaId !== props.voice.mediaId || l.userId === me.value?.user.id) continue
      const had = others.get(l.userId)
      if (had?.live) continue
      others.set(l.userId, {
        userId: l.userId,
        name: had?.name ?? '',
        ranges: l.ranges,
        position: l.position,
        playing: false,
        rate: 1,
        live: false,
        at: Date.parse(l.updatedAt) || 0
      })
    }
  },
  { immediate: true }
)

const stop = onLive((e) => {
  if (e.type !== 'listen' || !props.message || e.messageId !== props.message.id || e.mediaId !== props.voice.mediaId || !e.userId) return
  if (e.userId === me.value?.user.id) {
    // You, on another device.
    if (!playing.value && e.ranges) heard.value = e.ranges
    return
  }
  const had = others.get(e.userId)
  clearTimeout(had?.timer)
  const l: Listener = {
    userId: e.userId,
    name: e.userName ?? had?.name ?? '',
    ranges: e.ranges ?? had?.ranges ?? [],
    position: e.position ?? 0,
    playing: !!e.playing,
    rate: e.rate ?? 1,
    live: true,
    at: Date.now()
  }
  // Their position goes a few seconds after they pause, or if they go quiet
  // while playing (they send at least every 10 seconds, and at the end).
  l.timer = setTimeout(
    () => {
      const now = others.get(l.userId)
      if (now) others.set(l.userId, { ...now, live: false, playing: false })
    },
    l.playing ? HEARTBEAT + 5000 : 3000
  )
  others.set(e.userId, l)
})
onBeforeUnmount(() => {
  stop()
  for (const l of others.values()) clearTimeout(l.timer)
})

// Whose progress shows: on yours, the latest listener (in a one-to-one chat,
// the other person); on someone else's, whoever's listening now.
const latest = computed(() => {
  let best: Listener | undefined
  for (const l of others.values()) {
    if (!mine.value && !l.live) continue
    if (!best || (l.live && !best.live) || (l.live === best.live && l.at > best.at)) best = l
  }
  return best
})
const friend = computed(() => (latest.value?.live ? latest.value : undefined))
const listening = computed(() =>
  props.group && friend.value?.playing ? t('attachments.listening', { name: nicknames.value[friend.value.userId] || friend.value.name || t('people.someone') }) : ''
)
</script>

<template>
  <div class="flex w-full max-w-sm flex-col gap-1">
    <!-- Your own: their progress in blue, your own playback in the accent colour. -->
    <AudioPlayer
      v-if="mine"
      :ref="setPlayer"
      v-model:rate="rate"
      :src="voice.url!"
      :label="label"
      :duration="voice.duration"
      :preload="preload"
      :waveform="voice.waveform"
      v-model:listened="played"
      :marker-listened="latest?.ranges ?? []"
      :marker="friend?.position"
      :marker-playing="friend?.playing"
      :marker-rate="friend?.rate"
      @ended="playNext"
    />
    <!-- Someone else's: yours, and anyone listening now. -->
    <AudioPlayer
      v-else
      :ref="setPlayer"
      v-model:rate="rate"
      :src="voice.url!"
      :label="label"
      :duration="voice.duration"
      :preload="preload"
      :waveform="voice.waveform"
      :listened="heard"
      :marker-listened="friend?.ranges"
      :marker="friend?.position"
      :marker-playing="friend?.playing"
      :marker-rate="friend?.rate"
      @update:listened="onHeard"
      @play="onPlay"
      @pause="onPause"
      @ended="onPause(), playNext()"
      @timeupdate="onTime"
    />
    <p v-if="listening" class="text-xs text-ink/65" aria-live="polite">{{ listening }}</p>
  </div>
</template>
