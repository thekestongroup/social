<script setup lang="ts">
import { CalendarDays, Radio, Volume2 } from '@lucide/vue'
import { Avatar, AvatarGroup, Button, Card, PageHeader, PageSection, SegmentedControl } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import PostComposer from '../components/PostComposer.vue'
import PostList from '../components/PostList.vue'
import { account, avatarOf, people, person, policy, posts, spaces, videos, visibleVideos } from '../mock'

const work = computed(() => account.value === 'work')
const show = ref<'foryou' | 'following'>('foryou')

const feed = computed(() => {
  // An organisation account sees its own posts, plus public ones if it allows them.
  let list = posts.filter((p) => p.account === account.value || (work.value && policy.public && p.account === 'personal' && p.author !== 'me' && !p.space))
  if (work.value && !policy.posts) list = list.filter((p) => p.announcement)
  if (!work.value && show.value === 'following') list = list.filter((p) => p.following)
  return [...list].sort((a, b) => Number(!!b.pinned) - Number(!!a.pinned))
})

// Personal: who's talking in voice channels now, and live videos.
const inCall = computed(() =>
  spaces
    .filter((s) => s.account === account.value && s.joined)
    .flatMap((s) => s.channels.filter((c) => c.kind === 'voice' && c.inCall?.length).map((c) => ({ space: s, channel: c }))),
)
const live = computed(() => videos.filter((v) => v.live))
const suggested = ['maya', 'nina']
const events = [
  { id: 'e1', title: 'Friday 5k', when: 'Fri 12:15', where: 'Reception, Manchester' },
  { id: 'e2', title: 'All-hands', when: 'Tue 16:00', where: 'Town hall' },
]
const guides = computed(() => visibleVideos().filter((v) => v.category === 'guide').slice(0, 2))
const hello = ['tom', 'aisha']
</script>

<template>
  <div>
    <PageSection padding="sm" as="div">
      <PageHeader :title="work ? 'Example Ltd' : 'Home'" :description="work ? 'What’s happening across the organisation.' : undefined" />
    </PageSection>
    <PageSection padding="sm" as="div">
      <div class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
        <div class="flex flex-col gap-4">
          <PostComposer v-if="!work || policy.posts" />
          <SegmentedControl
            v-if="!work"
            v-model="show"
            label="Show"
            hide-label
            size="sm"
            class="self-start"
            :options="[{ label: 'For you', value: 'foryou' }, { label: 'Following', value: 'following' }]"
          />
          <PostList :posts="feed" />
        </div>

        <aside class="flex flex-col gap-4">
          <template v-if="!work">
            <Card v-if="inCall.length || live.length" title="Live now" :heading-level="2" padding="md">
              <ul class="flex flex-col gap-3">
                <li v-for="v in live" :key="v.id">
                  <RouterLink :to="`/watch/${v.id}`" class="flex items-center gap-3 rounded-lg hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus">
                    <span class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-red text-white"><Radio class="size-4" aria-hidden="true" /></span>
                    <span class="flex min-w-0 flex-col text-sm"><span class="truncate font-bold">{{ v.title }}</span><span class="text-ink/65">{{ person(v.channel).name }} · live</span></span>
                  </RouterLink>
                </li>
                <li v-for="c in inCall" :key="c.space.id + c.channel.id">
                  <RouterLink :to="`/spaces/${c.space.id}`" class="flex items-center gap-3 rounded-lg hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus">
                    <span class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-surface-muted"><Volume2 class="size-4" aria-hidden="true" /></span>
                    <span class="flex min-w-0 flex-1 flex-col text-sm"><span class="truncate font-bold">{{ c.channel.name }}</span><span class="truncate text-ink/65">{{ c.space.name }}</span></span>
                    <AvatarGroup :users="c.channel.inCall!.map(avatarOf)" size="xs" :max="3" />
                  </RouterLink>
                </li>
              </ul>
            </Card>
            <Card title="Who to follow" :heading-level="2" padding="md">
              <ul class="flex flex-col gap-3">
                <li v-for="id in suggested" :key="id" class="flex items-center gap-3">
                  <Avatar :user="avatarOf(id)" size="sm" decorative />
                  <RouterLink :to="`/people/${id}`" class="flex min-w-0 flex-1 flex-col text-sm hover:underline">
                    <span class="truncate font-bold">{{ people[id]!.name }}</span><span class="truncate text-ink/65">@{{ people[id]!.handle }}</span>
                  </RouterLink>
                  <Button size="sm">Follow</Button>
                </li>
              </ul>
            </Card>
          </template>
          <template v-else>
            <Card title="Coming up" :heading-level="2" padding="md">
              <ul class="flex flex-col gap-3">
                <li v-for="e in events" :key="e.id" class="flex gap-3">
                  <span class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-surface-muted"><CalendarDays class="size-4" aria-hidden="true" /></span>
                  <span class="flex flex-col text-sm"><span class="font-bold">{{ e.title }}</span><span class="text-ink/65">{{ e.when }} · {{ e.where }}</span></span>
                </li>
              </ul>
            </Card>
            <Card v-if="guides.length" title="Guides" description="From The Keston Group." :heading-level="2" padding="md">
              <ul class="flex flex-col gap-3">
                <li v-for="g in guides" :key="g.id">
                  <RouterLink :to="`/watch/${g.id}`" class="flex items-center gap-3 rounded-lg hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus">
                    <span :class="['h-10 w-16 shrink-0 rounded bg-linear-to-br', g.tone]" />
                    <span class="flex min-w-0 flex-col text-sm"><span class="line-clamp-2 font-bold">{{ g.title }}</span><span class="text-ink/65">{{ g.duration }}</span></span>
                  </RouterLink>
                </li>
              </ul>
            </Card>
            <Card title="Say hello" description="New at Example Ltd." :heading-level="2" padding="md">
              <ul class="flex flex-col gap-3">
                <li v-for="id in hello" :key="id">
                  <RouterLink :to="`/people/${id}`" class="flex items-center gap-3 rounded-lg hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus">
                    <Avatar :user="avatarOf(id)" size="sm" decorative />
                    <span class="flex flex-col text-sm"><span class="font-bold">{{ people[id]!.name }}</span><span class="text-ink/65">{{ people[id]!.role }}</span></span>
                  </RouterLink>
                </li>
              </ul>
            </Card>
          </template>
        </aside>
      </div>
    </PageSection>
  </div>
</template>
