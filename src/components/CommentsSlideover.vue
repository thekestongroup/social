<script setup lang="ts">
import { Avatar, Button, EmptyState, InputTextArea, RelativeTime, Slideover } from '@thekestongroup/ui'
import { MessageCircle } from '@lucide/vue'
import { ref } from 'vue'
import { avatarOf, person, type Post } from '../mock'

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ post?: Post }>()
const reply = ref('')

function send() {
  if (!props.post || !reply.value.trim()) return
  props.post.comments.push({ id: crypto.randomUUID(), author: 'me', body: reply.value.trim(), at: new Date() })
  reply.value = ''
}
</script>

<template>
  <Slideover v-model:open="open" title="Comments" :description="post ? `On ${person(post.author).name}’s post` : undefined" :unsaved-changes="!!reply.trim()" @discard="reply = ''">
    <template #body>
    <div v-if="post" class="flex flex-col gap-5">
      <p class="rounded-lg bg-surface-muted p-3 text-sm">{{ post.body }}</p>
      <EmptyState v-if="!post.comments.length" :icon="MessageCircle" size="sm" title="No comments yet" description="Be the first to say something." />
      <ul v-else class="flex flex-col gap-4">
        <li v-for="c in post.comments" :key="c.id" class="flex gap-3">
          <Avatar :user="avatarOf(c.author)" size="sm" profile />
          <div class="flex min-w-0 flex-1 flex-col gap-0.5">
            <p class="text-sm"><span class="font-bold">{{ person(c.author).name }}</span> <RelativeTime :date="c.at" class="text-ink/65" /></p>
            <p class="text-sm">{{ c.body }}</p>
          </div>
        </li>
      </ul>
    </div>
    </template>
    <template #footer>
      <form class="flex w-full flex-col gap-3" @submit.prevent="send">
        <InputTextArea v-model="reply" label="Your comment" hide-label placeholder="Write a comment…" />
        <div class="flex justify-end gap-2">
          <Button type="submit" variant="primary" :disabled="!reply.trim()">Comment</Button>
        </div>
      </form>
    </template>
  </Slideover>
</template>
