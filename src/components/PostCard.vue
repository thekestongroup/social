<script setup lang="ts">
// A post in the feed (or a video or Short): who, when, what, and likes and
// replies.
import { Bookmark, Globe, Heart, Link2, MessageCircle, Pencil, Repeat2, Trash2, Users } from '@lucide/vue'
import { Avatar, Button, Card, ConfirmDialog, Input, InputTextArea, Menu, RelativeTime, Tooltip, formatDateTime, useNotifications, EmojiText } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { api, type Post } from '../lib/api'
import { avatarOf, count, me } from '../lib/session'
import PersonMenu from './PersonMenu.vue'
import Attachments from './Attachments.vue'
import LinkPreview from './LinkPreview.vue'
import Reactions from './Reactions.vue'
import { displayName } from '../lib/nicknames'
import RichText from './RichText.vue'
import { useReposts } from '../lib/reposts'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{
  post: Post
  /** Shown on its own page: no link to itself. */
  standalone?: boolean
  /** Shown under the post it replies to: no "Replying to". */
  inThread?: boolean
  /** Under its video (a video's page): no title or video of its own. */
  underVideo?: boolean
}>()
const emit = defineEmits<{ deleted: [id: string]; unbookmarked: [id: string] }>()
const { notify } = useNotifications()
const reposts = useReposts()

const mine = computed(() => props.post.author.id === me.value?.user.id)
const outsider = computed(() => !props.post.author.personal && props.post.author.organisationId !== me.value?.organisation.id)

// Reactions: on replies (the comments under a post).
function setReactions(r: NonNullable<Post['reactions']>) {
  props.post.reactions = r
}

async function bookmark() {
  const p = props.post
  const on = !p.bookmarked
  p.bookmarked = on
  try {
    const res = await api.bookmark(p.id, on)
    p.bookmarked = res.bookmarked
    if (!res.bookmarked) emit('unbookmarked', p.id)
  } catch {
    p.bookmarked = !on
  }
}

async function like() {
  const p = props.post
  const on = !p.liked
  p.liked = on
  p.likes += on ? 1 : -1
  try {
    Object.assign(p, await api.like(p.id, on))
  } catch {
    p.liked = !on
    p.likes += on ? -1 : 1
  }
}

const confirming = ref(false)
const deleting = ref<'idle' | 'loading'>('idle')
async function remove() {
  deleting.value = 'loading'
  try {
    await api.deletePost(props.post.id)
    emit('deleted', props.post.id)
    notify({ type: 'success', title: t('common.deleted'), compact: true })
  } catch (e) {
    notify({ type: 'error', title: t('common.couldntDelete'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    deleting.value = 'idle'
    confirming.value = false
  }
}

const editing = ref(false)
const savingEdit = ref(false)
const draftBody = ref('')
const draftTitle = ref('')
function tooOld(p: Post) {
  const window = me.value?.can.editWindow ?? 0
  return window > 0 && Date.now() - new Date(p.createdAt).getTime() > window * 1000
}
function startEdit() {
  draftBody.value = props.post.body
  draftTitle.value = props.post.title ?? ''
  editing.value = true
}
function editKey(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.preventDefault()
    editing.value = false
  } else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.isComposing) {
    e.preventDefault()
    void saveEdit()
  }
}
async function saveEdit() {
  if (savingEdit.value) return
  savingEdit.value = true
  try {
    const updated = await api.editPost(props.post.id, draftBody.value, props.post.kind === 'video' ? draftTitle.value : undefined)
    Object.assign(props.post, updated)
    editing.value = false
  } catch (e) {
    notify({ type: 'error', title: t('posts.couldntEdit'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    savingEdit.value = false
  }
}

const more = computed(() => {
  const items: { label: string; icon: typeof Link2; disabled?: boolean; hint?: string; onSelect: () => void | Promise<void> }[] = [
    {
      label: t('posts.copyLink'),
      icon: Link2,
      onSelect: async () => {
        await navigator.clipboard.writeText(`${location.origin}/posts/${props.post.id}`)
        notify({ type: 'success', title: t('posts.linkCopied'), compact: true })
      },
    },
  ]
  if (mine.value && me.value?.can.edit) {
    const old = tooOld(props.post)
    items.push({
      label: t('posts.edit'),
      icon: Pencil,
      disabled: old,
      hint: old ? t('posts.tooOld') : undefined,
      onSelect: startEdit,
    })
  }
  if (mine.value) items.push({ label: t('common.delete'), icon: Trash2, onSelect: () => { confirming.value = true } })
  return items
})

// Anywhere on the card (but its links, buttons and media) opens the post and
// its replies. The time is the keyboard's way there.
const router = useRouter()
function open(e: MouseEvent) {
  if (props.standalone || e.defaultPrevented) return
  const at = e.target as Element | null
  if (at?.closest('a, button, input, textarea, select, label, video, audio, [role="button"], [role="menuitem"], [contenteditable="true"], [data-no-open]')) return
  if (window.getSelection()?.toString()) return
  const to = `/posts/${props.post.id}`
  if (e.metaKey || e.ctrlKey) window.open(to, '_blank')
  else void router.push(to)
}
</script>

<template>
  <!-- Like, reply and reactions sit in the card's footer, under a line
       right across. Its sides are 8px less than the body's so the ghost
       buttons' icons line up with the text above. -->
  <Card as="article" padding="md" :ui="{ footer: 'justify-start gap-1 px-2 py-2 sm:px-4 sm:py-2' }" :class="!standalone && 'cursor-pointer'" @click="open">
    <div class="flex flex-col gap-3">
      <p v-if="post.repostedBy?.length" class="-mb-1 flex items-center gap-1.5 text-sm font-bold text-ink/65">
        <Repeat2 class="size-4" aria-hidden="true" /> {{ reposts.repostedBy(post) }}
      </p>
      <header class="flex items-start gap-3">
        <PersonMenu :user="post.author" as="div" class="shrink-0">
          <RouterLink :to="`/directory/${post.author.id}`" class="block rounded-full focus-visible:outline-2 focus-visible:outline-focus">
            <Avatar :user="avatarOf(post.author)" size="md" decorative />
            <span class="sr-only">{{ displayName(post.author) }}</span>
          </RouterLink>
        </PersonMenu>
        <div class="flex min-w-0 flex-1 flex-col">
          <p class="flex flex-wrap items-baseline gap-x-1.5">
            <PersonMenu :user="post.author"><RouterLink :to="`/directory/${post.author.id}`" class="font-bold hover:underline focus-visible:outline-2 focus-visible:outline-focus"><EmojiText :text="displayName(post.author) ?? ''" :jumbo="false" /></RouterLink></PersonMenu>
            <span v-if="outsider" class="text-sm text-ink/65"><EmojiText :text="post.author.organisation ?? ''" :jumbo="false" /></span>
          </p>
          <p class="flex items-center gap-1.5 text-sm text-ink/65">
            <RouterLink v-if="!standalone" :to="`/posts/${post.id}`" class="hover:underline focus-visible:outline-2 focus-visible:outline-focus">
              <RelativeTime :date="post.createdAt" />
            </RouterLink>
            <RelativeTime v-else :date="post.createdAt" />
            <Tooltip v-if="post.editedAt" :text="t('posts.editedAt', { time: formatDateTime(post.editedAt) })">
              <span tabindex="0" class="cursor-default" :title="t('posts.editedAt', { time: formatDateTime(post.editedAt) })">{{ t('messages.edited') }}</span>
            </Tooltip>
            <Tooltip :text="post.public ? t('posts.publicHint') : t('posts.organisationHint', { organisation: me?.organisation.name ?? '' })">
              <component :is="post.public ? Globe : Users" class="size-3.5" :aria-label="post.public ? t('home.public') : t('posts.organisationOnly')" />
            </Tooltip>
          </p>
        </div>
        <Menu :items="more" :label="t('posts.more')" size="sm" />
      </header>

      <p v-if="post.replyTo && !inThread" class="text-sm text-ink/65">
        <i18n-t v-if="post.replyingTo" keypath="posts.replyingTo" scope="global">
          <template #name>
            <RouterLink :to="`/posts/${post.replyTo}`" class="text-accent-fg hover:underline focus-visible:outline-2 focus-visible:outline-focus">{{
              post.replyingTo.handle ? `@${post.replyingTo.handle}` : displayName(post.replyingTo)
            }}</RouterLink>
          </template>
        </i18n-t>
        <template v-else>{{ t('posts.replyingToHidden') }}</template>
      </p>
      <form v-if="editing" class="flex flex-col gap-2" @click.stop @submit.prevent="saveEdit">
        <Input v-if="post.kind === 'video'" v-model="draftTitle" :label="t('posts.titleLabel')" :max-length="150" />
        <InputTextArea v-model="draftBody" :label="t('posts.editLabel')" hide-label :rows="3" :max-length="2000" @keydown="editKey" />
        <div class="flex justify-end gap-2">
          <Button size="sm" type="button" @click="editing = false">{{ t('common.cancel') }}</Button>
          <Button size="sm" variant="primary" type="submit" :disabled="savingEdit">{{ t('common.save') }}</Button>
        </div>
      </form>
      <template v-else>
        <h2 v-if="post.title && !underVideo" class="text-lg font-bold"><RichText :text="post.title" :mentions="post.mentions" /></h2>
        <p v-if="post.body" class="break-words whitespace-pre-wrap"><RichText :text="post.body" :mentions="post.mentions" /></p>
        <LinkPreview v-if="post.body && !underVideo" :text="post.body" />
      </template>
      <Attachments v-if="!underVideo" :items="post.attachments" />
    </div>
    <template #footer>
      <Button variant="ghost" size="sm" :aria-pressed="post.liked" :class="post.liked && 'text-red-fg'" @click="like">
        <Heart class="size-4" :fill="post.liked ? 'currentColor' : 'none'" aria-hidden="true" />
        {{ count(post.likes) }} <span class="sr-only">{{ t('posts.likes', post.likes) }}</span>
      </Button>
      <Button
        v-if="reposts.canRepost(post) || post.reposts"
        variant="ghost"
        size="sm"
        :disabled="!reposts.canRepost(post)"
        :aria-pressed="reposts.canRepost(post) ? post.reposted : undefined"
        :class="post.reposted && 'text-green-fg'"
        @click.stop="reposts.toggle(post)"
      >
        <Repeat2 class="size-4" aria-hidden="true" />
        {{ count(post.reposts) }} <span class="sr-only">{{ t('posts.reposts', post.reposts) }}. {{ post.reposted ? t('posts.undoRepost') : t('posts.repost') }}</span>
      </Button>
      <Button v-if="!standalone" variant="ghost" size="sm" :as="RouterLink" :to="`/posts/${post.id}`">
        <MessageCircle class="size-4" aria-hidden="true" />
        <template v-if="post.replies">{{ t('posts.replyCount', { n: count(post.replies) }, post.replies) }}</template>
        <template v-else>{{ t('posts.reply') }}</template>
      </Button>
      <Reactions
        v-if="post.replyTo"
        :reactions="post.reactions ?? []"
        :react="(emoji, on) => api.reactToPost(post.id, emoji, on)"
        @update:reactions="setReactions"
      />
      <Button
        variant="ghost"
        size="sm"
        class="ml-auto"
        :class="post.bookmarked && 'text-accent-fg'"
        :aria-pressed="!!post.bookmarked"
        :aria-label="post.bookmarked ? t('posts.removeBookmark') : t('posts.bookmark')"
        @click.stop="bookmark"
      >
        <Bookmark class="size-4" :fill="post.bookmarked ? 'currentColor' : 'none'" aria-hidden="true" />
      </Button>
    </template>
    <ConfirmDialog
      v-model:open="confirming"
      :title="t('posts.deleteTitle')"
      :description="t('posts.deleteDescription')"
      :confirm-label="t('common.delete')"
      danger
      :status="deleting"
      @confirm="remove"
    />
  </Card>
</template>
