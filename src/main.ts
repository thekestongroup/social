import { createApp } from 'vue'
import { createKestonI18n, initTheme } from '@thekestongroup/ui'
import App from './App.vue'
import { router } from './router'
import './style.css'

initTheme()
createApp(App).use(router).use(createKestonI18n()).mount('#app')
