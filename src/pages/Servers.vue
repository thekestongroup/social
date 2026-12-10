<script setup lang="ts">
// Servers: groups with channels. Yours, ones you can join, and making one.
import { Compass, Hash, Plus, Search } from '@lucide/vue'
import { Button, Card, EmptyState, Input, InputTextArea, PageHeader, PageSection, Slideover, useNotifications, EmojiText } from '@thekestongroup/ui'
import { onMounted, ref, watch } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import JoinAccess from '../components/JoinAccess.vue'
import { api, type Server } from '../lib/api'
import { loadServers, me, servers } from '../lib/session'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const router = useRouter()
const { notify } = useNotifications()
const query = ref('')
const discover = ref<Server[]>([])
let timer: ReturnType<typeof setTimeout> | undefined

async function search() {
  discover.value = await api.discoverServers(query.value.trim()).catch(() => [])
}
watch(query, () => {
  clearTimeout(timer)
  timer = setTimeout(search, 250)
})
onMounted(search)

async function join(s: Server) {
  try {
    const now = await api.joinServer(s.id)
    if (!now.role) {
      // Needs approval: asked, and waiting.
      discover.value = discover.value.map((x) => (x.id === s.id ? now : x))
      notify({ type: 'success', title: t('servers.requestSent'), description: t('servers.requestSentDescription', { name: s.name }) })
      return
    }
    await loadServers()
    void router.push(`/servers/${s.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('servers.couldntJoin'), description: e instanceof Error ? e.message : String(e) })
  }
}

async function withdraw(s: Server) {
  try {
    const now = await api.withdrawJoinRequest(s.id)
    discover.value = discover.value.map((x) => (x.id === s.id ? now : x))
  } catch (e) {
    notify({ type: 'error', title: t('servers.couldntWithdraw'), description: e instanceof Error ? e.message : String(e) })
  }
}

const creating = ref(false)
const form = ref({ name: '', description: '', open: false, approval: false })
const saving = ref<'idle' | 'loading'>('idle')
async function create() {
  saving.value = 'loading'
  try {
    const s = await api.createServer(form.value)
    await loadServers()
    creating.value = false
    form.value = { name: '', description: '', open: false, approval: false }
    void router.push(`/servers/${s.id}`)
  } catch (e) {
    notify({ type: 'error', title: t('servers.couldntMake'), description: e instanceof Error ? e.message : String(e) })
  } finally {
    saving.value = 'idle'
  }
}
const personal = () => !!me.value?.organisation.personal
const organisation = () => me.value?.organisation.name ?? ''
</script>

<template>
  <div class="mx-auto flex w-full max-w-4xl flex-col gap-6 p-4 sm:p-6">
    <PageHeader
      :title="t('titles.servers')"
      :description="t('servers.description')"
      :toolbar="[{ label: t('servers.new'), icon: Plus, onSelect: () => (creating = true) }]"
    />

    <PageSection :title="t('servers.yours')">
      <EmptyState v-if="!servers.length" :icon="Hash" size="sm" :title="t('servers.noneYours')" :description="t('servers.noneYoursDescription')" />
      <ul v-else class="grid gap-3 sm:grid-cols-2">
        <li v-for="s in servers" :key="s.id">
          <Card padding="md" class="h-full">
            <RouterLink :to="`/servers/${s.id}`" class="flex flex-col gap-1 focus-visible:outline-2 focus-visible:outline-focus">
              <span class="font-bold hover:underline"><EmojiText :text="s.name ?? ''" :jumbo="false" /></span>
              <span v-if="s.description" class="line-clamp-2 text-sm text-ink/65"><EmojiText :text="s.description ?? ''" :jumbo="false" /></span>
              <span class="text-xs text-ink/65">{{ t('servers.members', s.members) }}</span>
            </RouterLink>
          </Card>
        </li>
      </ul>
    </PageSection>

    <PageSection :title="t('servers.find')" :description="personal() ? t('servers.findDescriptionPersonal') : t('servers.findDescription', { organisation: organisation() })">
      <div class="flex flex-col gap-3">
        <Input v-model="query" :label="t('servers.search')" hide-label :placeholder="t('servers.search')" autocomplete="off">
          <template #leading><Search /></template>
        </Input>
        <EmptyState v-if="!discover.length" :icon="Compass" size="sm" :title="t('servers.noneToJoin')" :description="query ? t('servers.tryAnother') : t('servers.openShowHere')" />
        <ul v-else class="grid gap-3 sm:grid-cols-2">
          <li v-for="s in discover" :key="s.id">
            <Card padding="md" class="h-full">
              <div class="flex h-full flex-col gap-2">
                <span class="font-bold"><EmojiText :text="s.name ?? ''" :jumbo="false" /></span>
                <span v-if="s.description" class="line-clamp-2 text-sm text-ink/65"><EmojiText :text="s.description ?? ''" :jumbo="false" /></span>
                <div class="mt-auto flex items-center justify-between">
                  <span class="text-xs text-ink/65">{{ s.requested ? t('servers.requested') : t('servers.members', s.members) }}</span>
                  <Button v-if="s.requested" size="sm" variant="ghost" @click="withdraw(s)">{{ t('servers.withdraw') }}</Button>
                  <Button v-else size="sm" variant="primary" @click="join(s)">{{ s.approval ? t('servers.askToJoin') : t('servers.join') }}</Button>
                </div>
              </div>
            </Card>
          </li>
        </ul>
      </div>
    </PageSection>

    <Slideover v-model:open="creating" :title="t('servers.new')" :unsaved-changes="!!form.name" @discard="form = { name: '', description: '', open: false, approval: false }">
      <template #body>
        <form id="new-server" class="flex flex-col gap-4" @submit.prevent="create">
          <Input v-model="form.name" :label="t('servers.name')" :max-length="100" />
          <InputTextArea v-model="form.description" :label="t('servers.descriptionOptional')" :max-length="500" />
          <JoinAccess v-model:open="form.open" v-model:approval="form.approval" />
        </form>
      </template>
      <template #footer>
        <Button type="submit" form="new-server" variant="primary" :disabled="!form.name.trim()" :status="saving">{{ t('servers.make') }}</Button>
      </template>
    </Slideover>
  </div>
</template>
