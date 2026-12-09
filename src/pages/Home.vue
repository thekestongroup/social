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

const { t } = useI18n()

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
const placeholder = computed(() =>
  me.value?.organisation.personal ? t('home.placeholderPersonal') : t('home.placeholder', { organisation: me.value?.organisation.name ?? '' }),
)
</script>

<template>
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:p-6">
    <h1 tabindex="-1" class="text-2xl font-bold outline-none">{{ t('titles.home') }}</h1>
    <Card padding="md">
      <Composer draft-key="post" :label="t('home.newPost')" :placeholder="placeholder" :submit-label="t('home.post')" :max-length="2000" :allow="['image', 'gif']" :send="post">
        <template #actions>
          <Switch v-if="canChoose" v-model="everyone" :label="t('home.public')" :description="t('home.publicDescription')" />
        </template>
      </Composer>
    </Card>
    <Tabs
      v-model="tab"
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
