<script setup lang="ts">
// One post (or video or Short), and its replies.
import { ArrowLeft } from '@lucide/vue'
import { AsyncState, Button, Card } from '@thekestongroup/ui'
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import Composer from '../components/Composer.vue'
import PostCard from '../components/PostCard.vue'
import RelatedVideos from '../components/RelatedVideos.vue'
import RichText from '../components/RichText.vue'
import VideoPlayer from '../components/VideoPlayer.vue'
import { api, type Attachment, type Post } from '../lib/api'
import { displayName } from '../lib/nicknames'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{ id: string }>()
const router = useRouter()
const post = ref<Post>()
const replies = ref<Post[]>([])
const loading = ref(true)
const error = ref<string | null>(null)

async function load() {
  loading.value = true
  error.value = null
  try {
    const res = await api.post(props.id)
    post.value = res.post
    replies.value = res.replies
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)
// Another video, from the list beside it: the same page, a different post.
watch(
  () => props.id,
  () => {
    void load()
    scrollTo({ top: 0 })
  },
)
// A video: front and centre, full width, with its details under it (and
// more videos on the right, on a computer, like YouTube).
const video = computed(() => (post.value?.kind === 'video' ? post.value.attachments.find((a) => a.kind === 'video') : undefined))

async function reply(body: string, attachments: Attachment[]) {
  const p = await api.createPost({ kind: 'post', body, attachments, replyTo: props.id })
  replies.value.push(p)
  if (post.value) post.value.replies++
}
</script>

<template>
  <!-- A video -->
  <div v-if="video && post" class="mx-auto grid w-full max-w-[110rem] gap-6 sm:p-6 lg:grid-cols-[minmax(0,1fr)_24rem]">
    <div class="flex min-w-0 flex-col gap-4">
      <VideoPlayer
        :key="post.id"
        :video="video"
        controls
        autoplay
        class="aspect-video max-h-[calc(100dvh-10rem)] w-full bg-black object-contain sm:rounded-xl"
      />
      <div class="flex flex-col gap-4 px-4 sm:px-0">
        <h1 tabindex="-1" class="text-xl font-bold outline-none sm:text-2xl"><RichText :text="post.title ?? ''" :mentions="post.mentions" /></h1>
        <PostCard :post="post" standalone under-video @deleted="router.replace('/watch')" />
        <Card padding="md">
          <Composer :draft-key="`reply:${id}`" :label="t('posts.yourReply')" :placeholder="t('posts.replyPlaceholder')" :submit-label="t('posts.reply')" :max-length="2000" :allow="['image', 'gif']" :send="reply" />
        </Card>
        <h2 class="text-lg font-bold">{{ t('posts.replies', replies.length) }}</h2>
        <PostCard v-for="r in replies" :key="r.id" :post="r" in-thread @deleted="(id) => (replies = replies.filter((x) => x.id !== id))" />
      </div>
    </div>
    <RelatedVideos :video="post" class="px-4 pb-4 sm:px-0 sm:pb-0" />
  </div>

  <div v-else class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:p-6">
    <div>
      <Button variant="ghost" size="sm" @click="router.back()"><ArrowLeft class="size-4" aria-hidden="true" /> {{ t('common.back') }}</Button>
    </div>
    <h1 tabindex="-1" class="sr-only outline-none">{{ post?.title || (post ? t('posts.someonesPost', { name: displayName(post.author) }) : t('titles.post')) }}</h1>
    <AsyncState :loading="loading" :error="error" retryable @retry="load">
      <div v-if="post" class="flex flex-col gap-4">
        <PostCard :post="post" standalone @deleted="router.replace('/')" />
        <Card padding="md">
          <Composer :draft-key="`reply:${id}`" :label="t('posts.yourReply')" :placeholder="t('posts.replyPlaceholder')" :submit-label="t('posts.reply')" :max-length="2000" :allow="['image', 'gif']" :send="reply" />
        </Card>
        <h2 class="text-lg font-bold">{{ t('posts.replies', replies.length) }}</h2>
        <PostCard v-for="r in replies" :key="r.id" :post="r" in-thread @deleted="(id) => (replies = replies.filter((x) => x.id !== id))" />
      </div>
    </AsyncState>
  </div>
</template>
