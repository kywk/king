import { adminUrl, slug } from '@/extensions/session'

export type GatewayEdition = 'enterprise' | 'community'

export const config = {
  ADMIN_GUI_PATH: `/${slug}/`,
  get ADMIN_API_URL() {
    return adminUrl()
  },
}
