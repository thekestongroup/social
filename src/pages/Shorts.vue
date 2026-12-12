<script setup lang="ts">
// Shorts: short vertical videos, one screen each. The one in view plays.
import { loadMedia } from '../lib/dataSaver'
import { Clapperboard, Heart, MessageCircle, Upload } from '@lucide/vue'
import { AsyncState, Avatar, Button, PageHeader, EmojiText } from '@thekestongroup/ui'
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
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
defineExpose({ upload: () => (uploading.value = true) })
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

// Play the Short that's in view; pause the rest.
function watchVideos() {
  observer?.disconnect()
  observer = new IntersectionObserver(
    (entries) => {
      for (const e of entries) {
        const v = e.target as HTMLVideoElement
        if (e.isIntersecting) void v.play().catch(() => {})
        else v.pause()
      }
    },
    { threshold: 0.6 },
  )
  list.value?.querySelectorAll('video').forEach((v) => observer!.observe(v))
}
onMounted(load)
onBeforeUnmount(() => observer?.disconnect())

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
      <ol ref="list" class="flex snap-y snap-mandatory flex-col gap-4 overflow-y-auto" :class="embedded ? 'h-[calc(100dvh-15rem)]' : 'h-[calc(100dvh-12rem)]'" :aria-label="t('titles.shorts')">
        <li v-for="s in shorts" :key="s.id" class="relative aspect-9/16 h-full shrink-0 snap-start overflow-hidden rounded-xl bg-black">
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
      </ol>
    </AsyncState>
    <UploadVideo v-model:open="uploading" kind="short" @posted="posted" />
  </div>
</template>
