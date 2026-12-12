import { dirty } from './extensions/session'
import { createApp } from 'vue'
import { createI18n, Translation } from '@kong-ui-public/i18n'
import english from '@/locales/en.json'
import App from '@/App.vue'
import { router } from '@/router'
import { registerGlobalComponents } from './registerGlobalComponents'
import type { Info } from './stores/types'
import { useInfoStore } from './stores/info'
import { createPinia } from 'pinia'

export function mountManager(info: Info) {
  const i18n = createI18n<typeof english>('en-us', english, { isGlobal: true })

  const app = createApp(App)

  const pinia = createPinia()

  app.use(Translation.install<typeof english>, { i18n })
  app.use(pinia)
  useInfoStore(pinia).info = info
  app.use(router)
  registerGlobalComponents(app)
  document.addEventListener('input', (event) => {
    if (event.target instanceof Element && !event.target.closest('.session-controls, dialog') &&
        /-(create|edit)$/.test(String(router.currentRoute.value.name))) {
      dirty.value = true
    }
  })
  router.afterEach((_to, _from, failure) => {
    if (!failure) {
      dirty.value = false
    }
  })
  app.mount('#app')
}
