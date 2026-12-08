<script setup lang="ts">
import { ref } from 'vue'
import type { Post } from '../mock'
import CommentsSlideover from './CommentsSlideover.vue'
import PostCard from './PostCard.vue'

defineProps<{ posts: Post[]; hideSpace?: boolean }>()
const open = ref(false)
const current = ref<Post>()
</script>

<template>
  <div class="flex flex-col gap-4">
    <PostCard v-for="p in posts" :key="p.id" :post="p" :hide-space="hideSpace" @comments="current = p; open = true" />
  </div>
  <CommentsSlideover v-model:open="open" :post="current" />
</template>
