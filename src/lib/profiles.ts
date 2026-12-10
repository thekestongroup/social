import { reactive } from 'vue'
import { api } from './api'

/**
 * People's names and pictures as they are now: someone who's just changed
 * theirs in Keston ID (a live "profile" event) shows the new ones straight
 * away everywhere, without reloading the chats and messages they're in.
 */
export const freshProfiles = reactive(new Map<string, { name: string; picture?: string; handle?: string }>())

/** Someone, with their newest name and picture if they've changed. */
export function current<T extends { id: string; name: string; picture?: string; handle?: string }>(u: T): T {
  const fresh = freshProfiles.get(u.id)
  return fresh ? { ...u, ...fresh } : u
}

/** Someone's name or picture changed: fetch the new ones. */
export async function refreshProfile(id: string) {
  const p = await api.person(id)
  freshProfiles.set(id, { name: p.user.name, picture: p.user.picture, handle: p.user.handle })
}
