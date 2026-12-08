<script setup lang="ts">
import { Bookmark, Share2, ThumbsUp } from '@lucide/vue'
import { Avatar, Button, Card, EmptyState, PageSection, relativeTime, useNotifications } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import MediaTile from '../components/MediaTile.vue'
import { avatarOf, count, person, video, visibleVideos } from '../mock'

const props = defineProps<{ id: string }>()
const { notify } = useNotifications()
// Only what this account may see: an organisation may limit video.
const v = computed(() => visibleVideos().find((x) => x.id === props.id) && video(props.id))
const next = computed(() => visibleVideos().filter((x) => x.id !== props.id).slice(0, 5))
const following = ref(false)
const liked = ref(false)
</script>

<template>
  <PageSection v-if="v" padding="sm" as="div">
    <div class="grid gap-6 xl:grid-cols-[minmax(0,1fr)_22rem]">
      <div class="flex flex-col gap-4">
        <MediaTile :media="{ kind: 'video', tone: v.tone, duration: v.duration }" :label="v.title" />
        <h1 class="text-xl font-bold">{{ v.title }}</h1>
        <div class="flex flex-wrap items-center gap-3">
          <Avatar :user="avatarOf(v.channel)" size="md" decorative />
          <RouterLink :to="`/people/${v.channel}`" class="flex flex-col hover:underline">
            <span class="font-bold">{{ person(v.channel).name }}</span>
            <span v-if="person(v.channel).followers" class="text-sm text-ink/65">{{ count(person(v.channel).followers!) }} followers</span>
          </RouterLink>
          <Button :variant="following ? 'basic' : 'primary'" @click="following = !following">{{ following ? 'Following' : 'Follow' }}</Button>
          <div class="ml-auto flex gap-2">
            <Button :aria-pressed="liked" :class="liked && 'text-accent-fg'" @click="liked = !liked"><ThumbsUp class="size-4" aria-hidden="true" /> Like</Button>
            <Button @click="notify({ type: 'success', title: 'Link copied', compact: true })"><Share2 class="size-4" aria-hidden="true" /> Share</Button>
            <Button square aria-label="Save"><Bookmark class="size-4" aria-hidden="true" /></Button>
          </div>
        </div>
        <Card padding="md">
          <p class="text-sm font-bold">{{ count(v.views) }} views · {{ relativeTime(v.at) }}</p>
          <p class="text-sm">{{ v.description }}</p>
        </Card>
      </div>
      <aside class="flex flex-col gap-3">
        <h2 class="font-bold">Up next</h2>
        <RouterLink v-for="n in next" :key="n.id" :to="`/watch/${n.id}`" class="group flex gap-3 rounded-lg focus-visible:outline-2 focus-visible:outline-focus">
          <MediaTile :media="{ kind: 'video', tone: n.tone, duration: n.duration }" :label="n.title" class="w-40 shrink-0" />
          <span class="flex min-w-0 flex-col text-sm">
            <span class="line-clamp-2 font-bold group-hover:underline">{{ n.title }}</span>
            <span class="text-ink/65">{{ person(n.channel).name }}</span>
            <span class="text-ink/65">{{ count(n.views) }} views</span>
          </span>
        </RouterLink>
      </aside>
    </div>
  </PageSection>
  <PageSection v-else padding="sm" as="div">
    <EmptyState title="You can’t watch this video" description="It isn’t available with this account." />
  </PageSection>
</template>
