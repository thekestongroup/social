<script setup lang="ts">
// More videos, beside the one you're watching (like YouTube): the same
// person's first, then the newest.
import { loadMedia } from '../lib/dataSaver'
import { Avatar, EmojiText, RelativeTime } from '@thekestongroup/ui'
import { ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { api, type Post } from '../lib/api'
import { displayName } from '../lib/nicknames'
import { avatarOf } from '../lib/session'

const { t } = useI18n()
const props = defineProps<{ video: Post }>()
const videos = ref<Post[]>([])

watch(
  () => props.video.id,
  async () => {
    try {
      const [theirs, newest] = await Promise.all([
        api.posts({ kind: 'video', author: props.video.author.id }),
        api.posts({ kind: 'video' }),
      ])
      const seen = new Set([props.video.id])
      videos.value = [...theirs, ...newest].filter((v) => !seen.has(v.id) && !!seen.add(v.id)).slice(0, 12)
    } catch {
      videos.value = []
    }
  },
  { immediate: true },
)

const length = (s?: number) => (s ? `${Math.floor(s / 60)}:${String(Math.round(s % 60)).padStart(2, '0')}` : '')
</script>

<template>
  <section v-if="videos.length" class="flex flex-col gap-3" :aria-label="t('videos.more')">
    <h2 class="text-lg font-bold">{{ t('videos.more') }}</h2>
    <ul class="flex flex-col gap-3">
      <li v-for="v in videos" :key="v.id">
        <RouterLink :to="`/posts/${v.id}`" class="group flex gap-3 rounded-lg focus-visible:outline-2 focus-visible:outline-focus">
          <div class="relative aspect-video w-40 shrink-0 overflow-hidden rounded-lg bg-black">
            <img v-if="v.attachments[0]?.poster" :src="loadMedia ? v.attachments[0].poster : undefined" alt="" loading="lazy" decoding="async" class="size-full object-cover" />
            <video v-else :src="`${v.attachments[0]?.url}#t=0.5`" :preload="loadMedia ? 'metadata' : 'none'" muted class="size-full object-cover" aria-hidden="true" tabindex="-1" />
            <span v-if="v.attachments[0]?.duration" class="absolute right-1 bottom-1 rounded bg-black/75 px-1 py-0.5 text-xs text-white">
              {{ length(v.attachments[0].duration) }}
            </span>
          </div>
          <div class="flex min-w-0 flex-col gap-1">
            <p class="line-clamp-2 text-sm font-bold group-hover:underline"><EmojiText :text="v.title ?? ''" :jumbo="false" /></p>
            <p class="flex items-center gap-1.5 text-xs text-ink/65">
              <Avatar :user="avatarOf(v.author)" size="xs" decorative />
              <EmojiText :text="displayName(v.author) ?? ''" :jumbo="false" />
            </p>
            <p class="text-xs text-ink/65"><RelativeTime :date="v.createdAt" /></p>
          </div>
        </RouterLink>
      </li>
    </ul>
  </section>
</template>
