// WebKit can reject secondary font and image requests on file: and wails:
// origins. Embed these assets at build time without relaxing the content policy.
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'

const data = (file, type) => 'data:' + type + ';base64,' + readFileSync(file).toString('base64')

export const mark = (dir) => data(resolve(dir, 'mark.svg'), 'image/svg+xml')

export function inlineMark(code, icon) {
  return code.replaceAll(
    /new URL\(([\x60"'])\.\.\/mark\.svg\1,\s*import\.meta\.url\)\.href/g,
    JSON.stringify(icon),
  )
}

export function inlineFonts(sheet) {
  return readFileSync(sheet, 'utf8').replace(
    /url\(["']?([^)"']+\.woff2)["']?\)/g,
    (_, font) => 'url(' + data(resolve(dirname(sheet), font), 'font/woff2') + ')',
  )
}
