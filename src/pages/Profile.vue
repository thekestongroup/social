<script setup lang="ts">
// Someone's profile: who they are, following them, messaging them, and
// their posts.
import { AtSign, Ban, Mail, MessageCircle, Pencil, ShieldOff, UserCheck, UserPlus } from '@lucide/vue'
import { AsyncState, Avatar, Button, Menu, Popover, Tabs, useNotifications, EmojiText, type MenuItem } from '@thekestongroup/ui'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import PostFeed from '../components/PostFeed.vue'
import PresenceDot from '../components/PresenceDot.vue'
import PresenceText from '../components/PresenceText.vue'
import { watchPresence } from '../lib/presence'
import { api, type Person, type PostKind } from '../lib/api'
import { avatarOf, count, loadChats, me } from '../lib/session'
import { displayName, nicknames } from '../lib/nicknames'
import { nameSomeone } from '../lib/people'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{ id: string }>()
const router = useRouter()
const { notify } = useNotifications()
const person = ref<Person>()
const loading = ref(true)
const error = ref<string | null>(null)
const tab = ref<PostKind>('post')
const isMe = computed(() => props.id === me.value?.user.id)

async function load() {
  error.value = null
  try {
    person.value = await api.person(props.id)
    if (!isMe.value) watchPresence([props.id])
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
function onBlockedEvent(e: Event) {
  const detail = (e as CustomEvent<{ id: string; blocked: boolean }>).detail
  if (detail?.id === props.id && person.value) {
    person.value.blocked = detail.blocked
    if (detail.blocked) {
      person.value.follows.followed = false
      person.value.canMessage = false
    } else {
      void load()
    }
  }
}
onMounted(() => {
  void load()
  window.addEventListener('social:blocked', onBlockedEvent)
})
onUnmounted(() => {
  window.removeEventListener('social:blocked', onBlockedEvent)
})

const blocking = ref(false)
async function toggleBlock(on: boolean) {
  if (!person.value || blocking.value) return
  blocking.value = true
  try {
    await api.block(props.id, on)
    await load()
    notify({
      type: 'success',
      title: on
        ? t('people.blockedToast', { name: displayName(person.value.user) ?? person.value.user.name })
        : t('people.unblockedToast', { name: displayName(person.value.user) ?? person.value.user.name }),
      compact: true,
    })
  } catch (e) {
    notify({ type: 'error', title: t('people.couldntBlock'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    blocking.value = false
  }
}

async function follow() {
  if (!person.value) return
  person.value.follows = await api.follow(props.id, !person.value.follows.followed)
}

// Your nickname for them: only you see it, in every Keston app.
const nickname = computed(() => nicknames.value[props.id] ?? '')
// Their ⋯ menu (top right): your nickname for them, their @username.
const more = computed<MenuItem[]>(() => {
  const u = person.value?.user
  if (!u || isMe.value) return []
  const list: MenuItem[] = [{ label: nickname.value ? t('profile.changeNickname') : t('profile.setNickname'), icon: Pencil, onSelect: () => nameSomeone(u) }]
  if (u.handle) list.push({ label: t('people.copyHandle'), icon: AtSign, onSelect: () => void copyHandle(u.handle!) })
  list.push(
    person.value?.blocked
      ? { label: t('people.unblock'), icon: ShieldOff, onSelect: () => void toggleBlock(false) }
      : { label: t('people.block'), icon: Ban, onSelect: () => void toggleBlock(true) },
  )
  return list
})
async function copyHandle(handle: string) {
  try {
    await navigator.clipboard.writeText(`@${handle}`)
    notify({ type: 'success', title: t('people.handleCopied') })
  } catch {
    notify({ type: 'error', title: t('messages.couldntCopy') })
  }
}

async function message() {
  try {
    const c = await api.createChat([props.id])
    await loadChats()
    void router.push(`/messages/${c.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('profile.couldntChat'), description: e instanceof Error ? e.message : String(e) })
  }
}
// Following, followers and likes, each count over its name.
const stats = computed(() => {
  const f = person.value?.follows
  if (!f) return []
  return [
    { key: 'following', n: f.following, label: t('profile.statFollowing') },
    { key: 'followers', n: f.followers, label: t('profile.statFollowers', f.followers) },
    { key: 'likes', n: f.likes ?? 0, label: t('profile.statLikes', f.likes ?? 0) },
  ]
})
</script>

<template>
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:gap-6 sm:p-6">
    <AsyncState :loading="loading" :error="error" retryable @retry="load">
      <template v-if="person">
        <!-- Straight on the page (no card), like TikTok's: their picture on
             the left, beside it their name, "@handle · organisation" and their
             counts; the buttons along the bottom. -->
        <div class="flex flex-col gap-4">
          <!-- The picture is as tall as what's beside it. Its dot says if
               they're on; tap it for when they were last on. -->
          <div class="flex items-center gap-4">
            <Popover v-if="!isMe" :ui="{ content: 'px-3 py-2 text-sm' }">
              <button type="button" class="shrink-0 rounded-full focus-visible:outline-2 focus-visible:outline-focus" :aria-label="t('presence.showLabel', { name: displayName(person.user) ?? '' })">
                <PresenceDot :user-id="person.user.id" offline large><Avatar :user="avatarOf(person.user)" size="xl" class="size-24 text-3xl" decorative /></PresenceDot>
              </button>
              <template #content><PresenceText :user-id="person.user.id" /></template>
            </Popover>
            <Avatar v-else :user="avatarOf(person.user)" size="xl" class="size-24 text-3xl" decorative />
            <div class="flex min-w-0 flex-1 flex-col">
              <h1 tabindex="-1" class="text-xl font-bold break-words outline-none"><EmojiText :text="displayName(person.user) ?? ''" :jumbo="false" /></h1>
              <p class="text-sm break-words text-ink/65">
                <template v-if="person.user.handle">@{{ person.user.handle }} · </template>
                {{ person.user.personal ? t('people.personal') : person.user.organisation }}
              </p>
              <!-- Each count over its name. -->
              <dl class="mt-2 flex gap-5">
                <div v-for="stat in stats" :key="stat.key" class="flex flex-col-reverse">
                  <dt class="text-xs text-ink/65">{{ stat.label }}</dt>
                  <dd class="font-bold">{{ count(stat.n) }}</dd>
                </div>
              </dl>
            </div>
            <Menu v-if="more.length" :items="more" :label="t('profile.more')" size="sm" class="self-start" />
          </div>
          <p v-if="nickname || person.user.email" class="flex items-center gap-1.5 text-sm break-all text-ink/65">
            <Mail v-if="person.user.email" class="size-4 shrink-0" aria-hidden="true" />
            <template v-if="person.user.email">{{ person.user.email }}</template>
            <template v-if="nickname && person.user.email"> · </template>
            <template v-if="nickname">{{ t('profile.theirName', { name: person.user.name }) }}</template>
          </p>
          <div v-if="!isMe && person.blocked" class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line bg-surface px-4 py-3">
            <div>
              <p class="text-sm font-medium">{{ t('profile.blockedNotice') }}</p>
              <p class="text-xs text-ink/65">{{ t('profile.blockedDescription') }}</p>
            </div>
            <Button variant="basic" size="sm" :disabled="blocking" @click="toggleBlock(false)">
              <ShieldOff class="size-4" aria-hidden="true" />
              {{ t('people.unblock') }}
            </Button>
          </div>
          <div v-else-if="!isMe" class="flex gap-2">
            <Button :variant="person.follows.followed ? 'basic' : 'primary'" class="flex-1 sm:flex-none" @click="follow">
              <component :is="person.follows.followed ? UserCheck : UserPlus" class="size-4" aria-hidden="true" />
              {{ person.follows.followed ? t('profile.isFollowing') : t('profile.follow') }}
            </Button>
            <Button v-if="person.canMessage" class="flex-1 sm:flex-none" @click="message"><MessageCircle class="size-4" aria-hidden="true" /> {{ t('profile.message') }}</Button>
          </div>
        </div>
        <template v-if="!person.blocked">
          <Tabs
            v-model="tab"
            block
            bleed
            :label="t('profile.theirPosts')"
            :tabs="[
              { value: 'post', label: t('profile.posts') },
              { value: 'video', label: t('titles.videos') },
              { value: 'short', label: t('titles.shorts') },
            ]"
          />
          <PostFeed :kind="tab" :author="id" :empty-title="isMe ? t('profile.youHaventPosted') : t('posts.nothingYet')" />
        </template>
      </template>
    </AsyncState>
  </div>
</template>
