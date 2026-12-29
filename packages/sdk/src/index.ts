import { z } from 'zod'

export const apiVersion = 1
export const permissions = [
  'metrics.read',
  'storage.private',
  'dns.block',
  'service.manage',
  'policy.route',
  'policy.protect',
  'notifications.telegram',
  'sqm.manage',
  'mobile.manage',
] as const
export type Permission = (typeof permissions)[number]
export const slots = [
  'card.memory',
  'card.cpu',
  'card.uptime',
  'check.memory',
  'settings.threshold',
  'menu.adblock',
  'menu.service',
  'menu.routes',
  'card.service',
  'device.server',
  'device.mode',
  'check.service',
  'check.guard',
  'settings.telegram',
  'settings.sqm',
  'settings.mobile',
] as const
export type Slot = (typeof slots)[number]
const rights: Record<Slot, Permission> = {
  'card.memory': 'metrics.read',
  'card.cpu': 'metrics.read',
  'card.uptime': 'metrics.read',
  'check.memory': 'metrics.read',
  'settings.threshold': 'storage.private',
  'menu.adblock': 'dns.block',
  'menu.service': 'service.manage',
  'menu.routes': 'policy.route',
  'card.service': 'service.manage',
  'device.server': 'service.manage',
  'device.mode': 'policy.protect',
  'check.service': 'service.manage',
  'check.guard': 'policy.protect',
  'settings.telegram': 'notifications.telegram',
  'settings.sqm': 'sqm.manage',
  'settings.mobile': 'mobile.manage',
}
const version = z.string().regex(/^(0|[1-9]\d{0,3})\.(0|[1-9]\d{0,3})\.(0|[1-9]\d{0,3})$/)
const publisher = z.string().regex(/^[a-z][a-z0-9-]{1,30}$/)
const id = z.string().regex(/^[a-z][a-z0-9-]{1,30}\.[a-z][a-z0-9-]{1,30}$/)
const label = (limit: number) =>
  z
    .string()
    .min(1)
    .max(limit)
    .regex(/^[^\p{C}<>]+$/u)
    .refine((v) => v.trim().length > 0)
const unique = (values: string[]) => new Set(values).size === values.length
const declaration = z.strictObject({
  api: z.literal(apiVersion),
  id,
  publisher,
  version,
  name: label(64),
  description: label(240),
  router: z.strictObject({
    minimum: version,
    services: z
      .array(z.string().regex(/^[a-z][a-z0-9-]{0,30}$/))
      .max(16)
      .refine(unique),
  }),
  dependencies: z.array(z.strictObject({ id, minimum: version })).max(12),
  permissions: z.array(z.enum(permissions)).max(12).refine(unique),
  contributes: z.array(z.enum(slots)).min(1).max(16).refine(unique),
})
export const manifest = declaration.refine(
  (m) =>
    m.id.startsWith(m.publisher + '.') &&
    unique(m.dependencies.map((d) => d.id)) &&
    m.dependencies.every((d) => d.id !== m.id) &&
    (m.publisher === 'home' ||
      m.permissions.every((p) => p === 'metrics.read' || p === 'storage.private')) &&
    m.contributes.every((slot) => m.permissions.includes(rights[slot])),
  'Invalid publisher, dependency or permission',
)
// Only use this schema for an inactive record from a previous host.
export const detached = declaration
  .extend({
    permissions: z.array(z.enum(permissions)).length(0),
    contributes: z.array(z.enum(slots)).length(0),
  })
  .refine((m) => m.publisher === 'home' && m.id.startsWith('home.'))
export type Manifest = z.infer<typeof manifest>
export type Installed = { manifest: Manifest; enabled: boolean }
export type Registration = { id: string; slot: Slot }
export type PluginEvent = {
  id: string
  type: 'install' | 'activate' | 'deactivate' | 'update' | 'uninstall'
}
export interface RouterCapabilities {
  firmware: string
  services: string[]
}
function atLeast(have: string, minimum: string) {
  const parts = have.split('.').map(Number)
  const want = minimum.split('.').map(Number)
  if (parts.length !== 3 || !parts.every(Number.isSafeInteger)) return false
  for (let i = 0; i < 3; i++) if (parts[i] !== want[i]) return parts[i] > want[i]
  return true
}
export function compatible(m: Manifest, router: RouterCapabilities) {
  return (
    /^\d+\.\d+\.\d+$/.test(router.firmware) &&
    atLeast(router.firmware, m.router.minimum) &&
    m.router.services.every((s) => router.services.includes(s))
  )
}
// Declarations are data. Only the host implements these slots.
export function registrations(installed: Installed[]): Registration[] {
  const active = new Map<string, Manifest>()
  for (let round = 0; round < installed.length; round++) {
    const size = active.size
    for (const { manifest: m, enabled } of installed) {
      if (enabled && m.dependencies.every((d) => atLeast(active.get(d.id)?.version ?? '', d.minimum)))
        active.set(m.id, m)
    }
    if (active.size === size) break
  }
  return Array.from(active.values()).flatMap((m) => m.contributes.map((slot) => ({ id: m.id, slot })))
}
export function lifecycle(before: Installed[], after: Installed[]): PluginEvent[] {
  const events: PluginEvent[] = []
  const old = new Map(before.map((i) => [i.manifest.id, i.manifest.version]))
  const next = new Map(after.map((i) => [i.manifest.id, i.manifest.version]))
  const previous = new Set(registrations(before).map((r) => r.id))
  const active = new Set(registrations(after).map((r) => r.id))
  for (const id of [...previous].reverse())
    if (!active.has(id) || old.get(id) !== next.get(id)) events.push({ id, type: 'deactivate' })
  for (const id of old.keys()) if (!next.has(id)) events.push({ id, type: 'uninstall' })
  for (const [id, v] of next)
    if (old.get(id) !== v) events.push({ id, type: old.has(id) ? 'update' : 'install' })
  for (const id of active)
    if (!previous.has(id) || old.get(id) !== next.get(id)) events.push({ id, type: 'activate' })
  return events
}

// Host-side official adapters can submit data-only intents. The native host
// rechecks the signed identity and validates every field before planning.
export const dnsConfig = z.strictObject({
  auto: z.boolean(),
  personal: z.array(z.string().max(253)),
  feed: z.array(z.string().max(253)),
  sources: z
    .strictObject({
      mobile: z.boolean(),
      russian: z.boolean(),
      shadow: z.boolean(),
      daily: z.boolean(),
    })
    .optional(),
})
export type DNSConfig = z.infer<typeof dnsConfig>
export type DNSIntent =
  { action: 'status' | 'remove' | 'restore' | 'refresh' } | { action: 'apply'; config: DNSConfig }
export interface DNSHost {
  (intent: DNSIntent): Promise<{ error?: string; dns?: unknown; supportsSources?: boolean }>
}

export const clientMode = z.enum(['direct', 'service', 'guard', 'strict'])
export const routeIntent = z.strictObject({
  split: z.boolean(),
  rules: z
    .array(
      z.strictObject({
        domain: z.string().max(253),
        exact: z.boolean(),
        action: z.enum(['direct', 'service', 'block']),
      }),
    )
    .max(128),
})
export type DeviceMode = z.infer<typeof clientMode>
export type RoutingRules = z.infer<typeof routeIntent>
// Only a source selector crosses the bridge. Credentials are collected natively.
export type ServiceIntent =
  | { action: 'status' | 'start' | 'stop' | 'restart' | 'repair' | 'restore' | 'remove' }
  | { action: 'import'; source: 'key' | 'file' | 'subscription' }
  | { action: 'select' | 'forget'; index: number }
  | { action: 'updateRU' | 'builtinRU' }
  | { action: 'pin'; mac: string; index: number }
  | { action: 'checkGuard'; mac: string }
  | { action: 'device'; mac: string; mode: DeviceMode }
  | { action: 'routes'; routes: RoutingRules }
  | { action: 'predict'; domain: string; mac: string }
export interface ServiceHost {
  (intent: ServiceIntent): Promise<{ error?: string; service?: unknown; prediction?: unknown }>
}

export const sqmRates = z.strictObject({
  action: z.literal('apply'),
  down: z.int().min(5).max(1000),
  up: z.int().min(5).max(1000),
  overhead: z.int().min(0).max(128),
})
export type SQMIntent = { action: 'status' | 'install' | 'remove' } | z.infer<typeof sqmRates>
export interface SQMHost {
  (intent: SQMIntent): Promise<{ error?: string; sqm?: unknown }>
}

export const telegramTopics = z.enum([
  'pppoe',
  'wan',
  'dns',
  'servicedown',
  'serviceup',
  'serviceoff',
  'cpu',
  'temp',
  'ram',
  'device',
  'boot',
  'traffic',
  'soon',
  'expired',
])
export type TelegramTopic = z.infer<typeof telegramTopics>
export const telegramOptions = z
  .strictObject({
    topics: z.array(telegramTopics).max(14).refine(unique),
    trafficGB: z.int().min(0).max(100000),
    expires: z.int().min(0).max(4102444800),
  })
  .refine(
    (value) =>
      (!value.topics.includes('traffic') || value.trafficGB > 0) &&
      (!value.topics.some((t) => t === 'soon' || t === 'expired') || value.expires >= 1700000000),
  )
export const telegramIntent = z.union([
  z.strictObject({ action: z.enum(['status', 'pair', 'restart', 'test', 'remove']) }),
  z.strictObject({ action: z.literal('apply'), options: telegramOptions }),
])
export type TelegramIntent = z.infer<typeof telegramIntent>
export interface TelegramHost {
  (intent: TelegramIntent): Promise<{ telegram?: unknown; error?: string }>
}

export const mobileIntent = z.union([
  z.strictObject({ action: z.enum(['status', 'invite', 'certificate', 'revoke', 'restart', 'remove']) }),
  z
    .strictObject({ action: z.literal('install'), manage: z.boolean(), full: z.boolean().optional() })
    .refine((c) => !c.manage || !c.full),
])
export type MobileIntent = z.infer<typeof mobileIntent>
export interface MobileHost {
  (intent: MobileIntent): Promise<{ mobile?: unknown; error?: string }>
}
