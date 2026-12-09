import { initTheme } from '@thekestongroup/ui'
import { createApp } from 'vue'
import App from './App.vue'
import { i18n } from './i18n'
import './lib/install' // catch the browser's install prompt early
import { startPWA } from './lib/pwa'
import { router } from './router'
import './style.css'

initTheme()
createApp(App).use(router).use(i18n).mount('#app')
startPWA((key) => i18n.global.t(key))
