<script setup lang="ts">
import { MessageCircle, SquarePen } from '@lucide/vue'
import { Avatar, AvatarGroup, Button, EmptyState } from '@thekestongroup/ui'
import { computed, watch } from 'vue'
import { RouterLink } from 'vue-router'
import ChatThread from '../components/ChatThread.vue'
import { account, avatarOf, conversations, person, type Conversation } from '../mock'

const props = defineProps<{ id?: string }>()
const list = computed(() => conversations.filter((c) => c.account === account.value))
const open = computed(() => list.value.find((c) => c.id === props.id))
const name = (c: Conversation) => c.name ?? c.with.map((p) => person(p).name).join(', ')
watch(open, (c) => c && (c.unread = 0), { immediate: true })
</script>

<template>
  <div class="flex h-[calc(100dvh-3rem)]">
    <nav :class="['flex w-full shrink-0 flex-col border-r border-ink/10 md:w-80', open && 'max-md:hidden']" aria-label="Conversations">
      <div class="flex items-center justify-between p-4">
        <h1 class="text-xl font-bold">Messages</h1>
        <Button square variant="ghost" aria-label="New message"><SquarePen class="size-4" aria-hidden="true" /></Button>
      </div>
      <ul class="flex flex-col gap-0.5 px-2">
        <li v-for="c in list" :key="c.id">
          <RouterLink
            :to="`/messages/${c.id}`"
            :aria-current="c.id === id ? 'page' : undefined"
            :class="['flex items-center gap-3 rounded-lg p-2 transition-colors hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus', c.id === id && 'bg-selected']"
          >
            <AvatarGroup v-if="c.with.length > 1" :users="c.with.map(avatarOf)" size="sm" :max="2" />
            <Avatar v-else :user="avatarOf(c.with[0]!)" size="md" decorative />
            <span class="flex min-w-0 flex-1 flex-col text-sm">
              <span :class="['truncate', c.unread ? 'font-bold' : '']">{{ name(c) }}</span>
              <span class="truncate text-ink/65">{{ c.messages.at(-1)?.body }}</span>
            </span>
            <span v-if="c.unread" class="flex size-5 items-center justify-center rounded-full bg-accent text-xs font-bold text-accent-contrast">{{ c.unread }}<span class="sr-only"> unread</span></span>
          </RouterLink>
        </li>
      </ul>
    </nav>
    <section v-if="open" class="flex min-w-0 flex-1 flex-col" :aria-label="name(open)">
      <header class="flex items-center gap-3 border-b border-ink/10 p-4">
        <RouterLink to="/messages" class="text-sm text-ink/65 hover:underline md:hidden">Back</RouterLink>
        <h2 class="font-bold">{{ name(open) }}</h2>
      </header>
      <ChatThread :messages="open.messages" :placeholder="`Message ${name(open)}`" />
    </section>
    <div v-else class="flex flex-1 items-center justify-center max-md:hidden">
      <EmptyState :icon="MessageCircle" title="Your messages" description="Choose a conversation, or start a new one." />
    </div>
  </div>
</template>
