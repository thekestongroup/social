/**
 * Where the caret (at `pos`) is in a textarea, in pixels from its top-left
 * (inside its border), as a copy of it laid out the same way measures it.
 */
export function caretOffset(el: HTMLTextAreaElement, pos: number): { top: number; left: number; height: number } {
  const style = getComputedStyle(el)
  const copy = document.createElement('div')
  for (const p of [
    'boxSizing', 'width', 'paddingTop', 'paddingRight', 'paddingBottom', 'paddingLeft',
    'borderTopWidth', 'borderRightWidth', 'borderBottomWidth', 'borderLeftWidth', 'borderStyle',
    'fontStyle', 'fontVariant', 'fontWeight', 'fontStretch', 'fontSize', 'lineHeight', 'fontFamily',
    'textAlign', 'textTransform', 'textIndent', 'letterSpacing', 'wordSpacing', 'tabSize',
  ] as const)
    copy.style[p] = style[p]
  Object.assign(copy.style, { position: 'absolute', visibility: 'hidden', top: '0', left: '-9999px', whiteSpace: 'pre-wrap', overflowWrap: 'break-word' })
  copy.textContent = el.value.slice(0, pos)
  const mark = document.createElement('span')
  mark.textContent = el.value.slice(pos) || '.'
  copy.appendChild(mark)
  document.body.appendChild(copy)
  const height = parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.4
  const out = {
    top: mark.offsetTop - el.scrollTop - parseFloat(style.borderTopWidth),
    left: mark.offsetLeft - el.scrollLeft - parseFloat(style.borderLeftWidth),
    height,
  }
  copy.remove()
  return out
}
