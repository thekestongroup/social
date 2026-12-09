// Using Keston Social as an app (installing it to the home screen), for the
// "Use as an app" button. Phones only for now.
import { ref } from 'vue'

export type Platform = 'ios' | 'android' | 'other'

const ua = navigator.userAgent
// (iPads say they're Macs, but have a touch screen.)
export const platform: Platform = /Android/.test(ua)
  ? 'android'
  : /iPhone|iPad|iPod/.test(ua) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
    ? 'ios'
    : 'other'

/** Already open as the installed app. */
export const installed = ref(
  window.matchMedia('(display-mode: standalone)').matches || (navigator as Navigator & { standalone?: boolean }).standalone === true,
)

interface InstallPrompt extends Event {
  prompt(): Promise<void>
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>
}
/** The browser's own install prompt, when it offers one (Chrome on Android). */
export const prompt = ref<InstallPrompt>()
window.addEventListener('beforeinstallprompt', (e) => {
  e.preventDefault()
  prompt.value = e as InstallPrompt
})
window.addEventListener('appinstalled', () => {
  prompt.value = undefined
  installed.value = true
})

/** Asks the browser to install it; true if they said yes. */
export async function install(): Promise<boolean> {
  const p = prompt.value
  if (!p) return false
  await p.prompt()
  const { outcome } = await p.userChoice
  prompt.value = undefined
  return outcome === 'accepted'
}

/** Show "Use as an app": on a phone, in the browser. */
export const offerInstall = platform !== 'other' && !installed.value
