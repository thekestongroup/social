import { onBeforeUnmount, onMounted, ref } from 'vue'

/**
 * Phones: whether this is a touch phone (narrow, coarse pointer), and how
 * much of the bottom of the window the on-screen keyboard covers, so
 * something can sit just above it.
 */
export function useKeyboard() {
  const phone = ref(false)
  const inset = ref(0)
  const viewportHeight = ref<number | null>(null)
  const query = window.matchMedia('(pointer: coarse) and (max-width: 767px)')
  const update = () => {
    phone.value = query.matches
    const vv = window.visualViewport
    inset.value = vv ? Math.max(0, window.innerHeight - vv.height - vv.offsetTop) : 0
    viewportHeight.value = vv && inset.value > 0 ? Math.round(vv.height) : null
  }
  onMounted(() => {
    update()
    query.addEventListener('change', update)
    window.visualViewport?.addEventListener('resize', update)
    window.visualViewport?.addEventListener('scroll', update)
  })
  onBeforeUnmount(() => {
    query.removeEventListener('change', update)
    window.visualViewport?.removeEventListener('resize', update)
    window.visualViewport?.removeEventListener('scroll', update)
  })
  return { phone, inset, viewportHeight }
}
