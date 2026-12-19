import { createApp } from 'vue'
import WriteConfirmation from './WriteConfirmation.vue'

export interface Preview {
  secretImpact?: { references?: string[], blocked?: boolean }
  tlsImpact?: { certificate?: unknown, references?: string[], blocked?: boolean }
  previewId: string
  expiresAt: string
  deleteTarget?: string
  diff: Array<{
    path: string
    op: 'add' | 'remove' | 'replace'
    before?: unknown
    after?: unknown
  }>
}

export interface WriteRequest {
  environment: string
  method: string
  path: string
  preview: Preview
}

function showDialog(props: { write: WriteRequest } | { requestId: string }): Promise<boolean> {
  return new Promise(resolve => {
    const host = document.createElement('div')
    const app = createApp(WriteConfirmation, {
      ...props,
      onFinish(confirmed: boolean) {
        app.unmount()
        host.remove()
        resolve(confirmed)
      },
    })
    document.body.append(host)
    app.mount(host)
  })
}

export async function confirmWrite(environment: string, method: string, path: string, preview: Preview): Promise<boolean> {
  return showDialog({ write: { environment, method: method.toUpperCase(), path, preview } })
}

export function reportUnknown(requestId: string): void {
  void showDialog({ requestId })
}
