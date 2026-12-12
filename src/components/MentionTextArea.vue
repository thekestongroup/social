<script setup lang="ts">
// A description box (videos and Shorts) that suggests people as you type
// @…, like the message composer: Tab or Enter picks the first, ↓ moves into
// the list, Escape closes it. #hashtags need nothing: they link once posted.
import { ActionList, Avatar, Card, InputTextArea, type ActionListItem } from '@thekestongroup/ui'
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type User } from '../lib/api'
import { displayName } from '../lib/nicknames'
import { mentionAt } from '../lib/richtext'
import { avatarOf, me } from '../lib/session'

const { t } = useI18n()
defineProps<{ label: string; helper?: string; maxLength?: number }>()
const model = defineModel<string>({ default: '' })

const wrap = ref<HTMLElement>()
const area = () => wrap.value?.querySelector('textarea') ?? undefined
const people = ref<User[]>([])
let mention: { start: number; query: string } | undefined
let timer: ReturnType<typeof setTimeout> | undefined
let seq = 0

function look() {
  const el = area()
  mention = el ? mentionAt(model.value, el.selectionStart) : undefined
  clearTimeout(timer)
  if (!mention?.query) return void (people.value = [])
  const query = mention.query
  const mine = ++seq
  timer = setTimeout(async () => {
    try {
      const found = await api.people(query, { mentionable: true })
      if (mine === seq) people.value = found.filter((p) => p.handle && p.id !== me.value?.user.id).slice(0, 6)
    } catch {
      people.value = []
    }
  }, 150)
}

const items = computed<ActionListItem[]>(() => people.value.map((u) => ({ key: u.id, label: displayName(u), description: `@${u.handle}` })))

async function pick(item: ActionListItem | undefined) {
  const u = people.value.find((p) => p.id === item?.key)
  if (!u?.handle || !mention) return
  const insert = `@${u.handle} `
  const end = mention.start + 1 + mention.query.length
  model.value = model.value.slice(0, mention.start) + insert + model.value.slice(end)
  const at = mention.start + insert.length
  people.value = []
  mention = undefined
  await nextTick()
  const el = area()
  el?.focus()
  el?.setSelectionRange(at, at)
}

// Leaving the box (not for the list): the list goes.
function blur() {
  setTimeout(() => wrap.value?.contains(document.activeElement) || (people.value = []), 150)
}

function keydown(e: KeyboardEvent) {
  if (!people.value.length || e.isComposing) return
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    people.value = []
  } else if (e.key === 'Tab' || (e.key === 'Enter' && !e.shiftKey)) {
    e.preventDefault()
    void pick(items.value[0])
  } else if (e.key === 'ArrowDown') {
    e.preventDefault()
    wrap.value?.querySelector<HTMLElement>('[data-mentions] button')?.focus()
  }
}
</script>

<template>
  <div ref="wrap" class="flex flex-col gap-2">
    <InputTextArea
      v-model="model"
      :label="label"
      :helper="helper"
      :max-length="maxLength"
      @input="look"
      @click="look"
      @keyup="(e: KeyboardEvent) => ['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(e.key) && look()"
      @keydown="keydown"
      @blur="blur"
    />
    <Card v-if="people.length" data-mentions padding="none" @mousedown.prevent>
      <ActionList :items="items" :label="t('composer.mentionSuggestions')" :chevron="false" @select="pick">
        <template #leading="{ item }">
          <Avatar :user="avatarOf(people.find((u) => u.id === item.key))" size="sm" decorative />
        </template>
      </ActionList>
    </Card>
  </div>
</template>
