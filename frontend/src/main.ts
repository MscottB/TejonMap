import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import './style.css'
import { installErrorReporter } from './utils/errorReporter'
import { installWebViewInputGuards } from './utils/webviewGuard'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)
installErrorReporter(app)

async function bootstrap(): Promise<void> {
  if (typeof window !== 'undefined') {
    installWebViewInputGuards(window)
  }
  if (import.meta.env.DEV && window.location.search.includes('tejon_capture=1')) {
    const demo = await import('./dev/captureDemo')
    demo.installCaptureDemo()
    app.mount('#app')
    demo.applyCaptureQueryParams()
    return
  }
  app.mount('#app')
}

void bootstrap()
