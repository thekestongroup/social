// The app on this device (see pwa/sw.js): every file of it kept, so it opens
// straight away however slow the connection. When a new version has
// downloaded, switch to it straight away if that's harmless (the app's only
// just opened, or isn't on screen), otherwise offer to.
//
// Switching matters beyond the app's look: notifications are shown by the
// service worker that's running, so a new one left waiting (an iPhone app
// can stay open in the background for days) means fixes to them never arrive.
import { useNotifications } from '@thekestongroup/ui'
import { showSplash } from './splash'

export function startPWA(t: (key: string) => string) {
  if (!('serviceWorker' in navigator) || !import.meta.env.PROD) return
  const { notify } = useNotifications()
  const opened = Date.now()
  let offered = false
  let pending: ServiceWorker | undefined
  const offer = (waiting: ServiceWorker) => {
    pending = waiting
    // Just opened (nothing to lose yet) or not on screen: switch now.
    if (Date.now() - opened < 15_000 || document.visibilityState === 'hidden') {
      waiting.postMessage('update')
      return
    }
    if (offered) return
    offered = true
    // Stays until it's used or closed (it has an action).
    notify({
      type: 'info',
      title: t('pwa.updateReady'),
      description: t('pwa.updateDescription'),
      action: { label: t('pwa.update'), onSelect: () => waiting.postMessage('update') },
    })
  }
  // Only when it's taking over from an older version (not the first time).
  let reloading = false
  const hadController = !!navigator.serviceWorker.controller
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (!hadController || reloading) return
    reloading = true
    // Orange, not a blank screen, while it restarts (the new page starts on
    // the same start screen).
    showSplash()
    requestAnimationFrame(() => location.reload())
  })
  void navigator.serviceWorker.register('/sw.js').then((reg) => {
    if (reg.waiting && navigator.serviceWorker.controller) offer(reg.waiting)
    reg.addEventListener('updatefound', () => {
      const sw = reg.installing
      sw?.addEventListener('statechange', () => {
        if (sw.state === 'installed' && navigator.serviceWorker.controller) offer(sw)
      })
    })
    // Look for a new version now and then, and when the app comes back.
    setInterval(() => void reg.update(), 60 * 60 * 1000)
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'visible') void reg.update()
      // Put away with a new version waiting: switch while nobody's looking.
      else if (pending && pending.state === 'installed') pending.postMessage('update')
    })
  })
}
