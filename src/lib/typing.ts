import { computed, onBeforeUnmount, ref, type Ref } from 'vue'
import { t } from '../i18n'
import { onLive, type LiveEvent } from './live'
import { nicknames } from './nicknames'

/**
 * Who's typing in a chat or channel: "Bob is typing…". Someone stops typing
 * a few seconds after the last word from them, or when their message arrives
 * (call `stopped` with its author).
 */
export function useTyping(where: (e: LiveEvent) => boolean) {
  const typing: Ref<Map<string, { name: string; timer: ReturnType<typeof setTimeout> }>> = ref(new Map())

  function stopped(userId?: string) {
    if (!userId) return
    const was = typing.value.get(userId)
    if (!was) return
    clearTimeout(was.timer)
    typing.value.delete(userId)
  }

  function clear() {
    for (const { timer } of typing.value.values()) clearTimeout(timer)
    typing.value.clear()
  }

  const stop = onLive((e) => {
    if (e.type !== 'typing' || !e.userId || !where(e)) return
    const id = e.userId
    clearTimeout(typing.value.get(id)?.timer)
    typing.value.set(id, { name: e.userName || t('people.someone'), timer: setTimeout(() => stopped(id), 6000) })
  })
  onBeforeUnmount(() => {
    stop()
    clear()
  })

  /** "Bob is typing…", "Bob and Dana are typing…", "Several people are typing…" (or nothing). */
  const label = computed(() => {
    const names = [...typing.value.entries()].map(([id, x]) => nicknames.value[id] || x.name)
    if (!names.length) return ''
    if (names.length === 1) return t('typing.one', { name: names[0] })
    if (names.length === 2) return t('typing.two', { a: names[0], b: names[1] })
    return t('typing.many')
  })

  return { label, stopped, clear }
}
