import { ref } from 'vue'
import { api } from './api'
import { t } from '../i18n'
import { freshProfiles } from './profiles'

/**
 * Nicknames: what you call people, only for you. They're kept in Keston ID,
 * so they're the same in every Keston app; here they're shown in place of
 * people's names.
 */
export const nicknames = ref<Record<string, string>>({})

export async function loadNicknames() {
  const list = await api.nicknames()
  nicknames.value = Object.fromEntries(list.map((n) => [n.userId, n.nickname]))
}

/** Sets (or with "", takes off) your nickname for someone. */
export async function setNickname(userId: string, nickname: string) {
  const saved = await api.setNickname(userId, nickname)
  const next = { ...nicknames.value }
  if (saved.nickname) next[userId] = saved.nickname
  else delete next[userId]
  nicknames.value = next
}

/** What to call someone: your nickname for them, or their name. */
export function displayName(u: { id: string; name: string; email?: string } | null | undefined): string {
  if (!u) return t('people.deleted')
  return nicknames.value[u.id] || freshProfiles.get(u.id)?.name || u.name || u.email || t('people.someone')
}
