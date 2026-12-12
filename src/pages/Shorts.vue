<script setup lang="ts">
// Shorts: short vertical videos, one screen each. The one in view plays.
import { loadMedia } from '../lib/dataSaver'
import { ArrowLeft, Clapperboard, Coffee, Heart, MessageCircle, Play, Repeat2, Upload, VolumeX } from '@lucide/vue'
import { AsyncState, Avatar, Button, PageHeader, EmojiText } from '@thekestongroup/ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { breakDue, tookBreak } from '../lib/screenTime'
import { useReposts } from '../lib/reposts'
import { RouterLink } from 'vue-router'
import RichText from '../components/RichText.vue'
import ShortComments from '../components/ShortComments.vue'
import VideoPlayer from '../components/VideoPlayer.vue'
import { api, type Post } from '../lib/api'
import { avatarOf, count } from '../lib/session'
import { displayName } from '../lib/nicknames'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const shorts = ref<Post[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
// In the Watch page (its tab): no title of its own. Uploading is the Watch
// page's; it adds what you post with added().
// On a phone it fills the screen (with Upload at the top, as the Watch
// page's heading is under it): upload asks the Watch page for its panel.
defineProps<{ embedded?: boolean }>()
const emit = defineEmits<{ upload: [] }>()
const list = ref<HTMLElement>()
const reposts = useReposts()
// Comments: on a phone, in a drawer over the Short; otherwise its page.
const phone = () => matchMedia('(max-width: 639px)').matches
const commenting = ref<Post>()
const commentsOpen = ref(false)
function comments(s: Post) {
  // The same Short's again (computer): closes the card.
  if (commentsOpen.value && commenting.value?.id === s.id && !phone()) return void (commentsOpen.value = false)
  commenting.value = s
  commentsOpen.value = true
}
// Computer: the card follows along to the Short you scroll to.
function inView(id?: string) {
  const s = shorts.value.find((x) => x.id === id)
  if (s && commentsOpen.value && !phone()) commenting.value = s
}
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
  measure()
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
          void play(v)
          inView(v.closest<HTMLElement>('[data-short-id]')?.dataset.shortId)
          dueAfter(Number(v.closest<HTMLElement>('[data-short]')?.dataset.short))
        } else v.pause()
      }
    },
    { threshold: 0.6 },
  )
  list.value?.querySelectorAll('video').forEach((v) => observer!.observe(v))
}
onMounted(() => {
  void load()
  measure()
  addEventListener('resize', measure)
})
onBeforeUnmount(() => {
  removeEventListener('resize', measure)
  clearTimeout(tapTimer)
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
  if (list.value) list.value.scrollTop += card.getBoundingClientRect().top - list.value.getBoundingClientRect().top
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
defineExpose({ added: posted })

async function like(p: Post, on = !p.liked) {
  if (p.liked === on) return
  p.liked = on
  p.likes += on ? 1 : -1
  try {
    Object.assign(p, await api.like(p.id, on))
  } catch {
    p.liked = !on
    p.likes += on ? -1 : 1
  }
}

// ── Fitting the screen ──────────────────────────────────────────────────────
// A Short fills its space (on a phone, the whole screen). If its shape is
// only a little off (a 9:16 video on a taller phone), it's cropped to fill;
// if it's well off (a 16:9 or square video posted as a Short), it's shown
// whole, with black bars.
const CROP = 0.22
const box = ref(9 / 16)
function measure() {
  const el = list.value
  const phone = matchMedia('(max-width: 639px)').matches
  box.value = phone && el?.clientHeight ? el.clientWidth / el.clientHeight : 9 / 16
}
function fit(s: Post) {
  const a = s.attachments[0]
  if (!a?.width || !a?.height) return 'object-contain'
  const r = a.width / a.height
  return 1 - Math.min(r, box.value) / Math.max(r, box.value) <= CROP ? 'object-cover' : 'object-contain'
}

// ── The player: tap to pause or play, double-tap to like ─────────────────────
// They play by themselves as they come into view, with sound if the browser
// allows it; if not, muted, and the first tap turns the sound on, for all
// of them: iPhones only let a video play with sound once it's been started
// by a tap, so that tap starts (and stops) every one in the feed, and they
// all play with sound from then on.
const muted = ref(false)
const paused = ref<Record<string, boolean>>({})
async function play(v: HTMLVideoElement) {
  v.muted = muted.value
  try {
    await v.play()
  } catch {
    if (v.muted) return
    muted.value = v.muted = true
    await v.play().catch(() => {})
  }
}
const unlocked = new WeakSet<HTMLVideoElement>()
function unlockSound(except?: HTMLVideoElement) {
  list.value?.querySelectorAll('video').forEach((o) => {
    if (o === except || unlocked.has(o)) return
    unlocked.add(o)
    o.muted = false
    const p = o.play()
    o.pause()
    void p?.catch(() => {})
  })
}
const videoOf = (s: Post) => list.value?.querySelector<HTMLVideoElement>(`[data-short-id="${s.id}"] video`)
function toggle(s: Post) {
  const v = videoOf(s)
  if (!v) return
  if (muted.value) {
    muted.value = v.muted = false
    unlockSound(v)
    if (v.paused) void play(v)
  } else if (v.paused) void play(v)
  else v.pause()
}
/** Hearts where you double-tapped, briefly. */
const hearts = ref<{ key: number; id: string; x: number; y: number }[]>([])
let tapTimer: ReturnType<typeof setTimeout> | undefined
let lastTap = { id: '', at: 0 }
function tap(s: Post, e: MouseEvent) {
  if (!muted.value) unlockSound(videoOf(s) ?? undefined)
  const now = performance.now()
  clearTimeout(tapTimer)
  if (lastTap.id === s.id && now - lastTap.at < 300) {
    lastTap = { id: '', at: 0 }
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const key = now
    hearts.value.push({ key, id: s.id, x: e.clientX - r.left || r.width / 2, y: e.clientY - r.top || r.height / 2 })
    setTimeout(() => (hearts.value = hearts.value.filter((h) => h.key !== key)), 600)
    void like(s, true)
    return
  }
  lastTap = { id: s.id, at: now }
  tapTimer = setTimeout(() => toggle(s), 300)
}

async function posted(p: Post) {
  shorts.value.unshift(p)
  await nextTick()
  watchVideos()
}
</script>

<template>
  <div :class="['mx-auto flex w-full max-w-5xl flex-col gap-4', !embedded && 'p-4 sm:p-6']">
    <PageHeader v-if="!embedded" :title="t('titles.shorts')" />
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
      <div class="flex justify-center gap-4">
      <!-- Phone: the whole screen, with a way back and Upload at the top. -->
      <div class="w-full max-sm:fixed max-sm:inset-0 max-sm:z-40 max-sm:bg-black sm:max-w-md">
        <div class="pointer-events-none absolute inset-x-0 top-0 z-10 flex items-center justify-between gap-2 bg-linear-to-b from-black/60 to-transparent p-2 pt-[max(env(safe-area-inset-top),0.5rem)] text-white sm:hidden">
          <Button variant="ghost" square class="pointer-events-auto text-white" :as="RouterLink" to="/watch/videos" :aria-label="t('shorts.back')">
            <ArrowLeft aria-hidden="true" />
          </Button>
          <h2 class="text-lg font-bold">{{ t('titles.shorts') }}</h2>
          <Button variant="ghost" square class="pointer-events-auto text-white" :aria-label="t('upload.title')" @click="emit('upload')">
            <Upload aria-hidden="true" />
          </Button>
        </div>
        <!-- On a break: it doesn't scroll until the wait's over. -->
        <ol
          ref="list"
          class="flex snap-y snap-mandatory flex-col gap-4 max-sm:h-dvh max-sm:gap-0"
          :class="[waiting ? 'overflow-hidden' : 'overflow-y-auto', embedded ? 'sm:h-[calc(100dvh-15rem)]' : 'sm:h-[calc(100dvh-12rem)]']"
          :aria-label="t('titles.shorts')"
        >
          <template v-for="(s, i) in feed" :key="s ? s.id : 'end'">
          <li
            v-if="breakAt(i)"
            :data-break="i"
            class="flex aspect-9/16 h-full shrink-0 snap-start flex-col items-center justify-center gap-4 rounded-xl bg-surface p-8 text-center max-sm:aspect-auto max-sm:h-dvh max-sm:w-full max-sm:rounded-none"
            role="status"
          >
            <Coffee class="size-12 text-accent-fg" aria-hidden="true" />
            <h2 class="text-2xl font-bold">{{ t('shorts.break.title') }}</h2>
            <p class="text-ink/65">{{ t('shorts.break.body') }}</p>
            <p v-if="breakAt(i)!.left > 0" class="text-sm text-ink/65">{{ t('shorts.break.wait', { n: breakAt(i)!.left }, breakAt(i)!.left) }}</p>
            <Button v-else variant="primary" @click="keepWatching(breakAt(i)!)">{{ t('shorts.break.keepWatching') }}</Button>
          </li>
          <li
            v-if="s"
            :data-short="i"
            :data-short-id="s.id"
            class="relative aspect-9/16 h-full shrink-0 snap-start overflow-hidden rounded-xl bg-black max-sm:aspect-auto max-sm:h-dvh max-sm:w-full max-sm:rounded-none"
          >
            <VideoPlayer
              v-if="s.attachments[0]"
              :video="s.attachments[0]"
              loop
              :preload="loadMedia ? 'metadata' : 'none'"
              :class="['size-full', fit(s)]"
              @play="paused[s.id] = false"
              @pause="paused[s.id] = true"
            />
            <!-- Tap: pause or play (the first, sound on). Double-tap: like. -->
            <button
              type="button"
              class="absolute inset-0 flex items-center justify-center text-white focus-visible:outline-2 focus-visible:-outline-offset-4 focus-visible:outline-focus"
              :aria-label="muted ? t('shorts.soundOn') : paused[s.id] ? t('shorts.play') : t('shorts.pause')"
              @click="tap(s, $event)"
            >
              <Play v-if="paused[s.id]" class="size-16 rounded-full bg-black/40 p-4 opacity-90" fill="currentColor" aria-hidden="true" />
              <TransitionGroup
                enter-from-class="scale-50 opacity-0"
                leave-to-class="-translate-y-10 scale-150 opacity-0"
                enter-active-class="transition duration-200"
                leave-active-class="transition duration-300"
              >
                <Heart
                  v-for="h in hearts.filter((x) => x.id === s.id)"
                  :key="h.key"
                  class="pointer-events-none absolute size-24 -translate-x-1/2 -translate-y-1/2 text-red-fg drop-shadow-lg"
                  :style="{ left: `${h.x}px`, top: `${h.y}px` }"
                  fill="currentColor"
                  aria-hidden="true"
                />
              </TransitionGroup>
            </button>
            <span v-if="muted" class="pointer-events-none absolute top-3 right-3 flex items-center gap-1.5 rounded-full bg-black/60 px-3 py-1.5 text-sm text-white max-sm:top-[max(calc(env(safe-area-inset-top)+3.5rem),4rem)]">
              <VolumeX class="size-4" aria-hidden="true" /> {{ t('shorts.tapForSound') }}
            </span>
            <div class="pointer-events-none absolute inset-x-0 bottom-0 flex items-end gap-3 bg-linear-to-t from-black/60 to-transparent p-4 pt-16 pb-[max(env(safe-area-inset-bottom),1rem)] text-white">
              <div class="pointer-events-auto flex min-w-0 flex-1 flex-col gap-1">
                <p v-if="s.repostedBy?.length" class="flex items-center gap-1.5 text-sm font-bold opacity-90">
                  <Repeat2 class="size-4" aria-hidden="true" /> {{ reposts.repostedBy(s) }}
                </p>
                <RouterLink :to="`/directory/${s.author.id}`" class="flex items-center gap-2 font-bold hover:underline focus-visible:outline-2 focus-visible:outline-focus">
                  <Avatar :user="avatarOf(s.author)" size="sm" decorative />
                  <EmojiText :text="displayName(s.author) ?? ''" :jumbo="false" />
                </RouterLink>
                <p v-if="s.body" class="line-clamp-3 text-sm break-words whitespace-pre-wrap [&_a]:font-bold [&_a]:text-white"><RichText :text="s.body" :mentions="s.mentions" /></p>
              </div>
              <div class="pointer-events-auto flex flex-col items-center gap-1 text-sm font-bold">
                <Button variant="ghost" size="lg" square class="text-white [&_svg]:size-8" :class="s.liked && 'text-red-fg'" :aria-pressed="s.liked" :aria-label="t('shorts.like', { n: s.likes })" @click="like(s)">
                  <Heart :fill="s.liked ? 'currentColor' : 'none'" aria-hidden="true" />
                </Button>
                <span class="-mt-1 mb-2">{{ count(s.likes) }}</span>
                <Button
                  variant="ghost"
                  size="lg"
                  square
                  class="text-white [&_svg]:size-8"
                  :aria-label="t('shorts.replies', { n: s.replies })"
                  @click="comments(s)"
                >
                  <MessageCircle aria-hidden="true" />
                </Button>
                <span class="-mt-1 mb-2">{{ count(s.replies) }}</span>
                <template v-if="reposts.canRepost(s) || s.reposts">
                  <Button
                    variant="ghost"
                    size="lg"
                    square
                    class="text-white [&_svg]:size-8"
                    :class="s.reposted && 'text-green-fg'"
                    :disabled="!reposts.canRepost(s)"
                    :aria-pressed="reposts.canRepost(s) ? s.reposted : undefined"
                    :aria-label="`${s.reposted ? t('posts.undoRepost') : t('posts.repost')}, ${t('posts.reposts', s.reposts)}`"
                    @click="reposts.toggle(s)"
                  >
                    <Repeat2 aria-hidden="true" />
                  </Button>
                  <span class="-mt-1">{{ count(s.reposts) }}</span>
                </template>
              </div>
            </div>
          </li>
          </template>
        </ol>
      </div>
      <!-- Computer: the comments in a card beside it. -->
      <ShortComments
        v-if="!phone()"
        v-model:open="commentsOpen"
        :short="commenting"
        panel
        :class="['w-96 shrink-0', embedded ? 'h-[calc(100dvh-15rem)]' : 'h-[calc(100dvh-12rem)]']"
      />
      </div>
      <ShortComments v-if="phone()" v-model:open="commentsOpen" :short="commenting" />
    </AsyncState>
  </div>
</template>
