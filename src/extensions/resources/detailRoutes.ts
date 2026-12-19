export const details = {
  certificates: { entity: 'certificate', label: 'Certificate', list: 'tls' },
  ca_certificates: { entity: 'ca-certificate', label: 'CA Certificate', list: 'tls' },
  keys: { entity: 'key', label: 'Key', list: 'secrets' },
  'key-sets': { entity: 'key-set', label: 'Key Set', list: 'secrets' },
  vaults: { entity: 'vault', label: 'Vault', list: 'secrets' },
} as const

export type DetailKind = keyof typeof details
export const detailKinds = Object.keys(details) as DetailKind[]

export function detailLink(kind: DetailKind, id: string) {
  return { name: details[kind].entity + '-detail', params: { id } }
}

export function validRecordId(id: string) {
  return typeof id === 'string' && /^[a-zA-Z0-9_~-][a-zA-Z0-9_.~-]{0,254}$/.test(id) && id.toLowerCase() !== 'create'
}
