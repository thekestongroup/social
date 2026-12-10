<script setup lang="ts">
// Find and pick people: by name, @username or email address (people
// elsewhere if your organisation allows it). Like any search list: the top
// one's picked with Enter, ↑ and ↓ move, or click one.
import { Check, Search } from '@lucide/vue'
import { Avatar, Input, Spinner, EmojiText } from '@thekestongroup/ui'
import { nextTick, onMounted, ref, watch } from 'vue'
import { api, type User } from '../lib/api'
import { avatarOf, me } from '../lib/session'
import { displayName } from '../lib/nicknames'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const selected = defineModel<User[]>({ default: () => [] })
const props = defineProps<{ /** Only people from your organisation (e.g. a server). */ ownOnly?: boolean; exclude?: string[] }>()
const query = ref('')
const results = ref<User[]>([])
const loading = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined

async function search() {
  loading.value = true
  try {
    const list = await api.people(query.value.trim())
    results.value = list.filter((u) => !props.exclude?.includes(u.id) && (!props.ownOnly || u.organisationId === me.value?.organisation.id))
  } finally {
    loading.value = false
  }
}
watch(query, () => {
  clearTimeout(timer)
  timer = setTimeout(search, 250)
})
// Which one Enter picks: the top one, until ↑ or ↓ moves it.
const active = ref(0)
watch(results, () => (active.value = 0))
function key(e: KeyboardEvent) {
  const n = results.value.length
  if (!n) return
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    active.value = (active.value + (e.key === 'ArrowDown' ? 1 : n - 1)) % n
    nextTick(() => document.getElementById(`person-${results.value[active.value].id}`)?.scrollIntoView({ block: 'nearest' }))
  } else if (e.key === 'Enter' && !e.isComposing) {
    e.preventDefault()
    toggle(results.value[active.value])
  }
}
onMounted(search)

const isSelected = (u: User) => selected.value.some((s) => s.id === u.id)
function toggle(u: User) {
  selected.value = isSelected(u) ? selected.value.filter((s) => s.id !== u.id) : [...selected.value, u]
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <Input
      v-model="query"
      :label="t('people.find')"
      :helper="t(me?.organisation.personal ? 'people.findHelperPersonal' : 'people.findHelper')"
      autocomplete="off"
      role="combobox"
      aria-autocomplete="list"
      :aria-expanded="results.length > 0"
      aria-controls="people-results"
      :aria-activedescendant="results[active] ? `person-${results[active].id}` : undefined"
      @keydown="key"
    >
      <template #leading><Search /></template>
    </Input>
    <div v-if="loading && !results.length" class="flex justify-center p-4"><Spinner :label="t('people.searching')" /></div>
    <p v-else-if="!results.length" class="text-sm text-ink/65">{{ t('people.noOne') }}</p>
    <ul v-else id="people-results" role="listbox" aria-multiselectable="true" class="flex flex-col" :aria-label="t('people.people')">
      <li v-for="(u, i) in results" :id="`person-${u.id}`" :key="u.id" role="option" :aria-selected="isSelected(u)">
        <button
          type="button"
          tabindex="-1"
          :class="['flex w-full items-center gap-3 rounded-lg p-2 text-left hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus', i === active && 'bg-hover']"
          @click="toggle(u)"
          @mousemove="active = i"
        >
          <Avatar :user="avatarOf(u)" size="sm" decorative />
          <span class="flex min-w-0 flex-1 flex-col">
            <span class="truncate text-sm font-bold"><EmojiText :text="displayName(u) ?? ''" :jumbo="false" /></span>
            <span class="truncate text-xs text-ink/65">{{ u.email || (u.handle ? `@${u.handle}` : u.personal ? t('people.personal') : u.organisation) }}</span>
          </span>
          <Check v-if="isSelected(u)" class="size-4 text-accent-fg" aria-hidden="true" />
        </button>
      </li>
    </ul>
  </div>
</template>
