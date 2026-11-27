import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import { VitePWA } from 'vite-plugin-pwa'

// A static, client-only app: `bun run build` writes dist, which any static
// host serves. Set BASE_URL when it is served from a subpath, such as a
// GitHub Pages project site.
const base = `${(process.env.BASE_URL ?? '/').replace(/\/+$/, '')}/`
// The sample casts, which are opened as files, not as the inspector, which
// is what an address naming one in its query is, like ?url=/samples/a.cast.
const samplesPath = `${base.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}samples/`

export default defineConfig({
  base,
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: { host: '0.0.0.0' },
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      registerType: 'prompt',
      injectRegister: false,
      includeAssets: ['favicon.svg', 'apple-touch-icon.png'],
      manifest: {
        name: 'reel inspector',
        short_name: 'reel inspector',
        description: 'Inspect reel and steep .cast recordings: replay frames, events, escape sequences, and annotations.',
        theme_color: '#000000',
        background_color: '#000000',
        display: 'standalone',
        icons: [
          { src: 'pwa-192.png', sizes: '192x192', type: 'image/png' },
          { src: 'pwa-512.png', sizes: '512x512', type: 'image/png' },
          { src: 'pwa-maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
      workbox: {
        // reel itself, which the worker needs to run offline. The hashed
        // module is fetched once, as its name already changes with it.
        globPatterns: ['**/*.{js,css,html,svg,png,woff2,gzip}'],
        globIgnores: ['samples/**'],
        maximumFileSizeToCacheInBytes: 32 * 1024 * 1024,
        navigateFallback: 'index.html',
        navigateFallbackDenylist: [new RegExp(`^${samplesPath}`)],
        // A first visit is served from the cache as soon as it's filled, so
        // a sample opened then is there offline too. Updates still wait.
        clientsClaim: true,
        runtimeCaching: [{
          // Only this site's samples are cached as they're opened. The
          // service worker is generated from this function's source, so it
          // finds the samples from its own scope, not this file's variables.
          urlPattern: ({ url, sameOrigin }) => sameOrigin && url.pathname.startsWith(new URL('samples/', (globalThis as unknown as { registration: { scope: string } }).registration.scope).pathname),
          handler: 'StaleWhileRevalidate',
          options: { cacheName: 'samples' },
        }],
      },
    }),
  ],
})
