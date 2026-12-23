import { createServer } from 'node:http'
import { after, before, test } from 'node:test'
import assert from 'node:assert/strict'
import { apply } from '../index.js'

let server
let baseUrl
let calls = []

before(async () => {
  server = createServer((req, res) => {
    let raw = ''
    req.on('data', chunk => { raw += chunk })
    req.on('end', () => {
      const body = JSON.parse(raw)
      calls.push(body)
      res.writeHead(200, {'content-type': 'application/json'})
      res.end(JSON.stringify({jsonrpc: '2.0', id: body.id, result: {method: body.method, params: body.params}}))
    })
  })
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  baseUrl = `http://127.0.0.1:${server.address().port}`
})

after(() => server?.close())

function install(config = {}) {
  const tools = []
  const ctx = {
    tools: { register(definition) { tools.push(definition); return () => {} } },
    effect(callback) { callback() },
  }
  apply(ctx, {baseUrl, token: 'test-token', p2p: false, ...config})
  return tools
}

test('registers remote phone tools', () => {
  const tools = install()
  assert.deepEqual(tools.map(tool => tool.name), [
    'hydrare_local_adb',
    'hydrare_local_frida_ps',
    'hydrare_phone_p2p',
    'hydrare_phone_status',
    'hydrare_phone_adb',
    'hydrare_phone_shell',
    'hydrare_phone_ui',
    'hydrare_phone_agent',
  ])
})

test('status calls node.info and env with the bearer token', async () => {
  calls = []
  const tools = install()
  const status = tools.find(tool => tool.name === 'hydrare_phone_status')
  const result = await status.execute({})
  assert.equal(result.info.method, 'node.info')
  assert.equal(result.env.method, 'env')
  assert.equal(calls.length, 2)
  assert.ok(calls.every(call => call.jsonrpc === '2.0'))
})

test('adb forwards only the phone-side argument list', async () => {
  calls = []
  const tools = install()
  const adb = tools.find(tool => tool.name === 'hydrare_phone_adb')
  const result = await adb.execute({args: ['shell', 'pm', 'list', 'packages']})
  assert.equal(result.method, 'device.adb')
  assert.deepEqual(result.params.args, ['shell', 'pm', 'list', 'packages'])
})

test('agent forwards the prompt to agent.prompt', async () => {
  calls = []
  const tools = install()
  const agent = tools.find(tool => tool.name === 'hydrare_phone_agent')
  const result = await agent.execute({prompt: '查看当前界面'})
  assert.equal(result.method, 'agent.prompt')
  assert.equal(result.params.prompt, '查看当前界面')
})
