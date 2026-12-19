import { createManagerRegistry } from './registry'
import { hasCapability } from './session'

// The manager loads after the environment manifest is available.
export const registry = createManagerRegistry(hasCapability)
