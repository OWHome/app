// Local photography and the isolated landing page preview use the same virtual router.
import { createApp, nextTick } from 'vue'
import ui from '@nuxt/ui/vue-plugin'
import '@fontsource-variable/manrope'
import '../src/shared/styles/theme.css'
import App from '../src/app/App.vue'
import manifest from '../plugins/catalog/adblock.json'
import type { Bridge } from '../src/features/router-session/index.ts'

const scope = 'site-showcase'
const installed = [{ manifest, enabled: true, active: true }]
const start = Date.now()
const devices = [
  {
    name: 'MacBook Pro',
    mac: '62:8e:45:ab:39:f1',
    ip: 12,
    wifi: '5180 -42 960.8 1201 0',
    usage: [14.82, 3.28, 248.1, 49.3],
  },
  {
    name: 'iPhone',
    mac: 'f2:41:d5:63:82:be',
    ip: 17,
    wifi: '2437 -64 86 144.4 1',
    usage: [3.65, 0.87, 67, 11.6],
  },
  { name: 'Apple TV', mac: '9a:0f:ab:51:75:cd', ip: 21, usage: [8.36, 0.14, 182.3, 2.7] },
  {
    name: 'iPad Air',
    mac: '6e:95:b1:20:de:83',
    ip: 24,
    wifi: '5180 -48 720.6 960.8 0',
    usage: [1.73, 0.32, 35, 3.5],
  },
  { name: 'Домашний сервер', mac: '0a:ac:27:4c:8b:49', ip: 8, usage: [0.85, 1.26, 24.7, 37] },
  {
    name: 'Колонка в гостиной',
    mac: '76:cc:51:08:97:21',
    ip: 36,
    wifi: '2437 -72 52 65 1',
    usage: [0.18, 0.04, 4.2, 0.5],
  },
  {
    name: 'PlayStation 5',
    mac: '52:9b:6f:cd:80:01',
    ip: 42,
    wifi: '5180 -36 1201 1201 0',
    usage: [1.46, 0.12, 72.6, 3.1],
  },
]

function readings() {
  const elapsed = Math.floor((Date.now() - start) / 1000)
  const now = Math.floor(start / 1000) + elapsed
  const day = new Date().toLocaleDateString('sv-SE').replaceAll('-', '')
  const rows = [
    'model OpenWrt One',
    'firmware 25.12.7',
    'target mediatek/filogic',
    'arch aarch64_cortex-a53',
    `uptime ${1105580 + elapsed}`,
    'memory 1048576',
    'available 673792',
    'temp 52000',
    'cpu 30000 21100',
    'cpu 30200 21262',
    'wan true',
    'protocol dhcp',
    'uplink eth0',
    'lan br-lan',
    'ipv6 1',
    'dns dnsmasq',
    'service dnsmasq',
    'service fw4',
    'service odhcpd',
    'zone lan',
    'zone wan',
    'manager apk',
    'overlay 83968',
    'tmp 472064',
    'feeds 5',
    'package iw',
    'package nftables',
    'package wpad-basic-mbedtls',
    'source iw',
    'source neighbor',
    'source lease',
    'radio 5180 36 80 3 -42 24 -96',
    'radio 2437 6 20 2 -68 46 -94',
    'channel 0 5180 2',
    'channel 0 5220 1',
    'channel 0 5260 4',
    'channel 0 5500 2',
    'channel 1 2412 5',
    'channel 1 2437 3',
    'channel 1 2462 6',
    'meter active',
    `period ${day} ${now} ${now - elapsed - 1105580} 0 ${now}`,
    'usage WAN 30870000000 5900000000 632900000000 106700000000',
  ]
  for (const { mac, ip, wifi, usage } of devices) {
    rows.push(`neighbor ${mac} 192.168.1.${ip} REACHABLE`)
    if (wifi) rows.push(`station ${mac} ${wifi}`)
    rows.push(`usage ${mac} ${usage.map((n) => Math.round(n * 1e9)).join(' ')}`)
  }
  // Cumulative WAN byte counters, sampled every 5 s over an hour.
  let rx = 0,
    tx = 0
  const burst = (x: number) => ((1 + Math.cos(x)) / 2) ** 4
  for (let offset = 3600; offset >= 0; offset -= 5) {
    const i = 720 + (elapsed - offset) / 5
    const scale = 625000 * (i < 560 ? 0.18 : 1)
    rx += Math.round(
      scale *
        (32 + 13 * Math.sin(i / 4) + 145 * burst(i / 6) + 54 * burst(i / 2.63) + 9 * Math.sin(i * 2)),
    )
    tx += Math.round(scale * (8 + 4 * Math.sin(i / 3) + 37 * burst(i / 4.83) + 9 * burst(i / 1.82)))
    rows.push(`counter ${now - offset} ${rx} ${tx}`)
  }
  return rows.map((row) => row.replace(' ', '\t')).join('\n') + '\ndone\n'
}

const postMessage: Bridge = async (command) => {
  const { op } = command
  if (op === 'last') return { host: 'openwrt.lan', port: 22, user: 'root' }
  if (op === 'connect' || op === 'refresh') {
    return { raw: readings(), scope, extensions: { catalog: installed, installed } }
  }
  if (op === 'backups' && command.action === 'status') {
    return { copies: { dns: start - 3780000, previousDNS: start - 192000000 } }
  }
  if (op === 'diagnose') {
    const shift = Math.round(Math.sin((Date.now() - start) / 17000) * 5)
    return {
      diagnostic: {
        local: 1.3,
        wan: true,
        gateway: { ms: 2, replies: 3 },
        internet: { ms: 18 + shift, replies: 3 },
        dns: { ms: 24 - shift, ok: true },
      },
    }
  }
  if (op === 'disconnect') return {}
  return { error: 'denied' }
}

const key = 'devices.' + scope
if (!localStorage.getItem(key)) {
  localStorage.setItem(key, JSON.stringify(Object.fromEntries(devices.map((d) => [d.mac, d.name]))))
}

if (import.meta.env.MODE === 'showcase') {
  createApp(App, { preview: postMessage }).use(ui).mount('#app')
} else if (import.meta.env.DEV) {
  // The standalone photography page also needs the connection and settings screens.
  if ('webkit' in window) throw new Error('Use the Vite development server in a browser')
  Object.assign(window, { webkit: { messageHandlers: { router: { postMessage } } } })
  await import('../src/app/main.ts')
  await nextTick()
  document.querySelector<HTMLInputElement>('#router-host')?.form?.requestSubmit()
}
