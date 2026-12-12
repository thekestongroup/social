/**
 * Splits what someone wrote into text, @mentions and #hashtags, the same way
 * the API finds them (api/internal/text): a mention or hashtag starts after
 * the start, a space or punctuation (not inside a word, an email address or
 * a link).
 */
export type Part =
  | { kind: 'text'; text: string }
  | { kind: 'mention'; text: string; handle: string }
  | { kind: 'tag'; text: string; tag: string }
  | { kind: 'link'; text: string; href: string }

const word = /[\p{L}\p{N}_]/u
const handleChar = /[A-Za-z0-9_]/
const urlPrefix = /^https?:\/\/[^\s<>]+/i

function splitUrl(raw: string): { href: string; trailing: string } {
  let href = raw
  let trailing = ''
  while (href.length > 0 && /[.,;:!?\]})'"]/.test(href[href.length - 1])) {
    if (href[href.length - 1] === ')') {
      const opens = (href.match(/\(/g) ?? []).length
      const closes = (href.match(/\)/g) ?? []).length
      if (closes <= opens) break
    }
    trailing = href[href.length - 1] + trailing
    href = href.slice(0, -1)
  }
  return { href, trailing }
}

export function parse(s: string): Part[] {
  const parts: Part[] = []
  const chars = Array.from(s)
  let text = ''
  let i = 0
  while (i < chars.length) {
    const c = chars[i]
    const prev = i > 0 ? chars[i - 1] : ''
    if ((c === 'h' || c === 'H') && (prev === '' || /[\s([{<"'“‘]/.test(prev))) {
      const rest = chars.slice(i).join('')
      const m = urlPrefix.exec(rest)
      if (m) {
        const { href } = splitUrl(m[0])
        if (href.length > 8) {
          if (text) parts.push({ kind: 'text', text })
          text = ''
          parts.push({ kind: 'link', text: href, href })
          i += Array.from(href).length
          continue
        }
      }
    }
    if ((c === '@' || c === '#') && (prev === '' || (!word.test(prev) && !'@#./&='.includes(prev)))) {
      const ok = c === '@' ? (ch: string) => handleChar.test(ch) : (ch: string) => word.test(ch)
      let j = i + 1
      while (j < chars.length && ok(chars[j])) j++
      const name = chars.slice(i + 1, j).join('')
      const next = chars[j] ?? ''
      const n = j - i - 1
      const fits = c === '@' ? n >= 3 && n <= 30 : n >= 1 && n <= 50 && /\p{L}/u.test(name)
      if (fits && !word.test(next)) {
        if (text) parts.push({ kind: 'text', text })
        text = ''
        const raw = c + name
        parts.push(c === '@' ? { kind: 'mention', text: raw, handle: name.toLowerCase() } : { kind: 'tag', text: raw, tag: name.toLowerCase() })
        i = j
        continue
      }
    }
    text += c
    i++
  }
  if (text) parts.push({ kind: 'text', text })
  return parts
}

/** Returns the first public http(s) URL in text, if any. */
export function firstUrl(s: string): string | undefined {
  for (const part of parse(s)) {
    if (part.kind === 'link') return part.href
  }
  return undefined
}

/** The @username being typed just before the cursor (for suggestions), if any. */
export function mentionAt(s: string, cursor: number): { start: number; query: string } | undefined {
  const before = s.slice(0, cursor)
  // A username, or an email address ("@ben@example.com") to find someone by.
  const m = /(^|[^\p{L}\p{N}_@#./&=])@([A-Za-z0-9_](?:[A-Za-z0-9_.+-]*(?:@[A-Za-z0-9.-]*)?)?|)$/u.exec(before)
  if (m && m[2].length > 254) return undefined
  if (!m) return undefined
  return { start: cursor - m[2].length - 1, query: m[2] }
}
