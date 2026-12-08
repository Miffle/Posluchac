import { createApp } from 'vue'
import { createPinia } from 'pinia'
import App from './App.vue'
import './style.css'
import { LogFrontend } from '../wailsjs/go/main/App'

function reportUiError(scope: string, err: unknown) {
  const msg = err instanceof Error ? `${err.name}: ${err.message}` : String(err)
  if (!msg) return
  try {
    void LogFrontend('ERROR', scope, msg)
  } catch { /* ignore if runtime not ready */ }
}

const app = createApp(App)
app.config.errorHandler = (err, _instance, info) => {
  reportUiError('vue', `${info ? info + ': ' : ''}${err instanceof Error ? err.message : String(err)}`)
  console.error(err)
}

window.addEventListener('error', (event) => {
  reportUiError('window', event.error || event.message)
})

window.addEventListener('unhandledrejection', (event) => {
  reportUiError('promise', event.reason)
})

app.use(createPinia())
app.mount('#app')
