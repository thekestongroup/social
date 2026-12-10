// The start screen (in index.html): brand orange with the mark, from the
// first paint. Faded out, the mark growing a little as it goes, like an app
// opening, once the first page is ready. Kept (hidden), so it can cover the
// app again while it restarts into a new version.
import { followPage, startScreenColour } from './statusBar'

let gone = false
export function hideSplash() {
  const el = document.getElementById('splash')
  if (gone || !el) return
  gone = true
  // After the page underneath has drawn.
  requestAnimationFrame(() =>
    requestAnimationFrame(() => {
      el.classList.add('out')
      // The status bar to the page's colour as it fades (the fading screen
      // takes no taps, so the colour's found from the page under it).
      followPage()
      setTimeout(() => (el.hidden = true), 350)
    }),
  )
}

/** Back to the start screen at once, e.g. just before restarting into a new version. */
export function showSplash() {
  const el = document.getElementById('splash')
  if (!el) return
  el.classList.remove('out')
  el.hidden = false
  startScreenColour()
}
