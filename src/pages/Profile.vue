<script setup lang="ts">
// Someone's profile: who they are, following them, messaging them, and
// their posts.
import { MessageCircle, UserCheck, UserPlus } from '@lucide/vue'
import { AsyncState, Avatar, Button, Card, Tabs, useNotifications } from '@thekestongroup/ui'
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import PostFeed from '../components/PostFeed.vue'
import { api, type Person, type PostKind } from '../lib/api'
import { avatarOf, count, loadChats, me } from '../lib/session'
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

async function message() {
  try {
    const c = await api.createChat([props.id])
    await loadChats()
    void router.push(`/messages/${c.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('profile.couldntChat'), description: e instanceof Error ? e.message : String(e) })
  }
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4 sm:p-6">
    <AsyncState :loading="loading" :error="error" retryable @retry="load">
      <template v-if="person">
        <Card padding="md">
          <div class="flex flex-col items-center gap-3 text-center sm:flex-row sm:text-left">
            <Avatar :user="avatarOf(person.user)" size="xl" decorative />
            <div class="flex min-w-0 flex-1 flex-col gap-1">
              <h1 tabindex="-1" class="text-2xl font-bold outline-none">{{ person.user.name }}</h1>
              <p class="text-sm text-ink/65">
                {{ person.user.personal ? t('people.personal') : person.user.organisation }}
                <template v-if="person.user.email"> · {{ person.user.email }}</template>
              </p>
              <p class="text-sm">
                <i18n-t keypath="profile.followers" :plural="person.follows.followers" scope="global">
                  <template #n><span class="font-bold">{{ count(person.follows.followers) }}</span></template>
                </i18n-t>
                ·
                <i18n-t keypath="profile.following" scope="global">
                  <template #n><span class="font-bold">{{ count(person.follows.following) }}</span></template>
                </i18n-t>
              </p>
            </div>
            <div v-if="!isMe" class="flex gap-2">
              <Button :variant="person.follows.followed ? 'basic' : 'primary'" @click="follow">
                <component :is="person.follows.followed ? UserCheck : UserPlus" class="size-4" aria-hidden="true" />
                {{ person.follows.followed ? t('profile.isFollowing') : t('profile.follow') }}
              </Button>
              <Button v-if="person.canMessage" @click="message"><MessageCircle class="size-4" aria-hidden="true" /> {{ t('profile.message') }}</Button>
            </div>
          </div>
        </Card>
        <Tabs
          v-model="tab"
          :label="t('profile.theirPosts')"
          :tabs="[
            { value: 'post', label: t('profile.posts') },
            { value: 'video', label: t('titles.videos') },
            { value: 'short', label: t('titles.shorts') },
          ]"
        />
        <PostFeed :kind="tab" :author="id" :empty-title="isMe ? t('profile.youHaventPosted') : t('posts.nothingYet')" />
      </template>
    </AsyncState>
  </div>
</template>
