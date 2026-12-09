<script setup lang="ts">
// "Use as an app": how to put Keston Social on your home screen, for the
// phone you're on, or the browser's own Install button when it has one.
import { Check, Download, EllipsisVertical, Share, SquarePlus } from '@lucide/vue'
import { Button, Slideover, Timeline, type TimelineItem } from '@thekestongroup/ui'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { install, platform, prompt } from '../lib/install'

const open = defineModel<boolean>('open', { default: false })
const { t } = useI18n()

const steps = computed<TimelineItem[]>(() =>
  platform === 'ios'
    ? [
        { title: t('install.ios.share'), description: t('install.ios.shareDescription'), icon: Share },
        { title: t('install.ios.add'), description: t('install.ios.addDescription'), icon: SquarePlus },
        { title: t('install.ios.done'), description: t('install.ios.doneDescription'), icon: Check },
      ]
    : [
        { title: t('install.android.menu'), description: t('install.android.menuDescription'), icon: EllipsisVertical },
        { title: t('install.android.add'), description: t('install.android.addDescription'), icon: Download },
        { title: t('install.android.done'), description: t('install.android.doneDescription'), icon: Check },
      ],
)

async function installNow() {
  if (await install()) open.value = false
}
</script>

<template>
  <Slideover v-model:open="open" side="bottom" :title="t('install.title')" :description="t('install.description')">
    <template #body>
      <div class="flex flex-col gap-4">
        <Button v-if="prompt" variant="primary" @click="installNow">
          <template #leading><Download /></template>
          {{ t('install.installNow') }}
        </Button>
        <p v-if="prompt" class="text-sm text-ink/65">{{ t('install.orByHand') }}</p>
        <Timeline :items="steps" />
      </div>
    </template>
  </Slideover>
</template>
