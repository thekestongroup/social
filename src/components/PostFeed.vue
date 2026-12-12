<script setup lang="ts">
// A list of posts, newest first, with more as you ask for them.
import { Newspaper } from '@lucide/vue'
import { AsyncState, Button } from '@thekestongroup/ui'
import { ref, watch } from 'vue'
import { api, type Post, type PostKind } from '../lib/api'
import PostCard from './PostCard.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{ kind?: PostKind; following?: boolean; author?: string; tag?: string; emptyTitle?: string; emptyDescription?: string }>()
const posts = ref<Post[]>([])
const loading = ref(true)
const more = ref(false)
const error = ref<string | null>(null)
const PAGE = 20

async function load(older = false) {
  if (older) more.value = true
  else loading.value = true
  error.value = null
  try {
    const before = older ? (posts.value.at(-1)?.feedAt ?? posts.value.at(-1)?.createdAt) : undefined
    const list = await api.posts({ kind: props.kind, following: props.following, author: props.author, tag: props.tag, before })
    posts.value = older ? [...posts.value, ...list] : list
    hasMore.value = list.length === PAGE
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = more.value = false
  }
}
const hasMore = ref(false)
watch(() => [props.kind, props.following, props.author, props.tag], () => load(), { immediate: true })

/** A post just made: at the top. */
function add(p: Post) {
  posts.value.unshift(p)
}
defineExpose({ add, reload: () => load() })
</script>

<template>
  <AsyncState
    :loading="loading"
    :error="error"
    :empty="!posts.length"
    :empty-title="emptyTitle ?? t('posts.nothingYet')"
    :empty-description="emptyDescription"
    :empty-icon="Newspaper"
    retryable
    @retry="load()"
  >
    <div class="flex flex-col gap-4">
      <PostCard v-for="p in posts" :key="p.id" :post="p" @deleted="(id) => (posts = posts.filter((x) => x.id !== id))" />
      <Button v-if="hasMore" class="self-center" :status="more ? 'loading' : 'idle'" @click="load(true)">{{ t('common.showMore') }}</Button>
    </div>
  </AsyncState>
</template>
