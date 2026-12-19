import type { Resource } from '../registry'

interface Status {
  database: { reachable: boolean }
  server: { total_requests: number }
}

export const status: Resource = {
  key: 'status',
  source: 'Kong',
  name: 'gateway-status',
  title: 'Gateway Status',
  path: '/status',
  capability: 'status.read',
  badges: { Database: value => value === 'Reachable' ? 'success' : 'danger' },
  async read(apiService) {
    const { data } = await apiService.get<Status>('status')
    const reachable = data?.database?.reachable
    const requests = data?.server?.total_requests
    if (typeof reachable !== 'boolean' || !Number.isSafeInteger(requests) || requests < 0) {
      throw new Error('Invalid gateway status')
    }
    return {
      Database: reachable ? 'Reachable' : 'Unreachable',
      'Total requests': requests,
    }
  },
}
