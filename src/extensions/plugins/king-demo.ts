import { defineAsyncComponent } from 'vue'
import type { PluginExtension } from '../registry'

export const demoPlugin: PluginExtension = {
  pluginType: 'king-demo',
  form: defineAsyncComponent(() => import('./KingDemoForm.vue')),
  docsLink: new URL('../../../docs/architecture/extensions.md', import.meta.url).href,
}
