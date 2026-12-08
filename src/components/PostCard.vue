<script setup lang="ts">
import { Bookmark, BookmarkCheck, Flag, Heart, Link2, MessageCircle, Megaphone, Pin, Repeat2 } from '@lucide/vue'
import { Avatar, Badge, Button, Card, Menu, Progress, RelativeTime, useNotifications } from '@thekestongroup/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { account, avatarOf, count, person, space, type Post } from '../mock'
import MediaTile from './MediaTile.vue'

const props = defineProps<{ post: Post; hideSpace?: boolean }>()
const emit = defineEmits<{ comments: [] }>()
const { notify } = useNotifications()

const author = computed(() => person(props.post.author))
const where = computed(() => (props.post.space ? space(props.post.space) : undefined))

function like() {
  props.post.liked = !props.post.liked
  props.post.likes += props.post.liked ? 1 : -1
}
function save() {
  props.post.saved = !props.post.saved
  notify({ type: 'success', title: props.post.saved ? 'Saved' : 'Removed from Saved', compact: true })
}
function markRead() {
  const a = props.post.announcement!
  a.readByMe = true
  a.read += 1
}

const more = computed(() => [
  { label: props.post.saved ? 'Remove from Saved' : 'Save', icon: Bookmark, onSelect: save },
  { label: 'Copy link', icon: Link2, onSelect: () => notify({ type: 'success', title: 'Link copied', compact: true }) },
  {
    label: 'Report',
    icon: Flag,
    onSelect: () =>
      notify({ title: 'Thanks for telling us', description: account.value === 'work' ? 'Your organisation’s admins will look at it.' : 'Our moderators will look at it.' }),
  },
])
</script>

<template>
  <Card as="article" padding="md">
    <div class="flex flex-col gap-4">
      <div v-if="post.pinned" class="-mb-1 flex items-center gap-1.5 text-xs text-ink/65"><Pin class="size-3.5" aria-hidden="true" /> Pinned</div>
      <header class="flex items-start gap-3">
        <Avatar :user="avatarOf(post.author)" size="md" profile />
        <div class="flex min-w-0 flex-1 flex-col">
          <p class="flex flex-wrap items-baseline gap-x-1.5">
            <RouterLink :to="`/people/${author.id}`" class="font-bold hover:underline focus-visible:outline-2 focus-visible:outline-focus">{{ author.name }}</RouterLink>
            <span class="text-sm text-ink/65">{{ author.role ?? `@${author.handle}` }}</span>
          </p>
          <p class="text-sm text-ink/65">
            <template v-if="!hideSpace && where">
              <RouterLink :to="`/spaces/${where.id}`" class="hover:underline focus-visible:outline-2 focus-visible:outline-focus">{{ where.name }}</RouterLink>
              ·
            </template>
            <RelativeTime :date="post.at" />
          </p>
        </div>
        <Button v-if="account === 'personal' && post.author !== 'me' && !post.following" size="sm" @click="post.following = true">Follow</Button>
        <Menu :items="more" label="More for this post" size="sm" />
      </header>

      <div v-if="post.announcement" class="flex flex-col gap-1">
        <Badge color="primary" size="sm" class="self-start"><Megaphone class="size-3" aria-hidden="true" /> Announcement</Badge>
        <h3 class="text-lg font-bold">{{ post.announcement.title }}</h3>
      </div>
      <p class="whitespace-pre-line">{{ post.body }}</p>
      <MediaTile v-if="post.media" :media="post.media" :ratio="post.media.kind === 'photo' ? 'aspect-4/3' : 'aspect-video'" />

      <div v-if="post.announcement" class="flex flex-wrap items-center gap-3 rounded-lg bg-surface-muted p-3">
        <div class="flex min-w-48 flex-1 flex-col gap-1.5">
          <Progress :value="post.announcement.read" :max="post.announcement.ofTotal" label="Read by" />
          <span class="text-xs text-ink/65">Read by {{ post.announcement.read }} of {{ post.announcement.ofTotal }}</span>
        </div>
        <Button v-if="!post.announcement.readByMe" size="sm" variant="primary" @click="markRead">I’ve read this</Button>
        <span v-else class="text-sm text-ink/65">You’ve read this</span>
      </div>

      <footer class="-mx-2 -mb-2 flex items-center gap-1 border-t border-ink/10 pt-2">
        <Button variant="ghost" size="sm" :aria-pressed="post.liked" :class="post.liked && 'text-accent-fg'" @click="like">
          <Heart class="size-4" :fill="post.liked ? 'currentColor' : 'none'" aria-hidden="true" />
          {{ count(post.likes) }} <span class="sr-only">likes</span>
        </Button>
        <Button variant="ghost" size="sm" @click="emit('comments')">
          <MessageCircle class="size-4" aria-hidden="true" />
          {{ post.comments.length || '' }} {{ post.comments.length === 1 ? 'comment' : 'comments' }}
        </Button>
        <Button v-if="account === 'personal'" variant="ghost" size="sm" @click="notify({ type: 'success', title: 'Shared to your followers', compact: true })">
          <Repeat2 class="size-4" aria-hidden="true" /> Share
        </Button>
        <Button variant="ghost" size="sm" square class="ml-auto" :aria-label="post.saved ? 'Remove from Saved' : 'Save'" :aria-pressed="post.saved" @click="save">
          <component :is="post.saved ? BookmarkCheck : Bookmark" class="size-4" aria-hidden="true" />
        </Button>
      </footer>
    </div>
  </Card>
</template>
