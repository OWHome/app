import { z } from 'zod'
import {
  dnsConfig,
  clientMode,
  mobileIntent,
  routeIntent,
  sqmRates,
  telegramIntent,
} from '@openwrt-home/sdk'
import type { PanelCall } from '../../../shared/lib/panel/index.ts'
import type { createSources } from './sources.ts'
import type { useService } from './useService.ts'
const mac = z.string().regex(/^(?:[a-f0-9]{2}:){5}[a-f0-9]{2}$/)
const status = z.strictObject({ action: z.literal('status') })
const dns = z.union([
  z.strictObject({ action: z.enum(['status', 'remove', 'restore', 'refresh']) }),
  z.strictObject({ action: z.literal('apply'), config: dnsConfig }),
])
const serviceIntent = z.union([
  z.strictObject({
    action: z.enum(['status', 'start', 'stop', 'restore', 'repair', 'restart', 'remove']),
  }),
  z.strictObject({ action: z.literal('import'), source: z.enum(['key', 'file', 'subscription']) }),
  z.strictObject({ action: z.enum(['select', 'forget']), index: z.int().min(0).max(31) }),
  z.strictObject({ action: z.literal('pin'), mac, index: z.int().min(-1).max(31) }),
  z.strictObject({ action: z.literal('device'), mac, mode: clientMode }),
  z.strictObject({ action: z.literal('checkGuard'), mac }),
])
const routing = z.union([
  status,
  z.strictObject({ action: z.enum(['builtinRU', 'updateRU']) }),
  z.strictObject({ action: z.literal('routes'), routes: routeIntent }),
])
const predict = z.strictObject({ action: z.literal('predict'), domain: z.string().max(253), mac })
const sqm = z.union([sqmRates, z.strictObject({ action: z.enum(['status', 'install', 'remove']) })])
// Bind the caller to the mounted package, never to an ID or operation supplied by guest code.
export function panelAdapter(
  sources: ReturnType<typeof createSources>,
  service: ReturnType<typeof useService>,
) {
  return (id: string) => {
    const caller = sources.extensions.value?.installed.find(
      (row) => row.manifest.id === id && row.active,
    )?.manifest
    const version = caller?.version
    const allowed = () =>
      version &&
      sources.extensions.value?.installed.some(
        (row) => row.active && row.manifest.id === id && row.manifest.version === version,
      )
    return {
      key: id + '@' + version,
      load: () => sources.panel(id),
      dispatch: async ({ method, intent }: PanelCall) => {
        if (!allowed()) throw Error()
        if (method === 'request') {
          if (caller?.contributes.includes('menu.routes')) {
            const route = routing.safeParse(intent)
            if (route.success) return service.request(route.data)
          }
          if (caller?.contributes.includes('menu.service'))
            return service.request(serviceIntent.parse(intent))
        }
        if (method === 'host') {
          if (caller?.contributes.includes('menu.routes')) return sources.service(predict.parse(intent))
          switch (id) {
            case 'home.adblock':
              return { ...(await sources.dns(dns.parse(intent))), supportsSources: true }
            case 'home.sqm':
              return sources.sqm(sqm.parse(intent))
            case 'home.telegram':
              return sources.telegram(telegramIntent.parse(intent))
            case 'home.mobile':
              return sources.mobile(mobileIntent.parse(intent))
          }
        }
        throw Error()
      },
    }
  }
}
