<script setup lang="ts">
import { Building2, Globe, Lock, Search } from '@lucide/vue'
import { Badge, Button, Card, EmptyState, Input, PageHeader, PageSection, useNotifications } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { account, count, spaces, type Space } from '../mock'

const { notify } = useNotifications()
const work = computed(() => account.value === 'work')
const q = ref('')
const found = computed(() =>
  spaces.filter((s) => s.account === account.value && (s.name + s.description).toLowerCase().includes(q.value.toLowerCase())),
)

function toggle(s: Space) {
  s.joined = !s.joined
  s.members += s.joined ? 1 : -1
  notify({ type: 'success', title: s.joined ? `You’ve joined ${s.name}` : `You’ve left ${s.name}`, compact: true })
}
</script>

<template>
  <div>
    <PageSection padding="sm" as="div">
      <PageHeader
        title="Spaces"
        :description="work ? 'Teams, offices and interests at Example Ltd. Each has its own channels, posts and calls.' : 'Servers for friends, family and communities, with channels, posts and voice.'"
      >
        <template #actions><Button variant="primary">New space</Button></template>
      </PageHeader>
    </PageSection>
    <PageSection padding="sm" as="div">
      <div class="flex flex-col gap-4">
        <Input v-model="q" type="search" label="Find a space" hide-label placeholder="Find a space" class="max-w-96">
          <template #leading><Search class="size-4" aria-hidden="true" /></template>
        </Input>
        <EmptyState v-if="!found.length" :icon="Search" title="No spaces found" :description="`Nothing matches “${q}”.`" />
        <div v-else class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          <Card v-for="s in found" :key="s.id" padding="none" class="flex flex-col overflow-hidden">
            <div :class="['h-16 bg-linear-to-br', s.tone]" />
            <div class="flex flex-1 flex-col gap-3 p-4">
              <div class="flex items-start gap-2">
                <div class="flex min-w-0 flex-1 flex-col">
                  <RouterLink :to="`/spaces/${s.id}`" class="font-bold hover:underline focus-visible:outline-2 focus-visible:outline-focus">{{ s.name }}</RouterLink>
                  <span class="flex items-center gap-1 text-sm text-ink/65">
                    <component :is="work ? Building2 : s.public ? Globe : Lock" class="size-3.5" aria-hidden="true" />
                    {{ work ? 'Example Ltd only' : s.public ? 'Public' : 'Invite only' }} · {{ count(s.members) }} members
                  </span>
                </div>
                <Badge v-if="s.official" size="sm">Everyone</Badge>
              </div>
              <p class="flex-1 text-sm">{{ s.description }}</p>
              <div>
                <Button v-if="s.official" size="sm" :as="RouterLink" :to="`/spaces/${s.id}`">Open</Button>
                <Button v-else size="sm" :variant="s.joined ? 'basic' : 'primary'" @click="toggle(s)">{{ s.joined ? 'Leave' : 'Join' }}</Button>
              </div>
            </div>
          </Card>
        </div>
      </div>
    </PageSection>
  </div>
</template>
