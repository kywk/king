import type { PluginExtension } from '../registry'

// The demo schema uses the native PluginForm for all supported scopes.
export const demoPlugin: PluginExtension = {
  pluginType: 'king-demo',
  docsLink: new URL('../../../docs/architecture/extensions.md', import.meta.url).href,
}
