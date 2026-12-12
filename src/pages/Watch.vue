<script setup lang="ts">
// Watch: Videos and Shorts on one page, a tab each (in the address, so a
// link or Back opens the right one). Videos first: they're what we want
// people watching; Shorts are second.
import { Upload } from '@lucide/vue'
import { Button, PageHeader, Tabs } from '@thekestongroup/ui'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import Shorts from './Shorts.vue'
import Videos from './Videos.vue'
import UploadVideo from '../components/UploadVideo.vue'
import type { Post } from '../lib/api'

const props = defineProps<{ tab?: string }>()
const { t } = useI18n()
const router = useRouter()

const tab = computed({
  get: () => (props.tab === 'shorts' ? 'shorts' : 'videos'),
  set: (v: string) => void router.replace(`/watch/${v}`),
})
const page = ref<{ added(p: Post): void }>()
// One Upload button (beside the heading) for both: a step-by-step panel
// that asks which. What you post shows on its tab straight away (only you
// see it until it's processed).
const uploading = ref(false)
async function posted(p: Post) {
  const want = p.kind === 'short' ? 'shorts' : 'videos'
  if (tab.value !== want) {
    await router.replace(`/watch/${want}`)
    return // the tab loads its list, this one in it
  }
  page.value?.added(p)
}
</script>

<template>
  <div class="mx-auto flex w-full max-w-6xl flex-col gap-4 p-4 sm:gap-6 sm:p-6">
    <PageHeader :title="t('titles.watch')">
      <template #actions>
        <Button variant="primary" @click="uploading = true"><Upload class="size-4" aria-hidden="true" /> {{ t('upload.title') }}</Button>
      </template>
    </PageHeader>
    <Tabs
      v-model="tab"
      bleed
      :label="t('watch.which')"
      :tabs="[
        { value: 'videos', label: t('titles.videos') },
        { value: 'shorts', label: t('titles.shorts') },
      ]"
    />
    <Videos v-if="tab === 'videos'" ref="page" embedded />
    <Shorts v-else ref="page" embedded @upload="uploading = true" />
    <UploadVideo v-model:open="uploading" @posted="posted" />
  </div>
</template>
