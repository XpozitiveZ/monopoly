import { createApp } from 'vue'
import { createPinia } from 'pinia'

import App from './App.vue'
import router from './router'
import { initAuth } from './stores/auth'
import { initTheme } from './stores/theme'

const app = createApp(App)

app.use(createPinia())
initTheme()
initAuth().finally(() => {
  app.use(router)
  app.mount('#app')
})

if (
  import.meta.env.PROD &&
  import.meta.env.VITE_API_BASE === '/api/v1' &&
  'serviceWorker' in navigator
) {
  navigator.serviceWorker
    .register('/sw.js')
    .catch((error) => console.warn('Офлайн-кеш недоступен', error))
}
