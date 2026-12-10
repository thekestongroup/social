// The start screen (in index.html): brand orange with the mark, from the
// first paint. Faded out, the mark growing a little as it goes, like an app
// opening, once the first page is ready.
let gone = false
export function hideSplash() {
  const el = document.getElementById('splash')
  if (gone || !el) return
  gone = true
  // After the page underneath has drawn.
  requestAnimationFrame(() =>
    requestAnimationFrame(() => {
      el.classList.add('out')
      setTimeout(() => el.remove(), 350)
    }),
  )
}
