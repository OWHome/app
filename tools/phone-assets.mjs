import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join, extname } from 'node:path'
import { gzipSync } from 'node:zlib'

const [directory, agent, digest, output] = process.argv.slice(2)
const types = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.woff2': 'font/woff2',
  '.svg': 'image/svg+xml',
}
const files = [
  'index.html',
  'mark.svg',
  ...readdirSync(join(directory, 'assets')).map((file) => 'assets/' + file),
]
const entries = files.map((name) => {
  const type = types[extname(name)]
  if (!type || !/^[a-zA-Z0-9._/-]+$/.test(name)) throw new Error('Unexpected dashboard asset')
  const compressed = gzipSync(readFileSync(join(directory, name)), { level: 9 }).toString('base64')
  return `${JSON.stringify(name)}: {${JSON.stringify(type)},${JSON.stringify(compressed)}},`
})

const source = `package main
type packedAsset struct { MIME, Gzip string }
var dashboardAssets=map[string]packedAsset{${entries.join('\n')}}
var notifierArchive=${JSON.stringify(readFileSync(agent).toString('base64'))}
var notifierDigest=${JSON.stringify(digest)}
`
writeFileSync(output, source)
