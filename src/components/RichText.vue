<script setup lang="ts">
// What someone wrote, with emoji drawn as Twemoji (the same on every
// device), @mentions linking to profiles (only the people it
// really mentions: the API says who) and #hashtags to their posts.
import { EmojiText } from '@thekestongroup/ui'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { User } from '../lib/api'
import { displayName, nicknames } from '../lib/nicknames'
import { parse } from '../lib/richtext'
import { me } from '../lib/session'

// jumbo: a message of only emoji is drawn big, like Discord.
const props = defineProps<{ text: string; mentions?: User[]; jumbo?: boolean }>()

const parts = computed(() => {
  const byHandle = new Map((props.mentions ?? []).filter((u) => u.handle).map((u) => [u.handle!, u]))
  return parse(props.text).map((p) => (p.kind === 'mention' ? { ...p, user: byHandle.get(p.handle) } : p))
})
// Shown as @nickname when you've given them one, otherwise as written.
const label = (u: User, written: string) => (nicknames.value[u.id] ? `@${displayName(u)}` : written)
</script>

<template>
  <template v-for="(p, i) in parts" :key="i">
    <RouterLink
      v-if="p.kind === 'mention' && 'user' in p && p.user"
      :to="`/directory/${p.user.id}`"
      :class="[
        'rounded px-0.5 font-bold hover:underline focus-visible:outline-2 focus-visible:outline-focus',
        p.user.id === me?.user.id ? 'bg-yellow-fg/10 text-yellow-fg' : 'text-blue-fg',
      ]"
      ><EmojiText :text="label(p.user, p.text)" :jumbo="false" /></RouterLink
    >
    <RouterLink v-else-if="p.kind === 'tag'" :to="`/tags/${encodeURIComponent(p.tag)}`" class="text-blue-fg hover:underline focus-visible:outline-2 focus-visible:outline-focus">{{ p.text }}</RouterLink>
    <a
      v-else-if="p.kind === 'link'"
      :href="p.href"
      target="_blank"
      rel="noopener noreferrer"
      class="break-all text-accent-fg underline underline-offset-2 focus-visible:outline-2 focus-visible:outline-focus"
      @click.stop
    >{{ p.text }}</a>
    <EmojiText v-else :text="p.text" :jumbo="jumbo && parts.length === 1" />
  </template>
</template>
