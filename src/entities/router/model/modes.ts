import type { DeviceMode } from '@openwrt-home/sdk'

export type Mode = DeviceMode
export const modes: Record<Mode, string> = {
  direct: 'Напрямую',
  service: 'Через службу',
  guard: 'С защитой',
  strict: 'Строгая защита',
}
