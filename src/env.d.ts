/// <reference types="vite/client" />

// Put in by vite.config.ts.
declare const __APP_VERSION__: string
declare const __APP_BUILD__: string

// hls.js's smaller build (no subtitles, DRM or extra audio tracks): the
// same API, typed as the full one.
declare module 'hls.js/light' {
  export * from 'hls.js'
  export { default } from 'hls.js'
}
