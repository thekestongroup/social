// The phone's status bar (iOS draws it in the page's theme-color when the
// app's on the Home Screen; Android colours its bar the same way): brand
// orange on the start screen, then the colour of the top of the page, so it
// blends in, following light and dark. iOS picks a light or dark clock to
// suit.
const ORANGE = '#d9531e'

function meta() {
  let m = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
  if (!m) {
    m = document.createElement('meta')
    m.name = 'theme-color'
    document.head.append(m)
  }
  return m
}

// Any CSS colour (the theme's are oklch) as #rrggbb, which every browser takes.
const canvas = typeof document === 'undefined' ? undefined : document.createElement('canvas')
function hex(colour: string) {
  const ctx = canvas?.getContext('2d', { willReadFrequently: true })
  if (!ctx) return colour
  ctx.clearRect(0, 0, 1, 1)
  ctx.fillStyle = colour
  ctx.fillRect(0, 0, 1, 1)
  const [r, g, b] = ctx.getImageData(0, 0, 1, 1).data
  return `#${[r, g, b].map((n) => n!.toString(16).padStart(2, '0')).join('')}`
}

// The first solid background under the very top of the page (the header,
// usually), else the page's.
function topColour() {
  let el = document.elementFromPoint(window.innerWidth / 2, 1)
  while (el && el !== document.documentElement) {
    const c = getComputedStyle(el).backgroundColor
    const alpha = /rgba?\([^)]*,\s*([\d.]+)\)$/.exec(c)?.[1] ?? (c.includes('/') ? c.split('/')[1]!.replace(')', '').trim() : '1')
    if (c !== 'transparent' && parseFloat(alpha) >= 0.99) return c
    el = el.parentElement
  }
  return getComputedStyle(document.body).backgroundColor
}

let following = false
let frame = 0
/** The status bar to the top of the page's colour (now, and whenever it might change). */
export function followPage() {
  following = true
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(() => {
    if (following) meta().content = hex(topColour())
  })
}

/** Back to orange, with the start screen. */
export function startScreenColour() {
  following = false
  cancelAnimationFrame(frame)
  meta().content = ORANGE
}

/** Keeps it in step: theme switched (here or on the device), or another page. */
export function watchStatusBar(afterNavigate: (fn: () => void) => void) {
  const update = () => following && followPage()
  new MutationObserver(update).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'class', 'style'] })
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', update)
  afterNavigate(() => setTimeout(update, 50))
}
