// Phones: a chat slides in from the right as it opens from the list, and
// swiping right on it slides it off again, back to the list underneath
// (like a phone's own apps; home screen apps have no back gesture of their
// own). Touch events, so the swipe can stop the page scrolling sideways.
import { computed, onBeforeUnmount, ref, watch, type Ref } from 'vue'
import { useRouter } from 'vue-router'

const phone = () => window.matchMedia('(max-width: 767px)').matches
const reducedMotion = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches

/**
 * `el`: the chat, laid over the list on a phone. `list`: where back goes
 * (e.g. "/messages"). Gives the chat's style while it moves, whether the
 * list underneath shows, whether it slid in, and `back()` to slide it off.
 */
export function useSwipeBack(el: Ref<HTMLElement | undefined>, list: string) {
  const router = useRouter()
  const dx = ref<number>()
  const settling = ref(false)
  // Opened from the list just now (not a link, a notification or a reload).
  const back = (window.history.state as { back?: string } | null)?.back ?? ''
  const fromList = back === list || back.startsWith(`${list}?`)
  const slidIn = fromList && phone() && !reducedMotion()

  let leaveTimer: ReturnType<typeof setTimeout> | undefined
  let springTimer: ReturnType<typeof setTimeout> | undefined
  function clearTimers() {
    clearTimeout(leaveTimer)
    clearTimeout(springTimer)
    leaveTimer = undefined
    springTimer = undefined
  }
  function leave() {
    if (fromList) router.back()
    else void router.push(list)
  }
  /** Slides it off to the right, then goes back to the list. */
  function slideOff() {
    const w = el.value?.clientWidth ?? window.innerWidth
    if (!phone() || reducedMotion()) return leave()
    clearTimers()
    settling.value = true
    dx.value = w
    leaveTimer = setTimeout(leave, 200)
  }

  let touch: { x: number; y: number; t: number; v: number; lastX: number; lastT: number; decided?: 'swipe' | 'other' } | undefined
  function start(e: TouchEvent) {
    const t = e.touches[0]
    if (!phone() || !t || e.touches.length > 1 || settling.value) return
    // From the screen's very left edge: that opens the sidebar (Keston UI's AppShell).
    if (t.clientX <= 24) return
    // Text boxes, sliders (voice messages) and rows that scroll sideways keep their own.
    const target = e.target as HTMLElement
    if (target.closest('input, textarea, [contenteditable="true"], [role="slider"], [data-no-swipe]')) return
    for (let n: HTMLElement | null = target; n && n !== el.value; n = n.parentElement) {
      const o = getComputedStyle(n).overflowX
      if ((o === 'auto' || o === 'scroll') && n.scrollWidth > n.clientWidth + 1 && n.scrollLeft > 0) return
    }
    touch = { x: t.clientX, y: t.clientY, t: e.timeStamp, v: 0, lastX: t.clientX, lastT: e.timeStamp }
  }
  function move(e: TouchEvent) {
    const t = e.touches[0]
    if (!touch || !t) return
    const x = t.clientX - touch.x
    const y = t.clientY - touch.y
    if (!touch.decided) {
      if (Math.abs(x) < 10 && Math.abs(y) < 10) return
      touch.decided = x > 0 && Math.abs(x) > Math.abs(y) * 1.5 ? 'swipe' : 'other'
    }
    if (touch.decided !== 'swipe') return
    if (e.cancelable) e.preventDefault()
    const dt = e.timeStamp - touch.lastT
    if (dt > 0) touch.v = (t.clientX - touch.lastX) / dt
    touch.lastX = t.clientX
    touch.lastT = e.timeStamp
    dx.value = Math.max(0, x)
  }
  function end() {
    const d = touch
    touch = undefined
    if (d?.decided !== 'swipe' || dx.value === undefined) return
    const w = el.value?.clientWidth ?? window.innerWidth
    // Far enough, or flicked: off it goes. Otherwise it springs back.
    if (dx.value > w * 0.35 || d.v > 0.5) return slideOff()
    clearTimers()
    settling.value = true
    dx.value = 0
    springTimer = setTimeout(() => {
      settling.value = false
      dx.value = undefined
    }, 200)
  }

  watch(el, (now, before) => {
    before?.removeEventListener('touchstart', start)
    before?.removeEventListener('touchmove', move)
    before?.removeEventListener('touchend', end)
    before?.removeEventListener('touchcancel', end)
    if (!now) return
    now.addEventListener('touchstart', start, { passive: true })
    now.addEventListener('touchmove', move, { passive: false })
    now.addEventListener('touchend', end)
    now.addEventListener('touchcancel', end)
  })
  onBeforeUnmount(() => {
    clearTimers()
    el.value?.removeEventListener('touchstart', start)
    el.value?.removeEventListener('touchmove', move)
    el.value?.removeEventListener('touchend', end)
    el.value?.removeEventListener('touchcancel', end)
  })

  const style = computed(() =>
    dx.value === undefined ? undefined : { transform: `translateX(${dx.value}px)`, transition: settling.value ? 'transform 200ms ease-out' : 'none' },
  )
  /** The list underneath shows while the chat's moved. */
  const revealing = computed(() => dx.value !== undefined && dx.value > 0)
  return { style, revealing, slidIn, slideOff }
}
