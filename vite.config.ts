import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'
import pkg from './package.json' with { type: 'json' }
import { pwa } from './pwa/plugin.ts'

// KESTON_UI_SRC points at the Keston UI checkout's src folder, to use it
// before it's released (like Keston Admin).
const uiSrc = process.env.KESTON_UI_SRC

export default defineConfig({
  plugins: [vue(), tailwindcss(), pwa({ name: 'keston-social' })],
  define: {
    __APP_VERSION__: JSON.stringify(pkg.version),
    __APP_BUILD__: JSON.stringify((process.env.GITHUB_SHA ?? '').slice(0, 7)),
  },
  resolve: {
    // One copy of these, whichever package asks.
    dedupe: ['vue', 'vue-i18n'],
    alias: uiSrc
      ? [
          { find: /^@thekestongroup\/ui\/theme\.css$/, replacement: `${uiSrc}/styles/theme.css` },
          { find: /^@thekestongroup\/ui$/, replacement: `${uiSrc}/index.ts` },
        ]
      : [],
  },
  server: { port: 5190, fs: { allow: ['.', ...(uiSrc ? [uiSrc.replace(/\/src$/, '')] : [])] } },
})
