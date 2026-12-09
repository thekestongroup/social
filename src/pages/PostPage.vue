<script setup lang="ts">
// One post (or video or Short), and its replies.
import { ArrowLeft } from '@lucide/vue'
import { AsyncState, Button, Card } from '@thekestongroup/ui'
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import Composer from '../components/Composer.vue'
import PostCard from '../components/PostCard.vue'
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

async function reply(body: string, attachments: Attachment[]) {
  const p = await api.createPost({ kind: 'post', body, attachments, replyTo: props.id })
  replies.value.push(p)
  if (post.value) post.value.replies++
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:p-6">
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
