<script setup lang="ts">
import { MessageSquare } from '@lucide/vue'
import { Avatar, Button, Card, EmptyState, PageSection, SummaryList, Tabs } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import MediaTile from '../components/MediaTile.vue'
import PostList from '../components/PostList.vue'
import { account, avatarOf, count, person, posts, visibleVideos } from '../mock'

const props = defineProps<{ id: string }>()
const p = computed(() => person(props.id))
const work = computed(() => account.value === 'work')
const theirs = computed(() => posts.filter((x) => x.author === props.id && x.account === account.value))
const media = computed(() => theirs.value.filter((x) => x.media))
const theirVideos = computed(() => visibleVideos().filter((v) => v.channel === props.id))
const tab = ref('posts')
const tabs = computed(() =>
  work.value
    ? [{ value: 'posts', label: 'Posts' }, { value: 'videos', label: 'Videos' }]
    : [{ value: 'posts', label: 'Posts' }, { value: 'photos', label: 'Photos' }, { value: 'videos', label: 'Videos' }],
)
const following = ref(false)
</script>

<template>
  <div>
    <PageSection padding="sm" width="wide" as="div">
      <Card padding="none" class="overflow-hidden">
        <div :class="['h-28 bg-linear-to-br', p.tone]" />
        <div class="flex flex-wrap items-end gap-4 px-5 pb-5">
          <Avatar :user="avatarOf(p.id)" size="xl" decorative class="-mt-10 ring-4 ring-surface" />
          <div class="flex min-w-0 flex-1 flex-col gap-1 pt-3">
            <h1 class="text-2xl font-bold">{{ p.name }}</h1>
            <p class="text-ink/65">{{ work ? `${p.role} · ${p.team}` : `@${p.handle}` }}</p>
          </div>
          <div class="flex gap-2">
            <Button v-if="p.id === 'me'">Edit profile</Button>
            <template v-else>
              <Button v-if="!work" :variant="following ? 'basic' : 'primary'" @click="following = !following">{{ following ? 'Following' : 'Follow' }}</Button>
              <Button :variant="work ? 'primary' : 'basic'" :as="RouterLink" to="/messages"><MessageSquare class="size-4" aria-hidden="true" /> Message</Button>
            </template>
          </div>
        </div>
        <div class="flex flex-col gap-3 border-t border-ink/10 px-5 py-4">
          <p class="max-w-prose">{{ p.about }}</p>
          <p v-if="!work && p.followers !== undefined" class="flex gap-4 text-sm">
            <span><b>{{ count(p.followers) }}</b> followers</span><span><b>{{ count(p.following ?? 0) }}</b> following</span>
          </p>
        </div>
      </Card>
    </PageSection>
    <PageSection padding="sm" width="wide" as="div">
      <div :class="['grid gap-6', work && 'lg:grid-cols-[18rem_minmax(0,1fr)]']">
        <Card v-if="work" title="About" :heading-level="2" padding="md" class="self-start">
          <SummaryList :items="[{ label: 'Team', value: p.team ?? '' }, { label: 'Office', value: p.location ?? '' }]" />
        </Card>
        <Tabs v-model="tab" :tabs="tabs" label="Profile">
          <template #posts>
            <div class="flex max-w-3xl flex-col gap-4 pt-4">
              <EmptyState v-if="!theirs.length" title="No posts yet" />
              <PostList v-else :posts="theirs" />
            </div>
          </template>
          <template #photos>
            <EmptyState v-if="!media.length" title="No photos yet" class="pt-4" />
            <div v-else class="grid grid-cols-3 gap-1 pt-4">
              <MediaTile v-for="m in media" :key="m.id" :media="m.media!" ratio="aspect-square" />
            </div>
          </template>
          <template #videos>
            <EmptyState v-if="!theirVideos.length" title="No videos yet" class="pt-4" />
            <ul v-else class="grid gap-4 pt-4 sm:grid-cols-2 xl:grid-cols-3">
              <li v-for="v in theirVideos" :key="v.id">
                <RouterLink :to="`/watch/${v.id}`" class="group flex flex-col gap-2">
                  <MediaTile :media="{ kind: 'video', tone: v.tone, duration: v.duration }" :label="v.title" />
                  <span class="line-clamp-2 font-bold group-hover:underline">{{ v.title }}</span>
                </RouterLink>
              </li>
            </ul>
          </template>
        </Tabs>
      </div>
    </PageSection>
  </div>
</template>
