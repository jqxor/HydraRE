import {useEffect, useRef, type PointerEvent as ReactPointerEvent} from 'react'

type Props = {
  serial: string
  onReady: () => void
  onFallback: (reason: string) => void
  onSize: (width: number, height: number) => void
  onPointerDown: (event: ReactPointerEvent<HTMLCanvasElement>) => void
  onPointerUp: (event: ReactPointerEvent<HTMLCanvasElement>) => void
}

function concat(left: Uint8Array, right: Uint8Array) {
  const out = new Uint8Array(left.length + right.length)
  out.set(left)
  out.set(right, left.length)
  return out
}

function nalUnits(data: Uint8Array): {units: Uint8Array[]; rest: Uint8Array} {
  const starts: number[] = []
  for (let i = 0; i + 3 < data.length; i++) {
    if (data[i] === 0 && data[i + 1] === 0 && data[i + 2] === 1) starts.push(i)
    else if (i + 4 < data.length && data[i] === 0 && data[i + 1] === 0 && data[i + 2] === 0 && data[i + 3] === 1) starts.push(i)
  }
  if (starts.length < 2) return {units: [], rest: data}
  const units: Uint8Array[] = []
  for (let i = 0; i < starts.length - 1; i++) units.push(data.slice(starts[i], starts[i + 1]))
  return {units, rest: data.slice(starts[starts.length - 1])}
}

function nalType(unit: Uint8Array) {
  const offset = unit[2] === 1 ? 3 : 4
  return unit[offset] & 0x1f
}

export default function MirrorVideo({serial, onReady, onFallback, onSize, onPointerDown, onPointerUp}: Props) {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const callbacks = useRef({onReady, onFallback, onSize})
  callbacks.current = {onReady, onFallback, onSize}
  useEffect(() => {
    let cancelled = false
    let decoder: VideoDecoder | undefined
    const controller = new AbortController()
    let lastSize = ''
    const fail = (reason: string) => {
      if (cancelled) return
      cancelled = true
      controller.abort()
      try { decoder?.close() } catch { /* already closed */ }
      callbacks.current.onFallback(reason)
    }
    const run = async () => {
      if (typeof VideoDecoder === 'undefined') {
        fail('当前运行环境不支持 WebCodecs')
        return
      }
      const response = await fetch(`/api/devices/${encodeURIComponent(serial)}/video`, {cache: 'no-store', signal: controller.signal})
      if (!response.ok) {
        const detail = await response.json().catch(() => ({error: `HTTP ${response.status}`}))
        throw new Error(detail.error || `实时画面失败（HTTP ${response.status}）`)
      }
      if (!(response.headers.get('content-type') || '').includes('video/h264')) throw new Error('设备没有返回 H.264 画面')
      const config = {codec: 'avc1.42E01E', optimizeForLatency: true, avc: {format: 'annexb'}} as VideoDecoderConfig
      const support = await VideoDecoder.isConfigSupported(config)
      if (!support.supported) throw new Error('当前环境不支持 H.264 解码')
      decoder = new VideoDecoder({
        output: frame => {
          const canvas = canvasRef.current
          if (canvas) {
            const width = frame.displayWidth || frame.codedWidth
            const height = frame.displayHeight || frame.codedHeight
            if (canvas.width !== width || canvas.height !== height) {
              canvas.width = width
              canvas.height = height
            }
            const context = canvas.getContext('2d')
            context?.drawImage(frame, 0, 0, width, height)
            const key = `${width}x${height}`
            if (key !== lastSize) {
              lastSize = key
              callbacks.current.onSize(width, height)
            }
          }
          frame.close()
        },
        error: error => fail(error.message || 'H.264 解码失败'),
      })
      decoder.configure(config)
      callbacks.current.onReady()
      const reader = response.body?.getReader()
      if (!reader) throw new Error('实时画面没有可读数据')
      let pending: Uint8Array<ArrayBufferLike> = new Uint8Array(0)
      let timestamp = 0
      let keySeen = false
      const parameterSets: Uint8Array[] = []
      while (!cancelled) {
        const {value, done} = await reader.read()
        if (done) break
        pending = concat(pending, value)
        const {units, rest} = nalUnits(pending)
        pending = rest
        for (const unit of units) {
          const type = nalType(unit)
          if (type === 7 || type === 8 || type === 6 || type === 9) {
            parameterSets.push(unit)
            if (parameterSets.length > 8) parameterSets.shift()
            continue
          }
          if (type !== 1 && type !== 5) continue
          if (type === 5) keySeen = true
          if (!keySeen) continue
          const parts = type === 5 ? [...parameterSets, unit] : [unit]
          const data = parts.reduce((all, part) => concat(all, part), new Uint8Array(0))
          decoder.decode(new EncodedVideoChunk({type: type === 5 ? 'key' : 'delta', timestamp, data: data as Uint8Array<ArrayBuffer>}))
          timestamp += 33333
        }
      }
      if (!cancelled) fail('实时画面连接已结束')
    }
    void run().catch(error => fail(error instanceof Error ? error.message : '实时画面启动失败'))
    return () => {
      cancelled = true
      controller.abort()
      try { decoder?.close() } catch { /* already closed */ }
    }
  }, [serial])
  return <canvas ref={canvasRef} className="device-mirror-canvas" onPointerDown={onPointerDown} onPointerUp={onPointerUp}/>
}
