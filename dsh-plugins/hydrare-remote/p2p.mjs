import {
  createCipheriv,
  createDecipheriv,
  createHmac,
  createPrivateKey,
  createPublicKey,
  diffieHellman,
  generateKeyPairSync,
  hkdfSync,
  randomBytes,
  timingSafeEqual,
} from 'node:crypto'

const HELLO_PREFIX = 'hydrare-p2p-hello-v1\0'
const SESSION_INFO = 'hydrare-p2p-session-v1'
const DEFAULT_STUN = 'stun:stun.l.google.com:19302'

function encode(value) {
  return Buffer.from(value).toString('base64')
}

function decode(value) {
  return Buffer.from(String(value || ''), 'base64')
}

function pskBytes(value) {
  if (!value) return null
  const text = String(value).trim()
  if (/^[a-f0-9]{64}$/i.test(text)) return Buffer.from(text, 'hex')
  if (/^[A-Za-z0-9+/]{43}=?$/.test(text)) {
    try { return Buffer.from(text, 'base64') } catch { /* fall through */ }
  }
  return Buffer.from(text, 'utf8')
}

function hmac(psk, ...parts) {
  const h = createHmac('sha256', psk)
  for (const part of parts) h.update(part)
  return h.digest()
}

function keyPair() {
  const pair = generateKeyPairSync('x25519', {
    publicKeyEncoding: { type: 'spki', format: 'der' },
    privateKeyEncoding: { type: 'pkcs8', format: 'der' },
  })
  return { publicKey: pair.publicKey, privateKey: pair.privateKey }
}

function hello(role, pair, psk, nonce) {
  const publicKey = Buffer.from(pair.publicKey)
  return {
    t: 'hello',
    role,
    pub: encode(publicKey),
    nonce: encode(nonce),
    mac: encode(hmac(psk, Buffer.from(HELLO_PREFIX), Buffer.from(role), Buffer.from([0]), publicKey, nonce)),
    ver: 1,
  }
}

function openHello(message, role, psk) {
  if (!message || message.t !== 'hello' || message.role !== role || message.ver !== 1) return null
  const publicKey = decode(message.pub)
  const nonce = decode(message.nonce)
  const expected = hmac(psk, Buffer.from(HELLO_PREFIX), Buffer.from(role), Buffer.from([0]), publicKey, nonce)
  const actual = decode(message.mac)
  if (actual.length !== expected.length || !timingSafeEqual(actual, expected)) return null
  return { publicKey, nonce }
}

function deriveKeys(psk, shared, initiatorNonce, responderNonce, isInitiator) {
  const salt = Buffer.concat([initiatorNonce, responderNonce])
  const master = Buffer.from(hkdfSync('sha256', Buffer.concat([shared, psk]), salt, SESSION_INFO, 32))
  return {
    send: Buffer.from(hkdfSync('sha256', master, salt, isInitiator ? 'pc->phone' : 'phone->pc', 32)),
    recv: Buffer.from(hkdfSync('sha256', master, salt, isInitiator ? 'phone->pc' : 'pc->phone', 32)),
  }
}

function seal(key, sequence, plaintext) {
  const iv = randomBytes(12)
  const cipher = createCipheriv('aes-256-gcm', key, iv)
  const aad = Buffer.from(`hydrare-p2p-v1:${sequence}`)
  cipher.setAAD(aad)
  const body = Buffer.concat([cipher.update(Buffer.from(plaintext)), cipher.final()])
  return JSON.stringify({ n: sequence, iv: encode(iv), data: encode(body), tag: encode(cipher.getAuthTag()) })
}

function unseal(key, expectedSequence, packet) {
  if (!packet || !Number.isSafeInteger(packet.n) || packet.n !== expectedSequence) throw new Error('P2P 消息序号不连续')
  const iv = decode(packet.iv)
  const tag = decode(packet.tag)
  const body = decode(packet.data)
  if (iv.length !== 12 || tag.length !== 16) throw new Error('P2P 加密包格式无效')
  const decipher = createDecipheriv('aes-256-gcm', key, iv)
  decipher.setAAD(Buffer.from(`hydrare-p2p-v1:${packet.n}`))
  decipher.setAuthTag(tag)
  return Buffer.concat([decipher.update(body), decipher.final()])
}

async function loadPeerConnection() {
  const module = await import('werift')
  if (typeof module.RTCPeerConnection !== 'function') throw new Error('当前运行环境没有 WebRTC 实现')
  return module.RTCPeerConnection
}

function waitGathering(pc, timeout = 12000) {
  if (pc.iceGatheringState === 'complete') return Promise.resolve()
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('P2P ICE 收集超时')), timeout)
    pc.onicegatheringstatechange = () => {
      if (pc.iceGatheringState === 'complete') {
        clearTimeout(timer)
        resolve()
      }
    }
  })
}

function waitOpen(channel, timeout = 15000) {
  if (channel.readyState === 'open') return Promise.resolve()
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('P2P DataChannel 连接超时')), timeout)
    channel.onopen = () => {
      clearTimeout(timer)
      resolve()
    }
  })
}

export class P2PSession {
  constructor(options = {}) {
    this.isInitiator = Boolean(options.initiator)
    this.psk = pskBytes(options.psk)
    this.role = this.isInitiator ? 'pc' : 'phone'
    this.peerRole = this.isInitiator ? 'phone' : 'pc'
    this.dispatch = options.dispatch || null
    this.stun = options.stun === false ? [] : (Array.isArray(options.stun) ? options.stun : [options.stun || DEFAULT_STUN])
    this.pc = null
    this.channel = null
    this.keys = null
    this.sendSeq = 1
    this.recvSeq = 1
    this.pending = new Map()
    this.nextId = 1
    this.ready = false
    this.closed = false
    this.readyPromise = new Promise((resolve, reject) => {
      this.resolveReady = resolve
      this.rejectReady = reject
    })
    this.localPair = keyPair()
    this.localNonce = randomBytes(16)
    this.helloSent = false
    this.helloReceived = false
    this.channelPromise = new Promise(resolve => { this.resolveChannel = resolve })
    if (!this.psk) throw new Error('P2P 缺少共享密钥（token 或 secret）')
  }

  async init() {
    if (this.pc) return
    const RTCPeerConnection = await loadPeerConnection()
    this.pc = new RTCPeerConnection({ iceServers: this.stun.length ? [{ urls: this.stun }] : [] })
    this.pc.onconnectionstatechange = () => {
      if (this.pc.connectionState === 'failed' || this.pc.connectionState === 'closed') this.close(new Error('P2P 连接已断开'))
    }
    if (this.isInitiator) {
      this.channel = this.pc.createDataChannel('hydrare', { ordered: true })
      this.attachChannel(this.channel)
      this.resolveChannel(this.channel)
    } else {
      this.pc.ondatachannel = event => {
        this.channel = event.channel
        this.attachChannel(this.channel)
        this.resolveChannel(this.channel)
      }
    }
  }

  attachChannel(channel) {
    channel.onopen = () => {
      this.channel = channel
      this.beginHandshake().catch(error => this.close(error))
    }
    channel.onmessage = event => this.onMessage(event.data).catch(error => this.close(error))
    channel.onclose = () => this.close(new Error('P2P 数据通道已关闭'))
  }

  async beginHandshake() {
    if (this.ready) return this.readyPromise
    if (!this.channel) await this.channelPromise
    if (this.channel.readyState !== 'open') await waitOpen(this.channel)
    if (!this.helloSent) {
      this.helloSent = true
      this.channel.send(JSON.stringify(hello(this.role, this.localPair, this.psk, this.localNonce)))
    }
    return this.readyPromise
  }

  async handleHello(message) {
    if (this.ready || this.helloReceived) return
    const remote = openHello(message, this.peerRole, this.psk)
    if (!remote) throw new Error('P2P 身份校验失败')
    this.helloReceived = true
    const shared = diffieHellman({
      privateKey: createPrivateKey({ key: this.localPair.privateKey, format: 'der', type: 'pkcs8' }),
      publicKey: createPublicKey({ key: remote.publicKey, format: 'der', type: 'spki' }),
    })
    const initiatorNonce = this.isInitiator ? this.localNonce : remote.nonce
    const responderNonce = this.isInitiator ? remote.nonce : this.localNonce
    this.keys = deriveKeys(this.psk, shared, initiatorNonce, responderNonce, this.isInitiator)
    this.ready = true
    this.resolveReady?.()
  }

  async createOffer() {
    this.pairNonce = randomBytes(16)
    await this.init()
    const offer = await this.pc.createOffer()
    await this.pc.setLocalDescription(offer)
    await waitGathering(this.pc)
    const description = this.pc.localDescription
    return { type: description.type, sdp: description.sdp }
  }

  async acceptOffer(offer) {
    this.pairNonce = randomBytes(16)
    await this.init()
    await this.pc.setRemoteDescription({ type: 'offer', sdp: String(offer.sdp || '') })
    const answer = await this.pc.createAnswer()
    await this.pc.setLocalDescription(answer)
    await waitGathering(this.pc)
    const description = this.pc.localDescription
    return { type: description.type, sdp: description.sdp }
  }

  async setAnswer(answer) {
    await this.init()
    await this.pc.setRemoteDescription({ type: 'answer', sdp: String(answer.sdp || '') })
    await waitOpen(this.channel)
    return this.beginHandshake()
  }

  async waitUntilReady(timeout = 20000) {
    const ready = this.readyPromise || this.beginHandshake()
    let timer
    try {
      await Promise.race([
        ready,
        new Promise((_, reject) => { timer = setTimeout(() => reject(new Error('P2P 握手超时')), timeout) }),
      ])
    } finally {
      clearTimeout(timer)
    }
    return this
  }

  async onMessage(raw) {
    let message
    try { message = JSON.parse(String(raw)) } catch { return }
    if (message.t === 'hello') {
      await this.handleHello(message)
      return
    }
    if (!this.ready || !this.keys) throw new Error('P2P 尚未完成握手')
    const plaintext = unseal(this.keys.recv, this.recvSeq, message)
    this.recvSeq += 1
    let payload
    try { payload = JSON.parse(plaintext.toString('utf8')) } catch { return }
    if (payload.method) {
      const response = await this.serve(payload)
      this.channel.send(seal(this.keys.send, this.sendSeq, JSON.stringify(response)))
      this.sendSeq += 1
      return
    }
    const wait = this.pending.get(String(payload.id))
    if (!wait) return
    this.pending.delete(String(payload.id))
    if (payload.error) {
      const error = new Error(payload.error.message || 'P2P 调用失败')
      error.remote = true
      wait.reject(error)
    } else wait.resolve(payload.result)
  }

  async serve(payload) {
    try {
      if (!this.dispatch) throw new Error('P2P 接收端未启用 RPC')
      const result = await this.dispatch(String(payload.method), payload.params || {})
      return { id: payload.id, result }
    } catch (error) {
      return { id: payload.id, error: { message: error.message || 'P2P 调用失败' } }
    }
  }

  async rpc(method, params = {}, timeout = 120000) {
    if (!this.ready || !this.channel || this.channel.readyState !== 'open') throw new Error('P2P 尚未连接')
    const id = 'p2p-' + this.nextId++
    const packet = seal(this.keys.send, this.sendSeq, JSON.stringify({ id, method, params }))
    this.sendSeq += 1
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id)
        reject(new Error('P2P 调用超时'))
      }, timeout)
      this.pending.set(id, {
        resolve: value => { clearTimeout(timer); resolve(value) },
        reject: error => { clearTimeout(timer); reject(error) },
      })
      this.channel.send(packet)
    })
  }

  close(reason) {
    if (this.closed) return
    this.closed = true
    for (const pending of this.pending.values()) pending.reject(reason || new Error('P2P 连接已关闭'))
    this.pending.clear()
    this.rejectReady?.(reason || new Error('P2P 连接已关闭'))
    try { this.channel?.close() } catch { /* ignore */ }
    try { this.pc?.close() } catch { /* ignore */ }
  }
}

export { DEFAULT_STUN, pskBytes }
