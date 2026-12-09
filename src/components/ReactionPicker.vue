<script setup lang="ts">
// The add-a-reaction button: a few common emoji to pick from.
import { SmilePlus } from '@lucide/vue'
import { Button, Popover } from '@thekestongroup/ui'
import { useI18n } from 'vue-i18n'

const emit = defineEmits<{ pick: [emoji: string] }>()
const { t } = useI18n()
const quick = ['👍', '❤️', '😂', '😮', '😢', '🙏', '🎉', '🔥']
</script>

<template>
  <Popover :ui="{ content: 'p-1' }">
    <Button variant="ghost" size="sm" square :aria-label="t('reactions.add')" :title="t('reactions.add')"><SmilePlus /></Button>
    <template #content="{ close }">
      <div class="flex gap-0.5" role="group" :aria-label="t('reactions.add')">
        <Button v-for="e in quick" :key="e" variant="ghost" size="sm" square :aria-label="t('reactions.reactWith', { emoji: e })" @click="emit('pick', e), close()">
          <span class="text-base" aria-hidden="true">{{ e }}</span>
        </Button>
      </div>
    </template>
  </Popover>
</template>
