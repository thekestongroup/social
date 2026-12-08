<script setup lang="ts">
import { Bookmark, Heart, MessageCircle, Music2, Share2 } from '@lucide/vue'
import { Avatar, Button, EmptyState, PageSection } from '@thekestongroup/ui'
import { Clapperboard } from '@lucide/vue'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { account, avatarOf, count, person, policy, shorts } from '../mock'

const allowed = computed(() => account.value === 'personal' || policy.shorts)
</script>

<template>
  <PageSection v-if="!allowed" padding="sm" as="div">
    <EmptyState :icon="Clapperboard" title="Shorts are turned off" description="Example Ltd doesn’t allow Shorts. Switch to your personal account to watch them." />
  </PageSection>
  <!-- One Short per screen, scrolling snaps to the next. -->
  <div v-else class="flex h-[calc(100dvh-3rem)] snap-y snap-mandatory flex-col items-center overflow-y-auto py-4">
    <article v-for="s in shorts" :key="s.id" class="flex h-full shrink-0 snap-center items-end gap-3 py-2" :aria-label="`Short by ${person(s.author).name}`">
      <div :class="['relative flex aspect-9/16 h-full max-h-[calc(100dvh-5rem)] flex-col justify-end overflow-hidden rounded-xl bg-linear-to-br p-4 text-white', s.tone]">
        <div class="absolute inset-0 bg-linear-to-t from-black/60 via-transparent" />
        <div class="relative flex flex-col gap-2">
          <RouterLink :to="`/people/${s.author}`" class="flex items-center gap-2 font-bold hover:underline">
            <Avatar :user="avatarOf(s.author)" size="sm" decorative /> @{{ person(s.author).handle }}
          </RouterLink>
          <p class="text-sm">{{ s.caption }}</p>
          <p class="flex items-center gap-1.5 text-xs"><Music2 class="size-3.5" aria-hidden="true" /> {{ s.sound }}</p>
        </div>
      </div>
      <div class="flex flex-col items-center gap-3 pb-2">
        <div class="flex flex-col items-center gap-1 text-xs">
          <Button square :aria-pressed="s.liked" :aria-label="`Like, ${count(s.likes)} likes`" :class="s.liked && 'text-accent-fg'" @click="s.liked = !s.liked; s.likes += s.liked ? 1 : -1">
            <Heart class="size-5" :fill="s.liked ? 'currentColor' : 'none'" aria-hidden="true" />
          </Button>
          {{ count(s.likes) }}
        </div>
        <div class="flex flex-col items-center gap-1 text-xs">
          <Button square :aria-label="`Comments, ${count(s.comments)}`"><MessageCircle class="size-5" aria-hidden="true" /></Button>
          {{ count(s.comments) }}
        </div>
        <Button square aria-label="Save"><Bookmark class="size-5" aria-hidden="true" /></Button>
        <Button square aria-label="Share"><Share2 class="size-5" aria-hidden="true" /></Button>
      </div>
    </article>
  </div>
</template>
