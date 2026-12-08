<script setup lang="ts">
// Pick a GIF from Giphy: what's trending, a search, or your favourites. The
// star on each adds it to your favourites (or takes it off).
import { Search, Star } from '@lucide/vue'
import { Button, Input, Popover, Spinner, Tabs } from '@thekestongroup/ui'
import { computed, ref, watch } from 'vue'
import type { Gif } from '../lib/api'
import { searchGifs } from '../lib/giphy'
import { favouriteGifs, loadFavouriteGifs } from '../lib/gifs'
import GifStar from './GifStar.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const emit = defineEmits<{ pick: [gif: Gif] }>()
const tab = ref<'giphy' | 'favourites'>('giphy')
const query = ref('')
const gifs = ref<Gif[]>([])
const loading = ref(false)
const error = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let inFlight: AbortController | undefined

async function load() {
  inFlight?.abort()
  const controller = (inFlight = new AbortController())
  loading.value = true
  error.value = ''
  try {
    gifs.value = await searchGifs(query.value, controller.signal)
  } catch (e) {
    if (controller.signal.aborted) return
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    if (inFlight === controller) loading.value = false
  }
}
watch(query, () => {
  tab.value = 'giphy'
  clearTimeout(timer)
  timer = setTimeout(load, 300)
})

const favouritesError = ref('')
const favouritesLoading = ref(false)
async function loadFavourites() {
  favouritesLoading.value = true
  favouritesError.value = ''
  try {
    await loadFavouriteGifs()
  } catch (e) {
    favouritesError.value = e instanceof Error ? e.message : String(e)
  } finally {
    favouritesLoading.value = false
  }
}

function opened(open?: boolean) {
  if (!open) return
  void loadFavourites()
  if (!gifs.value.length) void load()
}

const shown = computed(() => (tab.value === 'favourites' ? favouriteGifs.value : gifs.value))
const busy = computed(() => (tab.value === 'favourites' ? favouritesLoading.value : loading.value) && !shown.value.length)
const failed = computed(() => (tab.value === 'favourites' ? favouritesError.value : error.value))
const empty = computed(() => (tab.value === 'favourites' ? t('gifs.starToKeep') : t('gifs.noneFound')))
</script>

<template>
  <Popover :ui="{ content: 'w-80 p-3' }" @update:open="opened">
    <Button variant="ghost" size="sm" type="button" :aria-label="t('gifs.add')" class="font-bold">{{ t('attachments.gif') }}</Button>
    <template #content="{ close }">
      <div class="flex flex-col gap-3">
        <Input v-model="query" :label="t('gifs.search')" hide-label :placeholder="t('gifs.searchPlaceholder')" autocomplete="off">
          <template #leading><Search /></template>
        </Input>
        <Tabs
          v-model="tab"
          :label="t('gifs.gifs')"
          :tabs="[
            { value: 'giphy', label: query.trim() ? t('gifs.results') : t('gifs.trending') },
            { value: 'favourites', label: t('gifs.favourites') },
          ]"
        />
        <div class="h-72 overflow-y-auto">
          <div v-if="busy" class="flex h-full items-center justify-center"><Spinner :label="t('gifs.loading')" /></div>
          <p v-else-if="failed" class="text-sm text-red-fg" role="alert">{{ failed }}</p>
          <div v-else-if="!shown.length" class="flex h-full flex-col items-center justify-center gap-2 text-center text-sm text-ink/65">
            <Star v-if="tab === 'favourites'" class="size-6" aria-hidden="true" />
            <p>{{ empty }}</p>
          </div>
          <div v-else class="columns-2 gap-2">
            <div v-for="g in shown" :key="g.url" class="group relative mb-2 break-inside-avoid">
              <button
                type="button"
                class="block w-full overflow-hidden rounded-md focus-visible:outline-2 focus-visible:outline-focus"
                @click="emit('pick', g); close()"
              >
                <img :src="g.preview || g.url" :alt="g.title || t('attachments.gif')" class="w-full" loading="lazy" />
              </button>
              <GifStar :gif="g" />
            </div>
          </div>
        </div>
        <!-- Giphy requires this wherever its search is used (text is enough). -->
        <p class="text-xs text-ink/65">{{ t('gifs.poweredBy') }}</p>
      </div>
    </template>
  </Popover>
</template>
