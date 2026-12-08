import { useNotifications } from '@thekestongroup/ui'
import { ref } from 'vue'
import { api, type Attachment, type Gif } from './api'
import { t } from '../i18n'

/**
 * Your favourite GIFs (starred in the GIF picker, or on a GIF someone sent),
 * shared by every page: loaded once, then kept here as you star and unstar.
 */
export const favouriteGifs = ref<Gif[]>([])
let loaded: Promise<void> | undefined

export function loadFavouriteGifs(force = false): Promise<void> {
  if (!loaded || force)
    loaded = api
      .gifFavourites()
      .then((list) => {
        favouriteGifs.value = list
      })
      .catch((e) => {
        loaded = undefined
        throw e
      })
  return loaded
}

export const isFavouriteGif = (url?: string) => !!url && favouriteGifs.value.some((g) => g.url === url)

/** A GIF attached to a message or post, as the picker has them. */
export const gifOf = (a: Attachment): Gif => ({ url: a.url ?? '', preview: a.preview || a.url || '', width: a.width ?? 0, height: a.height ?? 0, title: a.title ?? '' })

/** Stars a GIF, or takes its star off: at once here, then on the server. */
export function useFavouriteGif() {
  const { notify } = useNotifications()
  return async function toggle(gif: Gif) {
    const on = !isFavouriteGif(gif.url)
    const before = favouriteGifs.value
    favouriteGifs.value = on ? [gif, ...before] : before.filter((g) => g.url !== gif.url)
    try {
      await api.favouriteGif(gif, on)
    } catch (e) {
      favouriteGifs.value = before
      notify({ type: 'error', title: on ? t('gifs.couldntFavourite') : t('gifs.couldntUnfavourite'), description: e instanceof Error ? e.message : String(e) })
    }
  }
}
