<script setup lang="ts">
import { Clapperboard, ImagePlus, Video } from '@lucide/vue'
import { Avatar, Button, Card, InputTextArea, Select, useNotifications } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { account, avatarOf, posts, spaces } from '../mock'

const { notify } = useNotifications()
const body = ref('')
const audience = ref<string>('everyone')

// Personal: everyone, followers, or a server you're in. Work: the whole
// organisation (only if you can post announcements) or one of your spaces.
const audiences = computed(() =>
  account.value === 'personal'
    ? [{ label: 'Everyone', value: 'everyone' }, { label: 'Followers', value: 'followers' }, { label: 'Close friends', value: 'friends' },
       ...spaces.filter((s) => s.account === 'personal' && s.joined).map((s) => ({ label: s.name, value: s.id }))]
    : [{ label: 'Everyone at Example Ltd', value: 'everyone' }, ...spaces.filter((s) => s.account === 'work' && s.joined && !s.official).map((s) => ({ label: s.name, value: s.id }))],
)

function post() {
  if (!body.value.trim()) return
  const s = spaces.find((x) => x.id === audience.value)
  posts.unshift({ id: crypto.randomUUID(), account: account.value, author: 'me', space: s?.id, body: body.value.trim(), at: new Date(), likes: 0, liked: false, saved: false, following: true, comments: [] })
  body.value = ''
  notify({ type: 'success', title: 'Posted', compact: true })
}
</script>

<template>
  <Card padding="md">
    <form class="flex gap-3" @submit.prevent="post">
      <Avatar :user="avatarOf('me')" size="md" decorative class="max-sm:hidden" />
      <div class="flex min-w-0 flex-1 flex-col gap-3">
        <InputTextArea v-model="body" label="New post" hide-label :placeholder="account === 'work' ? 'Share something with Example Ltd…' : 'What’s new?'" :max-length="2000" />
        <div class="flex flex-wrap items-center gap-2">
          <Button variant="ghost" size="sm" square aria-label="Add photos"><ImagePlus class="size-4" aria-hidden="true" /></Button>
          <Button variant="ghost" size="sm" square aria-label="Add a video"><Video class="size-4" aria-hidden="true" /></Button>
          <Button v-if="account === 'personal'" variant="ghost" size="sm" square aria-label="Record a Short"><Clapperboard class="size-4" aria-hidden="true" /></Button>
          <div class="ml-auto flex items-center gap-2">
            <Select v-model="audience" label="Who can see this" hide-label :options="audiences" class="w-52" />
            <Button type="submit" variant="primary" :disabled="!body.trim()">Post</Button>
          </div>
        </div>
      </div>
    </form>
  </Card>
</template>
