import { initTheme } from '@thekestongroup/ui'
import { createApp, watch } from 'vue'
import App from './App.vue'
import { i18n } from './i18n'
import './lib/install' // catch the browser's install prompt early
import { keepEmojiAhead } from './lib/emoji'
import { startPWA } from './lib/pwa'
import { router } from './router'
import { me } from './lib/session'
import { hideSplash } from './lib/splash'
import { watchStatusBar } from './lib/statusBar'
import './style.css'

initTheme()
createApp(App).use(router).use(i18n).mount('#app')
startPWA((key) => i18n.global.t(key))

// The start screen stays until the first page is ready: signed in, with your
// account loaded (or a page that needs neither). Never longer than 10 s.
void router.isReady().then(() => {
  if (router.currentRoute.value.meta.public || me.value) return hideSplash()
  const stop = watch(me, (m) => m && (stop(), hideSplash()))
})
setTimeout(hideSplash, 10_000)
watchStatusBar((fn) => router.afterEach(() => fn()))
// Once the app's settled: the common emoji, kept for slow connections and offline.
setTimeout(() => (window.requestIdleCallback ?? setTimeout)(() => void keepEmojiAhead()), 5000)
