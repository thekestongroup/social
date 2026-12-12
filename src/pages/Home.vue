<script setup lang="ts">
// Home: the feed. Write a post, then everything you can see, or just the
// people you follow.
import { Card, Switch, Tabs, useNotifications } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import Composer from '../components/Composer.vue'
import PostFeed from '../components/PostFeed.vue'
import { api, type Attachment } from '../lib/api'
import { me } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t, tm, rt } = useI18n()

const { notify } = useNotifications()
const tab = ref('all')
const feed = ref<InstanceType<typeof PostFeed>>()

// An organisation's people post to the organisation, or to everyone too if
// it allows public posts. Personal accounts' posts are always public.
const canChoose = computed(() => !!me.value && !me.value.organisation.personal && me.value.can.public)
const everyone = ref(false)

async function post(body: string, attachments: Attachment[]) {
  const p = await api.createPost({ kind: 'post', body, attachments, public: everyone.value })
  feed.value?.add(p)
  notify({ type: 'success', title: t('home.posted'), compact: true })
}
// A greeting in place of "Home": by the time of day (and Fridays), with
// your first name, one picked at random each visit. Screen readers still
// hear "Home", the page's name.
type Greetings = Record<'morning' | 'afternoon' | 'evening' | 'night' | 'anytime' | 'friday', string[]>
const pick = Math.random()
const greeting = computed(() => {
  const name = me.value?.user.name.trim().split(/\s+/)[0]
  if (!name) return t('titles.home')
  const g = tm('home.greetings') as unknown as Greetings
  const now = new Date()
  const hour = now.getHours()
  const time = hour >= 5 && hour < 12 ? 'morning' : hour >= 12 && hour < 17 ? 'afternoon' : hour >= 17 && hour < 22 ? 'evening' : 'night'
  const pool = [...g[time], ...g.anytime, ...(now.getDay() === 5 ? g.friday : [])]
  return rt(pool[Math.floor(pick * pool.length)]!, { name })
})

const placeholder = computed(() =>
  me.value?.organisation.personal ? t('home.placeholderPersonal') : t('home.placeholder', { organisation: me.value?.organisation.name ?? '' }),
)
</script>

<template>
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:p-6">
    <h1 tabindex="-1" class="text-2xl font-bold outline-none">
      <span class="sr-only">{{ t('titles.home') }}</span>
      <span aria-hidden="true">{{ greeting }}</span>
    </h1>
    <Card padding="md">
      <Composer draft-key="post" :label="t('home.newPost')" :placeholder="placeholder" :submit-label="t('home.post')" :max-length="2000" :allow="['image', 'gif']" :send="post">
        <template #actions>
          <Switch v-if="canChoose" v-model="everyone" :label="t('home.public')" :description="t('home.publicDescription')" />
        </template>
      </Composer>
    </Card>
    <!-- In the middle, each its own width; on a phone the line runs edge to edge. -->
    <Tabs
      v-model="tab"
      centered
      bleed
      :label="t('home.whichPosts')"
      :tabs="[
        { value: 'all', label: t('home.forYou') },
        { value: 'following', label: t('home.following') },
      ]"
    />
    <PostFeed
      ref="feed"
      kind="post"
      :following="tab === 'following'"
      :empty-title="tab === 'following' ? t('home.noFollowingPosts') : t('home.noPosts')"
      :empty-description="tab === 'following' ? t('home.noFollowingPostsDescription') : t('home.noPostsDescription')"
    />
  </div>
</template>
