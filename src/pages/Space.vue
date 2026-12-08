<script setup lang="ts">
// A space: channels down the side (text, announcements, voice), and the
// channel open. The same for a personal server and an organisation's team.
import { Hash, Megaphone, PhoneCall, Volume2 } from '@lucide/vue'
import { AvatarGroup, Button, EmptyState } from '@thekestongroup/ui'
import { computed, watch } from 'vue'
import { RouterLink } from 'vue-router'
import ChatThread from '../components/ChatThread.vue'
import PostList from '../components/PostList.vue'
import { avatarOf, channelMessages, posts, space } from '../mock'

const props = defineProps<{ id: string; channel?: string }>()
const s = computed(() => space(props.id))
const current = computed(() => s.value?.channels.find((c) => c.id === props.channel) ?? s.value?.channels.find((c) => c.kind !== 'voice'))
const messages = computed(() => (channelMessages[`${props.id}/${current.value?.id}`] ??= []))
const announcements = computed(() => posts.filter((p) => p.space === props.id && p.announcement))
watch(current, (c) => c && (c.unread = 0), { immediate: true })
const icon = { text: Hash, announcements: Megaphone, voice: Volume2 }
</script>

<template>
  <div v-if="s" class="flex h-[calc(100dvh-3rem)]">
    <nav class="flex w-60 shrink-0 flex-col border-r border-ink/10 max-md:hidden" :aria-label="`${s.name} channels`">
      <div :class="['flex h-20 items-end bg-linear-to-br p-3', s.tone]">
        <h1 class="text-lg font-bold text-white drop-shadow">{{ s.name }}</h1>
      </div>
      <ul class="flex flex-col gap-0.5 p-2">
        <li v-for="c in s.channels" :key="c.id">
          <RouterLink
            :to="`/spaces/${s.id}/${c.id}`"
            :aria-current="c.id === current?.id ? 'page' : undefined"
            :class="['flex items-center gap-2 rounded-lg px-2 py-1.5 text-sm transition-colors hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus', c.id === current?.id && 'bg-selected font-bold', c.unread && 'font-bold']"
          >
            <component :is="icon[c.kind]" class="size-4 shrink-0 text-ink/65" aria-hidden="true" />
            <span class="flex-1 truncate">{{ c.name }}</span>
            <span v-if="c.unread" class="rounded-full bg-accent px-1.5 text-xs font-bold text-accent-contrast">{{ c.unread }}</span>
          </RouterLink>
          <AvatarGroup v-if="c.inCall?.length" :users="c.inCall.map(avatarOf)" size="xs" class="ml-8 py-1" />
        </li>
      </ul>
    </nav>

    <section v-if="current" class="flex min-w-0 flex-1 flex-col" :aria-label="current.name">
      <header class="flex items-center gap-2 border-b border-ink/10 p-4">
        <component :is="icon[current.kind]" class="size-4 text-ink/65" aria-hidden="true" />
        <h2 class="font-bold">{{ current.name }}</h2>
        <Button v-if="current.kind === 'voice'" size="sm" variant="primary" class="ml-auto"><PhoneCall class="size-4" aria-hidden="true" /> Join call</Button>
      </header>
      <div v-if="current.kind === 'announcements'" class="overflow-y-auto p-4">
        <div class="mx-auto flex max-w-3xl flex-col gap-4">
          <p class="text-sm text-ink/65">Only the leadership team posts here.</p>
          <PostList :posts="announcements" hide-space />
        </div>
      </div>
      <div v-else-if="current.kind === 'voice'" class="flex flex-1 items-center justify-center p-4">
        <EmptyState :icon="Volume2" :title="current.inCall?.length ? `${current.inCall.length} in the call` : 'No one’s here yet'" description="Join with your microphone, camera or screen." />
      </div>
      <ChatThread v-else :messages="messages" :placeholder="`Message #${current.name}`" />
    </section>
  </div>
  <EmptyState v-else title="We couldn’t find that space" class="py-16" />
</template>
