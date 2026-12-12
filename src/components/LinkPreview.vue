<script setup lang="ts">
// Rich OpenGraph preview card for the first web link in a post or message.
import { ExternalLink } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { api, type LinkPreview } from '../lib/api'
import { firstUrl } from '../lib/richtext'

const props = defineProps<{ text: string; compact?: boolean }>()

const cache = new Map<string, LinkPreview | null>()
const pending = new Map<string, Promise<LinkPreview | null>>()

function loadPreview(url: string): Promise<LinkPreview | null> {
  if (cache.has(url)) return Promise.resolve(cache.get(url) ?? null)
  const existing = pending.get(url)
  if (existing) return existing
  const req = api
    .linkPreview(url)
    .then((res) => {
      const value = res && (res.title || res.description || res.imageUrl) ? res : null
      if (cache.size >= 500) {
        const oldest = cache.keys().next().value
        if (oldest) cache.delete(oldest)
      }
      cache.set(url, value)
      return value
    })
    .catch(() => null)
    .finally(() => pending.delete(url))
  pending.set(url, req)
  return req
}

const url = computed(() => firstUrl(props.text))
const preview = ref<LinkPreview | null>(null)

watch(
  url,
  async (next) => {
    preview.value = null
    if (!next) return
    const loaded = await loadPreview(next)
    if (url.value === next) preview.value = loaded
  },
  { immediate: true },
)

const host = computed(() => {
  if (preview.value?.siteName) return preview.value.siteName
  if (!url.value) return ''
  try {
    return new URL(url.value).hostname.replace(/^www\./, '')
  } catch {
    return ''
  }
})
</script>

<template>
  <a
    v-if="preview"
    :href="preview.url"
    target="_blank"
    rel="noopener noreferrer"
    :class="[
      'group/preview flex overflow-hidden rounded-xl border border-line bg-surface transition-colors hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus',
      compact ? 'max-w-md flex-row items-stretch' : 'flex-col sm:flex-row',
    ]"
    @click.stop
  >
    <img
      v-if="preview.imageUrl"
      :src="preview.imageUrl"
      alt=""
      loading="lazy"
      referrerpolicy="no-referrer"
      :class="compact ? 'h-20 w-24 shrink-0 object-cover' : 'max-h-48 w-full object-cover sm:h-auto sm:w-36 sm:shrink-0'"
    />
    <div class="flex min-w-0 flex-1 flex-col justify-center gap-0.5 px-3 py-2">
      <p class="flex items-center gap-1 text-xs text-ink/65">
        <span class="truncate">{{ host }}</span>
        <ExternalLink class="size-3 shrink-0 opacity-70" aria-hidden="true" />
      </p>
      <p v-if="preview.title" class="line-clamp-2 text-sm font-bold text-ink group-hover/preview:underline">{{ preview.title }}</p>
      <p v-if="preview.description" class="line-clamp-2 text-xs text-ink/70">{{ preview.description }}</p>
    </div>
  </a>
</template>
