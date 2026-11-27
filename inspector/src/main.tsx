import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { registerSW } from 'virtual:pwa-register'
import { toast } from '@/components/ui/toaster'
import { App } from '@/App'
import { boot, restore } from '@/inspector'
import '@/styles.css'

// The address names the cast and how it is viewed, so a reload, or each of
// several tabs, returns to its own.
boot()
void restore()

createRoot(document.getElementById('app')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)

// Installed or not, the inspector works offline once it has loaded. A new
// version waits until this tab asks for it, so a reload never interrupts a
// cast: not even when another tab has taken it, which reloads only that tab.
let registration: ServiceWorkerRegistration | undefined
const update = registerSW({
  onRegisteredSW: (_, r) => {
    registration = r
  },
  onNeedRefresh() {
    toast('A new version of the inspector is ready', {
      duration: Infinity,
      action: {
        label: 'Reload',
        onAction: () => {
          // Another tab has already taken it: this one is served by it.
          if (!registration?.waiting) {
            location.reload()
            return
          }
          navigator.serviceWorker.addEventListener('controllerchange', () => location.reload(), { once: true })
          void update()
        },
      },
    })
  },
  onNeedReload() {},
})
