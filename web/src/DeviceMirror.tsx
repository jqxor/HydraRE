import {useCallback, useEffect, useRef, useState, type PointerEvent as ReactPointerEvent} from 'react'
import {api} from './api'
import {Icon} from './Icon'
import {ActionButton, IntegrationEmpty, IntegrationError} from './IntegrationUI'
import type {Device} from './DevicesPage'

type Point = {x:number;y:number}
const keyActions = [
  {id:'back', label:'返回', icon:'arrow'},
  {id:'home', label:'Home', icon:'grid'},
  {id:'app_switch', label:'任务', icon:'grid'},
  {id:'enter', label:'回车', icon:'check'},
] as const

export default function DeviceMirror(){
  const [devices,setDevices]=useState<Device[]>([])
  const [serial,setSerial]=useState('')
  const [image,setImage]=useState('')
  const [size,setSize]=useState({width:0,height:0})
  const [error,setError]=useState('')
  const [busy,setBusy]=useState('')
  const [text,setText]=useState('')
  const [live,setLive]=useState(true)
  const [lastAt,setLastAt]=useState('')
  const imageRef=useRef<HTMLImageElement>(null)
  const down=useRef<Point|null>(null)
  const urlRef=useRef('')
  const active=useRef(true)

  useEffect(()=>{
    active.current=true
    void api<{devices:Device[]}>('/api/devices').then(value=>{
      if(!active.current)return
      const online=(value.devices||[]).filter(device=>device.registered&&device.state==='online')
      setDevices(online)
      setSerial(current=>current&&online.some(device=>device.serial===current)?current:online[0]?.serial||'')
    }).catch(reason=>{if(active.current)setError(reason instanceof Error?reason.message:'读取设备列表失败')})
    return ()=>{active.current=false}
  },[])

  const refresh=useCallback(async()=>{
    if(!serial)return
    try{
      const response=await fetch(`/api/devices/${encodeURIComponent(serial)}/screen`,{cache:'no-store'})
      if(!response.ok){
        const message=await response.json().catch(()=>({error:`HTTP ${response.status}`}))
        throw new Error(message.error||`读取屏幕失败（HTTP ${response.status}）`)
      }
      if(!(response.headers.get('content-type')||'').includes('image/png'))throw new Error('设备没有返回 PNG 屏幕')
      const blob=await response.blob()
      if(!active.current)return
      const next=URL.createObjectURL(blob)
      const previous=urlRef.current
      urlRef.current=next
      setImage(next)
      if(previous)URL.revokeObjectURL(previous)
      setError('')
      setLastAt(new Date().toLocaleTimeString('zh-CN',{hour12:false}))
    }catch(reason){
      if(active.current)setError(reason instanceof Error?reason.message:'读取屏幕失败')
    }
  },[serial])

  useEffect(()=>{
    if(!live||!serial){return}
    void refresh()
    const timer=window.setInterval(()=>void refresh(),1200)
    return ()=>window.clearInterval(timer)
  },[live,serial,refresh])
  useEffect(()=>()=>{if(urlRef.current)URL.revokeObjectURL(urlRef.current)},[])

  async function send(action:string, point?:Point){
    if(!serial)return
    setBusy(action)
    try{
      const body:Record<string,unknown>={action}
      if(point){body.x=Math.round(point.x);body.y=Math.round(point.y)}
      if(action==='text')body.text=text
      await api(`/api/devices/${encodeURIComponent(serial)}/input`,body)
      if(action==='text')setText('')
      setError('')
      window.setTimeout(()=>void refresh(),120)
    }catch(reason){setError(reason instanceof Error?reason.message:'投屏操作失败')}
    finally{setBusy('')}
  }

  function mapPoint(event:ReactPointerEvent<HTMLImageElement>):Point{
    const rect=event.currentTarget.getBoundingClientRect()
    return {x:(event.clientX-rect.left)/rect.width*size.width,y:(event.clientY-rect.top)/rect.height*size.height}
  }
  function pointerDown(event:ReactPointerEvent<HTMLImageElement>){down.current=mapPoint(event);event.currentTarget.setPointerCapture(event.pointerId)}
  function pointerUp(event:ReactPointerEvent<HTMLImageElement>){
    const start=down.current
    down.current=null
    const end=mapPoint(event)
    if(!start)return
    const distance=Math.hypot(end.x-start.x,end.y-start.y)
    if(distance<18){void send('tap',end);return}
    setBusy('swipe')
    void api(`/api/devices/${encodeURIComponent(serial)}/input`,{action:'swipe',x:Math.round(start.x),y:Math.round(start.y),x2:Math.round(end.x),y2:Math.round(end.y),duration_ms:250}).then(()=>{window.setTimeout(()=>void refresh(),120)}).catch(reason=>setError(reason instanceof Error?reason.message:'滑动失败')).finally(()=>setBusy(''))
  }

  if(!devices.length)return <IntegrationEmpty icon="phone" title="没有可投屏的在线设备">先连接并注册 Android 真机或模拟器，再回来操作。</IntegrationEmpty>

  return <div className="device-mirror">
    <div className="device-mirror-toolbar">
      <label>投屏设备<select aria-label="投屏设备" value={serial} onChange={event=>setSerial(event.target.value)}>{devices.map(device=><option key={device.serial} value={device.serial}>{device.name||device.model||device.serial} · {device.serial}</option>)}</select></label>
      <ActionButton icon="refresh" disabled={!serial||busy==='refresh'} onClick={()=>void refresh()}>{lastAt?`刷新 · ${lastAt}`:'刷新画面'}</ActionButton>
      <button type="button" className="button" aria-pressed={live} onClick={()=>setLive(value=>!value)}><Icon name={live?'clock':'play'} size={15}/>{live?'暂停轮询':'恢复轮询'}</button>
      <button type="button" className="button" onClick={()=>{const frame=imageRef.current?.closest('.device-mirror-frame');if(frame instanceof HTMLElement)void frame.requestFullscreen?.()}}><Icon name="arrow" size={15}/>全屏</button>
    </div>
    {error&&<IntegrationError retry={()=>void refresh()}>{error}</IntegrationError>}
    <div className="device-mirror-frame">
      {image?<img ref={imageRef} src={image} alt={`${serial} 设备屏幕`} draggable={false} onLoad={event=>setSize({width:event.currentTarget.naturalWidth,height:event.currentTarget.naturalHeight})} onPointerDown={pointerDown} onPointerUp={pointerUp}/>:<div className="device-mirror-placeholder"><Icon name="phone" size={28}/><p>{live?'正在读取设备画面…':'已暂停轮询'}</p></div>}
      {busy&&busy!=='refresh'&&<span className="device-mirror-busy">{busy==='swipe'?'滑动中…':'操作中…'}</span>}
    </div>
    <div className="device-mirror-actions">
      {keyActions.map(action=><ActionButton key={action.id} icon={action.icon} disabled={!!busy} onClick={()=>void send(action.id)}>{action.label}</ActionButton>)}
      <form className="device-mirror-text" onSubmit={event=>{event.preventDefault();if(text.trim())void send('text')}}><input aria-label="向设备输入文本" value={text} maxLength={2000} onChange={event=>setText(event.target.value)} placeholder="输入文本后回车发送"/><ActionButton type="submit" icon="send" disabled={!text.trim()||!!busy}>发送</ActionButton></form>
    </div>
    <p className="field-hint">当前为截图轮询投屏（约 1.2 秒/帧），点击画面即点击设备，拖动即滑动。低延迟 scrcpy 视频流后续接入；截图不写入任务证据，需要留证请使用任务内的界面观察。</p>
  </div>
}
