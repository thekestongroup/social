<script setup lang="ts">
// Shorts: short vertical videos, one screen each. The one in view plays.
import { loadMedia } from '../lib/dataSaver'
import { Clapperboard, Coffee, Heart, MessageCircle, Upload } from '@lucide/vue'
import { AsyncState, Avatar, Button, PageHeader, EmojiText } from '@thekestongroup/ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { breakDue, tookBreak } from '../lib/screenTime'
import { RouterLink } from 'vue-router'
import UploadVideo from '../components/UploadVideo.vue'
import VideoPlayer from '../components/VideoPlayer.vue'
import { api, type Post } from '../lib/api'
import { avatarOf, count } from '../lib/session'
import { displayName } from '../lib/nicknames'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const shorts = ref<Post[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const uploading = ref(false)
// In the Watch page (its tab): no title or upload button of its own; the
// Watch page's upload button calls upload().
defineProps<{ embedded?: boolean }>()
const list = ref<HTMLElement>()
let observer: IntersectionObserver | undefined

async function load() {
  loading.value = true
  error.value = null
  try {
    shorts.value = await api.posts({ kind: 'short' })
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
  await nextTick()
  watchVideos()
}

// Play the Short that's in view; pause the rest. And while watching one,
// if it's time for a break, the next one down is the break.
function watchVideos() {
  observer?.disconnect()
  observer = new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        const v = e.target as HTMLVideoElement
        if (e.isIntersecting) {
          if (waiting.value) continue
          void v.play().catch(() => {})
          dueAfter(Number(v.closest<HTMLElement>('[data-short]')?.dataset.short))
        } else v.pause()
      }
    },
    { threshold: 0.6 },
  )
  list.value?.querySelectorAll('video').forEach((v) => observer!.observe(v))
}
onMounted(load)
onBeforeUnmount(() => {
  observer?.disconnect()
  breakObserver?.disconnect()
  clearInterval(countdown)
})

// ── Take a break ────────────────────────────────────────────────────────────
// After 15 minutes on Social today, 30, an hour and every hour after that,
// the next scroll isn't a video: it's "you've been on here a while, go on,
// take a break", and the feed stays put for 15 seconds (no skipping it).
const BREAK_SECONDS = 15
/** Each break: before which Short, and the seconds left to wait. */
const breaks = ref<{ at: number; left: number; started: boolean }[]>([])
const breakAt = (i: number) => breaks.value.find((b) => b.at === i)
/** The Shorts, and a place after the last one (where a break can go too). */
const feed = computed<(Post | undefined)[]>(() => [...shorts.value, undefined])
const current = ref<{ at: number; left: number; started: boolean }>()
/** On a break that's still counting down: the feed doesn't scroll. */
const waiting = computed(() => !!current.value && current.value.left > 0)
let breakObserver: IntersectionObserver | undefined
let countdown: ReturnType<typeof setInterval> | undefined

function dueAfter(i: number) {
  if (breakDue() && !breaks.value.some((b) => b.at > i)) {
    breaks.value.push({ at: i + 1, left: BREAK_SECONDS, started: false })
    void watchBreak()
  }
}
async function watchBreak() {
  await nextTick()
  breakObserver?.disconnect()
  breakObserver = new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        const b = breakAt(Number((e.target as HTMLElement).dataset.break))
        if (e.isIntersecting && b && !b.started) startBreak(b, e.target as HTMLElement)
      }
    },
    { threshold: 0.9 },
  )
  list.value?.querySelectorAll('[data-break]').forEach((el) => breakObserver!.observe(el))
}
function startBreak(b: { at: number; left: number; started: boolean }, card: HTMLElement) {
  b.started = true
  current.value = b
  tookBreak()
  // Snapped onto it, and every video stopped.
  list.value?.querySelectorAll('video').forEach((v) => v.pause())
  if (list.value) list.value.scrollTop = card.offsetTop - list.value.offsetTop
  clearInterval(countdown)
  countdown = setInterval(() => {
    // Only while you're looking at it.
    if (document.visibilityState !== 'visible') return
    b.left = Math.max(0, b.left - 1)
    if (b.left === 0) clearInterval(countdown)
  }, 1000)
}
// Done: on to the next Short.
function keepWatching(b: { at: number }) {
  current.value = undefined
  list.value?.querySelector<HTMLElement>(`[data-short="${b.at}"]`)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
defineExpose({ upload: () => (uploading.value = true) })

async function like(p: Post) {
  const on = !p.liked
  Object.assign(p, await api.like(p.id, on))
}

async function posted(p: Post) {
  shorts.value.unshift(p)
  await nextTick()
  watchVideos()
}
</script>

<template>
  <div :class="['mx-auto flex w-full max-w-md flex-col gap-4', !embedded && 'p-4 sm:p-6']">
    <PageHeader v-if="!embedded" :title="t('titles.shorts')" :toolbar="[{ label: t('shorts.post'), icon: Upload, onSelect: () => (uploading = true) }]" />
    <AsyncState
      :loading="loading"
      :error="error"
      :empty="!shorts.length"
      :empty-title="t('shorts.none')"
      :empty-description="t('videos.postFirst')"
      :empty-icon="Clapperboard"
      retryable
      @retry="load"
    >
      <!-- On a break: it doesn't scroll until the wait's over. -->
      <ol ref="list" class="flex snap-y snap-mandatory flex-col gap-4" :class="[waiting ? 'overflow-hidden' : 'overflow-y-auto', embedded ? 'h-[calc(100dvh-15rem)]' : 'h-[calc(100dvh-12rem)]']" :aria-label="t('titles.shorts')">
        <template v-for="(s, i) in feed" :key="s ? s.id : 'end'">
        <li
          v-if="breakAt(i)"
          :data-break="i"
          class="flex aspect-9/16 h-full shrink-0 snap-start flex-col items-center justify-center gap-4 rounded-xl bg-surface p-8 text-center"
          role="status"
        >
          <Coffee class="size-12 text-accent-fg" aria-hidden="true" />
          <h2 class="text-2xl font-bold">{{ t('shorts.break.title') }}</h2>
          <p class="text-ink/65">{{ t('shorts.break.body') }}</p>
          <p v-if="breakAt(i)!.left > 0" class="text-sm text-ink/65">{{ t('shorts.break.wait', { n: breakAt(i)!.left }, breakAt(i)!.left) }}</p>
          <Button v-else variant="primary" @click="keepWatching(breakAt(i)!)">{{ t('shorts.break.keepWatching') }}</Button>
        </li>
        <li v-if="s" :data-short="i" class="relative aspect-9/16 h-full shrink-0 snap-start overflow-hidden rounded-xl bg-black">
          <VideoPlayer v-if="s.attachments[0]" :video="s.attachments[0]" loop controls :preload="loadMedia ? 'metadata' : 'none'" class="size-full object-contain" />
          <div class="pointer-events-none absolute inset-x-0 bottom-14 flex items-end gap-3 p-4 text-white">
            <div class="pointer-events-auto flex min-w-0 flex-1 flex-col gap-1">
              <RouterLink :to="`/directory/${s.author.id}`" class="flex items-center gap-2 font-bold hover:underline focus-visible:outline-2 focus-visible:outline-focus">
                <Avatar :user="avatarOf(s.author)" size="xs" decorative />
                <EmojiText :text="displayName(s.author) ?? ''" :jumbo="false" />
              </RouterLink>
              <p v-if="s.body" class="line-clamp-3 text-sm"><EmojiText :text="s.body ?? ''" :jumbo="false" /></p>
            </div>
            <div class="pointer-events-auto flex flex-col items-center gap-2">
              <Button variant="ghost" size="sm" square class="text-white" :aria-pressed="s.liked" :aria-label="t('shorts.like', { n: s.likes })" @click="like(s)">
                <Heart class="size-5" :fill="s.liked ? 'currentColor' : 'none'" aria-hidden="true" />
              </Button>
              <span class="text-xs">{{ count(s.likes) }}</span>
              <Button variant="ghost" size="sm" square class="text-white" :as="RouterLink" :to="`/posts/${s.id}`" :aria-label="t('shorts.replies', { n: s.replies })">
                <MessageCircle class="size-5" aria-hidden="true" />
              </Button>
              <span class="text-xs">{{ count(s.replies) }}</span>
            </div>
          </div>
        </li>
        </template>
      </ol>
    </AsyncState>
    <UploadVideo v-model:open="uploading" kind="short" @posted="posted" />
  </div>
</template>
