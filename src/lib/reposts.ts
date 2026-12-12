// Reposts, like TikTok: sharing someone's post, video or Short with your
// followers. It shows in their Following feed as "Bob reposted".
import { useNotifications } from '@thekestongroup/ui'
import { useI18n } from 'vue-i18n'
import { api, type Post } from './api'
import { displayName } from './nicknames'
import { me } from './session'

export function useReposts() {
  const { t } = useI18n()
  const { notify } = useNotifications()

  /** Whether you may repost it: someone else's, and not a reply. */
  const canRepost = (p: Post) => !p.replyTo && p.author.id !== me.value?.user.id

  /** "Bob reposted", "You and Bob reposted", "Bob, Dana and others reposted". */
  function repostedBy(p: Post): string {
    const names = (p.repostedBy ?? []).map((u) => (u.id === me.value?.user.id ? t('posts.you') : displayName(u) ?? ''))
    if (!names.length) return ''
    if (names.length === 1) return t('posts.repostedBy.one', { a: names[0] })
    if (names.length === 2 || p.reposts <= 2) return t('posts.repostedBy.two', { a: names[0], b: names[1] })
    return t('posts.repostedBy.more', { a: names[0], b: names[1] })
  }

  /** Repost it (or undo that), straight away, then as the server says. */
  async function toggle(p: Post) {
    const on = !p.reposted
    const was = { reposts: p.reposts, reposted: p.reposted, repostedBy: p.repostedBy }
    p.reposted = on
    p.reposts += on ? 1 : -1
    try {
      Object.assign(p, await api.repost(p.id, on))
      if (on) notify({ type: 'success', title: t('posts.repostedTitle'), description: t('posts.repostedBody') })
    } catch (e) {
      Object.assign(p, was)
      notify({ type: 'error', title: t('posts.couldntRepost'), description: e instanceof Error ? e.message : String(e) })
    }
  }

  return { canRepost, repostedBy, toggle }
}
