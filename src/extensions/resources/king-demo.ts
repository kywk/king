import type { Resource } from '../registry'

interface DemoInfo {
  name: 'king-demo'
  version: '1.0.0'
}

export const kingDemo: Resource = {
  key: 'king-demo',
  source: 'King',
  name: 'king-demo-info',
  title: 'King Demo',
  path: '/king-demo/info',
  capability: 'king-demo.read',
  async read(apiService) {
    const { data } = await apiService.get<DemoInfo>('king-demo/info')
    if (data?.name !== 'king-demo' || data.version !== '1.0.0') {
      throw new Error('Invalid demo information')
    }
    return { Name: data.name, Version: data.version }
  },
}
