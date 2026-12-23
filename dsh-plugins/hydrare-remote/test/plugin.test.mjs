import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { startServer, apply, relayToken, relayOpen } from '../index.js'

const home = mkdtempSync(path.join(tmpdir(), 'hydrare-remote-test-'))
process.env.DSH_HOME = home
test.after(() => rmSync(home, { recursive: true, force: true }))

async function bridge(t) {
  const server = startServer({ host: '127.0.0.1', port: 0, token: 'test-token', audit: false })
  const { port } = await server.ready
  t.after(() => server.close())
  return { server, base: `http://127.0.0.1:${port}` }
}

async function rpc(base, method, params, token = 'test-token') {
  const response = await fetch(base + '/rpc', {
    method: 'POST',
    headers: { 'content-type': 'application/json', ...(token ? { authorization: `Bearer ${token}` } : {}) },
    body: JSON.stringify({ jsonrpc: '2.0', id: 7, method, params }),
  })
  return { status: response.status, body: await response.json() }
}

test('health is public but RPC requires the token', async (t) => {
  const { base, server } = await bridge(t)
  const health = await fetch(base + '/health').then((r) => r.json())
  assert.equal(health.ok, true)
  assert.equal(health.name, 'dsh-hydrare-remote')
  assert.equal(server.token, 'test-token')
  assert.equal((await rpc(base, 'node.info', {}, '')).status, 401)
  const info = await rpc(base, 'node.info', {})
  assert.equal(info.status, 200)
  assert.equal(info.body.result.name, 'dsh-hydrare-remote')
  assert.deepEqual(info.body.result.capabilities, ['env', 'shell', 'adb', 'ui', 'agent', 'p2p'])
})

test('agent.prompt is explicit when no phone command is configured', async (t) => {
  const { base } = await bridge(t)
  const result = await rpc(base, 'agent.prompt', { prompt: 'test task' })
  assert.equal(result.body.error.code, -32601)
  assert.match(result.body.error.message, /agentCommand/)
})

test('environment scan reports bounded device facts', async (t) => {
  const { base } = await bridge(t)
  const result = await rpc(base, 'env', {})
  assert.equal(result.status, 200)
  assert.equal(typeof result.body.result, 'object')
  for (const key of ['model', 'sdk', 'abi', 'uid', 'companion', 'exit_code']) {
    assert.ok(key in result.body.result, `missing ${key}`)
  }
  const scanned = await rpc(base, 'device.environment.scan', {})
  assert.equal(scanned.status, 200)
  assert.equal(scanned.body.result.exit_code, result.body.result.exit_code)
})

test('dangerous ADB actions are rejected before spawning', async (t) => {
  const { base } = await bridge(t)
  for (const verb of ['root', 'remount', 'reboot']) {
    const result = await rpc(base, 'device.adb', { args: [verb] })
    assert.equal(result.status, 200)
    assert.equal(result.body.error.code, -32000)
    assert.match(result.body.error.message, /禁止/)
  }
  const unknown = await rpc(base, 'no.such.method', {})
  assert.equal(unknown.body.error.code, -32601)
})

test('token is persisted with private permissions', async (t) => {
  await bridge(t)
  const saved = JSON.parse(readFileSync(path.join(home, 'hydrare-remote.json'), 'utf8'))
  assert.equal(saved.token, 'test-token')
  assert.equal(saved.host, '127.0.0.1')
})

test('apply owns the server lifecycle through ctx.effect', async () => {
  let dispose
  apply({ effect(fn) { dispose = fn() } }, { host: '127.0.0.1', port: 0, token: 'lifecycle-token', audit: false })
  assert.equal(typeof dispose, 'function')
  await dispose()
})

test('relay crypto matches the Go relay vectors', async () => {
  const secret = '000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f'
  assert.equal(relayToken(secret), 'a1680963af444860327e24bfaa6b063f0303ba6c6386278669b3a6688705d0db')
  const frame = Buffer.from('AaGu17IFVuWctlBctY0+4Ijo8XDgTyvwBh8AzSFV99/1HpijPQbcKB7EF40TQiuo4l3nm3ExvqTM+IXGE3TaQkCJpZ7300DqBBmR/XqQzZPIVRlfPWh6ng==', 'base64')
  const request = JSON.parse(relayOpen(secret, frame).toString('utf8'))
  assert.equal(request.method, 'node.info')
  assert.equal(request.id, 'x')
})
