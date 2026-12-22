#!/usr/bin/env node
// Small operator client for the HydraRe remote DSH plugin. It deliberately
// uses only fetch so it can run on the PC, in Termux, or through adb forward.
import { readFileSync } from 'node:fs'
import { homedir } from 'node:os'
import path from 'node:path'

const args = process.argv.slice(2)
const base = (args[0] || process.env.HYDRARE_REMOTE_URL || 'http://127.0.0.1:17890').replace(/\/$/, '')
let token = process.env.HYDRARE_REMOTE_TOKEN || ''
if (!token) {
  try {
    const saved = JSON.parse(readFileSync(process.env.DSH_HOME ? path.join(process.env.DSH_HOME, 'hydrare-remote.json') : path.join(homedir(), '.dsh', 'hydrare-remote.json'), 'utf8'))
    token = saved.token || ''
  } catch { /* reported below */ }
}
const method = args[1] || 'node.info'
let params = {}
if (args[2]) {
  try { params = JSON.parse(args[2]) } catch { console.error('params must be JSON'); process.exit(2) }
}
if (!token) {
  console.error('missing token: set HYDRARE_REMOTE_TOKEN or pass the plugin config file')
  process.exit(2)
}
const response = await fetch(base + '/rpc', {
  method: 'POST',
  headers: { 'content-type': 'application/json', authorization: 'Bearer ' + token },
  body: JSON.stringify({ jsonrpc: '2.0', id: 1, method, params }),
  signal: AbortSignal.timeout(300000),
})
const body = await response.json().catch(() => ({}))
if (!response.ok || body.error) {
  console.error(JSON.stringify(body.error || body, null, 2))
  process.exit(1)
}
console.log(JSON.stringify(body.result, null, 2))
