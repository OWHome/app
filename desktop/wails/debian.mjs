import { execFileSync } from 'node:child_process'
import { chmodSync, copyFileSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import { inlineFonts, inlineMark, mark } from '../../tools/webkit-assets.mjs'

export function embedWebKitAssets(web) {
  const icon = mark(web)
  const assets = join(web, 'assets')
  for (const name of readdirSync(assets)) {
    const file = join(assets, name)
    if (name.endsWith('.css')) writeFileSync(file, inlineFonts(file))
    if (name.endsWith('.js')) writeFileSync(file, inlineMark(readFileSync(file, 'utf8'), icon))
  }
}

export function debianPackage({ scratch, binary, root, output, version }) {
  const stage = join(scratch, 'deb')
  const install = (name, source, mode = 0o644) => {
    const file = join(stage, name)
    mkdirSync(dirname(file), { recursive: true })
    copyFileSync(source, file)
    chmodSync(file, mode)
  }
  install('usr/bin/owhome', binary, 0o755)
  install('usr/share/applications/owhome.desktop', join(import.meta.dirname, 'owhome.desktop'))
  install('usr/share/icons/hicolor/256x256/apps/owhome.png', join(import.meta.dirname, 'icon.png'))
  install('usr/share/doc/owhome/copyright', join(root, 'LICENSE'))
  install('usr/share/doc/owhome/BRANDING.md', join(root, 'BRANDING.md'))
  mkdirSync(join(stage, 'DEBIAN'))
  writeFileSync(
    join(stage, 'DEBIAN/control'),
    `Package: owhome
Version: ${version}
Section: net
Priority: optional
Architecture: amd64
Maintainer: OWHome <91841230+PerchikKirill@users.noreply.github.com>
Homepage: https://github.com/OWHome/app
Depends: libc6 (>= 2.38), libgtk-3-0t64, libwebkit2gtk-4.1-0, libsecret-tools
Recommends: gnome-keyring
Description: Desktop dashboard for OpenWrt home networks
 Monitor devices, traffic and Wi-Fi over SSH and manage OWHome extensions.
`,
  )
  execFileSync('dpkg-deb', ['--root-owner-group', '--build', stage, output], { stdio: 'inherit' })
}
