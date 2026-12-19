import { adminUrl } from '@/extensions/session'
import { guiBase } from '@/extensions/workspaces'

export type GatewayEdition = 'enterprise' | 'community'

export const config = {
  ADMIN_GUI_PATH: guiBase,
  get ADMIN_API_URL() {
    return adminUrl()
  },
}
