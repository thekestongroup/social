// The app on this device (see pwa/sw.js): every file of it kept, so it opens
// straight away however slow the connection. When a new version has
// downloaded, offer to switch to it.
import { useNotifications } from '@thekestongroup/ui'

export function startPWA(t: (key: string) => string) {
  if (!('serviceWorker' in navigator) || !import.meta.env.PROD) return
  const { notify } = useNotifications()
  let offered = false
  const offer = (waiting: ServiceWorker) => {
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
    location.reload()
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
    })
  })
}
