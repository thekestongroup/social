<script setup lang="ts">
// Find and pick people: everyone in your organisation, and people elsewhere
// (by their email address) if your organisation allows it.
import { Check, Search } from '@lucide/vue'
import { Avatar, Input, Spinner, EmojiText } from '@thekestongroup/ui'
import { onMounted, ref, watch } from 'vue'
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
      :helper="me?.can.outside && !ownOnly ? t(me.organisation.personal ? 'people.findHelperPersonal' : 'people.findHelper') : undefined"
      autocomplete="off"
    >
      <template #leading><Search /></template>
    </Input>
    <div v-if="loading && !results.length" class="flex justify-center p-4"><Spinner :label="t('people.searching')" /></div>
    <p v-else-if="!results.length" class="text-sm text-ink/65">{{ t('people.noOne') }}</p>
    <ul v-else class="flex flex-col" :aria-label="t('people.people')">
      <li v-for="u in results" :key="u.id">
        <button
          type="button"
          :aria-pressed="isSelected(u)"
          class="flex w-full items-center gap-3 rounded-lg p-2 text-left hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus"
          @click="toggle(u)"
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
