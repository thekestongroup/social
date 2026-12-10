import type { Gif } from './api'
import { me } from './session'
import { t } from '../i18n'

/**
 * GIF search, straight from Giphy: its rules are that searches come from
 * the browser (not through our server), aren't cached, and keep its links,
 * order and results as they are.
 * https://developers.giphy.com/docs/api/#attribution-policy
 */

interface GiphyImage {
  url?: string
  width?: string
  height?: string
}
interface GiphyResult {
  title?: string
  images?: { fixed_width?: GiphyImage; downsized_medium?: GiphyImage }
}

/** What's trending, or a search: GIFs, or stickers (GIFs with see-through backgrounds). */
export async function searchGifs(query: string, signal?: AbortSignal, stickers = false, limit = 24): Promise<Gif[]> {
  const giphy = me.value?.giphy
  if (!giphy) throw new Error(t('gifs.notSetUp'))
  const q = query.trim()
  const params = new URLSearchParams({ api_key: giphy.key, limit: String(limit), rating: giphy.rating, bundle: 'messaging_non_clips' })
  if (q) params.set('q', q.slice(0, 50))
  const res = await fetch(`https://api.giphy.com/v1/${stickers ? 'stickers' : 'gifs'}/${q ? 'search' : 'trending'}?${params}`, { signal })
  if (res.status === 429) throw new Error(t('gifs.tooManySearches'))
  if (!res.ok) throw new Error(t('gifs.couldntLoad'))
  const { data } = (await res.json()) as { data: GiphyResult[] }
  return data.flatMap((d) => {
    const preview = d.images?.fixed_width
    const full = d.images?.downsized_medium?.url ? d.images.downsized_medium : preview
    if (!full?.url) return []
    return [{ url: full.url, preview: preview?.url ?? full.url, width: Number(full.width) || 0, height: Number(full.height) || 0, title: d.title ?? '' }]
  })
}

// The picture behind each category tile: the top GIF for it, looked up once
// while the app's open (in memory only).
const covers = new Map<string, Promise<Gif | undefined>>()
/** The top GIF for a search (or what's trending, for ''), for a category tile. */
export function gifCover(query: string): Promise<Gif | undefined> {
  let p = covers.get(query)
  if (!p) {
    p = searchGifs(query, undefined, false, 1).then((g) => g[0]).catch(() => (covers.delete(query), undefined))
    covers.set(query, p)
  }
  return p
}
