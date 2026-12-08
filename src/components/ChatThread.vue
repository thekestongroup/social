<script setup lang="ts">
// Messages in a channel or conversation, newest at the bottom, and a box to
// write one. Used by spaces (channels) and Messages (direct and group).
import { SendHorizontal, SmilePlus } from '@lucide/vue'
import { Avatar, Button, Input, RelativeTime } from '@thekestongroup/ui'
import { nextTick, ref, watch } from 'vue'
import { avatarOf, person, type Message } from '../mock'

const props = defineProps<{ messages: Message[]; placeholder: string }>()
const draft = ref('')
const list = ref<HTMLElement>()

function scrollDown() {
  void nextTick(() => list.value?.scrollTo({ top: list.value.scrollHeight }))
}
watch(() => props.messages.length, scrollDown, { immediate: true })

function send() {
  if (!draft.value.trim()) return
  props.messages.push({ id: crypto.randomUUID(), author: 'me', body: draft.value.trim(), at: new Date() })
  draft.value = ''
}
function react(m: Message, emoji: string) {
  m.reactions ??= []
  const r = m.reactions.find((x) => x.emoji === emoji)
  if (!r) m.reactions.push({ emoji, count: 1, mine: true })
  else {
    r.mine = !r.mine
    r.count += r.mine ? 1 : -1
  }
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <ol ref="list" class="flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto p-4" aria-label="Messages">
      <li v-for="m in messages" :key="m.id" class="group flex gap-3 rounded-lg p-2 hover:bg-hover">
        <Avatar :user="avatarOf(m.author)" size="sm" profile />
        <div class="flex min-w-0 flex-1 flex-col gap-1">
          <p class="text-sm"><span class="font-bold">{{ person(m.author).name }}</span> <RelativeTime :date="m.at" class="text-xs text-ink/65" /></p>
          <p class="text-sm">{{ m.body }}</p>
          <div v-if="m.reactions?.length" class="flex flex-wrap gap-1">
            <button
              v-for="r in m.reactions"
              :key="r.emoji"
              type="button"
              :aria-pressed="!!r.mine"
              :class="['rounded-full border px-2 py-0.5 text-xs transition-colors focus-visible:outline-2 focus-visible:outline-focus', r.mine ? 'border-accent-fg bg-accent/10' : 'border-ink/10 hover:bg-hover']"
              @click="react(m, r.emoji)"
            >{{ r.emoji }} {{ r.count }}</button>
          </div>
        </div>
        <Button variant="ghost" size="sm" square aria-label="Add a reaction" class="opacity-0 group-hover:opacity-100 focus-visible:opacity-100" @click="react(m, '👍')">
          <SmilePlus class="size-4" aria-hidden="true" />
        </Button>
      </li>
    </ol>
    <form class="flex gap-2 border-t border-ink/10 p-3" @submit.prevent="send">
      <Input v-model="draft" label="Message" hide-label :placeholder="placeholder" class="flex-1" />
      <Button type="submit" variant="primary" square aria-label="Send" :disabled="!draft.trim()"><SendHorizontal class="size-4" aria-hidden="true" /></Button>
    </form>
  </div>
</template>
