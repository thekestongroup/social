import { initTheme } from '@thekestongroup/ui'
import { createApp } from 'vue'
import App from './App.vue'
import { i18n } from './i18n'
import './lib/install' // catch the browser's install prompt early
import { keepEmojiAhead } from './lib/emoji'
import { startPWA } from './lib/pwa'
import { router } from './router'
import { followPage, watchStatusBar } from './lib/statusBar'
import './style.css'

initTheme()
createApp(App).use(router).use(i18n).mount('#app')
startPWA((key) => i18n.global.t(key))

watchStatusBar((fn) => router.afterEach(() => fn()))
void router.isReady().then(() => setTimeout(followPage, 50))
// Once the app's settled: the common emoji, kept for slow connections and offline.
setTimeout(() => (window.requestIdleCallback ?? setTimeout)(() => void keepEmojiAhead()), 5000)
