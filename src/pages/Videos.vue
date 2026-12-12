<script setup lang="ts">
// Videos: everything you can see, newest first. Each opens on its own page,
// with replies.
import { loadMedia } from '../lib/dataSaver'
import { MonitorPlay, Upload } from '@lucide/vue'
import { AsyncState, Avatar, Card, PageHeader, RelativeTime, EmojiText } from '@thekestongroup/ui'
import { onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import UploadVideo from '../components/UploadVideo.vue'
import { api, type Post } from '../lib/api'
import { avatarOf } from '../lib/session'
import { displayName } from '../lib/nicknames'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const videos = ref<Post[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const uploading = ref(false)
// In the Watch page (its tab): no title or upload button of its own; the
// Watch page's upload button calls upload().
defineProps<{ embedded?: boolean }>()
defineExpose({ upload: () => (uploading.value = true) })

async function load() {
  loading.value = true
  error.value = null
  try {
    videos.value = await api.posts({ kind: 'video' })
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)

const length = (s?: number) => (s ? `${Math.floor(s / 60)}:${String(Math.round(s % 60)).padStart(2, '0')}` : '')
</script>

<template>
  <div :class="['mx-auto flex w-full max-w-6xl flex-col gap-6', !embedded && 'p-4 sm:p-6']">
    <PageHeader v-if="!embedded" :title="t('titles.videos')" :toolbar="[{ label: t('videos.post'), icon: Upload, onSelect: () => (uploading = true) }]" />
    <AsyncState
      :loading="loading"
      :error="error"
      :empty="!videos.length"
      :empty-title="t('videos.none')"
      :empty-description="t('videos.postFirst')"
      :empty-icon="MonitorPlay"
      retryable
      @retry="load"
    >
      <ul class="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <li v-for="v in videos" :key="v.id">
          <Card padding="none" class="h-full overflow-hidden">
            <RouterLink :to="`/posts/${v.id}`" class="group flex h-full flex-col focus-visible:outline-2 focus-visible:outline-focus">
              <div class="relative aspect-video bg-black">
                <!-- The poster, once the video's processed (a small picture,
                     rather than the start of the video). -->
                <img
                  v-if="v.attachments[0]?.poster"
                  :src="loadMedia ? v.attachments[0].poster : undefined"
                  alt=""
                  loading="lazy"
                  decoding="async"
                  class="size-full object-cover"
                />
                <video v-else :src="`${v.attachments[0]?.url}#t=0.5`" :preload="loadMedia ? 'metadata' : 'none'" muted class="size-full object-cover" aria-hidden="true" tabindex="-1" />
                <span v-if="v.attachments[0]?.duration" class="absolute right-2 bottom-2 rounded bg-black/75 px-1.5 py-0.5 text-xs text-white">
                  {{ length(v.attachments[0].duration) }}
                </span>
              </div>
              <div class="flex gap-3 p-3">
                <Avatar :user="avatarOf(v.author)" size="sm" decorative />
                <div class="flex min-w-0 flex-col">
                  <p class="line-clamp-2 font-bold group-hover:underline"><EmojiText :text="v.title ?? ''" :jumbo="false" /></p>
                  <p class="text-sm text-ink/65"><EmojiText :text="displayName(v.author) ?? ''" :jumbo="false" /> · <RelativeTime :date="v.createdAt" /></p>
                </div>
              </div>
            </RouterLink>
          </Card>
        </li>
      </ul>
    </AsyncState>
    <UploadVideo v-model:open="uploading" kind="video" @posted="(p) => videos.unshift(p)" />
  </div>
</template>
