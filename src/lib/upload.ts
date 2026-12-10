// Videos are uploaded in parts, the way YouTube does: a part that fails is
// tried again (after the connection comes back, if it went), and an upload
// that stops part-way — the page closed, the phone lost signal — carries on
// from where it got to when the same file is picked again. The server then
// processes the video into sizes for every connection (see api/internal/worker).
import { api, ApiError, type Attachment, type Upload } from './api'
import type { MediaInfo } from './videoInfo'

/** Remembers an unfinished upload by the file it's of. */
const savedKey = (f: File) => `keston-social-upload:${f.name}:${f.size}:${f.lastModified}`

/** How many parts go at once. */
const together = 2

export async function uploadVideo(
  file: File,
  info: MediaInfo,
  progress: (sent: number, total: number) => void,
  signal?: AbortSignal,
): Promise<Attachment & { id: string }> {
  let up: Upload | undefined
  const saved = localStorage.getItem(savedKey(file))
  if (saved) {
    try {
      up = await api.uploadStatus(saved)
    } catch {
      localStorage.removeItem(savedKey(file))
    }
  }
  if (!up) {
    up = await api.startUpload({
      kind: 'video',
      contentType: file.type || 'video/mp4',
      size: file.size,
      duration: info.duration,
      width: info.width,
      height: info.height,
    })
    localStorage.setItem(savedKey(file), up.id)
  }
  const u = up
  const have = new Set(u.received)
  const todo = Array.from({ length: u.parts }, (_, n) => n).filter((n) => !have.has(n))
  // Finished parts, plus how far each part on its way has got.
  let sent = file.size - todo.reduce((sum, n) => sum + partLength(u, file.size, n), 0)
  const going = new Map<number, number>()
  const report = () => progress(Math.min(file.size, sent + [...going.values()].reduce((a, b) => a + b, 0)), file.size)
  report()

  let next = 0
  const sender = async () => {
    while (next < todo.length) {
      const n = todo[next++]
      const from = n * u.partSize
      await retrying(() => {
        going.set(n, 0)
        report()
        return api.uploadPart(u.id, n, file.slice(from, from + u.partSize), (loaded) => (going.set(n, loaded), report()), signal)
      }, signal)
      going.delete(n)
      sent += partLength(u, file.size, n)
      report()
    }
  }
  await Promise.all(Array.from({ length: together }, sender))
  const done = await retrying(() => api.completeUpload(u.id), signal)
  localStorage.removeItem(savedKey(file))
  return done
}

const partLength = (u: Upload, size: number, n: number) => Math.min(u.partSize, size - n * u.partSize)

/** Runs send until it works: again after a moment (longer each time), or once
 * back online. Mistakes the server points out (4xx) aren't tried again. */
async function retrying<T>(send: () => Promise<T>, signal?: AbortSignal): Promise<T> {
  for (let attempt = 0; ; attempt++) {
    try {
      return await send()
    } catch (e) {
      if (signal?.aborted) throw e
      const permanent = e instanceof ApiError && e.status >= 400 && e.status < 500 && e.status !== 408 && e.status !== 429
      if (permanent || attempt >= 20) throw e
      await wait(Math.min(30_000, 1000 * 2 ** Math.min(attempt, 5)), signal)
    }
  }
}

function wait(ms: number, signal?: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const done = () => {
      clearTimeout(timer)
      window.removeEventListener('online', done)
      signal?.removeEventListener('abort', aborted)
      resolve()
    }
    const aborted = () => {
      clearTimeout(timer)
      window.removeEventListener('online', done)
      reject(signal?.reason)
    }
    // Offline: wait for the connection rather than the clock.
    const timer = setTimeout(done, navigator.onLine ? ms : 10 * 60_000)
    window.addEventListener('online', done)
    signal?.addEventListener('abort', aborted)
  })
}
