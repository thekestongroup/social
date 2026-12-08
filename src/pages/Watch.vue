<script setup lang="ts">
import { Info, MonitorPlay } from '@lucide/vue'
import { Alert, EmptyState, PageHeader, PageSection, SegmentedControl } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import MediaTile from '../components/MediaTile.vue'
import { account, count, person, policy, visibleVideos } from '../mock'
import { relativeTime } from '@thekestongroup/ui'

const work = computed(() => account.value === 'work')
const filter = ref('all')
const filters = computed(() =>
  work.value
    ? [{ label: 'All', value: 'all' }, { label: 'From Example Ltd', value: 'company' }, { label: 'Keston guides', value: 'guide' }, ...(policy.video !== 'off' ? [{ label: 'Tutorials', value: 'tutorial' }] : [])]
    : [{ label: 'All', value: 'all' }, { label: 'Tutorials', value: 'tutorial' }, { label: 'Keston guides', value: 'guide' }, { label: 'Entertainment', value: 'entertainment' }],
)
const list = computed(() => visibleVideos().filter((v) => filter.value === 'all' || v.category === filter.value))
</script>

<template>
  <div>
    <PageSection padding="sm" as="div">
      <PageHeader :title="work ? 'Videos' : 'Watch'" :description="work ? 'Videos from Example Ltd, and the guides and tutorials it allows.' : undefined" />
    </PageSection>
    <PageSection v-if="work && policy.video !== 'all'" padding="sm" as="div">
      <Alert :icon="Info" :description="policy.video === 'learning' ? 'Example Ltd only allows tutorials and guides here, as well as its own videos.' : 'Example Ltd only allows its own videos here.'" />
    </PageSection>
    <PageSection padding="sm" as="div">
      <div class="flex flex-col gap-4">
        <SegmentedControl v-model="filter" label="Show" hide-label size="sm" class="self-start" :options="filters" />
        <EmptyState v-if="!list.length" :icon="MonitorPlay" title="No videos here" />
        <ul v-else class="grid gap-x-4 gap-y-6 sm:grid-cols-2 xl:grid-cols-3">
          <li v-for="v in list" :key="v.id">
            <RouterLink :to="`/watch/${v.id}`" class="group flex flex-col gap-2 rounded-lg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus">
              <MediaTile :media="{ kind: 'video', tone: v.tone, duration: v.duration }" :label="v.title" class="transition-opacity group-hover:opacity-90" />
              <span class="flex flex-col">
                <span class="line-clamp-2 font-bold group-hover:underline">{{ v.title }}</span>
                <span class="text-sm text-ink/65">{{ person(v.channel).name }}</span>
                <span class="text-sm text-ink/65">{{ v.live ? `${count(v.views)} watching` : `${count(v.views)} views · ${relativeTime(v.at)}` }}</span>
              </span>
            </RouterLink>
          </li>
        </ul>
      </div>
    </PageSection>
  </div>
</template>
