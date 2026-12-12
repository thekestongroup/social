<script setup lang="ts">
// Directory: everyone in your organisation, and (if it allows) people elsewhere
// by their email address. Organisations only: a personal account goes home.
import { Search, Users } from '@lucide/vue'
import { AsyncState, Avatar, Card, Input, PageHeader, EmojiText } from '@thekestongroup/ui'
import { onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { api, type User } from '../lib/api'
import { avatarOf, me } from '../lib/session'
import { displayName } from '../lib/nicknames'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const router = useRouter()
if (me.value?.organisation.personal) void router.replace('/')

const query = ref('')
const people = ref<User[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
let timer: ReturnType<typeof setTimeout> | undefined

async function search() {
  error.value = null
  try {
    people.value = await api.people(query.value.trim())
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    loading.value = false
  }
}
watch(query, () => {
  clearTimeout(timer)
  timer = setTimeout(search, 250)
})
onMounted(() => {
  if (!me.value?.organisation.personal) void search()
})

const description = () =>
  me.value?.organisation.personal
    ? t('directory.personal')
    : me.value?.can.outside
    ? t('directory.withOutside', { organisation: me.value.organisation.name })
    : t('directory.organisation', { organisation: me.value?.organisation.name ?? '' })
</script>

<template>
  <div class="mx-auto flex w-full max-w-3xl flex-col gap-6 p-4 sm:p-6">
    <PageHeader :title="t('titles.directory')" :description="description()" />
    <Input v-model="query" :label="t('directory.search')" hide-label :placeholder="t('directory.searchPlaceholder')" autocomplete="off" @input="query = ($event.target as HTMLInputElement).value">
      <template #leading><Search /></template>
    </Input>
    <AsyncState :loading="loading" :error="error" :empty="!people.length" :empty-title="t('directory.noOne')" :empty-icon="Users" retryable @retry="search">
      <Card padding="none">
        <ul class="divide-y divide-ink/10">
          <li v-for="u in people" :key="u.id">
            <RouterLink :to="`/directory/${u.id}`" class="flex items-center gap-3 p-3 hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus">
              <Avatar :user="avatarOf(u)" size="md" decorative />
              <span class="flex min-w-0 flex-col">
                <span class="truncate font-bold"><EmojiText :text="displayName(u) ?? ''" :jumbo="false" /></span>
                <span class="truncate text-sm text-ink/65">{{ u.email || (u.handle ? `@${u.handle}` : u.personal ? t('people.personal') : u.organisation) }}</span>
              </span>
            </RouterLink>
          </li>
        </ul>
      </Card>
    </AsyncState>
  </div>
</template>
