<script setup lang="ts">
import { Search } from '@lucide/vue'
import { Avatar, Card, Input, PageHeader, PageSection } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { avatarOf, person, workPeople } from '../mock'

// The organisation's directory (organisation accounts only).
const q = ref('')
const found = computed(() => ['me', ...workPeople].map(person).filter((p) => (p.name + p.role + p.team).toLowerCase().includes(q.value.toLowerCase())))
</script>

<template>
  <div>
    <PageSection padding="sm" as="div">
      <PageHeader title="People" description="Everyone at Example Ltd." />
    </PageSection>
    <PageSection padding="sm" as="div">
      <div class="flex flex-col gap-4">
        <Input v-model="q" type="search" label="Find someone" hide-label placeholder="Find someone by name, role or team" class="max-w-96">
          <template #leading><Search class="size-4" aria-hidden="true" /></template>
        </Input>
        <div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
          <Card v-for="p in found" :key="p.id" padding="md">
            <RouterLink :to="`/people/${p.id}`" class="flex items-center gap-3 rounded-lg focus-visible:outline-2 focus-visible:outline-focus">
              <Avatar :user="avatarOf(p.id)" size="lg" decorative />
              <span class="flex min-w-0 flex-col text-sm">
                <span class="font-bold hover:underline">{{ p.name }}</span>
                <span class="text-ink/65">{{ p.role }}</span>
                <span class="text-ink/65">{{ p.team }} · {{ p.location }}</span>
              </span>
            </RouterLink>
          </Card>
        </div>
      </div>
    </PageSection>
  </div>
</template>
