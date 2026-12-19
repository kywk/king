import { createApp } from 'vue'
import { workspaceId } from './extensions/workspaces'
import { AccessError, environment, loadSession } from './extensions/session'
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
    if (environment.value?.enterpriseWorkspaces && !workspaceId) {
      const { default: Workspaces } = await import('./extensions/WorkspaceManager.vue')
      createApp(Workspaces).mount('#app')
      return
    }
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
