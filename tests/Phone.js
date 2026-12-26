// The isolated WKWebView has no window. Simulate a foreground phone and no network.
Object.defineProperty(document, 'hidden', { value: false, configurable: true })
window.fixture = { paired: false, requests: [], selected: 0, accepted: false }
window.confirm = () => fixture.accepted
window.fetch = async (target, options) => {
  if (
    target !== '/api' ||
    options.headers['Content-Type'] !== 'application/json' ||
    options.method !== 'POST' ||
    options.cache !== 'no-store' ||
    options.credentials !== 'same-origin'
  )
    throw Error('Unexpected request')
  const respond = (status, body) => ({ status, ok: status === 200, json: async () => body })
  const msg = JSON.parse(options.body)
  fixture.requests.push(msg.action)
  if (msg.action === 'pair' && msg.code === 'ABCD2345EFGH') {
    fixture.paired = true
    return respond(200, {})
  }
  if (!fixture.paired) return respond(401, {})
  if (msg.action === 'logout') {
    fixture.paired = false
    return respond(200, {})
  }
  if (msg.action === 'status')
    return respond(200, {
      data: {
        wan: true,
        service: 'Example',
        enabled: true,
        connected: true,
        manage: true,
        names: ['One', 'Two <b>text</b>'],
        selected: fixture.selected,
        devices: [
          { ip: '192.0.2.2', mac: '02:00:00:00:01:02', mode: 'strict' },
          { ip: '192.0.2.3', mac: '02:00:00:00:01:03', mode: 'guard' },
        ],
      },
    })
  if (msg.action === 'select' && msg.index === 1) return respond(200, { summary: 'Two', ticket: 'plan' })
  if (msg.action === 'trial' && msg.ticket === 'plan') return respond(200, { ticket: 'next' })
  if (msg.action === 'confirm' && msg.ticket === 'next') {
    fixture.selected = 1
    return respond(200, {})
  }
  throw Error('Unexpected intent')
}
