import { shallowRef } from 'vue'

export interface Workspace {
  id: string
  name: string
}

const [, slug, segment, id] = location.pathname.split('/')
export const workspaceId = segment === 'workspaces' ? id || 'invalid' : null
const suffix = workspaceId ? '/workspaces/' + workspaceId : ''
export const guiBase = '/' + slug + suffix + '/'
export const apiBase = '/api/environments/' + slug + suffix
export const workspaces = shallowRef<Workspace[]>([])

export function writeScope(label: string, enterprise?: boolean) {
  if (!enterprise) return label
  const selected = workspaces.value.find(row => row.id === workspaceId)
  return selected ? label + ' · ' + selected.name + ' (' + selected.id + ')' : label + ' · Global across all workspaces'
}
