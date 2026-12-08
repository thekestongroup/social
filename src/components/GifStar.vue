<script setup lang="ts">
// The star on a GIF: adds it to your favourites, or takes it off. Shows on
// hover or focus (always on touch screens, and once it's a favourite).
import { Star } from '@lucide/vue'
import { Button } from '@thekestongroup/ui'
import { computed } from 'vue'
import type { Gif } from '../lib/api'
import { isFavouriteGif, useFavouriteGif } from '../lib/gifs'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()

const props = defineProps<{ gif: Gif }>()
const on = computed(() => isFavouriteGif(props.gif.url))
const toggle = useFavouriteGif()
</script>

<template>
  <Button
    variant="ghost"
    size="sm"
    square
    type="button"
    :aria-label="on ? t('gifs.unfavourite') : t('gifs.favourite')"
    :aria-pressed="on"
    :class="[
      'absolute top-1.5 right-1.5 bg-black/60 text-white hover:bg-black/80 focus-visible:opacity-100 [@media(hover:none)]:opacity-100',
      on ? 'opacity-100' : 'opacity-0 group-hover:opacity-100',
    ]"
    @click.stop.prevent="toggle(gif)"
  >
    <Star class="size-4" :fill="on ? 'currentColor' : 'none'" aria-hidden="true" />
  </Button>
</template>
