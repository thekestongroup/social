<script setup lang="ts">
// Someone's profile: who they are, following them, messaging them, and
// their posts.
import { MessageCircle, Pencil, UserCheck, UserPlus } from '@lucide/vue'
import { AsyncState, Avatar, Button, Input, Slideover, Tabs, useNotifications, EmojiText } from '@thekestongroup/ui'
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import PostFeed from '../components/PostFeed.vue'
import PresenceDot from '../components/PresenceDot.vue'
import PresenceText from '../components/PresenceText.vue'
import { watchPresence } from '../lib/presence'
import { api, type Person, type PostKind } from '../lib/api'
import { avatarOf, count, loadChats, me } from '../lib/session'
import { displayName, nicknames, setNickname } from '../lib/nicknames'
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
onMounted(load)

async function follow() {
  if (!person.value) return
  person.value.follows = await api.follow(props.id, !person.value.follows.followed)
}

// Your nickname for them: only you see it, in every Keston app.
const nickname = computed(() => nicknames.value[props.id] ?? '')
const naming = ref(false)
const draft = ref('')
const saving = ref<'idle' | 'loading'>('idle')
function startNaming() {
  draft.value = nickname.value
  naming.value = true
}
async function saveNickname(value = draft.value) {
  saving.value = 'loading'
  try {
    await setNickname(props.id, value.trim())
    naming.value = false
  } catch (e) {
    notify({ type: 'error', title: t('profile.couldntNickname'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    saving.value = 'idle'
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
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:p-6">
    <AsyncState :loading="loading" :error="error" retryable @retry="load">
      <template v-if="person">
        <!-- Straight on the page (no card), like TikTok's: their picture on
             the left, beside it their name, "@handle · organisation" and their
             counts; the buttons along the bottom. -->
        <div class="flex flex-col gap-4">
          <div class="flex items-start gap-4">
            <PresenceDot :user-id="isMe ? undefined : person.user.id"><Avatar :user="avatarOf(person.user)" size="xl" decorative /></PresenceDot>
            <div class="flex min-w-0 flex-1 flex-col gap-1">
              <h1 tabindex="-1" class="text-2xl font-bold break-words outline-none"><EmojiText :text="displayName(person.user) ?? ''" :jumbo="false" /></h1>
              <p class="text-sm break-words text-ink/65">
                <template v-if="person.user.handle">@{{ person.user.handle }} · </template>
                {{ person.user.personal ? t('people.personal') : person.user.organisation }}
              </p>
              <!-- Each count over its name. -->
              <dl class="my-1 flex gap-6">
                <div v-for="stat in stats" :key="stat.key" class="flex flex-col-reverse">
                  <dt class="text-sm text-ink/65">{{ stat.label }}</dt>
                  <dd class="text-lg font-bold">{{ count(stat.n) }}</dd>
                </div>
              </dl>
              <p v-if="nickname || person.user.email" class="text-sm break-words text-ink/65">
                <template v-if="nickname">{{ t('profile.theirName', { name: person.user.name }) }}</template>
                <template v-if="nickname && person.user.email"> · </template>
                <template v-if="person.user.email">{{ person.user.email }}</template>
              </p>
              <PresenceText v-if="!isMe" :user-id="person.user.id" class="text-sm text-ink/65" />
            </div>
          </div>
          <div v-if="!isMe" class="flex gap-2">
            <Button :variant="person.follows.followed ? 'basic' : 'primary'" class="flex-1 sm:flex-none" @click="follow">
              <component :is="person.follows.followed ? UserCheck : UserPlus" class="size-4" aria-hidden="true" />
              {{ person.follows.followed ? t('profile.isFollowing') : t('profile.follow') }}
            </Button>
            <Button v-if="person.canMessage" class="flex-1 sm:flex-none" @click="message"><MessageCircle class="size-4" aria-hidden="true" /> {{ t('profile.message') }}</Button>
            <Button variant="ghost" square :aria-label="nickname ? t('profile.changeNickname') : t('profile.setNickname')" @click="startNaming">
              <Pencil class="size-4" aria-hidden="true" />
            </Button>
          </div>
        </div>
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
 <Slideover v-model:open="naming" initial-focus="auto" :title="t('profile.nicknameFor', { name: person.user.name })">
          <template #body>
            <form id="nickname" @submit.prevent="saveNickname()">
              <Input v-model="draft" :label="t('profile.nickname')" :helper="t('profile.nicknameHelper')" :max-length="64" :placeholder="person.user.name" />
            </form>
          </template>
          <template #footer>
            <Button v-if="nickname" :disabled="saving === 'loading'" @click="saveNickname('')">{{ t('profile.removeNickname') }}</Button>
            <Button type="submit" form="nickname" variant="primary" :status="saving">{{ t('common.save') }}</Button>
          </template>
        </Slideover>
        <PostFeed :kind="tab" :author="id" :empty-title="isMe ? t('profile.youHaventPosted') : t('posts.nothingYet')" />
      </template>
    </AsyncState>
  </div>
</template>
