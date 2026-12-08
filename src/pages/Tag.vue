<script setup lang="ts">
// A hashtag: the posts with it, newest first.
import { PageHeader } from '@thekestongroup/ui'
import PostFeed from '../components/PostFeed.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
defineProps<{ tag: string }>()
</script>

<template>
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:p-6">
    <PageHeader :title="`#${tag}`" :description="t('tags.description')" />
    <PostFeed kind="post" :tag="tag.toLowerCase()" :empty-title="t('tags.none', { tag: `#${tag}` })" />
  </div>
</template>
