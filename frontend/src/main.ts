import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import '@vue-flow/core/dist/style.css'
import '@vue-flow/core/dist/theme-default.css'
import './style.css'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)

async function bootstrap(): Promise<void> {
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
