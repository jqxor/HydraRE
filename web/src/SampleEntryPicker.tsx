import { useEffect, useId, useRef, useState, type ChangeEvent, type DragEvent, type KeyboardEvent } from 'react'
import { api } from './api'
import { Icon } from './Icon'
import type { Sample } from './types'
import './sample-entry.css'

const sourceNames: Record<string,string> = { runtime_capture:'设备采集',store_download:'应用商店',wandoujia:'应用商店 · 豌豆荚',upload:'手动上传' }
export const isAndroidAPK=(sample:Sample)=>sample.platform==='android'&&/\.apk$/i.test(sample.name)
type DropEntry = {
  isFile: boolean
  isDirectory: boolean
  file?: (success: (file: File) => void, failure: (error: unknown) => void) => void
  createReader?: () => { readEntries: (success: (entries: DropEntry[]) => void, failure: (error: unknown) => void) => void }
}
async function filesFromDropEntry(entry: DropEntry): Promise<File[]> {
  if (entry.isFile) {
    const readFile = entry.file
    if (!readFile) return []
    return new Promise(resolve => readFile.call(entry, file => resolve([file]), () => resolve([])))
  }
  if (!entry.isDirectory || !entry.createReader) return []
  const reader = entry.createReader()
  const files: File[] = []
  while (true) {
    const entries = await new Promise<DropEntry[]>(resolve => reader.readEntries(batch => resolve(batch), () => resolve([])))
    if (!entries.length) break
    for (const child of entries) files.push(...await filesFromDropEntry(child))
  }
  return files
}
async function filesFromDrop(dataTransfer: DataTransfer | null): Promise<File[]> {
  if (!dataTransfer) return []
  const entries: DropEntry[] = []
  for (const item of Array.from(dataTransfer.items || [])) {
    if (item.kind !== 'file') continue
    const withEntry = item as DataTransferItem & { webkitGetAsEntry?: () => DropEntry | null }
    const entry = withEntry.webkitGetAsEntry?.()
    if (entry) entries.push(entry)
  }
  if (entries.length) {
    const files: File[] = []
    for (const entry of entries) files.push(...await filesFromDropEntry(entry))
    if (files.length) return files
  }
  return Array.from(dataTransfer.files || [])
}
function formatSize(size:number):string {
  if(size>=1<<20)return `${(size/(1<<20)).toFixed(1)} MiB`
  if(size>=1<<10)return `${(size/(1<<10)).toFixed(1)} KiB`
  return `${size} B`
}
function describe(sample:Sample):string {
  return [sample.package_name,sample.version_name&&`v${sample.version_name}`,formatSize(sample.size),sourceNames[sample.source||'upload']||sample.source].filter(Boolean).join(' · ')
}

export default function SampleEntryPicker({samples,value,onChange,label,hint,optional=false,onSamplesChanged}:{optional?:boolean;samples:Sample[];value:string;onChange:(value:string)=>void;label:string;hint?:string;onSamplesChanged?:()=>void|Promise<void>}) {
  const [picking,setPicking]=useState(false),[filter,setFilter]=useState('')
  const [uploaded,setUploaded]=useState<Sample[]>([])
  const [uploading,setUploading]=useState(false),[uploadError,setUploadError]=useState(''),[uploadNotice,setUploadNotice]=useState('')
  const [dragging,setDragging]=useState(false)
  const id=useId(),titleId=`${id}-title`,listId=`${id}-list`,hintId=`${id}-hint`
  const search=useRef<HTMLInputElement>(null),list=useRef<HTMLDivElement>(null),trigger=useRef<HTMLButtonElement>(null),wasOpen=useRef(false)
  const fileInput=useRef<HTMLInputElement>(null),folderInput=useRef<HTMLInputElement>(null),dragDepth=useRef(0)
  const mergedSamples=uploaded.length?[...samples,...uploaded.filter(item=>!samples.some(known=>known.id===item.id))]:samples
  const isSample=value.startsWith('sample:')&&value.length>7
  const selected=isSample?mergedSamples.find(item=>item.id===value.slice(7)):undefined
  const eligible=mergedSamples
  const query=filter.trim().toLocaleLowerCase()
  const visible=eligible.filter(item=>`${item.name} ${item.package_name||''} ${item.version_name||''} ${item.sha256}`.toLocaleLowerCase().includes(query))
  const selectedIndex=visible.findIndex(item=>value===`sample:${item.id}`)
  const tabIndex=selectedIndex>=0?selectedIndex:0

  useEffect(()=>{
    if(picking)search.current?.focus()
    else if(wasOpen.current)trigger.current?.focus()
    wasOpen.current=picking
  },[picking])
  function open(){setFilter('');if(!picking){setUploadError('');setUploadNotice('')}setPicking(current=>!current)}
  function choose(item:Sample){onChange(`sample:${item.id}`);setPicking(false);setFilter('')}
  function focusOption(index:number){list.current?.querySelectorAll<HTMLElement>('[role=option]')[index]?.focus()}
  function move(event:KeyboardEvent<HTMLDivElement>){
    const options=Array.from(list.current?.querySelectorAll<HTMLElement>('[role=option]')||[])
    if(!options.length||!['ArrowDown','ArrowUp','Home','End'].includes(event.key))return
    event.preventDefault()
    const current=options.indexOf(document.activeElement as HTMLElement)
    const next=event.key==='Home'?0:event.key==='End'?options.length-1:event.key==='ArrowDown'?(current+1)%options.length:(current-1+options.length)%options.length
    options.forEach((option,index)=>{option.tabIndex=index===next?0:-1})
    options[next]?.focus()
  }
  async function importFiles(input: File[]) {
    if (!input.length || uploading) return
    setUploading(true)
    setUploadError('')
    setUploadNotice(`正在载入 ${input.length} 个文件…`)
    const added: Sample[] = []
    let firstError = ''
    for (const file of input) {
      try {
        const body = new FormData()
        body.append('file', file)
        added.push(await api<Sample>('/api/samples', body))
      } catch (reason) {
        if (!firstError) firstError = reason instanceof Error ? reason.message : '上传失败'
      }
    }
    if (added.length) {
      setUploaded(current => [...added, ...current.filter(item => !added.some(next => next.id === item.id))])
      setFilter('')
      setUploadNotice(firstError ? `已载入 ${added.length} 个样本，${input.length - added.length} 个失败` : `已载入 ${added.length} 个样本，请选择要使用的文件。`)
      setUploadError(firstError ? `部分文件未载入：${firstError}` : '')
      await onSamplesChanged?.()
      if (added.length === 1) { onChange(`sample:${added[0].id}`); setPicking(false); setFilter('') }
    } else {
      setUploadNotice('')
      setUploadError(firstError ? `载入失败：${firstError}` : '未载入任何样本。')
    }
    setUploading(false)
  }
  function pickFiles(event: ChangeEvent<HTMLInputElement>) {
    const files = Array.from(event.target.files || [])
    event.target.value = ''
    void importFiles(files)
  }
  function hasFiles(event: DragEvent<HTMLDivElement>) {
    return Array.from(event.dataTransfer?.types || []).includes('Files')
  }
  function dragEnter(event: DragEvent<HTMLDivElement>) {
    if (!hasFiles(event)) return
    event.preventDefault()
    dragDepth.current += 1
    setDragging(true)
  }
  function dragOver(event: DragEvent<HTMLDivElement>) {
    if (!hasFiles(event)) return
    event.preventDefault()
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy'
    setDragging(true)
  }
  function dragLeave() {
    if (!dragging && dragDepth.current === 0) return
    dragDepth.current = Math.max(0, dragDepth.current - 1)
    if (dragDepth.current === 0) setDragging(false)
  }
  function drop(event: DragEvent<HTMLDivElement>) {
    if (!hasFiles(event)) return
    event.preventDefault()
    dragDepth.current = 0
    setDragging(false)
    void filesFromDrop(event.dataTransfer).then(files => importFiles(files))
  }
  const pickerAttributes={'aria-haspopup':'listbox' as const,'aria-expanded':picking,'aria-controls':picking?listId:undefined}
  return <div className={`sample-entry-picker ${dragging?'is-dragging':''}`} role="group" aria-labelledby={titleId} aria-describedby={hint?hintId:undefined} onDragEnter={dragEnter} onDragOver={dragOver} onDragLeave={dragLeave} onDrop={drop}>
    <div className="sample-entry-title"><Icon name="box" size={16}/><strong id={titleId}>{label}</strong><span className="sample-entry-required">{optional?'可选':'必选'}</span></div>
    {isSample?<div className="sample-entry-chip">
      <div className="sample-entry-icon"><Icon name="box" size={19}/></div>
      <div className="sample-entry-meta"><strong>{selected?.name||'已选择采集样本'}</strong><span>{selected?describe(selected):'样本信息尚未同步，可刷新列表或重新选择。'}</span>{selected?.sha256&&<code title={selected.sha256}>SHA256 {selected.sha256.slice(0,12)}…</code>}</div>
      <button ref={trigger} type="button" className="button sample-entry-swap" {...pickerAttributes} onClick={open}>{picking?'收起':'更换'}</button>
      <button type="button" className="icon-button sample-entry-clear" aria-label={`清除${label}`} onClick={()=>{onChange('');setFilter('');setPicking(false)}}><Icon name="close" size={16}/></button>
    </div>:<div className="sample-entry-empty"><button ref={trigger} type="button" className="button primary" {...pickerAttributes} onClick={open}><Icon name="box" size={17}/>从样本库选择样本</button><span className="field-hint">尚未选择样本</span></div>}
    <div className="sample-entry-dropzone">
      <span><Icon name={dragging?'download':'upload'} size={16}/><span>{uploading?'正在载入本地样本…':dragging?'松开以载入文件或文件夹':'拖入文件或文件夹到这里'}</span></span>
      <div className="sample-entry-dropzone-actions">
        <button type="button" className="button" disabled={uploading} onClick={()=>folderInput.current?.click()}><Icon name="folder" size={14}/> 打开文件夹</button>
        <button type="button" className="button" disabled={uploading} onClick={()=>fileInput.current?.click()}><Icon name="file" size={14}/> 选择文件</button>
      </div>
      <input ref={fileInput} className="sr-only" type="file" multiple aria-label="选择本地样本文件" onChange={pickFiles}/>
      <input ref={folderInput} className="sr-only" type="file" multiple {...({webkitdirectory:'',directory:''} as Record<string,string>)} aria-label="打开文件夹载入样本" onChange={pickFiles}/>
    </div>
    {uploadNotice&&<p className="sample-entry-upload-notice" role="status">{uploadNotice}</p>}
    {uploadError&&<p className="field-error sample-entry-upload-error" role="alert">{uploadError}</p>}
    {picking&&<div className="sample-entry-panel" onKeyDown={event=>{if(event.key==='Escape'){event.preventDefault();event.stopPropagation();setPicking(false)}}}>
      <div className="sample-entry-search"><Icon name="search" size={16}/><input ref={search} aria-label="搜索样本" value={filter} onChange={event=>setFilter(event.target.value)} placeholder="搜索文件名、包名、版本或哈希" onKeyDown={event=>{if(event.key==='Enter'){event.preventDefault();if(visible[0])choose(visible[0])}else if(event.key==='ArrowDown'&&visible.length){event.preventDefault();focusOption(0)}}}/></div>
      <div className="sample-entry-count"><span>全部样本</span><span>{visible.length} / {eligible.length} 个样本</span></div>
      <div ref={list} id={listId} className="sample-entry-list" role="listbox" aria-label={`${label}列表`} onKeyDown={move}>
        {visible.length?visible.map((item,index)=><button type="button" key={item.id} role="option" tabIndex={index===tabIndex?0:-1} aria-selected={value===`sample:${item.id}`} className={`sample-entry-option ${value===`sample:${item.id}`?'selected':''}`} onClick={()=>choose(item)}><span className="sample-entry-option-heading"><strong>{item.name}</strong>{value===`sample:${item.id}`&&<Icon name="check" size={15}/>}</span><span>{describe(item)}</span><code title={item.sha256}>SHA256 {item.sha256.slice(0,12)}…</code></button>):<div className="sample-entry-no-results"><Icon name="box" size={23}/><strong>{eligible.length?'没有匹配的样本':'暂无可选样本'}</strong><p>{eligible.length?'试试其他文件名、包名或版本。':'拖入文件或文件夹到上方选择器，或点击「打开文件夹」从本地载入；文件类型交由 AI 在任务中分析判断。'}</p></div>}
      </div>
    </div>}
    {hint&&<span className="field-hint" id={hintId}>{hint}</span>}
  </div>
}
