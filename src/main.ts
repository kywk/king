import { createApp } from 'vue'
import { AccessError, loadSession } from './extensions/session'
import './styles/index'

window.addEventListener('pageshow', (event) => {
  if (event.persisted) {
    location.reload()
  }
})

async function bootstrap() {
  let status = 0
  try {
    const info = await loadSession()
    if (info) {
      const { mountManager } = await import('./manager')
      mountManager(info)
      return
    }
  } catch (error) {
    status = error instanceof AccessError ? error.status : 500
  }
  const { default: Entrance } = await import('./extensions/KingEntrance.vue')
  createApp(Entrance, { status }).mount('#app')
}

bootstrap()
