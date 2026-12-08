<script setup lang="ts">
import { Bookmark } from '@lucide/vue'
import { EmptyState, PageHeader, PageSection } from '@thekestongroup/ui'
import { computed } from 'vue'
import PostList from '../components/PostList.vue'
import { account, posts } from '../mock'

const saved = computed(() => posts.filter((p) => p.saved && p.account === account.value))
</script>

<template>
  <div>
    <PageSection padding="sm" width="narrow" as="div">
      <PageHeader title="Saved" description="Posts you’ve saved to come back to. Only you can see this." />
    </PageSection>
    <PageSection padding="sm" width="narrow" as="div">
      <EmptyState v-if="!saved.length" :icon="Bookmark" title="Nothing saved yet" description="Save a post and it’ll be here." />
      <PostList v-else :posts="saved" />
    </PageSection>
  </div>
</template>
