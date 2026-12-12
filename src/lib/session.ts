import { ref } from 'vue'
import { api, type Chat, type Me, type Server } from './api'
import { t } from '../i18n'
import { displayName } from './nicknames'
import { current, freshProfiles } from './profiles'

/**
 * Who's signed in, and the lists the sidebar shows (their chats and
 * servers), shared by every page.
 */
export const me = ref<Me>()
export const chats = ref<Chat[]>([])
/** The chats have loaded (so no unread messages means none). */
export const chatsLoaded = ref(false)
export const servers = ref<Server[]>([])

export async function loadMe() {
  me.value = await api.me()
  // Your own name and picture, on what you've sent too.
  const u = me.value.user
  freshProfiles.set(u.id, { name: u.name, picture: u.picture, handle: u.handle })
}

export async function loadChats() {
  chats.value = await api.chats()
  chatsLoaded.value = true
}

export async function loadServers() {
  servers.value = await api.servers()
}

/** Someone, as Keston UI's Avatar wants them. */
export function avatarOf(u: { id: string; name: string; picture?: string; email?: string; organisation?: string; personal?: boolean } | null | undefined) {
  if (!u) return { name: t('people.deleted') }
  u = current(u)
  return { name: displayName(u), avatar: u.picture || undefined, email: u.email, organisation: u.personal ? undefined : u.organisation }
}

/** Muted now: no notifications from it, and its unread messages aren't counted. */
export function isMuted(c: Chat): boolean {
  return !!c.mutedForever || (!!c.mutedUntil && Date.parse(c.mutedUntil) > Date.now())
}

/** A chat's name: its own, or who's in it. */
export function chatName(c: Chat): string {
  if (c.name) return c.name
  const others = c.members.filter((m) => m.id !== me.value?.user.id)
  if (!others.length) return t('chats.justYou')
  return others.map((m) => displayName(m)).join(', ')
}

export const count = (n: number) => (n >= 10_000 ? `${Math.round(n / 1000)}k` : n.toLocaleString())
