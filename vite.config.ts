import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig, type Plugin } from 'vite'
import pkg from './package.json' with { type: 'json' }
import { pwa } from './pwa/plugin.ts'

// KESTON_UI_SRC points at the Keston UI checkout's src folder, to use it
// before it's released (like Keston Admin).
const uiSrc = process.env.KESTON_UI_SRC

// Twemoji's pictures at /emoji/ (Keston UI's Emoji, EmojiText, EmojiPicker).
// (Imported by name held in a variable, so it comes from the checkout when KESTON_UI_SRC is set.)
const emojiPlugin: string = uiSrc ? `${uiSrc}/emoji/keston-emoji.js` : '@thekestongroup/ui/vite-emoji'
const { kestonEmoji } = (await import(emojiPlugin)) as { kestonEmoji: (options?: { path?: string }) => Plugin }

export default defineConfig({
  plugins: [vue(), tailwindcss(), kestonEmoji(), pwa({ name: 'keston-social' })],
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
          { find: /^@thekestongroup\/ui\/vite-emoji$/, replacement: `${uiSrc}/emoji/keston-emoji.js` },
        ]
      : [],
  },
  server: { port: 5190, fs: { allow: ['.', ...(uiSrc ? [uiSrc.replace(/\/src$/, '')] : [])] } },
})
