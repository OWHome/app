import { spawn } from 'node:child_process'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { homedir } from 'node:os'
import { join } from 'node:path'
import { decode } from '../src/entities/router/index.ts'

function collect(host: string, script: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const ssh = spawn(
      'ssh',
      [
        '-T',
        '-o',
        'ClearAllForwardings=yes',
        '-o',
        'ForwardAgent=no',
        '-o',
        'StrictHostKeyChecking=ask',
        '-o',
        'ConnectTimeout=8',
        host,
        'sh -s',
      ],
      { stdio: ['pipe', 'pipe', 'inherit'], timeout: 120_000 },
    )
    let output = ''
    ssh.on('error', reject)
    ssh.stdin.on('error', reject)
    ssh.stdout.setEncoding('utf8')
    ssh.stdout.on('data', (chunk) => {
      output += chunk
      if (output.length > 65536) ssh.kill()
    })
    ssh.on('close', (code) => {
      if (code === 0 && output.trimEnd().endsWith('\ndone')) resolve(output)
      else reject(new Error('SSH не вернул полный снимок. Проверь доступ, ubus и jsonfilter.'))
    })
    ssh.stdin.end(script)
  })
}

async function main() {
  const host = process.argv[2]
  if (!host || !/^(?:[a-zA-Z0-9_][\w.-]*@)?[a-zA-Z0-9][a-zA-Z0-9.-]*$/.test(host)) {
    throw new Error('Использование: pnpm snapshot root@openwrt.lan или pnpm snapshot ssh-alias')
  }
  const script = (
    await Promise.all(
      ['../native/meter/wan.sh', './collect.sh'].map((file) =>
        readFile(new URL(file, import.meta.url), 'utf8'),
      ),
    )
  ).join('\n')
  console.log('После входа через SSH сбор показателей займёт около 15 секунд.')
  const data = decode(await collect(host, script), Date.now())
  const dir = join(homedir(), 'OpenWrt-Home')
  await mkdir(dir, { recursive: true, mode: 0o700 })
  const file = join(dir, String(data.at) + '.snapshot.json')
  await writeFile(file, JSON.stringify(data, null, 2), { flag: 'wx', mode: 0o600 })
  console.log('Открой в панели файл', file)
}

main().catch((error) => {
  console.error(error?.name === 'ZodError' ? 'Показатели не прошли проверку формата.' : error.message)
  process.exitCode = 1
})
