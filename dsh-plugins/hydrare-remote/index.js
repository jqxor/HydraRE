import http from 'node:http'
import path from 'node:path'
import { appendFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { spawn } from 'node:child_process'
import { randomBytes, timingSafeEqual } from 'node:crypto'

export const name = 'dsh-hydrare-remote'
export const version = '0.1.0'

const MAX_BODY = 1 << 20
const MAX_OUTPUT = 1 << 20
const DENIED_ADB = new Set(['root', 'remount', 'reboot', 'recovery', 'sideload'])
const CAPABILITIES = ['env', 'shell', 'adb', 'ui']

function dshHome() {
  return process.env.DSH_HOME || path.join(homedir(), '.dsh')
}

function tokenFile() {
  return path.join(dshHome(), 'hydrare-remote.json')
}

function loadConfig(config = {}) {
  const saved = readSavedConfig()
  const token = String(config.token || process.env.HYDRARE_REMOTE_TOKEN || saved.token || '').trim()
  const finalToken = token || randomBytes(32).toString('hex')
  if (!saved.token || saved.token !== finalToken || config.port || config.host) {
    try {
      mkdirSync(dshHome(), { recursive: true, mode: 0o700 })
      writeFileSync(tokenFile(), JSON.stringify({
        token: finalToken,
        host: config.host || saved.host || '127.0.0.1',
        port: Number(config.port || saved.port || 17890),
      }, null, 2) + '\n', { mode: 0o600 })
    } catch {
      // A read-only home must not prevent the bridge from starting.
    }
  }
  return {
    host: String(config.host || process.env.HYDRARE_REMOTE_HOST || saved.host || '127.0.0.1'),
    port: config.port === 0 ? 0 : Number(config.port || process.env.HYDRARE_REMOTE_PORT || saved.port || 17890),
    token: finalToken,
    audit: config.audit !== false,
    shell: config.shell || process.env.HYDRARE_REMOTE_SHELL || '',
    adb: config.adb || process.env.HYDRARE_ADB || '',
  }
}

function readSavedConfig() {
  try {
    const raw = JSON.parse(readFileSync(tokenFile(), 'utf8'))
    return raw && typeof raw === 'object' ? raw : {}
  } catch {
    return {}
  }
}

function audit(t, entry) {
  if (!t.audit) return
  try {
    mkdirSync(dshHome(), { recursive: true, mode: 0o700 })
    appendFileSync(path.join(dshHome(), 'hydrare-remote-audit.log'), JSON.stringify({
      at: new Date().toISOString(),
      ...entry,
    }) + '\n', { mode: 0o600 })
  } catch {
    // Audit failure is reported through the console, never through the RPC result.
    console.error('[hydrare-remote] audit write failed')
  }
}

function shellPath(t) {
  if (t.shell) return t.shell
  const candidates = []
  if (process.env.PREFIX) candidates.push(path.join(process.env.PREFIX, 'bin', 'sh'))
  candidates.push('/system/bin/sh', '/bin/sh')
  return candidates.find((item) => existsSync(item)) || '/bin/sh'
}

function adbPath(t) {
  return t.adb || process.env.ADB || 'adb'
}

function clip(text, limit = MAX_OUTPUT) {
  const value = String(text ?? '')
  return value.length > limit ? value.slice(0, limit) + '\n[输出已截断]' : value
}

function run(cmd, args, options = {}) {
  return new Promise((resolve) => {
    let stdout = ''
    let stderr = ''
    let timedOut = false
    let settled = false
    let child
    try {
      child = spawn(cmd, args, {
        cwd: options.cwd || undefined,
        env: { ...process.env, ...(options.env || {}) },
        stdio: ['ignore', 'pipe', 'pipe'],
        windowsHide: true,
      })
    } catch (error) {
      resolve({ stdout: '', stderr: error.message, exit_code: 127, timed_out: false })
      return
    }
    let timer
    const finish = (code, message = '') => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      resolve({
        stdout: clip(stdout),
        stderr: clip(stderr || message),
        exit_code: typeof code === 'number' ? code : 1,
        timed_out: timedOut,
      })
    }
    timer = setTimeout(() => {
      timedOut = true
      try { child.kill('SIGKILL') } catch { /* already gone */ }
    }, options.timeoutMs || 120000)
    child.stdout.on('data', (chunk) => { if (stdout.length < MAX_OUTPUT) stdout += chunk.toString('utf8') })
    child.stderr.on('data', (chunk) => { if (stderr.length < MAX_OUTPUT) stderr += chunk.toString('utf8') })
    child.on('error', (error) => finish(127, error.message))
    child.on('close', (code) => finish(code))
  })
}

function json(res, status, value, extra = {}) {
  const body = JSON.stringify(value)
  res.writeHead(status, {
    'content-type': 'application/json; charset=utf-8',
    'cache-control': 'no-store',
    'content-length': Buffer.byteLength(body),
    ...extra,
  })
  res.end(body)
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    let size = 0
    const chunks = []
    req.on('data', (chunk) => {
      size += chunk.length
      if (size > MAX_BODY) {
        reject(Object.assign(new Error('请求体超过 1 MiB'), { status: 413 }))
        req.destroy()
        return
      }
      chunks.push(chunk)
    })
    req.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')))
    req.on('error', reject)
  })
}

function authorized(req, token) {
  const header = String(req.headers.authorization || '')
  const raw = header.toLowerCase().startsWith('bearer ') ? header.slice(7).trim() : String(req.headers['x-hydrare-token'] || '').trim()
  const a = Buffer.from(raw)
  const b = Buffer.from(token)
  return a.length === b.length && a.length > 0 && timingSafeEqual(a, b)
}

async function envInfo(t) {
  const shell = shellPath(t)
  const result = await run(shell, ['-c', [
    'getprop ro.product.model',
    'getprop ro.product.manufacturer',
    'getprop ro.build.version.release',
    'getprop ro.build.version.sdk',
    'getprop ro.product.cpu.abi',
    'id -u',
    'pm path com.hydrare.capture 2>/dev/null | head -n 1',
  ].join('; ')], { timeoutMs: 15000 })
  const lines = result.stdout.split('\n').map((line) => line.trim())
  return {
    shell: shell,
    exit_code: result.exit_code,
    error: result.exit_code === 0 ? '' : clip(result.stderr, 2000),
    model: lines[0] || '',
    manufacturer: lines[1] || '',
    release: lines[2] || '',
    sdk: Number(lines[3]) || 0,
    abi: lines[4] || '',
    uid: lines[5] || '',
    companion: lines[6] || '',
  }
}

async function shellExec(t, params) {
  const command = String(params.command || '')
  if (!command || command.length > 16384) {
    throw Object.assign(new Error('command 必填且不超过 16 KiB'), { status: 400 })
  }
  const timeoutMs = Math.min(Math.max(Number(params.timeout_ms) || 120000, 1000), 300000)
  const result = await run(shellPath(t), ['-c', command], {
    cwd: typeof params.cwd === 'string' && params.cwd ? params.cwd : undefined,
    timeoutMs,
  })
  return { ...result, cwd: params.cwd || '' }
}

function normalizeAdbArgs(value) {
  if (!Array.isArray(value) || value.length === 0 || value.length > 32) {
    throw Object.assign(new Error('args 必须为 1-32 项数组'), { status: 400 })
  }
  const args = value.map((item) => String(item))
  for (const arg of args) {
    if (arg.length > 4096) throw Object.assign(new Error('adb 参数过长'), { status: 400 })
  }
  const verbIndex = args[0] === 'shell' ? 1 : 0
  const verb = String(args[verbIndex] || '').toLowerCase()
  if (DENIED_ADB.has(verb)) {
    throw Object.assign(new Error('该 ADB 动作默认禁止：' + verb), { status: 403 })
  }
  return args
}

async function adb(t, params) {
  const args = normalizeAdbArgs(params.args)
  const timeoutMs = Math.min(Math.max(Number(params.timeout_ms) || 120000, 1000), 300000)
  const result = await run(adbPath(t), args, { timeoutMs })
  return { ...result, command: 'adb ' + args.join(' ') }
}

async function dispatch(t, method, params) {
  const p = params && typeof params === 'object' ? params : {}
  switch (method) {
    case 'node.info':
      return {
        name,
        version,
        node: process.version,
        platform: process.platform,
        arch: process.arch,
        shell: shellPath(t),
        adb: adbPath(t),
        capabilities: CAPABILITIES,
      }
    case 'env':
    case 'device.environment.scan':
      return envInfo(t)
    case 'shell.exec':
      return shellExec(t, p)
    case 'device.adb':
      return adb(t, p)
    case 'device.ui.dump': {
      const dump = await adb(t, { args: ['shell', 'uiautomator', 'dump', '/sdcard/hydrare-ui.xml'] })
      if (dump.exit_code !== 0) return dump
      const cat = await adb(t, { args: ['shell', 'cat', '/sdcard/hydrare-ui.xml'] })
      return { ...cat, dump_exit_code: dump.exit_code }
    }
    case 'device.ui.tap':
      return adb(t, { args: ['shell', 'input', 'tap', String(Number(p.x) || 0), String(Number(p.y) || 0)] })
    case 'device.ui.swipe':
      return adb(t, { args: ['shell', 'input', 'swipe', String(Number(p.x1) || 0), String(Number(p.y1) || 0), String(Number(p.x2) || 0), String(Number(p.y2) || 0), String(Math.min(Math.max(Number(p.duration_ms) || 300, 1), 5000))] })
    case 'device.ui.text':
      return adb(t, { args: ['shell', 'input', 'text', String(p.text || '')] })
    case 'device.logcat':
      return adb(t, { args: ['logcat', '-d', '-t', String(Math.min(Math.max(Number(p.lines) || 200, 1), 2000))] })
    default:
      throw Object.assign(new Error('未知方法：' + method), { status: 404, code: -32601 })
  }
}

export function startServer(config = {}) {
  const options = loadConfig(config)
  const startedAt = Date.now()
  const server = http.createServer(async (req, res) => {
    const started = Date.now()
    const url = new URL(req.url || '/', 'http://127.0.0.1')
    try {
      if (req.method === 'GET' && url.pathname === '/health') {
        json(res, 200, { ok: true, name, version, uptime_ms: Date.now() - startedAt, capabilities: CAPABILITIES })
        return
      }
      if (req.method === 'GET' && url.pathname === '/info') {
        if (!authorized(req, options.token)) return json(res, 401, { error: 'unauthorized' })
        json(res, 200, await dispatch(options, 'node.info', {}))
        return
      }
      if (req.method === 'POST' && url.pathname === '/rpc') {
        if (!authorized(req, options.token)) return json(res, 401, { error: 'unauthorized' })
        let body
        try {
          body = JSON.parse(await readBody(req))
        } catch (error) {
          json(res, error.status || 400, { jsonrpc: '2.0', id: null, error: { code: -32700, message: error.message } })
          return
        }
        const id = body && body.id !== undefined ? body.id : null
        const method = String(body && body.method || '')
        const params = body && body.params
        try {
          const result = await dispatch(options, method, params)
          audit(options, { method, id, ok: true, ms: Date.now() - started })
          json(res, 200, { jsonrpc: '2.0', id, result })
        } catch (error) {
          audit(options, { method, id, ok: false, ms: Date.now() - started, status: error.status || 500 })
          json(res, 200, { jsonrpc: '2.0', id, error: { code: error.code || -32000, message: error.message } })
        }
        return
      }
      json(res, 404, { error: 'not found' })
    } catch (error) {
      audit(options, { method: req.method, path: url.pathname, ok: false, ms: Date.now() - started, status: 500 })
      json(res, 500, { error: 'internal error' })
    }
  })
  const ready = new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(options.port, options.host, () => {
      const address = server.address()
      const port = typeof address === 'object' && address ? address.port : options.port
      resolve({ port, host: options.host })
    })
  })
  return {
    server,
    ready,
    token: options.token,
    url: `http://${options.host}:${options.port}`,
    async close() {
      await new Promise((resolve) => server.close(() => resolve()))
    },
  }
}

export function apply(ctx, config = {}) {
  if (ctx && typeof ctx.effect === 'function') {
    ctx.effect(() => {
      const bridge = startServer(config)
      bridge.ready.catch((error) => console.error('[hydrare-remote] listen failed:', error.message))
      return () => { bridge.close().catch(() => {}) }
    })
    return
  }
  const bridge = startServer(config)
  bridge.ready.catch((error) => console.error('[hydrare-remote] listen failed:', error.message))
  if (ctx && typeof ctx.on === 'function') ctx.on('dispose', () => { bridge.close().catch(() => {}) })
}
