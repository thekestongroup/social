// When pictures and videos load, on this device:
// - auto: straight away, unless the connection's slow (2G) or the browser's
//   saving data; then tap to load each one.
// - always: straight away.
// - tap: only when tapped.
// Their space is kept either way (attachments say how big they are), so
// nothing jumps about when they arrive.
import { computed, ref } from 'vue'

export type MediaLoading = 'auto' | 'always' | 'tap'
const key = 'keston-social-media-loading'

export const mediaLoading = ref<MediaLoading>((localStorage.getItem(key) as MediaLoading) || 'auto')
export function setMediaLoading(v: MediaLoading) {
  mediaLoading.value = v
  localStorage.setItem(key, v)
}

interface Connection extends EventTarget {
  saveData?: boolean
  effectiveType?: string
}
const connection = (navigator as Navigator & { connection?: Connection }).connection
const slow = ref(false)
function check() {
  slow.value = !!connection && (connection.saveData === true || ['slow-2g', '2g'].includes(connection.effectiveType ?? ''))
}
check()
connection?.addEventListener('change', check)

/** Load pictures and videos without being asked. */
export const loadMedia = computed(() => mediaLoading.value === 'always' || (mediaLoading.value === 'auto' && !slow.value))

/** The connection's slow, or the browser's saving data: videos start at their smallest size. */
export const slowConnection = computed(() => slow.value)
