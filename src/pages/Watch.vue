<script setup lang="ts">
// Watch: Shorts and Videos on one page, a tab each (in the address, so a
// link or Back opens the right one).
import { Upload } from '@lucide/vue'
import { PageHeader, Tabs } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import Shorts from './Shorts.vue'
import Videos from './Videos.vue'

const props = defineProps<{ tab?: string }>()
const { t } = useI18n()
const router = useRouter()

const tab = computed({
  get: () => (props.tab === 'videos' ? 'videos' : 'shorts'),
  set: (v: string) => void router.replace(`/watch/${v}`),
})
const page = ref<{ upload(): void }>()
</script>

<template>
  <div class="mx-auto flex w-full max-w-6xl flex-col gap-4 p-4 sm:gap-6 sm:p-6">
    <PageHeader
      :title="t('titles.watch')"
      :toolbar="[{ label: tab === 'shorts' ? t('shorts.post') : t('videos.post'), icon: Upload, onSelect: () => page?.upload() }]"
    />
    <Tabs
      v-model="tab"
      bleed
      :label="t('watch.which')"
      :tabs="[
        { value: 'shorts', label: t('titles.shorts') },
        { value: 'videos', label: t('titles.videos') },
      ]"
    />
    <Shorts v-if="tab === 'shorts'" ref="page" embedded />
    <Videos v-else ref="page" embedded />
  </div>
</template>
