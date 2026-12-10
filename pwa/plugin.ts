// Builds sw.js (from pwa/sw.js) into the app: the service worker that keeps
// every file of this version of the app on the device, so it opens straight
// away, even on a very slow connection or none. Data (the API, uploaded
// files) is never kept: that always comes fresh.
import { createHash } from 'node:crypto'
import { readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import type { Plugin, ResolvedConfig } from 'vite'

/**
 * Files that needn't be kept up front: maps, .woff (every browser that can
 * install the app uses .woff2), and the emoji pictures (thousands; each is
 * kept the first time it's shown, see sw.js), and iOS's start screens
 * (iOS keeps its own copy when the app's added to the home screen).
 */
const skip = (f: string) => f.endsWith('.map') || f.endsWith('.woff') || f === 'sw.js' || f.startsWith('emoji/') || f.startsWith('startup/')

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name)
    return statSync(p).isDirectory() ? walk(p) : [p]
  })
}

export function pwa(options: { name: string }): Plugin {
  let config: ResolvedConfig
  return {
    name: 'keston-pwa',
    apply: 'build',
    configResolved(c) {
      config = c
    },
    closeBundle() {
      const out = config.build.outDir
      const files = walk(out)
        .map((p) => relative(out, p).split(sep).join('/'))
        .filter((f) => !skip(f))
        .sort()
      const hash = createHash('sha256')
      for (const f of files) hash.update(f).update(readFileSync(join(out, f)))
      const version = hash.digest('hex').slice(0, 12)
      const template = readFileSync(new URL('./sw.js', import.meta.url), 'utf8')
      const sw = template
        .replace('__NAME__', JSON.stringify(options.name))
        .replace('__VERSION__', JSON.stringify(version))
        .replace('__FILES__', JSON.stringify(files.map((f) => (f === 'index.html' ? '/' : `/${f}`))))
      writeFileSync(join(out, 'sw.js'), sw)
    },
  }
}
