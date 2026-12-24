import {useCallback, useEffect, useRef, useState, type ClipboardEvent as ReactClipboardEvent, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent} from 'react'
import {api} from './api'
import {Icon} from './Icon'
import {ActionButton, IntegrationEmpty, IntegrationError} from './IntegrationUI'
import MirrorVideo from './MirrorVideo'
import type {Device} from './DevicesPage'

type Point = {x:number;y:number}

const railKeys = [
  {id:'power', label:'电源键', icon:'power'},
  {id:'volume_up', label:'音量 +', icon:'volume'},
  {id:'volume_down', label:'音量 -', icon:'volume'},
  {id:'rotate', label:'旋转屏幕', icon:'rotate'},
  {id:'back', label:'返回', icon:'arrow'},
  {id:'home', label:'主屏幕', icon:'home'},
  {id:'app_switch', label:'最近任务', icon:'layers'},
  {id:'enter', label:'回车', icon:'check'},
] as const

export default function DeviceMirror({initialSerial=''}:{initialSerial?:string}){
  const [devices,setDevices]=useState<Device[]>([])
  const [serial,setSerial]=useState(initialSerial)
  const [image,setImage]=useState('')
  const [size,setSize]=useState({width:0,height:0})
  const [error,setError]=useState('')
  const [busy,setBusy]=useState('')
  const [live,setLive]=useState(true)
  const [lastAt,setLastAt]=useState('')
  const [marker,setMarker]=useState<(Point & {key:number})|null>(null)
  const [videoState,setVideoState]=useState<'trying'|'active'|'failed'>('trying')
  const [videoAttempt,setVideoAttempt]=useState(0)
  const [frameBox,setFrameBox]=useState({width:0,height:0})
  const frameRef=useRef<HTMLDivElement>(null)
  const keyboardRef=useRef<HTMLTextAreaElement>(null)
  const textBuffer=useRef('')
  const textTimer=useRef(0)
  const down=useRef<Point|null>(null)
  const urlRef=useRef('')
  const active=useRef(true)
  const fetching=useRef(false)

  useEffect(()=>{
    const frame=frameRef.current
    if(!frame)return
    const measure=(entries?:ResizeObserverEntry[])=>{
      const content=entries?.[0]?.contentRect
      if(content){setFrameBox({width:content.width,height:content.height});return}
      const style=getComputedStyle(frame)
      setFrameBox({
        width:frame.clientWidth-(parseFloat(style.paddingLeft)||0)-(parseFloat(style.paddingRight)||0),
        height:frame.clientHeight-(parseFloat(style.paddingTop)||0)-(parseFloat(style.paddingBottom)||0),
      })
    }
    measure()
    const observer=new ResizeObserver(entries=>measure(entries))
    observer.observe(frame)
    return ()=>observer.disconnect()
  },[devices.length])

  const focusKeyboard=useCallback(()=>{window.setTimeout(()=>keyboardRef.current?.focus({preventScroll:true}),0)},[])

  useEffect(()=>{
    active.current=true
    void api<{devices:Device[]}>('/api/devices').then(value=>{
      if(!active.current)return
      const online=(value.devices||[]).filter(device=>device.registered&&device.state==='online')
      setDevices(online)
      setSerial(current=>current&&online.some(device=>device.serial===current)?current:(initialSerial&&online.some(device=>device.serial===initialSerial)?initialSerial:online[0]?.serial||''))
    }).catch(reason=>{if(active.current)setError(reason instanceof Error?reason.message:'读取设备列表失败')})
    return ()=>{active.current=false}
  },[initialSerial])

  useEffect(()=>{
    const onWindowFocus=()=>{
      const active=document.activeElement
      if(active && /^(INPUT|SELECT|TEXTAREA)$/.test(active.tagName)) return
      focusKeyboard()
    }
    window.addEventListener('focus',onWindowFocus)
    return ()=>window.removeEventListener('focus',onWindowFocus)
  },[focusKeyboard])
  const refresh=useCallback(async()=>{
    if(!serial||fetching.current)return
    fetching.current=true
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
    }finally{fetching.current=false}
  },[serial])

  useEffect(()=>{setVideoState('trying');setVideoAttempt(0)},[serial])

  useEffect(()=>{
    if(!live||!serial||videoState!=='failed')return
    let stopped=false
    let timer=0
    const tick=async()=>{
      if(stopped)return
      await refresh()
      if(!stopped)timer=window.setTimeout(tick,70)
    }
    void tick()
    return ()=>{stopped=true;window.clearTimeout(timer)}
  },[live,serial,videoState,refresh])
  useEffect(()=>()=>{if(urlRef.current)URL.revokeObjectURL(urlRef.current)},[])

  function queueText(value:string){
    textBuffer.current += value
    window.clearTimeout(textTimer.current)
    textTimer.current = window.setTimeout(() => {
      const text = textBuffer.current
      textBuffer.current = ''
      if (text) void sendText(text)
    }, 60)
  }
  async function sendTouch(action:'tap'|'swipe', start:Point, end:Point, duration=0){
    if (!serial || !size.width || !size.height) return
    setMarker({...end,key:Date.now()})
    try {
      await api(`/api/devices/${encodeURIComponent(serial)}/touch`, {
        action, x:Math.round(start.x), y:Math.round(start.y),
        x2:Math.round(end.x), y2:Math.round(end.y),
        width:size.width, height:size.height, duration_ms:duration,
      })
      setError('')
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : '触控失败')
    }
  }
  async function sendText(text:string, paste=false){
    if (!serial || !text) return
    try {
      await api(`/api/devices/${encodeURIComponent(serial)}/text`, { text, paste })
      setError('')
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : '键盘输入失败')
    }
  }
  function onKeyboardDown(event:ReactKeyboardEvent<HTMLTextAreaElement>){
    if (event.nativeEvent.isComposing) return
    if (event.key === 'Backspace') { event.preventDefault(); void send('backspace'); return }
    if (event.key === 'Enter') { event.preventDefault(); void send('enter'); return }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'v') return
    if (!event.ctrlKey && !event.metaKey && !event.altKey && event.key.length === 1) {
      event.preventDefault()
      queueText(event.key)
    }
  }
  function onKeyboardPaste(event:ReactClipboardEvent<HTMLTextAreaElement>){
    const text = event.clipboardData.getData('text')
    event.preventDefault()
    event.currentTarget.value = ''
    if (text) void sendText(text, true)
  }
  async function send(action:string, point?:Point){
    if(!serial)return
    setBusy(action)
    try{
      const body:Record<string,unknown>={action}
      if(point){body.x=Math.round(point.x);body.y=Math.round(point.y)}
      await api(`/api/devices/${encodeURIComponent(serial)}/input`,body)
      setError('')
      if(videoState==='failed')void refresh()
    }catch(reason){setError(reason instanceof Error?reason.message:'投屏操作失败')}
    finally{setBusy('')}
  }

  function mapPoint(event:ReactPointerEvent<HTMLImageElement|HTMLCanvasElement>):Point{
    const rect=event.currentTarget.getBoundingClientRect()
    return {x:(event.clientX-rect.left)/rect.width*size.width,y:(event.clientY-rect.top)/rect.height*size.height}
  }
  function pointerDown(event:ReactPointerEvent<HTMLImageElement|HTMLCanvasElement>){focusKeyboard();down.current=mapPoint(event);event.currentTarget.setPointerCapture(event.pointerId)}
  function pointerUp(event:ReactPointerEvent<HTMLImageElement|HTMLCanvasElement>){
    const start=down.current
    down.current=null
    const end=mapPoint(event)
    if(!start)return
    const distance=Math.hypot(end.x-start.x,end.y-start.y)
    if(distance<18){void sendTouch('tap',end,end);return}
    setBusy('swipe')
    void sendTouch('swipe',start,end,220).finally(()=>setBusy(''))
  }

  function fullscreen(){
    if(frameRef.current)void frameRef.current.requestFullscreen?.()
  }
  function saveScreenshot(){
    if(!serial)return
    const canvas=frameRef.current?.querySelector('canvas')
    const href=canvas ? canvas.toDataURL('image/png') : image
    if(!href)return
    const link=document.createElement('a')
    link.href=href
    link.download=`hydrare-${serial}-${Date.now()}.png`
    link.click()
  }

  const fitted = size.width>0&&size.height>0&&frameBox.width>0&&frameBox.height>0
    ? (()=>{
        const scale=Math.min(frameBox.width/size.width,frameBox.height/size.height)
        return {width:Math.max(1,Math.floor(size.width*scale)),height:Math.max(1,Math.floor(size.height*scale))}
      })()
    : undefined

  if(!devices.length)return <IntegrationEmpty icon="phone" title="没有可投屏的在线设备">先连接并注册 Android 真机或模拟器，再回来操作。</IntegrationEmpty>

  return <div className="device-mirror">
    <textarea ref={keyboardRef} className="device-mirror-keyboard" aria-label="设备键盘输入" tabIndex={-1} onKeyDown={onKeyboardDown} onPaste={onKeyboardPaste} onCompositionEnd={event=>{event.currentTarget.value='';if(event.data)queueText(event.data)}}/>
    <div className="device-mirror-toolbar">
      <label>投屏设备<select aria-label="投屏设备" value={serial} onChange={event=>setSerial(event.target.value)}>{devices.map(device=><option key={device.serial} value={device.serial}>{device.name||device.model||device.serial} · {device.serial}</option>)}</select></label>
      <ActionButton icon="refresh" disabled={!serial||busy==='refresh'} onClick={()=>void refresh()}>{lastAt?`刷新 · ${lastAt}`:'刷新画面'}</ActionButton>
      <button type="button" className="button" aria-pressed={live} onClick={()=>setLive(value=>!value)}><Icon name={live?'pause':'play'} size={15}/>{live?'暂停画面':'恢复画面'}</button>
      <button type="button" className="button" onClick={()=>{fullscreen();focusKeyboard()}}><Icon name="expand" size={15}/>全屏</button>
    </div>
    {error&&<IntegrationError retry={()=>void refresh()}>{error}</IntegrationError>}
    <div className="device-mirror-stage">
      <div className="device-mirror-frame" ref={frameRef}>
        {videoState!=='failed'?<div className="device-mirror-image" style={fitted}><MirrorVideo key={`${serial}-${videoAttempt}`} serial={serial} onReady={()=>setVideoState('active')} onFallback={()=>{if(videoAttempt<1){setVideoAttempt(1);setVideoState('trying')}else{setVideoState('failed')}}} onSize={(width,height)=>setSize({width,height})} onPointerDown={pointerDown} onPointerUp={pointerUp}/>{videoState==='trying'&&<div className="device-mirror-placeholder"><Icon name="phone" size={28}/><p>正在启动 H.264 实时画面…</p></div>}{marker&&<span key={marker.key} className="device-mirror-tap" style={{left:`${size.width?marker.x/size.width*100:50}%`,top:`${size.height?marker.y/size.height*100:50}%`}}/>}</div>:image?<div className="device-mirror-image" style={fitted}><img src={image} alt={`${serial} 设备屏幕`} draggable={false} onLoad={event=>setSize({width:event.currentTarget.naturalWidth,height:event.currentTarget.naturalHeight})} onPointerDown={pointerDown} onPointerUp={pointerUp}/>{marker&&<span key={marker.key} className="device-mirror-tap" style={{left:`${size.width?marker.x/size.width*100:50}%`,top:`${size.height?marker.y/size.height*100:50}%`}}/>}</div>:<div className="device-mirror-placeholder"><Icon name="phone" size={28}/><p>{live?'正在读取设备画面…':'已暂停画面'}</p></div>}
        {busy&&busy!=='refresh'&&<span className="device-mirror-busy">{busy==='swipe'?'滑动中…':'操作中…'}</span>}
      </div>
      <aside className="device-mirror-rail" aria-label="设备功能键">
        {railKeys.map(action=><button type="button" key={action.id} className="device-mirror-key" aria-label={action.label} title={action.label} disabled={!!busy} onClick={()=>{void send(action.id);focusKeyboard()}}><Icon name={action.icon} size={18}/></button>)}
        <span className="device-mirror-rail-divider"/>
        <button type="button" className="device-mirror-key" aria-label="键盘" title="键盘" onClick={()=>focusKeyboard()}><Icon name="keyboard" size={18}/></button>
        <button type="button" className="device-mirror-key" aria-label="保存截图" title="保存截图" disabled={videoState==='trying'||(!image&&videoState!=='active')} onClick={()=>{saveScreenshot();focusKeyboard()}}><Icon name="screenshot" size={18}/></button>
        <button type="button" className="device-mirror-key" aria-label="全屏" title="全屏" onClick={()=>{fullscreen();focusKeyboard()}}><Icon name="expand" size={18}/></button>
      </aside>
    </div>
  </div>
}
