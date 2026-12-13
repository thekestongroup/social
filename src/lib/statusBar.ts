// The phone's status bar (iOS draws it in the page's theme-color when the
// app's on the Home Screen; Android colours its bar the same way): the colour
// of the top of the page, so it blends in, following light and dark. iOS
// picks a light or dark clock to suit. Until the app's running, index.html's
// light and dark guesses stand in.

// One tag, no media: the light and dark guesses make way for the real colour.
function meta() {
  for (const m of document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"][media]')) m.remove()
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

/** The status bar to the top of the page's colour. */
export function followPage() {
  const colour = hex(topColour())
  const m = meta()
  if (m.content !== colour) m.content = colour
}

/** Keeps it in step: theme switched (here or on the device), or another page. */
export function watchStatusBar(afterNavigate: (fn: () => void) => void) {
  // Now, and again once any colour change has finished animating.
  let later: ReturnType<typeof setTimeout> | undefined
  const update = () => {
    followPage()
    clearTimeout(later)
    later = setTimeout(followPage, 400)
  }
  new MutationObserver(update).observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme', 'data-color-theme', 'class', 'style'] })
  window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', update)
  afterNavigate(() => setTimeout(update, 50))
}
