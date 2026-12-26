'use strict'
const get = (id) => document.getElementById(id)
const labels = {
  direct: 'Напрямую',
  service: 'Через службу',
  guard: 'С защитой',
  strict: 'Строгая защита',
}
const errors = {
  login: 'Для привязки запроси новый код на Mac.',
  invitation: 'Код не подошёл или истёк. После пяти ошибок нужен новый код.',
  busy: 'Роутер занят. Обнови состояние через несколько секунд.',
  stale: 'Состояние изменилось или проверка SSH не прошла. Обнови панель.',
  denied: 'Операция недоступна с этого телефона.',
  protected: 'Ослабить защиту можно только в приложении на Mac.',
  rollback: 'Изменение не подтверждено. Через минуту проверь состояние.',
  offline: 'Нет ответа. Проверь подключение к домашней сети и обнови панель.',
}
let busy = false
let signedIn = false
function clearView() {
  signedIn = false
  get('home').hidden = true
  get('devices').replaceChildren()
  get('servers').replaceChildren()
  get('code').value = ''
}
async function api(action, fields = {}) {
  const request = await fetch('/api', {
    method: 'POST',
    credentials: 'same-origin',
    redirect: 'error',
    cache: 'no-store',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action, ...fields }),
  })
  if (request.status === 401) {
    clearView()
    get('pairing').hidden = false
    throw new Error('login')
  }
  if (request.status === 429) throw new Error('busy')
  const result = await request.json()
  if (!request.ok) throw new Error(result.issue || 'denied')
  return result
}
function show(message) {
  get('notice').textContent = message
}
async function run(work) {
  if (busy) return
  busy = true
  document.querySelectorAll('button,select,input').forEach((el) => {
    el.disabled = true
  })
  show('Проверяем состояние…')
  try {
    await work()
    show('')
  } catch (e) {
    show(errors[e.message] || errors.offline)
    if (e.message !== 'login') window.scrollTo({ top: 0, behavior: 'smooth' })
  } finally {
    busy = false
    document.querySelectorAll('button,select,input').forEach((el) => {
      el.disabled = false
    })
    if (document.hidden) clearView()
  }
}
async function update() {
  const { data } = await api('status')
  if (document.hidden) return
  if (data.full) {
    location.replace('/dashboard/')
    return
  }
  signedIn = true
  get('home').hidden = false
  get('pairing').hidden = true
  get('wan').textContent = data.wan ? 'WAN подключён' : 'WAN недоступен'
  get('uptime').textContent = data.uptime || 'Нет данных'
  get('memory').textContent = data.available || 'Нет данных'
  get('updated').textContent = 'Ответ роутера · ' + new Date().toLocaleTimeString('ru')
  get('provider').hidden = !data.service
  get('service').textContent = data.service
    ? data.service + ' · ' + (!data.enabled ? 'Выключено' : data.connected ? 'Работает' : 'Нет связи')
    : ''
  get('actions').hidden = !data.manage
  get('rights').textContent = data.manage
    ? 'Смена общего сервера не затрагивает закреплённые профили. Изменить привязку или ослабить защиту можно только с Mac.'
    : 'Доступен просмотр. Для управления нужно разрешение с Mac.'
  const servers = get('servers')
  servers.replaceChildren()
  if (data.manage) {
    data.names.forEach((name, i) => servers.add(new Option(name, String(i), false, i === data.selected)))
    servers.onchange = () => {
      const index = Number(servers.value)
      servers.value = String(data.selected)
      if (index !== data.selected) change('select', { index })
    }
    get('toggle').textContent = (data.enabled ? 'Выключить ' : 'Включить ') + data.service
    get('toggle').onclick = () => change(data.enabled ? 'stop' : 'start')
  }
  const devices = get('devices')
  devices.replaceChildren()
  if (!data.devices.length) devices.textContent = 'Устройства не найдены'
  for (const d of data.devices) {
    const row = document.createElement('article')
    const name = document.createElement('strong')
    name.textContent = d.ip || 'Нет адреса'
    const label = document.createElement('label')
    label.textContent = d.mac
    row.append(name, label)
    if (data.manage && d.mode !== 'strict') {
      const input = document.createElement('select')
      for (const [mode, title] of Object.entries(labels)) {
        if (d.mode === 'guard' && !['guard', 'strict'].includes(mode)) continue
        input.add(new Option(title, mode, false, mode === d.mode))
      }
      input.onchange = () => {
        const mode = input.value
        input.value = d.mode
        if (mode !== d.mode) change('device', { mac: d.mac, mode })
      }
      label.append(input)
    } else {
      if (data.service) row.append(document.createTextNode(labels[d.mode] || 'Нет данных'))
      if (d.exit) row.append(document.createTextNode(' · Закреплён сервер «' + d.exit + '»'))
    }
    devices.append(row)
  }
}
function change(action, fields) {
  run(async () => {
    const plan = await api(action, fields)
    if (
      !confirm(
        plan.summary +
          '\n\nВозможна пауза. При потере связи до подтверждения роутер вернёт прежние настройки примерно через минуту. Продолжить?',
      )
    )
      return
    show('Проверяем связь. Оставь панель открытой…')
    window.scrollTo(0, 0)
    try {
      const trial = await api('trial', { ticket: plan.ticket })
      await api('confirm', { ticket: trial.ticket })
    } catch {
      throw new Error('rollback')
    }
    await update()
  })
}
get('pair').onsubmit = (event) => {
  event.preventDefault()
  const code = get('code').value.replace(/\s/g, '').toUpperCase()
  get('code').value = ''
  if (!/^[A-Z0-9]{12}$/.test(code)) {
    show('Код состоит из 12 букв и цифр.')
    return
  }
  run(async () => {
    await api('pair', { code })
    await update()
  })
}
get('logout').onclick = () => {
  if (confirm('Для нового входа понадобится код с Mac. Завершить сеанс?'))
    run(async () => {
      await api('logout')
      clearView()
      get('pairing').hidden = false
    })
}
get('refresh').onclick = () => run(update)
document.addEventListener('visibilitychange', () => {
  if (document.hidden) clearView()
  else run(update)
})
window.addEventListener('pagehide', clearView)
window.addEventListener('pageshow', () => run(update))
setInterval(() => {
  if (!document.hidden && signedIn && document.activeElement?.tagName !== 'SELECT') run(update)
}, 30000)
