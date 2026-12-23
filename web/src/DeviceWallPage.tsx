import {useCallback, useEffect, useRef, useState} from 'react'
import {api} from './api'
import {Icon} from './Icon'
import {WorkbenchSection} from './WorkbenchSection'
import {IntegrationEmpty, IntegrationError, IntegrationLoading} from './IntegrationUI'
import type {Device} from './DevicesPage'
import './device-wall.css'

type Inventory = {devices: Device[]}
type WallImage = {url: string; at: string}

function popupSize(width: number, height: number) {
  const contentHeight = 900
  const screenWidth = width > 0 && height > 0 ? contentHeight * width / height : 420
  const contentWidth = Math.max(320, Math.min(1100, screenWidth))
  return {width: Math.round(contentWidth + 58), height: contentHeight + 40}
}

function mirrorBridge(serial: string, width: number, height: number) {
  const bridge = (window as typeof window & {hydrareDesktop?: {openMirrorWindow?: (serial?: string, width?: number, height?: number) => Promise<void>}}).hydrareDesktop
  if (bridge?.openMirrorWindow) {
    void bridge.openMirrorWindow(serial, width, height)
    return
  }
  const params = new URLSearchParams(location.search)
  params.set('standalone', '1')
  params.set('serial', serial)
  const size = popupSize(width, height)
  window.open(`/?${params}#mirror`, `hydrare-mirror-${serial}`, `popup,width=${size.width},height=${size.height}`)
}

export default function DeviceWallPage() {
  const [devices, setDevices] = useState<Device[]>([])
  const [images, setImages] = useState<Record<string, WallImage>>({})
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [query, setQuery] = useState('')
  const active = useRef(true)
  const imagesRef = useRef<Record<string, WallImage>>({})
  const sizesRef = useRef<Record<string, {width: number; height: number}>>({})
  const fetching = useRef(false)

  const loadDevices = useCallback(async () => {
    try {
      const value = await api<Inventory>('/api/devices')
      if (!active.current) return
      setDevices(value.devices || [])
      setError('')
    } catch (reason) {
      if (active.current) setError(reason instanceof Error ? reason.message : '读取设备失败')
    } finally {
      if (active.current) setLoading(false)
    }
  }, [])

  useEffect(() => {
    active.current = true
    void loadDevices()
    const timer = window.setInterval(() => void loadDevices(), 6000)
    return () => {
      active.current = false
      window.clearInterval(timer)
      for (const image of Object.values(imagesRef.current)) URL.revokeObjectURL(image.url)
    }
  }, [loadDevices])

  useEffect(() => {
    let stopped = false
    const timer = window.setInterval(async () => {
      if (stopped || fetching.current) return
      fetching.current = true
      if (!document.hasFocus()) { fetching.current = false; return }
      const online = devices.filter(device => device.registered && device.state === 'online')
      const next: Record<string, WallImage> = {}
      try {
        for (const device of online) {
          try {
            const response = await fetch(`/api/devices/${encodeURIComponent(device.serial)}/screen`, {cache: 'no-store'})
            if (!response.ok) continue
            const blob = await response.blob()
            next[device.serial] = {url: URL.createObjectURL(blob), at: new Date().toLocaleTimeString('zh-CN', {hour12: false})}
          } catch { /* keep the previous frame for this wall */ }
        }
        if (!stopped) {
          for (const [serial, previous] of Object.entries(imagesRef.current)) {
            if (!next[serial]) next[serial] = previous
            else if (next[serial].url !== previous.url) URL.revokeObjectURL(previous.url)
          }
          for (const [serial, image] of Object.entries(imagesRef.current)) {
            if (!next[serial]) URL.revokeObjectURL(image.url)
          }
          imagesRef.current = next
          setImages(next)
        } else {
          for (const image of Object.values(next)) URL.revokeObjectURL(image.url)
        }
      } finally {
        fetching.current = false
      }
    }, 1800)
    return () => {
      stopped = true
      window.clearInterval(timer)
    }
  }, [devices])

  async function openDevice(device: Device) {
    let size = sizesRef.current[device.serial]
    if (!size) {
      try {
        const response = await fetch(`/api/devices/${encodeURIComponent(device.serial)}/screen`, {cache: 'no-store'})
        if (response.ok) {
          const bitmap = await createImageBitmap(await response.blob())
          size = {width: bitmap.width, height: bitmap.height}
          sizesRef.current[device.serial] = size
          bitmap.close()
        }
      } catch { /* fall back to the default window ratio */ }
    }
    mirrorBridge(device.serial, size?.width || 0, size?.height || 0)
  }

  const visible = devices.filter(device => {
    if (!device.registered) return false
    const needle = query.trim().toLowerCase()
    if (!needle) return true
    return [device.serial, device.name, device.device_name, device.model, device.state]
      .filter(Boolean)
      .some(value => String(value).toLowerCase().includes(needle))
  })

  return <div className="device-wall-page">
    <div className="page-heading"><div><div className="eyebrow">DEVICE WALL</div><h1>设备屏幕墙</h1><p>所有在线设备的最新画面。点击任意设备，打开独立投屏窗口。</p></div></div>
    <WorkbenchSection className="device-wall-section" title="在线设备" description={`${visible.length} 台设备 · 点击打开独立投屏`} ariaLabel="设备屏幕墙">
      <div className="device-wall-toolbar">
        <label className="device-wall-search"><Icon name="search" size={16}/><input aria-label="搜索设备" placeholder="搜索设备名称、序列号或型号" value={query} onChange={event => setQuery(event.target.value)}/></label>
        <button type="button" className="button" onClick={() => void loadDevices()}><Icon name="refresh" size={15}/>刷新设备</button>
      </div>
      {error && <IntegrationError retry={() => void loadDevices()}>{error}</IntegrationError>}
      {loading ? <IntegrationLoading>正在读取设备画面…</IntegrationLoading> : visible.length ? <div className="device-wall-grid">
        {visible.map(device => {
          const image = images[device.serial]
          return <button type="button" className={`device-wall-card state-${device.state}`} key={device.serial} onClick={() => void openDevice(device)} aria-label={`打开 ${device.name || device.model || device.serial} 的独立投屏`}>
            <div className="device-wall-screen">
              {image ? <img src={image.url} alt={`${device.name || device.model || device.serial} 的设备画面`} draggable={false} onLoad={event => { sizesRef.current[device.serial] = {width: event.currentTarget.naturalWidth, height: event.currentTarget.naturalHeight} }}/> : <div className="device-wall-placeholder"><Icon name="phone" size={30}/><span>{device.state === 'online' ? '正在读取画面…' : '设备不在线'}</span></div>}
              <span className="device-wall-state"><i/>{device.state === 'online' ? '在线' : device.state === 'unauthorized' ? '未授权' : '离线'}</span>
              <span className="device-wall-open"><Icon name="arrow" size={16}/>独立投屏</span>
            </div>
            <div className="device-wall-meta"><strong>{device.name || device.device_name || device.model || device.serial}</strong><span>{device.model || 'Android 设备'}{device.android_version ? ` · Android ${device.android_version}` : ''}</span><code>{device.serial}</code></div>
          </button>
        })}
      </div> : <IntegrationEmpty icon="phone" title={query ? '没有匹配的设备' : '还没有已注册设备'}>先在“设备与模拟器”连接并注册设备，再回来打开屏幕墙。</IntegrationEmpty>}
    </WorkbenchSection>
  </div>
}
