<script setup lang="ts">
import { SearchX } from '@lucide/vue'
import { Button, EmptyState } from '@thekestongroup/ui'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
</script>

<template>
  <div class="mx-auto w-full max-w-2xl p-4 sm:p-6">
    <h1 tabindex="-1" class="sr-only outline-none">{{ t('notFound.title') }}</h1>
    <EmptyState :icon="SearchX" :title="t('notFound.nothingHere')" :description="t('notFound.description')">
      <Button :as="RouterLink" to="/" variant="primary">{{ t('notFound.goHome') }}</Button>
    </EmptyState>
  </div>
</template>
