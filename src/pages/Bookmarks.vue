<script setup lang="ts">
// Bookmarks: posts you've saved for later.
import { Bookmark } from '@lucide/vue'
import { AsyncState, Button, EmptyState, PageHeader } from '@thekestongroup/ui'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PostCard from '../components/PostCard.vue'
import { api, type Post } from '../lib/api'

const { t } = useI18n()

const posts = ref<Post[]>([])
const loading = ref(true)
const loadingMore = ref(false)
const more = ref(true)
const error = ref<string | null>(null)

async function load() {
  loading.value = true
  error.value = null
  try {
    const list = await api.bookmarks()
    posts.value = list
    more.value = list.length >= 30
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
onMounted(load)

async function loadMore() {
  const last = posts.value[posts.value.length - 1]
  if (!last || loadingMore.value || !more.value) return
  loadingMore.value = true
  try {
    const next = await api.bookmarks(last.feedAt ?? last.createdAt)
    posts.value.push(...next)
    more.value = next.length >= 30
  } finally {
    loadingMore.value = false
  }
}

function removePost(id: string) {
  posts.value = posts.value.filter((p) => p.id !== id)
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:gap-6 sm:p-6">
    <PageHeader :title="t('titles.bookmarks')" :description="t('bookmarks.description')" />
    <AsyncState
      :loading="loading"
      :error="error"
      :empty="!posts.length"
      retryable
      @retry="load"
    >
      <template #empty>
        <EmptyState :icon="Bookmark" :title="t('bookmarks.none')" :description="t('bookmarks.noneDescription')" />
      </template>
      <div class="flex flex-col gap-4">
        <PostCard
          v-for="p in posts"
          :key="p.id"
          :post="p"
          @deleted="removePost"
          @unbookmarked="removePost"
        />
        <Button v-if="more" variant="basic" :disabled="loadingMore" class="self-center" @click="loadMore">
          {{ t('common.showMore') }}
        </Button>
      </div>
    </AsyncState>
  </div>
</template>
