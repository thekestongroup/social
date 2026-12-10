<script setup lang="ts">
// GIFs (or stickers) from Giphy, inside the GIFs, stickers and emoji
// picker. GIFs start on tiles like Discord's: Favourites, Trending, then
// everyday searches (hello, lol, love …); stickers start on what's trending.
// The star on each GIF adds it to your favourites (or takes it off).
import { ArrowLeft, Search, Star, TrendingUp } from '@lucide/vue'
import { Button, Input, Spinner, Picture } from '@thekestongroup/ui'
import { computed, onMounted, ref, watch } from 'vue'
import type { Gif } from '../lib/api'
import { gifCover, searchGifs } from '../lib/giphy'
import { favouriteGifs, loadFavouriteGifs } from '../lib/gifs'
import GifStar from './GifStar.vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{ stickers?: boolean }>()
const emit = defineEmits<{ pick: [gif: Gif] }>()

// What's showing: the tiles (GIFs only), what's trending, favourites, or a search.
type View = 'tiles' | 'trending' | 'favourites' | 'search'
const view = ref<View>(props.stickers ? 'trending' : 'tiles')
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
  gifs.value = []
  try {
    gifs.value = await searchGifs(view.value === 'search' ? query.value : '', controller.signal, props.stickers)
  } catch (e) {
    if (controller.signal.aborted) return
    error.value = e instanceof Error ? e.message : String(e)
  } finally {
    if (inFlight === controller) loading.value = false
  }
}
watch(query, (q) => {
  clearTimeout(timer)
  if (q.trim()) {
    view.value = 'search'
    timer = setTimeout(load, 300)
  } else if (view.value === 'search') back()
})
function back() {
  query.value = ''
  view.value = props.stickers ? 'trending' : 'tiles'
  if (props.stickers) void load()
}
function open(to: 'trending' | 'favourites') {
  view.value = to
  if (to === 'trending') void load()
}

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

// ── The tiles ──────────────────────────────────────────────────────────────
const terms = ['hello', 'lol', 'love', 'happyBirthday', 'thankYou', 'excited', 'yes', 'no', 'sorry', 'happy', 'sad', 'thumbsUp', 'scared', 'bye'] as const
const covers = ref<Record<string, string>>({})
function cover(key: string, q: string) {
  void gifCover(q).then((g) => g && (covers.value = { ...covers.value, [key]: g.preview || g.url }))
}

onMounted(() => {
  if (props.stickers) return void load()
  void loadFavourites()
  cover('trending', '')
  for (const k of terms) cover(k, t(`gifs.categories.${k}`))
})
const favouriteCover = computed(() => favouriteGifs.value[0]?.preview || favouriteGifs.value[0]?.url)

const shown = computed(() => (view.value === 'favourites' ? favouriteGifs.value : gifs.value))
const busy = computed(() => (view.value === 'favourites' ? favouritesLoading.value : loading.value) && !shown.value.length)
const failed = computed(() => (view.value === 'favourites' ? favouritesError.value : error.value))
const empty = computed(() => (view.value === 'favourites' ? t('gifs.starToKeep') : props.stickers ? t('gifs.noStickers') : t('gifs.noneFound')))
const heading = computed(() => (view.value === 'favourites' ? t('gifs.favourites') : view.value === 'trending' && !props.stickers ? t('gifs.trendingGifs') : ''))
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-3">
    <div class="flex items-center gap-1">
      <Button v-if="!stickers && view !== 'tiles'" variant="ghost" square type="button" :aria-label="t('common.back')" @click="back"><ArrowLeft /></Button>
      <Input
        v-model="query"
        :label="stickers ? t('gifs.searchStickers') : t('gifs.search')"
        hide-label
        :placeholder="stickers ? t('gifs.searchStickersPlaceholder') : t('gifs.searchPlaceholder')"
        autocomplete="off"
        class="flex-1"
      >
        <template #leading><Search /></template>
      </Input>
    </div>
    <p v-if="heading" class="text-sm font-bold">{{ heading }}</p>
    <div class="min-h-0 flex-1 overflow-y-auto">
      <!-- Tiles, like Discord's: a GIF behind each, darkened, the name over it. -->
      <div v-if="view === 'tiles'" class="grid grid-cols-2 gap-2">
        <button
          v-for="tile in [
            { key: 'favourites', label: t('gifs.favourites'), icon: Star, src: favouriteCover, go: () => open('favourites') },
            { key: 'trending', label: t('gifs.trendingGifs'), icon: TrendingUp, src: covers.trending, go: () => open('trending') },
            ...terms.map((k) => ({ key: k, label: t(`gifs.categories.${k}`), icon: undefined, src: covers[k], go: () => (query = t(`gifs.categories.${k}`)) })),
          ]"
          :key="tile.key"
          type="button"
          class="relative flex h-20 items-center justify-center gap-1.5 overflow-hidden rounded-md bg-ink/10 font-bold text-white focus-visible:outline-2 focus-visible:outline-focus"
          @click="tile.go()"
        >
          <img v-if="tile.src" :src="tile.src" alt="" class="absolute inset-0 size-full object-cover" loading="lazy" />
          <span class="absolute inset-0 bg-black/50 transition-colors hover:bg-black/35" aria-hidden="true" />
          <component :is="tile.icon" v-if="tile.icon" class="relative size-4" aria-hidden="true" />
          <span class="relative [text-shadow:0_1px_2px_rgb(0_0_0/0.6)]">{{ tile.label }}</span>
        </button>
      </div>
      <div v-else-if="busy" class="flex h-full min-h-40 items-center justify-center"><Spinner :label="t('gifs.loading')" /></div>
      <p v-else-if="failed" class="text-sm text-red-fg" role="alert">{{ failed }}</p>
      <div v-else-if="!shown.length" class="flex h-full min-h-40 flex-col items-center justify-center gap-2 text-center text-sm text-ink/65">
        <Star v-if="view === 'favourites'" class="size-6" aria-hidden="true" />
        <p>{{ empty }}</p>
      </div>
      <div v-else :class="stickers ? 'grid grid-cols-3 gap-2' : 'columns-2 gap-2'">
        <div v-for="g in shown" :key="g.url" class="group relative mb-2 break-inside-avoid">
          <button
            type="button"
            class="block w-full overflow-hidden rounded-md hover:bg-hover focus-visible:outline-2 focus-visible:outline-focus"
            @click="emit('pick', g)"
          >
            <!-- Space kept at its shape while it loads, then it fades in. -->
            <Picture
              :src="g.preview || g.url"
              :alt="g.title || t('attachments.gif')"
              :width="stickers ? undefined : g.width || undefined"
              :height="stickers ? undefined : g.height || undefined"
              :fit="stickers ? 'contain' : 'cover'"
              :class="['w-full', stickers ? 'aspect-square bg-transparent' : 'bg-ink/10']"
            />
          </button>
          <GifStar v-if="!stickers" :gif="g" />
        </div>
      </div>
    </div>
    <!-- Giphy requires this wherever its search is used (text is enough). -->
    <p class="text-xs text-ink/65">{{ t('gifs.poweredBy') }}</p>
  </div>
</template>
