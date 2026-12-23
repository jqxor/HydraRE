import { createCipheriv, createDecipheriv, createHash, randomBytes } from 'node:crypto'
import { P2PSession } from './p2p.mjs'
import { spawn } from 'node:child_process'

export const inject = ['tools']

const DEFAULT_TIMEOUT = 120_000
const MAX_ARGS = 32
const MAX_TEXT = 4096

function normalizeOptions(config = {}) {
  return {
    baseUrl: String(config.baseUrl || process.env.HYDRARE_REMOTE_URL || 'http://127.0.0.1:17890').replace(/\/+$/, ''),
    token: String(config.token || process.env.HYDRARE_REMOTE_TOKEN || ''),
    relay: String(config.relay || process.env.HYDRARE_RELAY_URL || '').trim(),
    device: String(config.device || process.env.HYDRARE_REMOTE_DEVICE || '').trim(),
    secret: String(config.secret || process.env.HYDRARE_REMOTE_SECRET || '').trim(),
    p2pKey: String(config.p2pKey || config.p2p_key || process.env.HYDRARE_P2P_KEY || '').trim(),
    stun: config.stun || process.env.HYDRARE_P2P_STUN || '',
    p2p: config.p2p !== false,
    adbPath: String(config.adbPath || process.env.HYDRARE_ADB_BIN || 'adb'),
    fridaCommand: String(config.fridaCommand || process.env.HYDRARE_FRIDA_BIN || 'frida-ps'),
  }
}

function directRPC(options, method, params, timeoutMs) {
  return new Promise((resolve, reject) => {
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(new Error('远程请求超时')), timeoutMs)
    fetch(options.baseUrl + '/rpc', {
      method: 'POST',
      headers: {
        authorization: 'Bearer ' + options.token,
        'content-type': 'application/json',
      },
      body: JSON.stringify({ jsonrpc: '2.0', id: 'dsh-' + Date.now(), method, params: params || {} }),
      signal: controller.signal,
    }).then(async response => {
      const text = await response.text()
      let payload
      try { payload = JSON.parse(text) } catch { throw new Error(`远程返回非 JSON（HTTP ${response.status}）`) }
      if (!response.ok) throw new Error(payload?.error || `远程请求失败（HTTP ${response.status}）`)
      if (payload.error) throw new Error(payload.error.message || '远程请求失败')
      resolve(payload.result)
    }).catch(reject).finally(() => clearTimeout(timer))
  })
}

function material(secretHex) {
  const secret = Buffer.from(secretHex, 'hex')
  if (secret.length !== 32) throw new Error('relay secret 必须是 64 个十六进制字符')
  const key = createHash('sha256').update(Buffer.concat([Buffer.from('hydrare-relay-aes-v1\0'), secret])).digest()
  const token = createHash('sha256').update(Buffer.concat([Buffer.from('hydrare-relay-token-v1\0'), secret])).digest('hex')
  return { key, token }
}

function seal(key, plain) {
  const iv = randomBytes(12)
  const cipher = createCipheriv('aes-256-gcm', key, iv)
  const body = Buffer.concat([cipher.update(plain), cipher.final()])
  return Buffer.concat([Buffer.from([1]), iv, body, cipher.getAuthTag()])
}

function open(key, frame) {
  const raw = Buffer.from(frame)
  if (raw.length < 30 || raw[0] !== 1) throw new Error('无效的 relay 加密帧')
  const decipher = createDecipheriv('aes-256-gcm', key, raw.subarray(1, 13))
  decipher.setAuthTag(raw.subarray(raw.length - 16))
  return Buffer.concat([decipher.update(raw.subarray(13, raw.length - 16)), decipher.final()])
}

function relayURL(options) {
  const url = new URL(options.relay)
  if (url.protocol === 'https:') url.protocol = 'wss:'
  else if (url.protocol === 'http:') url.protocol = 'ws:'
  else if (url.protocol !== 'ws:' && url.protocol !== 'wss:') throw new Error('relay 必须是 http(s) 或 ws(s)')
  if (!url.pathname || url.pathname === '/') url.pathname = '/v1/connect'
  else if (!url.pathname.endsWith('/v1/connect')) url.pathname = url.pathname.replace(/\/$/, '') + '/v1/connect'
  const { token } = material(options.secret)
  url.searchParams.set('device', options.device)
  url.searchParams.set('role', 'client')
  url.searchParams.set('token', token)
  return url.toString()
}

function relayRPC(options, method, params, timeoutMs) {
  if (typeof globalThis.WebSocket !== 'function') return Promise.reject(new Error('当前 Node 没有 WebSocket，无法使用 relay'))
  const { key } = material(options.secret)
  return new Promise((resolve, reject) => {
    const id = 'dsh-' + Date.now() + '-' + Math.random().toString(16).slice(2)
    let ws
    let timer
    let settled = false
    const finish = (error, result) => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      try { ws?.close() } catch { /* already closed */ }
      if (error) reject(error)
      else resolve(result)
    }
    const send = () => {
      const request = Buffer.from(JSON.stringify({ jsonrpc: '2.0', id, method, params: params || {} }))
      ws.send(seal(key, request))
    }
    timer = setTimeout(() => finish(new Error('relay 请求超时')), timeoutMs)
    try { ws = new WebSocket(relayURL(options)) } catch (error) { finish(error); return }
    ws.binaryType = 'arraybuffer'
    ws.addEventListener('open', () => { /* wait for ready control */ })
    ws.addEventListener('message', event => {
      let frame
      try { frame = Buffer.from(event.data) } catch { return }
      if (frame[0] === 0) {
        let control
        try { control = JSON.parse(frame.subarray(1).toString('utf8')) } catch { return }
        if (control.type === 'ready') send()
        else if (control.type === 'peer_closed') finish(new Error('手机节点已断开'))
        return
      }
      if (frame[0] !== 1) return
      try {
        const response = JSON.parse(open(key, frame).toString('utf8'))
        if (String(response.id) !== id) return
        if (response.error) finish(new Error(response.error.message || '远程调用失败'))
        else finish(null, response.result)
      } catch (error) { finish(error) }
    })
    ws.addEventListener('error', () => finish(new Error('relay 连接失败')))
    ws.addEventListener('close', () => { if (!settled) finish(new Error('relay 连接已关闭')) })
  })
}

function rpc(options, method, params, timeoutMs = DEFAULT_TIMEOUT) {
  if (options.relay && options.device && options.secret) return relayRPC(options, method, params, timeoutMs)
  if (!options.token) return Promise.reject(new Error('未配置远程 token'))
  return directRPC(options, method, params, timeoutMs)
}

function runLocal(command, args, timeoutMs = 120000) {
  return new Promise(resolve => {
    let stdout = ''
    let stderr = ''
    let settled = false
    let child
    const finish = (code, message = '') => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      resolve({ stdout: stdout.slice(0, 1 << 20), stderr: (stderr + message).slice(0, 1 << 20), exit_code: code, timed_out: message.includes('超时') })
    }
    try {
      child = spawn(command, args, { stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true })
    } catch (error) {
      resolve({ stdout: '', stderr: error.message, exit_code: 127, timed_out: false })
      return
    }
    const timer = setTimeout(() => {
      try { child.kill('SIGKILL') } catch { /* ignore */ }
      finish(124, '本地命令超时')
    }, timeoutMs)
    child.stdout.on('data', chunk => { if (stdout.length < 1 << 20) stdout += chunk.toString('utf8') })
    child.stderr.on('data', chunk => { if (stderr.length < 1 << 20) stderr += chunk.toString('utf8') })
    child.on('error', error => finish(127, error.message))
    child.on('close', code => finish(code ?? 0))
  })
}

function localAdbArgs(args) {
  if (!Array.isArray(args) || args.length < 1 || args.length > 32) throw new Error('args 必须为 1-32 项数组')
  const normalized = args.map(String)
  const verbIndex = normalized[0] === 'shell' ? 1 : 0
  const verb = String(normalized[verbIndex] || '').toLowerCase()
  if (['root', 'remount', 'reboot', 'recovery', 'sideload'].includes(verb)) throw new Error('该 ADB 动作默认禁止：' + verb)
  return normalized
}

async function connectP2P(options, rpcCall) {
  const session = new P2PSession({
    initiator: true,
    psk: options.p2pKey || options.secret || options.token,
    stun: options.stun || undefined,
  })
  try {
    const offer = await session.createOffer()
    const answer = await rpcCall(options, 'p2p.offer', { type: offer.type, sdp: offer.sdp }, 30_000)
    await session.setAnswer(answer)
    await session.waitUntilReady(25_000)
    return session
  } catch (error) {
    session.close(error)
    throw error
  }
}

function boundedTimeout(value) {
  return Math.min(Math.max(Number(value) || DEFAULT_TIMEOUT, 1000), 300_000)
}

function tool(def, options) {
  return {
    name: def.name,
    description: def.description,
    parameters: def.parameters,
    timeoutMs: def.timeoutMs || DEFAULT_TIMEOUT,
    async execute(args) {
      return def.execute(args || {}, options)
    },
  }
}

export function apply(ctx, config = {}) {
  const options = normalizeOptions(config)
  const disposers = []
  let p2pSession = null
  let p2pDisabled = false
  const remoteCall = async (method, params, timeout = DEFAULT_TIMEOUT) => {
    if (options.p2p && !p2pDisabled) {
      try {
        if (!p2pSession?.ready) p2pSession = await connectP2P(options, rpc)
        return await p2pSession.rpc(method, params, timeout)
      } catch (error) {
        if (error?.remote) throw error
        p2pDisabled = true
        p2pSession?.close()
        p2pSession = null
      }
    }
    return rpc(options, method, params, timeout)
  }
  const register = definition => {
    if (!ctx?.tools || typeof ctx.tools.register !== 'function') return
    disposers.push(ctx.tools.register(tool(definition, options)))
  }

  register({
    name: 'hydrare_local_adb',
    description: '在本机执行 ADB 命令（USB/TCP 设备），用于直接读取手机 ADB；危险动词拒绝。',
    parameters: {
      type: 'object',
      properties: {
        args: { type: 'array', items: { type: 'string' }, minItems: 1, maxItems: 32, description: '例如 ["devices"] 或 ["-s","b527edbe","shell","getprop"]' },
        timeout_ms: { type: 'number' },
      },
      required: ['args'],
      additionalProperties: false,
    },
    timeoutMs: 300_000,
    async execute(args) {
      const command = [options.adbPath, ...localAdbArgs(args.args)]
      return runLocal(command[0], command.slice(1), boundedTimeout(args.timeout_ms))
    },
  })

  register({
    name: 'hydrare_local_frida_ps',
    description: '在本机列出 USB 设备上的 Frida 进程；需要本机已安装 frida-ps 或 Python frida_tools。',
    parameters: { type: 'object', properties: {}, additionalProperties: false },
    timeoutMs: 60_000,
    async execute() {
      const first = await runLocal(options.fridaCommand, ['-U'], 60_000)
      if (first.exit_code !== 127) return first
      return runLocal(process.env.PYTHON || 'python', ['-m', 'frida_tools.ps', '-U'], 60_000)
    },
  })

  register({
    name: 'hydrare_phone_p2p',
    description: '建立 PC 与手机的 WebRTC P2P 加密数据通道；成功后续工具优先走 P2P，失败回退 relay/直连。',
    parameters: { type: 'object', properties: {}, additionalProperties: false },
    timeoutMs: 60_000,
    async execute() {
      if (p2pSession?.ready) return { ok: true, via: 'webrtc', state: 'connected' }
      try {
        p2pSession = await connectP2P(options, rpc)
        p2pDisabled = false
      } catch (error) {
        p2pDisabled = true
        throw error
      }
      return { ok: true, via: 'webrtc', state: 'connected' }
    },
  })

  register({
    name: 'hydrare_phone_status',
    description: '读取远程手机的 DSH 插件状态、机型、Android 版本和工具路径。',
    parameters: { type: 'object', properties: {}, additionalProperties: false },
    async execute(_args, opts) {
      const info = await remoteCall('node.info', {}, 15_000)
      const env = await remoteCall('env', {}, 15_000)
      return { info, env }
    },
  })

  register({
    name: 'hydrare_phone_adb',
    description: '在远程手机上执行 adb 参数（不是在本机执行）。危险动词由手机插件拒绝。',
    parameters: {
      type: 'object',
      properties: {
        args: { type: 'array', items: { type: 'string' }, minItems: 1, maxItems: MAX_ARGS, description: 'adb 参数，例如 ["shell","pm","list","packages"]' },
        timeout_ms: { type: 'number', description: '超时毫秒，1000-300000' },
      },
      required: ['args'],
      additionalProperties: false,
    },
    timeoutMs: 300_000,
    async execute(args, opts) {
      if (!Array.isArray(args.args) || args.args.length < 1 || args.args.length > MAX_ARGS) throw new Error('args 必须为 1-32 项数组')
      return remoteCall('device.adb', { args: args.args.map(String), timeout_ms: boundedTimeout(args.timeout_ms) })
    },
  })

  register({
    name: 'hydrare_phone_shell',
    description: '在远程手机的 shell 中执行命令，用于查看手机侧环境或启动手机端工具。',
    parameters: {
      type: 'object',
      properties: {
        command: { type: 'string', maxLength: 16384, description: 'shell 命令' },
        cwd: { type: 'string', description: '可选工作目录' },
        timeout_ms: { type: 'number' },
      },
      required: ['command'],
      additionalProperties: false,
    },
    timeoutMs: 300_000,
    async execute(args, opts) {
      if (!args.command || args.command.length > 16384) throw new Error('command 必填且不超过 16 KiB')
      return remoteCall('shell.exec', { command: args.command, cwd: args.cwd, timeout_ms: boundedTimeout(args.timeout_ms) })
    },
  })

  register({
    name: 'hydrare_phone_ui',
    description: '在远程手机上读取 UI 控件树，或执行点击、滑动和文本输入。',
    parameters: {
      type: 'object',
      properties: {
        action: { type: 'string', enum: ['dump', 'tap', 'swipe', 'text'], description: 'UI 操作' },
        x: { type: 'number' }, y: { type: 'number' },
        x1: { type: 'number' }, y1: { type: 'number' }, x2: { type: 'number' }, y2: { type: 'number' },
        duration_ms: { type: 'number' },
        text: { type: 'string', maxLength: MAX_TEXT },
      },
      required: ['action'],
      additionalProperties: false,
    },
    timeoutMs: 120_000,
    async execute(args, opts) {
      switch (args.action) {
        case 'dump':
          return remoteCall('device.ui.dump', {}, 30_000)
        case 'tap':
          return remoteCall('device.ui.tap', { x: Number(args.x), y: Number(args.y) }, 30_000)
        case 'swipe':
          return remoteCall('device.ui.swipe', {
            x1: Number(args.x1), y1: Number(args.y1), x2: Number(args.x2), y2: Number(args.y2),
            duration_ms: Number(args.duration_ms) || 250,
          }, 30_000)
        case 'text':
          if (!args.text || args.text.length > MAX_TEXT) throw new Error('text 必填且不超过 4 KiB')
          return remoteCall('device.ui.text', { text: args.text }, 30_000)
        default:
          throw new Error('不支持的 UI 操作')
      }
    },
  })

  register({
    name: 'hydrare_phone_agent',
    description: '把任务提示转发给手机侧 DSH Agent，由手机插件配置的本地 Agent 命令处理。',
    parameters: {
      type: 'object',
      properties: {
        prompt: { type: 'string', maxLength: 32768, description: '交给手机 Agent 的任务' },
        timeout_ms: { type: 'number' },
      },
      required: ['prompt'],
      additionalProperties: false,
    },
    timeoutMs: 300_000,
    async execute(args, opts) {
      if (!args.prompt || args.prompt.length > 32768) throw new Error('prompt 必填且不超过 32 KiB')
      return remoteCall('agent.prompt', { prompt: args.prompt, timeout_ms: boundedTimeout(args.timeout_ms) })
    },
  })

  const cleanup = () => {
    p2pSession?.close()
    p2pSession = null
    while (disposers.length) {
      const dispose = disposers.pop()
      try { dispose?.() } catch { /* ignore */ }
    }
  }
  if (typeof ctx?.effect === 'function') ctx.effect(() => cleanup)
  return cleanup
}
