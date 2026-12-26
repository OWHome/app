// Standalone publisher example. Node.js 24+, no dependencies, no network.
import { readFileSync, writeFileSync } from 'node:fs'
import { crc32 } from 'node:zlib'
import { createHash, createPrivateKey, createPublicKey, generateKeyPairSync, sign } from 'node:crypto'
const [action, keyPath, output] = process.argv.slice(2)
if (!keyPath || !['keygen', 'pack'].includes(action))
  throw Error('Expected keygen private.pem OR pack private.pem example.owh')
if (action === 'keygen') {
  const { privateKey } = generateKeyPairSync('ed25519')
  writeFileSync(keyPath, privateKey.export({ format: 'pem', type: 'pkcs8' }), {
    mode: 0o600,
    flag: 'wx',
  })
  process.exit(0)
}
if (!output?.endsWith('.owh')) throw Error('Choose a new .owh path')
const raw = readFileSync('manifest.json')
const m = JSON.parse(raw)
if (
  raw.length > 32768 ||
  m.api !== 1 ||
  m.publisher === 'home' ||
  !m.id.startsWith(m.publisher + '.') ||
  !m.permissions.every((p) => ['metrics.read', 'storage.private'].includes(p))
)
  throw Error('Check manifest and permissions')
const privateKey = createPrivateKey(readFileSync(keyPath))
if (privateKey.asymmetricKeyType !== 'ed25519') throw Error('Expected Ed25519')
const publicKey = Buffer.from(createPublicKey(privateKey).export({ format: 'jwk' }).x, 'base64url')
const signature = Buffer.concat([publicKey, sign(null, raw, privateKey)])
// Two uncompressed ZIP records. No file paths supplied by the manifest.
const records = [],
  directory = []
const word = (n) => {
  const b = Buffer.alloc(2)
  b.writeUInt16LE(n)
  return b
}
const dword = (n) => {
  const b = Buffer.alloc(4)
  b.writeUInt32LE(n)
  return b
}
for (const [name, data] of [
  ['manifest.json', raw],
  ['signature.ed25519', signature],
]) {
  const common = [
    word(20),
    word(0),
    word(0),
    word(0),
    word(33),
    dword(crc32(data)),
    dword(data.length),
    dword(data.length),
    word(name.length),
    word(0),
  ]
  const offset = records.reduce((n, r) => n + r.length, 0)
  records.push(Buffer.concat([dword(0x04034b50), ...common, Buffer.from(name), data]))
  directory.push(
    Buffer.concat([
      dword(0x02014b50),
      word(20),
      ...common,
      word(0),
      word(0),
      word(0),
      dword(0),
      dword(offset),
      Buffer.from(name),
    ]),
  )
}
const local = Buffer.concat(records),
  central = Buffer.concat(directory)
const zip = Buffer.concat([
  local,
  central,
  dword(0x06054b50),
  word(0),
  word(0),
  word(2),
  word(2),
  dword(central.length),
  dword(local.length),
  word(0),
])
writeFileSync(output, zip, { mode: 0o600, flag: 'wx' })
console.log('Publisher key SHA-256', createHash('sha256').update(publicKey).digest('hex'))
console.log('Archive SHA-256', createHash('sha256').update(zip).digest('hex'))
